// Package fetch provides the package engine's download plumbing: the
// userspace cache of protocol/userspace.md §3 at dirs.CacheDir()
// (httpcache.go), the single-GET file downloader (filedownloader.go), the
// GitHub proxy rewrite (proxy.go), the download of ZIP archives into the
// cache and the errors they return (errors.go).
package fetch
