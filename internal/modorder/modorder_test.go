package modorder

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/LiteLDev/lip/sdk/go/packagefile"
	json "github.com/goccy/go-json"
)

func statePackage(id string, deps []packagefile.Dependency, folder string) packagefile.StatePackage {
	return packagefile.StatePackage{
		Manifest: &packagefile.Document{
			Format:  4,
			ID:      id,
			Version: "1.0.0",
			Variants: []packagefile.VariantEntries{
				{
					Name: "",
					Entries: []packagefile.Entry{
						{
							Side:     "client",
							Platform: "win-x64",
							Deps:     deps,
						},
					},
				},
			},
		},
		Explicit: true,
		Ref:      id,
		Files:    []string{"mods/" + folder + "/manifest.json", "mods/" + folder + "/x.dll"},
	}
}

func TestOrderDependenciesFirstTiesByName(t *testing.T) {
	packages := []packagefile.StatePackage{
		statePackage("github.com/a/Zeta", []packagefile.Dependency{{Key: "github.com/a/Core", Range: "*"}}, "Zeta"),
		statePackage("github.com/a/Core", nil, "Core"),
		statePackage("github.com/a/Alpha", []packagefile.Dependency{{Key: "github.com/a/Zeta", Range: "^1.0.0"}}, "Alpha"),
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
