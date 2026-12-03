package gameruntime

import (
	"bufio"
	"os"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf16"

	"github.com/liteldev/LeviLauncher/internal/utils"
)

// RoamingAppDataDir resolves the Windows user folder in the configured Wine
// prefix without starting Wine or creating directories.
func RoamingAppDataDir() string {
	settings, err := LoadSettings()
	if err != nil || !filepath.IsAbs(settings.Prefix) ||
		!winePrefixReady(settings.Prefix, settings.Runtime == "metalsharp") {
		return ""
	}
	return roamingAppDataInPrefix(settings.Prefix)
}

func roamingAppDataInPrefix(prefix string) string {
	if registered := registeredRoamingAppData(prefix); registered != "" {
		dir := wineDrivePath(prefix, registered)
		if utils.ResolvesToDir(dir) {
			return dir
		}
		return ""
	}

	// Older or incomplete registries may lack the Shell Folders entry. Use
	// the host user's existing Roaming folder, or an unambiguous Wine profile.
	usersDir := filepath.Join(prefix, "drive_c", "users")
	entries, err := os.ReadDir(usersDir)
	if err != nil {
		return ""
	}
	username := os.Getenv("USER")
	if current, err := user.Current(); err == nil {
		username = current.Username
	}
	var first string
	count := 0
	for _, entry := range entries {
		name := entry.Name()
		switch strings.ToLower(name) {
		case "public", "default", "default user", "all users":
			continue
		}
		dir := filepath.Join(usersDir, name, "AppData", "Roaming")
		if !utils.ResolvesToDir(dir) {
			continue
		}
		if strings.EqualFold(name, username) {
			return dir
		}
		first = dir
		count++
	}
	if count == 1 {
		return first
	}
	return ""
}

func registeredRoamingAppData(prefix string) string {
	file, err := os.Open(filepath.Join(prefix, "user.reg"))
	if err != nil {
		return ""
	}
	defer file.Close()

	// Wine stores the expanded known-folder path in Shell Folders. Also
	// accept a literal User Shell Folders override before Wine caches it.
	const explorerKey = `Software\\Microsoft\\Windows\\CurrentVersion\\Explorer\\`
	const shellFolders = explorerKey + "Shell Folders"
	const userShellFolders = explorerKey + "User Shell Folders"
	var section, cached string
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if strings.HasPrefix(line, "[") {
			section, _, _ = strings.Cut(line[1:], "]")
			continue
		}
		name, value, ok := strings.Cut(line, "=")
		if !ok || !strings.EqualFold(name, `"AppData"`) {
			continue
		}
		switch {
		case strings.EqualFold(section, userShellFolders):
			dir := decodeWineRegistryString(value)
			if dir != "" && !strings.HasPrefix(dir, "%") {
				return dir
			}
		case strings.EqualFold(section, shellFolders):
			cached = decodeWineRegistryString(value)
		}
	}
	return cached
}

// Wine registry strings use variable-width hexadecimal UTF-16 escapes.
func decodeWineRegistryString(value string) string {
	value = strings.TrimPrefix(value, "str(2):")
	if len(value) < 2 || value[0] != '"' || value[len(value)-1] != '"' {
		return ""
	}
	var decoded []uint16
	remaining := value[1 : len(value)-1]
	for len(remaining) > 0 {
		if strings.HasPrefix(remaining, `\x`) {
			end := 2
			var code uint64
			for end < len(remaining) && end < 6 {
				next, err := strconv.ParseUint(remaining[2:end+1], 16, 16)
				if err != nil {
					break
				}
				code = next
				end++
			}
			if end == 2 {
				return ""
			}
			decoded = append(decoded, uint16(code))
			remaining = remaining[end:]
			continue
		}
		r, _, tail, err := strconv.UnquoteChar(remaining, '"')
		if err != nil {
			return ""
		}
		decoded = utf16.AppendRune(decoded, r)
		remaining = tail
	}
	return string(utf16.Decode(decoded))
}

func wineDrivePath(prefix, path string) string {
	path = strings.ReplaceAll(path, `\`, "/")
	if len(path) < 3 || path[1:3] != ":/" || strings.ContainsRune(path, 0) {
		return ""
	}
	drive := strings.ToLower(path[:1])
	if drive < "a" || drive > "z" {
		return ""
	}
	root := filepath.Join(prefix, "dosdevices", drive+":")
	mapped, err := filepath.EvalSymlinks(root)
	if err == nil {
		root = mapped
	} else if drive == "c" {
		root = filepath.Join(prefix, "drive_c")
	} else {
		return ""
	}
	return filepath.Join(root, filepath.Clean("/"+path[3:]))
}
