package pkgmgr

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	lip "github.com/LiteLDev/lip/sdk/go"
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
// a mirror would suit the region.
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
		dir := t.TempDir()
		eng, err := openSDK(t.Context(), dir, logReporter{})
		if err != nil {
			t.Fatal(err)
		}
		_, err = eng.Plan(t.Context(), dir, []string{"github.com/example/none@1.0.0"}, false)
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
		dir := t.TempDir()
		eng, err := openSDK(t.Context(), dir, logReporter{})
		if err != nil {
			t.Fatal(err)
		}
		err = eng.Install(t.Context(), dir, []string{src}, lip.OperationOptions{})
		// The hook command fails, so the installation fails exactly when it runs.
		if (err != nil) != on {
			t.Errorf("run_hooks = %v: Install = %v", on, err)
		}
	}
}

func TestUnreadableConfigChangesNothing(t *testing.T) {
	useTempConfig(t)
	if err := os.WriteFile(apppath.ConfigPath(), []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	recordEvents(t)
	state := useFakeEngine(t)
	dir := t.TempDir()
	if err := InstallPackages(t.Context(), dir, []string{"example.com/a"}); err == nil || len(state.calls) != 0 {
		t.Errorf("InstallPackages = %v, calls %+v; want an error before any call", err, state.calls)
	}
	if _, err := ListPackageStates(t.Context(), dir); err != nil {
		t.Errorf("ListPackageStates = %v", err)
	}
}
