package modconfig

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"unicode/utf8"

	"github.com/liteldev/LeviLauncher/internal/modconfig/internal/doc"
	"github.com/santhosh-tekuri/jsonschema/v6"
)

// maxSchemaSize bounds the body of a schema got from a URL.
const maxSchemaSize = 8 << 20

// SchemaError says why a schema is not used: it cannot be got or read, or a
// reference of it cannot be.
type SchemaError struct{ Message string }

func (e *SchemaError) Error() string { return e.Message }

// WrittenReference returns the schema reference that a file writes: for a
// JSON file, the string member $schema of its object; for a TOML file, the
// first "#:schema" line of the comments that start it (as Taplo reads it),
// or else the string key $schema. fromMember says whether it is the member
// or the key $schema. ok is false when the file writes none.
func WrittenReference(format, text string, value any) (ref string, fromMember, ok bool) {
	if format == FormatTOML {
		if ref, ok := directive(text); ok {
			return ref, false, true
		}
	}
	if o, isObject := value.(*doc.Object); isObject {
		if m, has := o.Get("$schema"); has {
			if s, isString := m.(string); isString {
				return s, true, true
			}
		}
	}
	return "", false, false
}

// directive returns the rest of the first line that starts with "#:schema"
// among the comment lines and blank lines that start a TOML text.
func directive(text string) (string, bool) {
	text = strings.TrimPrefix(text, "\ufeff")
	for _, raw := range strings.Split(text, "\n") {
		line := strings.Trim(strings.TrimRight(raw, "\r"), " \t")
		if line == "" {
			continue
		}
		if !strings.HasPrefix(line, "#") {
			return "", false
		}
		if rest, found := strings.CutPrefix(line, "#:schema"); found {
			if rest == "" || rest[0] == ' ' || rest[0] == '\t' {
				if ref := strings.Trim(rest, " \t"); ref != "" {
					return ref, true
				}
				return "", false
			}
		}
	}
	return "", false
}

// DefaultReference is the name of the schema found next to a file that
// writes no reference: <stem>.schema.json.
func DefaultReference(fileName string) string {
	return strings.TrimSuffix(fileName, filepath.Ext(fileName)) + ".schema.json"
}

// Fetch gets the body of an https URL.
type Fetch func(url string) ([]byte, error)

// SchemaSource loads the schemas of a mod.
type SchemaSource struct {
	// ModDir is the mod directory. The schemas that are files are inside it.
	ModDir string
	// Fetch gets an https URL; nil forbids them.
	Fetch Fetch
	// CacheDir keeps what Fetch got (the http-<hash> entries), and is used
	// when a request fails. Empty means no cache.
	CacheDir string
}

// Schema is a compiled schema of a configuration file.
type Schema struct {
	// Reference is the schema reference, as the file writes it or as it is
	// found next to it.
	Reference string
	schema    *jsonschema.Schema
}

// Load compiles the schema of a file: the one it refers to, or <stem>.schema.json
// next to it. file is the absolute path of the file. It returns nil with no
// error when the file has none, and a *SchemaError when the schema cannot be
// used.
func (s SchemaSource) Load(file, format, text string, value any) (*Schema, error) {
	ref, _, ok := WrittenReference(format, text, value)
	if !ok {
		name := DefaultReference(filepath.Base(file))
		if info, err := os.Stat(filepath.Join(filepath.Dir(file), name)); err != nil || !info.Mode().IsRegular() {
			return nil, nil
		}
		ref = name
	}
	loc, err := s.resolve(file, ref)
	if err != nil {
		return nil, err
	}
	base, err := filepath.EvalSymlinks(s.ModDir)
	if err != nil {
		return nil, &SchemaError{"Cannot read the mod directory: " + err.Error()}
	}
	loader := &schemaLoader{base: base, fetch: s.Fetch, cacheDir: s.CacheDir}
	c := jsonschema.NewCompiler()
	c.DefaultDraft(jsonschema.Draft2020)
	c.UseLoader(jsonschema.SchemeURLLoader{"file": loader, "https": loader})
	compiled, err := c.Compile(loc)
	if err != nil {
		var se *SchemaError
		if errors.As(err, &se) {
			return nil, se
		}
		return nil, &SchemaError{fmt.Sprintf("%s is not a JSON Schema: %v", ref, err)}
	}
	return &Schema{Reference: ref, schema: compiled}, nil
}

// resolve makes the location of a schema reference: an https URL, or a file
// of the directory of the file.
func (s SchemaSource) resolve(file, ref string) (string, error) {
	if strings.HasPrefix(ref, "https://") {
		u, err := url.Parse(ref)
		if err != nil || u.Host == "" {
			return "", &SchemaError{ref + " is not a URL."}
		}
		return ref, nil
	}
	if strings.HasPrefix(ref, "/") || strings.HasPrefix(ref, `\`) || strings.Contains(ref, ":") {
		return "", &SchemaError{ref + " is neither an https URL nor a file of the mod."}
	}
	rel, err := url.Parse(strings.ReplaceAll(ref, `\`, "/"))
	if err != nil {
		return "", &SchemaError{ref + " is not a relative reference."}
	}
	return fileURL(filepath.Dir(file)).ResolveReference(rel).String(), nil
}

// fileURL is the URL of a directory, ending in '/'.
func fileURL(dir string) *url.URL {
	p := filepath.ToSlash(dir)
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	return &url.URL{Scheme: "file", Path: strings.TrimSuffix(p, "/") + "/"}
}

type schemaLoader struct {
	base     string
	fetch    Fetch
	cacheDir string
}

func (l *schemaLoader) Load(loc string) (any, error) {
	u, err := url.Parse(loc)
	if err != nil {
		return nil, &SchemaError{loc + " is not a URL."}
	}
	var body []byte
	switch u.Scheme {
	case "file":
		body, err = l.file(u)
	case "https":
		body, err = l.https(loc)
	default:
		err = &SchemaError{loc + " is neither an https URL nor a file of the mod."}
	}
	if err != nil {
		return nil, err
	}
	if !utf8.Valid(body) {
		return nil, &SchemaError{loc + " is not UTF-8 text."}
	}
	body = []byte(strings.TrimPrefix(string(body), "\ufeff"))
	v, err := jsonschema.UnmarshalJSON(strings.NewReader(string(body)))
	if err != nil {
		return nil, &SchemaError{fmt.Sprintf("%s is not a JSON Schema: %v", loc, err)}
	}
	return v, nil
}

// file reads a file of the mod directory; one outside it, a directory or a
// file that is not there is not used.
func (l *schemaLoader) file(u *url.URL) ([]byte, error) {
	p := u.Path
	if runtime.GOOS == "windows" && len(p) > 2 && p[0] == '/' && p[2] == ':' {
		p = p[1:]
	}
	path := filepath.FromSlash(p)
	real, err := filepath.EvalSymlinks(path)
	if err != nil {
		return nil, &SchemaError{"There is no file " + path + "."}
	}
	if !within(l.base, real) {
		return nil, &SchemaError{path + " is not in the directory of the mod."}
	}
	info, err := os.Stat(real)
	if err != nil || !info.Mode().IsRegular() {
		return nil, &SchemaError{"There is no file " + path + "."}
	}
	data, err := os.ReadFile(real)
	if err != nil {
		return nil, &SchemaError{"Cannot read " + path + ": " + err.Error()}
	}
	return data, nil
}

// https gets a URL and keeps the body; when the request fails, the kept one.
func (l *schemaLoader) https(loc string) ([]byte, error) {
	cached := ""
	if l.cacheDir != "" {
		sum := sha256.Sum256([]byte(loc))
		cached = filepath.Join(l.cacheDir, "http-"+hex.EncodeToString(sum[:8]))
	}
	var body []byte
	var err error
	if l.fetch == nil {
		err = errors.New("downloads are not allowed")
	} else {
		body, err = l.fetch(loc)
	}
	if err == nil {
		if cached != "" {
			if mkErr := os.MkdirAll(l.cacheDir, 0o755); mkErr == nil {
				_ = os.WriteFile(cached, body, 0o644)
			}
		}
		return body, nil
	}
	if cached != "" {
		if data, readErr := os.ReadFile(cached); readErr == nil {
			return data, nil
		}
	}
	return nil, &SchemaError{fmt.Sprintf("Cannot get %s: %v", loc, err)}
}

// FetchHTTPS returns a Fetch that gets an https URL with get, following
// redirects, and reads at most maxSchemaSize bytes.
func FetchHTTPS(get func(url string) (io.ReadCloser, int, error)) Fetch {
	return func(u string) ([]byte, error) {
		if !strings.HasPrefix(u, "https://") {
			return nil, errors.New("not an https URL")
		}
		body, status, err := get(u)
		if err != nil {
			return nil, err
		}
		defer body.Close()
		if status < 200 || status > 299 {
			return nil, fmt.Errorf("HTTP %d", status)
		}
		data, err := io.ReadAll(io.LimitReader(body, maxSchemaSize+1))
		if err != nil {
			return nil, err
		}
		if len(data) > maxSchemaSize {
			return nil, errors.New("the schema is too large")
		}
		return data, nil
	}
}
