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

	if got := PrepareModpackImport(filepath.Join(t.TempDir(), "none.zip")).ErrorCode; got != "ERR_MODPACK_READ" {
		t.Errorf("missing file: %q", got)
	}
}
