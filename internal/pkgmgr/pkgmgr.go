// Package pkgmgr adapts the package engine (internal/pkgcore) to the
// launcher: it runs package operations per instance directory, forwards
// engine reports as package_task_* events and exposes package states keyed by
// package id. Workspaces follow the LeviMC package protocol (lip.toml
// packages, .lip/state.json) on the client side.
package pkgmgr

import (
	"fmt"
	"net/url"
	"strings"

	"github.com/liteldev/LeviLauncher/internal/config"
	"github.com/liteldev/LeviLauncher/internal/eventsink"
	"github.com/liteldev/LeviLauncher/internal/utils"
)

const defaultGithubProxy = "https://gh-proxy.org/https://github.com"

// emitEvent sends an application event; replaced in tests.
var emitEvent = func(event string, data any) {
	eventsink.Emit(event, data)
}

// Proxy configuration sources; replaced in tests.
var (
	githubProxyOverride = config.GetGithubProxyOverride
	mirrorEnabled       = utils.IsMirrorEnabled
)

// configuredGithubProxy is the proxy the user chose in the launcher, or
// "" when none was saved.
func configuredGithubProxy() string {
	return completeGithubProxy(strings.TrimSpace(githubProxyOverride()))
}

// fullURLProxyHosts are GitHub proxies that take the whole GitHub URL after
// their own (https://gh-proxy.org/https://github.com/owner/repo). The reference implementation only
// appends a request's path to the proxy, so these must be configured with
// "/https://github.com"; without it they answer 404 (gh-proxy.org) or 400
// (ghproxy.vip).
var fullURLProxyHosts = []string{"gh-proxy.org", "ghproxy.vip", "gh.bibk.top"}

const githubOrigin = "https://github.com"

// completeGithubProxy adds "/https://github.com" to a bare full-URL proxy
// (such as "https://gh-proxy.org", the form earlier launcher versions
// offered and saved) so that the reference implementation's path rewrite reaches GitHub through it.
// Any other proxy is returned unchanged.
func completeGithubProxy(proxy string) string {
	parsed, err := url.Parse(proxy)
	if err != nil || parsed.Host == "" || strings.Trim(parsed.Path, "/") != "" ||
		parsed.RawQuery != "" || parsed.Fragment != "" {
		return proxy
	}
	host := strings.ToLower(parsed.Hostname())
	for _, h := range fullURLProxyHosts {
		if host == h || strings.HasSuffix(host, "."+h) {
			return strings.TrimRight(proxy, "/") + "/" + githubOrigin
		}
	}
	return proxy
}

// GithubProxy returns the GitHub proxy shown in the launcher settings (only
// while mirrors are enabled): the configured proxy, otherwise the built-in
// default. It matches EffectiveGithubProxy whenever mirrors are enabled.
func GithubProxy() string {
	if proxy := configuredGithubProxy(); proxy != "" {
		return proxy
	}
	return defaultGithubProxy
}

// EffectiveGithubProxy returns the proxy the engine uses for GitHub URLs:
// the launcher's setting, then the built-in default when mirrors are
// enabled. Otherwise GitHub is reached directly.
func EffectiveGithubProxy() string {
	if proxy := configuredGithubProxy(); proxy != "" {
		return proxy
	}
	if mirrorEnabled() {
		return defaultGithubProxy
	}
	return ""
}

func normalizeGithubProxy(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return defaultGithubProxy, nil
	}

	parsed, err := url.Parse(trimmed)
	if err != nil || !parsed.IsAbs() || parsed.Host == "" {
		return "", fmt.Errorf("ERR_PKG_INVALID_GITHUB_PROXY")
	}
	if !strings.EqualFold(parsed.Scheme, "http") && !strings.EqualFold(parsed.Scheme, "https") {
		return "", fmt.Errorf("ERR_PKG_INVALID_GITHUB_PROXY")
	}

	parsed.Path = strings.TrimRight(parsed.Path, "/")
	parsed.RawPath = ""
	return completeGithubProxy(parsed.String()), nil
}

// SetGithubProxy validates and persists the GitHub proxy. It applies to the
// next package operation.
func SetGithubProxy(raw string) string {
	normalized, err := normalizeGithubProxy(raw)
	if err != nil {
		return extractErrCode(err)
	}
	if err := config.Update(func(c *config.AppConfig) { c.GithubProxy = normalized }); err != nil {
		return "ERR_WRITE_FILE"
	}
	return ""
}

func extractErrCode(err error) string {
	if err == nil {
		return ""
	}
	msg := strings.TrimSpace(err.Error())
	if msg == "" {
		return "ERR_LEVILAMINA_INSTALL_FAILED"
	}
	if idx := strings.Index(msg, ":"); idx > 0 {
		head := strings.TrimSpace(msg[:idx])
		if strings.HasPrefix(head, "ERR_") {
			return head
		}
	}
	if strings.HasPrefix(msg, "ERR_") {
		return msg
	}
	return "ERR_LEVILAMINA_INSTALL_FAILED"
}

// ErrorCode extracts the leading "ERR_X" code of err, defaulting to
// ERR_LEVILAMINA_INSTALL_FAILED.
func ErrorCode(err error) string {
	return extractErrCode(err)
}

// ErrorResult is the result string handed to the GUI for a failed package
// operation: code, then the reference implementation's full message for err (the failure, its causes
// and its "hint:" lines, as the reference implementation prints them), so the launcher can explain
// the failure instead of showing a bare code. Without a message it is just
// code.
func ErrorResult(code string, err error) string {
	msg := strings.TrimSpace(formatEngineError(err))
	if msg == "" {
		return code
	}
	return code + ": " + msg
}
