package pkgmgr

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/LiteLDev/lip/sdk/go/engine"
	"github.com/liteldev/LeviLauncher/internal/apppath"
	"github.com/liteldev/LeviLauncher/internal/config"
)

func useTempConfig(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("APPDATA", filepath.Join(dir, "roaming"))
	t.Setenv("LOCALAPPDATA", filepath.Join(dir, "local"))
	config.Forget()
	t.Cleanup(config.Forget)
	if err := os.MkdirAll(apppath.ConfigDir(), 0o755); err != nil {
		t.Fatal(err)
	}
}

// With mirrors off and no proxy saved, GitHub is reached directly even where
// the SDK would choose a mirror by region.
func TestMirrorsOffReachGitHubDirectly(t *testing.T) {
	useTempConfig(t)
	t.Setenv("LANG", "zh_CN.UTF-8")
	oldMirror, oldTransport := mirrorEnabled, engineTransport
	t.Cleanup(func() { mirrorEnabled, engineTransport = oldMirror, oldTransport })
	hosts := make(chan string, 64)
	engineTransport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		select {
		case hosts <- r.URL.Host:
		default:
		}
		return nil, errors.New("offline")
	})

	for enabled, want := range map[bool]string{false: "github.com", true: "gh-proxy.org"} {
		for len(hosts) > 0 {
			<-hosts
		}
		mirrorEnabled = func() bool { return enabled }
		eng, err := openSDK(t.Context(), t.TempDir(), logReporter{})
		if err != nil {
			t.Fatal(err)
		}
		_, err = eng.Plan(t.Context(), []string{"github.com/example/none@1.0.0"}, false)
		eng.Close()
		if err == nil || len(hosts) == 0 {
			t.Fatalf("mirrors %v: err = %v, %d requests", enabled, err, len(hosts))
		}
		if got := <-hosts; got != want {
			t.Errorf("mirrors %v: asked %s, want %s", enabled, got, want)
		}
	}
}

func TestRunHooksSettingReachesTheEngine(t *testing.T) {
	useTempConfig(t)
	src := t.TempDir()
	const manifest = `format = 4
id = "example.com/hooked"
version = "1.0.0"
[[variants.""]]
side = "client"
platform = "win-x64"
hooks = { post_install = ["exit 1"] }
[[variants."".assets]]
type = "self"
place = [{src = "data", dest = "data"}]
`
	if err := errors.Join(os.WriteFile(filepath.Join(src, "lip.toml"), []byte(manifest), 0o644),
		os.WriteFile(filepath.Join(src, "data"), []byte("x"), 0o644)); err != nil {
		t.Fatal(err)
	}
	for _, on := range []bool{false, true} {
		if err := config.Update(func(c *config.AppConfig) { c.RunHooks = &on }); err != nil {
			t.Fatal(err)
		}
		eng, err := openSDK(t.Context(), t.TempDir(), logReporter{})
		if err != nil {
			t.Fatal(err)
		}
		err = eng.Install(t.Context(), []string{src}, engine.OperationOptions{})
		eng.Close()
		// The hook command fails, so the installation fails exactly when it runs.
		if (err != nil) != on {
			t.Errorf("run_hooks = %v: Install = %v", on, err)
		}
	}
}
