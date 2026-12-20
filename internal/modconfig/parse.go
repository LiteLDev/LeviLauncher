package modconfig

import (
	"fmt"

	"github.com/liteldev/LeviLauncher/internal/modconfig/internal/doc"
	"github.com/liteldev/LeviLauncher/internal/utils"
)

// Parse reads a configuration file. A JSON file may hold comments (// to the
// end of the line, and /* to */) and a comma after the last member or
// element; a TOML file is TOML, which holds no null.
func Parse(format string, data []byte) (any, error) {
	switch format {
	case FormatJSON:
		v, err := doc.ParseJSON(utils.JsonCompatBytes(data), "the file")
		if err != nil {
			return nil, fmt.Errorf("The file is not valid JSON: %w", err)
		}
		return v, nil
	case FormatTOML:
		return doc.ParseTOML(data)
	}
	return nil, fmt.Errorf("unknown format %q", format)
}

// Marshal writes a value as a whole file: a JSON file holds no comments.
func Marshal(format string, v any) ([]byte, error) {
	switch format {
	case FormatJSON:
		return doc.MarshalJSONFile(v), nil
	case FormatTOML:
		return doc.MarshalTOML(v)
	}
	return nil, fmt.Errorf("unknown format %q", format)
}
