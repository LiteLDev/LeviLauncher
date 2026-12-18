package modindex

import (
	"context"
	"errors"
	"hash/crc32"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func catalogueServer(t *testing.T, delay time.Duration) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var hits atomic.Int32
	docs := map[string]string{
		"/github.com/MarmieQi/LHolo/index.json":              fixtureHolo,
		"/github.com/LiteLDev/LegacyMoney/index.json":        fixtureMoney,
		"/github.com/LiteLDev/LegacyScriptEngine/index.json": fixtureLSE,
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if delay > 0 {
			time.Sleep(delay)
		}
		if r.URL.Path == "/index.json" {
			w.Write([]byte(`{"mods":[
				{"id":"github.com/MarmieQi/LHolo","description":"Schematic mod, as the index cuts it…","side":["client"],"platform":["win-x64"]},
				{"id":"github.com/LiteLDev/LegacyMoney","side":["server","client"],"platform":["win-x64"]},
				{"id":"github.com/ShrBox/BackupHelper","side":["server"],"platform":["win-x64"]},
				{"id":"github.com/Some/AndroidOnly","side":["client"],"platform":["android-arm64"]},
				{"id":"github.com/LiteLDev/LegacyScriptEngine","side":["server","client"],"platform":["win-x64"]},
				{"id":"github.com/Broken/Detail","side":["client"],"platform":["win-x64"]}]}`))
			return
		}
		if d, ok := docs[r.URL.Path]; ok {
			w.Write([]byte(d))
			return
		}
		if strings.Contains(r.URL.Path, "Broken") {
			http.Error(w, "boom", http.StatusInternalServerError)
			return
		}
		http.NotFound(w, r)
	}))
	t.Cleanup(srv.Close)
	return srv, &hits
}

func TestFetchDetails(t *testing.T) {
	srv, hits := catalogueServer(t, 0)
	c := &Client{BaseURL: srv.URL + "/", HTTP: srv.Client(), Workers: 2, Timeout: 5 * time.Second}
	details, err := c.FetchDetails(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(details) != 3 {
		t.Fatalf("details = %d, want 3 (server-only and Android-only skipped, broken ignored)", len(details))
	}
	if n := hits.Load(); n != 5 {
		t.Fatalf("requests = %d, want index + 4 details", n)
	}
	var order []string
	for _, d := range details {
		order = append(order, d.ID)
	}
	if want := []string{"github.com/MarmieQi/LHolo", "github.com/LiteLDev/LegacyMoney", "github.com/LiteLDev/LegacyScriptEngine"}; !reflect.DeepEqual(order, want) {
		t.Fatalf("details in %v, want the index's order", order)
	}
	idx := Build(details)
	holo, ok := idx.Find("MarmieQi/LHolo")
	if !ok {
		t.Fatal("LHolo missing")
	}
	// The search reads the index's description (what the site and the
	// window search); the detail's whole one is kept for `mod show`.
	if holo.Description != "Schematic mod, as the index cuts it…" || holo.FullDescription != "Schematic mod" {
		t.Fatalf("LHolo description = %q / %q", holo.Description, holo.FullDescription)
	}
	if money, _ := idx.Find("LiteLDev/LegacyMoney"); money == nil || money.Description != "Economy for servers and clients" {
		t.Fatalf("without an index description, the detail's is used: %+v", money)
	}
	if _, err := c.FetchDetail(context.Background(), "github.com/no/such"); !errors.Is(err, ErrPackageNotFound) {
		t.Fatalf("FetchDetail(missing) = %v", err)
	}
	if _, err := c.FetchDetail(context.Background(), "github.com/Broken/Detail"); !errors.Is(err, ErrIndexUnavailable) {
		t.Fatalf("FetchDetail(broken) = %v", err)
	}
}

func TestFetchDetailsTimeout(t *testing.T) {
	srv, _ := catalogueServer(t, 300*time.Millisecond)
	c := &Client{BaseURL: srv.URL, HTTP: srv.Client(), Workers: 1, Timeout: 500 * time.Millisecond}
	if _, err := c.FetchDetails(context.Background(), nil); !errors.Is(err, ErrIndexTimeout) {
		t.Fatalf("err = %v, want ErrIndexTimeout", err)
	}
	if !strings.HasPrefix(ErrIndexTimeout.Error(), "ERR_PKG_INDEX_TIMEOUT") {
		t.Fatal("the timeout error must carry its code")
	}
}

func TestSourceCaches(t *testing.T) {
	srv, hits := catalogueServer(t, 0)
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	src := &Source{
		Client: &Client{BaseURL: srv.URL, HTTP: srv.Client(), Timeout: 5 * time.Second},
		Cache:  &Cache{Path: filepath.Join(t.TempDir(), "cache", "mod.json")},
		MaxAge: 30 * time.Minute,
		Now:    func() time.Time { return now },
	}
	idx, at, stale, err := src.Load(context.Background(), false)
	if err != nil || stale || !at.Equal(now) || len(idx.Packages) != 3 {
		t.Fatalf("first load = %d packages, %v, %v, %v", len(idx.Packages), at, stale, err)
	}
	first := hits.Load()
	now = now.Add(10 * time.Minute)
	if _, _, _, err := src.Load(context.Background(), false); err != nil || hits.Load() != first {
		t.Fatalf("a fresh cache must not fetch (hits %d -> %d, %v)", first, hits.Load(), err)
	}
	if _, _, _, err := src.Load(context.Background(), true); err != nil || hits.Load() == first {
		t.Fatal("refresh must fetch")
	}
	// Offline: the stale copy is used and reported.
	srv.Close()
	now = now.Add(time.Hour)
	idx, _, stale, err = src.Load(context.Background(), false)
	if idx == nil || !stale || err == nil {
		t.Fatalf("offline load = %v, stale %v, err %v", idx, stale, err)
	}
	if d, _, _ := src.Cache.Load(); len(d) != 3 || d[0].Readmes != nil {
		t.Fatal("the cache keeps the details without READMEs")
	}
}

func TestSourceRevalidatesWithETagAndLastModified(t *testing.T) {
	index := `{"mods": [{"id": "github.com/MarmieQi/LHolo", "side": ["client"], "platform": ["win-x64"]},
  {"id": "github.com/LiteLDev/LegacyMoney", "side": ["client"], "platform": ["win-x64"]}]}`
	docs := map[string]string{"/index.json": index,
		"/github.com/MarmieQi/LHolo/index.json":       fixtureHolo,
		"/github.com/LiteLDev/LegacyMoney/index.json": fixtureMoney}
	var mu sync.Mutex
	full, conditional := 0, 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		path := r.URL.Path
		body, ok := docs[path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		etag := `"` + strconv.FormatUint(uint64(crc32.ChecksumIEEE([]byte(body))), 16) + `"`
		// The index answers with Last-Modified, the details with an ETag.
		if path == "/index.json" {
			w.Header().Set("Last-Modified", "Wed, 01 Jan 2026 00:00:00 GMT")
			if r.Header.Get("If-Modified-Since") != "" {
				conditional++
				w.WriteHeader(http.StatusNotModified)
				return
			}
		} else {
			w.Header().Set("ETag", etag)
			if r.Header.Get("If-None-Match") == etag {
				conditional++
				w.WriteHeader(http.StatusNotModified)
				return
			}
		}
		full++
		_, _ = io.WriteString(w, body)
	}))
	defer srv.Close()
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	src := &Source{
		Client: &Client{BaseURL: srv.URL, HTTP: srv.Client(), Timeout: 5 * time.Second},
		Cache:  &Cache{Path: filepath.Join(t.TempDir(), "mod.json")},
		Now:    func() time.Time { return now },
	}
	idx, _, _, err := src.Load(context.Background(), false)
	if err != nil || len(idx.Packages) != 2 || full != 3 {
		t.Fatalf("first load: %v, full %d", err, full)
	}
	// Fresh for DefaultMaxAge (10 minutes): no request.
	now = now.Add(9 * time.Minute)
	if _, _, _, err := src.Load(context.Background(), false); err != nil || full != 3 || conditional != 0 {
		t.Fatalf("fresh: full %d conditional %d %v", full, conditional, err)
	}
	// Then revalidated: everything answers 304, nothing is downloaded.
	now = now.Add(2 * time.Minute)
	idx, at, stale, err := src.Load(context.Background(), false)
	if err != nil || stale || !at.Equal(now) || len(idx.Packages) != 2 || full != 3 || conditional != 3 {
		t.Fatalf("revalidated: %d packages, stale %v, full %d conditional %d, %v", len(idx.Packages), stale, full, conditional, err)
	}
	// A changed detail is downloaded again; the others are not.
	mu.Lock()
	docs["/github.com/MarmieQi/LHolo/index.json"] = strings.Replace(fixtureHolo, `"stars": 30`, `"stars": 31`, 1)
	mu.Unlock()
	idx, _, _, err = src.Load(context.Background(), true)
	holo, _ := idx.Find("MarmieQi/LHolo")
	if err != nil || full != 4 || conditional != 5 || holo == nil || holo.Stars != 31 {
		t.Fatalf("changed detail: full %d conditional %d holo %+v %v", full, conditional, holo, err)
	}
	// Offline: the stale copy, however old.
	srv.Close()
	now = now.Add(24 * time.Hour)
	if idx, _, stale, err := src.Load(context.Background(), false); idx == nil || !stale || err == nil || len(idx.Packages) != 2 {
		t.Fatalf("offline: %v stale %v %v", idx, stale, err)
	}
}
