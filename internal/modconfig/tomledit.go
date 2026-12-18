package modconfig

import (
	"errors"
	"sort"
	"strings"

	"github.com/liteldev/LeviLauncher/internal/modconfig/internal/doc"
)

// errUnsupported is returned when a change cannot be made in the text of a
// file; the caller writes the whole file then.
var errUnsupported = errors.New("modconfig: the change cannot be made in place")

// RenderTOML gives the text of a TOML file that holds the new value, from
// the text of the file that holds the old one. It changes the text only where
// the value differs: a key whose value changed holds the new value, written
// inline, in place of the old one; a key or a table that is gone is removed
// with its lines; a new key goes after the last key of its table, and a new
// table after the tables it belongs with. Every other character, comments
// included, stays. When the change cannot be made so, the file is written
// whole, and holds no comments.
func RenderTOML(text string, old, next any) (string, error) {
	if edited, err := editTOML(text, old, next); err == nil {
		// Whatever the edit did, the text must say what it was asked to say.
		if v, perr := doc.ParseTOML([]byte(edited)); perr == nil && doc.Equal(v, next) {
			return edited, nil
		}
	}
	whole, err := doc.MarshalTOML(next)
	if err != nil {
		return "", err
	}
	return string(whole), nil
}

type edit struct {
	start, end int
	text       string
	seq        int
}

type editor struct {
	src   string
	nl    string
	stmts []*stmt

	leaves     map[string]*stmt // key => the stmt of a key with a value
	headers    map[string]*stmt // table => its header
	containers map[string]bool  // paths that have something below them
	elems      map[string]int   // array of tables => its element count

	edits   []edit
	removed [][2]int
}

func editTOML(src string, old, next any) (string, error) {
	oldObj, ok1 := old.(*doc.Object)
	nextObj, ok2 := next.(*doc.Object)
	if !ok1 || !ok2 {
		return "", errUnsupported
	}
	stmts, err := scanTOML(src)
	if err != nil {
		return "", err
	}
	e := &editor{
		src: src, nl: "\n", stmts: stmts,
		leaves: map[string]*stmt{}, headers: map[string]*stmt{},
		containers: map[string]bool{}, elems: map[string]int{},
	}
	if strings.Contains(src, "\r\n") {
		e.nl = "\r\n"
	}
	for _, s := range stmts {
		switch s.kind {
		case stmtKV:
			e.leaves[pathKey(s.path)] = s
		case stmtTable:
			e.headers[pathKey(s.path)] = s
		case stmtArrayTable:
			e.headers[pathKey(s.path)] = s
			parent := s.path[:len(s.path)-1]
			e.elems[pathKey(parent)]++
		}
		for i := 1; i < len(s.path); i++ {
			e.containers[pathKey(s.path[:i])] = true
		}
		if s.kind != stmtKV {
			e.containers[pathKey(s.path)] = true
		}
	}
	if err := e.object(nil, oldObj, nextObj); err != nil {
		return "", err
	}
	return e.apply(), nil
}

func (e *editor) apply() string {
	// Removals first, merged; then the other edits, in the order of the text.
	sort.Slice(e.removed, func(i, j int) bool { return e.removed[i][0] < e.removed[j][0] })
	var merged [][2]int
	for _, r := range e.removed {
		if n := len(merged); n > 0 && r[0] <= merged[n-1][1] {
			if r[1] > merged[n-1][1] {
				merged[n-1][1] = r[1]
			}
			continue
		}
		merged = append(merged, r)
	}
	all := append([]edit(nil), e.edits...)
	for _, r := range merged {
		all = append(all, edit{start: r[0], end: r[1], seq: -1})
	}
	sort.SliceStable(all, func(i, j int) bool {
		if all[i].start != all[j].start {
			return all[i].start < all[j].start
		}
		return all[i].seq < all[j].seq
	})
	var b strings.Builder
	pos := 0
	for _, ed := range all {
		if ed.start < pos {
			continue
		}
		b.WriteString(e.src[pos:ed.start])
		b.WriteString(ed.text)
		pos = ed.end
	}
	b.WriteString(e.src[pos:])
	return b.String()
}

func (e *editor) insert(at int, text string) {
	e.edits = append(e.edits, edit{start: at, end: at, text: text, seq: len(e.edits)})
}

func (e *editor) replace(start, end int, text string) {
	e.edits = append(e.edits, edit{start: start, end: end, text: text, seq: len(e.edits)})
}

func child(path []string, k string) []string {
	return append(append([]string(nil), path...), k)
}

// object edits the members of the table at path.
func (e *editor) object(path []string, old, next *doc.Object) error {
	for _, k := range old.Keys() {
		if !next.Has(k) {
			e.remove(child(path, k))
		}
	}
	for _, k := range old.Keys() {
		nv, ok := next.Get(k)
		if !ok {
			continue
		}
		ov, _ := old.Get(k)
		if err := e.value(child(path, k), ov, nv); err != nil {
			return err
		}
	}
	for _, k := range next.Keys() {
		if old.Has(k) {
			continue
		}
		nv, _ := next.Get(k)
		if err := e.add(path, k, nv); err != nil {
			return err
		}
	}
	return nil
}

// value edits the value at path, which is in the text as a key with a value,
// a table or an array of tables.
func (e *editor) value(path []string, old, next any) error {
	if doc.Equal(old, next) {
		return nil
	}
	key := pathKey(path)
	if leaf, ok := e.leaves[key]; ok {
		text, err := doc.MarshalTOMLInline(next)
		if err != nil {
			return err
		}
		e.replace(leaf.vs, leaf.ve, text)
		return nil
	}
	switch o := old.(type) {
	case *doc.Object:
		n, ok := next.(*doc.Object)
		if !ok || !e.containers[key] {
			return errUnsupported
		}
		return e.object(path, o, n)
	case []any:
		n, ok := next.([]any)
		if !ok || e.elems[key] != len(o) || len(o) == 0 {
			return errUnsupported
		}
		for _, item := range n {
			if _, isTable := item.(*doc.Object); !isTable {
				return errUnsupported
			}
		}
		for i := 0; i < len(o) && i < len(n); i++ {
			if err := e.value(append(append([]string(nil), path...), elemToken(i)),
				o[i], n[i]); err != nil {
				return err
			}
		}
		for i := len(n); i < len(o); i++ {
			e.remove(append(append([]string(nil), path...), elemToken(i)))
		}
		for i := len(o); i < len(n); i++ {
			if err := e.addElement(path, n[i].(*doc.Object)); err != nil {
				return err
			}
		}
		return nil
	}
	return errUnsupported
}

// hasPrefix reports whether path starts with prefix.
func hasPrefix(path, prefix []string) bool {
	if len(path) < len(prefix) {
		return false
	}
	for i := range prefix {
		if path[i] != prefix[i] {
			return false
		}
	}
	return true
}

// remove takes the key or table at path out of the text, with its lines.
func (e *editor) remove(path []string) {
	for _, s := range e.stmts {
		if !hasPrefix(s.path, path) {
			continue
		}
		if s.kind == stmtKV {
			e.removed = append(e.removed, [2]int{s.start, s.end})
			continue
		}
		e.removed = append(e.removed, [2]int{s.start, e.sectionEnd(s)})
	}
}

// sectionEnd is the end of the lines of a header and the keys under it.
func (e *editor) sectionEnd(h *stmt) int {
	end := h.end
	started := false
	for _, s := range e.stmts {
		if s == h {
			started = true
			continue
		}
		if !started {
			continue
		}
		if s.kind != stmtKV {
			break
		}
		end = s.end
	}
	return end
}

// add puts a new key into the table at path.
func (e *editor) add(path []string, k string, v any) error {
	if doc.IsTOMLTable(v) || doc.IsTOMLTableArray(v) {
		return e.addTable(path, k, v)
	}
	text, err := doc.MarshalTOMLInline(v)
	if err != nil {
		return err
	}
	at, dotted, err := e.keyPosition(path)
	if err != nil {
		return err
	}
	e.insertLines(at, doc.TOMLPath(append(dotted, k))+" = "+text)
	return nil
}

// keyPosition is the offset after the last key of the table at path, or
// where its first key goes; dotted is the keys that a new key of a table
// made of dotted keys starts with.
func (e *editor) keyPosition(path []string) (at int, dotted []string, err error) {
	if len(path) == 0 {
		last := -1
		first := len(e.src)
		for _, s := range e.stmts {
			if s.kind != stmtKV {
				first = s.start
				break
			}
			last = s.end
		}
		if last >= 0 {
			return last, nil, nil
		}
		return first, nil, nil
	}
	if header, headered := e.headers[pathKey(path)]; headered {
		at := header.end
		for _, s := range e.stmtsAfter(header) {
			if s.kind != stmtKV {
				break
			}
			at = s.end
		}
		return at, nil, nil
	}
	// A table made of dotted keys: after the last of them.
	at = -1
	for _, s := range e.stmts {
		if s.kind == stmtKV && len(s.path) > len(path) && hasPrefix(s.path, path) {
			section := len(s.path) - s.keyLen
			if section > len(path) {
				return 0, nil, errUnsupported
			}
			at = s.end
			dotted = append([]string(nil), s.path[section:len(path)]...)
		}
	}
	if at < 0 {
		return 0, nil, errUnsupported
	}
	return at, dotted, nil
}

func (e *editor) stmtsAfter(h *stmt) []*stmt {
	for i, s := range e.stmts {
		if s == h {
			return e.stmts[i+1:]
		}
	}
	return nil
}

// insertLines inserts a line at an offset that is the start of a line or the
// end of the text.
func (e *editor) insertLines(at int, line string) {
	text := line + e.nl
	if at > 0 && e.src[at-1] != '\n' {
		text = e.nl + text
	}
	e.insert(at, text)
}

// tablePosition is the offset after the tables that a new table in the table
// at path belongs with: after the last statement of the sections below it,
// or else after the last statement of the text.
func (e *editor) tablePosition(path []string) int {
	at := -1
	for _, s := range e.stmts {
		if len(path) > 0 && hasPrefix(s.path, path) && s.sec && s.end > at {
			at = s.end
		}
	}
	if at < 0 {
		for _, s := range e.stmts {
			if s.end > at {
				at = s.end
			}
		}
	}
	if at < 0 {
		return len(e.src)
	}
	return at
}

// addTable puts a new table, or array of tables, into the table at path.
func (e *editor) addTable(path []string, k string, v any) error {
	for _, t := range path {
		if isElemToken(t) {
			return errUnsupported
		}
	}
	keys := make([]string, 0, len(path)+1)
	keys = append(keys, path...)
	keys = append(keys, k)
	var wrapped any = v
	for i := len(keys) - 1; i >= 0; i-- {
		o := doc.NewObject()
		o.Set(keys[i], wrapped)
		wrapped = o
	}
	out, err := doc.MarshalTOML(wrapped)
	if err != nil {
		return err
	}
	return e.insertBlock(e.tablePosition(path), string(out))
}

// addElement appends an element to the array of tables at path.
func (e *editor) addElement(path []string, el *doc.Object) error {
	for _, t := range path {
		if isElemToken(t) {
			return errUnsupported
		}
	}
	header := "[[" + doc.TOMLPath(path) + "]]\n"
	var body string
	if el.Len() > 0 {
		var wrapped any = el
		for i := len(path) - 1; i >= 0; i-- {
			o := doc.NewObject()
			o.Set(path[i], wrapped)
			wrapped = o
		}
		out, err := doc.MarshalTOML(wrapped)
		if err != nil {
			return err
		}
		body = string(out)
		if rest, found := strings.CutPrefix(body, "["+doc.TOMLPath(path)+"]\n"); found {
			body = rest
		}
	}
	// The elements after this one, if any, are later in the text; the new
	// one goes after the last statement under the array.
	return e.insertBlock(e.arrayEnd(path), header+body)
}

func (e *editor) arrayEnd(path []string) int {
	at := -1
	for _, s := range e.stmts {
		if hasPrefix(s.path, path) && s.end > at {
			at = s.end
		}
	}
	if at < 0 {
		return len(e.src)
	}
	return at
}

// insertBlock inserts the text of tables at an offset, set apart by a blank
// line.
func (e *editor) insertBlock(at int, text string) error {
	text = strings.ReplaceAll(text, "\n", e.nl)
	if at > 0 {
		if e.src[at-1] != '\n' {
			text = e.nl + text
		}
		if !strings.HasSuffix(e.src[:at], e.nl+e.nl) {
			text = e.nl + text
		}
	}
	e.insert(at, text)
	return nil
}
