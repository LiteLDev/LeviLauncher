package localcontent

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/liteldev/LeviLauncher/internal/pkgcore/archive"
	"github.com/liteldev/LeviLauncher/internal/pkgcore/compat"
	"github.com/liteldev/LeviLauncher/internal/pkgcore/install"
	"github.com/liteldev/LeviLauncher/internal/pkgcore/pkgfile"
	"github.com/liteldev/LeviLauncher/internal/pkgcore/pkgmodel"
	"github.com/liteldev/LeviLauncher/internal/pkgcore/ref"
	"github.com/liteldev/LeviLauncher/internal/pkgcore/txn"
)

// Adoption: the mods (mods/<folder>), packs and worlds of a workspace that
// no package owns, put there by hand or by an older launcher, are recorded
// as the explicitly installed content packages they are, so that the
// workspace knows them as it knows what it installed: they can be exported,
// updated by importing them again, and uninstalled.
//
// Only the state file and .lip/local change: the files stay where they are
// and are recorded as the files of their package (a world is recorded as a
// world of its package, which never owns it). Content whose identity cannot
// be read, or whose content package is installed already, is left alone. A
// second adoption finds nothing new.

// Adopt adopts the content of the workspace root no package owns: the mods
// of mods/, the packs of the pack directories of the layout, and the worlds
// of its world directory. A new state file gets the platform. logf is told
// what is adopted and what is skipped and why. It does nothing while
// another process holds the workspace, after an interrupted operation (the
// next operation finishes or undoes it first), or for a workspace whose
// tooth_lock.json the engine has yet to migrate. It returns the ids of the
// packages it recorded.
func Adopt(root string, layout *install.BedrockLayout, platform string, logf func(string)) ([]string, error) {
	if logf == nil {
		logf = func(string) {}
	}
	root, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	if info, err := os.Stat(root); err != nil || !info.IsDir() {
		return nil, nil
	}
	if txn.HasJournal(root) {
		return nil, nil
	}
	lf, exists, err := pkgfile.LoadWorkspace(root)
	if err != nil {
		return nil, err
	}
	if !exists {
		if _, ok := compat.ReadToothLock(root); ok {
			return nil, nil
		}
	}
	var candidates []candidate
	scan := func() {
		candidates = scanWorkspace(root, layout, lf, logf)
	}
	scan()
	if len(candidates) == 0 {
		return nil, nil
	}

	if err := txn.EnsureMetaDir(root); err != nil {
		return nil, err
	}
	mutex, err := txn.Lock(root)
	if err != nil {
		var busy *txn.BusyError
		if errors.As(err, &busy) {
			return nil, nil
		}
		return nil, err
	}
	defer mutex.Close()
	// Read again under the lock: an operation may have finished meanwhile.
	if txn.HasJournal(root) {
		return nil, nil
	}
	if lf, exists, err = pkgfile.LoadWorkspace(root); err != nil {
		return nil, err
	}
	scan()
	if !exists {
		lf = &pkgmodel.LockFile{Format: pkgmodel.Format, Side: pkgmodel.SideClient, Platform: platform}
	}
	if lf.Side != pkgmodel.SideClient {
		return nil, nil
	}

	var adopted []string
	installed := map[string]bool{}
	for i := range lf.Packages {
		installed[ref.Fold(stringMember(lf.Packages[i].Manifest, "id"))] = true
	}
	for _, c := range candidates {
		p, err := Read(c.content, lf.Platform)
		if err != nil {
			logf(fmt.Sprintf("Not adopting %s: %v", c.label, err))
			continue
		}
		if installed[ref.Fold(p.ID)] {
			logf(fmt.Sprintf("Not adopting %s: the package %s is installed already.", c.label, p.ID))
			continue
		}
		archivePath, err := p.Store(root)
		if err != nil {
			logf(fmt.Sprintf("Not adopting %s: cannot store its archive: %v", c.label, err))
			continue
		}
		source, err := ref.FromFile(archivePath, "")
		if err != nil {
			logf(fmt.Sprintf("Not adopting %s: %v", c.label, err))
			continue
		}
		installed[ref.Fold(p.ID)] = true
		lf.Packages = append(lf.Packages, pkgmodel.LockedPackage{
			Manifest: p.Document.Raw,
			Explicit: true,
			Ref:      source.String(),
			Files:    append([]string{}, c.files...),
			Worlds:   c.worlds,
		})
		adopted = append(adopted, p.ID)
		logf(fmt.Sprintf("Adopted %s as %s %s.", c.label, pkgmodel.DisplayID(p.ID), p.Version))
	}
	if len(adopted) == 0 {
		return nil, nil
	}
	if err := pkgfile.ValidateWorkspace(lf); err != nil {
		return nil, err
	}
	if err := pkgfile.SaveWorkspace(root, lf); err != nil {
		return nil, err
	}
	return adopted, nil
}

// candidate is content found to adopt, with the files and worlds its
// package records.
type candidate struct {
	label   string
	content Content
	files   []string
	worlds  []string
}

// scanWorkspace finds the content of the workspace no package owns.
func scanWorkspace(root string, layout *install.BedrockLayout, lf *pkgmodel.LockFile,
	logf func(string)) []candidate {
	owned := map[string]bool{}
	worlds := map[string]bool{}
	if lf != nil {
		for i := range lf.Packages {
			for _, f := range lf.Packages[i].Files {
				owned[foldPath(f)] = true
			}
			for _, w := range lf.Packages[i].Worlds {
				worlds[foldPath(w)] = true
			}
		}
	}
	ownsBelow := func(dir string) bool {
		prefix := foldPath(dir) + "/"
		for f := range owned {
			if strings.HasPrefix(f, prefix) {
				return true
			}
		}
		return false
	}

	var out []candidate
	add := func(typ pkgmodel.AssetType, recorded, full string, asWorld bool) {
		src, err := archive.NewDirectorySource(full)
		if err != nil {
			logf(fmt.Sprintf("Not adopting %s: %v", recorded, err))
			return
		}
		c := candidate{label: recorded, content: Content{Type: typ, Src: src, Name: filepath.Base(full), Folder: true}}
		if asWorld {
			c.worlds = []string{recorded}
		} else {
			for _, k := range src.Keys() {
				c.files = append(c.files, recorded+"/"+k)
			}
			sort.Strings(c.files)
			if len(c.files) == 0 {
				return
			}
		}
		out = append(out, c)
	}

	// Mods: a folder of mods/ with the manifest.json of a mod (a disabled
	// mod has none).
	modsDir := filepath.Join(root, pkgmodel.ModsDir)
	for _, folder := range subdirs(modsDir) {
		recorded := pkgmodel.ModsDir + "/" + folder
		if ownsBelow(recorded) || !isFile(filepath.Join(modsDir, folder, pkgmodel.ModManifestFileName)) {
			continue
		}
		add(pkgmodel.AssetMcmod, recorded, filepath.Join(modsDir, folder), false)
	}
	if layout == nil || layout.Unavailable != "" {
		return out
	}

	// Packs: a folder of a pack directory of the layout with the
	// manifest.json of a pack.
	for _, dir := range []string{layout.BehaviorPacks, layout.ResourcePacks, layout.SkinPacks} {
		dir = strings.TrimRight(dir, "/")
		if dir == "" {
			continue
		}
		full := layoutPath(root, dir)
		for _, folder := range subdirs(full) {
			recorded := dir + "/" + folder
			if ownsBelow(recorded) || !isFile(filepath.Join(full, folder, "manifest.json")) {
				continue
			}
			add(pkgmodel.AssetMcpack, recorded, filepath.Join(full, folder), false)
		}
	}

	// Worlds: a folder of the world directory of the layout with a level.dat.
	if dir := strings.TrimRight(layout.Worlds, "/"); dir != "" {
		full := layoutPath(root, dir)
		for _, folder := range subdirs(full) {
			recorded := dir + "/" + folder
			if worlds[foldPath(recorded)] || !isFile(filepath.Join(full, folder, "level.dat")) {
				continue
			}
			add(pkgmodel.AssetMcworld, recorded, filepath.Join(full, folder), true)
		}
	}
	return out
}

// layoutPath is the full path of a directory of a Bedrock layout: relative
// to the workspace root, or absolute.
func layoutPath(root, dir string) string {
	p := filepath.FromSlash(dir)
	if filepath.IsAbs(p) {
		return filepath.Clean(p)
	}
	return filepath.Join(root, p)
}

func foldPath(p string) string {
	return strings.ToLower(strings.TrimRight(strings.ReplaceAll(p, `\`, "/"), "/"))
}

func subdirs(dir string) []string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		if e.IsDir() && !strings.HasPrefix(e.Name(), ".") {
			out = append(out, e.Name())
		}
	}
	sort.Strings(out)
	return out
}

func isFile(p string) bool {
	info, err := os.Stat(p)
	return err == nil && info.Mode().IsRegular()
}

func stringMember(manifest any, name string) string {
	type getter interface{ Get(string) (any, bool) }
	if o, ok := manifest.(getter); ok {
		if v, ok := o.Get(name); ok {
			s, _ := v.(string)
			return s
		}
	}
	return ""
}
