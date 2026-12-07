package modconfig

import (
	"errors"
	"os"
	"sync"
	"unicode/utf8"

	"github.com/liteldev/LeviLauncher/internal/fsx"
)

// Error codes, which the frontend maps to texts.
const (
	CodePath  = "ERR_MODCFG_PATH"
	CodeRead  = "ERR_MODCFG_READ"
	CodeParse = "ERR_MODCFG_PARSE"
	CodeValue = "ERR_MODCFG_VALUE"
	CodeWrite = "ERR_MODCFG_WRITE"
)

// Error is an error with a code.
type Error struct {
	Code string
	Err  error
}

func (e *Error) Error() string {
	if e.Err != nil {
		return e.Code + ": " + e.Err.Error()
	}
	return e.Code
}

func (e *Error) Unwrap() error { return e.Err }

// maxFileSize bounds the files that are read.
const maxFileSize = 8 << 20

// ReadResult is a configuration file as the editor shows it.
type ReadResult struct {
	Format string `json:"format"`
	Value  *Node  `json:"value"`
	// SchemaRef is the schema reference of the file, empty without a schema.
	SchemaRef string `json:"schemaRef"`
	// SchemaMember says that SchemaRef is the member or the key $schema.
	SchemaMember bool `json:"schemaMember"`
	// SchemaError says why the schema is not used.
	SchemaError string  `json:"schemaError"`
	Report      *Report `json:"report"`
}

// CheckResult is the result of a change.
type CheckResult struct {
	// Reason says why the change is not taken, in English; empty when it is.
	Reason string `json:"reason"`
	// Null says that the change is not taken because TOML holds no null.
	Null   bool    `json:"null"`
	Report *Report `json:"report"`
}

var (
	loadedMu sync.Mutex
	loaded   = map[string]*Schema{}
)

func remember(file string, s *Schema) {
	loadedMu.Lock()
	defer loadedMu.Unlock()
	if s == nil {
		delete(loaded, file)
		return
	}
	loaded[file] = s
}

func recall(file string) *Schema {
	loadedMu.Lock()
	defer loadedMu.Unlock()
	return loaded[file]
}

func readText(file string) (string, error) {
	info, err := os.Stat(file)
	if err != nil {
		return "", &Error{CodeRead, err}
	}
	if info.Size() > maxFileSize {
		return "", &Error{CodeRead, errors.New("the file is too large")}
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return "", &Error{CodeRead, err}
	}
	if !utf8.Valid(data) {
		return "", &Error{CodeParse, errors.New("the file is not UTF-8 text")}
	}
	return string(data), nil
}

// Read reads a configuration file of a mod and loads its schema. A schema
// that cannot be used does not fail it: the file is edited as without one,
// and SchemaError says why.
func Read(src SchemaSource, rel string) (*ReadResult, error) {
	file, err := Resolve(src.ModDir, rel)
	if err != nil {
		return nil, &Error{CodePath, err}
	}
	text, err := readText(file)
	if err != nil {
		return nil, err
	}
	format := FormatOf(rel)
	value, err := Parse(format, []byte(text))
	if err != nil {
		return nil, &Error{CodeParse, err}
	}
	res := &ReadResult{Format: format, Value: FromValue(value), Report: EmptyReport()}
	if ref, member, ok := WrittenReference(format, text, value); ok {
		res.SchemaRef, res.SchemaMember = ref, member
	}
	schema, err := src.Load(file, format, text, value)
	remember(file, schema)
	switch {
	case err != nil:
		var se *SchemaError
		if errors.As(err, &se) {
			res.SchemaError = se.Message
		} else {
			res.SchemaError = err.Error()
		}
	case schema != nil:
		res.SchemaRef = schema.Reference
		res.Report = schema.Evaluate(value)
	}
	return res, nil
}

// Check validates a change of the value of a file, from before to after,
// whose location is the JSON Pointer of the value that changed (of the array,
// for a value added to it or removed from it). The change is not taken when,
// with it, the validation gives an error at the location or below it that it
// does not give without it.
func Check(src SchemaSource, rel string, before, after *Node, location string) (*CheckResult, error) {
	file, err := Resolve(src.ModDir, rel)
	if err != nil {
		return nil, &Error{CodePath, err}
	}
	next, err := after.Value()
	if err != nil {
		return nil, &Error{CodeValue, err}
	}
	res := &CheckResult{Report: EmptyReport()}
	if FormatOf(rel) == FormatTOML && hasNull(after) {
		res.Null = true
		res.Reason = "TOML holds no null."
		return res, nil
	}
	schema := recall(file)
	if schema == nil {
		return res, nil
	}
	prev, err := before.Value()
	if err != nil {
		return nil, &Error{CodeValue, err}
	}
	res.Report = schema.Evaluate(next)
	if reason, found := res.Report.NewErrorBelow(schema.Evaluate(prev), location); found {
		res.Reason = reason
	}
	return res, nil
}

func hasNull(n *Node) bool {
	if n.Type == TypeNull {
		return true
	}
	for _, c := range n.Children {
		if hasNull(c) {
			return true
		}
	}
	return false
}

// Save writes the value of a configuration file, atomically. A JSON file is
// written as a JSON file, which holds no comments. A TOML file keeps its
// comments, and changes only where the value differs (RenderTOML).
func Save(src SchemaSource, rel string, value *Node) error {
	file, err := Resolve(src.ModDir, rel)
	if err != nil {
		return &Error{CodePath, err}
	}
	next, err := value.Value()
	if err != nil {
		return &Error{CodeValue, err}
	}
	text, err := readText(file)
	if err != nil {
		return err
	}
	format := FormatOf(rel)
	var out []byte
	switch format {
	case FormatTOML:
		old, perr := Parse(format, []byte(text))
		if perr != nil {
			return &Error{CodeParse, perr}
		}
		if hasNull(value) {
			return &Error{CodeValue, errors.New("TOML holds no null")}
		}
		rendered, rerr := RenderTOML(text, old, next)
		if rerr != nil {
			return &Error{CodeValue, rerr}
		}
		out = []byte(rendered)
	default:
		if _, perr := Parse(format, []byte(text)); perr != nil {
			return &Error{CodeParse, perr}
		}
		out, err = Marshal(format, next)
		if err != nil {
			return &Error{CodeValue, err}
		}
	}
	if err := fsx.WriteFileAtomic(file, out, 0o644); err != nil {
		return &Error{CodeWrite, err}
	}
	return nil
}
