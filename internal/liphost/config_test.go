package liphost

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	lipconfig "github.com/LiteLDev/lip/sdk/go/config"
	"github.com/LiteLDev/lip/sdk/go/host"
	"github.com/liteldev/LeviLauncher/internal/apppath"
	"github.com/liteldev/LeviLauncher/internal/config"
)

func useTempConfig(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("APPDATA", filepath.Join(dir, "roaming"))
	t.Setenv("LOCALAPPDATA", filepath.Join(dir, "local"))
	config.Forget()
	t.Cleanup(config.Forget)
	if err := os.MkdirAll(apppath.ConfigDir(), 0o755); err != nil {
		t.Fatal(err)
	}
	return apppath.ConfigPath()
}

func TestConfigProviderIsConfigJSON(t *testing.T) {
	useTempConfig(t)
	ctx := context.Background()
	p := NewConfigProvider()

	if values, err := p.List(ctx, nil); err != nil || len(values) != 0 {
		t.Fatalf("List of an empty config = %v, %v", values, err)
	}
	if err := p.Set(ctx, nil, lipconfig.GithubProxy, "https://proxy.example"); err != nil {
		t.Fatal(err)
	}
	if err := p.Set(ctx, nil, lipconfig.RunHooks, "false"); err != nil {
		t.Fatal(err)
	}
	if config.GetGithubProxyOverride() != "https://proxy.example" || config.GetRunHooks() {
		t.Fatalf("the launcher's settings: proxy %q, run_hooks %v", config.GetGithubProxyOverride(), config.GetRunHooks())
	}
	for key, want := range map[string]string{lipconfig.GithubProxy: "https://proxy.example", lipconfig.RunHooks: "false"} {
		if v, err := p.Get(ctx, nil, key); err != nil || v == nil || *v != want {
			t.Errorf("Get(%s) = %v, %v; want %q", key, v, err, want)
		}
		if err := p.Delete(ctx, nil, key); err != nil {
			t.Fatal(err)
		}
		if v, err := p.Get(ctx, nil, key); err != nil || v != nil {
			t.Errorf("Get(%s) after Delete = %v, %v", key, v, err)
		}
	}
	if config.GetGithubProxyOverride() != "" || !config.GetRunHooks() {
		t.Fatal("Delete did not restore the defaults of the launcher")
	}
}

func TestConfigProviderRefusesWhatTheLauncherDoesNotStore(t *testing.T) {
	useTempConfig(t)
	ctx := context.Background()
	p := NewConfigProvider()
	workspace := t.TempDir()

	for _, tc := range []struct {
		workspace  *string
		key, value string
	}{
		{nil, lipconfig.Language, "en"},
		{nil, lipconfig.GithubProxy, ""},
		{&workspace, lipconfig.Restart, "never"},
		{&workspace, lipconfig.GithubProxy, "https://proxy.example"},
	} {
		if err := p.Set(ctx, tc.workspace, tc.key, tc.value); err == nil {
			t.Errorf("Set(%s) succeeded", tc.key)
		}
		if v, err := p.Get(ctx, tc.workspace, tc.key); err != nil || v != nil {
			t.Errorf("Get(%s) = %v, %v; want unset", tc.key, v, err)
		}
		if err := p.Delete(ctx, tc.workspace, tc.key); err != nil {
			t.Errorf("Delete(%s): %v", tc.key, err)
		}
	}
}

func TestConfigProviderThroughTheSDK(t *testing.T) {
	useTempConfig(t)
	store := lipconfig.Open(host.Host{ConfigProvider: NewConfigProvider()}, nil)
	if err := store.Set(t.Context(), lipconfig.ScopeUser, lipconfig.GithubProxy, "https://proxy.example/"); err != nil {
		t.Fatal(err)
	}
	if got := config.GetGithubProxyOverride(); strings.TrimRight(got, "/") != "https://proxy.example" {
		t.Fatalf("config.json has %q", got)
	}
}

func TestConfigProviderReportsAnUnreadableConfig(t *testing.T) {
	path := useTempConfig(t)
	if err := os.WriteFile(path, []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := NewConfigProvider().Get(t.Context(), nil, lipconfig.RunHooks); err == nil {
		t.Fatal("an unreadable config.json counted as unset")
	}
}
