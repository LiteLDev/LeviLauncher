package resourcemeta

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"sync"
	"testing"
	"time"

	lip "github.com/LiteLDev/lip/sdk/go"
	lipcatalog "github.com/LiteLDev/lip/sdk/go/catalog"
	cftypes "github.com/liteldev/LeviLauncher/internal/curseforge/client/types"
)

type fakeMarkets struct {
	mu      sync.Mutex
	catalog map[string]*lipcatalog.Detail
	curse   map[int64]cftypes.ModData
	offline bool
	// noIndex fails the catalogue index only.
	noIndex   bool
	catalogN  int
	curseN    int
	curseAsks [][]int64
}

func (f *fakeMarkets) fetchers() Fetchers {
	return Fetchers{
		Catalog: func(ctx context.Context, id string) (*lipcatalog.Detail, error) {
			f.mu.Lock()
			defer f.mu.Unlock()
			f.catalogN++
			if f.offline {
				return nil, &lip.Error{Code: lip.CodeIndexUnavailable, Message: "offline"}
			}
			if d, ok := f.catalog[id]; ok {
				return d, nil
			}
			return nil, &lip.Error{Code: lip.CodeNotFound, Message: "not found"}
		},
		CatalogStats: func(ctx context.Context) (map[string]lipcatalog.Stats, error) {
			if f.offline || f.noIndex {
				return nil, &lip.Error{Code: lip.CodeIndexUnavailable, Message: "offline"}
			}
			dl := int64(3456)
			return map[string]lipcatalog.Stats{
				"github.com/Owner/Mod": {Downloads: &dl, Percentile: 0.25, Heat: 789},
			}, nil
		},
		CurseForge: func(ctx context.Context, ids []int64) ([]cftypes.ModData, error) {
			f.mu.Lock()
			defer f.mu.Unlock()
			f.curseN++
			f.curseAsks = append(f.curseAsks, append([]int64(nil), ids...))
			if f.offline {
				return nil, errors.New("offline")
			}
			var out []cftypes.ModData
			for _, id := range ids {
				if m, ok := f.curse[id]; ok {
					out = append(out, m)
				}
			}
			return out, nil
		},
	}
}

func newMarkets() *fakeMarkets {
	mit := "MIT"
	return &fakeMarkets{
		catalog: map[string]*lipcatalog.Detail{
			"github.com/Owner/Mod": {
				ID: "github.com/Owner/Mod", Name: "Mod", Description: "A mod.", Owner: "Owner",
				Repository: "https://github.com/Owner/Mod",
				Stars:      12, Updated: "2026-01-02", Tags: []string{"utility"}, License: &mit,
			},
		},
		curse: map[int64]cftypes.ModData{
			42: {
				ID: 42, Name: "Addon", Summary: "An addon.", DownloadCount: 1000, ClassID: 6,
				Authors:    []cftypes.Authors{{Name: "Maker", URL: "https://www.curseforge.com/members/maker"}},
				Logo:       cftypes.Logo{ThumbnailURL: "https://media.forgecdn.net/thumb.png"},
				Links:      cftypes.Links{WebsiteURL: "https://www.curseforge.com/minecraft-bedrock/addons/addon"},
				Categories: []cftypes.Categories{{ID: 6, Name: "Addons"}, {ID: 7, Name: "Magic"}},
			},
		},
	}
}

func TestGetDescribesCatalogueAndCurseForgePackages(t *testing.T) {
	f := newMarkets()
	s := &Service{Path: filepath.Join(t.TempDir(), "meta.json"), Fetch: f.fetchers()}
	got := s.Get(context.Background(), []string{
		"curseforge.com/42", "github.com/Owner/Mod#client", "example.com/local/pkg", "github.com/Owner/Missing",
	}, false)
	if len(got) != 2 {
		t.Fatalf("got %+v", got)
	}
	cf, mod := got[0], got[1]
	if cf.ID != "curseforge.com/42" || cf.Source != SourceCurseForge || cf.Name != "Addon" ||
		cf.Logo != "https://media.forgecdn.net/thumb.png" || cf.Author != "Maker" || cf.Downloads != 1000 ||
		!reflect.DeepEqual(cf.Tags, []string{"Magic"}) || cf.ProjectURL == "" {
		t.Fatalf("curseforge: %+v", cf)
	}
	if mod.ID != "github.com/Owner/Mod#client" || mod.Source != SourceCatalog || mod.Summary != "A mod." ||
		mod.AuthorURL != "https://github.com/Owner" || mod.Stars != 12 || mod.Downloads != 3456 || mod.Heat != 789 ||
		mod.IssuesURL != "https://github.com/Owner/Mod/issues" {
		t.Fatalf("catalog: %+v", mod)
	}
	// One request asked CurseForge for its projects.
	if f.curseN != 1 || !reflect.DeepEqual(f.curseAsks[0], []int64{42}) {
		t.Fatalf("curseforge asked %v", f.curseAsks)
	}
	// The package that is not a market's was not fetched.
	if f.catalogN != 2 {
		t.Fatalf("catalogue fetched %d times", f.catalogN)
	}
}

func TestGetUsesTheCacheWhileFreshAndRefreshes(t *testing.T) {
	f := newMarkets()
	now := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	path := filepath.Join(t.TempDir(), "meta.json")
	newService := func() *Service {
		return &Service{Path: path, Fetch: f.fetchers(), MaxAge: time.Hour, Now: func() time.Time { return now }}
	}
	ids := []string{"github.com/Owner/Mod", "github.com/Owner/Missing", "curseforge.com/42"}
	if got := newService().Get(context.Background(), ids, false); len(got) != 2 {
		t.Fatalf("got %+v", got)
	}
	// Another process reads the cache file, missing packages included.
	if got := newService().Get(context.Background(), ids, false); len(got) != 2 || got[0].Name != "Mod" {
		t.Fatalf("got %+v", got)
	}
	if f.catalogN != 2 || f.curseN != 1 {
		t.Fatalf("fetched again from a fresh cache: catalogue %d, curseforge %d", f.catalogN, f.curseN)
	}
	// refresh fetches again.
	newService().Get(context.Background(), ids, true)
	if f.catalogN != 4 || f.curseN != 2 {
		t.Fatalf("refresh: catalogue %d, curseforge %d", f.catalogN, f.curseN)
	}
	// Out of date, it fetches again.
	now = now.Add(2 * time.Hour)
	f.catalog["github.com/Owner/Mod"] = &lipcatalog.Detail{ID: "github.com/Owner/Mod", Name: "Mod 2"}
	if got := newService().Get(context.Background(), ids[:1], false); len(got) != 1 || got[0].Name != "Mod 2" {
		t.Fatalf("got %+v", got)
	}
}

func TestGetGivesTheCachedDescriptionsOffline(t *testing.T) {
	f := newMarkets()
	now := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	s := &Service{Path: filepath.Join(t.TempDir(), "meta.json"), Fetch: f.fetchers(), MaxAge: time.Hour,
		Now: func() time.Time { return now }}
	ids := []string{"github.com/Owner/Mod", "curseforge.com/42"}
	s.Get(context.Background(), ids, false)
	f.offline = true
	now = now.Add(2 * time.Hour)
	if got := s.Get(context.Background(), ids, true); len(got) != 2 || got[0].Name != "Mod" || got[1].Name != "Addon" {
		t.Fatalf("offline got %+v", got)
	}
	// Without a cache, nothing is given.
	empty := &Service{Path: filepath.Join(t.TempDir(), "meta.json"), Fetch: f.fetchers()}
	if got := empty.Get(context.Background(), ids, false); len(got) != 0 {
		t.Fatalf("got %+v", got)
	}
}

func TestKeyOf(t *testing.T) {
	cases := map[string]string{
		"curseforge.com/12":        "curseforge:12",
		"CurseForge.com/12#client": "curseforge:12",
		"github.com/A/B#client":    "catalog:github.com/A/B",
		"github.com/A/B/":          "catalog:github.com/A/B",
		"github.com/A":             "",
		"github.com/A/B/C":         "",
		"gitlab.com/A/B":           "",
		"curseforge.com/0":         "",
		"/abs/local/path/lip.toml": "",
	}
	for in, want := range cases {
		k, ok := keyOf(in)
		got := ""
		if ok {
			got = k.source + ":" + k.id
		}
		if got != want {
			t.Errorf("keyOf(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestGetKeepsTheCatalogueCountsWhenTheIndexFails(t *testing.T) {
	f := newMarkets()
	path := filepath.Join(t.TempDir(), "meta.json")
	s := &Service{Path: path, Fetch: f.fetchers()}
	ids := []string{"github.com/Owner/Mod"}
	if got := s.Get(context.Background(), ids, false); len(got) != 1 || got[0].Downloads != 3456 || got[0].Heat != 789 {
		t.Fatalf("got %+v", got)
	}
	// The details load but the index does not: the counts are kept.
	f.noIndex = true
	f.catalog["github.com/Owner/Mod"] = &lipcatalog.Detail{ID: "github.com/Owner/Mod", Name: "Mod 2"}
	got := s.Get(context.Background(), ids, true)
	if len(got) != 1 || got[0].Name != "Mod 2" || got[0].Downloads != 3456 || got[0].Heat != 789 {
		t.Fatalf("got %+v", got)
	}
}
