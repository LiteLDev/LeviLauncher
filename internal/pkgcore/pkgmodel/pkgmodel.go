// Package pkgmodel holds plain types for the format-4 package file
// (protocol/lip.schema.toml; Document and Entry) and the state file
// (protocol/state.schema.json; LockFile and LockedPackage). It does no
// parsing or validation.
package pkgmodel

import (
	"fmt"
	"strings"
)

const (
	// PackageFileName is the package file at the root of an archive
	// (PackageFormat.FileName).
	PackageFileName = "lip.toml"
	// Format is the "format" of package files and state files
	// (PackageFormat.Format).
	Format = 4
	// FormatKey is the key of the format (PackageFormat.FormatKey).
	FormatKey = "format"
	// ModManifestFileName is the manifest.json at the root of the mcmod asset
	// of a mod (PackageFormat.ModManifestFileName).
	ModManifestFileName = "manifest.json"
	// MetaDir is the directory of the package state in a workspace.
	MetaDir = ".lip"
	// OverridesDir is the directory below MetaDir of the saved copies of
	// overridden files.
	OverridesDir = "overrides"
	// WorkspaceFile is the state file, relative to the workspace root.
	WorkspaceFile = ".lip/state.json"
	// ModsDir is the directory mods are installed into.
	ModsDir = "mods"
)

// Sides.
const (
	SideServer = "server"
	SideClient = "client"
)

// Document is a package file (protocol/package.md §3), or the one
// protocol/compatibility.md §2 derives from a tooth.json for an environment.
type Document struct {
	Format int
	// ID is the package id, a Go module path.
	ID string
	// Version is the version of the package: a strict SemVer 2.0.0 version
	// without a leading "v" (a semver.Version once parsed by the caller).
	Version string
	// Info is information for people, unused by the engine; nil when absent.
	Info *Info
	// Variants are the entries of each variant ("" for the default variant),
	// in document order.
	Variants []VariantEntries
	// Raw is the package file as read (for lip.toml) or the derived one; a
	// *doc.Object (ordered JSON object) when set.
	Raw any
}

// VariantEntries are the entries of one variant.
type VariantEntries struct {
	Name    string
	Entries []Entry
}

// EntriesOf returns the entries of a variant, or nil, false when the
// document has no such variant.
func (d *Document) EntriesOf(variant string) ([]Entry, bool) {
	for _, v := range d.Variants {
		if v.Name == variant {
			return v.Entries, true
		}
	}
	return nil, false
}

// SelectEntry is PackageFile.SelectEntry: the entry of a variant whose
// side and platform are those of the environment (protocol/package.md §4
// step 2), or nil.
func (d *Document) SelectEntry(variant, side, platform string) *Entry {
	entries, ok := d.EntriesOf(variant)
	if !ok {
		return nil
	}
	for i := range entries {
		if entries[i].Side == side && entries[i].Platform == platform {
			return &entries[i]
		}
	}
	return nil
}

// Info is the "info" of a package file.
type Info struct {
	Name        string
	Description string
	Tags        []string
	// Logo is an https URL of the logo image.
	Logo string
}

// Entry is an entry of a variant (lip.schema.toml, the items of "variants").
type Entry struct {
	// Side is "server" or "client".
	Side string
	// Platform is a .NET runtime identifier.
	Platform string
	// Deps are the "deps", in document order, without the virtual
	// dependencies.
	Deps []Dep
	// Modpack is whether "deps" has the virtual dependency "@modpack"
	// (lip.toml(5), "Keys").
	Modpack bool
	// Game is the version range of the game dependency of the entry, the
	// key MinecraftID (or BDSID) in "deps" (not part of Deps), or "" when it
	// has none. It is never downloaded: the game version of the workspace
	// satisfies it.
	Game   string
	Assets []Asset
	// Preserve and Purge are the "preserve" and "purge" globs.
	Preserve []string
	Purge    []string
	Hooks    Hooks
	// Raw is the entry as written, which the state file records; a
	// *doc.Object when set.
	Raw any
}

// McmodAsset is the index of the (first) asset of type "mcmod", or -1. Only
// the entry of a modpack may have several (McmodAssets).
func (e *Entry) McmodAsset() int {
	for i, a := range e.Assets {
		if a.Type == AssetMcmod {
			return i
		}
	}
	return -1
}

// McmodAssets are the indexes of the assets of type "mcmod", in order.
func (e *Entry) McmodAssets() []int {
	var out []int
	for i, a := range e.Assets {
		if a.Type == AssetMcmod {
			out = append(out, i)
		}
	}
	return out
}

// Dep is a dependency: a source key ("<id>" or "<id>#<variant>", possibly
// with "@<ref>") and a version range.
type Dep struct {
	Key   string
	Range string
}

// ModpackKey is the virtual dependency that marks the entry of a modpack, and
// ModpackRange its only value (lip.toml(5), "Keys").
const (
	ModpackKey   = "@modpack"
	ModpackRange = "*"
)

// MinecraftID is the source that names the Minecraft client: the game
// dependency of a client entry, the client counterpart of BDSID. It is
// virtual: there is no repository and nothing to download; a launcher
// satisfies it with the game version of the instance, which must satisfy
// its range. Compared ASCII case-insensitively.
const MinecraftID = "github.com/LiteLDev/minecraft"

// BDSID is the source that names Bedrock Dedicated Server, the game
// dependency of a server entry. Like MinecraftID it is virtual: it is never
// fetched from a repository.
const BDSID = "github.com/LiteLDev/bds"

// BarePrefix is what a name without a path prefix stands for: "bds" is
// "github.com/LiteLDev/bds", "LeviLamina" is "github.com/LiteLDev/LeviLamina".
const BarePrefix = "github.com/LiteLDev/"

// ExpandBare is a key of "deps" (or a package argument) with a bare package
// id, one without a '/' ("bds", "minecraft", "LeviLamina#client"), written
// in full: BarePrefix and the name. Any other key is returned as it is.
func ExpandBare(key string) string {
	if key == "" || IsVirtualDependency(key) {
		return key
	}
	id := key
	if k := strings.IndexAny(id, "#@"); k >= 0 {
		id = id[:k]
	}
	if id == "" || strings.Contains(id, "/") || strings.Contains(id, ":") {
		return key
	}
	return BarePrefix + key
}

// InternalDomain is the domain of the packages lip and the launchers define
// themselves, which come from no repository: the content packages
// "levimc.internal/<type>/<key>". It is never shown to the user (DisplayID).
const InternalDomain = "levimc.internal"

// ContentPackageID is the id of the content package of an asset type
// ("mcmod", "mcpack", "mcaddon" or "mcworld") and key.
func ContentPackageID(t AssetType, key string) string {
	return InternalDomain + "/" + string(t) + "/" + key
}

// IsInternalID reports whether a package id (or identity) is in the domain
// levimc.internal, ignoring ASCII case.
func IsInternalID(id string) bool {
	return len(id) > len(InternalDomain) && id[len(InternalDomain)] == '/' &&
		equalFoldASCII(id[:len(InternalDomain)], InternalDomain)
}

// ContentType is the asset type of a content package id
// ("levimc.internal/mcpack/<uuid>" is "mcpack"), or "" for any other id.
func ContentType(id string) AssetType {
	if !IsInternalID(id) {
		return ""
	}
	rest := id[len(InternalDomain)+1:]
	t, key, ok := strings.Cut(rest, "/")
	if !ok || key == "" {
		return ""
	}
	switch at := AssetType(strings.ToLower(t)); at {
	case AssetMcmod, AssetMcpack, AssetMcaddon, AssetMcworld:
		return at
	}
	return ""
}

// DisplayID is a package id or identity as the user sees it: without the
// domain levimc.internal ("levimc.internal/mcpack/<uuid>" is
// "mcpack/<uuid>"). Only for showing: what is recorded, compared or looked
// up keeps the full id.
func DisplayID(id string) string {
	if IsInternalID(id) {
		return id[len(InternalDomain)+1:]
	}
	return id
}

// IsGameDependency reports whether a key of "deps" is a game dependency:
// MinecraftID (of a client entry) or BDSID (of a server entry), ignoring
// ASCII case, with no variant. Neither is a package: it is never fetched.
func IsGameDependency(key string) bool {
	return equalFoldASCII(key, MinecraftID) || equalFoldASCII(key, BDSID)
}

func equalFoldASCII(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := 0; i < len(a); i++ {
		x, y := a[i], b[i]
		if 'A' <= x && x <= 'Z' {
			x += 'a' - 'A'
		}
		if 'A' <= y && y <= 'Z' {
			y += 'a' - 'A'
		}
		if x != y {
			return false
		}
	}
	return true
}

// IsVirtualDependency reports whether a key of "deps" is a virtual
// dependency: it starts with "@" and names no package.
func IsVirtualDependency(key string) bool { return strings.HasPrefix(key, "@") }

// VirtualDependencyProblem is why a member of "deps" with a virtual key is not
// valid, or "" when it is valid.
func VirtualDependencyProblem(key, value string) string {
	if key != ModpackKey {
		return fmt.Sprintf("'%s' is not a virtual dependency: the only one is '%s'", key, ModpackKey)
	}
	if value != ModpackRange {
		return fmt.Sprintf("the value of '%s' must be \"%s\", not '%s'", ModpackKey, ModpackRange, value)
	}
	return ""
}

// AssetType is the "type" of an asset.
type AssetType string

const (
	// AssetSelf is the archive of the package file itself.
	AssetSelf AssetType = "self"
	// AssetZip is a ZIP archive downloaded from its URLs.
	AssetZip AssetType = "zip"
	// AssetMcmod is a ZIP archive downloaded from its URLs, with a LeviLamina
	// manifest.json at its root, written whole into mods/<its name>/.
	AssetMcmod AssetType = "mcmod"
	// AssetMcpack is a ZIP archive downloaded from its URLs holding one
	// Bedrock pack, written into the pack directories its modules name.
	AssetMcpack AssetType = "mcpack"
	// AssetMcaddon is a ZIP archive downloaded from its URLs holding Bedrock
	// packs, as .mcpack files or as directories.
	AssetMcaddon AssetType = "mcaddon"
	// AssetMcworld is a ZIP archive downloaded from its URLs holding a
	// Bedrock world, written into the worlds directory unless a world of its
	// name is there.
	AssetMcworld AssetType = "mcworld"
)

// IsBedrockContent reports whether the asset is of the type "mcpack",
// "mcaddon" or "mcworld" (protocol/workspace.md, "Bedrock content").
func (t AssetType) IsBedrockContent() bool {
	return t == AssetMcpack || t == AssetMcaddon || t == AssetMcworld
}

// Asset is an asset of an entry (EntryAsset).
type Asset struct {
	Type AssetType
	// URLs are HTTPS URLs of the same file, tried in order.
	URLs []string
	// Src is, for an asset of type "mcmod", "mcpack", "mcaddon" or
	// "mcworld" that has no URLs, the path of a file in the archive of the
	// package itself whose content is the asset (lip.toml(5), "Assets").
	Src   string
	Place []Placement
}

// Embedded reports whether the asset is a file of the archive of the package
// itself (Src) rather than a download.
func (a Asset) Embedded() bool { return a.Src != "" }

// Placement is a member of the "place" of an asset (EntryPlacement).
type Placement struct {
	Src  string
	Dest string
}

// PlacementForm is the form of a placement, which its src decides.
type PlacementForm int

const (
	PlacementFile PlacementForm = iota
	PlacementDirectory
	PlacementGlob
)

func (f PlacementForm) String() string {
	switch f {
	case PlacementFile:
		return "file"
	case PlacementDirectory:
		return "directory"
	default:
		return "glob"
	}
}

// Form is the glob form when src contains '*', '?' or '['; otherwise the
// directory form when src is "" or ends with '/'; otherwise the file form.
func (p Placement) Form() PlacementForm {
	switch {
	case strings.ContainsAny(p.Src, "*?["):
		return PlacementGlob
	case p.Src == "" || strings.HasSuffix(p.Src, "/"):
		return PlacementDirectory
	}
	return PlacementFile
}

// Hooks are the "hooks" of an entry.
type Hooks struct {
	PreInstall    []string
	PostInstall   []string
	PreUninstall  []string
	PostUninstall []string
}

// LockFile is the state file (protocol/workspace.md §7.1).
type LockFile struct {
	Format int
	// Side is "server" or "client".
	Side string
	// Platform is a .NET runtime identifier.
	Platform string
	// Packages are in installation order.
	Packages []LockedPackage
}

// LockedPackage is an installed package in the state file.
type LockedPackage struct {
	// Manifest is its package file as protocol/package.md §4 read it (for a
	// package read from a tooth.json, the derived one); a *doc.Object when
	// set. Its "id" is the package id and its "version" the version.
	Manifest any
	// Variant is the variant of its source.
	Variant string
	// Explicit is whether a request named it (as opposed to a dependency).
	Explicit bool
	// Ref is the source of the request or the key of the dependency it was
	// resolved for; a local path as the file: URI of its absolute path.
	Ref string
	// Commit is, for a package from a remote repository, the commit its
	// archive was at (lowercase hex); "" when absent.
	Commit string
	// Files are the owned files, workspace-relative, '/'-separated and in the
	// mods/ form.
	Files []string
	// Overrides are the files of other installed packages that this package
	// overrode, backed up under .lip/overrides/; nil when it overrode none.
	Overrides []FileOverride
	// Worlds are the world directories (workspace-relative, '/'-separated)
	// that its "mcworld" assets went to (the state file's "worlds", left out
	// when empty). A world is not owned: uninstalling the package keeps it;
	// they only say which worlds came from it.
	Worlds []string
	// HooksConfirmed is the hooks hash (HooksHash) of the package whose hook
	// commands the user let run (the state file's "hooks_confirmed", as lip
	// writes it); "" when none.
	HooksConfirmed string
}

// FileOverride is one file of another installed package that a package
// overrode (the state file's "overrides").
type FileOverride struct {
	// Path is the workspace-relative, '/'-separated path of the file.
	Path string
	// Owner is the identity of the package that owned the file before.
	Owner string
	// Backup is the SHA-256 (64 lowercase hex digits) of the saved copy in
	// .lip/overrides/<Backup>.
	Backup string
	// Executable is whether the saved copy had mode 0755 off Windows.
	Executable bool
}
