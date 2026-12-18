// Package modconfig reads, checks and writes the configuration files of an
// installed mod, as lip does (lip-tui(1), "Configuration"): the .json and
// .toml files below the mod's config/ directory and its config.json and
// config.toml, with an optional JSON Schema that describes and checks them.
package modconfig

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/liteldev/LeviLauncher/internal/modconfig/internal/doc"
)

// Node types.
const (
	TypeObject  = "object"
	TypeArray   = "array"
	TypeString  = "string"
	TypeNumber  = "number"
	TypeBoolean = "boolean"
	TypeNull    = "null"
)

// Node is a JSON value as the frontend edits it. It keeps the order of the
// members and the text of numbers, which a JavaScript value would not.
//
//	object   Keys[i] names Children[i]
//	array    Children
//	string   Text
//	number   Text, the JSON text of the number
//	boolean  Bool
type Node struct {
	Type     string   `json:"type"`
	Text     string   `json:"text,omitempty"`
	Bool     bool     `json:"bool,omitempty"`
	Keys     []string `json:"keys,omitempty"`
	Children []*Node  `json:"children,omitempty"`
}

// FromValue converts a doc value to a Node.
func FromValue(v any) *Node {
	switch t := v.(type) {
	case nil:
		return &Node{Type: TypeNull}
	case bool:
		return &Node{Type: TypeBoolean, Bool: t}
	case json.Number:
		return &Node{Type: TypeNumber, Text: string(t)}
	case string:
		return &Node{Type: TypeString, Text: t}
	case []any:
		n := &Node{Type: TypeArray, Children: make([]*Node, len(t))}
		for i, e := range t {
			n.Children[i] = FromValue(e)
		}
		return n
	case *doc.Object:
		n := &Node{Type: TypeObject}
		for _, k := range t.Keys() {
			m, _ := t.Get(k)
			n.Keys = append(n.Keys, k)
			n.Children = append(n.Children, FromValue(m))
		}
		return n
	}
	panic(fmt.Sprintf("modconfig: %T is not a JSON value", v))
}

// Value converts a Node to a doc value. It fails for a malformed node.
func (n *Node) Value() (any, error) {
	if n == nil {
		return nil, fmt.Errorf("missing value")
	}
	switch n.Type {
	case TypeNull:
		return nil, nil
	case TypeBoolean:
		return n.Bool, nil
	case TypeString:
		return n.Text, nil
	case TypeNumber:
		if !validNumber(n.Text) {
			return nil, fmt.Errorf("%q is not a number", n.Text)
		}
		return json.Number(n.Text), nil
	case TypeArray:
		out := make([]any, len(n.Children))
		for i, c := range n.Children {
			v, err := c.Value()
			if err != nil {
				return nil, err
			}
			out[i] = v
		}
		return out, nil
	case TypeObject:
		if len(n.Keys) != len(n.Children) {
			return nil, fmt.Errorf("object keys and members differ")
		}
		o := doc.NewObject()
		for i, k := range n.Keys {
			if o.Has(k) {
				return nil, fmt.Errorf("duplicate key %q", k)
			}
			v, err := n.Children[i].Value()
			if err != nil {
				return nil, err
			}
			o.Set(k, v)
		}
		return o, nil
	}
	return nil, fmt.Errorf("unknown node type %q", n.Type)
}

// validNumber reports whether text is exactly one JSON number.
func validNumber(text string) bool {
	d := json.NewDecoder(strings.NewReader(text))
	d.UseNumber()
	var v any
	if err := d.Decode(&v); err != nil {
		return false
	}
	_, ok := v.(json.Number)
	return ok && int(d.InputOffset()) == len(text)
}
