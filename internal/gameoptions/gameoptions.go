// Package gameoptions reads and edits Minecraft Bedrock's options.txt: one
// "key:value" per line. Edits keep the order, the other lines and the line
// endings of the file.
package gameoptions

import (
	"bytes"
	"errors"
	"os"
	"slices"
	"sort"
	"strings"

	"github.com/liteldev/LeviLauncher/internal/fsx"
)

// FileName is the options file, in <com.mojang>/minecraftpe/.
const FileName = "options.txt"

// BackupSuffix is appended to the path of options.txt for the copy Write
// saves before it changes the file.
const BackupSuffix = ".backup"

// Entry is one "key:value" line.
type Entry struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

// ErrInvalidKey is returned for a key that is empty or holds ':' or a line
// break.
var ErrInvalidKey = errors.New("gameoptions: invalid key")

// ErrInvalidValue is returned for a value that holds a line break.
var ErrInvalidValue = errors.New("gameoptions: invalid value")

// Parse lists the "key:value" lines in order; other lines are left out.
func Parse(data []byte) []Entry {
	var out []Entry
	for _, line := range strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n") {
		key, value, ok := strings.Cut(line, ":")
		if !ok || key == "" {
			continue
		}
		out = append(out, Entry{Key: key, Value: value})
	}
	return out
}

// IsHealthy reports whether data looks like a complete options.txt rather
// than one a crash truncated.
func IsHealthy(data []byte) bool {
	if len(data) < 128 {
		return false
	}
	return bytes.Contains(data, []byte("gfx_")) && bytes.Contains(data, []byte(":"))
}

// Validate checks a key and its value.
func Validate(key, value string) error {
	if key == "" || strings.ContainsAny(key, ":\r\n") {
		return ErrInvalidKey
	}
	if strings.ContainsAny(value, "\r\n") {
		return ErrInvalidValue
	}
	return nil
}

// Update sets the keys of set to their values in original. A key that is
// missing is appended (in key order) when addMissing is true. changed is
// false when the content stays the same.
func Update(original []byte, set map[string]string, addMissing bool) (updated []byte, changed bool) {
	if len(set) == 0 {
		return original, false
	}
	newline := "\n"
	if bytes.Contains(original, []byte("\r\n")) {
		newline = "\r\n"
	}
	lines := strings.Split(strings.ReplaceAll(string(original), "\r\n", "\n"), "\n")
	found := map[string]bool{}
	for i, line := range lines {
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		want, exists := set[key]
		if !exists {
			continue
		}
		found[key] = true
		if value != want {
			lines[i] = key + ":" + want
			changed = true
		}
	}
	if addMissing {
		var missing []string
		for key := range set {
			if !found[key] {
				missing = append(missing, key)
			}
		}
		sort.Strings(missing)
		for _, key := range missing {
			line := key + ":" + set[key]
			if len(lines) > 0 && lines[len(lines)-1] == "" {
				lines[len(lines)-1] = line
				lines = append(lines, "")
			} else {
				lines = append(lines, line)
			}
			changed = true
		}
	}
	if !changed {
		return original, false
	}
	return []byte(strings.Join(lines, newline)), true
}

// Without returns original without the lines of keys.
func Without(original []byte, keys ...string) []byte {
	var out []byte
	for _, line := range bytes.SplitAfter(original, []byte("\n")) {
		key, _, ok := strings.Cut(string(line), ":")
		if ok && slices.Contains(keys, key) {
			continue
		}
		out = append(out, line...)
	}
	return out
}

// Read lists the entries of the options file at path.
func Read(path string) ([]Entry, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return Parse(data), nil
}

// Write sets the keys of set in the options file at path (appending missing
// ones). Before changing the file it saves its current content to
// <path>.backup. It does nothing when no value changes.
func Write(path string, set map[string]string) error {
	for key, value := range set {
		if err := Validate(key, value); err != nil {
			return err
		}
	}
	original, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	updated, changed := Update(original, set, true)
	if !changed {
		return nil
	}
	if err := fsx.WriteFileAtomic(path+BackupSuffix, original, 0o600); err != nil {
		return err
	}
	return fsx.WriteFileAtomic(path, updated, 0o600)
}
