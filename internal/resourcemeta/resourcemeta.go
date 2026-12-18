// Package resourcemeta describes installed packages as the resource markets
// do (the mod catalogue of levimc.org and CurseForge): their names, logos,
// authors, summaries and statistics. It keeps what it fetched on disk so
// the resource management pages show it at once and offline.
package resourcemeta

import (
	"context"
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	lip "github.com/LiteLDev/lip/sdk/go"
	lipcatalog "github.com/LiteLDev/lip/sdk/go/catalog"
	cftypes "github.com/liteldev/LeviLauncher/internal/curseforge/client/types"
	"github.com/liteldev/LeviLauncher/internal/fsx"
	"github.com/liteldev/LeviLauncher/internal/types"
)

// Sources of a ResourceMeta.
const (
	SourceCatalog    = "catalog"
	SourceCurseForge = "curseforge"
)

// DefaultMaxAge is how long a fetched description is used without
// fetching it again.
const DefaultMaxAge = 24 * time.Hour

// catalogWorkers is how many catalogue details are fetched at once.
const catalogWorkers = 4

var curseForgeID = regexp.MustCompile(`(?i)^curseforge\.com/([1-9][0-9]*)$`)

// Fetchers fetch the descriptions of the markets.
type Fetchers struct {
	// Catalog fetches the catalogue detail of a package id
	// ("github.com/<owner>/<repo>"); a package the catalogue does not have
	// fails with lip.CodeNotFound.
	Catalog func(ctx context.Context, id string) (*lipcatalog.Detail, error)
	// CatalogStats fetches the catalogue index's downloads and heat of
	// every mod, by id; without it (or when it fails) catalogue
	// descriptions have none.
	CatalogStats func(ctx context.Context) (map[string]lipcatalog.Stats, error)
	// CurseForge fetches the CurseForge projects of ids; a project it does
	// not return does not exist.
	CurseForge func(ctx context.Context, ids []int64) ([]cftypes.ModData, error)
}

// Service gives the market descriptions of package ids, from its cache
// file while they are fresh.
type Service struct {
	// Path is the cache file.
	Path   string
	Fetch  Fetchers
	MaxAge time.Duration
	Now    func() time.Time

	mu sync.Mutex
}

// entry is a cached description: Meta, or Missing when the market does not
// have the package.
type entry struct {
	Meta      *types.ResourceMeta `json:"meta,omitempty"`
	Missing   bool                `json:"missing,omitempty"`
	FetchedAt time.Time           `json:"fetchedAt"`
}

type cacheDoc struct {
	Version int               `json:"version"`
	Entries map[string]*entry `json:"entries"`
}

const cacheVersion = 2

// key is a market and the id of a package there.
type key struct {
	source string
	// id is the id to fetch: the catalogue id, or the CurseForge project.
	id string
	// cacheKey is the case-insensitive cache key.
	cacheKey string
}

// keyOf is the market key of a package id, or false for a package no
// market describes. Variants ("#client") are left out.
func keyOf(identifier string) (key, bool) {
	id := strings.TrimSpace(identifier)
	if i := strings.IndexByte(id, '#'); i >= 0 {
		id = id[:i]
	}
	id = strings.TrimSuffix(id, "/")
	if m := curseForgeID.FindStringSubmatch(id); m != nil {
		return key{source: SourceCurseForge, id: m[1], cacheKey: "curseforge.com/" + m[1]}, true
	}
	lower := strings.ToLower(id)
	if !strings.HasPrefix(lower, "github.com/") || strings.Count(id, "/") != 2 ||
		strings.HasSuffix(id, "/") || strings.Contains(id, "//") {
		return key{}, false
	}
	return key{source: SourceCatalog, id: id, cacheKey: lower}, true
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func (s *Service) maxAge() time.Duration {
	if s.MaxAge > 0 {
		return s.MaxAge
	}
	return DefaultMaxAge
}

func (s *Service) load() map[string]*entry {
	entries := map[string]*entry{}
	if s.Path == "" {
		return entries
	}
	b, err := os.ReadFile(s.Path)
	if err != nil {
		return entries
	}
	var doc cacheDoc
	if json.Unmarshal(b, &doc) != nil || doc.Version != cacheVersion {
		return entries
	}
	for k, e := range doc.Entries {
		if e != nil && (e.Meta != nil || e.Missing) {
			entries[k] = e
		}
	}
	return entries
}

func (s *Service) save(entries map[string]*entry) {
	if s.Path == "" {
		return
	}
	b, err := json.Marshal(cacheDoc{Version: cacheVersion, Entries: entries})
	if err != nil {
		return
	}
	if os.MkdirAll(filepath.Dir(s.Path), 0o755) != nil {
		return
	}
	_ = fsx.WriteFileAtomic(s.Path, b, 0o644)
}

// Get gives the market descriptions of the package ids the markets have,
// in the order of ids, each with ID set to the id as given. Descriptions
// older than MaxAge, or all of them with refresh, are fetched again; when
// fetching fails the cached ones are given.
func (s *Service) Get(ctx context.Context, ids []string, refresh bool) []types.ResourceMeta {
	s.mu.Lock()
	defer s.mu.Unlock()

	entries := s.load()
	now := s.now()
	keys := make([]key, len(ids))
	known := make([]bool, len(ids))
	stale := map[string]key{}
	for i, identifier := range ids {
		k, ok := keyOf(identifier)
		if !ok {
			continue
		}
		keys[i], known[i] = k, true
		e := entries[k.cacheKey]
		fresh := e != nil && now.Sub(e.FetchedAt) < s.maxAge() && !e.FetchedAt.After(now.Add(time.Minute))
		if refresh || !fresh {
			stale[k.cacheKey] = k
		}
	}

	if len(stale) > 0 {
		fetched := s.fetch(ctx, stale, entries, now)
		if len(fetched) > 0 {
			for k, e := range fetched {
				entries[k] = e
			}
			s.save(entries)
		}
	}

	out := []types.ResourceMeta{}
	for i, identifier := range ids {
		if !known[i] {
			continue
		}
		e := entries[keys[i].cacheKey]
		if e == nil || e.Meta == nil {
			continue
		}
		meta := *e.Meta
		meta.ID = identifier
		meta.Tags = append([]string(nil), e.Meta.Tags...)
		out = append(out, meta)
	}
	return out
}

// fetch fetches the descriptions of keys (by cache key); a key whose
// fetch failed is left out. When the catalogue index cannot be read, the
// catalogue's downloads and heat are kept from previous.
func (s *Service) fetch(ctx context.Context, keys map[string]key, previous map[string]*entry, now time.Time) map[string]*entry {
	out := map[string]*entry{}
	var mu sync.Mutex
	var catalog []key
	var curse []int64
	curseKeys := map[int64]string{}
	for cacheKey, k := range keys {
		switch k.source {
		case SourceCatalog:
			catalog = append(catalog, k)
		case SourceCurseForge:
			n, err := strconv.ParseInt(k.id, 10, 64)
			if err == nil {
				curse = append(curse, n)
				curseKeys[n] = cacheKey
			}
		}
	}

	var wg sync.WaitGroup
	// finishCatalog describes the catalogue details once every fetch is done.
	finishCatalog := func() {}
	if len(catalog) > 0 && s.Fetch.Catalog != nil {
		// The index's statistics by lower-case id, as cache keys are, read
		// alongside the details; nil when the index cannot be read.
		var stats map[string]lipcatalog.Stats
		statsDone := make(chan struct{})
		go func() {
			defer close(statsDone)
			if s.Fetch.CatalogStats == nil {
				return
			}
			all, err := s.Fetch.CatalogStats(ctx)
			if err != nil {
				return
			}
			stats = map[string]lipcatalog.Stats{}
			for id, st := range all {
				if _, seen := stats[strings.ToLower(id)]; !seen {
					stats[strings.ToLower(id)] = st
				}
			}
		}()
		details := map[string]*lipcatalog.Detail{}
		finishCatalog = func() {
			<-statsDone
			for cacheKey, d := range details {
				st, ok := stats[cacheKey]
				meta := fromCatalog(d, st, now)
				if !ok && stats == nil {
					if old := previous[cacheKey]; old != nil && old.Meta != nil {
						meta.Downloads, meta.Heat = old.Meta.Downloads, old.Meta.Heat
					}
				}
				out[cacheKey] = &entry{Meta: &meta, FetchedAt: now}
			}
		}
		jobs := make(chan key)
		workers := min(catalogWorkers, len(catalog))
		for range workers {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for k := range jobs {
					d, err := s.Fetch.Catalog(ctx, k.id)
					switch {
					case err == nil && d != nil:
						mu.Lock()
						details[k.cacheKey] = d
						mu.Unlock()
					case lip.CodeOf(err) == lip.CodeNotFound:
						mu.Lock()
						out[k.cacheKey] = &entry{Missing: true, FetchedAt: now}
						mu.Unlock()
					}
				}
			}()
		}
		for _, k := range catalog {
			jobs <- k
		}
		close(jobs)
	}
	if len(curse) > 0 && s.Fetch.CurseForge != nil {
		wg.Add(1)
		go func() {
			defer wg.Done()
			mods, err := s.Fetch.CurseForge(ctx, curse)
			if err != nil {
				return
			}
			found := map[string]*entry{}
			for i := range mods {
				cacheKey, ok := curseKeys[mods[i].ID]
				if !ok {
					continue
				}
				meta := fromCurseForge(&mods[i], now)
				found[cacheKey] = &entry{Meta: &meta, FetchedAt: now}
			}
			for _, cacheKey := range curseKeys {
				if _, ok := found[cacheKey]; !ok {
					found[cacheKey] = &entry{Missing: true, FetchedAt: now}
				}
			}
			mu.Lock()
			for k, e := range found {
				out[k] = e
			}
			mu.Unlock()
		}()
	}
	wg.Wait()
	finishCatalog()
	return out
}

// httpURL is raw when it is an http(s) URL with a host, else "".
func httpURL(raw string) string {
	raw = strings.TrimSpace(raw)
	u, err := url.Parse(raw)
	if raw == "" || err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return ""
	}
	return raw
}

// fromCatalog is the description of a catalogue detail, with the
// downloads and heat the catalogue index gives it (stats).
func fromCatalog(d *lipcatalog.Detail, stats lipcatalog.Stats, now time.Time) types.ResourceMeta {
	id := strings.TrimSpace(d.ID)
	owner := strings.TrimSpace(d.Owner)
	if owner == "" {
		if parts := strings.Split(id, "/"); len(parts) == 3 {
			owner = parts[1]
		}
	}
	var downloads int64
	if stats.Downloads != nil {
		downloads = *stats.Downloads
	}
	lic := ""
	if d.License != nil {
		lic = strings.TrimSpace(*d.License)
	}
	meta := types.ResourceMeta{
		Source:     SourceCatalog,
		Name:       strings.TrimSpace(d.Name),
		Summary:    strings.TrimSpace(d.Description),
		Author:     owner,
		Tags:       append([]string{}, d.Tags...),
		Stars:      float64(d.Stars),
		Downloads:  downloads,
		Heat:       stats.Heat,
		Updated:    strings.TrimSpace(d.Updated),
		Created:    strings.TrimSpace(d.Created),
		License:    lic,
		ProjectURL: httpURL(d.Repository),
		FetchedAt:  now.UTC().Format(time.RFC3339),
	}
	if owner != "" {
		meta.AuthorURL = "https://github.com/" + owner
	}
	if meta.ProjectURL == "" && id != "" {
		meta.ProjectURL = "https://" + id
	}
	meta.SourceURL = meta.ProjectURL
	if strings.HasPrefix(strings.ToLower(meta.ProjectURL), "https://github.com/") {
		meta.IssuesURL = strings.TrimSuffix(meta.ProjectURL, "/") + "/issues"
	}
	return meta
}

func fromCurseForge(m *cftypes.ModData, now time.Time) types.ResourceMeta {
	meta := types.ResourceMeta{
		Source:     SourceCurseForge,
		Name:       strings.TrimSpace(m.Name),
		Summary:    strings.TrimSpace(m.Summary),
		Logo:       httpURL(m.Logo.ThumbnailURL),
		Tags:       []string{},
		Downloads:  int64(m.DownloadCount),
		ProjectURL: httpURL(m.Links.WebsiteURL),
		WebsiteURL: httpURL(m.Links.WebsiteURL),
		SourceURL:  httpURL(m.Links.SourceURL),
		IssuesURL:  httpURL(m.Links.IssuesURL),
		FetchedAt:  now.UTC().Format(time.RFC3339),
	}
	if meta.Logo == "" {
		meta.Logo = httpURL(m.Logo.URL)
	}
	if len(m.Authors) > 0 {
		meta.Author = strings.TrimSpace(m.Authors[0].Name)
		meta.AuthorURL = httpURL(m.Authors[0].URL)
	}
	for _, c := range m.Categories {
		if name := strings.TrimSpace(c.Name); name != "" && c.ID != int64(m.ClassID) {
			meta.Tags = append(meta.Tags, name)
		}
	}
	if !m.DateModified.IsZero() {
		meta.Updated = m.DateModified.UTC().Format(time.RFC3339)
	}
	if !m.DateCreated.IsZero() {
		meta.Created = m.DateCreated.UTC().Format(time.RFC3339)
	}
	return meta
}
