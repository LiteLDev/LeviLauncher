package pkgmgr

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LiteLDev/lip/sdk/go/ids"
	"github.com/LiteLDev/lip/sdk/go/packagefile"
)

func writeLocalContentState(t *testing.T, dir, snapshot string) {
	t.Helper()
	writeWorkspaceState(t, dir, snapshot)
	if _, err := packagefile.ReadState(dir); err != nil {
		t.Fatalf("invalid test snapshot: %v", err)
	}
}

func TestLocalWorldRemovalOffline(t *testing.T) {
	state := useFakeEngine(t)
	dir := t.TempDir()
	target := filepath.Join(dir, "worlds", "Sky")
	if err := os.MkdirAll(target, 0755); err != nil {
		t.Fatal(err)
	}
	const snapshot = `{"format":4,"side":"client","platform":"win-x64","packages":[
	  {"manifest":{"format":4,"id":"levimc.internal/mcworld/sky","version":"0.0.0",
	    "variants":{"":[{"side":"client","platform":"win-x64","assets":[{"type":"mcworld","src":"content/Sky.mcworld"}]}]}},
	   "variant":"","explicit":true,"ref":"file:///tmp/sky","files":[],"asset_data":{"mcworld":{"worlds":["worlds/Sky"]}}},
	  {"manifest":{"format":4,"id":"github.com/example/remote","version":"1.0.0",
	    "variants":{"":[{"side":"client","platform":"win-x64","assets":[{"type":"mcmod","urls":["https://example.invalid/mod.mcmod"]}]}]}},
	   "variant":"","explicit":true,"ref":"github.com/example/remote","commit":"0123456789abcdef0123456789abcdef01234567","files":["mods/remote/mod.dll"]}
	]}`
	dependent := strings.Replace(snapshot, `"assets":[{"type":"mcmod"`, `"deps":{"levimc.internal/mcworld/sky":"*"},"assets":[{"type":"mcmod"`, 1)
	writeLocalContentState(t, dir, dependent)
	if code := UninstallLocalWorld(dir, target); code != "ERR_PKG_REQUIRED_BY_DEPENDENTS" {
		t.Fatalf("dependency: %q", code)
	}
	writeLocalContentState(t, dir, snapshot)
	journal := filepath.Join(dir, filepath.FromSlash(packagefile.JournalFileName))
	if err := os.WriteFile(journal, nil, 0644); err != nil {
		t.Fatal(err)
	}
	if code := UninstallLocalWorld(dir, target); code == "" {
		t.Fatal("modified interrupted workspace")
	}
	if err := os.Remove(journal); err != nil {
		t.Fatal(err)
	}
	if code := UninstallLocalWorld(dir, target); code != "" {
		t.Fatal(code)
	}
	if state.closes != 0 {
		t.Fatal("world deletion opened the general solver")
	}
	got, err := packagefile.ReadState(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got == nil || len(got.Packages) != 1 || got.Packages[0].Manifest == nil ||
		ids.Identity(got.Packages[0].Manifest.ID, got.Packages[0].Variant) != "github.com/example/remote" {
		t.Fatalf("unexpected remaining packages: %+v", got)
	}
}
