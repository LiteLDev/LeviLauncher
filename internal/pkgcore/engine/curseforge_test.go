package engine

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/liteldev/LeviLauncher/internal/pkgcore/pkgmodel"
)

// fakeCurseForge serves the CurseForge API from memory.
type fakeCurseForge struct {
	mu    sync.Mutex
	pages map[string]string
	reads []string
}

func newFakeCurseForge() *fakeCurseForge { return &fakeCurseForge{pages: map[string]string{}} }

func (f *fakeCurseForge) read(_ context.Context, url string) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.reads = append(f.reads, url)
	body, ok := f.pages[url]
	if !ok {
		return nil, fmt.Errorf("404 %s", url)
	}
	return []byte(body), nil
}

// addProject adds a project of a game and its files (JSON objects).
func (f *fakeCurseForge) addProject(id, game int, name string, files ...string) {
	f.pages[fmt.Sprintf("%s/mods/%d", CurseForgeAPI, id)] = fmt.Sprintf(
		`{ "data": { "id": %d, "gameId": %d, "name": %q } }`, id, game, name)
	f.pages[fmt.Sprintf("%s/mods/%d/files?index=0&pageSize=50", CurseForgeAPI, id)] =
		`{ "data": [ ` + strings.Join(files, ", ") + ` ] }`
}

// cfFileJSON is a file of the API; deps are "<relationType>:<modId>".
func cfFileJSON(id int, name string, releaseType int, games []string, deps ...string) string {
	var list []string
	for _, d := range deps {
		var relation, mod int
		fmt.Sscanf(d, "%d:%d", &relation, &mod)
		list = append(list, fmt.Sprintf(`{ "relationType": %d, "modId": %d }`, relation, mod))
	}
	quoted := make([]string, len(games))
	for i, g := range games {
		quoted[i] = fmt.Sprintf("%q", g)
	}
	return fmt.Sprintf(`{ "id": %d, "isAvailable": true, "fileName": %q,`+
		` "downloadUrl": "https://edge.forgecdn.net/files/%d/%s", "releaseType": %d,`+
		` "gameVersions": [ %s ], "dependencies": [ %s ] }`,
		id, name, id, name, releaseType, strings.Join(quoted, ", "), strings.Join(list, ", "))
}

func newCurseForgeHarness(t *testing.T, game string) (*harness, *fakeCurseForge) {
	h := newHarness(t)
	h.side = pkgmodel.SideClient
	h.restart()
	cf := newFakeCurseForge()
	h.e.opts.ReadCurseForge, h.e.opts.GameVersion = cf.read, game
	return h, cf
}

func TestCurseForgeInstallsTheNewestFileForTheGameAndItsDependencies(t *testing.T) {
	h, cf := newCurseForgeHarness(t, "1.21.130.3")
	cf.addProject(100, curseForgeBedrock, "Addon",
		cfFileJSON(4000, "addon-new.mcpack", 1, []string{"26.60", "26.62"}),
		cfFileJSON(3000, "addon.mcpack", 1, []string{"1.21.130", "Bedrock"}, "3:200", "2:300"),
		cfFileJSON(2500, "addon.zip", 1, nil),
		cfFileJSON(2000, "addon-old.mcpack", 2, []string{"1.21.120"}))
	cf.addProject(200, curseForgeBedrock, "Library", cfFileJSON(7000, "lib.mcaddon", 1, nil))
	h.addDownload("https://edge.forgecdn.net/files/3000/addon.mcpack", packZip("", bpID, "data"))
	h.addDownload("https://edge.forgecdn.net/files/7000/lib.mcaddon", zipOf("lib/"+"manifest.json",
		packManifest(rpID, "resources")))

	h.must(h.install("curseforge.com/100"))
	if got, want := h.summary(), []string{"curseforge.com/200@7000.0.0 dep",
		"curseforge.com/100@3000.0.0 explicit"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("summary %v, want %v", got, want)
	}
	for _, p := range h.lock().Packages {
		if p.Commit != "" || len(p.Files) == 0 {
			t.Fatalf("%s: commit %q, files %v", p.Ref, p.Commit, p.Files)
		}
	}

	// A new process reads the installed packages from the state file alone.
	h.restart()
	h.e.opts.ReadCurseForge, h.e.opts.GameVersion = cf.read, "1.21.130.3"
	h.must(h.uninstall("curseforge.com/100"))
	if h.hasLock() && len(h.lock().Packages) != 0 {
		t.Fatalf("left %v", h.summary())
	}
}

func TestCurseForgeVersionRefsAndFailures(t *testing.T) {
	h, cf := newCurseForgeHarness(t, "1.21.130.3")
	cf.addProject(100, curseForgeBedrock, "Addon",
		cfFileJSON(4000, "addon-new.mcpack", 1, []string{"26.60"}),
		cfFileJSON(3000, "addon.mcpack", 1, []string{"1.21.132"}))
	cf.addProject(9, 432, "Java mod", cfFileJSON(1, "mod.jar", 1, nil))

	for arg, want := range map[string]string{
		"curseforge.com/100@4000.0.0":     "has no version 4000.0.0",
		"curseforge.com/100@branch:main":  "by version only",
		"curseforge.com/9":                "not one of Minecraft Bedrock",
		"curseforge.com/100@tag:v3000.00": "by version only",
	} {
		err := h.install(arg)
		if err == nil || !strings.Contains(err.Error()+FormatError(err), want) {
			t.Errorf("%s: err = %v, want %q", arg, err, want)
		}
	}

	h.e.opts.ReadCurseForge = nil
	if err := h.install("curseforge.com/100"); err == nil ||
		!strings.Contains(err.Error()+FormatError(err), "no CurseForge API key") {
		t.Errorf("err = %v", err)
	}
}

func TestCurseForgeGameLines(t *testing.T) {
	got := curseForgeGameLines([]any{"26.60", "26.62", "1.21.130", "1.21", "26.70.1", "Bedrock", 5, "1.2.3.4"})
	want := []gameLine{{26, 60}, {21, 130}, {21, 0}, {26, 70}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("lines %v, want %v", got, want)
	}
	for v, want := range map[string]gameLine{"1.21.130.3": {21, 130}, "1.21.13001.0": {21, 130}, "1.26.62": {26, 62}} {
		if got, ok := parseClientGame(v); !ok || got != want {
			t.Errorf("parseClientGame(%q) = %v, %v", v, got, ok)
		}
	}
	if _, ok := parseClientGame("26.60"); ok {
		t.Error("26.60 parsed")
	}
	if !(gameLine{26, 60}).contains(gameLine{26, 62}) || (gameLine{26, 60}).contains(gameLine{26, 70}) {
		t.Error("contains")
	}
}
