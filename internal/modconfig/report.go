package modconfig

import (
	"encoding/json"
	"strconv"
	"strings"

	"github.com/liteldev/LeviLauncher/internal/modconfig/internal/doc"
	"github.com/santhosh-tekuri/jsonschema/v6"
	"golang.org/x/text/language"
	"golang.org/x/text/message"
)

// Issue is one error of the validation of a value.
type Issue struct {
	// Key is the keyword and the place in the schema that gave the error.
	Key     string `json:"key"`
	Message string `json:"message"`
}

// Report is what the validation of a value against a schema gives at each
// location, a JSON Pointer ("" is the whole value).
type Report struct {
	Titles       map[string]string  `json:"titles"`
	Descriptions map[string]string  `json:"descriptions"`
	Errors       map[string][]Issue `json:"errors"`
}

// EmptyReport is the report of a value that has no schema.
func EmptyReport() *Report {
	return &Report{
		Titles:       map[string]string{},
		Descriptions: map[string]string{},
		Errors:       map[string][]Issue{},
	}
}

// Evaluate validates a value: the titles, the descriptions and the errors at
// each location.
func (s *Schema) Evaluate(value any) *Report {
	r := EmptyReport()
	plain := toPlain(value)
	if err := s.schema.Validate(plain); err != nil {
		if ve, ok := err.(*jsonschema.ValidationError); ok {
			p := message.NewPrinter(language.English)
			r.collect(ve, p)
		} else {
			r.add("", Issue{Key: "validate", Message: err.Error()})
		}
	}
	r.annotate(s.schema, plain, "", 0, map[annotated]bool{})
	return r
}

// toPlain turns a doc value into the values the validator reads.
func toPlain(v any) any {
	switch t := v.(type) {
	case *doc.Object:
		m := make(map[string]any, t.Len())
		for _, k := range t.Keys() {
			x, _ := t.Get(k)
			m[k] = toPlain(x)
		}
		return m
	case []any:
		out := make([]any, len(t))
		for i, e := range t {
			out[i] = toPlain(e)
		}
		return out
	}
	return v
}

func (r *Report) add(at string, issue Issue) {
	r.Errors[at] = append(r.Errors[at], issue)
}

// collect records the errors that have no cause below them: the groups
// ("does not validate with ...") say nothing more than their causes.
func (r *Report) collect(e *jsonschema.ValidationError, p *message.Printer) {
	if len(e.Causes) > 0 {
		for _, c := range e.Causes {
			r.collect(c, p)
		}
		return
	}
	if e.ErrorKind == nil {
		return
	}
	r.add(Pointer(e.InstanceLocation), Issue{
		Key:     e.SchemaURL + "#/" + strings.Join(e.ErrorKind.KeywordPath(), "/"),
		Message: e.ErrorKind.LocalizedString(p),
	})
}

// Pointer is the JSON Pointer of a path of members and indexes.
func Pointer(tokens []string) string {
	var b strings.Builder
	for _, t := range tokens {
		b.WriteByte('/')
		b.WriteString(escapeToken(t))
	}
	return b.String()
}

func escapeToken(t string) string {
	return strings.ReplaceAll(strings.ReplaceAll(t, "~", "~0"), "/", "~1")
}

// Child is the pointer of a member of the value at a location.
func Child(location, member string) string { return location + "/" + escapeToken(member) }

// Below returns the errors at a location and below it.
func (r *Report) Below(location string) []Issue {
	var out []Issue
	for at, issues := range r.Errors {
		if at == location || strings.HasPrefix(at, location+"/") {
			out = append(out, issues...)
		}
	}
	return out
}

// NewErrorBelow returns the message of an error that this report gives at a
// location or below it, and before did not: why a change there is not taken.
// ok is false when there is none.
func (r *Report) NewErrorBelow(before *Report, location string) (string, bool) {
	for at, issues := range r.Errors {
		if at != location && !strings.HasPrefix(at, location+"/") {
			continue
		}
		for _, issue := range issues {
			found := false
			for _, old := range before.Errors[at] {
				if old.Key == issue.Key {
					found = true
					break
				}
			}
			if !found {
				return issue.Message, true
			}
		}
	}
	return "", false
}

type annotated struct {
	schema *jsonschema.Schema
	at     string
}

const maxAnnotateDepth = 64

// annotate walks the schema along the value and records the title and the
// description that the schema gives to each location.
func (r *Report) annotate(s *jsonschema.Schema, v any, at string, depth int, seen map[annotated]bool) {
	if s == nil || depth > maxAnnotateDepth || seen[annotated{s, at}] {
		return
	}
	seen[annotated{s, at}] = true
	if s.Title != "" {
		if _, ok := r.Titles[at]; !ok {
			r.Titles[at] = s.Title
		}
	}
	if s.Description != "" {
		if _, ok := r.Descriptions[at]; !ok {
			r.Descriptions[at] = s.Description
		}
	}
	same := func(sub *jsonschema.Schema) { r.annotate(sub, v, at, depth+1, seen) }
	same(s.Ref)
	if s.DynamicRef != nil {
		same(s.DynamicRef.Ref)
	}
	same(s.RecursiveRef)
	for _, sub := range s.AllOf {
		same(sub)
	}
	for _, group := range [][]*jsonschema.Schema{s.AnyOf, s.OneOf} {
		for _, sub := range group {
			if sub != nil && sub.Validate(v) == nil {
				same(sub)
			}
		}
	}
	if s.If != nil {
		if s.If.Validate(v) == nil {
			same(s.Then)
		} else {
			same(s.Else)
		}
	}
	switch t := v.(type) {
	case map[string]any:
		for key, member := range t {
			child := Child(at, key)
			matched := false
			if sub, ok := s.Properties[key]; ok {
				matched = true
				r.annotate(sub, member, child, depth+1, seen)
			}
			for re, sub := range s.PatternProperties {
				if re.MatchString(key) {
					matched = true
					r.annotate(sub, member, child, depth+1, seen)
				}
			}
			if !matched {
				if sub, ok := s.AdditionalProperties.(*jsonschema.Schema); ok {
					r.annotate(sub, member, child, depth+1, seen)
				}
			}
		}
	case []any:
		for i, element := range t {
			child := at + "/" + strconv.Itoa(i)
			switch {
			case len(s.PrefixItems) > 0 || s.Items2020 != nil:
				if i < len(s.PrefixItems) {
					r.annotate(s.PrefixItems[i], element, child, depth+1, seen)
				} else {
					r.annotate(s.Items2020, element, child, depth+1, seen)
				}
			default:
				switch items := s.Items.(type) {
				case *jsonschema.Schema:
					r.annotate(items, element, child, depth+1, seen)
				case []*jsonschema.Schema:
					if i < len(items) {
						r.annotate(items[i], element, child, depth+1, seen)
					} else if extra, ok := s.AdditionalItems.(*jsonschema.Schema); ok {
						r.annotate(extra, element, child, depth+1, seen)
					}
				}
			}
		}
	}
}

// MarshalJSON keeps the maps non-null for the frontend.
func (r *Report) MarshalJSON() ([]byte, error) {
	type plain Report
	c := plain(*r)
	if c.Titles == nil {
		c.Titles = map[string]string{}
	}
	if c.Descriptions == nil {
		c.Descriptions = map[string]string{}
	}
	if c.Errors == nil {
		c.Errors = map[string][]Issue{}
	}
	return json.Marshal(c)
}
