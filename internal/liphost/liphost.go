// Package liphost is what github.com/LiteLDev/lip/sdk/go knows of the system of
// LeviLauncher.
package liphost

import (
	"net/http"
	"path/filepath"
	"runtime"

	lip "github.com/LiteLDev/lip/sdk/go"
	"github.com/liteldev/LeviLauncher/internal/apppath"
	"github.com/liteldev/LeviLauncher/internal/httpx"
)

// PackagesDirName is the package cache directory below LeviLauncher's cache directory.
const PackagesDirName = "Packages"

// PackageCacheDir returns the download cache directory for packages
// (<LeviLauncher cache>/Packages).
func PackageCacheDir() string {
	return filepath.Join(apppath.CacheDir(), PackagesDirName)
}

// HostPlatform returns the .NET runtime identifier that LeviLauncher installs
// client packages for: always "win-x64" on macOS (Wine) and Windows x64.
func HostPlatform() string {
	switch runtime.GOOS {
	case "darwin":
		return "win-x64"
	case "windows":
		switch runtime.GOARCH {
		case "arm64":
			return "win-arm64"
		default:
			return "win-x64"
		}
	default:
		return "linux-x64"
	}
}

// NewEnvironment is the lip.Environment of LeviLauncher. Empty cacheDir defaults
// to PackageCacheDir(); nil transport defaults to httpx.DefaultClient().Transport.
func NewEnvironment(cacheDir string, transport http.RoundTripper) lip.Environment {
	if cacheDir == "" {
		cacheDir = PackageCacheDir()
	}
	if transport == nil {
		transport = httpx.DefaultClient().Transport
	}
	return lip.Environment{
		AppName:   "LeviLauncher",
		UserAgent: httpx.UserAgent(),
		CacheDir:  cacheDir,
		Transport: transport,
	}
}
