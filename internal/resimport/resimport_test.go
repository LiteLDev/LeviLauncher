package resimport

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/liteldev/LeviLauncher/internal/types"
)

const (
	modManifest    = `{"name":"Tweaks","entry":"Tweaks.dll","version":"1.0.0","type":"native"}`
	brokenManifest = `{"name":"Tweaks","entry":"Tweaks.dll"}`
	rpManifest     = `{"format_version":2,"header":{"name":"RP","uuid":"11111111-1111-1111-1111-111111111111","version":[1,0,0]},"modules":[{"type":"resources","uuid":"22222222-2222-2222-2222-222222222222","version":[1,0,0]}]}`
	bpManifest     = `{"format_version":2,"header":{"name":"BP","uuid":"33333333-3333-3333-3333-333333333333","version":[1,0,0]},"modules":[{"type":"data","uuid":"44444444-4444-4444-4444-444444444444","version":[1,0,0]}]}`
	skinManifest   = `{"format_version":1,"header":{"name":"Skins","uuid":"55555555-5555-5555-5555-555555555555","version":[1,0,0]},"modules":[{"type":"skin_pack","uuid":"66666666-6666-6666-6666-666666666666","version":[1,0,0]}]}`
)

func zipBytes(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func writeZip(t *testing.T, p string, files map[string]string) string {
	t.Helper()
	if err := os.WriteFile(p, zipBytes(t, files), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func writeDir(t *testing.T, dir string, files map[string]string) string {
	t.Helper()
	for name, body := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestClassifyArchivesAndDirectories(t *testing.T) {
	nestedSkin := string(zipBytes(t, map[string]string{"manifest.json": skinManifest}))
	cases := []struct {
		name  string
		files map[string]string
		kind  types.ImportKind
		skin  bool
		err   string
	}{
		{"levimc over mod", map[string]string{"lip.toml": "format = 4", "manifest.json": modManifest, "Tweaks.dll": "x"}, types.ImportKindLeviMC, false, ""},
		{"tooth is not a package", map[string]string{"tooth.json": "{}"}, types.ImportKindUnsupported, false, ErrUnsupported},
		{"mod with bundled pack", map[string]string{"Tweaks/manifest.json": modManifest, "Tweaks/Tweaks.dll": "x", "Tweaks/rp/manifest.json": rpManifest}, types.ImportKindMod, false, ""},
		{"broken mod stays a mod", map[string]string{"manifest.json": brokenManifest, "rp/manifest.json": rpManifest}, types.ImportKindMod, false, "ERR_INVALID_MANIFEST"},
		{"world", map[string]string{"MyWorld/level.dat": "x", "MyWorld/db/CURRENT": "x"}, types.ImportKindWorld, false, ""},
		{"single pack", map[string]string{"RP/manifest.json": rpManifest}, types.ImportKindPack, false, ""},
		{"skin pack", map[string]string{"manifest.json": skinManifest}, types.ImportKindPack, true, ""},
		{"addon", map[string]string{"RP/manifest.json": rpManifest, "BP/manifest.json": bpManifest}, types.ImportKindAddon, false, ""},
		{"addon with nested skin", map[string]string{"s.mcpack": nestedSkin}, types.ImportKindAddon, true, ""},
		{"nothing", map[string]string{"readme.txt": "x"}, types.ImportKindUnsupported, false, ErrUnsupported},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			for _, p := range []string{
				writeZip(t, filepath.Join(root, "a.zip"), tc.files),
				writeDir(t, filepath.Join(root, "dir"), tc.files),
			} {
				got := Classify(p)
				if got.Kind != tc.kind || got.Skin != tc.skin || got.Err != tc.err {
					t.Errorf("Classify(%s) = %+v; want kind %q skin %v err %q", filepath.Base(p), got, tc.kind, tc.skin, tc.err)
				}
			}
		})
	}
}

func TestClassifyByExtension(t *testing.T) {
	root := t.TempDir()
	cases := []struct {
		file string
		data []byte
		kind types.ImportKind
		skin bool
		err  string
	}{
		{"w.MCWORLD", zipBytes(t, map[string]string{"level.dat": "x"}), types.ImportKindWorld, false, ""},
		{"s.mcpack", zipBytes(t, map[string]string{"manifest.json": skinManifest}), types.ImportKindPack, true, ""},
		{"a.mcaddon", zipBytes(t, map[string]string{"RP/manifest.json": rpManifest}), types.ImportKindAddon, false, ""},
		{"m.mcmod", zipBytes(t, map[string]string{"manifest.json": modManifest, "Tweaks.dll": "x"}), types.ImportKindMod, false, ""},
		{"p.mcmod", zipBytes(t, map[string]string{"lip.toml": "format = 4"}), types.ImportKindLeviMC, false, ""},
		{"bad.mcmod", zipBytes(t, map[string]string{"manifest.json": rpManifest}), types.ImportKindMod, false, "ERR_INVALID_MANIFEST"},
		{"lip.toml", []byte("format = 4"), types.ImportKindLeviMC, false, ""},
		{"Tweaks.dll", []byte("x"), types.ImportKindDll, false, ""},
		{"tooth.json", []byte("{}"), types.ImportKindUnsupported, false, ErrUnsupported},
		{"x.txt", []byte("x"), types.ImportKindUnsupported, false, ErrUnsupported},
	}
	for _, tc := range cases {
		p := filepath.Join(root, tc.file)
		if err := os.WriteFile(p, tc.data, 0o644); err != nil {
			t.Fatal(err)
		}
		got := Classify(p)
		if got.Kind != tc.kind || got.Skin != tc.skin || got.Err != tc.err || got.Name != tc.file {
			t.Errorf("Classify(%s) = %+v; want kind %q skin %v err %q", tc.file, got, tc.kind, tc.skin, tc.err)
		}
	}
	if got := Classify(filepath.Join(root, "missing.zip")); got.Err != "ERR_FILE_NOT_FOUND" {
		t.Errorf("missing file: %+v", got)
	}
}

func TestLoadPacksDirectory(t *testing.T) {
	dir := writeDir(t, t.TempDir(), map[string]string{"RP/manifest.json": rpManifest})
	data, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil || len(zr.File) != 1 || zr.File[0].Name != "RP/manifest.json" {
		t.Fatalf("Load(dir) = %v, %v", zr, err)
	}
}

func TestClassifyModpack(t *testing.T) {
	dir := t.TempDir()
	entry := "[[variants.\"\"]]\nside = \"client\"\nplatform = \"win-x64\"\n"
	head := "format = 4\nid = \"modpack.local/p\"\nversion = \"1.0.0\"\n"
	pack := writeZip(t, filepath.Join(dir, "pack.zip"), map[string]string{
		"lip.toml": head + entry + "[variants.\"\".deps]\n\"@modpack\" = \"*\"\n\"github.com/LiteLDev/LeviLamina\" = \"1.9.3\"\n"})
	plain := writeZip(t, filepath.Join(dir, "plain.zip"), map[string]string{"lip.toml": head + entry})
	if item := Classify(pack); item.Kind != types.ImportKindLeviMC || !item.Modpack {
		t.Errorf("modpack: %+v", item)
	}
	if item := Classify(plain); item.Kind != types.ImportKindLeviMC || item.Modpack {
		t.Errorf("package: %+v", item)
	}
}
