package mcservice

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/liteldev/LeviLauncher/internal/apppath"
	"github.com/liteldev/LeviLauncher/internal/nativeinstall"
	"github.com/liteldev/LeviLauncher/internal/pkgcore/install"
	"github.com/liteldev/LeviLauncher/internal/pkgmgr"
	"github.com/liteldev/LeviLauncher/internal/types"
	"github.com/liteldev/LeviLauncher/internal/xbox"
)

func init() {
	pkgmgr.BedrockLayoutFor = pkgBedrockLayout
	pkgmgr.GameVersionFor = func(workDir string) string { return GetVersionMeta(filepath.Base(workDir)).GameVersion }
}

// excludedPackagePlayerDirs are folders under Users that are not players.
var excludedPackagePlayerDirs = map[string]bool{"shared": true, "9556213259376595538": true}

// signedInPackageGamertag is the gamertag of the launcher's signed-in account,
// or "" when signed out or when it takes more than 3 seconds (as the CLI's
// lookupSignedInGamertag); replaced in tests.
var signedInPackageGamertag = func() string {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	result := make(chan string, 1)
	go func() {
		if err := nativeinstall.RestoreSharedAccount(ctx, apppath.AccountsDir()); err != nil {
			result <- ""
			return
		}
		tag, err := xbox.GetLocalUserGamertag()
		if err != nil {
			tag = ""
		}
		result <- strings.TrimSpace(tag)
	}()
	select {
	case tag := <-result:
		return tag
	case <-ctx.Done():
		return ""
	}
}

// pkgBedrockLayout is where the Bedrock content of packages of an
// instance goes (assets of the types "mcpack", "mcaddon" and "mcworld"):
// the shared packs of the instance, the worlds of a player as importing a
// .mcworld does, and every world of every player as the worlds whose pack
// lists activating packs changes. Only an isolated GDK instance keeps them
// inside its folder, the package workspace.
func pkgBedrockLayout(workDir string) *install.BedrockLayout {
	name := filepath.Base(workDir)
	return bedrockLayoutFor(workDir, GetContentRoots(name), GetVersionMeta(name).GameVersion)
}

func bedrockLayoutFor(workDir string, roots types.ContentRoots, gameVersion string) *install.BedrockLayout {
	rel := func(p string) (string, bool) {
		if strings.TrimSpace(p) == "" {
			return "", false
		}
		r, err := filepath.Rel(workDir, p)
		if err != nil || r == "." || r == ".." || strings.HasPrefix(r, ".."+string(filepath.Separator)) {
			return "", false
		}
		return filepath.ToSlash(r), true
	}
	behavior, okB := rel(roots.BehaviorPacks)
	resource, okR := rel(roots.ResourcePacks)
	users, okU := rel(roots.UsersRoot)
	if roots.PackageType == "uwp" || !okB || !okR || !okU {
		return &install.BedrockLayout{Unavailable: "this instance cannot hold, as its game data is" +
			" not in the instance folder; turn on version isolation for it"}
	}
	layout := &install.BedrockLayout{
		BehaviorPacks: behavior,
		ResourcePacks: resource,
		TargetWorlds: func(root string) ([]string, error) {
			return allPlayerWorlds(root, users), nil
		},
	}
	if gameVersionAbove(gameVersion, "1.26.0.0") {
		layout.SkinPacks = filepath.ToSlash(filepath.Join(filepath.Dir(filepath.FromSlash(resource)), "skin_packs"))
	}
	player, reason := pkgWorldPlayer(roots.UsersRoot)
	if player == "" {
		layout.WorldsUnavailable = reason
	} else {
		layout.Worlds = users + "/" + player + "/games/com.mojang/minecraftWorlds"
	}
	return layout
}

// playerDirs are the player profiles of an instance, sorted.
func playerDirs(usersRoot string) []string {
	entries, err := os.ReadDir(usersRoot)
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		if e.IsDir() && !excludedPackagePlayerDirs[strings.ToLower(e.Name())] {
			out = append(out, e.Name())
		}
	}
	sort.Strings(out)
	return out
}

// pkgWorldPlayer picks the player whose worlds get the world of an
// "mcworld" asset, as importing a world without choosing a player does: the
// only profile, else the profile of the signed-in account. It returns ""
// and the reason when there is none.
func pkgWorldPlayer(usersRoot string) (string, string) {
	players := playerDirs(usersRoot)
	switch len(players) {
	case 0:
		return "", "needs a player profile; start the game once and sign in"
	case 1:
		return players[0], ""
	}
	if tag := strings.TrimSpace(signedInPackageGamertag()); tag != "" {
		tags := map[string]string{}
		if b, err := os.ReadFile(apppath.GamertagsPath()); err == nil {
			_ = json.Unmarshal(b, &tags)
		}
		for _, p := range players {
			if strings.EqualFold(strings.TrimSpace(tags[p]), tag) {
				return p, ""
			}
		}
	}
	return "", "needs one player profile to put it in, and this instance has several; sign in with" +
		" the account to use, or import the world on the content page"
}

// allPlayerWorlds are the worlds of every player of the instance
// (workspace-relative).
func allPlayerWorlds(root, users string) []string {
	usersRoot := filepath.Join(root, filepath.FromSlash(users))
	var worlds []string
	for _, p := range playerDirs(usersRoot) {
		dir := filepath.Join(usersRoot, p, "games", "com.mojang", "minecraftWorlds")
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if e.IsDir() {
				worlds = append(worlds, users+"/"+p+"/games/com.mojang/minecraftWorlds/"+e.Name())
			}
		}
	}
	return worlds
}

// gameVersionAbove compares dotted numeric versions.
func gameVersionAbove(v, than string) bool {
	a, b := strings.Split(strings.TrimSpace(v), "."), strings.Split(than, ".")
	for i := 0; i < len(a) || i < len(b); i++ {
		var x, y int
		if i < len(a) {
			x, _ = strconv.Atoi(a[i])
		}
		if i < len(b) {
			y, _ = strconv.Atoi(b[i])
		}
		if x != y {
			return x > y
		}
	}
	return false
}
