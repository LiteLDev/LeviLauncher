package app

import (
	"context"
	"strings"

	lip "github.com/LiteLDev/lip/sdk/go"
	"github.com/LiteLDev/lip/sdk/go/modconfig"
	"github.com/liteldev/LeviLauncher/internal/liphost"
	"github.com/liteldev/LeviLauncher/internal/mods"
)

// ModConfigFiles is the list of the configuration files of a mod.
type ModConfigFiles struct {
	Code  string   `json:"code"`
	Files []string `json:"files"`
}

// ModConfigNode mirrors modconfig.Node with pointer children for Wails JSON
// compatibility with the frontend ModConfigModal.
type ModConfigNode struct {
	Type     string           `json:"type"`
	Text     string           `json:"text,omitempty"`
	Bool     bool             `json:"bool,omitempty"`
	Keys     []string         `json:"keys,omitempty"`
	Children []*ModConfigNode `json:"children,omitempty"`
}

// ModConfigIssue is one schema validation error at a location.
type ModConfigIssue struct {
	Key     string `json:"key"`
	Message string `json:"message"`
}

// ModConfigReport holds schema titles, descriptions and errors keyed by JSON Pointer.
type ModConfigReport struct {
	Titles       map[string]string           `json:"titles"`
	Descriptions map[string]string           `json:"descriptions"`
	Errors       map[string][]ModConfigIssue `json:"errors"`
}

func toModConfigReport(r *modconfig.Report) *ModConfigReport {
	if r == nil {
		return nil
	}
	out := &ModConfigReport{
		Titles:       r.Titles,
		Descriptions: r.Descriptions,
		Errors:       make(map[string][]ModConfigIssue, len(r.Errors)),
	}
	if out.Titles == nil {
		out.Titles = map[string]string{}
	}
	if out.Descriptions == nil {
		out.Descriptions = map[string]string{}
	}
	for ptr, issues := range r.Errors {
		mapped := make([]ModConfigIssue, len(issues))
		for i, iss := range issues {
			mapped[i] = ModConfigIssue{Key: iss.Key, Message: iss.Message}
		}
		out.Errors[ptr] = mapped
	}
	return out
}

// ModConfigReadResult is a configuration file as the editor shows it.
type ModConfigReadResult struct {
	Format       string           `json:"format"`
	Value        *ModConfigNode   `json:"value"`
	SchemaRef    string           `json:"schemaRef"`
	SchemaMember bool             `json:"schemaMember"`
	SchemaError  string           `json:"schemaError"`
	Report       *ModConfigReport `json:"report"`
}

// ModConfigCheckResult is the result of a change.
type ModConfigCheckResult struct {
	Reason string           `json:"reason"`
	Null   bool             `json:"null"`
	Report *ModConfigReport `json:"report"`
}

// ModConfigRead is a configuration file as the editor shows it.
type ModConfigRead struct {
	Code   string               `json:"code"`
	Detail string               `json:"detail"`
	Result *ModConfigReadResult `json:"result"`
}

// ModConfigCheck is the result of a change of a value.
type ModConfigCheck struct {
	Code   string                `json:"code"`
	Detail string                `json:"detail"`
	Result *ModConfigCheckResult `json:"result"`
}

func toModConfigNode(n modconfig.Node) *ModConfigNode {
	out := &ModConfigNode{
		Type: n.Type,
		Text: n.Text,
		Bool: n.Bool,
		Keys: n.Keys,
	}
	if len(n.Children) > 0 {
		out.Children = make([]*ModConfigNode, len(n.Children))
		for i, c := range n.Children {
			out.Children[i] = toModConfigNode(c)
		}
	}
	return out
}

func fromModConfigNode(n *ModConfigNode) modconfig.Node {
	if n == nil {
		return modconfig.Node{Type: "null"}
	}
	out := modconfig.Node{
		Type: n.Type,
		Text: n.Text,
		Bool: n.Bool,
		Keys: n.Keys,
	}
	if len(n.Children) > 0 {
		out.Children = make([]modconfig.Node, len(n.Children))
		for i, c := range n.Children {
			out.Children[i] = fromModConfigNode(c)
		}
	}
	return out
}

func hasSchemaMember(n modconfig.Node) bool {
	if n.Type != "object" {
		return false
	}
	for i, k := range n.Keys {
		if k == "$schema" && i < len(n.Children) && n.Children[i].Type == "string" && strings.TrimSpace(n.Children[i].Text) != "" {
			return true
		}
	}
	return false
}

// modConfigSource finds the mod directory and the host interfaces for schemas.
func modConfigSource(instance, folder string) (modconfig.SchemaSource, bool) {
	dir, ok := mods.ModDir(instance, folder)
	if !ok {
		return modconfig.SchemaSource{}, false
	}
	return modconfig.SchemaSource{
		ModDirectory: dir,
		Host:         liphost.SchemaHost(),
	}, true
}

func modConfigCode(err error) (string, string) {
	code := lip.CodeOf(err)
	if !strings.HasPrefix(code, "ERR_MODCFG_") {
		code = lip.CodeModcfgRead
	}
	detail := ""
	if err != nil {
		detail = err.Error()
	}
	return code, detail
}

// GetModConfigFiles lists the configuration files of a mod: the .json and
// .toml files below its config/ directory and its config.json and
// config.toml.
func (s *ModsService) GetModConfigFiles(instance string, folder string) ModConfigFiles {
	src, ok := modConfigSource(instance, folder)
	if !ok {
		return ModConfigFiles{Code: lip.CodeModcfgPath, Files: []string{}}
	}
	files := modconfig.Files(src.ModDirectory)
	if files == nil {
		files = []string{}
	}
	return ModConfigFiles{Files: files}
}

// ReadModConfig reads a configuration file of a mod with its schema.
func (s *ModsService) ReadModConfig(instance string, folder string, file string) ModConfigRead {
	src, ok := modConfigSource(instance, folder)
	if !ok {
		return ModConfigRead{Code: lip.CodeModcfgPath}
	}
	res, err := modconfig.Read(context.Background(), src, file)
	if err != nil {
		code, detail := modConfigCode(err)
		return ModConfigRead{Code: code, Detail: detail}
	}
	out := &ModConfigReadResult{
		Format:       res.Format,
		Value:        toModConfigNode(res.Value),
		SchemaMember: hasSchemaMember(res.Value),
		Report:       toModConfigReport(res.Report),
	}
	if res.SchemaRef != nil {
		out.SchemaRef = *res.SchemaRef
	}
	if res.SchemaError != nil {
		out.SchemaError = *res.SchemaError
	}
	return ModConfigRead{Result: out}
}

// CheckModConfig judges a change of the value of a configuration file: it is
// not taken when it adds an error of the schema at its location or below it.
// location is the JSON Pointer of the value that changed.
func (s *ModsService) CheckModConfig(instance string, folder string, file string, before *ModConfigNode, after *ModConfigNode, location string) ModConfigCheck {
	src, ok := modConfigSource(instance, folder)
	if !ok || before == nil || after == nil {
		return ModConfigCheck{Code: lip.CodeModcfgPath}
	}
	res, err := modconfig.Check(context.Background(), src, file, fromModConfigNode(before), fromModConfigNode(after), location)
	if err != nil {
		code, detail := modConfigCode(err)
		return ModConfigCheck{Code: code, Detail: detail}
	}
	reason := ""
	if res.Reason != nil {
		reason = *res.Reason
	}
	return ModConfigCheck{
		Result: &ModConfigCheckResult{
			Reason: reason,
			Null:   strings.Contains(reason, "TOML holds no null"),
			Report: toModConfigReport(res.Report),
		},
	}
}

// SaveModConfig writes a configuration file of a mod.
func (s *ModsService) SaveModConfig(instance string, folder string, file string, value *ModConfigNode) string {
	src, ok := modConfigSource(instance, folder)
	if !ok || value == nil {
		return lip.CodeModcfgPath
	}
	if err := modconfig.Save(context.Background(), src, file, fromModConfigNode(value)); err != nil {
		code, _ := modConfigCode(err)
		return code
	}
	return ""
}
