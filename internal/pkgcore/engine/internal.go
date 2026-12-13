package engine

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/liteldev/LeviLauncher/internal/pkgcore/install"
	"github.com/liteldev/LeviLauncher/internal/pkgcore/pkgfile"
	"github.com/liteldev/LeviLauncher/internal/pkgcore/pkgmodel"
	"github.com/liteldev/LeviLauncher/internal/pkgcore/ref"
)

// The packages of levimc.internal (pkgmodel.InternalDomain): the content
// packages "levimc.internal/<type>/<key>" a launcher defines itself for a
// mod, pack, add-on or world it imports or adopts, whose archive it keeps in
// the workspace (.lip/local/<sha256>) and records as the source of the
// package. They are in no repository: a source naming one resolves only to
// the installed copy, read from that archive, and never goes to the network.

// resolveInternal is step 1 and 2 for a content package of levimc.internal:
// the installed package of the id, from the archive its state records.
func (r *resolver) resolveInternal(w *walk) (*candidate, error) {
	source := w.source
	var refs []ref.Ref
	if r.installedLocal != nil {
		refs = r.installedLocal(source.Target)
	}
	if len(refs) == 0 {
		w.report(source.String(), fmt.Sprintf("it is a content package of %s, which comes only from a file"+
			" imported into this instance and is never downloaded; it is not installed here, so import the"+
			" file again", pkgmodel.InternalDomain), nil)
		return nil, nil
	}
	for _, local := range refs {
		plain, err := local.WithVariant("")
		if err != nil {
			continue
		}
		a, err := r.archives.do(plain.Target, func() (*archiveHandle, error) {
			return r.provider.Open(w.ctx, plain)
		})
		if err != nil {
			if !isUnavailable(err) {
				return nil, err
			}
			w.report(source.String(), err.Error(), err)
			continue
		}
		c, err := r.resolveArchive(w, a, nil)
		if c != nil {
			c.recordRef = local.String()
		}
		if err != nil || c != nil {
			return c, err
		}
	}
	return nil, nil
}

// installedLocalSources are the sources of the installed packages of an id
// that a local path names.
func installedLocalSources(packages []pkgmodel.LockedPackage, id string) []ref.Ref {
	var out []ref.Ref
	for i := range packages {
		p := &packages[i]
		if !ref.NamesEqual(stringMember(p.Manifest, "id"), id) {
			continue
		}
		if source, _, ok := ref.TryParse(p.Ref, true); ok && source.Kind == ref.KindFile {
			out = append(out, source)
		}
	}
	return out
}

// localContentChanges handles a single independent Bedrock import, replacement
// or removal. Keep the regular transaction and file conflict checks, but don't
// resolve unrelated remote packages. Installing a mod still needs mod-name
// collision checks against them; removing one does not, as PlanUninstall keeps
// the files of other packages and restores the files it overrode.
func (ws *workspace) localContentChanges(id string, next *candidate) (changeSet, bool) {
	kind := pkgmodel.ContentType(id)
	if kind != pkgmodel.AssetMcpack && kind != pkgmodel.AssetMcaddon && kind != pkgmodel.AssetMcworld &&
		!(kind == pkgmodel.AssetMcmod && next == nil) {
		return changeSet{}, false
	}
	standalone := func(e *pkgmodel.Entry) bool {
		h := e.Hooks
		return !e.Modpack && len(e.Assets) == 1 && e.Assets[0].Type == kind && e.Assets[0].Embedded() &&
			len(e.Deps)+len(e.Purge)+len(h.PreInstall)+len(h.PostInstall)+len(h.PreUninstall)+len(h.PostUninstall) == 0
	}
	if next != nil && (next.variant != "" || !standalone(next.entry)) {
		return changeSet{}, false
	}
	existing := -1
	for i := range ws.lock.Packages {
		p := &ws.lock.Packages[i]
		entry, err := lockedEntry(p, ws.env)
		if err != nil {
			return changeSet{}, false
		}
		if ref.NamesEqual(install.LockedIdentity(p), id) {
			if existing >= 0 || !p.Explicit || p.Variant != "" || !standalone(entry) {
				return changeSet{}, false
			}
			existing = i
		}
		for _, dep := range entry.Deps {
			source, err := ref.Parse(dep.Key, false)
			if err != nil || ref.NamesEqual(source.Target, id) {
				return changeSet{}, false
			}
		}
	}
	if kind == pkgmodel.AssetMcmod && existing >= 0 && ws.overriddenByAnother(existing) {
		return changeSet{}, false
	}
	var cs changeSet
	if existing >= 0 {
		if next != nil && isSamePackage(&ws.lock.Packages[existing], next) {
			return cs, true
		}
		cs.changes = append(cs.changes, change{kind: uninstallChange, origin: existing})
	}
	if next != nil {
		cs.changes = append(cs.changes, change{kind: installChange, candidate: next, explicit: true})
	}
	return cs, true
}

// overriddenByAnother reports whether another installed package overrode a
// file of package i. PlanUninstall restores only the overrides the package
// itself made, so such a removal falls back to the general solver.
func (ws *workspace) overriddenByAnother(i int) bool {
	owned := map[string]bool{}
	for _, file := range ws.lock.Packages[i].Files {
		owned[foldFilePath(file)] = true
	}
	for j := range ws.lock.Packages {
		if j == i {
			continue
		}
		for _, o := range ws.lock.Packages[j].Overrides {
			if owned[foldFilePath(o.Path)] {
				return true
			}
		}
	}
	return false
}

func foldFilePath(path string) string {
	return strings.ToLower(strings.ReplaceAll(path, `\`, "/"))
}

// installedModName is the mod name of an installed package, read from the
// manifest.json of its folder in mods/ that the state file records, instead
// of its archive, which a remote package would download. false when it is no
// mod or the manifest is gone, so that the archive decides.
func installedModName(root string, p *pkgmodel.LockedPackage) (string, bool) {
	for _, file := range p.Files {
		parts := strings.Split(filepath.ToSlash(file), "/")
		if len(parts) != 3 || !strings.EqualFold(parts[0], pkgmodel.ModsDir) ||
			!strings.EqualFold(parts[2], pkgmodel.ModManifestFileName) {
			continue
		}
		full := filepath.FromSlash(file)
		if !filepath.IsAbs(full) {
			full = filepath.Join(root, full)
		}
		data, err := os.ReadFile(full)
		if err != nil {
			continue
		}
		name, err := pkgfile.ReadModName(data, "the mod "+parts[1])
		if err == nil {
			return name, true
		}
	}
	return "", false
}
