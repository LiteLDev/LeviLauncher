package pkgmgr

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/liteldev/LeviLauncher/internal/pkgcore/pkgfile"
	"github.com/liteldev/LeviLauncher/internal/pkgcore/txn"
)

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
	   "variant":"","explicit":true,"ref":"file:///tmp/sky","files":[],"worlds":["worlds/Sky"]},
	  {"manifest":{"format":4,"id":"github.com/example/remote","version":"1.0.0",
	    "variants":{"":[{"side":"client","platform":"win-x64","assets":[{"type":"mcmod","urls":["https://example.invalid/mod.mcmod"]}]}]}},
	   "variant":"","explicit":true,"ref":"github.com/example/remote","commit":"0123456789abcdef0123456789abcdef01234567","files":["mods/remote/mod.dll"]}
	]}`
	dependent := strings.Replace(snapshot, `"assets":[{"type":"mcmod"`, `"deps":{"levimc.internal/mcworld/sky":"*"},"assets":[{"type":"mcmod"`, 1)
	linked, err := pkgfile.ParseWorkspace([]byte(dependent), "state.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := pkgfile.SaveWorkspace(dir, linked); err != nil {
		t.Fatal(err)
	}
	if code := UninstallLocalWorld(dir, target); code != "ERR_PKG_REQUIRED_BY_DEPENDENTS" {
		t.Fatalf("dependency: %q", code)
	}
	lf, err := pkgfile.ParseWorkspace([]byte(snapshot), "state.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := pkgfile.SaveWorkspace(dir, lf); err != nil {
		t.Fatal(err)
	}
	journal := filepath.Join(dir, txn.MetaDirectory, txn.JournalFile)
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
	got, _, err := pkgfile.LoadWorkspace(dir)
	if err != nil {
		t.Fatal(err)
	}
	lf.Packages = lf.Packages[1:]
	if string(pkgfile.MarshalWorkspace(got)) != string(pkgfile.MarshalWorkspace(lf)) {
		t.Fatal("unrelated package changed")
	}
}
