package fetch

import "github.com/liteldev/LeviLauncher/internal/pkgcore/githubproxy"

// RewriteGithub is the URL of a GitHub request sent through the github_proxy
// proxy (githubproxy.Rewrite). It returns rawURL and false when no proxy
// applies. Download candidates are then [proxied, rawURL].
func RewriteGithub(proxy, rawURL string) (string, bool) {
	if proxied, ok := githubproxy.Rewrite(proxy, rawURL); ok {
		return proxied, true
	}
	return rawURL, false
}
