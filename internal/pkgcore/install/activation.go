package install

import (
	"bufio"
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/liteldev/LeviLauncher/internal/pkgcore/doc"
	"github.com/liteldev/LeviLauncher/internal/pkgcore/txn"
)

// the reference implementation: activating packs (the workspace protocol,
// "Bedrock content"). Once per operation, after every package of it was
// uninstalled and installed, the packs that it installs are added to the
// pack lists of the target worlds, and the packs of the packages it
// uninstalls for good are removed from them, through the transaction of the
// operation.

const (
	behaviorPackList = "world_behavior_packs.json"
	resourcePackList = "world_resource_packs.json"
	// DefaultLevelName is the level name without server.properties.
	DefaultLevelName = "Bedrock level"
)

// LevelName is the value of level-name in server.properties at the
// workspace root, without leading and trailing white space, or "Bedrock
// level".
func LevelName(root string) string {
	data, err := os.ReadFile(filepath.Join(root, "server.properties"))
	if err != nil {
		return DefaultLevelName
	}
	sc := bufio.NewScanner(bytes.NewReader(data))
	for sc.Scan() {
		line := strings.TrimLeft(sc.Text(), " \t\uFEFF")
		if strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if ok && strings.TrimSpace(k) == "level-name" {
			if v = strings.TrimSpace(v); v != "" {
				return v
			}
			return DefaultLevelName
		}
	}
	return DefaultLevelName
}

// ActivatePacks activates the packs of the plans of an operation: installs
// are the plans of the packages it installs, in installation order, and
// uninstalls those of the packages it uninstalls.
func (in *Installer) ActivatePacks(tx *txn.Transaction, root string, installs, uninstalls []*Plan) error {
	if !concernsPacks(installs) && !concernsPacks(uninstalls) {
		return nil
	}
	layout := in.bedrockLayout()
	var worlds []string
	seen := map[string]bool{}
	addWorld := func(w string) {
		if k := strings.ToLower(w); !seen[k] {
			seen[k] = true
			worlds = append(worlds, w)
		}
	}
	if layout.TargetWorlds != nil {
		targets, err := layout.TargetWorlds(root)
		if err != nil {
			return err
		}
		for _, w := range targets {
			addWorld(w)
		}
	}
	for _, p := range installs {
		for _, w := range p.Worlds {
			addWorld(w)
		}
	}
	for _, world := range worlds {
		for _, behavior := range []bool{true, false} {
			if err := activate(tx, root, world, behavior, installs, uninstalls); err != nil {
				return err
			}
		}
	}
	return nil
}

func concernsPacks(plans []*Plan) bool {
	for _, p := range plans {
		if len(p.Packs) > 0 {
			return true
		}
	}
	return false
}

func activate(tx *txn.Transaction, root, world string, behavior bool, installs, uninstalls []*Plan) error {
	ofKind := func(p BedrockPack) bool {
		if behavior {
			return p.Behavior
		}
		return p.Resource
	}
	added := map[string]bool{}
	anyAdded := false
	for _, plan := range installs {
		for _, p := range plan.Packs {
			if ofKind(p) {
				added[strings.ToLower(p.ID)] = true
				anyAdded = true
			}
		}
	}
	removed := map[string]bool{}
	for _, plan := range uninstalls {
		for _, p := range plan.Packs {
			if k := strings.ToLower(p.ID); ofKind(p) && !added[k] {
				removed[k] = true
			}
		}
	}
	if !anyAdded && len(removed) == 0 {
		return nil
	}

	name := resourcePackList
	if behavior {
		name = behaviorPackList
	}
	rel := world + "/" + name
	full := filepath.Join(root, filepath.FromSlash(rel))
	var list []any
	exists := false
	if data, err := os.ReadFile(full); err == nil {
		exists = true
		v, perr := ParseLenientJSON(data)
		arr, ok := v.([]any)
		if perr != nil || !ok {
			return &Error{Msg: fmt.Sprintf("The package manager cannot activate packs in '%s': it is not a JSON"+
				" array. Fix or delete the file, then try again.", rel), Err: perr}
		}
		list = arr
	} else if !os.IsNotExist(err) {
		return err
	}
	original := string(doc.MarshalJSONCompact(list))

	packID := func(v any) (string, bool) {
		o, ok := v.(*doc.Object)
		if !ok {
			return "", false
		}
		id, _ := o.Get("pack_id")
		s, ok := id.(string)
		return s, ok
	}
	kept := list[:0:0]
	for _, m := range list {
		if id, ok := packID(m); ok && removed[strings.ToLower(id)] {
			continue
		}
		kept = append(kept, m)
	}
	list = kept

	for _, plan := range installs {
		packs := append([]BedrockPack{}, plan.Packs...)
		sort.SliceStable(packs, func(a, b int) bool { return packs[a].ID < packs[b].ID })
		for _, p := range packs {
			if !ofKind(p) {
				continue
			}
			found := false
			for _, m := range list {
				if id, ok := packID(m); ok && strings.EqualFold(id, p.ID) {
					m.(*doc.Object).Set("version", p.Version)
					found = true
					break
				}
			}
			if !found {
				member := doc.NewObject()
				member.Set("pack_id", p.ID)
				member.Set("version", p.Version)
				list = append(list, member)
			}
		}
	}

	if list == nil {
		list = []any{}
	}
	if string(doc.MarshalJSONCompact(list)) == original && (exists || len(list) == 0) {
		return nil
	}
	return tx.WriteFile(rel, bytes.NewReader(doc.MarshalJSONFile(list)))
}
