package engine

import (
	"context"
	"sync"

	"github.com/liteldev/LeviLauncher/internal/pkgcore/archive"
	"github.com/liteldev/LeviLauncher/internal/pkgcore/graph"
	"github.com/liteldev/LeviLauncher/internal/pkgcore/pkgmodel"
	"github.com/liteldev/LeviLauncher/internal/pkgcore/ref"
)

// Reading ahead (graph.SpeculativeResolver): while a search runs, the
// resolver reads in the background what the search is about to ask for, so
// that independent reads overlap instead of following one another. Reading
// ahead changes no result: what is read ahead is what the resolver would
// read when asked, kept in the caches it reads from (whose failures are not
// kept, so a read ahead that fails is read again when asked). It reads ahead
// only remote repositories, whose reads show the user nothing: never URLs,
// local paths or assets.
const (
	// maxLookahead is how many archives that follow the one a candidate
	// sequence is at are read ahead at most, once the sequence has moved
	// past its first archive; the window doubles with each archive passed.
	maxLookahead = 16
	// maxLookaheadFiles: archives are read ahead only in a repository whose
	// last archive opened has at most this many files, since the file list
	// of a commit is downloaded whole.
	maxLookaheadFiles = 2000
	// maxPrefetches is how many first candidates are read ahead at once.
	maxPrefetches = 16
)

// speculation is the state of the resolver's reading ahead.
type speculation struct {
	mu         sync.Mutex
	scopes     int
	stop       chan struct{} // closed when the last scope ends; nil outside one
	prefetched map[string]bool
	slots      chan struct{}
}

// quietKey marks a context whose git reads report no progress.
type quietKey struct{}

func quiet(ctx context.Context) context.Context { return context.WithValue(ctx, quietKey{}, true) }

func isQuiet(ctx context.Context) bool { v, _ := ctx.Value(quietKey{}).(bool); return v }

// BeginSpeculation implements graph.SpeculativeResolver.
func (r *resolver) BeginSpeculation() func() {
	sp := &r.spec
	sp.mu.Lock()
	if sp.scopes == 0 {
		sp.stop = make(chan struct{})
		sp.prefetched = map[string]bool{}
		if sp.slots == nil {
			sp.slots = make(chan struct{}, maxPrefetches)
		}
	}
	sp.scopes++
	sp.mu.Unlock()
	var once sync.Once
	return func() {
		once.Do(func() {
			sp.mu.Lock()
			defer sp.mu.Unlock()
			if sp.scopes--; sp.scopes == 0 {
				// Reads under way go on, since the search may be waiting for
				// them too; no new one starts.
				close(sp.stop)
				sp.stop = nil
			}
		})
	}
}

// stopped is the channel closed when the current scope ends, or nil outside
// one.
func (r *resolver) stopped() chan struct{} {
	r.spec.mu.Lock()
	defer r.spec.mu.Unlock()
	return r.spec.stop
}

func (r *resolver) speculating() bool { return r.stopped() != nil }

func isClosed(ch chan struct{}) bool {
	select {
	case <-ch:
		return true
	default:
		return false
	}
}

// Prefetch implements graph.SpeculativeResolver: reads ahead the first
// candidate of the source in the range and, transitively, the first
// candidates of its dependencies. It does nothing outside a scope.
func (r *resolver) Prefetch(source graph.Ref, rng graph.Constraint) {
	if !source.Spec || source.Compat != "" {
		return
	}
	stop := r.stopped()
	if stop == nil {
		return
	}
	s, err := r.sourceOf(source)
	if err != nil {
		return
	}
	r.prefetchSource(s, rng, stop)
}

func (r *resolver) prefetchSource(source ref.Ref, rng graph.Constraint, stop chan struct{}) {
	if source.Kind != ref.KindSpec {
		return
	}
	key := source.String() + " "
	if rng != nil {
		key += rng.Key()
	}
	r.spec.mu.Lock()
	if r.spec.stop != stop || r.spec.prefetched[key] {
		r.spec.mu.Unlock()
		return
	}
	r.spec.prefetched[key] = true
	slots := r.spec.slots
	r.spec.mu.Unlock()
	go r.prefetchFirst(source, rng, stop, slots)
}

func (r *resolver) prefetchFirst(source ref.Ref, rng graph.Constraint, stop, slots chan struct{}) {
	select {
	case slots <- struct{}{}:
	case <-stop:
		return
	case <-r.ctx.Done():
		return
	}
	var first *candidate
	func() {
		defer func() { <-slots }()
		if isClosed(stop) {
			return
		}
		seq := &sequence{r: r, w: walk{source: source, rng: rng, speculative: true, ctx: quiet(r.ctx), stop: stop}}
		c, err := seq.nextCandidate(r.ctx)
		if err != nil || c == nil {
			return
		}
		first = c
		// A mod in its own archive is read for its mod name before it is
		// tried.
		if index := c.entry.McmodAsset(); index >= 0 && c.entry.Assets[index].Type == pkgmodel.AssetSelf &&
			c.archive.Source != nil && hasKey(c.archive.Source, pkgmodel.ModManifestFileName) {
			if rc, err := c.archive.Source.Open(pkgmodel.ModManifestFileName); err == nil {
				rc.Close()
			}
		}
	}()
	if first == nil {
		return
	}
	for _, d := range first.deps {
		if d.Source.Compat != "" {
			continue
		}
		if s, err := r.sourceOf(d.Source); err == nil {
			r.prefetchSource(s, d.Range, stop)
		}
	}
}

// prefetchTag reads ahead, in the background, the archive of a version tag
// and its package file.
func (r *resolver) prefetchTag(spec string, v specVersion) {
	stop := r.stopped()
	if stop == nil {
		return
	}
	ctx := quiet(r.ctx)
	go func() {
		if isClosed(stop) {
			return
		}
		a, err := r.archives.do(spec+"@"+v.Tag, func() (*archiveHandle, error) {
			return r.provider.OpenVersion(ctx, spec, v)
		})
		if err != nil || isClosed(stop) {
			return
		}
		_, _ = r.documents.do(a.Key, func() (*packageDocument, error) {
			if f := r.onRead.Load(); f != nil {
				(*f)(a.Key)
			}
			return readArchive(a)
		})
	}()
}

// lookAhead reads ahead the archives that follow the one a sequence of a
// remote repository is at, once it has moved past its first one and the
// last archive opened was small.
func (r *resolver) lookAhead(s *sequence, position int) {
	if position == 0 || !s.lastArchiveSmall {
		return
	}
	window := min(maxLookahead, 1<<min(position, 4))
	if s.prefetchedUpTo < position+1 {
		s.prefetchedUpTo = position + 1
	}
	for ; s.prefetchedUpTo < min(len(s.matching), position+1+window); s.prefetchedUpTo++ {
		r.prefetchTag(s.w.source.Target, s.matching[s.prefetchedUpTo])
	}
}

// smallArchive reports whether an archive has at most maxLookaheadFiles
// files.
func smallArchive(src archive.Source) bool { return len(src.Keys()) <= maxLookaheadFiles }

func hasKey(src archive.Source, key string) bool {
	for _, k := range src.Keys() {
		if k == key {
			return true
		}
	}
	return false
}
