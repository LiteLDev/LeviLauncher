package install

import (
	"github.com/liteldev/LeviLauncher/internal/pkgcore/pkgmodel"
	"github.com/liteldev/LeviLauncher/internal/pkgcore/ref"
)

// FileOwners is which package owns each file of the workspace while an
// operation is applied (protocol/workspace.md §4): the files of the
// installed packages, less those of the packages uninstalled so far, and the
// files written so far. Each path holds a stack of owners in installation
// order, so that overriding a file pushes the overriding package on top and
// releasing it restores the previous owner. Paths are workspace-relative,
// '/'-separated and by their long names (Installer.Owners); they are
// compared ignoring case on Windows.
type FileOwners struct {
	owners map[string][]string // pathKey -> identities, the active owner last
}

// NewFileOwners returns owners of no file.
func NewFileOwners() *FileOwners { return &FileOwners{owners: map[string][]string{}} }

// OwnerOf is the identity of the active package owning the file; false when
// no package owns it.
func (o *FileOwners) OwnerOf(path string) (string, bool) {
	stack := o.owners[pathKey(path)]
	if len(stack) == 0 {
		return "", false
	}
	return stack[len(stack)-1], true
}

// TryAdd records that the package owns the file, unless a package owns it
// already.
func (o *FileOwners) TryAdd(path, identity string) {
	key := pathKey(path)
	if len(o.owners[key]) == 0 {
		o.owners[key] = []string{identity}
	}
}

// Add records that the package is now the active owner of the file: it moves
// to the top of the path's stack of owners.
func (o *FileOwners) Add(path, identity string) {
	key := pathKey(path)
	o.owners[key] = append(without(o.owners[key], identity), identity)
}

// ReleasePath removes the package from the owners of one path, so that the
// previous owner, if any, owns it again.
func (o *FileOwners) ReleasePath(path, identity string) {
	key := pathKey(path)
	stack, ok := o.owners[key]
	if !ok {
		return
	}
	if stack = without(stack, identity); len(stack) == 0 {
		delete(o.owners, key)
	} else {
		o.owners[key] = stack
	}
}

// Release records that the package owns no file any more, as it has been
// uninstalled, restoring the owners below it.
func (o *FileOwners) Release(identity string) {
	for key, stack := range o.owners {
		if stack = without(stack, identity); len(stack) == 0 {
			delete(o.owners, key)
		} else {
			o.owners[key] = stack
		}
	}
}

// without is stack less the entries naming identity.
func without(stack []string, identity string) []string {
	out := stack[:0:0]
	for _, owner := range stack {
		if !ref.NamesEqual(owner, identity) {
			out = append(out, owner)
		}
	}
	return out
}

// Owners is the owners of the files of the installed packages
// (protocol/workspace.md §4), by the long names of the files. Packages are
// recorded in installation order, so that a package that overrode a file of
// another is its active owner.
func (in *Installer) Owners(root string, packages []pkgmodel.LockedPackage) *FileOwners {
	full := absRoot(root)
	names := make(spellingCache)
	owners := NewFileOwners()
	for i := range packages {
		identity := LockedIdentity(&packages[i])
		for _, recorded := range packages[i].Files {
			file := normalizeRelative(recorded)
			if long, ok := in.resolveName(full, file, names); ok {
				file = long
			}
			owners.Add(file, identity)
		}
	}
	return owners
}
