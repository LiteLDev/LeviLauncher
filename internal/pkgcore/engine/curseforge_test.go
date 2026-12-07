package engine

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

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

// describeProject gives a project added by addProject a summary and a logo.
func (f *fakeCurseForge) describeProject(id, game int, name, summary, logo string) {
	f.pages[fmt.Sprintf("%s/mods/%d", CurseForgeAPI, id)] = fmt.Sprintf(
		`{ "data": { "id": %d, "gameId": %d, "name": %q, "summary": %q,`+
			` "logo": { "thumbnailUrl": %q, "url": "https://media.forgecdn.net/full.png" } } }`,
		id, game, name, summary, logo)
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
	cf.describeProject(100, curseForgeBedrock, "Addon", "  An addon.  ", "https://media.forgecdn.net/thumb.png")
	cf.addProject(200, curseForgeBedrock, "Library", cfFileJSON(7000, "lib.mcaddon", 1, nil))
	cf.describeProject(200, curseForgeBedrock, "Library", "", "http://insecure.example/logo.png")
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
	// The package file describes the project: its summary and its https logo
	// (the thumbnail first); a project without either keeps the placeholder.
	for _, p := range h.packages() {
		switch p.ID {
		case "curseforge.com/100":
			if p.Name != "Addon" || p.Description != "An addon." || p.Logo != "https://media.forgecdn.net/thumb.png" {
				t.Fatalf("project 100: %+v", p)
			}
		case "curseforge.com/200":
			if p.Name != "Library" || p.Logo != "https://media.forgecdn.net/full.png" ||
				p.Description != "The file 7000 of curseforge.com/200 on CurseForge." {
				t.Fatalf("project 200: %+v", p)
			}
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

func TestCurseForgeFileVersion(t *testing.T) {
	for releaseType, want := range map[int64]string{1: "42.0.0", 2: "42.0.0-beta", 3: "42.0.0-alpha", 0: "42.0.0-alpha"} {
		if got := CurseForgeFileVersion(42, releaseType); got != want {
			t.Errorf("CurseForgeFileVersion(42, %d) = %q, want %q", releaseType, got, want)
		}
	}
}

func TestCurseForgeFileGroups(t *testing.T) {
	at := func(minute int) time.Time { return time.Date(2026, 10, 20, 7, minute, 0, 0, time.UTC) }
	games := []string{"26.50", "26.60"}
	files := []CurseForgeFileInfo{
		// Frontline Furnishings: _BP_ and _RP_.
		{ID: 9522691, FileName: "Frontline_Furnishings_BP_0.7.6.mcpack", ReleaseType: 1, GameVersions: games, FileDate: at(1)},
		{ID: 9522694, FileName: "Frontline_Furnishings_RP_0.7.6.mcpack", ReleaseType: 1, GameVersions: games, FileDate: at(2)},
		// FURNICRAFT: [B] and [R], game versions in another order.
		{ID: 9264606, FileName: "[v28.1] FURNICRAFT - Furniture  [B].mcpack", ReleaseType: 1, GameVersions: games, FileDate: at(10)},
		{ID: 9264611, FileName: "[v28.1] FURNICRAFT - Furniture  [R].mcpack", ReleaseType: 1, GameVersions: []string{"26.60", "26.50"}, FileDate: at(11)},
		// Alternatives uploaded together: no half named.
		{ID: 1, FileName: "Castle Lite.mcpack", ReleaseType: 1, GameVersions: games, FileDate: at(20)},
		{ID: 2, FileName: "Castle Full.mcpack", ReleaseType: 1, GameVersions: games, FileDate: at(20)},
		// Halves for other games or of other release types.
		{ID: 3, FileName: "Tower BP.mcpack", ReleaseType: 1, GameVersions: games, FileDate: at(30)},
		{ID: 4, FileName: "Tower RP.mcpack", ReleaseType: 1, GameVersions: []string{"26.40"}, FileDate: at(30)},
		{ID: 5, FileName: "Bridge BP.mcpack", ReleaseType: 1, GameVersions: games, FileDate: at(30)},
		{ID: 6, FileName: "Bridge RP.mcpack", ReleaseType: 2, GameVersions: games, FileDate: at(30)},
		// Uploaded too far apart.
		{ID: 7, FileName: "Gate Behavior Pack.mcpack", ReleaseType: 1, GameVersions: games, FileDate: at(0)},
		{ID: 8, FileName: "Gate Resource Pack.mcpack", ReleaseType: 1, GameVersions: games, FileDate: at(0).Add(2 * time.Hour)},
		// Add-ons and other types are whole already.
		{ID: 9, FileName: "Wall BP.mcaddon", ReleaseType: 1, GameVersions: games, FileDate: at(40)},
		{ID: 10, FileName: "Wall RP.mcpack", ReleaseType: 1, GameVersions: games, FileDate: at(40)},
		// Two behavior packs next to one resource pack: unclear.
		{ID: 11, FileName: "Door BP.mcpack", ReleaseType: 1, GameVersions: games, FileDate: at(50)},
		{ID: 12, FileName: "Door BP v2.mcpack", ReleaseType: 1, GameVersions: games, FileDate: at(51)},
		{ID: 13, FileName: "Door RP.mcpack", ReleaseType: 1, GameVersions: games, FileDate: at(52)},
	}
	got := CurseForgeFileGroups(files)
	want := map[int64][]int64{
		9522691: {9522691, 9522694}, 9522694: {9522691, 9522694},
		9264606: {9264606, 9264611}, 9264611: {9264606, 9264611},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("CurseForgeFileGroups = %v, want %v", got, want)
	}
}

func TestCurseForgeInstallsTheHalvesOfAnAddonAsOnePackage(t *testing.T) {
	h, cf := newCurseForgeHarness(t, "1.26.60.1")
	withDate := func(file, date string) string {
		return strings.TrimSuffix(file, " }") + fmt.Sprintf(`, "fileDate": %q }`, date)
	}
	cf.addProject(100, curseForgeBedrock, "Furniture",
		withDate(cfFileJSON(5001, "Furniture_RP_1.0.mcpack", 1, []string{"26.60"}, "3:200"), "2026-11-09T10:01:00Z"),
		withDate(cfFileJSON(5000, "Furniture_BP_1.0.mcpack", 1, []string{"26.60"}), "2026-11-09T10:00:00Z"))
	cf.addProject(200, curseForgeBedrock, "Library", cfFileJSON(7000, "lib.mcaddon", 1, nil))
	h.addDownload("https://edge.forgecdn.net/files/5000/Furniture_BP_1.0.mcpack", packZip("", bpID, "data"))
	h.addDownload("https://edge.forgecdn.net/files/5001/Furniture_RP_1.0.mcpack", zipOf("manifest.json",
		packManifest(rpID, "resources")))
	h.addDownload("https://edge.forgecdn.net/files/7000/lib.mcaddon", zipOf("lib/manifest.json",
		packManifest("33333333-3333-3333-3333-333333333333", "resources")))

	// The behavior pack's file installs both halves and the dependency of the
	// resource pack's file.
	h.must(h.install("curseforge.com/100@5000.0.0"))
	if got, want := h.summary(), []string{"curseforge.com/200@7000.0.0 dep",
		"curseforge.com/100@5000.0.0 explicit"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("summary %v, want %v", got, want)
	}
	var files []string
	for _, p := range h.lock().Packages {
		if strings.HasPrefix(p.Ref, "curseforge.com/100") {
			files = p.Files
		}
	}
	joined := strings.Join(files, "\n")
	if !strings.Contains(joined, "behavior_packs/"+bpID+"/") || !strings.Contains(joined, "resource_packs/"+rpID+"/") {
		t.Fatalf("files %v, want both halves", files)
	}
}

func TestCurseForgeInstallsAShaderPackIntoArke(t *testing.T) {
	h, cf := newCurseForgeHarness(t, "1.26.60.1")
	cf.addProject(500, curseForgeJava, "Shaders",
		cfFileJSON(6001, "Pretty Shaders v2.zip", 1, []string{"1.21.4", "Iris"}),
		cfFileJSON(6000, "Pretty Shaders v1.zip", 1, []string{"1.20.1"}),
		cfFileJSON(5999, "Pretty Shaders.jar", 1, nil))
	cf.pages[fmt.Sprintf("%s/mods/500", CurseForgeAPI)] = fmt.Sprintf(
		`{ "data": { "id": 500, "gameId": %d, "classId": %d, "name": "Pretty Shaders" } }`,
		curseForgeJava, curseForgeShaders)
	h.addTag(arkePackage, "0.1.9", "lip.toml", pkgJSONFor(arkePackage, "0.1.9", pkgmodel.SideClient,
		selfAsset("arke.dll", "mods/arke/arke.dll")), "arke.dll", "arke")
	h.addDownload("https://edge.forgecdn.net/files/6001/Pretty%20Shaders%20v2.zip",
		zipOf("shaders/composite.fsh", "v2", "shaders/lang/en_us.lang", "en"))
	h.addDownload("https://edge.forgecdn.net/files/6000/Pretty%20Shaders%20v1.zip",
		zipOf("shaders/composite.fsh", "v1"))

	// The newest .zip, whatever its Java Edition game versions, with Arke.
	h.must(h.install("curseforge.com/500"))
	if got, want := h.summary(), []string{"github.com/LiteLDev/Arke@0.1.9 dep",
		"curseforge.com/500@6001.0.0 explicit"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("summary %v, want %v", got, want)
	}
	if got := h.read("mods/arke/shaderpacks/Pretty Shaders v2/shaders/composite.fsh"); got != "v2" {
		t.Fatalf("composite.fsh = %q", got)
	}
	if !h.exists("mods/arke/arke.dll") {
		t.Fatal("Arke is not installed")
	}

	// Another file replaces the folder of the first.
	h.must(h.update("curseforge.com/500@6000.0.0"))
	if h.exists("mods/arke/shaderpacks/Pretty Shaders v2") ||
		h.read("mods/arke/shaderpacks/Pretty Shaders v1/shaders/composite.fsh") != "v1" {
		t.Fatalf("after changing the file: %v", h.snapshot())
	}
	h.must(h.uninstall("curseforge.com/500"))
	if h.exists("mods/arke/shaderpacks/Pretty Shaders v1/shaders/composite.fsh") {
		t.Fatal("the shader pack is left after uninstalling")
	}
}

func TestShaderPackFolder(t *testing.T) {
	for name, want := range map[string]string{
		"ComplementaryReimagined_r5.6.1.zip": "ComplementaryReimagined_r5.6.1",
		"BSL_v10.0.ZIP":                      "BSL_v10.0",
		`a:b*c?.zip`:                         "a_b_c_",
		"trailing. .zip":                     "trailing",
		".zip":                               "",
		"pack.jar":                           "",
		"...zip":                             "",
	} {
		if got := shaderPackFolder(name); got != want {
			t.Errorf("shaderPackFolder(%q) = %q, want %q", name, got, want)
		}
	}
}
