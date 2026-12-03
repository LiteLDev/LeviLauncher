// Package dirs holds where the package manager keeps its files outside the
// workspaces: its download cache, inside LeviLauncher's own cache directory.
package dirs

import (
	"path/filepath"

	"github.com/liteldev/LeviLauncher/internal/apppath"
)

// PackagesDirName is the package cache below LeviLauncher's cache directory.
const PackagesDirName = "Packages"

// CacheDir is the package cache (downloaded archives and git objects), data
// that can be deleted without losing anything: <LeviLauncher cache>\Packages.
func CacheDir() string { return filepath.Join(apppath.CacheDir(), PackagesDirName) }
