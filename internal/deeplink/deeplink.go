// Package deeplink parses levimc:// links, the install links of levimc.org,
// which lip and LeviLauncher for Android read with the same grammar
// (lip's protocol/lip-uri.md):
//
//	levimc://install/<module-path>[?version=<semver>][&variant=<variant>][&side=server|client]
//
// for example levimc://install/github.com/LiteLDev/Arke?version=0.1.6&side=client.
//
// A link only ever names a catalogue mod, a version, a variant and the side of
// the game. It never installs anything by itself and never names a path: the
// launcher opens the mod's page and the user picks the instance and confirms.
// A link of the server side is handed to lip (HandToLip).
package deeplink

import (
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"

	"golang.org/x/mod/module"

	"github.com/liteldev/LeviLauncher/internal/pkgcore/semver"
)

// Scheme is the URI scheme the launcher registers.
const Scheme = "levimc"

// The sides a link can name. A link without side is for the launcher's own
// side, the client.
const (
	SideClient = "client"
	SideServer = "server"
)

// ActionInstall is the only action: open a mod's install view.
const ActionInstall = "install"

// EventOpen is emitted to the frontend when a link is waiting to be taken
// with DeepLinkService.TakePending.
const EventOpen = "deeplink.open"

// MaxLength bounds the raw link. Real links are well under 300 bytes; the
// limit keeps a crafted argument or pipe line from being worked on at all.
const MaxLength = 2048

var variantRe = regexp.MustCompile(`^[a-z0-9_]+(/[a-z0-9_]+)?$`)

// Request is a parsed, validated link.
type Request struct {
	// Action is ActionInstall.
	Action string `json:"action"`
	// ModulePath is the mod's catalogue id, a Go module path with its case
	// kept, such as github.com/LiteLDev/Arke.
	ModulePath string `json:"modulePath"`
	// Version is a strict SemVer version without a leading "v", or "" for
	// the latest.
	Version string `json:"version"`
	// Variant is the package variant, or "" for the one the launcher prefers.
	Variant string `json:"variant"`
	// Side is SideServer, SideClient, or "" when the link names none (the
	// client).
	Side string `json:"side"`
}

// IsServer reports whether the link is for the server, which lip installs.
func (r Request) IsServer() bool { return r.Side == SideServer }

// String is the canonical form of the link, which Parse reads back as r.
func (r Request) String() string {
	var b strings.Builder
	b.WriteString(Scheme)
	b.WriteString("://")
	b.WriteString(r.Action)
	b.WriteByte('/')
	b.WriteString(r.ModulePath)
	q := url.Values{}
	if r.Version != "" {
		q.Set("version", r.Version)
	}
	if r.Variant != "" {
		q.Set("variant", r.Variant)
	}
	if r.Side != "" {
		q.Set("side", r.Side)
	}
	if len(q) > 0 {
		b.WriteByte('?')
		b.WriteString(q.Encode())
	}
	return b.String()
}

// ErrNotDeepLink is returned by Parse for text that is not a levimc: link.
var ErrNotDeepLink = errors.New("not a levimc:// link")

// IsDeepLink reports whether arg is meant as a levimc: link, valid or
// not: it starts with the scheme, case-insensitively.
func IsDeepLink(arg string) bool {
	a := strings.TrimSpace(arg)
	return len(a) > len(Scheme) && strings.EqualFold(a[:len(Scheme)+1], Scheme+":")
}

// URIFlag is the option that names a link on the command line:
// `LeviLauncher --uri <link>`, as lip starts the launcher for a link of the
// client. A bare link argument (the "%1" of older registrations) is read too.
const URIFlag = "--uri"

// IsURIFlag reports whether arg is --uri or --uri=<link>.
func IsURIFlag(arg string) bool {
	a := strings.ToLower(strings.TrimSpace(arg))
	return a == URIFlag || strings.HasPrefix(a, URIFlag+"=")
}

// FromArgs returns the link of the command line, and whether there was one:
// the argument after --uri, the value of --uri=<link>, or else the first
// argument that is a levimc: link, as Windows passes it ("%1").
func FromArgs(args []string) (string, bool) {
	for i, a := range args {
		t := strings.TrimSpace(a)
		if strings.EqualFold(t, URIFlag) {
			if i+1 < len(args) {
				return strings.TrimSpace(args[i+1]), true
			}
			return "", true
		}
		if IsURIFlag(t) {
			return strings.TrimSpace(t[len(URIFlag)+1:]), true
		}
	}
	for _, a := range args {
		if IsDeepLink(a) {
			return strings.TrimSpace(a), true
		}
	}
	return "", false
}

// Parse parses and validates a levimc:// link.
func Parse(raw string) (Request, error) {
	raw = strings.TrimSpace(raw)
	if !IsDeepLink(raw) {
		return Request{}, ErrNotDeepLink
	}
	if len(raw) > MaxLength {
		return Request{}, fmt.Errorf("link is longer than %d bytes", MaxLength)
	}
	for _, c := range raw {
		// Control characters and spaces never belong in a link; rejecting them
		// up front also keeps the canonical form a single pipe line.
		if c <= ' ' || c == 0x7f {
			return Request{}, errors.New("link contains a space or control character")
		}
		if c == '\\' {
			return Request{}, errors.New("link contains a backslash")
		}
	}
	u, err := url.Parse(raw)
	if err != nil {
		return Request{}, fmt.Errorf("malformed link: %w", err)
	}
	if !strings.EqualFold(u.Scheme, Scheme) {
		return Request{}, ErrNotDeepLink
	}
	if u.Opaque != "" {
		return Request{}, errors.New("link must start with levimc://")
	}
	if u.User != nil || u.Port() != "" || strings.Contains(u.Host, ":") {
		return Request{}, errors.New("link has a user or port")
	}
	// The fragment is not read (lip-uri.md, rule 3).
	u.Fragment, u.RawFragment = "", ""
	action := strings.ToLower(u.Host)
	if action != ActionInstall {
		if action == "" {
			return Request{}, errors.New("link has no action")
		}
		return Request{}, fmt.Errorf("unknown action %q", u.Host)
	}

	path := strings.TrimPrefix(u.Path, "/")
	path = strings.TrimSuffix(path, "/")
	if path == "" {
		return Request{}, errors.New("link names no mod")
	}
	if err := module.CheckPath(path); err != nil {
		return Request{}, fmt.Errorf("invalid mod id: %w", err)
	}

	q, err := parseQuery(u.RawQuery)
	if err != nil {
		return Request{}, fmt.Errorf("malformed query: %w", err)
	}
	version, err := single(q, "version")
	if err != nil {
		return Request{}, err
	}
	if version != "" {
		if _, err := semver.Parse(version); err != nil {
			return Request{}, fmt.Errorf("version %q is not a SemVer version such as 1.2.3", version)
		}
	}
	variant, err := single(q, "variant")
	if err != nil {
		return Request{}, err
	}
	if variant != "" && !variantRe.MatchString(variant) {
		return Request{}, fmt.Errorf("invalid variant %q", variant)
	}
	side, err := single(q, "side")
	if err != nil {
		return Request{}, err
	}
	if _, given := q["side"]; given && side != SideServer && side != SideClient {
		// Compared case-sensitively; the empty value is invalid too.
		return Request{}, fmt.Errorf("side %q is neither server nor client", side)
	}
	return Request{Action: ActionInstall, ModulePath: path, Version: version, Variant: variant, Side: side}, nil
}

// single returns the one value of key, "" when it is absent. A key given
// twice is ambiguous and rejected.
func single(q url.Values, key string) (string, error) {
	values := q[key]
	switch len(values) {
	case 0:
		return "", nil
	case 1:
		return values[0], nil
	default:
		return "", fmt.Errorf("%s is given more than once", key)
	}
}

// parseQuery splits a query like url.ParseQuery, except that '+' stays '+'
// (url.ParseQuery reads it as a space): a SemVer version's build metadata
// uses '+'.
func parseQuery(raw string) (url.Values, error) {
	q := url.Values{}
	for _, part := range strings.Split(raw, "&") {
		if part == "" {
			continue
		}
		k, v, _ := strings.Cut(part, "=")
		key, err := url.PathUnescape(k)
		if err != nil {
			return nil, err
		}
		value, err := url.PathUnescape(v)
		if err != nil {
			return nil, err
		}
		q[key] = append(q[key], value)
	}
	return q, nil
}
