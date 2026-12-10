package modindex

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/liteldev/LeviLauncher/internal/fsx"
	"github.com/liteldev/LeviLauncher/internal/httpx"
)

// Catalogue errors. Their text starts with the launcher's error code.
var (
	// ErrIndexTimeout: the whole catalogue did not load within the timeout.
	ErrIndexTimeout = errors.New("ERR_PKG_INDEX_TIMEOUT: the mod catalogue did not respond in time")
	// ErrIndexUnavailable: the catalogue could not be fetched.
	ErrIndexUnavailable = errors.New("ERR_PKG_INDEX_UNAVAILABLE")
	// ErrPackageNotFound: the catalogue has no such package.
	ErrPackageNotFound = errors.New("ERR_PKG_NOT_FOUND")
)

// DefaultBaseURL is the JSON of the catalogue of LeviLamina mods: version 5
// (with the package manager's keys, a tooth.json version's legacy client
// variants folded, see legacy.go). levimc.org keeps version 4 for older
// launchers.
const DefaultBaseURL = "https://levimc.org/api/v5/mods/"

const (
	defaultWorkers = 8
	// DefaultTimeout bounds fetching the whole catalogue, as in the window.
	DefaultTimeout = 30 * time.Second
	requestTimeout = 20 * time.Second
)

// Client fetches the catalogue.
type Client struct {
	BaseURL string
	HTTP    *http.Client
	Workers int
	Timeout time.Duration
}

// NewClient returns a client for the public catalogue using the launcher's
// HTTP settings (system proxy, user agent).
func NewClient() *Client {
	return &Client{BaseURL: DefaultBaseURL, HTTP: httpx.NewClient(requestTimeout), Workers: defaultWorkers, Timeout: DefaultTimeout}
}

func (c *Client) base() string {
	if strings.TrimSpace(c.BaseURL) == "" {
		return DefaultBaseURL
	}
	return c.BaseURL
}

func (c *Client) getJSON(ctx context.Context, url string, out any) error {
	_, _, err := c.getJSONIfChanged(ctx, url, Validator{}, out)
	return err
}

// Validator is what a response said to revalidate it with: its ETag and
// Last-Modified headers.
type Validator struct {
	ETag         string `json:"etag,omitempty"`
	LastModified string `json:"lastModified,omitempty"`
}

func (v Validator) empty() bool { return v.ETag == "" && v.LastModified == "" }

// Validators are the validators of the catalogue's documents, by URL.
type Validators map[string]Validator

// getJSONIfChanged fetches url into out, conditionally when prev is not
// empty (If-None-Match, If-Modified-Since): notModified reports a 304, when
// out is left as it is. It returns the validator of the response (prev
// again after a 304 that sends none).
func (c *Client) getJSONIfChanged(ctx context.Context, url string, prev Validator, out any) (notModified bool, v Validator, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return false, Validator{}, err
	}
	httpx.ApplyDefaultHeaders(req)
	req.Header.Set("Cache-Control", "no-cache")
	if prev.ETag != "" {
		req.Header.Set("If-None-Match", prev.ETag)
	}
	if prev.LastModified != "" {
		req.Header.Set("If-Modified-Since", prev.LastModified)
	}
	hc := c.HTTP
	if hc == nil {
		hc = http.DefaultClient
	}
	resp, err := hc.Do(req)
	if err != nil {
		return false, Validator{}, err
	}
	defer resp.Body.Close()
	v = Validator{ETag: resp.Header.Get("ETag"), LastModified: resp.Header.Get("Last-Modified")}
	switch {
	case resp.StatusCode == http.StatusNotModified && !prev.empty():
		_, _ = io.Copy(io.Discard, resp.Body)
		if v.empty() {
			v = prev
		}
		return true, v, nil
	case resp.StatusCode == http.StatusNotFound:
		_, _ = io.Copy(io.Discard, resp.Body)
		return false, Validator{}, fmt.Errorf("%w: %s", ErrPackageNotFound, url)
	case resp.StatusCode != http.StatusOK:
		_, _ = io.Copy(io.Discard, resp.Body)
		return false, Validator{}, fmt.Errorf("fetch %s: status %d", url, resp.StatusCode)
	}
	return false, v, json.NewDecoder(resp.Body).Decode(out)
}

type indexDoc struct {
	Mods []struct {
		ID          string   `json:"id"`
		Description string   `json:"description"`
		Side        []string `json:"side"`
		Platform    []string `json:"platform"`
		Stars       float64  `json:"stars"`
		Downloads   *float64 `json:"downloads"`
	} `json:"mods"`
}

// IndexStats is what the catalogue index says of a mod's popularity: its
// download count (0 when the index gives none) and its Rank among all the
// mods of the index.
type IndexStats struct {
	Downloads float64 `json:"downloads"`
	Rank
}

// indexStats maps the ids of the index to their IndexStats.
type indexStats map[string]IndexStats

// of is the IndexStats of id, or nil when the index does not have it.
func (m indexStats) of(id string) *IndexStats {
	if s, ok := m[id]; ok {
		return &s
	}
	return nil
}

// stats maps each id of the index to its IndexStats, ranked among every
// mod of the index that has an id (Ranks).
func (doc *indexDoc) stats() indexStats {
	var ids []string
	var stars, downloads []float64
	for _, m := range doc.Mods {
		id := strings.TrimSpace(m.ID)
		if id == "" {
			continue
		}
		var d float64
		if m.Downloads != nil {
			d = *m.Downloads
		}
		ids = append(ids, id)
		stars = append(stars, m.Stars)
		downloads = append(downloads, d)
	}
	ranks := Ranks(stars, downloads)
	out := indexStats{}
	for i, id := range ids {
		if _, seen := out[id]; !seen {
			out[id] = IndexStats{Downloads: downloads[i], Rank: ranks[i]}
		}
	}
	return out
}

// descriptions maps each id of the index to the description it lists
// (cut to 200 characters: what the site and the window search).
func (doc *indexDoc) descriptions() map[string]string {
	out := map[string]string{}
	for _, m := range doc.Mods {
		id := strings.TrimSpace(m.ID)
		if _, seen := out[id]; id != "" && !seen {
			out[id] = m.Description
		}
	}
	return out
}

// installableIdentifiers lists, in the index's order, the catalogue entries
// whose latest version has an entry for side and platform (the launcher
// installs for the client on its own platform only).
func installableIdentifiers(doc *indexDoc, side, platform string) []string {
	out := []string{}
	seen := map[string]bool{}
	for _, m := range doc.Mods {
		id := strings.TrimSpace(m.ID)
		if id == "" || seen[id] {
			continue
		}
		hasSide, hasPlatform := false, false
		for _, s := range m.Side {
			hasSide = hasSide || strings.EqualFold(strings.TrimSpace(s), side)
		}
		for _, p := range m.Platform {
			hasPlatform = hasPlatform || strings.EqualFold(strings.TrimSpace(p), platform)
		}
		if hasSide && hasPlatform {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}

// FetchDetails fetches the catalogue: its index, then the detail of every
// package the launcher can install (an entry for TargetSide and
// TargetPlatform in its latest version) with a pool of workers. Each detail
// gets the index's description (CatalogDescription). The details
// come in the index's order. Details that fail are skipped (reused from
// previous when given); the fetch fails only when every detail failed. It
// times out with ErrIndexTimeout.
func (c *Client) FetchDetails(ctx context.Context, previous map[string]*Detail) ([]*Detail, error) {
	r, err := c.Revalidate(ctx, Snapshot{Details: previous})
	if err != nil {
		return nil, err
	}
	return r.List, nil
}

// Snapshot is a catalogue fetched before: its details by id, the index
// document and the validators of its documents, for Revalidate.
type Snapshot struct {
	Details    map[string]*Detail
	Index      *indexDoc
	Validators Validators
}

// Revalidated is the catalogue Revalidate fetched: the details in the
// index's order, and the snapshot to revalidate it with next time.
type Revalidated struct {
	List []*Detail
	Snapshot
}

// Revalidate is FetchDetails asking again only for what changed: each
// document of prev that has a validator is fetched conditionally, and one
// the server says is not modified (304) is taken from prev.
func (c *Client) Revalidate(ctx context.Context, prev Snapshot) (Revalidated, error) {
	previous := prev.Details
	validators := Validators{}
	var vmu sync.Mutex
	setValidator := func(url string, v Validator) {
		if v.empty() {
			return
		}
		vmu.Lock()
		validators[url] = v
		vmu.Unlock()
	}
	timeout := c.Timeout
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	ctx2, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	wrap := func(err error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if errors.Is(ctx2.Err(), context.DeadlineExceeded) {
			return ErrIndexTimeout
		}
		return fmt.Errorf("%w: %v", ErrIndexUnavailable, err)
	}
	var doc indexDoc
	indexURL := strings.TrimRight(c.base(), "/") + "/index.json"
	indexPrev := Validator{}
	if prev.Index != nil {
		indexPrev = prev.Validators[indexURL]
	}
	notModified, v, err := c.getJSONIfChanged(ctx2, indexURL, indexPrev, &doc)
	if err != nil {
		return Revalidated{}, wrap(err)
	}
	if notModified {
		doc = *prev.Index
	}
	setValidator(indexURL, v)
	ids := installableIdentifiers(&doc, TargetSide, TargetPlatform)
	descriptions := doc.descriptions()
	stats := doc.stats()
	workers := c.Workers
	if workers <= 0 {
		workers = defaultWorkers
	}
	workers = min(workers, len(ids))
	var (
		mu      sync.Mutex
		next    int
		slots   = make([]*Detail, len(ids))
		fetched int
		wg      sync.WaitGroup
	)
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				mu.Lock()
				if next >= len(ids) || ctx2.Err() != nil {
					mu.Unlock()
					return
				}
				i, id := next, ids[next]
				next++
				mu.Unlock()
				var detailPrev Validator
				if previous[id] != nil {
					detailPrev = prev.Validators[DetailURL(c.base(), id)]
				}
				d, notModified, v, err := c.fetchDetailIfChanged(ctx2, id, detailPrev)
				if err == nil && notModified {
					cp := *previous[id]
					d = &cp
				}
				if err == nil {
					setValidator(DetailURL(c.base(), id), v)
				}
				mu.Lock()
				switch {
				case err == nil:
					d.CatalogDescription = descriptions[id]
					d.CatalogStats = stats.of(id)
					slots[i] = d
					fetched++
				case previous[id] != nil:
					cp := *previous[id]
					cp.CatalogDescription = descriptions[id]
					cp.CatalogStats = stats.of(id)
					slots[i] = &cp
				}
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if ctx2.Err() != nil {
		return Revalidated{}, wrap(ctx2.Err())
	}
	if len(ids) > 0 && fetched == 0 {
		return Revalidated{}, wrap(errors.New("failed to fetch the package details"))
	}
	out := make([]*Detail, 0, len(slots))
	byID := make(map[string]*Detail, len(slots))
	for _, d := range slots {
		if d != nil {
			out = append(out, d)
			byID[d.ID] = d
		}
	}
	return Revalidated{List: out, Snapshot: Snapshot{Details: byID, Index: &doc, Validators: validators}}, nil
}

func (c *Client) fetchDetail(ctx context.Context, identifier string) (*Detail, error) {
	d, _, _, err := c.fetchDetailIfChanged(ctx, identifier, Validator{})
	return d, err
}

// fetchDetailIfChanged fetches a detail, conditionally with prev: a 304
// returns notModified and no detail.
func (c *Client) fetchDetailIfChanged(ctx context.Context, identifier string, prev Validator) (*Detail, bool, Validator, error) {
	u := DetailURL(c.base(), identifier)
	if u == "" {
		return nil, false, Validator{}, ErrPackageNotFound
	}
	var d Detail
	notModified, v, err := c.getJSONIfChanged(ctx, u, prev, &d)
	if err != nil {
		return nil, false, Validator{}, err
	}
	if notModified {
		return nil, true, v, nil
	}
	// A document without "id" is not a detail of this shape (the catalogue
	// before version 4 had "tooth").
	if strings.TrimSpace(d.ID) == "" {
		return nil, false, Validator{}, fmt.Errorf("%w: %s has no package id", ErrPackageNotFound, u)
	}
	return &d, false, v, nil
}

// FetchDetail fetches one package's detail directly. A missing package is
// ErrPackageNotFound; other failures are ErrIndexUnavailable.
func (c *Client) FetchDetail(ctx context.Context, identifier string) (*Detail, error) {
	ctx2, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	d, err := c.fetchDetail(ctx2, identifier)
	switch {
	case err == nil:
		return d, nil
	case errors.Is(err, ErrPackageNotFound):
		return nil, err
	case ctx.Err() != nil:
		return nil, ctx.Err()
	}
	return nil, fmt.Errorf("%w: %v", ErrIndexUnavailable, err)
}

// FetchIndexStats fetches the catalogue index and gives each mod's
// downloads and rank among all its mods (IndexStats), by id.
func (c *Client) FetchIndexStats(ctx context.Context) (map[string]IndexStats, error) {
	ctx2, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	var doc indexDoc
	if err := c.getJSON(ctx2, strings.TrimRight(c.base(), "/")+"/index.json", &doc); err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("%w: %v", ErrIndexUnavailable, err)
	}
	return doc.stats(), nil
}

// Cache keeps the fetched catalogue on disk so that commands do not fetch
// every package each time (a full fetch takes many seconds). The details
// keep the index's order. A cache of another shape (from before version 4)
// lives in another file; one read anyway gives details without ids, which
// Build skips.
type Cache struct {
	Path string
}

type cacheDoc struct {
	FetchedAt time.Time `json:"fetchedAt"`
	Details   []*Detail `json:"details"`
	// Index and Validators let Source revalidate the copy (Revalidate);
	// absent in a cache written before they were kept.
	Index      *indexDoc  `json:"index,omitempty"`
	Validators Validators `json:"validators,omitempty"`
}

// Load returns the cached details and when they were fetched.
func (c Cache) Load() ([]*Detail, time.Time, error) {
	doc, err := c.load()
	if err != nil {
		return nil, time.Time{}, err
	}
	return doc.Details, doc.FetchedAt, nil
}

func (c Cache) load() (*cacheDoc, error) {
	b, err := os.ReadFile(c.Path)
	if err != nil {
		return nil, err
	}
	var doc cacheDoc
	if err := json.Unmarshal(b, &doc); err != nil {
		return nil, err
	}
	return &doc, nil
}

// Save writes details (without READMEs) to the cache.
func (c Cache) Save(details []*Detail, at time.Time) error {
	return c.save(details, at, nil, nil)
}

func (c Cache) save(details []*Detail, at time.Time, index *indexDoc, validators Validators) error {
	slim := make([]*Detail, 0, len(details))
	for _, d := range details {
		if d == nil {
			continue
		}
		cp := *d
		cp.Readmes = nil
		slim = append(slim, &cp)
	}
	b, err := json.Marshal(cacheDoc{FetchedAt: at, Details: slim, Index: index, Validators: validators})
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(c.Path), 0o755); err != nil {
		return err
	}
	return fsx.WriteFileAtomic(c.Path, b, 0o644)
}

// DefaultMaxAge is how long a fetched catalogue is used without asking the
// server again; after it, Source revalidates the copy (ETag/Last-Modified).
const DefaultMaxAge = 10 * time.Minute

// Source loads the catalogue from the cache while it is fresh (MaxAge),
// otherwise revalidates it with the network, refreshing the cache: only the
// documents the server says changed are downloaded again. When the network
// fails, the cached copy is used, however old.
type Source struct {
	Client *Client
	Cache  *Cache
	// MaxAge is how long the cached copy is fresh; 0 is DefaultMaxAge, a
	// negative value never fresh.
	MaxAge time.Duration
	Now    func() time.Time
}

func (s *Source) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func (s *Source) maxAge() time.Duration {
	if s.MaxAge == 0 {
		return DefaultMaxAge
	}
	return s.MaxAge
}

// Load returns the catalogue. With refresh, or when the cache is older
// than MaxAge, it is revalidated; when that fails and a cached copy exists,
// the cached copy is returned with stale set.
func (s *Source) Load(ctx context.Context, refresh bool) (idx *Index, fetchedAt time.Time, stale bool, err error) {
	var cached *cacheDoc
	if s.Cache != nil {
		if doc, e := s.Cache.load(); e == nil {
			cached, fetchedAt = doc, doc.FetchedAt
			at, maxAge := doc.FetchedAt, s.maxAge()
			if !refresh && maxAge > 0 && s.now().Sub(at) < maxAge && at.Before(s.now().Add(time.Minute)) {
				return Build(doc.Details), at, false, nil
			}
		}
	}
	prev := Snapshot{Details: map[string]*Detail{}}
	if cached != nil {
		for _, d := range cached.Details {
			if d != nil {
				prev.Details[d.ID] = d
			}
		}
		prev.Index, prev.Validators = cached.Index, cached.Validators
	}
	client := s.Client
	if client == nil {
		client = NewClient()
	}
	r, ferr := client.Revalidate(ctx, prev)
	if ferr != nil {
		if ctx.Err() == nil && cached != nil && len(cached.Details) > 0 {
			return Build(cached.Details), fetchedAt, true, ferr
		}
		return nil, time.Time{}, false, ferr
	}
	at := s.now()
	if s.Cache != nil {
		_ = s.Cache.save(r.List, at, r.Index, r.Validators)
	}
	return Build(r.List), at, false, nil
}
