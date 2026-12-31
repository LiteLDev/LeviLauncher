// Package deeplink parses levimc:// links, the install links of levimc.org,
// delegating grammar and formatting to github.com/LiteLDev/lip/sdk/go/ids
// (prot/lip-uri.7.scd).
package deeplink

import (
	"errors"
	"strings"

	"github.com/LiteLDev/lip/sdk/go/ids"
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

// MaxLength bounds the raw link.
const MaxLength = 2048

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

// String is the canonical form of the link, which Parse reads back as r. It is
// "" for a request that no link can express, which Parse never returns.
func (r Request) String() string {
	link, _ := ids.FormatLink(ids.DeepLink{
		Action:     r.Action,
		ModulePath: r.ModulePath,
		Version:    r.Version,
		Variant:    r.Variant,
		Side:       r.Side,
	})
	return link
}

// ErrNotDeepLink is returned by Parse for text that is not a levimc: link.
var ErrNotDeepLink = errors.New("not a levimc:// link")

// IsDeepLink reports whether arg is meant as a levimc: link, valid or
// not: it starts with the scheme, case-insensitively.
func IsDeepLink(arg string) bool {
	return ids.IsLink(arg)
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
	// Keep exact --uri handling even when followed by an empty/missing arg.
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
	return ids.LinkFromArgs(args)
}

// Parse parses and validates a levimc:// link via lip SDK ids.ParseLink.
func Parse(raw string) (Request, error) {
	trimmed := strings.TrimSpace(raw)
	if !ids.IsLink(trimmed) {
		return Request{}, ErrNotDeepLink
	}
	link, err := ids.ParseLink(trimmed)
	if err != nil {
		return Request{}, err
	}
	return Request{
		Action:     link.Action,
		ModulePath: link.ModulePath,
		Version:    link.Version,
		Variant:    link.Variant,
		Side:       link.Side,
	}, nil
}
