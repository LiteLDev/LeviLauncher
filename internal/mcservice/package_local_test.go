package mcservice

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/liteldev/LeviLauncher/internal/pkgcore/engine"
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
