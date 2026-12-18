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
	"container/heap"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/LiteLDev/lip/sdk/go/ids"
	"github.com/LiteLDev/lip/sdk/go/packagefile"
	json "github.com/goccy/go-json"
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
	var packages []packagefile.StatePackage
	side, platform := "", ""
	if sf, err := packagefile.ReadState(instanceDir); err == nil && sf != nil {
		packages = sf.Packages
		side, platform = sf.Side, sf.Platform
	}
	return order(folders, packages, side, platform), nil
}

// order sorts folders by dependency, ties by folder name.
func order(folders []string, packages []packagefile.StatePackage, side, platform string) []string {
	owner := map[string]int{} // folded folder name -> package index
	for i, p := range packages {
		for _, f := range p.Files {
			rest, ok := strings.CutPrefix(f, "mods/")
			if !ok {
				continue
			}
			folder, _, _ := strings.Cut(rest, "/")
			if folder != "" {
				key := ids.PackageKey(folder)
				if _, seen := owner[key]; !seen {
					owner[key] = i
				}
			}
		}
	}
	nodes := make([]node, len(folders))
	for i, f := range folders {
		pkg, ok := owner[ids.PackageKey(f)]
		if !ok {
			pkg = -1
		}
		nodes[i] = node{folder: f, pkg: pkg}
	}
	slices.SortStableFunc(nodes, func(a, b node) int {
		if c := strings.Compare(ids.PackageKey(a.folder), ids.PackageKey(b.folder)); c != 0 {
			return c
		}
		return strings.Compare(a.folder, b.folder)
	})

	// Package ids each package depends on, folded.
	deps := make([][]string, len(packages))
	for i := range packages {
		deps[i] = dependencyIDs(&packages[i], side, platform)
	}
	pkgIDs := make([]string, len(packages))
	for i := range packages {
		pkgIDs[i] = ids.PackageKey(packageID(&packages[i]))
	}

	indices := installOrderIndices(len(nodes), func(i int) []int {
		p := nodes[i].pkg
		if p < 0 {
			return nil
		}
		var out []int
		for _, dep := range deps[p] {
			for j, n := range nodes {
				if n.pkg >= 0 && n.pkg != p && pkgIDs[n.pkg] == dep {
					out = append(out, j)
				}
			}
		}
		return out
	})
	result := make([]string, len(indices))
	for k, i := range indices {
		result[k] = nodes[i].folder
	}
	return result
}

func packageID(p *packagefile.StatePackage) string {
	if p == nil || p.Manifest == nil {
		return ""
	}
	return p.Manifest.ID
}

// dependencyIDs are the folded package ids (without variant) a package
// depends on in the entry for the workspace environment.
func dependencyIDs(p *packagefile.StatePackage, side, platform string) []string {
	if p == nil || p.Manifest == nil {
		return nil
	}
	entry := p.Manifest.SelectEntry(p.Variant, side, platform)
	if entry == nil {
		return nil
	}
	var out []string
	for _, d := range entry.Deps {
		ck, err := ids.ClassifyDependency(d.Key, d.Range)
		if err != nil || ck.Kind != "normal" || ck.ID == nil {
			continue
		}
		out = append(out, ids.PackageKey(*ck.ID))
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

func installOrderIndices(count int, dependenciesOf func(int) []int) []int {
	edges := make([][]int, count)
	for i := range count {
		var e []int
		for _, j := range dependenciesOf(i) {
			if j >= 0 && j < count && j != i {
				e = append(e, j)
			}
		}
		slices.Sort(e)
		edges[i] = slices.Compact(e)
	}

	componentOf, componentCount := stronglyConnectedComponents(edges)

	members := make([][]int, componentCount)
	rank := make([]int, componentCount)
	for i := range count {
		c := componentOf[i]
		if len(members[c]) == 0 {
			rank[c] = i
		}
		members[c] = append(members[c], i)
	}

	pending := make([]int, componentCount)
	dependers := make([][]int, componentCount)
	seen := map[[2]int]bool{}
	for i := range count {
		for _, j := range edges[i] {
			from, to := componentOf[i], componentOf[j]
			if from != to && !seen[[2]int{from, to}] {
				seen[[2]int{from, to}] = true
				pending[from]++
				dependers[to] = append(dependers[to], from)
			}
		}
	}
	ready := &rankHeap{rank: rank}
	for c := range componentCount {
		if pending[c] == 0 {
			heap.Push(ready, c)
		}
	}
	out := make([]int, 0, count)
	for ready.Len() > 0 {
		c := heap.Pop(ready).(int)
		out = append(out, members[c]...)
		for _, d := range dependers[c] {
			pending[d]--
			if pending[d] == 0 {
				heap.Push(ready, d)
			}
		}
	}
	return out
}

type rankHeap struct {
	items []int
	rank  []int
}

func (h *rankHeap) Len() int           { return len(h.items) }
func (h *rankHeap) Less(i, j int) bool { return h.rank[h.items[i]] < h.rank[h.items[j]] }
func (h *rankHeap) Swap(i, j int)      { h.items[i], h.items[j] = h.items[j], h.items[i] }
func (h *rankHeap) Push(x any)         { h.items = append(h.items, x.(int)) }
func (h *rankHeap) Pop() any {
	x := h.items[len(h.items)-1]
	h.items = h.items[:len(h.items)-1]
	return x
}

func stronglyConnectedComponents(edges [][]int) ([]int, int) {
	n := len(edges)
	index := make([]int, n)
	lowLink := make([]int, n)
	component := make([]int, n)
	onStack := make([]bool, n)
	for i := range index {
		index[i] = -1
	}
	var stack []int
	type frame struct{ node, edge int }
	var work []frame
	nextIndex, count := 0, 0

	for root := range n {
		if index[root] != -1 {
			continue
		}
		work = append(work, frame{root, 0})
		for len(work) > 0 {
			f := work[len(work)-1]
			work = work[:len(work)-1]
			v := f.node
			if f.edge == 0 {
				index[v], lowLink[v] = nextIndex, nextIndex
				nextIndex++
				stack = append(stack, v)
				onStack[v] = true
			} else {
				child := edges[v][f.edge-1]
				lowLink[v] = min(lowLink[v], lowLink[child])
			}

			descended := false
			for e := f.edge; e < len(edges[v]); e++ {
				w := edges[v][e]
				if index[w] == -1 {
					work = append(work, frame{v, e + 1}, frame{w, 0})
					descended = true
					break
				}
				if onStack[w] {
					lowLink[v] = min(lowLink[v], index[w])
				}
			}
			if descended || lowLink[v] != index[v] {
				continue
			}
			for {
				member := stack[len(stack)-1]
				stack = stack[:len(stack)-1]
				onStack[member] = false
				component[member] = count
				if member == v {
					break
				}
			}
			count++
		}
	}
	return component, count
}
