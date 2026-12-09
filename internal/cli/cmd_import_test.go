package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestImportContentFromFilesAndFolders(t *testing.T) {
	h := newContentHarness(t)
	r := h.addGDK("Survival", "1.21.50.7", "111")
	files := t.TempDir()
	packDir := filepath.Join(files, "Faithful")
	mustMkdir(t, packDir)
	if err := os.WriteFile(filepath.Join(packDir, "manifest.json"), []byte(packManifest("uuid-rp", "Faithful", "resources")), 0o644); err != nil {
		t.Fatal(err)
	}
	world := writeZip(t, filepath.Join(files, "Sky.zip"), map[string]string{"Sky/level.dat": "x", "Sky/levelname.txt": "Sky"})
	addon := writeZip(t, filepath.Join(files, "Pack.mcaddon"), map[string]string{
		"RP/manifest.json": packManifest("uuid-a", "A", "resources"), "BP/manifest.json": packManifest("uuid-b", "B", "data")})

	code, out, errs := h.run("import", packDir, world, addon)
	if code != 0 || !strings.Contains(out, "installed Faithful") || !strings.Contains(out, "installed Sky.zip") || !strings.Contains(out, "installed Pack.mcaddon") {
		t.Fatalf("import: %d %q %s", code, out, errs)
	}
	// Each goes through the package engine as its content package; the
	// world to the only player.
	if want := []string{"Survival Faithful player=", "Survival Sky.zip player=111", "Survival Pack.mcaddon player=111"}; strings.Join(h.contentCalls, "|") != strings.Join(want, "|") {
		t.Fatalf("content calls %q", h.contentCalls)
	}
	if entries, _ := os.ReadDir(r.ResourcePacks); len(entries) != 2 {
		t.Fatalf("resource packs: %v", entries)
	}
	if entries, _ := os.ReadDir(filepath.Join(r.UsersRoot, "111", "games", "com.mojang", "minecraftWorlds")); len(entries) != 1 {
		t.Fatalf("worlds: %v", entries)
	}

	// Importing it again replaces it (the package of its UUID).
	code, out, errs = h.run("import", packDir)
	if code != 0 || !strings.Contains(out, "installed Faithful") {
		t.Fatalf("again: %d %q %s", code, out, errs)
	}

	tooth := filepath.Join(files, "legacy")
	mustMkdir(t, tooth)
	if err := os.WriteFile(filepath.Join(tooth, "tooth.json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{tooth, filepath.Join(tooth, "tooth.json")} {
		if code, _, errs = h.run("import", p); code != ExitUsage || !strings.Contains(errs, "ERR_UNSUPPORTED_FILE") {
			t.Fatalf("%s: %d %s", p, code, errs)
		}
	}
	if code, _, _ = h.run("import", filepath.Join(files, "missing.zip")); code != ExitNotFound {
		t.Fatalf("missing: %d", code)
	}
}

func TestImportModsAndPackages(t *testing.T) {
	w := newModWorld(t)
	w.survival()
	dir := t.TempDir()
	pkg := writeZip(t, filepath.Join(dir, "plugin.zip"), map[string]string{"lip.toml": "format = 4", "manifest.json": `{"name":"P","entry":"P.dll","version":"1.0.0","type":"native"}`, "P.dll": "x"})
	mod := writeZip(t, filepath.Join(dir, "mod.zip"), map[string]string{"Tweaks/manifest.json": `{"name":"Tweaks","entry":"Tweaks.dll","version":"1.0.0","type":"native"}`, "Tweaks/Tweaks.dll": "x"})
	dll := filepath.Join(dir, "Tool.dll")
	if err := os.WriteFile(dll, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	n := len(w.calls)
	code, out, errs := w.h.run("import", pkg, mod)
	if code != 0 || !strings.Contains(out, "installed plugin.zip") || !strings.Contains(out, "installed mod.zip") {
		t.Fatalf("import: %d %q %s", code, out, errs)
	}
	if got := w.calls[n:]; len(got) != 2 || got[0] != "local Survival plugin.zip" || got[1] != "content Survival mod.zip player=" {
		t.Fatalf("calls: %q", got)
	}
	code, _, errs = w.h.run("import", dll, "--author", "Steve", "--mod-version", "1.2.0")
	if last := w.calls[len(w.calls)-1]; code != 0 || last != "dllwith Survival Tool.dll name=Tool type=preload-native version=1.2.0 author=Steve overwrite=false" {
		t.Fatalf("dll: %d %q %s", code, last, errs)
	}
	if code, _, _ = w.h.run("import", dll, mod, "--author", "Steve"); code != ExitUsage {
		t.Fatalf("dll flags with two files: %d", code)
	}
}
