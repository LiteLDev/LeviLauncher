package engine

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/liteldev/LeviLauncher/internal/pkgcore/archive"
	"github.com/liteldev/LeviLauncher/internal/pkgcore/compat"
	"github.com/liteldev/LeviLauncher/internal/pkgcore/graph"
	"github.com/liteldev/LeviLauncher/internal/pkgcore/install"
	"github.com/liteldev/LeviLauncher/internal/pkgcore/pkgmodel"
	"github.com/liteldev/LeviLauncher/internal/pkgcore/ref"
	"github.com/liteldev/LeviLauncher/internal/pkgcore/semver"
)

// environment is PackageEnvironment: the (side, platform) of a workspace,
// and, for a client workspace, the game version of the instance, which
// satisfies the game dependency of an entry (pkgmodel.MinecraftID); "" when
// unknown.
type environment struct {
	Side        string
	Platform    string
	GameVersion string
}

// versionRange is a VersionRange as a constraint of the solver: its text, as
// written, names it.
type versionRange struct{ r semver.VersionRange }

func (v versionRange) Contains(x semver.Version) bool { return v.r.Contains(x) }
func (v versionRange) String() string                 { return v.r.String() }
func (v versionRange) Key() string                    { return "range:" + v.r.String() }

// assetHandle is AssetHandle: an asset of a candidate, opened on first use.
type assetHandle struct {
	urls []string
	self bool
	once sync.Once
	open func() (archive.Source, error)
	src  archive.Source
	err  error
}

func (a *assetHandle) Open() (archive.Source, error) {
	a.once.Do(func() { a.src, a.err = a.open() })
	return a.src, a.err
}

// candidate is Candidate (protocol/package.md §4): a package with its
// selected entry, the archive it is in, the source it was resolved for, and
// the assets of its entry, in order. It implements graph.Candidate.
type candidate struct {
	id       string
	variant  string
	version  semver.Version
	entry    *pkgmodel.Entry
	manifest any // the package file the state file records
	archive  *archiveHandle
	source   ref.Ref
	gsource  graph.Ref
	assets   []*assetHandle
	deps     []graph.Dependency
	// mod is the mod name, read once and shared by the copies of the
	// candidate (withSource), as Candidate.GetModManifest is by records
	// copied with "with".
	mod *modState
	// compat, fromTooth, installed and origin: compat_legacy_variants.go.
	compat, fromTooth, installed bool
	origin                       *lazyOrigin
	// recordRef is, for a content package of levimc.internal resolved for
	// its id, the source the state file keeps recording: the local path of
	// its archive (internal.go); "" records source.
	recordRef string
}

type modState struct {
	once sync.Once
	name string
	err  error
}

// withSource is `candidate with { Source = source }`: the candidate as
// resolved for another source.
func (c *candidate) withSource(r *resolver, source ref.Ref) *candidate {
	copied := &candidate{id: c.id, variant: c.variant, version: c.version, entry: c.entry,
		manifest: c.manifest, archive: c.archive, source: source, gsource: r.graphRef(source),
		assets: c.assets, deps: c.deps, mod: c.mod,
		compat: c.compat, fromTooth: c.fromTooth, installed: c.installed, origin: c.origin, // compat_legacy_variants.go: from compat on
		recordRef: c.recordRef}
	if copied.recordRef == "" && c.source.Kind == ref.KindFile && source.Kind == ref.KindSpec &&
		pkgmodel.IsInternalID(source.Target) {
		copied.recordRef = c.source.String() // internal.go
	}
	return copied
}

func (c *candidate) Identity() string                 { return ref.Identity(c.id, c.variant) }
func (c *candidate) Version() semver.Version          { return c.version }
func (c *candidate) Variant() string                  { return c.variant }
func (c *candidate) Commit() string                   { return c.archive.Commit }
func (c *candidate) ArchiveKey() string               { return c.archive.Key }
func (c *candidate) Source() graph.Ref                { return c.gsource }
func (c *candidate) Dependencies() []graph.Dependency { return c.deps }

// ModName is GetModManifest: the mod name of a mod, read from the
// manifest.json of its asset of type "mcmod" (obtaining it), or "" for a
// package that is not a mod. The result is kept.
func (c *candidate) ModName(ctx context.Context) (string, error) {
	index := c.entry.McmodAsset()
	if index < 0 {
		return "", nil
	}
	m := c.mod
	m.once.Do(func() {
		label := c.Identity() + " " + c.version.String()
		src, err := c.assets[index].Open()
		if err != nil {
			if isContextError(err) {
				m.err = err
				return
			}
			m.err = &install.Error{Msg: fmt.Sprintf("Cannot install %s: the package manager could not read the %s of"+
				" its asset of type \"mcmod\" to tell the mod name.", label, pkgmodel.ModManifestFileName), Err: err}
			return
		}
		m.name, m.err = install.ReadModName(src, label)
	})
	return m.name, m.err
}

// installPackage is the candidate as the installer takes it.
func (c *candidate) installPackage() *install.Package {
	return &install.Package{
		ID:      c.id,
		Variant: c.variant,
		Version: c.version.String(),
		Entry:   c.entry,
		Archive: c.archive.Source,
		SelfErr: c.archive.selfErr(),
		OpenAsset: func(urls []string) (archive.Source, error) {
			for _, a := range c.assets {
				if !a.self && slices.Equal(a.urls, urls) {
					return a.Open()
				}
			}
			return nil, fmt.Errorf("internal error: the entry of %s has no asset with the URLs %v", c.Identity(), urls)
		},
		ModName: c.ModName,
	}
}

// newCandidate is Candidate.Create: the candidate of a package in an
// archive, whose assets are downloaded when first needed. fromTooth:
// compat_legacy_variants.go.
func (r *resolver) newCandidate(id, variant string, version semver.Version, entry *pkgmodel.Entry,
	manifest any, a *archiveHandle, source ref.Ref, fromTooth bool) *candidate {
	c := &candidate{
		id: id, variant: variant, version: version, entry: entry, manifest: manifest,
		archive: a, source: source, gsource: r.graphRef(source), mod: &modState{},
		compat: r.compat, fromTooth: fromTooth && r.compat,
	}
	for _, asset := range entry.Assets {
		h := &assetHandle{urls: asset.URLs}
		if asset.Type == pkgmodel.AssetSelf {
			h.self = true
			h.open = func() (archive.Source, error) {
				if err := a.selfErr(); err != nil {
					return nil, err
				}
				return a.Source, nil
			}
		} else if asset.Embedded() {
			h.self = true // not a download: installPackage opens it from the archive
			src := asset.Src
			h.open = func() (archive.Source, error) {
				if err := a.selfErr(); err != nil {
					return nil, err
				}
				return archive.OpenEmbeddedZip(a.Source, src)
			}
		} else {
			urls := asset.URLs
			h.open = func() (archive.Source, error) { return r.provider.OpenAsset(r.ctx, urls) }
		}
		c.assets = append(c.assets, h)
	}
	for _, d := range entry.Deps {
		// The client game is a virtual package (gameProblem): the game
		// of the instance satisfies it, and the solver never resolves it.
		if pkgmodel.IsClientGame(d.Key) {
			continue
		}
		dep, err := ref.Parse(d.Key, false)
		if err != nil {
			continue // the package file parser accepts only valid keys
		}
		rng, err := semver.ParseVersionRange(d.Range)
		if err != nil {
			continue
		}
		c.deps = append(c.deps, graph.Dependency{
			Source: r.dependencyRef(dep, c.fromTooth), Range: versionRange{rng}}) // r.graphRef(dep) without compat_legacy_variants.go
	}
	return c
}

// resolver is Resolver: Resolve(source, range, environment) of
// protocol/package.md §4, reading an archive without a package file as
// protocol/compatibility.md §2 does. It caches archives, version lists,
// package files and ref commits for one operation.
type resolver struct {
	ctx       context.Context
	provider  archiveProvider
	env       environment
	onWarning func(string)
	// onRead is told the key of every archive whose package file is read,
	// also by a read ahead; it may be called concurrently.
	onRead atomic.Pointer[func(key string)]

	warnedMu sync.Mutex
	warned   map[string]bool

	archives  memo[*archiveHandle]
	versions  memo[[]specVersion]
	documents memo[*packageDocument]
	// commits of refs ("<folded spec>@branch:name"), so that a branch
	// resolves to one commit for the whole operation.
	commits memo[string]

	refsMu sync.Mutex
	refs   map[string]ref.Ref

	// compat and origins: compat_legacy_variants.go.
	compat  bool
	origins sync.Map

	// installed are the installed packages of remote repositories
	// (knowInstalled), by installedKey.
	installedMu sync.Mutex
	installed   map[string]*candidate

	// speculation: speculation.go.
	spec speculation

	// installedLocal gives the sources (local paths) of the installed
	// packages of a package id, from which the content packages of
	// levimc.internal resolve (internal.go); nil knows none.
	installedLocal func(id string) []ref.Ref
}

func newResolver(ctx context.Context, p archiveProvider, env environment, onWarning func(string)) *resolver {
	if onWarning == nil {
		onWarning = func(string) {}
	}
	return &resolver{ctx: ctx, provider: p, env: env, onWarning: onWarning,
		warned: map[string]bool{}, refs: map[string]ref.Ref{}}
}

// graphRef is a source as the solver sees it; the resolver remembers the
// source for its text.
func (r *resolver) graphRef(s ref.Ref) graph.Ref {
	text := s.String()
	r.refsMu.Lock()
	r.refs[text] = s
	r.refsMu.Unlock()
	return graph.Ref{Text: text, Spec: s.Kind == ref.KindSpec, Pinned: s.GitRef != nil,
		Target: s.Target, Variant: s.Variant}
}

func (r *resolver) sourceOf(g graph.Ref) (ref.Ref, error) {
	r.refsMu.Lock()
	s, ok := r.refs[g.Text]
	r.refsMu.Unlock()
	if ok {
		return s, nil
	}
	return ref.Parse(g.Text, true)
}

// PinCommit makes a version ref resolve to the commit a workspace recorded
// for it, as updating it gives the same commit even when its tag has moved
// since (protocol/workspace.md §5, "Updating").
func (r *resolver) PinCommit(source ref.Ref, commit string) {
	if source.Kind != ref.KindSpec || source.GitRef == nil || source.GitRef.Kind != ref.GitRefVersion {
		return
	}
	commit = strings.ToLower(commit)
	key := ref.Fold(source.Target) + "@" + source.GitRef.String()
	_, _ = r.commits.do(key, func() (string, error) { return commit, nil })
}

// knowInstalled makes the candidate of a version tag that points to the
// commit of an installed package be that package, as the state file
// records it, instead of reading the archive again: a commit names its
// files, so the archive, its package file and the candidate it gives are
// those the package was installed from. The tag is still read, since it may
// point elsewhere now. Only packages of a remote repository without a ref or
// with a version ref are taken.
func (r *resolver) knowInstalled(c *candidate) {
	if c.source.Kind != ref.KindSpec || (c.source.GitRef != nil && c.source.GitRef.Kind != ref.GitRefVersion) ||
		c.archive == nil || c.archive.Commit == "" || c.fromTooth {
		return
	}
	r.installedMu.Lock()
	defer r.installedMu.Unlock()
	if r.installed == nil {
		r.installed = map[string]*candidate{}
	}
	key := installedKey(c.source.Target, c.variant, c.version, c.archive.Commit)
	if _, ok := r.installed[key]; !ok {
		r.installed[key] = c
	}
}

func installedKey(spec, variant string, version semver.Version, commit string) string {
	return ref.Fold(spec) + "#" + variant + "@" + version.String() + " " + strings.ToLower(commit)
}

// installedFor is the installed package (knowInstalled) of the source at
// version whose commit is commit, as resolved for the source with the
// archive key key; nil when there is none.
func (r *resolver) installedFor(source ref.Ref, version semver.Version, commit, key string) *candidate {
	if commit == "" {
		return nil
	}
	r.installedMu.Lock()
	c := r.installed[installedKey(source.Target, source.Variant, version, commit)]
	r.installedMu.Unlock()
	if c == nil {
		return nil
	}
	resolved := c.withSource(r, source)
	resolved.installed = false
	resolved.archive = &archiveHandle{Key: key, Source: c.archive.Source, Commit: c.archive.Commit}
	return resolved
}

// installedAt is installedFor the tag of a version of a remote repository.
func (r *resolver) installedAt(source ref.Ref, v specVersion) *candidate {
	r.installedMu.Lock()
	none := len(r.installed) == 0
	r.installedMu.Unlock()
	if none {
		return nil
	}
	commit, err := r.provider.VersionCommit(r.ctx, source.Target, v)
	if err != nil {
		return nil
	}
	return r.installedFor(source, v.Version, commit, source.Target+"@"+v.Tag)
}

// ResolveLazy implements graph.Resolver.
func (r *resolver) ResolveLazy(ctx context.Context, source graph.Ref, rng graph.Constraint,
	onDiagnostic func(graph.Diagnostic)) graph.Sequence {
	s, err := r.sourceOf(source)
	if err != nil {
		return &errSequence{err}
	}
	seq := r.resolve(s, rng, onDiagnostic)
	seq.w.toothDependent = r.compat && source.Compat == compatToothDependent // compat_legacy_variants.go
	return seq
}

type errSequence struct{ err error }

func (e *errSequence) Next(context.Context) (graph.Candidate, bool, error) { return nil, false, e.err }

// walk holds the parameters shared by a whole Resolve call.
type walk struct {
	source ref.Ref
	rng    graph.Constraint
	sink   func(graph.Diagnostic)
	// toothDependent and failures: compat_legacy_variants.go.
	toothDependent bool
	failures       roleFailures
	// speculative: a read ahead (speculation.go), which reports nothing.
	speculative bool
	// ctx is the context of the reads: the operation's, quiet for a read
	// ahead.
	ctx context.Context
	// stop, for a read ahead, is closed when its scope ends.
	stop chan struct{}
}

func (w *walk) report(archiveName, reason string, cause error) {
	w.failures.reports++ // compat_legacy_variants.go
	if w.sink != nil {
		w.sink(graph.Diagnostic{Message: archiveName + ": " + reason, Cause: cause})
	}
}

// resolve is ResolveLazyWithCauses: the candidate sequence of a source,
// produced lazily; every path that produces no candidate is reported.
func (r *resolver) resolve(source ref.Ref, rng graph.Constraint, onDiagnostic func(graph.Diagnostic)) *sequence {
	return &sequence{r: r, w: walk{source: source, rng: rng, sink: onDiagnostic, ctx: r.ctx}}
}

// sequence is the lazily produced candidate sequence of one Resolve call.
type sequence struct {
	r        *resolver
	w        walk
	started  bool
	done     bool
	matching []specVersion
	next     int
	// prefetchedUpTo and lastArchiveSmall: lookAhead (speculation.go).
	prefetchedUpTo   int
	lastArchiveSmall bool
}

func (s *sequence) Next(ctx context.Context) (graph.Candidate, bool, error) {
	c, err := s.nextCandidate(ctx)
	if err != nil || c == nil {
		return nil, false, err
	}
	return c, true, nil
}

func (s *sequence) nextCandidate(ctx context.Context) (*candidate, error) {
	if s.done {
		return nil, nil
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	r, w := s.r, &s.w
	source := w.source
	if !s.started {
		s.started = true
		// The client game names no git repository and no archive: the
		// launcher sets it up, and no package of it is installed.
		if source.Kind == ref.KindSpec && pkgmodel.IsClientGame(source.Target) {
			s.done = true
			w.report(source.String(), "it is the client game, a virtual package: LeviLauncher sets up the game of"+
				" an instance, which satisfies the dependencies on it, and it is never installed as a package", nil)
			return nil, nil
		}
		// Step 1: the archives the source names.
		if source.Kind != ref.KindSpec {
			s.done = true
			plain, err := source.WithVariant("")
			if err != nil {
				return nil, err
			}
			a, err := r.archives.do(source.Target, func() (*archiveHandle, error) {
				return r.provider.Open(w.ctx, plain)
			})
			if err != nil {
				if !isUnavailable(err) {
					return nil, err
				}
				w.report(source.String(), err.Error(), err)
				return nil, nil
			}
			return r.resolveArchive(w, a, nil)
		}
		// A content package of levimc.internal is defined by the launcher
		// from a local file and resolves only to the installed copy, never
		// from the network (internal.go).
		if pkgmodel.IsInternalID(source.Target) {
			s.done = true
			return r.resolveInternal(w)
		}
		// A version of a package of CurseForge is one of the versions the
		// project lists (curseforge.go).
		var only *semver.Version
		cf := isCurseForge(source.Target)
		if cf && source.GitRef != nil && source.GitRef.Kind == ref.GitRefVersion {
			v, err := semver.ParseStrict(source.GitRef.Name)
			if err != nil {
				s.done = true
				w.report(source.String(), err.Error(), err)
				return nil, nil
			}
			only = &v
		} else if source.GitRef != nil {
			s.done = true
			return r.resolvePinned(w, *source.GitRef)
		}

		versions, err := r.versions.do(source.Target, func() ([]specVersion, error) {
			return r.provider.ListVersions(w.ctx, source.Target)
		})
		if err != nil {
			s.done = true
			if !isUnavailable(err) {
				return nil, err
			}
			w.report(source.String(), err.Error(), err)
			return nil, nil
		}
		for _, v := range versions {
			if (only == nil || v.Version.Equal(*only)) && (w.rng == nil || w.rng.Contains(v.Version)) {
				s.matching = append(s.matching, v)
			}
		}
		if len(s.matching) == 0 {
			s.done = true
			switch {
			case cf && len(versions) == 0:
				w.report(source.String(), "the project has no file that the package manager can install for"+
					" this game (a .mcaddon, .mcpack or .mcworld file that CurseForge lets other programs"+
					" download); download it from CurseForge and import the file instead", nil)
			case cf:
				what := fmt.Sprintf("that satisfies %s", w.rng)
				if only != nil {
					what = only.String()
				}
				w.report(source.String(), fmt.Sprintf("the project has no version %s; it has the versions %s;"+
					" the version of the file 1234567 is 1234567.0.0", what, listVersions(versions)), nil)
			case len(versions) == 0:
				w.report(source.String(), "the repository has no version tags (tags named like 'v1.2.3'),"+
					" so it has no version to install; a branch, tag or commit can be named with"+
					" '@branch:<name>', '@tag:<name>' or '@rev:<commit>'", nil)
			default:
				w.report(source.String(), fmt.Sprintf("no version tag satisfies %s; the repository has the"+
					" versions %s", w.rng, listVersions(versions)), nil)
			}
			return nil, nil
		}
	}

	for s.next < len(s.matching) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		// A read ahead stops with its scope, not to read archives no search
		// waits for.
		if w.stop != nil && isClosed(w.stop) {
			return nil, context.Canceled
		}
		v := s.matching[s.next]
		position := s.next
		s.next++
		if !w.speculative {
			r.lookAhead(s, position)
		}
		if !w.toothDependent {
			if c := r.installedAt(source, v); c != nil {
				s.lastArchiveSmall = false
				return c, nil
			}
		}
		a, err := r.archives.do(source.Target+"@"+v.Tag, func() (*archiveHandle, error) {
			return r.provider.OpenVersion(w.ctx, source.Target, v)
		})
		if err != nil {
			if !isUnavailable(err) {
				return nil, err
			}
			w.report(source.Target+"@"+v.Tag, err.Error(), err)
			continue
		}
		s.lastArchiveSmall = !w.speculative && r.speculating() && a.Source != nil && smallArchive(a.Source)
		version := v.Version
		c, err := r.resolveArchive(w, a, &version)
		if err != nil || c != nil {
			return c, err
		}
	}
	s.done = true
	return nil, nil
}

// resolvePinned is step 1 for a remote repository with a ref
// (protocol/package.md §2.1): the single archive of the commit the ref
// selects. Only a version tag gives it a tag version.
func (r *resolver) resolvePinned(w *walk, gitRef ref.GitRef) (*candidate, error) {
	source := w.source
	commit, err := r.commits.do(ref.Fold(source.Target)+"@"+gitRef.String(), func() (string, error) {
		return r.provider.ResolveGitRef(w.ctx, source.Target, gitRef)
	})
	var a *archiveHandle
	if err == nil && gitRef.Kind == ref.GitRefVersion && !w.toothDependent {
		if v, perr := semver.ParseStrict(gitRef.Name); perr == nil {
			if c := r.installedFor(source, v, commit, source.Target+"@"+gitRef.String()); c != nil {
				return c, nil
			}
		}
	}
	if err == nil {
		if gitRef.Kind == ref.GitRefVersion {
			// The archive of a version ref is named like that of the same
			// version without a ref.
			a, err = r.archives.do(source.Target+"@"+gitRef.String()+" "+commit, func() (*archiveHandle, error) {
				h, err := r.provider.OpenCommit(w.ctx, source.Target, commit)
				if err != nil {
					return nil, err
				}
				named := *h
				named.Key = source.Target + "@" + gitRef.String()
				return &named, nil
			})
		} else {
			a, err = r.archives.do(source.Target+"@rev:"+commit, func() (*archiveHandle, error) {
				return r.provider.OpenCommit(w.ctx, source.Target, commit)
			})
		}
	}
	if err != nil {
		if !isUnavailable(err) {
			return nil, err
		}
		w.report(source.String(), err.Error(), err)
		return nil, nil
	}

	var tagVersion *semver.Version
	switch gitRef.Kind {
	case ref.GitRefVersion:
		if v, err := semver.ParseStrict(gitRef.Name); err == nil {
			tagVersion = &v
		}
	case ref.GitRefTag:
		if v, ok := semver.ParseVersionTag(semver.TagsRefPrefix + gitRef.Name); ok {
			tagVersion = &v
		}
	}
	return r.resolveArchive(w, a, tagVersion)
}

// resolveArchive is step 2 for one archive: the candidate of the package,
// or nil.
func (r *resolver) resolveArchive(w *walk, a *archiveHandle, tagVersion *semver.Version) (*candidate, error) {
	source := w.source
	d, err := r.documents.do(a.Key, func() (*packageDocument, error) {
		if f := r.onRead.Load(); f != nil {
			(*f)(a.Key)
		}
		return readArchive(a)
	})
	if err != nil {
		if !isUnavailable(err) {
			return nil, err
		}
		w.report(a.Key, err.Error(), err)
		return nil, nil
	}

	// protocol/package.md §2.1: the git archive of a remote repository is a
	// package of its own package id, whose version is the tag version, if any.
	fileName := d.fileName()
	if source.Kind == ref.KindSpec && !ref.NamesEqual(d.id(), source.Target) {
		w.report(a.Key, fmt.Sprintf("its %s declares the package id %s, not %s, so it is not a package"+
			" of this repository", fileName, d.id(), source.Target), nil)
		return nil, nil
	}

	version := d.version
	if tagVersion != nil && !version.Equal(*tagVersion) {
		if !d.isLegacy() {
			w.report(a.Key, fmt.Sprintf("its %s declares the version %s, not the tag version %s; the"+
				" package author must make them match", fileName, version, tagVersion), nil)
			return nil, nil
		}
		// protocol/compatibility.md §2: the version of a package read from a
		// tooth.json is its tag version.
		if semver.ComparePrecedence(version, *tagVersion) != 0 && !w.speculative && r.warnOnce(a.Key) {
			r.onWarning(fmt.Sprintf("%s: its tooth.json declares the version %s, but it is tagged as"+
				" version %s; using the tag version %s.", a.Key, version, tagVersion, tagVersion))
		}
		version = *tagVersion
	}

	pf, err := d.readFor(r.env.Side, r.env.Platform, &version)
	if err != nil {
		if _, ok := err.(*compat.FormatError); !ok {
			return nil, err
		}
		w.report(a.Key, err.Error(), err)
		return nil, nil
	}

	source = r.stripRole(w, d, source) // compat_legacy_variants.go
	variant := source.Variant
	entry := pf.SelectEntry(variant, r.env.Side, r.env.Platform)
	if entry == nil {
		r.noteMissingRole(w, d, pf, variant) // compat_legacy_variants.go
		r.reportNoEntry(w, a, pf, fileName, variant)
		return nil, nil
	}

	if w.rng != nil && !w.rng.Contains(version) {
		w.report(a.Key, fmt.Sprintf("version %s does not satisfy %s", version, w.rng), nil)
		return nil, nil
	}

	// The game dependency is never resolved as a package: the game of the
	// instance satisfies it or the version is no candidate.
	if problem := r.gameProblem(entry); problem != "" {
		w.report(a.Key, problem, nil)
		return nil, nil
	}

	// compat_legacy_variants.go: pf.Raw and no fromTooth without it.
	return r.newCandidate(pf.ID, variant, version, entry, r.recordedManifest(d, pf), a, source, d.isLegacy()), nil
}

// gameProblem is why the game of the instance does not satisfy the game
// dependency of a client entry (pkgmodel.MinecraftID, lip-package(7), "The
// client game"), or "" when it does or the entry has none. The launcher
// defines the packages of the client game, of the default variant only, and
// satisfies a dependency on it with the game of the instance instead of
// installing an archive; an instance whose game version is unknown
// satisfies every one.
func (r *resolver) gameProblem(entry *pkgmodel.Entry) string {
	// A dependency on a variant of the client game is no game dependency
	// (it stays in Deps), and there is no such variant.
	for _, d := range entry.Deps {
		if !pkgmodel.IsClientGame(d.Key) {
			continue
		}
		if source, err := ref.Parse(d.Key, false); err == nil && source.Variant != "" {
			return fmt.Sprintf("it depends on the variant \"%s\" of %s, the client game, which has only the default"+
				" variant", source.Variant, pkgmodel.MinecraftID)
		}
	}
	if entry.Game == "" || r.env.Side != pkgmodel.SideClient {
		return ""
	}
	game := strings.TrimSpace(r.env.GameVersion)
	if game == "" {
		return ""
	}
	if !pkgmodel.ClientGameSatisfies(game, entry.Game, semverContains) {
		release, _, _ := pkgmodel.ClientGameVersions(game)
		if release == "" {
			release = game
		}
		return fmt.Sprintf("it needs Minecraft %s, and the instance has Minecraft %s", entry.Game, release)
	}
	return ""
}

// semverContains reports whether a version satisfies a version range.
func semverContains(version, rng string) bool {
	v, err := semver.ParseStrict(version)
	if err != nil {
		return false
	}
	r, err := semver.ParseVersionRange(rng)
	return err == nil && r.Contains(v)
}

func (r *resolver) warnOnce(key string) bool {
	r.warnedMu.Lock()
	defer r.warnedMu.Unlock()
	if r.warned[key] {
		return false
	}
	r.warned[key] = true
	return true
}

// reportNoEntry reports that a package file (named fileName) has no entry
// of a variant for the environment, with the entries it has instead.
func (r *resolver) reportNoEntry(w *walk, a *archiveHandle, pf *pkgmodel.Document, fileName, variant string) {
	env := r.env
	variantName := "the default variant"
	if variant != "" {
		variantName = fmt.Sprintf("the variant \"%s\"", variant)
	}
	wanted := fmt.Sprintf("no entry of %s for the side %s and the platform %s", variantName,
		env.Side, env.Platform)
	entries, ok := pf.EntriesOf(variant)
	if !ok || len(entries) == 0 {
		if len(pf.Variants) == 0 {
			w.report(a.Key, fmt.Sprintf("its %s has %s; it has no entries at all", fileName, wanted), nil)
			return
		}
		names := make([]string, len(pf.Variants))
		for i, v := range pf.Variants {
			if v.Name == "" {
				names[i] = "the default variant"
			} else {
				names[i] = "\"" + v.Name + "\""
			}
		}
		w.report(a.Key, fmt.Sprintf("its %s has %s; its variants are %s", fileName, wanted,
			strings.Join(names, ", ")), nil)
		return
	}

	available := make([]string, len(entries))
	sameSide := false
	for i, e := range entries {
		available[i] = fmt.Sprintf("(%s, %s)", e.Side, e.Platform)
		if e.Side == env.Side {
			sameSide = true
		}
	}
	// An entry for another platform of the same side: the package does not
	// support the platform the engine installs for. Whether --platform can help
	// depends on the workspace, which is not known here, so the advice is
	// conditional.
	platformNote := ""
	if sameSide {
		platformNote = fmt.Sprintf("; it does not support the platform %s (if the server runs on another"+
			" platform and the workspace has no packages yet, pass it with --platform)", env.Platform)
	}
	w.report(a.Key, fmt.Sprintf("its %s has %s; it has entries for %s%s", fileName, wanted,
		strings.Join(available, ", "), platformNote), nil)
}

// listVersions is the versions of a version list, newest first, cut short
// when long.
func listVersions(versions []specVersion) string {
	const shown = 10
	var distinct []string
	seen := map[string]bool{}
	for _, v := range versions {
		s := v.Version.String()
		if !seen[s] {
			seen[s] = true
			distinct = append(distinct, s)
		}
	}
	text := strings.Join(distinct[:min(shown, len(distinct))], ", ")
	if len(distinct) > shown {
		text += fmt.Sprintf(" and %d older ones", len(distinct)-shown)
	}
	return text + " (newest first)"
}
