package update

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	semver "github.com/Masterminds/semver/v3"
	"github.com/liteldev/LeviLauncher/internal/apppath"
	"github.com/liteldev/LeviLauncher/internal/downloader"
	"github.com/liteldev/LeviLauncher/internal/eventsink"
	"github.com/liteldev/LeviLauncher/internal/fsx"
	"github.com/liteldev/LeviLauncher/internal/types"
)

// Persist only the identity of a completed transfer. Neither the installer
// path nor an executable command is read from the manifest.
type stagedDownload struct {
	Release  types.CheckUpdate
	Asset    githubReleaseAsset
	Platform string
	SHA256   string
}

func stageFor(release githubRelease) (stagedDownload, bool) {
	var asset githubReleaseAsset
	if runtime.GOOS == "darwin" {
		asset, _ = selectMacDMGAsset(release, runtime.GOARCH)
	} else {
		for _, a := range release.Assets {
			if strings.EqualFold(a.Name, "LeviLauncher.zip") {
				asset = a
				break
			}
		}
	}
	return stagedDownload{
		Release: types.CheckUpdate{Version: release.TagName, Body: release.Body, IsBeta: release.Prerelease, IsUpdate: true, Ready: true},
		Asset:   asset, Platform: runtime.GOOS + "-" + runtime.GOARCH,
	}, asset.Size > 0 && asset.BrowserDownloadURL != ""
}

func (s stagedDownload) path(dir string) string {
	// Release tags can reuse filenames. A replaced asset must not inherit
	// another version's partial download, even if the sizes happen to match.
	id := fmt.Sprintf("%s\n%s\n%d\n%s\n%d\n%s", s.Platform, s.Release.Version, s.Asset.ID, s.Asset.BrowserDownloadURL, s.Asset.Size, s.Asset.Digest)
	ext := ".zip"
	if runtime.GOOS == "darwin" {
		ext = ".dmg"
	}
	return filepath.Join(dir, fmt.Sprintf("LeviLauncher-%x%s", sha256.Sum256([]byte(id)), ext))
}

func (s stagedDownload) verify(path string) (string, error) {
	fi, err := os.Lstat(path)
	if err != nil {
		return "", err
	}
	if !fi.Mode().IsRegular() || s.Asset.Size <= 0 || fi.Size() != s.Asset.Size {
		return "", errors.New("installer size mismatch")
	}
	hash, err := calculateSHA256(path)
	if err != nil {
		return "", err
	}
	if s.SHA256 != "" && !strings.EqualFold(hash, s.SHA256) {
		return "", errors.New("cached installer changed")
	}
	if d := s.Asset.Digest; d != "" && !strings.EqualFold(d, "sha256:"+hash) {
		return "", errors.New("installer digest mismatch")
	}
	return hash, nil
}

func readStage(dir, current string, acceptBeta bool) (stagedDownload, bool) {
	var s stagedDownload
	raw, err := os.ReadFile(filepath.Join(dir, "ready.json"))
	if err != nil || json.Unmarshal(raw, &s) != nil || s.Platform != runtime.GOOS+"-"+runtime.GOARCH || len(s.SHA256) != 64 || (s.Release.IsBeta && !acceptBeta) {
		return stagedDownload{}, false
	}
	cur, e1 := semver.NewVersion(current)
	next, e2 := semver.NewVersion(s.Release.Version)
	if e1 != nil || e2 != nil || !next.GreaterThan(cur) {
		return stagedDownload{}, false
	}
	if _, err := s.verify(s.path(dir)); err != nil {
		return stagedDownload{}, false
	}
	s.Release.IsUpdate = true
	s.Release.Ready = true
	return s, true
}

func DownloadedUpdate() types.CheckUpdate {
	s, _ := readStage(apppath.UpdatesDir(), GetAppVersion(), getAcceptBeta())
	return s.Release
}

func (s stagedDownload) download(ctx context.Context, dir string, urls []string) error {
	dest := s.path(dir)
	sink := eventsink.From(ctx)
	// With no publisher digest, size alone cannot establish that a previously
	// completed file is unchanged. Require its recorded local hash too.
	if s.Asset.Digest == "" {
		var prior stagedDownload
		raw, _ := os.ReadFile(filepath.Join(dir, "ready.json"))
		if json.Unmarshal(raw, &prior) == nil && prior.path(dir) == dest && len(prior.SHA256) == 64 {
			s.SHA256 = prior.SHA256
		}
	}
	hash, err := s.verify(dest)
	if err == nil && s.Asset.Digest == "" && s.SHA256 == "" {
		err = errors.New("missing cached installer hash")
	}
	if err != nil {
		for _, url := range urls {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			requestCtx, cancel := context.WithTimeout(ctx, updateDownloadTimeout)
			err = downloader.Download(requestCtx, url, dest, downloader.SyncOptions{
				ExpectedSize: s.Asset.Size,
				Verify: func(path string) error {
					var verifyErr error
					hash, verifyErr = s.verify(path)
					return verifyErr
				},
				Status: func(status string) {
					if status == "started" {
						status = "downloading"
					}
					sink.Emit(EventAppUpdateStatus, status)
				},
				Progress: func(p downloader.DownloadProgress) {
					sink.Emit(EventAppUpdateProgress, AppUpdateProgress{Phase: "download", Downloaded: p.Downloaded, Total: s.Asset.Size})
				},
			})
			cancel()
			if err == nil || errors.Is(err, downloader.ErrBusy) {
				break
			}
		}
		if err != nil {
			return err
		}
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	s.SHA256 = hash
	payload, err := json.Marshal(s)
	if err != nil {
		return err
	}
	if err = fsx.WriteFileAtomic(filepath.Join(dir, "ready.json"), payload, 0600); err != nil {
		return err
	}
	sink.Emit(EventAppUpdateProgress, AppUpdateProgress{Phase: "download", Downloaded: s.Asset.Size, Total: s.Asset.Size})
	sink.Emit(EventAppUpdateStatus, "downloaded")
	return nil
}
