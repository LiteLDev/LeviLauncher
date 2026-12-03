package mcservice

import (
	"archive/zip"
	"context"
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/liteldev/LeviLauncher/internal/pkgcore/pkgmodel"
	"github.com/liteldev/LeviLauncher/internal/pkgmgr"
)

// toothFileName is the package file of format 3 and earlier.
const toothFileName = "tooth.json"

// IsPackageFileName reports whether a file name is that of a package file
// (any .toml file, read as a lip.toml, or a tooth.json of format 3 and
// earlier), compared ignoring case.
func IsPackageFileName(name string) bool {
	return strings.EqualFold(filepath.Ext(name), ".toml") || strings.EqualFold(name, toothFileName)
}

// ZipIsPackage reports whether a ZIP archive is a package: it has a package
// file at its root.
func ZipIsPackage(path string) bool {
	r, err := zip.OpenReader(path)
	if err != nil {
		return false
	}
	defer r.Close()
	for _, f := range r.File {
		if f.Name == pkgmodel.PackageFileName || f.Name == toothFileName {
			return true
		}
	}
	return false
}

func dirIsPackage(dir string) bool {
	for _, name := range []string{pkgmodel.PackageFileName, toothFileName} {
		if info, err := os.Stat(filepath.Join(dir, name)); err == nil && !info.IsDir() {
			return true
		}
	}
	return false
}

// localPackageArgument is the package argument of a local package: a ZIP
// archive with a package file at its root, a directory with one, a local
// package file (a .toml file, read as the lip.toml of a package whose
// assets are all downloaded), or a tooth.json, which names its directory.
// The error is an error code.
func localPackageArgument(path string) (string, string) {
	path = strings.TrimSpace(path)
	if path == "" {
		return "", "ERR_PKG_LOCAL_NOT_FOUND"
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", "ERR_PKG_LOCAL_NOT_FOUND"
	}
	info, err := os.Stat(abs)
	if err != nil {
		return "", "ERR_PKG_LOCAL_NOT_FOUND"
	}
	switch {
	case info.IsDir():
		if dirIsPackage(abs) {
			return abs, ""
		}
	case strings.EqualFold(filepath.Ext(abs), ".toml"):
		return abs, ""
	case strings.EqualFold(filepath.Base(abs), toothFileName):
		return filepath.Dir(abs), ""
	case strings.EqualFold(filepath.Ext(abs), ".zip"):
		if ZipIsPackage(abs) {
			return abs, ""
		}
	}
	return "", "ERR_PKG_LOCAL_NOT_A_PACKAGE"
}

// InstallLocalPackage installs a package from the local file system into an
// instance: a ZIP archive with lip.toml (or tooth.json) at its root, a
// directory with one, or a .toml package file itself. An explicitly installed
// package of the same identity is replaced by it.
func InstallLocalPackage(ctx context.Context, targetName string, path string) string {
	arg, code := localPackageArgument(path)
	if code != "" {
		return code
	}
	targetDir, code := pkgResolveTargetDir(targetName)
	if code != "" {
		return code
	}
	err := pkgInstallPackages(ctx, targetDir, []string{arg})
	if err != nil && pkgmgr.IsAlreadyExplicitlyInstalled(err) {
		err = pkgUpdatePackages(ctx, targetDir, []string{arg})
	}
	if err != nil {
		log.Printf("InstallLocalPackage: installing %s into %s failed: %s", arg, targetName, pkgmgr.ErrorMessage(err))
		return pkgmgr.ErrorResult("ERR_PKG_INSTALL_FAILED", err)
	}
	return ""
}
