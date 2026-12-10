// Package modorder computes the order the native loader loads the Mods of an
// instance in, and writes it to mods/.load_order.json before a launch.
//
// A Mod comes after the Mods of the packages its package depends on (the
// dependencies recorded in .lip/state.json); Mods that do not depend on each
// other, and Mods no package owns, are ordered by folder name. The native
// loader reads the file and falls back to folder name order without it.
package modorder

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"

	json "github.com/goccy/go-json"

	"github.com/liteldev/LeviLauncher/internal/pkgcore/graph"
	"github.com/liteldev/LeviLauncher/internal/pkgcore/install"
	"github.com/liteldev/LeviLauncher/internal/pkgcore/pkgfile"
	"github.com/liteldev/LeviLauncher/internal/pkgcore/pkgmodel"
	"github.com/liteldev/LeviLauncher/internal/pkgcore/ref"
)

// FileName is the order file, relative to the mods directory.
const FileName = ".load_order.json"

// File is the content of the order file.
type File struct {
	FormatVersion int `json:"format_version"`
	// Order are the Mod folder names under mods/, in load order.
	Order []string `json:"order"`
}

// node is a Mod folder and the package that owns it, if any.
type node struct {
	folder string
	pkg    int // index into the state file's packages, or -1
}

// Compute is the load order of the Mod folders under <instanceDir>/mods.
func Compute(instanceDir string) ([]string, error) {
	modsDir := filepath.Join(instanceDir, "mods")
	entries, err := os.ReadDir(modsDir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	var folders []string
	for _, e := range entries {
		name := e.Name()
		if !e.IsDir() || strings.HasPrefix(name, ".") {
			continue
		}
		folders = append(folders, name)
	}
	var packages []pkgmodel.LockedPackage
	side, platform := "", ""
	if lf, ok, err := pkgfile.LoadWorkspace(instanceDir); err == nil && ok && lf != nil {
		packages = lf.Packages
		side, platform = lf.Side, lf.Platform
	}
	return order(folders, packages, side, platform), nil
}

// order sorts folders by dependency, ties by folder name.
func order(folders []string, packages []pkgmodel.LockedPackage, side, platform string) []string {
	owner := map[string]int{} // folded folder name -> package index
	for i, p := range packages {
		for _, f := range p.Files {
			rest, ok := strings.CutPrefix(f, "mods/")
			if !ok {
				continue
			}
			folder, _, _ := strings.Cut(rest, "/")
			if folder != "" {
				if _, seen := owner[ref.Fold(folder)]; !seen {
					owner[ref.Fold(folder)] = i
				}
			}
		}
	}
	nodes := make([]node, len(folders))
	for i, f := range folders {
		pkg, ok := owner[ref.Fold(f)]
		if !ok {
			pkg = -1
		}
		nodes[i] = node{folder: f, pkg: pkg}
	}
	slices.SortStableFunc(nodes, func(a, b node) int {
		if c := strings.Compare(ref.Fold(a.folder), ref.Fold(b.folder)); c != 0 {
			return c
		}
		return strings.Compare(a.folder, b.folder)
	})

	// Package ids each package depends on, folded.
	deps := make([][]string, len(packages))
	for i := range packages {
		deps[i] = dependencyIDs(&packages[i], side, platform)
	}
	ids := make([]string, len(packages))
	for i := range packages {
		ids[i] = ref.Fold(packageID(&packages[i]))
	}

	order := graph.InstallOrderIndices(len(nodes), func(i int) []int {
		p := nodes[i].pkg
		if p < 0 {
			return nil
		}
		var out []int
		for _, dep := range deps[p] {
			for j, n := range nodes {
				if n.pkg >= 0 && n.pkg != p && ids[n.pkg] == dep {
					out = append(out, j)
				}
			}
		}
		return out
	})
	result := make([]string, len(order))
	for k, i := range order {
		result[k] = nodes[i].folder
	}
	return result
}

func packageID(p *pkgmodel.LockedPackage) string {
	id := install.LockedIdentity(p)
	if k := strings.IndexByte(id, '#'); k >= 0 {
		id = id[:k]
	}
	return id
}

// dependencyIDs are the folded package ids (without variant) a package
// depends on in the entry for the workspace environment.
func dependencyIDs(p *pkgmodel.LockedPackage, side, platform string) []string {
	document, err := pkgfile.Parse(p.Manifest)
	if err != nil || document == nil {
		return nil
	}
	entry := document.SelectEntry(p.Variant, side, platform)
	if entry == nil {
		return nil
	}
	var out []string
	for _, d := range entry.Deps {
		key := pkgmodel.ExpandBare(d.Key)
		source, err := ref.Parse(key, true)
		if err != nil {
			continue
		}
		out = append(out, ref.Fold(source.Target))
	}
	return out
}

// Write computes the order and writes <instanceDir>/mods/.load_order.json,
// leaving the file untouched when its content would not change. It removes
// a stale file when the instance has no mods directory.
func Write(instanceDir string) error {
	folders, err := Compute(instanceDir)
	if err != nil {
		return err
	}
	modsDir := filepath.Join(instanceDir, "mods")
	path := filepath.Join(modsDir, FileName)
	if folders == nil {
		if _, err := os.Stat(modsDir); errors.Is(err, os.ErrNotExist) {
			return nil
		}
		folders = []string{}
	}
	data, err := json.MarshalIndent(File{FormatVersion: 1, Order: folders}, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if old, err := os.ReadFile(path); err == nil && bytes.Equal(old, data) {
		return nil
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}
