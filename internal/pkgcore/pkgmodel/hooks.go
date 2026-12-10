package pkgmodel

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
)

// HasCommands reports whether h has a hook command.
func (h Hooks) HasCommands() bool {
	return len(h.PreInstall)+len(h.PostInstall)+len(h.PreUninstall)+len(h.PostUninstall) > 0
}

// HasUninstallCommands reports whether uninstalling runs a hook command.
func (h Hooks) HasUninstallCommands() bool {
	return len(h.PreUninstall)+len(h.PostUninstall) > 0
}

// HooksHash is the hooks hash of lip (protocol/lip-workspace.md, "Confirming
// hook commands"): the lowercase hexadecimal SHA-256 of the RFC 8785 (JCS)
// JSON text of the object with the members post_install, post_uninstall,
// pre_install and pre_uninstall, each an array of strings, empty when the
// entry gives none.
func HooksHash(h Hooks) string {
	var b strings.Builder
	b.WriteByte('{')
	for i, m := range []struct {
		name     string
		commands []string
	}{ // JCS orders members by their names.
		{"post_install", h.PostInstall},
		{"post_uninstall", h.PostUninstall},
		{"pre_install", h.PreInstall},
		{"pre_uninstall", h.PreUninstall},
	} {
		if i > 0 {
			b.WriteByte(',')
		}
		writeJCSString(&b, m.name)
		b.WriteString(":[")
		for j, c := range m.commands {
			if j > 0 {
				b.WriteByte(',')
			}
			writeJCSString(&b, c)
		}
		b.WriteByte(']')
	}
	b.WriteByte('}')
	sum := sha256.Sum256([]byte(b.String()))
	return hex.EncodeToString(sum[:])
}

// writeJCSString writes s as a JSON string the way RFC 8785 serializes it
// (ECMAScript JSON.stringify): '"' and '\' escaped, \b \f \n \r \t, other
// control characters as \u00xx, everything else as it is.
func writeJCSString(b *strings.Builder, s string) {
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		case '\b':
			b.WriteString(`\b`)
		case '\f':
			b.WriteString(`\f`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		default:
			if r < 0x20 {
				fmt.Fprintf(b, `\u%04x`, r)
			} else {
				b.WriteRune(r)
			}
		}
	}
	b.WriteByte('"')
}

// IsHooksHash reports whether s is 64 lowercase hexadecimal digits.
func IsHooksHash(s string) bool {
	if len(s) != 64 {
		return false
	}
	for _, c := range s {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}
