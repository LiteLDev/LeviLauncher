package pkgmgr

import (
	"errors"
	"fmt"
	"strings"
	"testing"
)

func setProxyConfig(t *testing.T, override string, mirror bool) {
	t.Helper()
	oldOverride, oldMirror := githubProxyOverride, mirrorEnabled
	githubProxyOverride = func() string { return override }
	mirrorEnabled = func() bool { return mirror }
	t.Cleanup(func() {
		githubProxyOverride = oldOverride
		mirrorEnabled = oldMirror
	})
}

func TestProxySelection(t *testing.T) {
	tests := []struct {
		name          string
		override      string
		mirror        bool
		wantEffective string
		wantDisplayed string
	}{
		{name: "override wins outside China", override: "https://proxy.example", mirror: false, wantEffective: "https://proxy.example", wantDisplayed: "https://proxy.example"},
		{name: "override wins with mirror", override: " https://proxy.example ", mirror: true, wantEffective: "https://proxy.example", wantDisplayed: "https://proxy.example"},
		{name: "mirror uses default", override: "", mirror: true, wantEffective: defaultGithubProxy, wantDisplayed: defaultGithubProxy},
		{name: "no mirror goes direct", override: "", mirror: false, wantEffective: "", wantDisplayed: defaultGithubProxy},
		{name: "saved bare gh-proxy completed", override: "https://gh-proxy.org", mirror: true, wantEffective: "https://gh-proxy.org/https://github.com", wantDisplayed: "https://gh-proxy.org/https://github.com"},
		{name: "saved bare ghproxy.vip completed", override: "https://ghproxy.vip/", mirror: false, wantEffective: "https://ghproxy.vip/https://github.com", wantDisplayed: "https://ghproxy.vip/https://github.com"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			setProxyConfig(t, tt.override, tt.mirror)
			if got := EffectiveGithubProxy(); got != tt.wantEffective {
				t.Fatalf("EffectiveGithubProxy() = %q, want %q", got, tt.wantEffective)
			}
			if got := GithubProxy(); got != tt.wantDisplayed {
				t.Fatalf("GithubProxy() = %q, want %q", got, tt.wantDisplayed)
			}
		})
	}
}

func TestNormalizeGithubProxy(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    string
		wantErr bool
	}{
		{name: "empty restores default", input: "  ", want: defaultGithubProxy},
		{name: "https url", input: "https://github.bibk.top", want: "https://github.bibk.top"},
		{name: "trailing slashes trimmed", input: "https://example.com/proxy///", want: "https://example.com/proxy"},
		{name: "http url allowed", input: "http://127.0.0.1:8080", want: "http://127.0.0.1:8080"},
		{name: "missing scheme", input: "github.bibk.top", wantErr: true},
		{name: "unsupported scheme", input: "ftp://example.com", wantErr: true},
		{name: "missing host", input: "https://", wantErr: true},
		{name: "bare gh-proxy completed", input: "https://gh-proxy.org", want: "https://gh-proxy.org/https://github.com"},
		{name: "bare gh-proxy subdomain completed", input: "https://v4.gh-proxy.org/", want: "https://v4.gh-proxy.org/https://github.com"},
		{name: "complete gh-proxy kept", input: "https://hk.gh-proxy.org/https://github.com/", want: "https://hk.gh-proxy.org/https://github.com"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := normalizeGithubProxy(tt.input)
			if tt.wantErr {
				if code := extractErrCode(err); err == nil || code != "ERR_PKG_INVALID_GITHUB_PROXY" {
					t.Fatalf("normalizeGithubProxy(%q) = %q, %v; want ERR_PKG_INVALID_GITHUB_PROXY", tt.input, got, err)
				}
				return
			}
			if err != nil || got != tt.want {
				t.Fatalf("normalizeGithubProxy(%q) = %q, %v; want %q", tt.input, got, err, tt.want)
			}
		})
	}
}

func TestSetGithubProxyRejectsInvalid(t *testing.T) {
	if code := SetGithubProxy("ftp://x"); code != "ERR_PKG_INVALID_GITHUB_PROXY" {
		t.Fatalf("got %q", code)
	}
}

func TestErrorCode(t *testing.T) {
	tests := []struct {
		err  error
		want string
	}{
		{nil, ""},
		{fmt.Errorf("ERR_PKG_CACHE_CLEAN_FAILED: %w", errors.New("boom")), "ERR_PKG_CACHE_CLEAN_FAILED"},
		{errors.New("ERR_PKG_NOT_INSTALLED"), "ERR_PKG_NOT_INSTALLED"},
		{errors.New("Package 'x' is already explicitly installed"), "ERR_LEVILAMINA_INSTALL_FAILED"},
		{errors.New(""), "ERR_LEVILAMINA_INSTALL_FAILED"},
	}
	for _, tt := range tests {
		if got := ErrorCode(tt.err); got != tt.want {
			t.Fatalf("ErrorCode(%v) = %q, want %q", tt.err, got, tt.want)
		}
	}
}

func TestErrorResultCarriesTheEngineMessage(t *testing.T) {
	if got := ErrorResult("ERR_X", nil); got != "ERR_X" {
		t.Fatalf("nil error: got %q", got)
	}
	got := ErrorResult("ERR_X", errors.New("network down"))
	if !strings.HasPrefix(got, "ERR_X: ") || !strings.Contains(got, "network down") {
		t.Fatalf("got %q", got)
	}
}

func TestCompleteGithubProxy(t *testing.T) {
	tests := []struct{ in, want string }{
		{"https://gh-proxy.org", "https://gh-proxy.org/https://github.com"},
		{"https://gh-proxy.org/", "https://gh-proxy.org/https://github.com"},
		{"https://V4.GH-Proxy.org", "https://V4.GH-Proxy.org/https://github.com"},
		{"https://ghproxy.vip", "https://ghproxy.vip/https://github.com"},
		{"https://gh-proxy.org/https://github.com", "https://gh-proxy.org/https://github.com"},
		{"https://gh-proxy.org/custom", "https://gh-proxy.org/custom"},
		{"https://github.bibk.top", "https://github.bibk.top"},
		{"https://notgh-proxy.org", "https://notgh-proxy.org"},
		{"https://gh-proxy.org.evil.example", "https://gh-proxy.org.evil.example"},
		{"https://gh.bibk.top", "https://gh.bibk.top/https://github.com"},
		{"", ""},
	}
	for _, tt := range tests {
		if got := completeGithubProxy(tt.in); got != tt.want {
			t.Errorf("completeGithubProxy(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}
