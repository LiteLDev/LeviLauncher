package engine

import (
	"fmt"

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
