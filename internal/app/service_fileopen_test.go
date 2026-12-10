package app

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestOpenedContentFiles(t *testing.T) {
	dir := t.TempDir()
	var files []string
	for _, name := range []string{"测试 Pack.MCPACK", "world.mcworld", "mod.mcmod", "Pack.McModPack", "addon.mcaddon", "pkg.zip", "lip.toml", "Tweaks.DLL"} {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, nil, 0600); err != nil {
			t.Fatal(err)
		}
		files = append(files, path)
	}
	for _, name := range []string{"tooth.json", "notes.txt"} {
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0600); err != nil {
			t.Fatal(err)
		}
	}

	folder := filepath.Join(dir, "MyWorld")
	if err := os.Mkdir(folder, 0700); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	args := append(append([]string{}, files...),
		folder,                           // an absolute directory is opened
		"MyWorld",                        // a relative one may be a CLI word
		filepath.Join(dir, "tooth.json"), // no longer importable
		filepath.Join(dir, "notes.txt"),
		filepath.Join(dir, "missing.mcmod"),
		"--flag.mcpack",
	)
	want := append(append([]string{}, files...), folder)
	if got := ContentFileArgs(args); !reflect.DeepEqual(got, want) {
		t.Fatalf("accepted files = %q, want %q", got, want)
	}

	t.Cleanup(func() {
		for FileOpens.TakeFiles() != nil {
		}
	})
	QueueContentFiles(args)
	QueueContentFiles([]string{files[0]})
	if got := FileOpens.TakeFiles(); !reflect.DeepEqual(got, append(want, files[0])) {
		t.Fatalf("taken files = %q, want %q", got, append(want, files[0]))
	}
	if got := FileOpens.TakeFiles(); got != nil {
		t.Fatalf("second take = %q, want nil", got)
	}
}
