package doc

import "strings"

// TOMLKey writes a key as TOML does: bare when it can be, otherwise a basic
// string.
func TOMLKey(k string) string { return tomlKey(k) }

// TOMLPath writes a dotted key of the given parts.
func TOMLPath(path []string) string { return tomlPath(path) }

// IsTOMLTable reports whether MarshalTOML writes the value as a [table]: a
// non-empty object.
func IsTOMLTable(v any) bool { return isTOMLTable(v) }

// IsTOMLTableArray reports whether MarshalTOML writes the value as an
// [[array of tables]].
func IsTOMLTableArray(v any) bool { return isTOMLTableArray(v) }

// MarshalTOMLInline writes a value as it stands on the right of "key = ".
// It fails for null, which TOML cannot hold.
func MarshalTOMLInline(v any) (string, error) {
	var b strings.Builder
	if err := writeTOMLInline(&b, v); err != nil {
		return "", err
	}
	return b.String(), nil
}
