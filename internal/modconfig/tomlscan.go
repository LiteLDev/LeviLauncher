package modconfig

import (
	"errors"
	"strconv"
	"strings"
	"unicode/utf8"
)

// A statement of a TOML text: a key and its value, a [table] header or an
// [[array of tables]] header. The scanner finds where each lies in the text;
// it does not read the values (doc.ParseTOML does).

const (
	stmtKV = iota
	stmtTable
	stmtArrayTable
)

type stmt struct {
	kind int
	// path is the full path of the key, or of the table, as the keys of the
	// value that the file represents, an element of an array of tables being
	// a token that begins with elemMark.
	path []string
	// start and end are the offsets of its lines, the line break included.
	start, end int
	// vs and ve are the offsets of the value of a key.
	vs, ve int
	// sec is whether it lies in a section: at or after a header.
	sec bool
	// keyLen is the number of keys of a dotted key as written.
	keyLen int
}

const elemMark = "\x01"

func elemToken(i int) string { return elemMark + strconv.Itoa(i) }

func isElemToken(t string) bool { return strings.HasPrefix(t, elemMark) }

func pathKey(path []string) string { return strings.Join(path, "\x00") }

var errScan = errors.New("modconfig: cannot locate the TOML statements")

type scanner struct {
	src string
	pos int
}

// scanTOML finds the statements of a TOML text.
func scanTOML(src string) ([]*stmt, error) {
	s := &scanner{src: strings.TrimPrefix(src, "\ufeff")}
	// A byte order mark is kept in the offsets: they are those of src.
	bom := len(src) - len(s.src)
	var out []*stmt
	var table []string
	counts := map[string]int{}
	for s.pos < len(s.src) {
		line := s.pos
		s.skipSpaces()
		if s.pos >= len(s.src) {
			break
		}
		switch c := s.src[s.pos]; {
		case c == '\n' || c == '\r':
			s.pos = s.lineEnd(s.pos)
		case c == '#':
			s.pos = s.lineEnd(s.pos)
		case c == '[':
			array := strings.HasPrefix(s.src[s.pos:], "[[")
			s.pos++
			if array {
				s.pos++
			}
			keys, err := s.key()
			if err != nil {
				return nil, err
			}
			if !strings.HasPrefix(s.src[s.pos:], "]") {
				return nil, errScan
			}
			s.pos++
			if array {
				if !strings.HasPrefix(s.src[s.pos:], "]") {
					return nil, errScan
				}
				s.pos++
			}
			if err := s.endOfLine(); err != nil {
				return nil, err
			}
			table = canonical(keys, array, counts)
			kind := stmtTable
			if array {
				kind = stmtArrayTable
			}
			out = append(out, &stmt{kind: kind, path: table, start: line + bom, end: s.pos + bom, sec: true})
		default:
			keys, err := s.key()
			if err != nil {
				return nil, err
			}
			s.skipSpaces()
			if s.pos >= len(s.src) || s.src[s.pos] != '=' {
				return nil, errScan
			}
			s.pos++
			s.skipSpaces()
			vs := s.pos
			if err := s.value(); err != nil {
				return nil, err
			}
			ve := s.pos
			if err := s.endOfLine(); err != nil {
				return nil, err
			}
			path := append(append([]string(nil), table...), keys...)
			out = append(out, &stmt{kind: stmtKV, path: path, start: line + bom, end: s.pos + bom,
				vs: vs + bom, ve: ve + bom, sec: table != nil, keyLen: len(keys)})
		}
	}
	return out, nil
}

// canonical gives the path of a header: an array of tables that a header
// passes through stands for its last element.
func canonical(keys []string, array bool, counts map[string]int) []string {
	var cur []string
	for i, k := range keys {
		cur = append(cur, k)
		key := pathKey(cur)
		last := i == len(keys)-1
		switch {
		case last && array:
			n := counts[key]
			counts[key] = n + 1
			cur = append(cur, elemToken(n))
		case !last:
			if n := counts[key]; n > 0 {
				cur = append(cur, elemToken(n-1))
			}
		}
	}
	return cur
}

func (s *scanner) skipSpaces() {
	for s.pos < len(s.src) && (s.src[s.pos] == ' ' || s.src[s.pos] == '\t') {
		s.pos++
	}
}

// lineEnd is the offset after the line break of the line that holds p.
func (s *scanner) lineEnd(p int) int {
	if i := strings.IndexByte(s.src[p:], '\n'); i >= 0 {
		return p + i + 1
	}
	return len(s.src)
}

// endOfLine takes the spaces and the comment after a statement and its line
// break.
func (s *scanner) endOfLine() error {
	s.skipSpaces()
	if s.pos >= len(s.src) {
		return nil
	}
	switch s.src[s.pos] {
	case '#':
		s.pos = s.lineEnd(s.pos)
	case '\n':
		s.pos++
	case '\r':
		if strings.HasPrefix(s.src[s.pos:], "\r\n") {
			s.pos += 2
		} else {
			return errScan
		}
	default:
		return errScan
	}
	return nil
}

func isBare(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' || c == '-'
}

// key reads a dotted key.
func (s *scanner) key() ([]string, error) {
	var keys []string
	for {
		s.skipSpaces()
		if s.pos >= len(s.src) {
			return nil, errScan
		}
		switch c := s.src[s.pos]; {
		case c == '"':
			k, err := s.basicString()
			if err != nil {
				return nil, err
			}
			keys = append(keys, k)
		case c == '\'':
			end := strings.IndexByte(s.src[s.pos+1:], '\'')
			nl := strings.IndexByte(s.src[s.pos+1:], '\n')
			if end < 0 || (nl >= 0 && nl < end) {
				return nil, errScan
			}
			keys = append(keys, s.src[s.pos+1:s.pos+1+end])
			s.pos += end + 2
		case isBare(c):
			start := s.pos
			for s.pos < len(s.src) && isBare(s.src[s.pos]) {
				s.pos++
			}
			keys = append(keys, s.src[start:s.pos])
		default:
			return nil, errScan
		}
		s.skipSpaces()
		if s.pos < len(s.src) && s.src[s.pos] == '.' {
			s.pos++
			continue
		}
		return keys, nil
	}
}

// basicString reads a "string" on one line and returns what it says.
func (s *scanner) basicString() (string, error) {
	var b strings.Builder
	i := s.pos + 1
	for i < len(s.src) {
		c := s.src[i]
		switch {
		case c == '"':
			s.pos = i + 1
			return b.String(), nil
		case c == '\n':
			return "", errScan
		case c == '\\':
			i++
			if i >= len(s.src) {
				return "", errScan
			}
			switch e := s.src[i]; e {
			case 'b':
				b.WriteByte('\b')
			case 't':
				b.WriteByte('\t')
			case 'n':
				b.WriteByte('\n')
			case 'f':
				b.WriteByte('\f')
			case 'r':
				b.WriteByte('\r')
			case 'e':
				b.WriteByte(0x1b)
			case '"', '\\':
				b.WriteByte(e)
			case 'x', 'u', 'U':
				n := map[byte]int{'x': 2, 'u': 4, 'U': 8}[e]
				if i+n >= len(s.src) {
					return "", errScan
				}
				r, err := strconv.ParseUint(s.src[i+1:i+1+n], 16, 32)
				if err != nil {
					return "", errScan
				}
				b.WriteRune(rune(r))
				i += n
			default:
				return "", errScan
			}
			i++
		default:
			_, size := utf8.DecodeRuneInString(s.src[i:])
			b.WriteString(s.src[i : i+size])
			i += size
		}
	}
	return "", errScan
}

// value moves over a value.
func (s *scanner) value() error {
	if s.pos >= len(s.src) {
		return errScan
	}
	switch c := s.src[s.pos]; {
	case c == '[' || c == '{':
		return s.nested()
	case c == '"' || c == '\'':
		return s.stringValue()
	}
	start := s.pos
	for s.pos < len(s.src) {
		switch s.src[s.pos] {
		case ' ', '\t', '\r', '\n', '#', ',', ']', '}':
			if s.pos == start {
				return errScan
			}
			return nil
		}
		s.pos++
	}
	if s.pos == start {
		return errScan
	}
	return nil
}

// stringValue moves over a string of any of the four kinds.
func (s *scanner) stringValue() error {
	q := s.src[s.pos]
	triple := strings.Repeat(string(q), 3)
	if strings.HasPrefix(s.src[s.pos:], triple) {
		i := s.pos + 3
		for i < len(s.src) {
			if q == '"' && s.src[i] == '\\' {
				i += 2
				continue
			}
			if strings.HasPrefix(s.src[i:], triple) {
				i += 3
				for n := 0; n < 2 && i < len(s.src) && s.src[i] == q; n++ {
					i++
				}
				s.pos = i
				return nil
			}
			i++
		}
		return errScan
	}
	i := s.pos + 1
	for i < len(s.src) {
		switch {
		case s.src[i] == '\n':
			return errScan
		case q == '"' && s.src[i] == '\\':
			i += 2
			continue
		case s.src[i] == q:
			s.pos = i + 1
			return nil
		}
		i++
	}
	return errScan
}

// nested moves over an array or an inline table, which may span lines and
// hold comments.
func (s *scanner) nested() error {
	depth := 0
	for s.pos < len(s.src) {
		switch c := s.src[s.pos]; c {
		case '[', '{':
			depth++
			s.pos++
		case ']', '}':
			depth--
			s.pos++
			if depth == 0 {
				return nil
			}
		case '"', '\'':
			if err := s.stringValue(); err != nil {
				return err
			}
		case '#':
			s.pos = s.lineEnd(s.pos)
		default:
			s.pos++
		}
	}
	return errScan
}
