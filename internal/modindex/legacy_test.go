package modindex

import (
	"encoding/json"
	"reflect"
	"sort"
	"testing"
)

func TestLegacyClientNames(t *testing.T) {
	for name, want := range map[string]string{"client": "", "client_lua": "lua", "lua": "lua", "": "", "client_": "client_", "clientx": "clientx"} {
		if got := FoldVariantName(name); got != want {
			t.Errorf("FoldVariantName(%q) = %q, want %q", name, got, want)
		}
	}
	if LegacyClientVariant("") != "client" || LegacyClientVariant("lua") != "client_lua" {
		t.Error("LegacyClientVariant")
	}
	if !SameVariant("client_lua", "lua") || !SameVariant("client", "") || SameVariant("client", "lua") {
		t.Error("SameVariant")
	}
	for identity, want := range map[string]string{
		"github.com/a/b#client":     "github.com/a/b",
		"github.com/a/b#client_lua": "github.com/a/b#lua",
		"github.com/a/b#lua":        "github.com/a/b#lua",
		"github.com/a/b":            "github.com/a/b",
		"github.com/a/b#":           "github.com/a/b#",
		// levimc.internal is never shown.
		"levimc.internal/mcpack/0d6f8c2a": "mcpack/0d6f8c2a",
		"levimc.internal/mcmod/Chat":      "mcmod/Chat",
	} {
		if got := DisplayIdentity(identity); got != want {
			t.Errorf("DisplayIdentity(%q) = %q, want %q", identity, got, want)
		}
	}
}

func decodeDetail(t *testing.T, doc string) *Detail {
	t.Helper()
	var d Detail
	if err := json.Unmarshal([]byte(doc), &d); err != nil {
		t.Fatal(err)
	}
	return &d
}

func variantNames(v DetailVersion) []string {
	out := []string{}
	for name := range v.Variants {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

func TestFoldLegacyClientVariants(t *testing.T) {
	d := decodeDetail(t, `{"id":"github.com/a/b","latest":{"variant":"client","version":"1.0.0"},"versions":[
		{"version":"2.0.0","format":4,"variants":{"":[{"side":"server","platform":"win-x64"},{"side":"client","platform":"win-x64"}],
			"client":[{"side":"client","platform":"win-x64"}]}},
		{"version":"1.0.0","variants":{
			"":[{"side":"server","platform":"win-x64"},{"side":"client","platform":"win-x64","deps":{"x":"1"}}],
			"client":[{"side":"server","platform":"win-x64"},{"side":"client","platform":"win-x64","deps":{"y":"1"}}],
			"lua":[{"side":"server","platform":"win-x64"}],
			"client_lua":[{"side":"client","platform":"win-x64"}],
			"client_other":[{"side":"server","platform":"win-x64"}]}}]}`)
	// a lip.toml version is as published
	if got := variantNames(d.Versions[0]); !reflect.DeepEqual(got, []string{"", "client"}) {
		t.Fatalf("lip.toml variants = %q", got)
	}
	v := d.Versions[1]
	if got := variantNames(v); !reflect.DeepEqual(got, []string{"", "client_other", "lua"}) {
		t.Fatalf("tooth.json variants = %q (a client variant without a client entry stays)", got)
	}
	def := v.Variants[""]
	if len(def) != 2 || def[0].Side != SideServer || def[1].Side != SideClient || def[1].Deps["github.com/LiteLDev/y"] != "1" { // a bare name is github.com/LiteLDev/<name>
		t.Fatalf("\"\" = %+v (client's client entry in place of its own)", def)
	}
	if lua := v.Variants["lua"]; len(lua) != 2 || lua[1].Side != SideClient {
		t.Fatalf("lua = %+v", lua)
	}
	if d.Latest.Variant != "" {
		t.Fatalf("latest = %q", d.Latest.Variant)
	}
	// folding again changes nothing
	again, _ := json.Marshal(d)
	if d2 := decodeDetail(t, string(again)); !reflect.DeepEqual(d2.Versions, d.Versions) {
		t.Fatal("the fold is not idempotent")
	}
}

// Version 4 of the catalogue (legacy client variants as published) and
// version 5 (folded) decode to the same detail.
func TestFoldedCatalogueVersionsAgree(t *testing.T) {
	v4 := sharedDetail(t, "github.com/LiteLDev/LegacyScriptEngine")
	v5 := sharedDetail(t, "v5/github.com/LiteLDev/LegacyScriptEngine")
	if !reflect.DeepEqual(v4.Versions, v5.Versions) {
		t.Fatal("v4 and v5 decode to different versions")
	}
	p4, _ := ParsePackage(v4)
	p5, _ := ParsePackage(v5)
	if p4.PreferredVariant != p5.PreferredVariant || len(p4.Variants) != len(p5.Variants) {
		t.Fatalf("packages differ: %+v / %+v", p4.Variants, p5.Variants)
	}
	for _, v := range v5.Versions {
		for name := range v.Variants {
			if _, legacy := LegacyClientBase(name); legacy {
				t.Fatalf("%s still has %q", v.Version, name)
			}
		}
	}
}

func TestInstallVariant(t *testing.T) {
	d := decodeDetail(t, `{"id":"github.com/a/b","versions":[
		{"version":"2.0.0","format":4,"variants":{"":[{"side":"client","platform":"win-x64"}],"lua":[{"side":"client","platform":"win-x64"}]}},
		{"version":"1.0.0","variants":{"":[{"side":"server","platform":"win-x64"}],"client":[{"side":"client","platform":"win-x64"}],
			"lua":[{"side":"server","platform":"win-x64"}],"client_lua":[{"side":"client","platform":"win-x64"}],
			"zeta":[{"side":"server","platform":"win-x64"}],"client_zeta":[{"side":"server","platform":"win-x64"}]}}]}`)
	for _, tc := range []struct {
		version, variant, want string
		fallback               bool
	}{
		{"1.0.0", "", "client", true},
		{"v1.0.0", "lua", "client_lua", true},
		{"1.0.0", "client_lua", "client_lua", false},
		// "client_zeta" holds no client build: it was not folded, so "zeta" is a variant of its own
		{"1.0.0", "zeta", "zeta", false},
		{"2.0.0", "", "", false},
		{"2.0.0", "lua", "lua", false},
		{"3.0.0", "lua", "lua", false},
	} {
		got, fallback := InstallVariant(d, tc.version, tc.variant)
		if got != tc.want || fallback != tc.fallback {
			t.Errorf("InstallVariant(%s, %q) = %q %v, want %q %v", tc.version, tc.variant, got, fallback, tc.want, tc.fallback)
		}
	}
	if got, fallback := InstallVariant(nil, "1.0.0", "lua"); got != "lua" || fallback {
		t.Errorf("no detail: %q %v", got, fallback)
	}
}
