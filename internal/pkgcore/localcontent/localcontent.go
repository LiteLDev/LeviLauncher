// Package localcontent makes the content packages of levimc.internal
// (pkgmodel.InternalDomain): the packages a launcher defines itself for a
// mod, pack, add-on or world that is no LeviMC package, so that importing
// one goes through the package engine and the workspace records it.
//
// A content package is identified by its content:
//
//   - a mod is levimc.internal/mcmod/<mod name>;
//   - a pack is levimc.internal/mcpack/<header uuid, lowercase>;
//   - an add-on is levimc.internal/mcaddon/<slug of its file name>;
//   - a world is levimc.internal/mcworld/<slug of its level name, else of
//     its file name>.
//
// Its version is the version its manifest.json gives as a.b.c, otherwise
// 0.0.0. Its package file (lip.toml) has one client entry with one embedded
// asset of its type, the content as a ZIP archive. The archive of the
// package is kept in the workspace, at .lip/local/<sha256 of the archive>,
// which the state file records as the source of the package, so that it
// never depends on the file the user picked and never goes to the network
// (engine/internal.go).
package localcontent

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/liteldev/LeviLauncher/internal/pkgcore/archive"
	"github.com/liteldev/LeviLauncher/internal/pkgcore/doc"
	"github.com/liteldev/LeviLauncher/internal/pkgcore/install"
	"github.com/liteldev/LeviLauncher/internal/pkgcore/pkgfile"
	"github.com/liteldev/LeviLauncher/internal/pkgcore/pkgmodel"
	"github.com/liteldev/LeviLauncher/internal/pkgcore/ref"
	"github.com/liteldev/LeviLauncher/internal/pkgcore/txn"
)

// LocalDir is the directory, below the workspace root, of the archives of
// the content packages.
const LocalDir = pkgmodel.MetaDir + "/local"

// Content is a mod, pack, add-on or world to make a content package of.
type Content struct {
	// Type is "mcmod", "mcpack", "mcaddon" or "mcworld".
	Type pkgmodel.AssetType
	// Src holds the content: a ZIP archive or a directory.
	Src archive.Source
	// Dir is the directory of Src that is the content, "" for the whole of
	// it; for a mod, the directory of its manifest.json.
	Dir string
	// Name is the name of the file or folder the content came from, which
	// names an add-on or a world without a level name, and the embedded file.
	Name string
	// Folder is whether Name is that of a folder, whose name has no
	// extension to drop.
	Folder bool
}

// Package is the content package of a Content.
type Package struct {
	ID      string
	Version string
	// Name is the info.name of the package: the mod name, the pack name, or
	// the level or file name.
	Name string
	Type pkgmodel.AssetType
	// Manifest is the lip.toml of the package; Document is it parsed.
	Manifest []byte
	Document *pkgmodel.Document

	content Content
	src     string
}

// Read reads the identity of content and makes its content package, with an
// entry for the client side and the platform.
func Read(c Content, platform string) (*Package, error) {
	c.Dir = strings.Trim(c.Dir, "/")
	src := c.Src
	if c.Dir != "" {
		src = &subSource{src: c.Src, prefix: c.Dir + "/"}
	}
	stem := filepath.Base(c.Name)
	if !c.Folder {
		stem = strings.TrimSuffix(stem, filepath.Ext(stem))
	}
	p := &Package{Type: c.Type, Version: "0.0.0", content: c}
	var key string
	switch c.Type {
	case pkgmodel.AssetMcmod:
		data, err := readFile(src, pkgmodel.ModManifestFileName)
		if err != nil {
			return nil, fmt.Errorf("the mod has no %s at its root: %w", pkgmodel.ModManifestFileName, err)
		}
		name, err := pkgfile.ReadModName(data, "the mod "+c.Name)
		if err != nil {
			return nil, err
		}
		key, p.Name = name, name
		var m map[string]any
		if json.Unmarshal(data, &m) == nil {
			p.Version = versionOf(m["version"])
		}
	case pkgmodel.AssetMcpack:
		dir, header, err := install.FindPack(src)
		if err != nil {
			return nil, err
		}
		if header == nil {
			return nil, errors.New("it has no manifest.json of a pack (a JSON object with header.uuid, a UUID," +
				" and header.version)")
		}
		key = header.ID
		p.Version = versionOf(header.Version)
		manifest := "manifest.json"
		if dir != "" {
			manifest = dir + "/" + manifest
		}
		if data, err := readFile(src, manifest); err == nil {
			if v, err := install.ParseLenientJSON(data); err == nil {
				if o, ok := v.(*doc.Object); ok {
					if h, ok := o.Get("header"); ok {
						if ho, ok := h.(*doc.Object); ok {
							if n, ok := ho.Get("name"); ok {
								p.Name, _ = n.(string)
							}
						}
					}
				}
			}
		}
		if strings.TrimSpace(p.Name) == "" {
			p.Name = stem
		}
	case pkgmodel.AssetMcaddon:
		key, p.Name = Slug(stem), stem
	case pkgmodel.AssetMcworld:
		_, levelName, ok, err := install.FindWorld(src)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, errors.New("it has no level.dat of a world")
		}
		p.Name = levelName
		if Slug(levelName) == "content" {
			p.Name = stem
		}
		key = Slug(p.Name)
	default:
		return nil, fmt.Errorf("'%s' is no type of content", c.Type)
	}
	p.ID = pkgmodel.ContentPackageID(c.Type, key)
	if err := ref.CheckModulePath(p.ID); err != nil {
		return nil, fmt.Errorf("'%s' is not a valid package id: %w", p.ID, err)
	}
	p.src = "content/" + safeFileName(stem) + "." + string(c.Type)
	p.content.Src = src
	if err := p.makeManifest(platform); err != nil {
		return nil, err
	}
	return p, nil
}

func (p *Package) makeManifest(platform string) error {
	asset := doc.NewObject()
	asset.Set("type", string(p.Type))
	asset.Set("src", p.src)
	entry := doc.NewObject()
	entry.Set("side", pkgmodel.SideClient)
	entry.Set("platform", platform)
	entry.Set("assets", []any{asset})
	variants := doc.NewObject()
	variants.Set("", []any{entry})
	root := doc.NewObject()
	root.Set(pkgmodel.FormatKey, json.Number(strconv.Itoa(pkgmodel.Format)))
	root.Set("id", p.ID)
	root.Set("version", p.Version)
	if name := strings.TrimSpace(p.Name); name != "" {
		info := doc.NewObject()
		// Strings of a package file are Scriban templates, in which "{{"
		// opens code.
		info.Set("name", strings.ReplaceAll(name, "{{", `{{"{{"}}`))
		root.Set("info", info)
	}
	root.Set("variants", variants)
	data, err := doc.MarshalTOML(root)
	if err != nil {
		return err
	}
	d, err := pkgfile.ParseTOML(data)
	if err != nil {
		return err
	}
	p.Manifest, p.Document = data, d
	return nil
}

// Src is the path, in the archive of the package, of its embedded asset.
func (p *Package) Src() string { return p.src }

// ContentSource is the content of the package, the files of its asset.
func (p *Package) ContentSource() archive.Source { return p.content.Src }

// fixedTime is the time of every file of an archive Store writes, so that
// the same content always makes the same archive.
var fixedTime = time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)

// Store writes the archive of the package into the workspace root, at
// .lip/local/<sha256 of the archive>, and returns its absolute path. The
// same content gives the same archive, which is written once.
func (p *Package) Store(root string) (string, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	if err := txn.EnsureMetaDir(abs); err != nil {
		return "", err
	}
	dir := filepath.Join(abs, filepath.FromSlash(LocalDir))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	tmp, err := os.CreateTemp(dir, ".content-*.tmp")
	if err != nil {
		return "", err
	}
	defer os.Remove(tmp.Name())
	hash := sha256.New()
	if err := p.write(io.MultiWriter(tmp, hash)); err != nil {
		tmp.Close()
		return "", err
	}
	if err := tmp.Close(); err != nil {
		return "", err
	}
	target := filepath.Join(dir, hex.EncodeToString(hash.Sum(nil)))
	if info, err := os.Stat(target); err == nil && info.Mode().IsRegular() {
		return target, nil
	}
	if err := os.Rename(tmp.Name(), target); err != nil {
		return "", err
	}
	return target, nil
}

// write writes the archive of the package: its lip.toml and the content as
// the ZIP archive of its asset, each file at the fixed time, in order.
func (p *Package) write(out io.Writer) error {
	zw := zip.NewWriter(out)
	f, err := zw.CreateHeader(&zip.FileHeader{Name: pkgmodel.PackageFileName, Method: zip.Deflate, Modified: fixedTime})
	if err != nil {
		return err
	}
	if _, err := f.Write(p.Manifest); err != nil {
		return err
	}
	// The inner archive is compressed; store it as it is.
	inner, err := zw.CreateHeader(&zip.FileHeader{Name: p.src, Method: zip.Store, Modified: fixedTime})
	if err != nil {
		return err
	}
	if err := writeZip(p.content.Src, inner); err != nil {
		return err
	}
	return zw.Close()
}

// writeZip writes the files of a source as a ZIP archive, in ordinal order.
func writeZip(src archive.Source, out io.Writer) error {
	keys, err := archive.ListKeys(src)
	if err != nil {
		return err
	}
	keys = append([]string(nil), keys...)
	sort.Strings(keys)
	zw := zip.NewWriter(out)
	for _, k := range keys {
		w, err := zw.CreateHeader(&zip.FileHeader{Name: k, Method: zip.Deflate, Modified: fixedTime})
		if err != nil {
			return err
		}
		r, err := src.Open(k)
		if err != nil {
			return err
		}
		_, err = io.Copy(w, r)
		r.Close()
		if err != nil {
			return err
		}
	}
	return zw.Close()
}

func readFile(src archive.Source, key string) ([]byte, error) {
	r, err := src.Open(key)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	return io.ReadAll(r)
}

// subSource is the files of a directory of a source.
type subSource struct {
	src    archive.Source
	prefix string
}

func (s *subSource) Keys() []string {
	var out []string
	for _, k := range s.src.Keys() {
		if strings.HasPrefix(k, s.prefix) && len(k) > len(s.prefix) {
			out = append(out, k[len(s.prefix):])
		}
	}
	return out
}

func (s *subSource) Open(key string) (io.ReadCloser, error) { return s.src.Open(s.prefix + key) }

func (s *subSource) Size(key string) (int64, bool) { return s.src.Size(s.prefix + key) }

var (
	versionText = regexp.MustCompile(`^\s*v?([0-9]+)\.([0-9]+)\.([0-9]+)`)
	majorOnly   = regexp.MustCompile(`^v[0-9]+$`)
)

// versionOf is a version of a manifest.json as a.b.c: an array [a, b, c,
// ...] of numbers, or a string starting with "a.b.c"; otherwise 0.0.0.
func versionOf(v any) string {
	parts := make([]uint64, 0, 3)
	switch t := v.(type) {
	case []any:
		for _, n := range t {
			if len(parts) == 3 {
				break
			}
			var x uint64
			var ok bool
			switch m := n.(type) {
			case float64:
				x, ok = uint64(m), m >= 0 && m == float64(uint64(m))
			case json.Number:
				i, err := strconv.ParseUint(string(m), 10, 64)
				x, ok = i, err == nil
			default:
				if i, isInt := doc.IntegerMember(n); isInt && i >= 0 {
					x, ok = uint64(i), true
				}
			}
			if !ok {
				return "0.0.0"
			}
			parts = append(parts, x)
		}
	case string:
		m := versionText.FindStringSubmatch(t)
		if m == nil {
			return "0.0.0"
		}
		for _, s := range m[1:] {
			x, err := strconv.ParseUint(s, 10, 64)
			if err != nil {
				return "0.0.0"
			}
			parts = append(parts, x)
		}
	}
	if len(parts) != 3 {
		return "0.0.0"
	}
	return fmt.Sprintf("%d.%d.%d", parts[0], parts[1], parts[2])
}

// Slug is the key of an add-on or a world: its name lowercased, with every
// run of characters other than a-z and 0-9 made one '-', and no '-' at
// either end; "content" when nothing is left. A slug never looks like a
// major version suffix ("v2"), which a package id cannot end with.
func Slug(name string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(name) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			dash = false
		} else if b.Len() > 0 && !dash {
			b.WriteByte('-')
			dash = true
		}
	}
	s := strings.Trim(b.String(), "-")
	switch {
	case s == "":
		return "content"
	case majorOnly.MatchString(s):
		return s + "-content"
	}
	return s
}

var unsafeFileChars = regexp.MustCompile(`[<>:"/\\|?*{}\x00-\x1f]`)

// safeFileName is a name for the embedded file: without characters that a
// file name or a path of a package file cannot hold.
func safeFileName(name string) string {
	s := strings.Trim(strings.TrimSpace(unsafeFileChars.ReplaceAllString(name, "_")), ". ")
	if s == "" || s == ".." {
		return "content"
	}
	return path.Base(s)
}
