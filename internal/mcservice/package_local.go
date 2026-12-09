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
	"github.com/liteldev/LeviLauncher/internal/resimport"
)

// IsPackageFileName reports whether a file name is that of a package file:
// any .toml file, read as a lip.toml, compared ignoring case.
func IsPackageFileName(name string) bool {
	return strings.EqualFold(filepath.Ext(name), ".toml")
}

// ZipIsPackage reports whether a ZIP archive (a .zip, .mcmod or .mcmodpack
// file) is a package: it has lip.toml at its root.
func ZipIsPackage(path string) bool {
	r, err := zip.OpenReader(path)
	if err != nil {
		return false
	}
	defer r.Close()
	return ZipReaderIsPackage(&r.Reader)
}

// ZipReaderIsPackage reports whether an open ZIP archive has lip.toml at its
// root, recognising entry names as import does (resimport.ArchiveIsLeviMC).
func ZipReaderIsPackage(r *zip.Reader) bool {
	return resimport.ArchiveIsLeviMC(r)
}

// DirIsPackage reports whether a directory has lip.toml at its root.
func DirIsPackage(dir string) bool {
	info, err := os.Stat(filepath.Join(dir, pkgmodel.PackageFileName))
	return err == nil && !info.IsDir()
}

// localPackageArgument is the package argument of a local package: a ZIP
// archive (.zip, .mcmod or .mcmodpack) with lip.toml at its root, a
// directory with one, or a local package file (a .toml file, read as the
// lip.toml of a package whose assets are all downloaded). A .mcmodpack file
// must be a modpack (resimport.IsMcmodpack), else the error is
// ERR_NOT_A_MODPACK. The error is an error code.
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
		if DirIsPackage(abs) {
			return abs, ""
		}
	case strings.EqualFold(filepath.Ext(abs), ".toml"):
		return abs, ""
	case strings.EqualFold(filepath.Ext(abs), ".mcmodpack"):
		if ZipIsPackage(abs) && resimport.IsMcmodpack(abs) {
			return abs, ""
		}
		return "", resimport.ErrNotAModpack
	case strings.EqualFold(filepath.Ext(abs), ".zip"), strings.EqualFold(filepath.Ext(abs), ".mcmod"):
		if ZipIsPackage(abs) {
			return abs, ""
		}
	}
	return "", "ERR_PKG_LOCAL_NOT_A_PACKAGE"
}

// InstallLocalPackage installs a package from the local file system into an
// instance: a ZIP archive (.zip, .mcmod or a .mcmodpack modpack) with
// lip.toml at its root, a directory with one, or a .toml package file
// itself; or a mod, pack, add-on or world (a .mcmod, .mcpack, .mcaddon,
// .mcworld or .zip file, or a folder) as its content package of
// levimc.internal (installLocalContent). An explicitly installed package of
// the same identity is replaced by it.
func InstallLocalPackage(ctx context.Context, targetName string, path string) string {
	return InstallLocalPackageFor(ctx, targetName, "", path)
}

// InstallLocalPackageFor is InstallLocalPackage whose worlds go to the
// worlds of player ("" for the player the instance's layout picks).
func InstallLocalPackageFor(ctx context.Context, targetName, player, path string) string {
	arg, code := localPackageArgument(path)
	if isNotAPackage(code) {
		return installLocalContent(ctx, targetName, player, path)
	}
	if code != "" {
		return code
	}
	targetDir, code := pkgResolveTargetDir(targetName)
	if code != "" {
		return code
	}
	return installArgument(pkgmgr.WithPlayer(ctx, player), targetName, targetDir, arg)
}

// installArgument installs a local package argument into the instance
// targetDir, replacing an explicitly installed package of its identity. The
// error is an error code.
func installArgument(ctx context.Context, targetName, targetDir, arg string) string {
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
