package modindex

import (
	"sort"
	"strings"
)

// gameRelease is the a.b.c of a game version: 1.21.130 of 1.21.130.3 or
// 1.21.130-patch.3, as the catalogue's games list it.
func gameRelease(game string) string {
	g := strings.TrimSpace(game)
	g, _, _ = strings.Cut(g, "-")
	parts := strings.Split(g, ".")
	if len(parts) > 3 {
		parts = parts[:3]
	}
	return strings.Join(parts, ".")
}

// GamesInclude reports whether the catalogue's games (a.b.c) list game,
// compared by its a.b.c.
func GamesInclude(games []string, game string) bool {
	r := gameRelease(game)
	if r == "" {
		return false
	}
	for _, g := range games {
		if gameRelease(g) == r {
			return true
		}
	}
	return false
}

// maxInheritDepth bounds the walk along dependencies of inheritRanges, as
// lip bounds its own.
const maxInheritDepth = 8

// inheritRanges gives each version that declares no dependency on
// LeviLamina or on the client game, and has no catalogue games, the ranges
// of its dependencies, breadth-first along the catalogue's packages (to
// depth maxInheritDepth): a mod that only depends on another mod runs where
// that mod runs. Each dependency counts with the newest of its versions in
// the range; a dependency that declares ranges is not walked further.
// Without the catalogue's games, this is how the launcher learns where such
// a mod runs.
func (idx *Index) inheritRanges() {
	for _, p := range idx.Packages {
		for vi := range p.Variants {
			v := &p.Variants[vi]
			for fi := range v.Files {
				f := &v.Files[fi]
				if len(f.Games) > 0 || len(f.LLRanges) > 0 || len(f.GameRanges) > 0 || len(f.OtherDependencies) == 0 {
					continue
				}
				ll, game := idx.dependencyRanges(p.Identifier, f.OtherDependencies)
				if len(ll) == 0 && len(game) == 0 {
					continue
				}
				f.LLRanges, f.GameRanges, f.Inherited = ll, game, true
				for _, r := range ll {
					if !contains(v.LLRanges, r) {
						v.LLRanges = append(v.LLRanges, r)
					}
				}
			}
		}
		// Package.Files and LLRanges mirror the preferred variant.
		if pv, ok := p.DefaultVariant(); ok {
			p.Files = pv.Files
			p.LLRanges = pv.LLRanges
		}
	}
}

// dependencyRanges walks deps breadth-first and collects the LeviLamina and
// client game ranges of the first versions on each path that declare any.
func (idx *Index) dependencyRanges(self string, deps map[string]string) (ll, game []string) {
	type node struct {
		id, rng string
		depth   int
	}
	seen := map[string]bool{strings.ToLower(self): true}
	var queue []node
	push := func(deps map[string]string, depth int) {
		keys := make([]string, 0, len(deps))
		for k := range deps {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			if !seen[strings.ToLower(k)] {
				seen[strings.ToLower(k)] = true
				queue = append(queue, node{k, deps[k], depth})
			}
		}
	}
	push(deps, 1)
	for len(queue) > 0 {
		n := queue[0]
		queue = queue[1:]
		dep, ok := idx.Find(n.id)
		if !ok {
			continue
		}
		v, ok := dep.DefaultVariant()
		if !ok {
			continue
		}
		var file *File
		for i := range v.Files { // newest first
			if inAnyRange(v.Files[i].Version, n.rng) {
				file = &v.Files[i]
				break
			}
		}
		if file == nil {
			continue
		}
		if len(file.LLRanges) > 0 || len(file.GameRanges) > 0 {
			for _, r := range file.LLRanges {
				if !contains(ll, r) {
					ll = append(ll, r)
				}
			}
			for _, r := range file.GameRanges {
				if !contains(game, r) {
					game = append(game, r)
				}
			}
			continue
		}
		if n.depth < maxInheritDepth {
			push(file.OtherDependencies, n.depth+1)
		}
	}
	return ll, game
}
