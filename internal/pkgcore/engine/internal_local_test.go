package engine

import (
	"net/http"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
)

// addLocalMod writes a directory package for an imported mod, ./<dir>.
func addLocalMod(t *testing.T, h *harness, dir, name string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(h.root, dir, "content"), 0o755); err != nil {
		t.Fatal(err)
	}
	h.addZip(dir+"/content/"+name+".mcmod", "manifest.json",
		`{ "name": "`+name+`", "entry": "`+name+`.dll", "type": "native" }`, name+".dll", "x")
	h.addFile(dir+"/lip.toml", `{"format":4,"id":"levimc.internal/mcmod/`+name+`","version":"0.3.0",`+
		`"variants":{"":[{"side":"server","platform":"`+testPlatform+`","assets":[{"type":"mcmod","src":"content/`+
		name+`.mcmod"}]}]}}`)
}

// noRemoteRequests fails the test when the operation fetches a remote file:
// the installed remote package is a mod whose asset could be opened to read
// its name, and its download is no longer cached.
func noRemoteRequests(t *testing.T, h *harness) {
	t.Helper()
	if err := os.RemoveAll(h.cacheDir); err != nil {
		t.Fatal(err)
	}
	var hits atomic.Int64
	original := h.e.client.Transport
	h.e.client.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		hits.Add(1)
		return original.RoundTrip(r)
	})
	t.Cleanup(func() {
		if n := hits.Load(); n != 0 {
			t.Errorf("the operation made %d remote requests", n)
		}
	})
}

// Installing an imported local mod must not resolve the remote mods of the
// workspace: their names come from the manifests of their installed folders.
func TestInstallLocalModResolvesNoRemotePackages(t *testing.T) {
	h := newHarness(t)
	h.addMod("example.com/remote", "Remote", "")
	h.must(h.install("example.com/remote"))
	addLocalMod(t, h, "localmod", "BetterChat")
	noRemoteRequests(t, h)
	h.must(h.install("./localmod"))
	if got := len(h.lock().Packages); got != 2 {
		t.Fatalf("packages %d", got)
	}
	if _, err := os.Stat(filepath.Join(h.root, "mods", "BetterChat", "BetterChat.dll")); err != nil {
		t.Fatalf("mod not installed: %v", err)
	}
}

// Removing an imported local mod must not resolve the remote mods of the
// workspace: PlanUninstall keeps their files from the state file alone.
func TestUninstallLocalModResolvesNoRemotePackages(t *testing.T) {
	h := newHarness(t)
	h.addMod("example.com/remote", "Remote", "")
	h.must(h.install("example.com/remote"))
	addLocalMod(t, h, "localmod", "BetterChat")
	h.must(h.install("./localmod"))
	if got := len(h.lock().Packages); got != 2 {
		t.Fatalf("packages %d", got)
	}
	noRemoteRequests(t, h)
	h.must(h.uninstall("levimc.internal/mcmod/BetterChat"))
	if got := len(h.lock().Packages); got != 1 {
		t.Fatalf("packages left %d", got)
	}
	if _, err := os.Stat(filepath.Join(h.root, "mods", "BetterChat")); !os.IsNotExist(err) {
		t.Fatalf("mod folder left: %v", err)
	}
}
