// Package modpack exports a game instance as a modpack: a package ZIP
// archive with lip.toml at its root (LiteLDev/LeviLauncher#311). Everything
// installed from outside the instance (remote packages, LeviLamina among
// them) becomes an exact-version dependency; only what exists nowhere else
// (worlds, packs and mods added by hand, files of local packages) and the
// configuration of mods is put into the archive.
package modpack

import (
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// configExtensions are the formats of configuration files (lip-tui(1),
// "Configuration").
var configExtensions = []string{".json", ".toml"}

// ModConfigFiles is ModConfigs.Files of lip (lip-tui(1), "Configuration"):
// the configuration files of the mod directory modDir, relative to it and
// '/'-separated: the JSON and TOML files below config/, and config.json and
// config.toml. Other files, e.g. data/config.json, are not configuration.
func ModConfigFiles(modDir string) []string {
	var files []string
	configDir := filepath.Join(modDir, "config")
	_ = filepath.WalkDir(configDir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if p == configDir {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Type().IsRegular() && isConfigName(d.Name()) {
			if rel, err := filepath.Rel(modDir, p); err == nil {
				files = append(files, filepath.ToSlash(rel))
			}
		}
		return nil
	})
	sort.Strings(files)
	for _, name := range []string{"config.json", "config.toml"} {
		if info, err := os.Stat(filepath.Join(modDir, name)); err == nil && info.Mode().IsRegular() {
			files = append(files, name)
		}
	}
	return files
}

// IsConfigPath reports whether a workspace-relative path is a configuration
// file of a mod: mods/<mod>/config/**/*.{json,toml} or
// mods/<mod>/config.{json,toml}.
func IsConfigPath(rel string) bool {
	segments := strings.Split(rel, "/")
	if len(segments) < 3 || !strings.EqualFold(segments[0], "mods") {
		return false
	}
	switch {
	case len(segments) == 3:
		return strings.EqualFold(segments[2], "config.json") || strings.EqualFold(segments[2], "config.toml")
	default:
		return strings.EqualFold(segments[2], "config") && isConfigName(segments[len(segments)-1])
	}
}

func isConfigName(name string) bool {
	ext := strings.ToLower(filepath.Ext(name))
	for _, e := range configExtensions {
		if ext == e {
			return true
		}
	}
	return false
}
