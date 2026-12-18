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

	"github.com/LiteLDev/lip/sdk/go/engine"
	"github.com/liteldev/LeviLauncher/internal/apppath"
	"github.com/liteldev/LeviLauncher/internal/nativeinstall"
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
// or "" when signed out or when it takes more than 3 seconds; replaced in tests.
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

func strPtr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// pkgBedrockLayout is where the Bedrock content of packages of an instance
// goes (assets of the types "mcpack", "mcaddon" and "mcworld").
func pkgBedrockLayout(workDir, player string) *engine.BedrockLayout {
	name := filepath.Base(workDir)
	return bedrockLayoutFor(workDir, GetContentRoots(name), GetVersionMeta(name).GameVersion, player)
}

func bedrockLayoutFor(workDir string, roots types.ContentRoots, gameVersion, player string) *engine.BedrockLayout {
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
	noGameData := "this instance cannot hold, as the launcher cannot find its game data"
	behavior, okB := place(roots.BehaviorPacks)
	resource, okR := place(roots.ResourcePacks)
	if !okB || !okR {
		return &engine.BedrockLayout{UnavailableReason: &noGameData}
	}
	layout := &engine.BedrockLayout{BehaviorPacks: behavior, ResourcePacks: resource}
	if roots.PackageType == "uwp" {
		worlds, ok := place(roots.Worlds)
		if !ok {
			layout.WorldsUnavailableReason = strPtr("needs the worlds folder of the game, which the launcher cannot find")
		} else {
			layout.Worlds = worlds
		}
		var targetWorlds []string
		for _, w := range subdirNames(roots.Worlds) {
			if p, ok := place(filepath.Join(roots.Worlds, w)); ok {
				targetWorlds = append(targetWorlds, p)
			}
		}
		layout.TargetWorlds = targetWorlds
		if s, ok := place(roots.SkinPacks); ok && gameVersionAbove(gameVersion, "1.26.0.0") {
			layout.SkinPacks = s
		}
		return layout
	}
	users, okU := place(roots.UsersRoot)
	if !okU {
		return &engine.BedrockLayout{UnavailableReason: &noGameData}
	}
	layout.TargetWorlds = allPlayerWorlds(roots.UsersRoot, users)
	if gameVersionAbove(gameVersion, "1.26.0.0") {
		layout.SkinPacks = path.Join(path.Dir(resource), "skin_packs")
	}
	reason := ""
	if player = strings.TrimSpace(player); player == "" {
		player, reason = pkgWorldPlayer(roots.UsersRoot)
	}
	if player == "" {
		layout.WorldsUnavailableReason = strPtr(reason)
	} else {
		layout.Worlds = users + "/" + player + "/games/com.mojang/minecraftWorlds"
	}
	return layout
}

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
