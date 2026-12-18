package mcservice

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"

	lipcatalog "github.com/LiteLDev/lip/sdk/go/catalog"
	"github.com/liteldev/LeviLauncher/internal/gdkversions"
	"github.com/liteldev/LeviLauncher/internal/liphost"
)

func writeModpackZip(t *testing.T, toml string) string {
	t.Helper()
	return writeModpackFile(t, "pack.zip", toml)
}

func writeModpackFile(t *testing.T, name, toml string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	w, _ := zw.Create("lip.toml")
	_, _ = w.Write([]byte(toml))
	_ = zw.Close()
	_ = f.Close()
	return p
}

const modpackTOML = `format = 4
id = "modpack.local/pack"
version = "1.0.0"
[info]
name = "My Pack"
[[variants.""]]
side = "client"
platform = "win-x64"
[variants."".deps]
"@modpack" = "*"
"github.com/LiteLDev/LeviLamina#client" = "1.9.3"
"github.com/a/foo" = "2.0.1"
`

func TestPrepareModpackImport(t *testing.T) {
	oldDB, oldBuilds, oldInstaller := modpackLoaderDB, modpackReleaseBuilds, modpackDownloadedInstaller
	t.Cleanup(func() {
		modpackLoaderDB, modpackReleaseBuilds, modpackDownloadedInstaller = oldDB, oldBuilds, oldInstaller
	})
	modpackLoaderDB = func() (*lipcatalog.LoaderList, error) {
		return liphost.LoaderListFromDB(map[string][]string{"1.21.120": {"1.9.3"}, "1.21.130": {"1.10.0"}}), nil
	}
	modpackReleaseBuilds = func() []gdkversions.Version {
		return []gdkversions.Version{{Version: "Release 1.21.120", URLs: []string{"https://x/a.msixvc"}, MD5: "m"}}
	}
	modpackDownloadedInstaller = func(string) string { return "" }

	info := PrepareModpackImport(writeModpackZip(t, modpackTOML))
	if info.ErrorCode != "" || !info.Modpack || info.Name != "My Pack" || info.GameVersion != "1.21.120" ||
		info.LeviLamina != "1.9.3" || len(info.DownloadURLs) != 1 || info.MD5 != "m" {
		t.Errorf("info %+v", info)
	}

	content := PrepareModpackImport(writeModpackZip(t, `format = 4
id = "modpack.local/worlds"
version = "1.0.0"
[[variants.""]]
side = "client"
platform = "win-x64"
`))
	if content.ErrorCode != "" || content.Modpack || content.GameVersion != "" {
		t.Errorf("content-only %+v", content)
	}

	// A modpack that depends on the client game alone sets up the newest
	// release of its range, without LeviLamina and without its database.
	modpackLoaderDB = func() (*lipcatalog.LoaderList, error) { t.Fatal("read the LeviLamina database"); return nil, nil }
	modpackReleaseBuilds = func() []gdkversions.Version {
		return []gdkversions.Version{
			{Version: "Release 1.21.130.3", URLs: []string{"https://x/c.msixvc"}, MD5: "c"},
			{Version: "Release 1.21.124.2", URLs: []string{"https://x/b.msixvc"}, MD5: "b"},
			{Version: "Release 1.21.120.4", URLs: []string{"https://x/a.msixvc"}, MD5: "a"},
		}
	}
	gameOnly := PrepareModpackImport(writeModpackZip(t, gameModpackTOML(`"github.com/LiteLDev/minecraft" = ">=1.21.120 <1.21.130"`)))
	if gameOnly.ErrorCode != "" || !gameOnly.Modpack || gameOnly.GameVersion != "1.21.124.2" || gameOnly.LeviLamina != "" ||
		gameOnly.GameRange != ">=1.21.120 <1.21.130" || gameOnly.MD5 != "b" {
		t.Errorf("game only %+v", gameOnly)
	}
	if got := PrepareModpackImport(writeModpackZip(t, gameModpackTOML(`"github.com/LiteLDev/minecraft" = "1.22.0"`))).ErrorCode; got != "ERR_MODPACK_NO_GAME" {
		t.Errorf("game only, no such game: %q", got)
	}

	// With LeviLamina too, the game range limits the games LeviLamina runs on.
	modpackLoaderDB = func() (*lipcatalog.LoaderList, error) {
		return liphost.LoaderListFromDB(map[string][]string{"1.21.120.4": {"1.6.1"}, "1.21.124.2": {"1.6.2", "1.6.1"},
			"1.21.130.3": {"1.7.0"}}), nil
	}
	both := PrepareModpackImport(writeModpackZip(t, gameModpackTOML(`"github.com/LiteLDev/minecraft" = "1.21.120"
"github.com/LiteLDev/LeviLamina" = "1.6.*"`)))
	if both.ErrorCode != "" || both.GameVersion != "1.21.120.4" || both.LeviLamina != "1.6.1" {
		t.Errorf("game and LeviLamina %+v", both)
	}

	if got := PrepareModpackImport(writeModpackZip(t, gameModpackTOML(`"github.com/a/foo" = "2.0.1"`))).ErrorCode; got != "ERR_MODPACK_NO_GAME_DEPENDENCY" {
		t.Errorf("no game dependency: %q", got)
	}

	if got := PrepareModpackImport(filepath.Join(t.TempDir(), "none.zip")).ErrorCode; got != "ERR_MODPACK_READ" {
		t.Errorf("missing file: %q", got)
	}
}

// gameModpackTOML is a modpack whose client entry has the dependencies deps
// (TOML lines) besides "@modpack".
func gameModpackTOML(deps string) string {
	return `format = 4
id = "modpack.local/game"
version = "1.0.0"
[[variants.""]]
side = "client"
platform = "win-x64"
[variants."".deps]
"@modpack" = "*"
` + deps + "\n"
}

func TestPrepareModpackImportWithGameDependency(t *testing.T) {
	oldDB, oldBuilds, oldInstaller := modpackLoaderDB, modpackReleaseBuilds, modpackDownloadedInstaller
	t.Cleanup(func() {
		modpackLoaderDB, modpackReleaseBuilds, modpackDownloadedInstaller = oldDB, oldBuilds, oldInstaller
	})
	dbReads := 0
	modpackLoaderDB = func() (*lipcatalog.LoaderList, error) {
		dbReads++
		return liphost.LoaderListFromDB(map[string][]string{
			"1.21.120.4": {"1.9.3"}, "1.21.124.2": {"1.9.3"}, "1.21.130.3": {"1.10.0"}}), nil
	}
	modpackReleaseBuilds = func() []gdkversions.Version {
		return []gdkversions.Version{
			{Version: "Release 1.21.120.4", URLs: []string{"https://x/120.msixvc"}, MD5: "a"},
			{Version: "Release 1.21.124.2", URLs: []string{"https://x/124.msixvc"}, MD5: "b"},
			{Version: "Release 1.21.130.3", URLs: []string{"https://x/130.msixvc"}, MD5: "c"},
		}
	}
	modpackDownloadedInstaller = func(game string) string {
		if game == "1.21.124.2" {
			return `C:\Installers\Release 1.21.124.2.msixvc`
		}
		return ""
	}
	head := "format = 4\nid = \"modpack.local/pack\"\nversion = \"1.0.0\"\n"
	client := "[[variants.\"\"]]\nside = \"client\"\nplatform = \"win-x64\"\n[variants.\"\".deps]\n\"@modpack\" = \"*\"\n"

	// With LeviLamina: the newest release in the game range that it supports.
	withLoader := PrepareModpackImport(writeModpackFile(t, "pack.mcmodpack", head+client+
		"\"github.com/LiteLDev/minecraft\" = \">=1.21.120 <1.21.130\"\n\"github.com/LiteLDev/LeviLamina#client\" = \"1.9.3\"\n"))
	if withLoader.ErrorCode != "" || withLoader.GameVersion != "1.21.124.2" || withLoader.LeviLamina != "1.9.3" ||
		withLoader.GameRange != ">=1.21.120 <1.21.130" || withLoader.InstallerPath == "" || withLoader.MD5 != "b" {
		t.Errorf("with LeviLamina %+v", withLoader)
	}

	// Without LeviLamina: the newest release in the game range, no loader,
	// and the LeviLamina database is not needed.
	dbReads = 0
	noLoader := PrepareModpackImport(writeModpackFile(t, "pack.mcmodpack", head+client+
		"\"github.com/LiteLDev/minecraft\" = \"1.21.130\"\n"))
	if noLoader.ErrorCode != "" || noLoader.GameVersion != "1.21.130.3" || noLoader.LeviLamina != "" ||
		len(noLoader.DownloadURLs) != 1 || noLoader.DownloadURLs[0] != "https://x/130.msixvc" || dbReads != 0 {
		t.Errorf("without LeviLamina %+v (database read %d times)", noLoader, dbReads)
	}

	// No release in the range, and no pair of a loader and a game.
	if got := PrepareModpackImport(writeModpackFile(t, "pack.mcmodpack", head+client+
		"\"github.com/LiteLDev/minecraft\" = \"1.22.0\"\n")).ErrorCode; got != "ERR_MODPACK_NO_GAME" {
		t.Errorf("no game: %q", got)
	}
	if got := PrepareModpackImport(writeModpackFile(t, "pack.mcmodpack", head+client+
		"\"github.com/LiteLDev/minecraft\" = \"1.21.130\"\n\"github.com/LiteLDev/LeviLamina#client\" = \"1.9.3\"\n")).ErrorCode; got != "ERR_MODPACK_NO_GAME" {
		t.Errorf("no loader for the game: %q", got)
	}

	// A legacy modpack (no game dependency) is set up for its LeviLamina as
	// a .zip and rejected as a .mcmodpack.
	legacy := head + client + "\"github.com/LiteLDev/LeviLamina#client\" = \"1.9.3\"\n"
	if info := PrepareModpackImport(writeModpackFile(t, "pack.zip", legacy)); info.ErrorCode != "" ||
		info.GameVersion != "1.21.124.2" || info.LeviLamina != "1.9.3" {
		t.Errorf("legacy .zip %+v", info)
	}
	if got := PrepareModpackImport(writeModpackFile(t, "pack.mcmodpack", legacy)).ErrorCode; got != "ERR_NOT_A_MODPACK" {
		t.Errorf("legacy .mcmodpack: %q", got)
	}

	// A package for both sides: only the client entry counts.
	dual := PrepareModpackImport(writeModpackFile(t, "dual.mcmodpack", head+
		"[[variants.\"\"]]\nside = \"server\"\nplatform = \"win-x64\"\n[variants.\"\".deps]\n"+
		"\"github.com/LiteLDev/bds\" = \"1.21.120\"\n\"github.com/LiteLDev/LeviLamina\" = \"1.9.3\"\n"+
		client+"\"github.com/LiteLDev/minecraft\" = \"1.21.130\"\n"))
	if dual.ErrorCode != "" || dual.GameVersion != "1.21.130.3" || dual.LeviLamina != "" || dual.LeviLaminaRange != "" {
		t.Errorf("dual %+v", dual)
	}
}
