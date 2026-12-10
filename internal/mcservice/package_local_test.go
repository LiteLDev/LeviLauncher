package mcservice

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/liteldev/LeviLauncher/internal/pkgcore/engine"
	"github.com/liteldev/LeviLauncher/internal/pkgmgr"
)

func writeZip(t *testing.T, path string, files map[string]string) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	for name, content := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		w.Write([]byte(content))
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	f.Close()
}

func TestLocalPackageArgument(t *testing.T) {
	dir := t.TempDir()
	pkgZip := filepath.Join(dir, "pkg.zip")
	writeZip(t, pkgZip, map[string]string{"lip.toml": "format = 4", "a.dll": "x"})
	legacyZip := filepath.Join(dir, "legacy.ZIP")
	writeZip(t, legacyZip, map[string]string{"tooth.json": "{}"})
	modZip := filepath.Join(dir, "mod.zip")
	writeZip(t, modZip, map[string]string{"manifest.json": "{}"})
	nestedZip := filepath.Join(dir, "nested.zip")
	writeZip(t, nestedZip, map[string]string{"pkg/lip.toml": "format = 4"})
	pkgDir := filepath.Join(dir, "src")
	os.MkdirAll(pkgDir, 0o755)
	os.WriteFile(filepath.Join(pkgDir, "lip.toml"), []byte("format = 4"), 0o644)
	legacyDir := filepath.Join(dir, "legacy")
	os.MkdirAll(legacyDir, 0o755)
	os.WriteFile(filepath.Join(legacyDir, "tooth.json"), []byte("{}"), 0o644)
	plainDir := filepath.Join(dir, "plain")
	os.MkdirAll(plainDir, 0o755)
	// lip.toml named the way some archivers write it is still at the root.
	dotZip := filepath.Join(dir, "dot.zip")
	writeZip(t, dotZip, map[string]string{"./lip.toml": "format = 4"})
	// A .mcmod LeviMC package installs like a .zip one; a .mcmod mod is no
	// package.
	pkgMcmod := filepath.Join(dir, "pkg.MCMOD")
	writeZip(t, pkgMcmod, map[string]string{"lip.toml": "format = 4", "a.dll": "x"})
	modMcmod := filepath.Join(dir, "mod.mcmod")
	writeZip(t, modMcmod, map[string]string{"manifest.json": "{}"})
	// A .mcmodpack must be a modpack.
	modpackToml := "format = 4\nid = \"modpack.local/p\"\nversion = \"1.0.0\"\n" +
		"[[variants.\"\"]]\nside = \"client\"\nplatform = \"win-x64\"\n" +
		"[variants.\"\".deps]\n\"@modpack\" = \"*\"\n\"github.com/LiteLDev/minecraft\" = \"1.21.130\"\n"
	modpack := filepath.Join(dir, "pack.mcmodpack")
	writeZip(t, modpack, map[string]string{"lip.toml": modpackToml})
	legacyModpack := filepath.Join(dir, "legacy.mcmodpack")
	writeZip(t, legacyModpack, map[string]string{"lip.toml": strings.Replace(modpackToml, "\"github.com/LiteLDev/minecraft\" = \"1.21.130\"\n", "", 1)})
	notModpack := filepath.Join(dir, "plain.mcmodpack")
	writeZip(t, notModpack, map[string]string{"lip.toml": "format = 4"})
	noLipModpack := filepath.Join(dir, "nolip.mcmodpack")
	writeZip(t, noLipModpack, map[string]string{"manifest.json": "{}"})
	notZipModpack := filepath.Join(dir, "text.mcmodpack")
	os.WriteFile(notZipModpack, []byte("not a zip"), 0o644)

	for _, tc := range []struct{ in, want, code string }{
		{pkgZip, pkgZip, ""},
		{legacyZip, "", "ERR_PKG_LOCAL_NOT_A_PACKAGE"},
		{filepath.Join(pkgDir, "lip.toml"), filepath.Join(pkgDir, "lip.toml"), ""},
		{filepath.Join(legacyDir, "tooth.json"), "", "ERR_PKG_LOCAL_NOT_A_PACKAGE"},
		{legacyDir, "", "ERR_PKG_LOCAL_NOT_A_PACKAGE"},
		{pkgDir, pkgDir, ""},
		{modZip, "", "ERR_PKG_LOCAL_NOT_A_PACKAGE"},
		{nestedZip, "", "ERR_PKG_LOCAL_NOT_A_PACKAGE"},
		{plainDir, "", "ERR_PKG_LOCAL_NOT_A_PACKAGE"},
		{dotZip, dotZip, ""},
		{pkgMcmod, pkgMcmod, ""},
		{modMcmod, "", "ERR_PKG_LOCAL_NOT_A_PACKAGE"},
		{modpack, modpack, ""},
		{notModpack, "", "ERR_NOT_A_MODPACK"},
		{legacyModpack, "", "ERR_NOT_A_MODPACK"},
		{noLipModpack, "", "ERR_NOT_A_MODPACK"},
		{notZipModpack, "", "ERR_NOT_A_MODPACK"},
		{filepath.Join(dir, "missing.mcmodpack"), "", "ERR_PKG_LOCAL_NOT_FOUND"},
		{filepath.Join(dir, "missing.zip"), "", "ERR_PKG_LOCAL_NOT_FOUND"},
		{"  ", "", "ERR_PKG_LOCAL_NOT_FOUND"},
	} {
		got, code := localPackageArgument(tc.in)
		if got != tc.want || code != tc.code {
			t.Errorf("localPackageArgument(%q) = %q, %q; want %q, %q", tc.in, got, code, tc.want, tc.code)
		}
	}
}

func TestInstallLocalPackageInstallsThenUpdatesAnExplicitOne(t *testing.T) {
	restoreLeviLaminaTestDeps(t)
	versionsDir := setupLeviLaminaTestVersionsDir(t)
	targetDir := filepath.Join(versionsDir, "Demo")
	os.MkdirAll(targetDir, 0o755)
	pkgResolveTargetDir = resolvePackageTargetDir
	src := filepath.Join(t.TempDir(), "pkg")
	os.MkdirAll(src, 0o755)
	os.WriteFile(filepath.Join(src, "lip.toml"), []byte("format = 4"), 0o644)

	var installed, updated []string
	pkgInstallPackages = func(_ context.Context, workDir string, packages []string) error {
		if workDir != targetDir {
			t.Fatalf("work dir %q", workDir)
		}
		installed = packages
		return nil
	}
	pkgUpdatePackages = func(_ context.Context, _ string, packages []string) error {
		updated = packages
		return nil
	}
	if got := InstallLocalPackage(context.Background(), "Demo", filepath.Join(src, "lip.toml")); got != "" {
		t.Fatalf("code %q", got)
	}
	if !reflect.DeepEqual(installed, []string{filepath.Join(src, "lip.toml")}) || updated != nil {
		t.Fatalf("installed %v, updated %v", installed, updated)
	}

	pkgInstallPackages = func(context.Context, string, []string) error {
		return fmt.Errorf("package is already explicitly installed. %w", engine.ErrAlreadyExplicitlyInstalled)
	}
	if got := InstallLocalPackage(context.Background(), "Demo", src); got != "" {
		t.Fatalf("code %q", got)
	}
	if !reflect.DeepEqual(updated, []string{src}) {
		t.Fatalf("updated %v", updated)
	}

	pkgInstallPackages = func(context.Context, string, []string) error { return errors.New("boom") }
	if got := InstallLocalPackage(context.Background(), "Demo", src); got == "" || got[:len("ERR_PKG_INSTALL_FAILED")] != "ERR_PKG_INSTALL_FAILED" {
		t.Fatalf("code %q", got)
	}
}

func TestDeleteModUsesRecordedPackageOwnership(t *testing.T) {
	id := "github.com/WZY/RocksSimpleStorage"
	ws := &fakePackageWorkspace{states: map[string]pkgmgr.PackageInstallState{
		pkgmgr.PackageKey(id): {ID: id, Identity: id, Installed: true, ExplicitInstalled: true, Folders: []string{"RocksStorage"}},
	}, postStates: map[string]pkgmgr.PackageInstallState{}}
	useFakePackageWorkspace(t, ws)
	if got := DeleteMod(context.Background(), "Demo", "rocksstorage"); got != "" {
		t.Fatalf("delete: %s", got)
	}
	if !reflect.DeepEqual(ws.calls, []string{"uninstall"}) || !reflect.DeepEqual(ws.args, [][]string{{id}}) {
		t.Fatalf("calls %v args %v", ws.calls, ws.args)
	}
}

func TestDeleteModDoesNotDeleteRequiredPackage(t *testing.T) {
	id := "github.com/WZY/RocksSimpleStorage"
	ws := &fakePackageWorkspace{states: map[string]pkgmgr.PackageInstallState{
		pkgmgr.PackageKey(id): {ID: id, Identity: id, Installed: true, Folders: []string{"RocksStorage"}},
	}}
	useFakePackageWorkspace(t, ws)
	if got := DeleteMod(context.Background(), "Demo", "RocksStorage"); got != "ERR_PKG_REQUIRED_BY_DEPENDENTS" {
		t.Fatalf("delete: %s", got)
	}
	if len(ws.calls) != 0 {
		t.Fatalf("unexpected calls %v", ws.calls)
	}
}

func TestLocalPackageDeleteAndReinstall(t *testing.T) {
	restoreLeviLaminaTestDeps(t)
	versions := setupLeviLaminaTestVersionsDir(t)
	if err := os.MkdirAll(filepath.Join(versions, "Demo"), 0755); err != nil {
		t.Fatal(err)
	}
	pkgResolveTargetDir = func(string) (string, string) { return filepath.Join(versions, "Demo"), "" }
	archive := filepath.Join(t.TempDir(), "mod.zip")
	writeZip(t, archive, map[string]string{
		"lip.toml": `format = 4
					 id = "github.com/example/localmod"
					 version = "1.0.0"
					 [info]
					 name = "LocalMod"
					 [[variants.""]]
					 side = "server"
					 platform = "win-x64"
					 [[variants."".assets]]
					 type = "self"
					 place = [{ src = "LocalMod/", dest = "mods/LocalMod/" }]
					 [[variants.""]]
					 side = "client"
					 platform = "win-x64"
					 [[variants."".assets]]
					 type = "self"
					 place = [{ src = "LocalMod/", dest = "mods/LocalMod/" }]`,
		"LocalMod/manifest.json": `{"name":"LocalMod","entry":"mod.dll","version":"1.0.0","type":"native"}`,
		"LocalMod/mod.dll":       "test",
	})
	ctx := context.Background()
	modfile := filepath.Join(versions, "Demo", "mods", "LocalMod", "mod.dll")
	if code := InstallLocalPackage(ctx, "Demo", archive); code != "" {
		t.Fatalf("install: %s", code)
	}
	if _, err := os.Stat(modfile); err != nil {
		t.Fatalf("first install: %v", err)
	}
	if code := DeleteMod(ctx, "Demo", "LocalMod"); code != "" {
		t.Fatalf("delete: %s", code)
	}
	if _, err := os.Stat(modfile); !os.IsNotExist(err) {
		t.Fatalf("file after delete: %v", err)
	}
	if code := InstallLocalPackage(ctx, "Demo", archive); code != "" {
		t.Fatalf("reinstall: %s", code)
	}
	if _, err := os.Stat(modfile); err != nil {
		t.Fatalf("reinstall: %v", err)
	}
}

func TestInstallLocalPackageFromMcmod(t *testing.T) {
	// A LeviMC package shipped as .mcmod used to fail with
	// ERR_PKG_LOCAL_NOT_A_PACKAGE.
	restoreLeviLaminaTestDeps(t)
	versions := setupLeviLaminaTestVersionsDir(t)
	if err := os.MkdirAll(filepath.Join(versions, "Demo"), 0755); err != nil {
		t.Fatal(err)
	}
	pkgResolveTargetDir = func(string) (string, string) { return filepath.Join(versions, "Demo"), "" }
	archive := filepath.Join(t.TempDir(), "LocalMod.mcmod")
	writeZip(t, archive, map[string]string{
		"lip.toml": `format = 4
					 id = "github.com/example/localmod"
					 version = "1.0.0"
					 [[variants.""]]
					 side = "client"
					 platform = "win-x64"
					 [[variants."".assets]]
					 type = "self"
					 place = [{ src = "LocalMod/", dest = "mods/LocalMod/" }]`,
		"LocalMod/manifest.json": `{"name":"LocalMod","entry":"mod.dll","version":"1.0.0","type":"native"}`,
		"LocalMod/mod.dll":       "test",
	})
	if code := InstallLocalPackage(context.Background(), "Demo", archive); code != "" {
		t.Fatalf("install: %s", code)
	}
	if _, err := os.Stat(filepath.Join(versions, "Demo", "mods", "LocalMod", "mod.dll")); err != nil {
		t.Fatalf("install: %v", err)
	}
}

func TestDeleteModStopsWhenPackageStateUnavailable(t *testing.T) {
	restorePackageQueryDeps(t)
	pkgResolveTargetDir = func(string) (string, string) { return t.TempDir(), "" }
	pkgListPackageStates = func(context.Context, string) (map[string]pkgmgr.PackageInstallState, error) {
		return nil, errors.New("unavailable")
	}
	if got := DeleteMod(context.Background(), "Demo", "LocalMod"); !strings.HasPrefix(got, "ERR_PKG_QUERY_FAILED") {
		t.Fatalf("delete: %s", got)
	}
}
