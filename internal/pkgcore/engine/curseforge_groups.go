package engine

import (
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// CurseForgeFileInfo is what CurseForgeFileGroups reads of a file of a
// CurseForge project.
type CurseForgeFileInfo struct {
	ID           int64
	FileName     string
	ReleaseType  int64
	GameVersions []string
	FileDate     time.Time
}

// curseForgeReleaseWindow is how far apart the files of one release may be
// uploaded.
const curseForgeReleaseWindow = 30 * time.Minute

type curseForgeSide int

const (
	curseForgeNoSide curseForgeSide = iota
	curseForgeBehavior
	curseForgeResource
)

var (
	curseForgeWord        = regexp.MustCompile(`[a-z0-9]+`)
	curseForgeVersionWord = regexp.MustCompile(`^v?[0-9]+$`)
	// curseForgeSideWords are the words of a file name that say which half
	// of an add-on the file is.
	curseForgeSideWords = map[string]curseForgeSide{
		"b": curseForgeBehavior, "bp": curseForgeBehavior, "beh": curseForgeBehavior,
		"behavior": curseForgeBehavior, "behaviour": curseForgeBehavior,
		"behaviors": curseForgeBehavior, "behaviours": curseForgeBehavior,
		"r": curseForgeResource, "rp": curseForgeResource, "res": curseForgeResource,
		"resource": curseForgeResource, "resources": curseForgeResource,
	}
)

// curseForgeReleaseKey is the name of a .mcpack file without its extension,
// version numbers, the word "pack" and the word that says which half of an
// add-on it is, and that half; "" when the file is no .mcpack or its name
// names no half, or names both.
func curseForgeReleaseKey(fileName string) (string, curseForgeSide) {
	name := strings.ToLower(path.Base(strings.ReplaceAll(fileName, "\\", "/")))
	if !strings.HasSuffix(name, ".mcpack") {
		return "", curseForgeNoSide
	}
	name = strings.TrimSuffix(name, ".mcpack")
	var words []string
	side := curseForgeNoSide
	for _, w := range curseForgeWord.FindAllString(name, -1) {
		if s, ok := curseForgeSideWords[w]; ok {
			if side != curseForgeNoSide && side != s {
				return "", curseForgeNoSide
			}
			side = s
			continue
		}
		if w == "pack" || curseForgeVersionWord.MatchString(w) {
			continue
		}
		words = append(words, w)
	}
	if side == curseForgeNoSide || len(words) == 0 {
		return "", curseForgeNoSide
	}
	return strings.Join(words, " "), side
}

// CurseForgeFileGroups are the files released together as the behavior pack
// and the resource pack of one add-on: two .mcpack files of the same release
// type and game versions, uploaded at most 30 minutes apart, whose names are
// the same but for the word that says which half each is (BP and RP, B and
// R, Behavior and Resource, ...) and version numbers. It maps the id of each
// file of such a pair to the ids of both, in ascending order; files of no
// pair are not in it. A name matching more than one file of each half makes
// no pair, as which files belong together is unclear.
func CurseForgeFileGroups(files []CurseForgeFileInfo) map[int64][]int64 {
	type keyed struct {
		file CurseForgeFileInfo
		side curseForgeSide
	}
	byKey := map[string][]keyed{}
	var keys []string
	for _, f := range files {
		key, side := curseForgeReleaseKey(f.FileName)
		if key == "" || f.FileDate.IsZero() {
			continue
		}
		versions := slices.Clone(f.GameVersions)
		slices.Sort(versions)
		versions = slices.Compact(versions)
		full := key + "\x00" + strings.Join(versions, ",") + "\x00" + strconv.FormatInt(f.ReleaseType, 10)
		if _, ok := byKey[full]; !ok {
			keys = append(keys, full)
		}
		byKey[full] = append(byKey[full], keyed{f, side})
	}
	groups := map[int64][]int64{}
	for _, key := range keys {
		candidates := byKey[key]
		// Pair each behavior pack with the resource pack uploaded nearest to
		// it, only when that pairing is the only one possible.
		slices.SortFunc(candidates, func(a, b keyed) int { return a.file.FileDate.Compare(b.file.FileDate) })
		for i := 0; i+1 < len(candidates); i++ {
			a, b := candidates[i], candidates[i+1]
			if a.side == b.side || b.file.FileDate.Sub(a.file.FileDate) > curseForgeReleaseWindow {
				continue
			}
			if i > 0 && candidates[i-1].file.FileDate.Sub(a.file.FileDate) > -curseForgeReleaseWindow {
				continue
			}
			if i+2 < len(candidates) && candidates[i+2].file.FileDate.Sub(b.file.FileDate) < curseForgeReleaseWindow {
				continue
			}
			pair := []int64{min(a.file.ID, b.file.ID), max(a.file.ID, b.file.ID)}
			groups[a.file.ID], groups[b.file.ID] = pair, pair
			i++
		}
	}
	return groups
}
