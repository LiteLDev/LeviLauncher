package pkgmgr

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/liteldev/LeviLauncher/internal/curseforge"
)

// GameVersionFor is the game version of an instance (an absolute workspace
// directory), which selects the files of CurseForge packages made for it;
// mcservice sets it.
var GameVersionFor func(workDir string) string

// curseForgeAPIKey is LeviLauncher's CurseForge API key; replaced in tests.
var curseForgeAPIKey = curseforge.APIKey

// curseForgeTimeout bounds one request to the CurseForge API.
const curseForgeTimeout = 30 * time.Second

// readCurseForge is the engine's reader of the CurseForge API, or nil
// without an API key (the engine then says it cannot read CurseForge).
func readCurseForge() func(ctx context.Context, url string) ([]byte, error) {
	key := curseForgeAPIKey()
	if key == "" {
		return nil
	}
	return func(ctx context.Context, url string) ([]byte, error) {
		ctx, cancel := context.WithTimeout(ctx, curseForgeTimeout)
		defer cancel()
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("x-api-key", key)
		req.Header.Set("Accept", "application/json")
		resp, err := engineHTTPClient.Do(req)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
		if err != nil {
			return nil, err
		}
		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
		}
		return body, nil
	}
}
