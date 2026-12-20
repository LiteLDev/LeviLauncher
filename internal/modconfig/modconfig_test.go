package modconfig

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/liteldev/LeviLauncher/internal/modconfig/internal/doc"
)

func write(t *testing.T, dir, rel, text string) {
	t.Helper()
	p := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestFiles(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "config/a.json", "{}")
	write(t, dir, "config/sub/deep/b.toml", "")
	write(t, dir, "config/c.txt", "")
	write(t, dir, "config.toml", "")
	write(t, dir, "money.json", "{}")
	write(t, dir, "data/config.json", "{}")
	got := Files(dir)
	want := []string{"config.toml", "config/a.json", "config/sub/deep/b.toml"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Files = %v, want %v", got, want)
	}
}

func TestResolveRejectsEscapes(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "config/a.json", "{}")
	write(t, filepath.Dir(dir), "outside.json", "{}")
	if _, err := Resolve(dir, "config/a.json"); err != nil {
		t.Fatalf("a config file: %v", err)
	}
	for _, rel := range []string{"../outside.json", "config/../../outside.json", "manifest.json",
		"data/config.json", `config\a.json`, "/config/a.json", "config/missing.json", "config/"} {
		if _, err := Resolve(dir, rel); err == nil {
			t.Errorf("Resolve(%q) succeeded", rel)
		}
	}
	link := filepath.Join(dir, "config", "link.json")
	if err := os.Symlink(filepath.Join(filepath.Dir(dir), "outside.json"), link); err == nil {
		if _, err := Resolve(dir, "config/link.json"); err == nil {
			t.Errorf("a link out of the mod directory was resolved")
		}
	}
}

func TestParseJSONAcceptsCommentsAndTrailingCommas(t *testing.T) {
	v, err := Parse(FormatJSON, []byte("{\n // c\n \"a\": 1, /* x */ \"b\": [1, 2,],\n}\n"))
	if err != nil {
		t.Fatal(err)
	}
	o := v.(*doc.Object)
	if !reflect.DeepEqual(o.Keys(), []string{"a", "b"}) {
		t.Fatalf("keys = %v", o.Keys())
	}
}

func TestWrittenReference(t *testing.T) {
	jv, _ := Parse(FormatJSON, []byte(`{"$schema": "s.json", "a": 1}`))
	if ref, member, ok := WrittenReference(FormatJSON, "", jv); !ok || !member || ref != "s.json" {
		t.Fatalf("json: %q %v %v", ref, member, ok)
	}
	text := "\n# hello\n#:schema  https://x/y.json \nkey = 1\n"
	tv, _ := Parse(FormatTOML, []byte(text))
	if ref, member, ok := WrittenReference(FormatTOML, text, tv); !ok || member || ref != "https://x/y.json" {
		t.Fatalf("toml directive: %q %v %v", ref, member, ok)
	}
	text = "key = 1\n#:schema late.json\n"
	tv, _ = Parse(FormatTOML, []byte(text))
	if _, _, ok := WrittenReference(FormatTOML, text, tv); ok {
		t.Fatalf("a directive after a key was read")
	}
	text = "\"$schema\" = \"k.json\"\n"
	tv, _ = Parse(FormatTOML, []byte(text))
	if ref, member, ok := WrittenReference(FormatTOML, text, tv); !ok || !member || ref != "k.json" {
		t.Fatalf("toml key: %q %v %v", ref, member, ok)
	}
	if DefaultReference("money.json") != "money.schema.json" {
		t.Fatalf("default reference")
	}
}

const sampleSchema = `{
  "$schema": "https://json-schema.org/draft/2020-12/schema",
  "title": "Demo",
  "type": "object",
  "required": ["port"],
  "properties": {
    "port": {"type": "integer", "minimum": 1, "maximum": 65535, "title": "Port", "description": "The port."},
    "name": {"$ref": "#/$defs/name"},
    "tags": {"type": "array", "items": {"type": "string", "title": "Tag"}}
  },
  "$defs": {"name": {"type": "string", "minLength": 2, "title": "Name"}}
}`

func newMod(t *testing.T, rel, text string) (SchemaSource, string) {
	t.Helper()
	dir := t.TempDir()
	write(t, dir, rel, text)
	return SchemaSource{ModDir: dir}, rel
}

func TestReadWithSchemaNextToFile(t *testing.T) {
	src, rel := newMod(t, "config/demo.json", `{"port": 70000, "name": "x", "tags": ["a"]}`)
	write(t, src.ModDir, "config/demo.schema.json", sampleSchema)
	res, err := Read(src, rel)
	if err != nil {
		t.Fatal(err)
	}
	if res.SchemaRef != "demo.schema.json" || res.SchemaError != "" {
		t.Fatalf("ref %q error %q", res.SchemaRef, res.SchemaError)
	}
	if res.Report.Titles["/port"] != "Port" || res.Report.Descriptions["/port"] != "The port." {
		t.Fatalf("titles %v descriptions %v", res.Report.Titles, res.Report.Descriptions)
	}
	if res.Report.Titles["/name"] != "Name" || res.Report.Titles["/tags/0"] != "Tag" || res.Report.Titles[""] != "Demo" {
		t.Fatalf("titles %v", res.Report.Titles)
	}
	if len(res.Report.Errors["/port"]) == 0 || len(res.Report.Errors["/name"]) == 0 {
		t.Fatalf("errors %v", res.Report.Errors)
	}
	if len(res.Report.Errors["/tags/0"]) != 0 {
		t.Fatalf("errors %v", res.Report.Errors)
	}
}

func TestReadSchemaOutsideModIsNotUsed(t *testing.T) {
	src, rel := newMod(t, "config/demo.json", `{"$schema": "../../outside.schema.json", "port": 1}`)
	write(t, filepath.Dir(src.ModDir), "outside.schema.json", `{"type":"string"}`)
	res, err := Read(src, rel)
	if err != nil {
		t.Fatal(err)
	}
	if res.SchemaError == "" || len(res.Report.Errors) != 0 {
		t.Fatalf("error %q report %v", res.SchemaError, res.Report.Errors)
	}
	for _, ref := range []string{"/etc/x.json", "file:///etc/x.json", "http://x/y.json", `C:\x.json`} {
		src2, rel2 := newMod(t, "config/demo.json", `{"$schema": "`+strings.ReplaceAll(ref, `\`, `\\`)+`"}`)
		res, err := Read(src2, rel2)
		if err != nil || res.SchemaError == "" {
			t.Errorf("%s: err %v schema error %q", ref, err, res.SchemaError)
		}
	}
}

func TestReadHTTPSSchemaUsesFetchAndCache(t *testing.T) {
	src, rel := newMod(t, "config/demo.json", `{"$schema": "https://example.test/s.json", "port": "x"}`)
	src.CacheDir = filepath.Join(t.TempDir(), "cache")
	calls := 0
	src.Fetch = func(u string) ([]byte, error) {
		calls++
		if u != "https://example.test/s.json" {
			t.Fatalf("fetched %q", u)
		}
		return []byte(`{"type":"object","properties":{"port":{"type":"integer"}}}`), nil
	}
	res, err := Read(src, rel)
	if err != nil || res.SchemaError != "" || len(res.Report.Errors["/port"]) == 0 {
		t.Fatalf("err %v, schema error %q, errors %v", err, res.SchemaError, res.Report)
	}
	src.Fetch = func(string) ([]byte, error) { return nil, errors.New("offline") }
	res, err = Read(src, rel)
	if err != nil || res.SchemaError != "" || len(res.Report.Errors["/port"]) == 0 {
		t.Fatalf("cached: err %v, schema error %q", err, res.SchemaError)
	}
	src.CacheDir = ""
	res, _ = Read(src, rel)
	if res.SchemaError == "" {
		t.Fatalf("offline without a cache was used")
	}
	if calls != 1 {
		t.Fatalf("calls = %d", calls)
	}
}

func TestCheckRejectsNewErrorsOnly(t *testing.T) {
	src, rel := newMod(t, "config/demo.json", `{"port": 80, "name": "a"}`)
	write(t, src.ModDir, "config/demo.schema.json", sampleSchema)
	res, err := Read(src, rel)
	if err != nil {
		t.Fatal(err)
	}
	before := res.Value
	// "name" is too short already: another short name is not a new error.
	after := clone(before)
	setMember(after, "name", &Node{Type: TypeString, Text: "b"})
	got, err := Check(src, rel, before, after, "/name")
	if err != nil || got.Reason != "" {
		t.Fatalf("existing error: %v %q", err, got.Reason)
	}
	// An invalid port is new.
	after = clone(before)
	setMember(after, "port", &Node{Type: TypeNumber, Text: "70000"})
	got, _ = Check(src, rel, before, after, "/port")
	if got.Reason == "" {
		t.Fatalf("a port out of range was taken")
	}
	// The same change, judged at another location, adds nothing there.
	got, _ = Check(src, rel, before, after, "/name")
	if got.Reason != "" {
		t.Fatalf("reason %q", got.Reason)
	}
	// A valid change is taken and reported.
	after = clone(before)
	setMember(after, "port", &Node{Type: TypeNumber, Text: "8080"})
	got, _ = Check(src, rel, before, after, "/port")
	if got.Reason != "" || len(got.Report.Errors["/name"]) == 0 {
		t.Fatalf("reason %q errors %v", got.Reason, got.Report.Errors)
	}
}

func TestCheckTOMLNull(t *testing.T) {
	src, rel := newMod(t, "config/demo.toml", "a = 1\n")
	res, _ := Read(src, rel)
	after := clone(res.Value)
	setMember(after, "a", &Node{Type: TypeNull})
	got, err := Check(src, rel, res.Value, after, "/a")
	if err != nil || !got.Null || got.Reason == "" {
		t.Fatalf("%v %+v", err, got)
	}
}

func clone(n *Node) *Node {
	c := *n
	c.Keys = append([]string(nil), n.Keys...)
	c.Children = make([]*Node, len(n.Children))
	for i, ch := range n.Children {
		c.Children[i] = clone(ch)
	}
	return &c
}

func setMember(o *Node, key string, v *Node) {
	for i, k := range o.Keys {
		if k == key {
			o.Children[i] = v
			return
		}
	}
	o.Keys = append(o.Keys, key)
	o.Children = append(o.Children, v)
}

func TestSaveJSONWritesWholeFileInOrder(t *testing.T) {
	src, rel := newMod(t, "config/demo.json", "{\n // note\n \"b\": 1, \"a\": [1,],\n}\n")
	res, err := Read(src, rel)
	if err != nil {
		t.Fatal(err)
	}
	setMember(res.Value, "c", &Node{Type: TypeString, Text: "x"})
	if err := Save(src, rel, res.Value); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(filepath.Join(src.ModDir, "config", "demo.json"))
	want := "{\n  \"b\": 1,\n  \"a\": [\n    1\n  ],\n  \"c\": \"x\"\n}\n"
	if string(data) != want {
		t.Fatalf("got %q want %q", data, want)
	}
}

func TestSaveTOMLKeepsComments(t *testing.T) {
	text := "# top\nname = \"x\" # trailing\nport = 80\n\n[server]\nhost = \"a\"\n# keep me\ndebug = false\n"
	src, rel := newMod(t, "config/demo.toml", text)
	res, err := Read(src, rel)
	if err != nil {
		t.Fatal(err)
	}
	setMember(res.Value, "port", &Node{Type: TypeNumber, Text: "81"})
	server := res.Value.Children[2]
	setMember(server, "debug", &Node{Type: TypeBoolean, Bool: true})
	if err := Save(src, rel, res.Value); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(filepath.Join(src.ModDir, "config", "demo.toml"))
	want := "# top\nname = \"x\" # trailing\nport = 81\n\n[server]\nhost = \"a\"\n# keep me\ndebug = true\n"
	if string(data) != want {
		t.Fatalf("got %q want %q", data, want)
	}
}
