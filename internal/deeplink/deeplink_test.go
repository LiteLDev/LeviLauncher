package deeplink

import (
	"strings"
	"testing"
)

func TestParseAccepts(t *testing.T) {
	for _, tc := range []struct {
		name string
		raw  string
		want Request
	}{
		{"latest", "levimc://install/github.com/LiteLDev/Arke",
			Request{Action: "install", ModulePath: "github.com/LiteLDev/Arke"}},
		{"version", "levimc://install/github.com/LiteLDev/Arke?version=0.1.6",
			Request{Action: "install", ModulePath: "github.com/LiteLDev/Arke", Version: "0.1.6"}},
		{"version and variant", "levimc://install/github.com/LiteLDev/LegacyScriptEngine?version=0.17.0-rc.1&variant=lua",
			Request{Action: "install", ModulePath: "github.com/LiteLDev/LegacyScriptEngine", Version: "0.17.0-rc.1", Variant: "lua"}},
		{"nested variant", "levimc://install/github.com/a/b?variant=client/lua",
			Request{Action: "install", ModulePath: "github.com/a/b", Variant: "client/lua"}},
		{"build metadata", "levimc://install/github.com/a/b?version=1.0.0%2Bbuild.5",
			Request{Action: "install", ModulePath: "github.com/a/b", Version: "1.0.0+build.5"}},
		{"literal plus kept", "levimc://install/github.com/a/b?version=1.0.0+build.5",
			Request{Action: "install", ModulePath: "github.com/a/b", Version: "1.0.0+build.5"}},
		{"trailing slash", "levimc://install/github.com/LiteLDev/Arke/?version=0.1.6",
			Request{Action: "install", ModulePath: "github.com/LiteLDev/Arke", Version: "0.1.6"}},
		{"percent-encoded path", "levimc://install/github.com%2FLiteLDev%2FArke",
			Request{Action: "install", ModulePath: "github.com/LiteLDev/Arke"}},
		{"percent-encoded letters", "levimc://install/github.com/LiteLDev/%41rke",
			Request{Action: "install", ModulePath: "github.com/LiteLDev/Arke"}},
		{"case of scheme and action", "LeviMC://INSTALL/github.com/LiteLDev/Arke",
			Request{Action: "install", ModulePath: "github.com/LiteLDev/Arke"}},
		{"surrounding whitespace", "  levimc://install/github.com/a/b \n",
			Request{Action: "install", ModulePath: "github.com/a/b"}},
		{"unknown params ignored", "levimc://install/github.com/a/b?utm_source=site&version=1.2.3&x=",
			Request{Action: "install", ModulePath: "github.com/a/b", Version: "1.2.3"}},
		{"side server", "levimc://install/github.com/a/b?version=1.0.0&variant=headless&side=server",
			Request{Action: "install", ModulePath: "github.com/a/b", Version: "1.0.0", Variant: "headless", Side: "server"}},
		{"side client", "levimc://install/github.com/a/b?side=client",
			Request{Action: "install", ModulePath: "github.com/a/b", Side: "client"}},
		{"fragment not read", "levimc://install/github.com/a/b?side=client#server",
			Request{Action: "install", ModulePath: "github.com/a/b", Side: "client"}},
		{"empty fragment", "levimc://install/github.com/a/b#",
			Request{Action: "install", ModulePath: "github.com/a/b"}},
		{"empty version and variant", "levimc://install/github.com/a/b?version=&variant=",
			Request{Action: "install", ModulePath: "github.com/a/b"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Parse(tc.raw)
			if err != nil {
				t.Fatalf("Parse(%q) error: %v", tc.raw, err)
			}
			if got != tc.want {
				t.Fatalf("Parse(%q) = %+v, want %+v", tc.raw, got, tc.want)
			}
			// The canonical form, which crosses the single-instance pipe,
			// reads back to the same request.
			again, err := Parse(got.String())
			if err != nil || again != got {
				t.Fatalf("Parse(%q) = %+v, %v; want %+v", got.String(), again, err, got)
			}
		})
	}
}

func TestParseRejects(t *testing.T) {
	for _, tc := range []struct {
		name string
		raw  string
	}{
		{"empty", ""},
		{"other scheme", "foo://install/github.com/a/b"},
		{"http", "https://levimc.org/mods/github.com/a/b"},
		{"scheme only", "levimc:"},
		{"opaque", "levimc:install/github.com/a/b"},
		{"no action", "levimc:///github.com/a/b"},
		{"unknown action", "levimc://uninstall/github.com/a/b"},
		{"run action", "levimc://run/github.com/a/b"},
		{"no mod", "levimc://install/"},
		{"no mod no slash", "levimc://install"},
		{"user info", "levimc://evil@install/github.com/a/b"},
		{"port", "levimc://install:80/github.com/a/b"},
		{"no dot in host element", "levimc://install/LiteLDev/Arke"},
		{"dot dot", "levimc://install/github.com/../../Windows/System32"},
		{"encoded dot dot", "levimc://install/github.com/a/%2E%2E/b"},
		{"dot element", "levimc://install/github.com/./b"},
		{"backslash", `levimc://install/github.com/a\..\b`},
		{"encoded backslash", "levimc://install/github.com/a%5C..%5Cb"},
		{"windows path", "levimc://install/C:/Windows/System32"},
		{"unc path", "levimc://install//server/share/x"},
		{"double slash", "levimc://install/github.com//b"},
		{"two trailing slashes", "levimc://install/github.com/a/b//"},
		{"file url", "levimc://install/file:///C:/x"},
		{"url as path", "levimc://install/https://github.com/a/b"},
		{"encoded newline in path", "levimc://install/github.com/a/b%0Afocus%091"},
		{"raw newline", "levimc://install/github.com/a/b\nlaunch\tx"},
		{"raw tab", "levimc://install/github.com/a/b\tx"},
		{"space", "levimc://install/github.com/a/b c"},
		{"encoded nul", "levimc://install/github.com/a/b%00"},
		{"non-ascii", "levimc://install/github.com/a/b\u00e9"},
		{"uppercase host element", "levimc://install/GitHub.com/a/b"},
		{"leading dash", "levimc://install/-github.com/a/b"},
		{"bad escape", "levimc://install/github.com/a/b%zz"},
		{"v prefix", "levimc://install/github.com/a/b?version=v1.2.3"},
		{"partial version", "levimc://install/github.com/a/b?version=1.2"},
		{"leading zero", "levimc://install/github.com/a/b?version=01.2.3"},
		{"branch", "levimc://install/github.com/a/b?version=main"},
		{"commit", "levimc://install/github.com/a/b?version=0123abcd"},
		{"range", "levimc://install/github.com/a/b?version=%3E%3D1.0.0"},
		{"version url", "levimc://install/github.com/a/b?version=https://evil.example/x.zip"},
		{"version path", "levimc://install/github.com/a/b?version=..%2F..%2Fx"},
		{"version twice", "levimc://install/github.com/a/b?version=1.0.0&version=2.0.0"},
		{"variant uppercase", "levimc://install/github.com/a/b?variant=Client"},
		{"variant path", "levimc://install/github.com/a/b?variant=../x"},
		{"variant three levels", "levimc://install/github.com/a/b?variant=a/b/c"},
		{"variant twice", "levimc://install/github.com/a/b?variant=a&variant=b"},
		{"side uppercase", "levimc://install/github.com/a/b?side=Server"},
		{"side empty", "levimc://install/github.com/a/b?side="},
		{"side bare", "levimc://install/github.com/a/b?side"},
		{"side other", "levimc://install/github.com/a/b?side=both"},
		{"side twice", "levimc://install/github.com/a/b?side=client&side=client"},
		{"old scheme", "levilauncher://install/github.com/a/b"},
		{"lip scheme", "lip://install/github.com/a/b"},
		{"bad query", "levimc://install/github.com/a/b?version=%zz"},
		{"too long", "levimc://install/github.com/a/" + strings.Repeat("b", MaxLength)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got, err := Parse(tc.raw); err == nil {
				t.Fatalf("Parse(%q) = %+v, want an error", tc.raw, got)
			}
		})
	}
}

func TestFromArgs(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want string
		ok   bool
	}{
		{nil, "", false},
		{[]string{"--debug"}, "", false},
		{[]string{"--launch=x"}, "", false},
		{[]string{"levimc"}, "", false},
		{[]string{"levimc://install/github.com/a/b"}, "levimc://install/github.com/a/b", true},
		{[]string{"--debug", "LEVIMC://install/github.com/a/b"}, "LEVIMC://install/github.com/a/b", true},
		// Recognised as a link (so it never reaches the command line) even
		// when it is not a valid one; Parse rejects it.
		{[]string{"levimc:garbage"}, "levimc:garbage", true},
		{[]string{"--uri", "levimc://install/github.com/a/b?side=client"}, "levimc://install/github.com/a/b?side=client", true},
		{[]string{"--URI=levimc://install/github.com/a/b"}, "levimc://install/github.com/a/b", true},
		// --uri always names the link, even an invalid one, which Parse rejects.
		{[]string{"--uri", "https://example.com"}, "https://example.com", true},
		{[]string{"--uri"}, "", true},
		{[]string{"levilauncher://install/github.com/a/b"}, "", false},
	} {
		got, ok := FromArgs(tc.args)
		if got != tc.want || ok != tc.ok {
			t.Errorf("FromArgs(%q) = %q, %v; want %q, %v", tc.args, got, ok, tc.want, tc.ok)
		}
	}
}

func TestInboxKeepsLatestUntilTaken(t *testing.T) {
	var b Inbox
	if b.Take() != nil {
		t.Fatal("empty inbox returned a link")
	}
	var notified []Request
	b.SetNotify(func(r Request) { notified = append(notified, r) })
	if _, err := b.DeliverRaw("levimc://run/x"); err == nil {
		t.Fatal("invalid link delivered")
	}
	first, err := b.DeliverRaw("levimc://install/github.com/a/b")
	if err != nil {
		t.Fatal(err)
	}
	second, err := b.DeliverRaw("levimc://install/github.com/c/d?version=1.0.0")
	if err != nil {
		t.Fatal(err)
	}
	if len(notified) != 2 || notified[0] != first || notified[1] != second {
		t.Fatalf("notified %+v", notified)
	}
	if got := b.Take(); got == nil || *got != second {
		t.Fatalf("Take() = %+v, want %+v", got, second)
	}
	if got := b.Take(); got != nil {
		t.Fatalf("second Take() = %+v, want nil", got)
	}
}

func TestInboxHandsServerLinksToLip(t *testing.T) {
	var handed []Request
	lipErr := error(nil)
	b := Inbox{handOff: func(r Request) error { handed = append(handed, r); return lipErr }}
	var notified []Request
	b.SetNotify(func(r Request) { notified = append(notified, r) })

	server, _ := Parse("levimc://install/github.com/a/b?side=server")
	b.Deliver(server)
	if len(handed) != 1 || len(notified) != 0 || b.Take() != nil {
		t.Fatalf("server link with lip: handed %v, notified %v", handed, notified)
	}

	// Without lip the launcher keeps the link, so the frontend can tell the
	// user to install lip.
	lipErr = ErrLipNotFound
	b.Deliver(server)
	if got := b.Take(); got == nil || *got != server || len(notified) != 1 {
		t.Fatalf("server link without lip: took %+v, notified %v", got, notified)
	}

	for _, raw := range []string{"levimc://install/github.com/a/b?side=client", "levimc://install/github.com/a/b"} {
		r, _ := Parse(raw)
		b.Deliver(r)
		if got := b.Take(); got == nil || *got != r {
			t.Fatalf("%s: took %+v", raw, got)
		}
	}
	if len(handed) != 2 {
		t.Fatalf("client links were handed to lip: %v", handed)
	}
}

func TestHandToLipStartsLipWithURI(t *testing.T) {
	oldFind, oldStart := findLip, startLip
	defer func() { findLip, startLip = oldFind, oldStart }()
	var gotLip, gotLink string
	findLip = func() (string, error) { return "/opt/lip", nil }
	startLip = func(lip, link string) error { gotLip, gotLink = lip, link; return nil }
	r, _ := Parse("levimc://install/github.com/a/b?version=1.0.0&side=server")
	if err := HandToLip(r); err != nil {
		t.Fatal(err)
	}
	if gotLip != "/opt/lip" || gotLink != "levimc://install/github.com/a/b?side=server&version=1.0.0" {
		t.Fatalf("started %q %q", gotLip, gotLink)
	}
	findLip = func() (string, error) { return "", ErrLipNotFound }
	if err := HandToLip(r); err != ErrLipNotFound {
		t.Fatalf("HandToLip without lip = %v", err)
	}
}
