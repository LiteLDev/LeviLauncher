package mcservice

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"

	"github.com/liteldev/LeviLauncher/internal/gdkversions"
	"github.com/liteldev/LeviLauncher/internal/modindex"
)

func writeModpackZip(t *testing.T, toml string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "pack.zip")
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
	modpackLoaderDB = func() (modindex.LoaderDB, error) {
		return modindex.NormalizeLoaderDB(map[string][]string{"1.21.120": {"1.9.3"}, "1.21.130": {"1.10.0"}}), nil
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
	modpackLoaderDB = func() (modindex.LoaderDB, error) { t.Fatal("read the LeviLamina database"); return nil, nil }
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
	modpackLoaderDB = func() (modindex.LoaderDB, error) {
		return modindex.NormalizeLoaderDB(map[string][]string{"1.21.120.4": {"1.6.1"}, "1.21.124.2": {"1.6.2", "1.6.1"},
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
