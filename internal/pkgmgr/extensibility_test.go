package pkgmgr

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/LiteLDev/lip/sdk/go/engine"
	"github.com/LiteLDev/lip/sdk/go/host"
	"github.com/LiteLDev/lip/sdk/go/packagefile"
	"github.com/LiteLDev/lip/sdk/go/versions"
	"github.com/liteldev/LeviLauncher/internal/liphost"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func makeZipBytes(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, content := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func makeZipFile(t *testing.T, path string, files map[string]string) string {
	t.Helper()
	if err := os.WriteFile(path, makeZipBytes(t, files), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestAssetHandlerPackActivationAndUninstall(t *testing.T) {
	ctx := context.Background()
	ws := t.TempDir()
	worldDir := filepath.Join(ws, "worlds", "MyWorld")
	if err := os.MkdirAll(worldDir, 0o755); err != nil {
		t.Fatal(err)
	}

	layout := &BedrockLayout{
		BehaviorPacks: "behavior_packs",
		ResourcePacks: "resource_packs",
		SkinPacks:     "skin_packs",
		Worlds:        "worlds",
		TargetWorlds:  []string{"worlds/MyWorld"},
	}
	env := liphost.NewEnvironment(t.TempDir(), nil)
	eng, err := engine.Open(ws, engine.EngineOptions{
		Side:          "client",
		Platform:      "win-x64",
		ProtectedDirs: []string{"mods"},
	}, host.Host{
		AssetHandler:   NewClientAssetHandler(layout),
		SourceProvider: NewClientSourceProvider("", env),
		Environment:    env,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()

	// Build an .mcaddon containing both a nested .mcpack (BP) and a directory (RP)
	nestedBP := makeZipBytes(t, map[string]string{
		"manifest.json": `{"header":{"name":"BP","uuid":"11111111-1111-1111-1111-111111111111","version":[1,2,3]},"modules":[{"type":"data"}]}`,
	})
	addonPath := filepath.Join(t.TempDir(), "Combo.mcaddon")
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w1, _ := zw.Create("nested.mcpack")
	_, _ = w1.Write(nestedBP)
	w2, _ := zw.Create("RP/manifest.json")
	_, _ = w2.Write([]byte(`{"header":{"name":"RP","uuid":"22222222-2222-2222-2222-222222222222","version":[2,0,0]},"modules":[{"type":"resources"}]}`))
	_ = zw.Close()
	if err := os.WriteFile(addonPath, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}

	lp, err := eng.ReadLocal(ctx, addonPath)
	if err != nil {
		t.Fatalf("ReadLocal: %v", err)
	}
	stored, err := eng.Store(ctx, lp)
	if err != nil {
		t.Fatalf("Store: %v", err)
	}
	if err := eng.Install(ctx, []string{stored}, engine.OperationOptions{}); err != nil {
		t.Fatalf("Install: %v", err)
	}

	// Both pack manifests and world activation files should exist
	for _, rel := range []string{
		"behavior_packs/11111111-1111-1111-1111-111111111111/manifest.json",
		"resource_packs/22222222-2222-2222-2222-222222222222/manifest.json",
		"worlds/MyWorld/world_behavior_packs.json",
		"worlds/MyWorld/world_resource_packs.json",
	} {
		if _, err := os.Stat(filepath.Join(ws, filepath.FromSlash(rel))); err != nil {
			t.Fatalf("missing %s: %v", rel, err)
		}
	}
	bpListBytes, _ := os.ReadFile(filepath.Join(worldDir, behaviorPackList))
	if !strings.Contains(string(bpListBytes), "11111111-1111-1111-1111-111111111111") {
		t.Fatalf("unexpected world_behavior_packs.json: %s", bpListBytes)
	}

	// Uninstall removes both packs and deactivates them from world pack lists
	if err := eng.Uninstall(ctx, []string{lp.ID}, engine.OperationOptions{}); err != nil {
		t.Fatalf("Uninstall: %v", err)
	}
	bpAfter, _ := os.ReadFile(filepath.Join(worldDir, behaviorPackList))
	if strings.Contains(string(bpAfter), "11111111-1111-1111-1111-111111111111") {
		t.Fatalf("pack not deactivated on uninstall: %s", bpAfter)
	}
	rpAfter, _ := os.ReadFile(filepath.Join(worldDir, resourcePackList))
	if strings.Contains(string(rpAfter), "22222222-2222-2222-2222-222222222222") {
		t.Fatalf("resource pack not deactivated on uninstall: %s", rpAfter)
	}
}

func TestAdoptSkipsDisabledModAndReleaseLocalOwnerWorks(t *testing.T) {
	ctx := context.Background()
	ws := t.TempDir()
	// Enabled mod
	if err := os.MkdirAll(filepath.Join(ws, "mods", "EnabledMod"), 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(ws, "mods", "EnabledMod", "manifest.json"),
		[]byte(`{"name":"EnabledMod","version":"1.0.0","entry":"e.dll","type":"native"}`), 0o644)
	_ = os.WriteFile(filepath.Join(ws, "mods", "EnabledMod", "e.dll"), []byte("e"), 0o644)

	// Disabled mod (manifest.json.close only) must be ignored by Adopt
	if err := os.MkdirAll(filepath.Join(ws, "mods", "DisabledMod"), 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(ws, "mods", "DisabledMod", "manifest.json.close"),
		[]byte(`{"name":"DisabledMod","version":"1.0.0","entry":"d.dll","type":"native"}`), 0o644)

	env := liphost.NewEnvironment(t.TempDir(), nil)
	eng, err := engine.Open(ws, engine.EngineOptions{
		Side:          "client",
		Platform:      "win-x64",
		ProtectedDirs: []string{"mods"},
	}, host.Host{
		AssetHandler:   NewClientAssetHandler(nil),
		SourceProvider: NewClientSourceProvider("", env),
		Environment:    env,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()

	adopted, err := eng.Adopt(ctx)
	if err != nil {
		t.Fatalf("Adopt: %v", err)
	}
	if !slices.Equal(adopted, []string{"levimc.internal/mcmod/EnabledMod"}) {
		t.Fatalf("adopted = %v", adopted)
	}

	// ReleaseLocalOwner drops the state record without removing workspace files
	ok, err := eng.ReleaseLocalOwner(ctx, "mods/EnabledMod/")
	if err != nil || !ok {
		t.Fatalf("ReleaseLocalOwner = %v, %v", ok, err)
	}
	sf, err := packagefile.ReadState(ws)
	if err != nil {
		t.Fatal(err)
	}
	if len(sf.Packages) != 0 {
		t.Fatalf("expected 0 packages after release, got %d", len(sf.Packages))
	}
	if _, err := os.Stat(filepath.Join(ws, "mods", "EnabledMod", "e.dll")); err != nil {
		t.Fatalf("ReleaseLocalOwner must not touch workspace files: %v", err)
	}
}

func TestCurseForgeSourceProviderBedrockAndJavaShaders(t *testing.T) {
	ctx := context.Background()
	rt := roundTripFunc(func(req *http.Request) (*http.Response, error) {
		var body string
		switch req.URL.Path {
		case "/v1/mods/100":
			body = `{"data":{"gameId":78022,"name":"Test Pack","summary":"Desc"}}`
		case "/v1/mods/100/files":
			body = `{"data":[
				{"id":10,"isAvailable":true,"downloadUrl":"https://edge.forgecdn.net/Demo_BP.mcpack","fileName":"Demo_BP.mcpack","releaseType":1,"fileDate":"2026-11-09T10:00:00Z","gameVersions":["26.60"]},
				{"id":11,"isAvailable":true,"downloadUrl":"https://edge.forgecdn.net/Demo_RP.mcpack","fileName":"Demo_RP.mcpack","releaseType":1,"fileDate":"2026-11-09T10:05:00Z","gameVersions":["26.60"]},
				{"id":12,"isAvailable":true,"downloadUrl":"https://edge.forgecdn.net/Old.mcpack","fileName":"Old.mcpack","releaseType":1,"fileDate":"2026-11-01T10:00:00Z","gameVersions":["1.20.10"]}
			]}`
		case "/v1/mods/200":
			body = `{"data":{"gameId":432,"classId":6552,"name":"Cool Shader","summary":"Java shader"}}`
		case "/v1/mods/200/files":
			body = `{"data":[
				{"id":20,"isAvailable":true,"downloadUrl":"https://edge.forgecdn.net/CoolShader_v1.zip","fileName":"CoolShader_v1.zip","releaseType":2,"fileDate":"2026-11-09T10:00:00Z","gameVersions":["1.21.4"]}
			]}`
		default:
			return &http.Response{StatusCode: 404, Body: io.NopCloser(strings.NewReader("")), Header: http.Header{}}, nil
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Header: http.Header{}}, nil
	})
	env := liphost.NewEnvironment(t.TempDir(), rt)
	sp := NewClientSourceProvider("test-key", env)

	if !sp.HandlesLocation("curseforge.com/100") || sp.HandlesLocation("github.com/a/b") {
		t.Fatal("HandlesLocation mismatch")
	}

	gv, _ := versions.ParseGame("1.26.60.1")
	bedrockQuery := host.SourceQuery{Location: "curseforge.com/100", Side: "client", Platform: "win-x64", GameVersion: &gv}
	vers, err := sp.ListVersions(ctx, bedrockQuery)
	if err != nil {
		t.Fatalf("ListVersions bedrock: %v", err)
	}
	if len(vers) != 2 || vers[0].Version != "11.0.0" || vers[1].Version != "10.0.0" {
		t.Fatalf("bedrock versions = %+v", vers)
	}
	pkg, err := sp.ReadPackage(ctx, bedrockQuery, "10.0.0")
	if err != nil {
		t.Fatalf("ReadPackage bedrock: %v", err)
	}
	doc, err := packagefile.Parse(pkg.Manifest)
	if err != nil {
		t.Fatalf("Parse bedrock manifest: %v", err)
	}
	entry := doc.SelectEntry("", "client", "win-x64")
	if entry == nil || len(entry.Assets) != 2 {
		t.Fatalf("expected paired BP+RP assets, got %+v", entry)
	}

	// Java Shaders (Arke)
	shaderQuery := host.SourceQuery{Location: "curseforge.com/200", Side: "client", Platform: "win-x64", GameVersion: &gv}
	shaderPkg, err := sp.ReadPackage(ctx, shaderQuery, "20.0.0-beta")
	if err != nil {
		t.Fatalf("ReadPackage shader: %v", err)
	}
	shaderDoc, err := packagefile.Parse(shaderPkg.Manifest)
	if err != nil {
		t.Fatalf("Parse shader manifest: %v", err)
	}
	se := shaderDoc.SelectEntry("", "client", "win-x64")
	if se == nil || len(se.Assets) != 1 || se.Assets[0].Type != "zip" ||
		len(se.Assets[0].Place) != 1 || se.Assets[0].Place[0].Dest != "mods/arke/shaderpacks/CoolShader_v1/" {
		t.Fatalf("unexpected shader asset: %+v", se)
	}
	hasArke := false
	for _, d := range se.Deps {
		if d.Key == "github.com/LiteLDev/Arke" && d.Range == "*" {
			hasArke = true
		}
	}
	if !hasArke {
		t.Fatalf("shader package missing Arke dep: %+v", se.Deps)
	}

	// Verify ReadWorldsFromAssetData helper
	rawWorlds, _ := json.Marshal(map[string][]string{"worlds": {"worlds/Alpha"}})
	if got := ReadWorldsFromAssetData(map[string]json.RawMessage{"mcworld": rawWorlds}); !slices.Equal(got, []string{"worlds/Alpha"}) {
		t.Fatalf("ReadWorldsFromAssetData = %v", got)
	}
}
