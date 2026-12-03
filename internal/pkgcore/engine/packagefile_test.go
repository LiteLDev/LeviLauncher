package engine

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/liteldev/LeviLauncher/internal/pkgcore/archive"
	"github.com/liteldev/LeviLauncher/internal/pkgcore/ref"
)

func TestOpenLocalTomlFileIsAnArchiveOfOnlyLipToml(t *testing.T) {
	for _, name := range []string{"pkg.toml", "My Package.TOML"} {
		h := newHarness(t)
		h.addFile(name, "format = 4")
		r, err := ref.FromFile(h.path(name), "")
		if err != nil {
			t.Fatal(err)
		}
		a, err := newProvider(nil, nil, "", nil).Open(t.Context(), r)
		if err != nil {
			t.Fatal(err)
		}
		if a.Key != r.Target || a.PackageFile != h.path(name) {
			t.Fatalf("key %q, package file %q", a.Key, a.PackageFile)
		}
		equal(t, a.Source.Keys(), []string{"lip.toml"})
		rc, err := a.Source.Open("lip.toml")
		if err != nil {
			t.Fatal(err)
		}
		var b strings.Builder
		buf := make([]byte, 64)
		for {
			n, err := rc.Read(buf)
			b.Write(buf[:n])
			if err != nil {
				break
			}
		}
		rc.Close()
		if b.String() != "format = 4" {
			t.Fatalf("content %q", b.String())
		}
	}
}

func TestOpenLocalTomlFileMissingIsUnavailable(t *testing.T) {
	h := newHarness(t)
	r, err := ref.FromFile(h.path("missing.toml"), "")
	if err != nil {
		t.Fatal(err)
	}
	_, err = newProvider(nil, nil, "", nil).Open(t.Context(), r)
	var unavailable *archive.UnavailableError
	if !errors.As(err, &unavailable) {
		t.Fatalf("err = %v", err)
	}
}

func TestOpenLocalZipFileHasNoPackageFile(t *testing.T) {
	h := newHarness(t)
	path := h.addZip("pkg.zip", "lip.toml", "{}")
	r, err := ref.FromFile(path, "")
	if err != nil {
		t.Fatal(err)
	}
	a, err := newProvider(nil, nil, "", nil).Open(t.Context(), r)
	if err != nil {
		t.Fatal(err)
	}
	if a.PackageFile != "" {
		t.Fatalf("package file %q", a.PackageFile)
	}
}

func TestInstallFromLocalPackageFileDownloadsItsAssets(t *testing.T) {
	h := newHarness(t)
	h.addDownload("https://one.example.com/a.zip", zipOf("a.txt", "one"))
	h.addFile("a.toml", tomlFixture("lip.toml", pkgJSON("example.com/a", "1.0.0",
		`"assets": [ { "type": "zip", "urls": [ "https://one.example.com/a.zip" ],`+
			` "place": [ { "src": "a.txt", "dest": "out/a.txt" } ] } ]`)))
	h.must(h.install("a.toml"))
	if h.read("out/a.txt") != "one" {
		t.Fatal(h.read("out/a.txt"))
	}
	equal(t, single(t, h.lock()).Files, []string{"out/a.txt"})
}

func TestInstallFromLocalPackageFileWithSelfAssetFailsWithoutChanges(t *testing.T) {
	h := newHarness(t)
	h.addFile("a.toml", tomlFixture("lip.toml", pkgJSON("example.com/a", "1.0.0", selfAsset("a.txt", "a.txt"))))
	before := h.snapshot()
	err := h.install("a.toml")
	if err == nil || !strings.Contains(err.Error()+FormatError(err), "ZIP file or a folder") {
		t.Fatalf("err = %v", err)
	}
	if !reflect.DeepEqual(h.snapshot(), before) {
		t.Fatal("the workspace changed")
	}
}
