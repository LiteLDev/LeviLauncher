package modorder

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	json "github.com/goccy/go-json"

	"github.com/liteldev/LeviLauncher/internal/pkgcore/doc"
	"github.com/liteldev/LeviLauncher/internal/pkgcore/pkgmodel"
)

func lockedPackage(t *testing.T, id, deps, folder string) pkgmodel.LockedPackage {
	t.Helper()
	entry := `{"side":"client","platform":"win-x64"`
	if deps != "" {
		entry += `,"deps":{` + deps + `}`
	}
	entry += `}`
	v, err := doc.ParseJSON([]byte(`{"format":4,"id":"`+id+`","version":"1.0.0","variants":{"":[`+entry+`]}}`), "x")
	if err != nil {
		t.Fatal(err)
	}
	return pkgmodel.LockedPackage{Manifest: v.(*doc.Object), Explicit: true, Ref: id,
		Files: []string{"mods/" + folder + "/manifest.json", "mods/" + folder + "/x.dll"}}
}

func TestOrderDependenciesFirstTiesByName(t *testing.T) {
	packages := []pkgmodel.LockedPackage{
		lockedPackage(t, "github.com/a/Zeta", `"github.com/a/Core":"*"`, "Zeta"),
		lockedPackage(t, "github.com/a/Core", "", "Core"),
		lockedPackage(t, "github.com/a/Alpha", `"github.com/a/Zeta":"^1.0.0"`, "Alpha"),
	}
	got := order([]string{"Alpha", "Core", "Loose", "Zeta", "beta"}, packages, "client", "win-x64")
	want := []string{"beta", "Core", "Loose", "Zeta", "Alpha"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("order = %v, want %v", got, want)
	}
}

func TestOrderWithoutStateIsByName(t *testing.T) {
	got := order([]string{"b", "A", "c"}, nil, "", "")
	if want := []string{"A", "b", "c"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("order = %v, want %v", got, want)
	}
}

func TestWrite(t *testing.T) {
	dir := t.TempDir()
	for _, m := range []string{"B", "A", ".hidden"} {
		if err := os.MkdirAll(filepath.Join(dir, "mods", m), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := Write(dir); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "mods", FileName))
	if err != nil {
		t.Fatal(err)
	}
	var f File
	if err := json.Unmarshal(data, &f); err != nil {
		t.Fatal(err)
	}
	if f.FormatVersion != 1 || !reflect.DeepEqual(f.Order, []string{"A", "B"}) {
		t.Fatalf("file = %+v", f)
	}
	// No mods directory: nothing written.
	empty := t.TempDir()
	if err := Write(empty); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(empty, "mods")); !os.IsNotExist(err) {
		t.Fatalf("mods dir created: %v", err)
	}
}
