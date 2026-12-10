package install

import (
	"context"
	"errors"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/liteldev/LeviLauncher/internal/pkgcore/pkgmodel"
)

// Error reports that installing or uninstalling a package failed
// (protocol/workspace.md §4). Error() is the user-facing message; the cause, if
// any, is reachable through errors.Unwrap. A failure detected while planning
// leaves the workspace untouched.
type Error struct {
	Msg string
	Err error
}

func (e *Error) Error() string { return e.Msg }
func (e *Error) Unwrap() error { return e.Err }

// isCancel reports whether err is a cancellation, which is
// never wrapped in an *Error.
func isCancel(err error) bool {
	return errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded)
}

var onWindows = runtime.GOOS == "windows"

// pathKey is a path as WorkspaceLayout.PathComparer compares it: ignoring
// case on Windows, ordinal elsewhere (as txn compares paths).
func pathKey(p string) string {
	if onWindows {
		return strings.ToUpper(p)
	}
	return p
}

func pathsEqual(a, b string) bool { return pathKey(a) == pathKey(b) }

func hasPathPrefix(p, prefix string) bool {
	return len(p) >= len(prefix) && pathsEqual(p[:len(prefix)], prefix)
}

// IsModsDirectory reports whether a workspace-relative path is mods itself,
// which is never deleted.
func IsModsDirectory(path string) bool {
	return pathsEqual(strings.TrimRight(path, "/"), pkgmodel.ModsDir)
}

// IsMetaPath reports whether a workspace-relative path is .lip or below it,
// where the package engine keeps its own files: packages never write
// there, and purge never matches it.
func IsMetaPath(path string) bool {
	return pathsEqual(strings.TrimRight(path, "/"), pkgmodel.MetaDir) ||
		hasPathPrefix(path, pkgmodel.MetaDir+"/")
}

// fullPath is McmodInstaller.ToFullPath: the absolute path of a
// workspace-relative path ("" or "/"-only is the root). Path.GetFullPath
// (GetFullPathName on Windows, which filepath.Abs also calls) resolves it.
func fullPath(root, relative string) string {
	relative = strings.TrimRight(relative, "/")
	if relative == "" {
		return root
	}
	if isAbsoluteSlash(relative) {
		// A path below a directory of the Bedrock layout outside the
		// workspace (Installer.externalRoot).
		return filepath.Clean(filepath.FromSlash(relative))
	}
	p := filepath.Join(root, filepath.FromSlash(relative))
	if abs, err := filepath.Abs(p); err == nil {
		return abs
	}
	return p
}

// trimEndingSeparator is Path.TrimEndingDirectorySeparator.
func trimEndingSeparator(p string) string {
	if len(p) > 1 && isSeparator(p[len(p)-1]) && len(p) > len(filepath.VolumeName(p))+1 {
		return p[:len(p)-1]
	}
	return p
}

func isSeparator(c byte) bool { return c == '/' || c == filepath.Separator }

// isInside is whether path is strictly below directory. A root, such as
// "C:\" or "/", already ends with a separator.
func isInside(directory, path string) bool {
	prefix := trimEndingSeparator(directory)
	if prefix == "" || !isSeparator(prefix[len(prefix)-1]) {
		prefix += string(filepath.Separator)
	}
	return len(path) > len(prefix) && hasPathPrefix(path, prefix)
}

// parentDir is Path.GetDirectoryName of a full path; false at a root.
func parentDir(p string) (string, bool) {
	d := filepath.Dir(p)
	if d == p || d == "." || d == "" {
		return "", false
	}
	return d, true
}

// relativePath is Path.GetRelativePath(root, path), '/'-separated; a path
// outside the workspace (below a directory of the Bedrock layout outside it)
// is its absolute path, '/'-separated, as the state file records it.
func relativePath(root, path string) string {
	rel, err := filepath.Rel(root, path)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return filepath.ToSlash(path)
	}
	return strings.ReplaceAll(rel, string(filepath.Separator), "/")
}

// isAbsoluteSlash reports whether a '/'-separated path is absolute: a path
// outside the workspace, which only a directory of the Bedrock layout may
// name (BedrockLayout).
func isAbsoluteSlash(p string) bool {
	return p != "" && filepath.IsAbs(filepath.FromSlash(p))
}

// externalRoots are the directories of the Bedrock layout outside the
// workspace: absolute and '/'-separated, without a trailing '/'.
func (in *Installer) externalRoots() []string {
	layout := in.bedrockLayout()
	var out []string
	for _, d := range []string{layout.BehaviorPacks, layout.ResourcePacks, layout.SkinPacks, layout.Worlds} {
		if d = strings.TrimRight(d, "/"); isAbsoluteSlash(d) {
			out = append(out, d)
		}
	}
	return out
}

// externalRoot is the directory of the Bedrock layout outside the workspace
// that a path (absolute, '/'- or OS-separated) is strictly below, as an OS
// path; false for every other path.
func (in *Installer) externalRoot(p string) (string, bool) {
	q := filepath.ToSlash(p)
	for _, r := range in.externalRoots() {
		if len(q) > len(r)+1 && hasPathPrefix(q, r+"/") {
			return filepath.FromSlash(r), true
		}
	}
	return "", false
}

// cleanExternal is a path below a directory of the Bedrock layout outside
// the workspace with "." segments dropped; false when the part below that
// directory is not a safe relative path or names what Windows cannot hold.
func (in *Installer) cleanExternal(p string) (string, bool) {
	r, ok := in.externalRoot(p)
	if !ok {
		return "", false
	}
	base := filepath.ToSlash(r)
	rest := filepath.ToSlash(p)[len(base)+1:]
	trailing := strings.HasSuffix(rest, "/")
	var segments []string
	for _, s := range strings.Split(strings.TrimRight(rest, "/"), "/") {
		if s != "." {
			segments = append(segments, s)
		}
	}
	joined := strings.Join(segments, "/")
	if !isSafeRelativePath(joined) || in.aliasesOnWindows(joined) {
		return "", false
	}
	if trailing {
		joined += "/"
	}
	return base + "/" + joined, true
}

// boundary is the directory a full path must stay strictly inside: the
// directory of the Bedrock layout outside the workspace it is below, or
// else the workspace root.
func (in *Installer) boundary(root, full string) string {
	if r, ok := in.externalRoot(full); ok {
		return r
	}
	return root
}

// show is WorkspaceErrors.Show: a path relative to the workspace root and
// '/'-separated when it is in the workspace, else as it is.
func show(root, path string) string {
	rel, err := filepath.Rel(root, path)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) ||
		filepath.IsAbs(rel) || filepath.VolumeName(rel) != "" {
		return path
	}
	return strings.ReplaceAll(rel, `\`, "/")
}

// normalizeRelative is McmodInstaller.NormalizeRelative: a recorded path,
// "a/./b" being "a/b" as when it was recorded, '\' read as '/'.
func normalizeRelative(path string) string {
	segments := strings.Split(strings.ReplaceAll(path, `\`, "/"), "/")
	kept := segments[:0]
	for _, s := range segments {
		if s != "." {
			kept = append(kept, s)
		}
	}
	return strings.Join(kept, "/")
}

// isSafeRelativePath is McmodInstaller.IsSafeRelativePath: a non-empty
// '/'-separated relative path as lip.schema.toml #/definitions/path allows
// it: without empty or ".." segments, backslashes, or a leading ASCII letter
// and ':'.
func isSafeRelativePath(path string) bool {
	if path == "" || strings.Contains(path, `\`) || startsWithDrive(path) {
		return false
	}
	for _, s := range strings.Split(path, "/") {
		if s == "" || s == ".." {
			return false
		}
	}
	return true
}

// startsWithDrive reports whether a path starts with an ASCII letter and
// ':', a drive on Windows.
func startsWithDrive(path string) bool {
	return len(path) >= 2 && ((path[0] >= 'a' && path[0] <= 'z') || (path[0] >= 'A' && path[0] <= 'Z')) &&
		path[1] == ':'
}

// aliasesOnWindows reports whether, on Windows or for a Windows platform
// (Installer.WindowsNames), a '/'-separated path has a name that ends with
// '.' or a space, or contains ':': Windows drops trailing dots and spaces,
// which would alias another path, and takes ':' for an alternate data
// stream. Elsewhere it is false.
func (in *Installer) aliasesOnWindows(path string) bool {
	if !onWindows && !in.WindowsNames {
		return false
	}
	for _, s := range strings.Split(strings.TrimRight(path, "/"), "/") {
		if strings.HasSuffix(s, ".") || strings.HasSuffix(s, " ") || strings.Contains(s, ":") {
			return true
		}
	}
	return false
}
