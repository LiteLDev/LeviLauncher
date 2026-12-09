package mcservice

import (
	"context"
	"encoding/json"
	"os"
	"path"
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
// .mcworld does (of player when not ""), and every world of every player as
// the worlds whose pack lists activating packs changes. An isolated GDK
// instance keeps them inside its folder, the package workspace; any other
// instance (not isolated, or UWP) keeps them in the shared game data
// (games/com.mojang), which the layout names by absolute paths.
func pkgBedrockLayout(workDir, player string) *install.BedrockLayout {
	name := filepath.Base(workDir)
	return bedrockLayoutFor(workDir, GetContentRoots(name), GetVersionMeta(name).GameVersion, player)
}

func bedrockLayoutFor(workDir string, roots types.ContentRoots, gameVersion, player string) *install.BedrockLayout {
	// A directory of the instance is named relative to it, any other by its
	// absolute path.
	place := func(p string) (string, bool) {
		if strings.TrimSpace(p) == "" {
			return "", false
		}
		abs, err := filepath.Abs(p)
		if err != nil {
			return "", false
		}
		r, err := filepath.Rel(workDir, abs)
		if err != nil || r == "." || r == ".." || strings.HasPrefix(r, ".."+string(filepath.Separator)) ||
			filepath.IsAbs(r) {
			return filepath.ToSlash(abs), true
		}
		return filepath.ToSlash(r), true
	}
	behavior, okB := place(roots.BehaviorPacks)
	resource, okR := place(roots.ResourcePacks)
	if !okB || !okR {
		return &install.BedrockLayout{Unavailable: "this instance cannot hold, as the launcher cannot find" +
			" its game data"}
	}
	layout := &install.BedrockLayout{BehaviorPacks: behavior, ResourcePacks: resource}
	if roots.PackageType == "uwp" {
		// UWP keeps one com.mojang, without player profiles.
		worlds, ok := place(roots.Worlds)
		if !ok {
			layout.WorldsUnavailable = "needs the worlds folder of the game, which the launcher cannot find"
		} else {
			layout.Worlds = worlds
		}
		worldsDir := roots.Worlds
		layout.TargetWorlds = func(string) ([]string, error) {
			var out []string
			for _, w := range subdirNames(worldsDir) {
				if p, ok := place(filepath.Join(worldsDir, w)); ok {
					out = append(out, p)
				}
			}
			return out, nil
		}
		if s, ok := place(roots.SkinPacks); ok && gameVersionAbove(gameVersion, "1.26.0.0") {
			layout.SkinPacks = s
		}
		return layout
	}
	users, okU := place(roots.UsersRoot)
	if !okU {
		return &install.BedrockLayout{Unavailable: "this instance cannot hold, as the launcher cannot find" +
			" its game data"}
	}
	usersRoot := roots.UsersRoot
	layout.TargetWorlds = func(root string) ([]string, error) {
		return allPlayerWorlds(usersRoot, users), nil
	}
	if gameVersionAbove(gameVersion, "1.26.0.0") {
		layout.SkinPacks = path.Join(path.Dir(resource), "skin_packs")
	}
	reason := ""
	if player = strings.TrimSpace(player); player == "" {
		player, reason = pkgWorldPlayer(roots.UsersRoot)
	}
	if player == "" {
		layout.WorldsUnavailable = reason
	} else {
		layout.Worlds = users + "/" + player + "/games/com.mojang/minecraftWorlds"
	}
	return layout
}

// subdirNames are the names of the directories in dir, sorted.
func subdirNames(dir string) []string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		if e.IsDir() {
			out = append(out, e.Name())
		}
	}
	sort.Strings(out)
	return out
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

// allPlayerWorlds are the worlds of every player of the instance, below the
// Users folder usersRoot, which the layout names users (workspace-relative,
// or absolute).
func allPlayerWorlds(usersRoot, users string) []string {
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
