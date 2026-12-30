package mods

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	json "github.com/goccy/go-json"

	"github.com/liteldev/LeviLauncher/internal/apppath"
	"github.com/liteldev/LeviLauncher/internal/types"
)

func TestUpdateModManifestUpdatesEnabledManifest(t *testing.T) {
	versionsDir := setupModsTestVersionsDir(t)
	modDir := filepath.Join(versionsDir, "Demo", "mods", "raw_mod")
	if err := os.MkdirAll(modDir, 0o755); err != nil {
		t.Fatalf("mkdir mod dir: %v", err)
	}
	manifestPath := filepath.Join(modDir, "manifest.json")
	if err := os.WriteFile(manifestPath, []byte(`{"name":"Old","entry":"old.dll","version":"0.1.0","type":"preload-native","author":"Alice","extra":true}`), 0o644); err != nil {
		t.Fatalf("write manifest: %v", err)
	}

	if got := UpdateModManifest("Demo", "raw_mod", "New Name", "1.2.3", "native", "new.dll", "Bob"); got != "" {
		t.Fatalf("unexpected error code: %q", got)
	}

	manifest := readModsTestManifest(t, manifestPath)
	if manifest.Name != "New Name" {
		t.Fatalf("name = %q", manifest.Name)
	}
	if manifest.Version != "1.2.3" {
		t.Fatalf("version = %q", manifest.Version)
	}
	if manifest.Type != "native" {
		t.Fatalf("type = %q", manifest.Type)
	}
	if manifest.Entry != "new.dll" {
		t.Fatalf("entry = %q", manifest.Entry)
	}
	if manifest.Author != "Bob" {
		t.Fatalf("author = %q", manifest.Author)
	}

	data, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatalf("read manifest: %v", err)
	}
	if !strings.Contains(string(data), `"extra": true`) {
		t.Fatalf("expected unknown manifest fields to be preserved, got %s", data)
	}
}

func TestUpdateModManifestUpdatesDisabledManifestWithoutEnabling(t *testing.T) {
	versionsDir := setupModsTestVersionsDir(t)
	modDir := filepath.Join(versionsDir, "Demo", "mods", "disabled_mod")
	if err := os.MkdirAll(modDir, 0o755); err != nil {
		t.Fatalf("mkdir mod dir: %v", err)
	}
	closedPath := filepath.Join(modDir, "manifest.json.close")
	if err := os.WriteFile(closedPath, []byte(`{"name":"Old","entry":"old.dll","version":"0.1.0","type":"preload-native","author":"Alice"}`), 0o644); err != nil {
		t.Fatalf("write closed manifest: %v", err)
	}

	if got := UpdateModManifest("Demo", "disabled_mod", "Disabled Name", "2.0.0", "preload-native", "disabled.dll", ""); got != "" {
		t.Fatalf("unexpected error code: %q", got)
	}

	if _, err := os.Stat(filepath.Join(modDir, "manifest.json")); !os.IsNotExist(err) {
		t.Fatalf("enabled manifest should not be created, stat err=%v", err)
	}
	manifest := readModsTestManifest(t, closedPath)
	if manifest.Name != "Disabled Name" {
		t.Fatalf("name = %q", manifest.Name)
	}
	if manifest.Version != "2.0.0" {
		t.Fatalf("version = %q", manifest.Version)
	}
	if manifest.Entry != "disabled.dll" {
		t.Fatalf("entry = %q", manifest.Entry)
	}
	if manifest.Author != "" {
		t.Fatalf("author = %q, want empty", manifest.Author)
	}

	data, err := os.ReadFile(closedPath)
	if err != nil {
		t.Fatalf("read closed manifest: %v", err)
	}
	if strings.Contains(string(data), `"author"`) {
		t.Fatalf("empty author should be removed, got %s", data)
	}
}

func TestHasNamedModFindsEnabledAndDisabledManifests(t *testing.T) {
	versionsDir := setupModsTestVersionsDir(t)
	modsDir := filepath.Join(versionsDir, "Demo", "mods")
	enabledDir := filepath.Join(modsDir, "enabled")
	disabledDir := filepath.Join(modsDir, "disabled")
	if err := os.MkdirAll(enabledDir, 0o755); err != nil {
		t.Fatalf("mkdir enabled mod dir: %v", err)
	}
	if err := os.MkdirAll(disabledDir, 0o755); err != nil {
		t.Fatalf("mkdir disabled mod dir: %v", err)
	}
	if err := os.WriteFile(
		filepath.Join(enabledDir, "manifest.json"),
		[]byte(`{"name":"Other Mod"}`),
		0o644,
	); err != nil {
		t.Fatalf("write enabled manifest: %v", err)
	}
	if err := os.WriteFile(
		filepath.Join(disabledDir, "manifest.json.close"),
		[]byte(`{"name":"LeviLamina"}`),
		0o644,
	); err != nil {
		t.Fatalf("write disabled manifest: %v", err)
	}

	if !HasNamedMod("Demo", "levilamina") {
		t.Fatal("expected disabled LeviLamina manifest to be detected")
	}
	if HasNamedMod("Demo", "missing") {
		t.Fatal("unexpected match for missing mod")
	}
}

func TestHasNamedModRejectsEmptyInput(t *testing.T) {
	setupModsTestVersionsDir(t)
	if HasNamedMod("", "levilamina") {
		t.Fatal("empty instance name must not match")
	}
	if HasNamedMod("Demo", "") {
		t.Fatal("empty target name must not match")
	}
}

func TestHasNamedModPreservesManifestNameWhitespaceSemantics(t *testing.T) {
	versionsDir := setupModsTestVersionsDir(t)
	modDir := filepath.Join(versionsDir, "Demo", "mods", "spaced")
	if err := os.MkdirAll(modDir, 0o755); err != nil {
		t.Fatalf("mkdir mod dir: %v", err)
	}
	if err := os.WriteFile(
		filepath.Join(modDir, "manifest.json"),
		[]byte(`{"name":" LeviLamina "}`),
		0o644,
	); err != nil {
		t.Fatalf("write manifest: %v", err)
	}

	if HasNamedMod("Demo", "levilamina") {
		t.Fatal("manifest name whitespace must not be normalized")
	}
}

func TestHasNamedModIgnoresInvalidManifest(t *testing.T) {
	versionsDir := setupModsTestVersionsDir(t)
	modDir := filepath.Join(versionsDir, "Demo", "mods", "invalid")
	if err := os.MkdirAll(modDir, 0o755); err != nil {
		t.Fatalf("mkdir mod dir: %v", err)
	}
	if err := os.WriteFile(
		filepath.Join(modDir, "manifest.json"),
		[]byte(`{"name":`),
		0o644,
	); err != nil {
		t.Fatalf("write manifest: %v", err)
	}

	if HasNamedMod("Demo", "levilamina") {
		t.Fatal("invalid manifest must not match")
	}
}

func TestImportZipToModsValidatesManifestBeforeWriting(t *testing.T) {
	tests := []struct {
		name      string
		files     map[string]string
		wantError string
	}{
		{
			name: "malformed manifest",
			files: map[string]string{
				"Broken/manifest.json": `{"name":`,
				"Broken/mod.dll":       "dll",
			},
			wantError: "ERR_INVALID_MANIFEST",
		},
		{
			name: "missing required field",
			files: map[string]string{
				"Broken/manifest.json": `{"name":"Broken","entry":"mod.dll","version":"1.0.0"}`,
				"Broken/mod.dll":       "dll",
			},
			wantError: "ERR_INVALID_MANIFEST",
		},
		{
			name: "unsafe entry path",
			files: map[string]string{
				"Broken/manifest.json": `{"name":"Broken","entry":"../mod.dll","version":"1.0.0","type":"preload-native"}`,
				"mod.dll":              "dll",
			},
			wantError: "ERR_INVALID_MANIFEST",
		},
		{
			name: "missing entry file",
			files: map[string]string{
				"Broken/manifest.json": `{"name":"Broken","entry":"mod.dll","version":"1.0.0","type":"preload-native"}`,
			},
			wantError: "ERR_MANIFEST_ENTRY_NOT_FOUND",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			versionsDir := setupModsTestVersionsDir(t)
			got := ImportZipToMods("Demo", makeModsTestZip(t, tc.files), false)
			if got != tc.wantError {
				t.Fatalf("ImportZipToMods() = %q, want %q", got, tc.wantError)
			}

			modsDir := filepath.Join(versionsDir, "Demo", "mods")
			entries, err := os.ReadDir(modsDir)
			if err != nil {
				t.Fatalf("read mods dir: %v", err)
			}
			if len(entries) != 0 {
				t.Fatalf("invalid archive wrote files: %v", entries)
			}
		})
	}
}

func TestImportZipToModsImportsValidRootAndNestedManifests(t *testing.T) {
	tests := []struct {
		name       string
		files      map[string]string
		wantFolder string
		wantName   string
	}{
		{
			name: "nested manifest",
			files: map[string]string{
				"Nested/manifest.json": `{"name":"Display Name","entry":"bin/mod.dll","version":"1.0.0","type":"preload-native"}`,
				"Nested/bin/mod.dll":   "dll",
			},
			wantFolder: "Nested",
			wantName:   "Display Name",
		},
		{
			name: "root manifest uses manifest name",
			files: map[string]string{
				"manifest.json": `{"name":"Root Mod","entry":"mod.dll","version":"1.0.0","type":"preload-native"}`,
				"mod.dll":       "dll",
			},
			wantFolder: "Root Mod",
			wantName:   "Root Mod",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			versionsDir := setupModsTestVersionsDir(t)
			if got := ImportZipToMods("Demo", makeModsTestZip(t, tc.files), false); got != "" {
				t.Fatalf("unexpected error code: %q", got)
			}

			target := filepath.Join(versionsDir, "Demo", "mods", tc.wantFolder)
			if _, err := os.Stat(filepath.Join(target, "manifest.json")); err != nil {
				t.Fatalf("stat imported manifest: %v", err)
			}
			if got := GetMods("Demo"); len(got) != 1 || got[0].Name != tc.wantName || got[0].Folder != tc.wantFolder {
				t.Fatalf("imported mod is not correctly listed: %+v", got)
			}
		})
	}
}

func TestImportZipToModsInvalidOverwritePreservesExistingMod(t *testing.T) {
	versionsDir := setupModsTestVersionsDir(t)
	target := filepath.Join(versionsDir, "Demo", "mods", "Existing")
	if err := os.MkdirAll(target, 0o755); err != nil {
		t.Fatalf("mkdir existing mod: %v", err)
	}
	markerPath := filepath.Join(target, "keep.txt")
	if err := os.WriteFile(markerPath, []byte("original"), 0o644); err != nil {
		t.Fatalf("write marker: %v", err)
	}

	data := makeModsTestZip(t, map[string]string{
		"Existing/manifest.json": `{"name":`,
		"Existing/mod.dll":       "dll",
	})
	if got := ImportZipToMods("Demo", data, true); got != "ERR_INVALID_MANIFEST" {
		t.Fatalf("ImportZipToMods() = %q, want ERR_INVALID_MANIFEST", got)
	}

	content, err := os.ReadFile(markerPath)
	if err != nil {
		t.Fatalf("read preserved marker: %v", err)
	}
	if string(content) != "original" {
		t.Fatalf("marker content = %q, want original", content)
	}
}

func TestImportZipToModsValidOverwriteReplacesExistingMod(t *testing.T) {
	versionsDir := setupModsTestVersionsDir(t)
	target := filepath.Join(versionsDir, "Demo", "mods", "Existing")
	if err := os.MkdirAll(target, 0o755); err != nil {
		t.Fatalf("mkdir existing mod: %v", err)
	}
	markerPath := filepath.Join(target, "old.txt")
	if err := os.WriteFile(markerPath, []byte("old"), 0o644); err != nil {
		t.Fatalf("write old marker: %v", err)
	}

	data := makeModsTestZip(t, map[string]string{
		"Existing/manifest.json": `{"name":"Existing","entry":"mod.dll","version":"2.0.0","type":"preload-native"}`,
		"Existing/mod.dll":       "new",
	})
	if got := ImportZipToMods("Demo", data, true); got != "" {
		t.Fatalf("unexpected error code: %q", got)
	}

	if _, err := os.Stat(markerPath); !os.IsNotExist(err) {
		t.Fatalf("old marker should have been removed, stat err=%v", err)
	}
	content, err := os.ReadFile(filepath.Join(target, "mod.dll"))
	if err != nil {
		t.Fatalf("read imported entry: %v", err)
	}
	if string(content) != "new" {
		t.Fatalf("entry content = %q, want new", content)
	}
}

func TestImportZipToModsRejectsDuplicateManifests(t *testing.T) {
	const validManifest = `{"name":"Existing","entry":"mod.dll","version":"1.0.0","type":"preload-native"}`
	for _, prefix := range []string{"", "Existing/"} {
		for _, duplicate := range []string{"manifest.json", "MANIFEST.JSON", "./manifest.json", "manifest.json."} {
			for _, overwrite := range []bool{false, true} {
				mode := "new"
				if overwrite {
					mode = "overwrite"
				}
				t.Run(prefix+duplicate+"/"+mode, func(t *testing.T) {
					versionsDir := setupModsTestVersionsDir(t)
					if overwrite {
						original := makeModsTestZip(t, map[string]string{
							"Existing/manifest.json": validManifest,
							"Existing/mod.dll":       "original",
						})
						if got := ImportZipToMods("Demo", original, false); got != "" {
							t.Fatalf("import original mod: %q", got)
						}
					}

					// ZIP archives can contain repeated names. Keep the invalid manifest
					// after both the valid manifest and its entry to exercise the full scan.
					var buffer bytes.Buffer
					writer := zip.NewWriter(&buffer)
					for _, file := range []struct{ name, content string }{
						{prefix + "manifest.json", validManifest},
						{prefix + "mod.dll", "replacement"},
						{prefix + duplicate, `{"name":`},
					} {
						entry, err := writer.Create(file.name)
						if err != nil {
							t.Fatalf("create zip entry: %v", err)
						}
						if _, err := entry.Write([]byte(file.content)); err != nil {
							t.Fatalf("write zip entry: %v", err)
						}
					}
					if err := writer.Close(); err != nil {
						t.Fatalf("close zip: %v", err)
					}

					got := ImportZipToMods("Demo", buffer.Bytes(), overwrite)
					if got != "ERR_INVALID_MANIFEST" {
						t.Errorf("ImportZipToMods() = %q, want ERR_INVALID_MANIFEST", got)
					}
					modsDir := filepath.Join(versionsDir, "Demo", "mods")
					entries, err := os.ReadDir(modsDir)
					if err != nil {
						t.Fatalf("read mods dir: %v", err)
					}
					if !overwrite {
						if len(entries) != 0 {
							t.Fatalf("invalid archive wrote files: %v", entries)
						}
						return
					}
					if len(entries) != 1 || entries[0].Name() != "Existing" {
						t.Fatalf("invalid overwrite changed mods directory: %v", entries)
					}
					for name, want := range map[string]string{
						"manifest.json": validManifest,
						"mod.dll":       "original",
					} {
						content, err := os.ReadFile(filepath.Join(modsDir, "Existing", name))
						if err != nil || string(content) != want {
							t.Errorf("original %s changed: content=%q, err=%v", name, content, err)
						}
					}
					if got := GetMods("Demo"); len(got) != 1 || got[0].Name != "Existing" {
						t.Fatalf("original mod is no longer listed: %+v", got)
					}
				})
			}
		}
	}
}

func TestImportZipToModsPicksModManifestAmongBundledPacks(t *testing.T) {
	const modManifest = `{"name":"BedrockServerClientInterface","entry":"BSCI.dll","version":"1.0.0","type":"preload-native"}`
	const packManifest = `{"format_version":2,"header":{"name":"BSCI Pack","uuid":"00000000-0000-0000-0000-000000000001","version":[1,0,0]},"modules":[{"type":"resources","uuid":"00000000-0000-0000-0000-000000000002","version":[1,0,0]}]}`
	tests := []struct {
		name       string
		files      []modsTestZipFile
		wantFolder string
		wantFiles  []string
	}{
		{
			// Layout from issue #288: the resource pack manifest precedes the mod manifest.
			name: "pack nested inside mod folder listed first",
			files: []modsTestZipFile{
				{"BSCI/resource_packs/rp/manifest.json", packManifest},
				{"BSCI/resource_packs/rp/textures/a.png", "png"},
				{"BSCI/manifest.json", modManifest},
				{"BSCI/BSCI.dll", "dll"},
			},
			wantFolder: "BSCI",
			wantFiles: []string{
				"manifest.json",
				"BSCI.dll",
				"resource_packs/rp/manifest.json",
				"resource_packs/rp/textures/a.png",
			},
		},
		{
			name: "pack manifest at root and mod in subfolder",
			files: []modsTestZipFile{
				{"manifest.json", packManifest},
				{"BSCI/manifest.json", modManifest},
				{"BSCI/BSCI.dll", "dll"},
			},
			wantFolder: "BSCI",
			wantFiles:  []string{"manifest.json", "BSCI.dll"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			versionsDir := setupModsTestVersionsDir(t)
			if got := ImportZipToMods("Demo", makeOrderedModsTestZip(t, tc.files), false); got != "" {
				t.Fatalf("unexpected error code: %q", got)
			}
			target := filepath.Join(versionsDir, "Demo", "mods", tc.wantFolder)
			for _, name := range tc.wantFiles {
				if _, err := os.Stat(filepath.Join(target, filepath.FromSlash(name))); err != nil {
					t.Errorf("stat imported %s: %v", name, err)
				}
			}
			if got := readModsTestManifest(t, filepath.Join(target, "manifest.json")); got.Name != "BedrockServerClientInterface" {
				t.Fatalf("imported manifest name = %q", got.Name)
			}
			if got := GetMods("Demo"); len(got) != 1 || got[0].Folder != tc.wantFolder || got[0].Name != "BedrockServerClientInterface" {
				t.Fatalf("imported mod is not correctly listed: %+v", got)
			}
		})
	}
}

func TestImportZipToModsRejectsArchiveWithOnlyPackManifest(t *testing.T) {
	const packManifest = `{"format_version":2,"header":{"name":"Pack","uuid":"00000000-0000-0000-0000-000000000001","version":[1,0,0]}}`
	versionsDir := setupModsTestVersionsDir(t)
	data := makeOrderedModsTestZip(t, []modsTestZipFile{
		{"rp/manifest.json", packManifest},
		{"rp/textures/a.png", "png"},
	})
	if got := ImportZipToMods("Demo", data, false); got != "ERR_INVALID_MANIFEST" {
		t.Fatalf("ImportZipToMods() = %q, want ERR_INVALID_MANIFEST", got)
	}
	entries, err := os.ReadDir(filepath.Join(versionsDir, "Demo", "mods"))
	if err != nil {
		t.Fatalf("read mods dir: %v", err)
	}
	if len(entries) != 0 {
		t.Fatalf("invalid archive wrote files: %v", entries)
	}
}

func TestImportZipToModsRejectsIncompleteShallowerModManifest(t *testing.T) {
	setupModsTestVersionsDir(t)
	data := makeOrderedModsTestZip(t, []modsTestZipFile{
		{"MyMod/manifest.json", `{"name":"MyMod","entry":"MyMod.dll","version":"1.0.0"}`},
		{"MyMod/MyMod.dll", "dll"},
		{"MyMod/deps/Helper/manifest.json", `{"name":"Helper","entry":"Helper.dll","version":"1.0.0","type":"preload-native"}`},
		{"MyMod/deps/Helper/Helper.dll", "dll"},
	})
	if got := ImportZipToMods("Demo", data, false); got != "ERR_INVALID_MANIFEST" {
		t.Fatalf("ImportZipToMods() = %q, want ERR_INVALID_MANIFEST", got)
	}
}

type modsTestZipFile struct{ name, content string }

func makeOrderedModsTestZip(t *testing.T, files []modsTestZipFile) []byte {
	t.Helper()
	var buffer bytes.Buffer
	writer := zip.NewWriter(&buffer)
	for _, file := range files {
		entry, err := writer.Create(file.name)
		if err != nil {
			t.Fatalf("create zip entry %q: %v", file.name, err)
		}
		if _, err := entry.Write([]byte(file.content)); err != nil {
			t.Fatalf("write zip entry %q: %v", file.name, err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close zip: %v", err)
	}
	return buffer.Bytes()
}

func makeModsTestZip(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buffer bytes.Buffer
	writer := zip.NewWriter(&buffer)
	for name, content := range files {
		entry, err := writer.Create(name)
		if err != nil {
			t.Fatalf("create zip entry %q: %v", name, err)
		}
		if _, err := entry.Write([]byte(content)); err != nil {
			t.Fatalf("write zip entry %q: %v", name, err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close zip: %v", err)
	}
	return buffer.Bytes()
}

func readModsTestManifest(t *testing.T, path string) types.ModManifestJson {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read manifest: %v", err)
	}
	var manifest types.ModManifestJson
	if err := json.Unmarshal(data, &manifest); err != nil {
		t.Fatalf("unmarshal manifest: %v", err)
	}
	return manifest
}

func setupModsTestVersionsDir(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	apppath.SetBaseRootOverride(filepath.Join(root, "base"))
	t.Cleanup(func() {
		apppath.SetBaseRootOverride("")
	})
	versionsDir, err := apppath.InstancesDir()
	if err != nil {
		t.Fatalf("resolve versions dir: %v", err)
	}
	return versionsDir
}

func TestImportDllToModsRejectsNamesOutsideMods(t *testing.T) {
	versionsDir := setupModsTestVersionsDir(t)
	if err := os.MkdirAll(filepath.Join(versionsDir, "T1", "mods"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"../../evil", `..\..\evil`, "..", "a/b", `C:evil`} {
		if got := ImportDllToMods("T1", "T.dll", []byte("dll"), name, "", "", true); got != "ERR_INVALID_NAME" {
			t.Fatalf("ImportDllToMods(name %q) = %q, want ERR_INVALID_NAME", name, got)
		}
	}
	if _, err := os.Stat(filepath.Join(versionsDir, "evil")); !os.IsNotExist(err) {
		t.Fatalf("a mod was written outside mods: %v", err)
	}
}

func TestImportDllToModsWithManifestWritesTheFilledManifest(t *testing.T) {
	versionsDir := setupModsTestVersionsDir(t)
	manifest := types.ModManifestJson{Name: " Tweaks ", Entry: "ignored.dll", Version: "1.2.0", Type: "native", Author: " Steve "}
	if got := ImportDllToModsWithManifest("T1", "Tweaks.dll", []byte("dll"), manifest, false); got != "" {
		t.Fatalf("import = %q", got)
	}
	b, err := os.ReadFile(filepath.Join(versionsDir, "T1", "mods", "Tweaks", "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	var written types.ModManifestJson
	if err := json.Unmarshal(b, &written); err != nil {
		t.Fatal(err)
	}
	want := types.ModManifestJson{Name: "Tweaks", Entry: "Tweaks.dll", Version: "1.2.0", Type: "native", Author: "Steve"}
	if written != want {
		t.Fatalf("manifest = %+v, want %+v", written, want)
	}
	if got := ImportDllToModsWithManifest("T1", "Tweaks.dll", []byte("dll"), manifest, false); got != "ERR_DUPLICATE_FOLDER" {
		t.Fatalf("second import = %q, want ERR_DUPLICATE_FOLDER", got)
	}
}

func TestGetModsIncludesEnabledState(t *testing.T) {
	root := filepath.Join(setupModsTestVersionsDir(t), "Test", "mods")
	for _, folder := range []string{"enabled", "disabled", "both"} {
		dir := filepath.Join(root, folder)
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		for _, file := range []string{"manifest.json", "manifest.json.close"} {
			if (folder == "enabled" && file == "manifest.json.close") || (folder == "disabled" && file == "manifest.json") {
				continue
			}
			if err := os.WriteFile(filepath.Join(dir, file), []byte(`{"name":"Test","version":"1.0.0","type":"native","entry":"test.dll"}`), 0644); err != nil {
				t.Fatal(err)
			}
		}
	}
	mods := GetMods("Test")
	if len(mods) != 3 {
		t.Fatal(mods)
	}
	for _, mod := range mods {
		if mod.Enabled != IsModEnabled("Test", mod.Folder) || mod.Enabled != (mod.Folder == "enabled") {
			t.Fatalf("incorrect state for %v", mod)
		}
	}
}
