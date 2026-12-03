// Package githubproxy is the github_proxy setting: a URI that a GitHub
// request is sent through, as the URI followed by the whole URL of the
// request (e.g. "https://gh-proxy.org/https://github.com/owner/repo.git").
// An empty value is no proxy.
package githubproxy

import (
	"net/url"
	"strings"
)

// endings are endings of a github_proxy value that it is read without, so
// that a value written for the URL of a request without its host still
// works.
var endings = []string{"/https://github.com", "/github.com"}

// IsGithub reports whether a request to rawURL is a GitHub request: an HTTPS
// request whose host is github.com, or ends with .github.com or
// .githubusercontent.com.
func IsGithub(rawURL string) bool {
	u, err := url.Parse(rawURL)
	if err != nil || !strings.EqualFold(u.Scheme, "https") {
		return false
	}
	host := strings.ToLower(u.Hostname())
	return host == "github.com" || strings.HasSuffix(host, ".github.com") ||
		strings.HasSuffix(host, ".githubusercontent.com")
}

// Prefix is what the URL of a request is appended to: the value of the
// proxy, without a trailing "/" and an ending of endings, followed by "/".
func Prefix(proxy string) string {
	value := strings.TrimSuffix(strings.TrimSpace(proxy), "/")
	for _, ending := range endings {
		if len(value) >= len(ending) && strings.EqualFold(value[len(value)-len(ending):], ending) {
			value = value[:len(value)-len(ending)]
			break
		}
	}
	return value + "/"
}

// Rewrite is the URL of a GitHub request sent through the proxy; false when
// no proxy applies: proxy is empty, the request is not a GitHub request, or
// the result is the request's own URL.
func Rewrite(proxy, rawURL string) (string, bool) {
	if strings.TrimSpace(proxy) == "" || !IsGithub(rawURL) {
		return "", false
	}
	prefix := Prefix(proxy)
	// A value that is only an ending, such as "https://github.com", names
	// no proxy.
	if u, err := url.Parse(prefix); err == nil && u.IsAbs() && u.Host == "" {
		return "", false
	}
	proxied := prefix + rawURL
	if proxied == rawURL {
		return "", false
	}
	return proxied, true
}
