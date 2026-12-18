// Package liphost implements the host interfaces of github.com/LiteLDev/lip/sdk/go
// for LeviLauncher.
package liphost

import (
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/LiteLDev/lip/sdk/go/host"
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

type environment struct {
	cacheDir  string
	transport http.RoundTripper
	platform  string
}

func (e environment) AppName() string   { return "LeviLauncher" }
func (e environment) UserAgent() string { return httpx.UserAgent() }
func (e environment) Platform() string {
	if e.platform != "" {
		return e.platform
	}
	return HostPlatform()
}
func (e environment) ConfigDir() string { return apppath.BaseRoot() }
func (e environment) CacheDir() string {
	if e.cacheDir != "" {
		return e.cacheDir
	}
	return PackageCacheDir()
}
func (e environment) DataDir() string  { return apppath.BaseRoot() }
func (e environment) StateDir() string { return apppath.BaseRoot() }
func (e environment) TimeZone() string {
	name, _ := time.Now().Zone()
	return name
}
func (e environment) Locales() []string {
	var out []string
	for _, k := range []string{"LC_ALL", "LC_MESSAGES", "LANG", "LANGUAGE"} {
		if v := os.Getenv(k); v != "" {
			out = append(out, v)
		}
	}
	return out
}
func (e environment) ProxyFor(u *url.URL) (*url.URL, error) {
	return http.ProxyFromEnvironment(&http.Request{URL: u})
}
func (e environment) GetEnv(name string) (string, bool) { return os.LookupEnv(name) }
func (e environment) Transport() http.RoundTripper {
	if e.transport != nil {
		return e.transport
	}
	return httpx.DefaultClient().Transport
}

// NewEnvironment creates a host.Environment backed by LeviLauncher's paths and
// HTTP transport. Empty cacheDir defaults to PackageCacheDir(); nil transport
// defaults to httpx.DefaultClient().Transport.
func NewEnvironment(cacheDir string, transport http.RoundTripper) host.Environment {
	return environment{cacheDir: cacheDir, transport: transport}
}

// DefaultHost returns a host.Host configured for LeviLauncher's shared cache
// and HTTP transport (used by catalog and general SDK calls).
func DefaultHost() host.Host {
	return host.Host{
		Environment: NewEnvironment(PackageCacheDir(), httpx.DefaultClient().Transport),
	}
}

// CatalogHost returns a host.Host whose cache directory is LeviLauncher's
// catalog cache directory.
func CatalogHost(cacheDir string, transport http.RoundTripper) host.Host {
	if cacheDir == "" {
		cacheDir = filepath.Join(apppath.CacheDir(), "ModIndex")
	}
	return host.Host{
		Environment: NewEnvironment(cacheDir, transport),
	}
}

// SchemaHost returns a host.Host whose cache directory is apppath.SchemasDir()
// for modconfig JSON Schema downloads.
func SchemaHost() host.Host {
	return host.Host{
		Environment: NewEnvironment(apppath.SchemasDir(), httpx.DefaultClient().Transport),
	}
}
