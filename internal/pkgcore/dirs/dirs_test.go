package dirs

import (
	"path/filepath"
	"testing"

	"github.com/liteldev/LeviLauncher/internal/apppath"
)

func TestCacheDirIsInsideTheLauncherCache(t *testing.T) {
	if got, want := CacheDir(), filepath.Join(apppath.CacheDir(), "Packages"); got != want {
		t.Fatalf("CacheDir() = %q, want %q", got, want)
	}
}
