// Package fetch provides the reference implementation's download plumbing: the userspace
// cache of protocol/userspace.md §3 (Services/the reference implementation,
// Services/the reference implementation) at dirs.CacheDir() (httpcache.go), the
// single-GET file downloader (Infrastructure/the reference implementation,
// filedownloader.go), the GitHub proxy rewrite (Git/the reference implementation,
// proxy.go), the download of ZIP archives into the cache
// and the errors they return
// (errors.go).
package fetch
