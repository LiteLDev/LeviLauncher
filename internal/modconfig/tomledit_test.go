package modconfig

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/liteldev/LeviLauncher/internal/modconfig/internal/doc"
)

func mustTOML(t *testing.T, text string) *doc.Object {
	t.Helper()
	v, err := doc.ParseTOML([]byte(text))
	if err != nil {
		t.Fatalf("%q: %v", text, err)
	}
	return v.(*doc.Object)
}

// edit changes the value at the given keys and renders the text.
func renderWith(t *testing.T, text string, change func(root *doc.Object)) (string, bool) {
	t.Helper()
	old := mustTOML(t, text)
	next := old.Clone()
	change(next)
	inPlace, err := editTOML(text, old, next)
	whole := err != nil
	if err == nil {
		if v, perr := doc.ParseTOML([]byte(inPlace)); perr != nil || !doc.Equal(v, next) {
			whole = true
		}
	}
	out, rerr := RenderTOML(text, old, next)
	if rerr != nil {
		t.Fatalf("RenderTOML: %v", rerr)
	}
	if v := mustTOML(t, out); !doc.Equal(v, next) {
		t.Fatalf("the text does not say what was asked:\n%s", out)
	}
	return out, whole
}

func num(s string) any { return jsonNumber(s) }

func TestRenderTOMLInPlace(t *testing.T) {
	cases := []struct {
		name, text, want string
		change           func(r *doc.Object)
	}{
		{
			"change a value keeps the comment after it",
			"a = 1 # one\nb = \"x\"\n",
			"a = 2 # one\nb = \"x\"\n",
			func(r *doc.Object) { r.Set("a", num("2")) },
		},
		{
			"remove a key with its line",
			"# c\na = 1\nb = 2\n",
			"# c\nb = 2\n",
			func(r *doc.Object) { r.Delete("a") },
		},
		{
			"add a key after the last key of the root, before the tables",
			"a = 1\n\n[t]\nx = 1\n",
			"a = 1\nb = true\n\n[t]\nx = 1\n",
			func(r *doc.Object) { r.Set("b", true) },
		},
		{
			"add a key to a table",
			"[t]\nx = 1\n# end\n\n[u]\ny = 2\n",
			"[t]\nx = 1\nz = \"s\"\n# end\n\n[u]\ny = 2\n",
			func(r *doc.Object) {
				t, _ := r.Get("t")
				t.(*doc.Object).Set("z", "s")
			},
		},
		{
			"add a key to an empty table",
			"[t]\n\n[u]\ny = 2\n",
			"[t]\nz = 1\n\n[u]\ny = 2\n",
			func(r *doc.Object) {
				t, _ := r.Get("t")
				t.(*doc.Object).Set("z", num("1"))
			},
		},
		{
			"remove a table with its keys",
			"a = 1\n\n[t]\nx = 1\ny = 2\n\n[u]\nz = 3\n",
			"a = 1\n\n\n[u]\nz = 3\n",
			func(r *doc.Object) { r.Delete("t") },
		},
		{
			"add a table after the tables",
			"a = 1\n[t]\nx = 1\n",
			"a = 1\n[t]\nx = 1\n\n[n]\nk = 1\n",
			func(r *doc.Object) {
				n := doc.NewObject()
				n.Set("k", num("1"))
				r.Set("n", n)
			},
		},
		{
			"replace an array and an inline table",
			"a = [1, 2] # xs\nb = { p = 1 }\n",
			"a = [1, 2, 3] # xs\nb = { p = 2 }\n",
			func(r *doc.Object) {
				r.Set("a", []any{num("1"), num("2"), num("3")})
				b := doc.NewObject()
				b.Set("p", num("2"))
				r.Set("b", b)
			},
		},
		{
			"a multi-line array and string stay scanned",
			"a = [\n  1, # one\n  2,\n]\ns = \"\"\"\nx\n[not]\n\"\"\"\nz = 1\n",
			"a = [\n  1, # one\n  2,\n]\ns = \"\"\"\nx\n[not]\n\"\"\"\nz = 2\n",
			func(r *doc.Object) { r.Set("z", num("2")) },
		},
		{
			"dotted keys",
			"a.b = 1\na.c = 2\nd = 3\n",
			"a.b = 5\na.c = 2\na.e = 7\nd = 3\n",
			func(r *doc.Object) {
				a, _ := r.Get("a")
				a.(*doc.Object).Set("b", num("5"))
				a.(*doc.Object).Set("e", num("7"))
			},
		},
		{
			"crlf",
			"a = 1\r\nb = 2\r\n",
			"a = 1\r\nb = 2\r\nc = 3\r\n",
			func(r *doc.Object) { r.Set("c", num("3")) },
		},
		{
			"no newline at the end",
			"a = 1",
			"a = 1\nb = 2\n",
			func(r *doc.Object) { r.Set("b", num("2")) },
		},
		{
			"array of tables: change, add, remove",
			"[[s]]\nn = 1\n\n[[s]]\nn = 2\n",
			"[[s]]\nn = 10\n\n[[s]]\nn = 2\n\n[[s]]\nn = 3\n",
			func(r *doc.Object) {
				s, _ := r.Get("s")
				arr := s.([]any)
				arr[0].(*doc.Object).Set("n", num("10"))
				e := doc.NewObject()
				e.Set("n", num("3"))
				r.Set("s", append(arr, e))
			},
		},
		{
			"array of tables: remove the last element",
			"[[s]]\nn = 1\n\n[[s]]\nn = 2\n",
			"[[s]]\nn = 1\n\n",
			func(r *doc.Object) {
				s, _ := r.Get("s")
				r.Set("s", s.([]any)[:1])
			},
		},
		{
			"a key with a quoted name",
			"\"a b\" = 1\n",
			"\"a b\" = 2\n",
			func(r *doc.Object) { r.Set("a b", num("2")) },
		},
		{
			"a nested table under a table",
			"[t]\nx = 1\n\n[t.u]\ny = 2\n",
			"[t]\nx = 1\n\n[t.u]\ny = 3\n",
			func(r *doc.Object) {
				t, _ := r.Get("t")
				u, _ := t.(*doc.Object).Get("u")
				u.(*doc.Object).Set("y", num("3"))
			},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, whole := renderWith(t, c.text, c.change)
			if whole {
				t.Fatalf("the file was written whole:\n%s", got)
			}
			if got != c.want {
				t.Fatalf("got:\n%q\nwant:\n%q", got, c.want)
			}
		})
	}
}

func TestRenderTOMLFallsBackToWholeFile(t *testing.T) {
	// An element that is not a table cannot join an array of tables.
	text := "# gone\n[[s]]\nn = 1\n"
	out, whole := renderWith(t, text, func(r *doc.Object) {
		s, _ := r.Get("s")
		r.Set("s", append(s.([]any), num("5")))
	})
	if !whole || strings.Contains(out, "# gone") {
		t.Fatalf("expected a whole file without comments, got %q (whole=%v)", out, whole)
	}
	// A text that cannot be scanned is written whole too.
	old := mustTOML(t, "a = 1\n")
	next := old.Clone()
	next.Set("a", num("2"))
	out, err := RenderTOML("a = 1 b\n", old, next)
	if err != nil || out != "a = 2\n" {
		t.Fatalf("%q %v", out, err)
	}
}

func TestRenderTOMLNullFails(t *testing.T) {
	old := mustTOML(t, "a = 1\n")
	next := old.Clone()
	next.Set("a", nil)
	if _, err := RenderTOML("a = 1\n", old, next); err == nil {
		t.Fatalf("null was written")
	}
}

func jsonNumber(s string) json.Number { return json.Number(s) }
