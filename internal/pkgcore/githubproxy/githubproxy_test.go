package githubproxy

import "testing"

func TestRewrite(t *testing.T) {
	for _, tc := range []struct{ proxy, in, want string }{
		{"https://gh-proxy.org/https://github.com", "https://github.com/A/B.git", "https://gh-proxy.org/https://github.com/A/B.git"},
		{"https://gh-proxy.org", "https://github.com/A/B.git", "https://gh-proxy.org/https://github.com/A/B.git"},
		{"https://gh-proxy.org/", "https://github.com/A/B.git", "https://gh-proxy.org/https://github.com/A/B.git"},
		{"https://p.example/github.com", "https://GitHub.com/A/B.git", "https://p.example/https://GitHub.com/A/B.git"},
		{"https://p.example/HTTPS://GITHUB.COM/", "https://github.com/A", "https://p.example/https://github.com/A"},
		{"https://p.example/gh", "https://objects.githubusercontent.com/x?a=1", "https://p.example/gh/https://objects.githubusercontent.com/x?a=1"},
		{"https://p.example", "https://api.github.com/repos/A/B", "https://p.example/https://api.github.com/repos/A/B"},
		{"", "https://github.com/A/B.git", ""},
		{"https://p.example", "https://example.com/A/B.git", ""},
		{"https://p.example", "http://github.com/A/B.git", ""},
		{"https://p.example", "https://notgithub.com/A", ""},
		{"https://github.com", "https://github.com/A", ""},
	} {
		got, ok := Rewrite(tc.proxy, tc.in)
		if got != tc.want || ok != (tc.want != "") {
			t.Errorf("Rewrite(%q, %q) = %q, %v; want %q", tc.proxy, tc.in, got, ok, tc.want)
		}
	}
}
