package engine

import (
	"net/http"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
)

// Removing an imported local mod must not resolve the remote mods of the
// workspace: PlanUninstall keeps their files from the state file alone.
func TestUninstallLocalModResolvesNoRemotePackages(t *testing.T) {
	h := newHarness(t)
	h.addMod("example.com/remote", "Remote", "")
	h.must(h.install("example.com/remote"))

	if err := os.MkdirAll(filepath.Join(h.root, "localmod", "content"), 0o755); err != nil {
		t.Fatal(err)
	}
	h.addZip("localmod/content/BetterChat.mcmod", "manifest.json",
		`{ "name": "BetterChat", "entry": "BetterChat.dll", "type": "native" }`, "BetterChat.dll", "x")
	h.addFile("localmod/lip.toml", `{"format":4,"id":"levimc.internal/mcmod/BetterChat","version":"0.3.0",`+
		`"variants":{"":[{"side":"server","platform":"`+testPlatform+`","assets":[{"type":"mcmod","src":"content/BetterChat.mcmod"}]}]}}`)
	h.must(h.install("./localmod"))
	if got := len(h.lock().Packages); got != 2 {
		t.Fatalf("packages %d", got)
	}

	// The downloaded asset is no longer cached: only a resolution of the
	// remote package could fetch it.
	if err := os.RemoveAll(h.cacheDir); err != nil {
		t.Fatal(err)
	}
	var hits atomic.Int64
	original := h.e.client.Transport
	h.e.client.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		hits.Add(1)
		return original.RoundTrip(r)
	})
	h.must(h.uninstall("levimc.internal/mcmod/BetterChat"))
	if hits.Load() != 0 {
		t.Fatalf("uninstalling the local mod made %d requests", hits.Load())
	}
	if got := len(h.lock().Packages); got != 1 {
		t.Fatalf("packages left %d", got)
	}
	if _, err := os.Stat(filepath.Join(h.root, "mods", "BetterChat")); !os.IsNotExist(err) {
		t.Fatalf("mod folder left: %v", err)
	}
}
