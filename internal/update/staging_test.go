package update

import (
	"context"
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"runtime"
	"sync/atomic"
	"testing"

	"github.com/liteldev/LeviLauncher/internal/fsx"
)

func TestStageResumeAndRestore(t *testing.T) {
	const payload = "installer bytes"
	for _, mode := range []string{"range", "full-response", "wrong-range", "rejected-range"} {
		t.Run(mode, func(t *testing.T) {
			dir := t.TempDir()
			var requests atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				n := requests.Add(1)
				if n == 1 {
					w.Header().Set("Content-Length", fmt.Sprint(len(payload)))
					fmt.Fprint(w, payload[:5])
					return
				}
				if n == 2 {
					if r.Header.Get("Range") != "bytes=5-" {
						t.Errorf("resume range = %q", r.Header.Get("Range"))
					}
					switch mode {
					case "range", "wrong-range":
						start := 5
						if mode == "wrong-range" {
							start = 4
						}
						w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, len(payload)-1, len(payload)))
						w.WriteHeader(http.StatusPartialContent)
						fmt.Fprint(w, payload[start:])
						return
					case "rejected-range":
						w.WriteHeader(http.StatusRequestedRangeNotSatisfiable)
						return
					}
				} else if r.Header.Get("Range") != "" {
					t.Error("expected clean restart")
				}
				fmt.Fprint(w, payload)
			}))
			defer srv.Close()
			name := "LeviLauncher.zip"
			if runtime.GOOS == "darwin" {
				name = "LeviLauncher-macos-" + runtime.GOARCH + "-installer.dmg"
			}
			stage, ok := stageFor(githubRelease{TagName: "v2.0.0", Body: "release notes", Assets: []githubReleaseAsset{{ID: 1, Name: name, Size: int64(len(payload)), Digest: fmt.Sprintf("sha256:%x", sha256.Sum256([]byte(payload))), BrowserDownloadURL: srv.URL}}})
			if !ok {
				t.Fatal("no asset")
			}
			download := func() error { return stage.download(context.Background(), dir, []string{srv.URL}) }
			if download() == nil {
				t.Fatal("truncated transfer succeeded")
			}
			if _, ok := readStage(dir, "v1.0.0", false); ok {
				t.Fatal("incomplete marked ready")
			}
			partial := fsx.PartialPath(stage.path(dir))
			if got, err := os.ReadFile(partial); err != nil || string(got) != payload[:5] {
				t.Fatalf("lost partial %q %v", got, err)
			}
			err := download()
			if mode == "wrong-range" {
				if err == nil {
					t.Fatal("accepted invalid range")
				}
				if got, _ := os.ReadFile(partial); string(got) != payload[:5] {
					t.Fatal("altered partial")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			cached, ok := readStage(dir, "1.0.0", false)
			if !ok || !cached.Release.Ready || cached.Release.Body != "release notes" {
				t.Fatal("failed offline restore")
			}
			if _, ok := readStage(dir, "2.0.0", false); ok {
				t.Fatal("restored installed version")
			}
			before := requests.Load()
			if err := download(); err != nil || requests.Load() != before {
				t.Fatalf("redownloaded ready installer: %v", err)
			}
			other := stage
			other.Asset.ID++
			if stage.path(dir) == other.path(dir) {
				t.Fatal("replaced asset reused partial")
			}
			if err := os.WriteFile(stage.path(dir), make([]byte, len(payload)), 0600); err != nil {
				t.Fatal(err)
			}
			if _, ok := readStage(dir, "1.0.0", false); ok {
				t.Fatal("accepted corrupt installer")
			}
		})
	}
}
