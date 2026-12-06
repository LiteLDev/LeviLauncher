package modindex

import (
	"math"
	"sort"
)

// Rank is how popular a mod is among the mods of the catalogue index, as
// every client of the catalogue (levimc.org/mods, lip, the launchers)
// works it out from the index's stars and downloads.
type Rank struct {
	// Percentile is k / N, where k is how many mods have more stars or
	// more downloads than this one (the larger of the two counts) and N
	// is the number of mods: 0 is the most popular. Lower sorts first.
	Percentile float64 `json:"percentile"`
	// Heat is the displayed popularity: the geometric mean of the stars
	// and the downloads found at the mod's rank k, round(sqrt((S[k]+1) *
	// (D[k]+1))) - 1 with S and D sorted most first. It grows as the rank
	// improves and is never above the mod's own geometric mean.
	Heat int64 `json:"heat"`
}

// Ranks ranks each mod of the catalogue index by its stars and downloads
// (a missing download count is 0) among all of them; the index must be
// the whole one, before any side, platform or search filter. The result
// is identical, to the integer, to frontend/src/utils/modCatalog.ts
// popularityRanks and the other clients (testdata/heat.json).
func Ranks(stars, downloads []float64) []Rank {
	n := len(stars)
	out := make([]Rank, n)
	if n == 0 {
		return out
	}
	s := append([]float64(nil), stars...)
	d := make([]float64, n)
	copy(d, downloads)
	sort.Sort(sort.Reverse(sort.Float64Slice(s)))
	sort.Sort(sort.Reverse(sort.Float64Slice(d)))
	// above is how many values of desc (sorted most first) exceed v.
	above := func(desc []float64, v float64) int {
		return sort.Search(len(desc), func(i int) bool { return desc[i] <= v })
	}
	for i := range out {
		var mine float64
		if i < len(downloads) {
			mine = downloads[i]
		}
		k := max(above(s, stars[i]), above(d, mine))
		out[i] = Rank{
			Percentile: float64(k) / float64(n),
			Heat:       int64(math.Round(math.Sqrt((s[k]+1)*(d[k]+1)))) - 1,
		}
	}
	return out
}
