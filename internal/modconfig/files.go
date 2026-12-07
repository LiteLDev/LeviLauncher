package modconfig

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Format of a configuration file.
const (
	FormatJSON = "json"
	FormatTOML = "toml"
)

// ErrOutside is returned for a path that is not a regular file inside the mod
// directory.
var ErrOutside = errors.New("modconfig: path is not a file of the mod")

// FormatOf returns the format by the name of the file, or "" for a file that
// is neither JSON nor TOML.
func FormatOf(name string) string {
	switch {
	case strings.HasSuffix(name, ".json"):
		return FormatJSON
	case strings.HasSuffix(name, ".toml"):
		return FormatTOML
	}
	return ""
}

// Files lists the configuration files of a mod directory, as paths relative
// to it, separated by '/': the .json and .toml files below config/ at any
// depth, and config.json and config.toml directly in it. Entries that are
// links are left out.
func Files(modDir string) []string {
	var files []string
	root := filepath.Join(modDir, "config")
	_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			if path == root {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Type()&fs.ModeSymlink != 0 {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Type().IsRegular() && FormatOf(d.Name()) != "" {
			if rel, err := filepath.Rel(modDir, path); err == nil {
				files = append(files, filepath.ToSlash(rel))
			}
		}
		return nil
	})
	for _, name := range []string{"config.json", "config.toml"} {
		if info, err := os.Lstat(filepath.Join(modDir, name)); err == nil && info.Mode().IsRegular() {
			files = append(files, name)
		}
	}
	sort.Strings(files)
	return files
}

// IsConfigFile reports whether a relative path is one of the paths Files can
// list.
func IsConfigFile(rel string) bool {
	if rel == "config.json" || rel == "config.toml" {
		return true
	}
	return strings.HasPrefix(rel, "config/") && FormatOf(rel) != ""
}

// Resolve returns the absolute path of a configuration file of the mod
// directory, and fails with ErrOutside for anything else: a path that is not
// a configuration file by name, leaves the directory, or goes through a link.
func Resolve(modDir, rel string) (string, error) {
	if !IsConfigFile(rel) || strings.ContainsAny(rel, `\:`) {
		return "", ErrOutside
	}
	for _, part := range strings.Split(rel, "/") {
		if part == "" || part == "." || part == ".." {
			return "", ErrOutside
		}
	}
	path := filepath.Join(modDir, filepath.FromSlash(rel))
	real, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", err
	}
	base, err := filepath.EvalSymlinks(modDir)
	if err != nil {
		return "", err
	}
	if !within(base, real) {
		return "", ErrOutside
	}
	// Every level from the mod directory to the file must be a plain entry.
	if filepath.Clean(real) != filepath.Join(base, filepath.FromSlash(rel)) {
		return "", ErrOutside
	}
	info, err := os.Lstat(real)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", ErrOutside
	}
	return real, nil
}

// within reports whether path is inside dir.
func within(dir, path string) bool {
	rel, err := filepath.Rel(dir, path)
	if err != nil {
		return false
	}
	return rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) &&
		!filepath.IsAbs(rel)
}
