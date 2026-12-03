// Package pkgcore is LeviLauncher's implementation of the LeviMC package
// protocol: installing, updating, uninstalling and listing packages inside an
// instance directory, and cleaning the package download cache.
//
// It follows format 4 of the protocol: it reads and writes .lip/state.json (a
// JSON file), reads lip.toml package files (TOML files) and resolves packages
// from git refs over the git smart-HTTP v2 protocol. The files of format 3 and
// earlier (tooth.json, tooth_lock.json) are read as well. Downloads are cached
// in LeviLauncher's own cache directory (dirs.CacheDir()).
//
// Sub-packages:
//
//	report     - progress/log reporting interface shared by all packages
//	dirs       - the package cache directory
//	httpclient - HTTP client defaults
//	semver     - SemVer 2.0 versions and WalkerCodeRanger Semver 3 ranges
//	ref        - package sources, git refs and package arguments
//	doc        - JSON value model, strict JSON, TOML and JSON files
//	pkgmodel   - package file and state file types
//	pkgfile    - package file parser and state file store
//	compat     - tooth.json and tooth_lock.json of format 3 and earlier
//	manifest   - tooth.json (format 3) entities, used by compat
//	migrate    - tooth.json format 1/2 -> 3 migration, used by compat
//	glob       - DotNet.Glob 3.1.3 compatible glob matching
//	stjson     - System.Text.Json compatible JSON writer
//	pathglob   - package path patterns (globs, place)
//	gitproto   - git smart-HTTP protocol v2 client and git tree sources
//	gitpack    - git packfile decoding and tree walking
//	fetch      - download cache, GitHub proxy rewrite, file downloader
//	archive    - ZIP and directory archives, mounted sources, package packing
//	graph      - dependency solver and installation order
//	install    - package installer, workspace view and layout, hook runner
//	txn        - workspace transaction, journal and lock
//	engine     - Install/Update/Uninstall/List orchestration
package pkgcore
