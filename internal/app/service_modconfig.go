package app

import (
	"context"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/liteldev/LeviLauncher/internal/apppath"
	"github.com/liteldev/LeviLauncher/internal/httpx"
	"github.com/liteldev/LeviLauncher/internal/modconfig"
	"github.com/liteldev/LeviLauncher/internal/mods"
)

// ModConfigFiles is the list of the configuration files of a mod.
type ModConfigFiles struct {
	Code  string   `json:"code"`
	Files []string `json:"files"`
}

// ModConfigRead is a configuration file as the editor shows it.
type ModConfigRead struct {
	Code   string                `json:"code"`
	Detail string                `json:"detail"`
	Result *modconfig.ReadResult `json:"result"`
}

// ModConfigCheck is the result of a change of a value.
type ModConfigCheck struct {
	Code   string                 `json:"code"`
	Detail string                 `json:"detail"`
	Result *modconfig.CheckResult `json:"result"`
}

// modConfigSource finds the mod directory and the way to get its schemas.
func modConfigSource(instance, folder string) (modconfig.SchemaSource, bool) {
	dir, ok := mods.ModDir(instance, folder)
	if !ok {
		return modconfig.SchemaSource{}, false
	}
	return modconfig.SchemaSource{
		ModDir:   dir,
		Fetch:    modconfig.FetchHTTPS(getSchema),
		CacheDir: apppath.SchemasDir(),
	}, true
}

// getSchema gets an https URL, following redirects that stay on https, with
// the timeout of a request that the editor waits for.
func getSchema(target string) (io.ReadCloser, int, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		cancel()
		return nil, 0, err
	}
	client := &http.Client{
		Transport: httpx.DefaultClient().Transport,
		CheckRedirect: func(r *http.Request, via []*http.Request) error {
			if r.URL.Scheme != "https" {
				return errors.New("a redirect to a URL that is not https")
			}
			if len(via) >= 5 {
				return errors.New("too many redirects")
			}
			return nil
		},
	}
	httpx.ApplyDefaultHeaders(req)
	resp, err := client.Do(req)
	if err != nil {
		cancel()
		return nil, 0, err
	}
	return &cancelBody{ReadCloser: resp.Body, cancel: cancel}, resp.StatusCode, nil
}

type cancelBody struct {
	io.ReadCloser
	cancel context.CancelFunc
}

func (b *cancelBody) Close() error {
	defer b.cancel()
	return b.ReadCloser.Close()
}

func modConfigCode(err error) (string, string) {
	var e *modconfig.Error
	if errors.As(err, &e) {
		detail := ""
		if e.Err != nil {
			detail = e.Err.Error()
		}
		return e.Code, detail
	}
	return modconfig.CodeRead, err.Error()
}

// GetModConfigFiles lists the configuration files of a mod: the .json and
// .toml files below its config/ directory and its config.json and
// config.toml.
func (s *ModsService) GetModConfigFiles(instance string, folder string) ModConfigFiles {
	src, ok := modConfigSource(instance, folder)
	if !ok {
		return ModConfigFiles{Code: modconfig.CodePath, Files: []string{}}
	}
	files := modconfig.Files(src.ModDir)
	if files == nil {
		files = []string{}
	}
	return ModConfigFiles{Files: files}
}

// ReadModConfig reads a configuration file of a mod with its schema.
func (s *ModsService) ReadModConfig(instance string, folder string, file string) ModConfigRead {
	src, ok := modConfigSource(instance, folder)
	if !ok {
		return ModConfigRead{Code: modconfig.CodePath}
	}
	res, err := modconfig.Read(src, file)
	if err != nil {
		code, detail := modConfigCode(err)
		return ModConfigRead{Code: code, Detail: detail}
	}
	return ModConfigRead{Result: res}
}

// CheckModConfig judges a change of the value of a configuration file: it is
// not taken when it adds an error of the schema at its location or below it.
// location is the JSON Pointer of the value that changed.
func (s *ModsService) CheckModConfig(instance string, folder string, file string, before *modconfig.Node, after *modconfig.Node, location string) ModConfigCheck {
	src, ok := modConfigSource(instance, folder)
	if !ok || before == nil || after == nil {
		return ModConfigCheck{Code: modconfig.CodePath}
	}
	res, err := modconfig.Check(src, file, before, after, location)
	if err != nil {
		code, detail := modConfigCode(err)
		return ModConfigCheck{Code: code, Detail: detail}
	}
	return ModConfigCheck{Result: res}
}

// SaveModConfig writes a configuration file of a mod.
func (s *ModsService) SaveModConfig(instance string, folder string, file string, value *modconfig.Node) string {
	src, ok := modConfigSource(instance, folder)
	if !ok || value == nil {
		return modconfig.CodePath
	}
	if err := modconfig.Save(src, file, value); err != nil {
		code, _ := modConfigCode(err)
		return code
	}
	return ""
}
