package gameoptions

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestParse(t *testing.T) {
	got := Parse([]byte("a:1\r\nnot a pair\r\nb:x:y\r\n:skip\r\n"))
	want := []Entry{{"a", "1"}, {"b", "x:y"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Parse = %+v", got)
	}
}

func TestUpdateKeepsLayout(t *testing.T) {
	in := []byte("a:1\r\nb:2\r\n")
	out, changed := Update(in, map[string]string{"b": "3", "c": "4"}, true)
	if !changed || string(out) != "a:1\r\nb:3\r\nc:4\r\n" {
		t.Fatalf("Update = %q %v", out, changed)
	}
	if _, changed := Update(in, map[string]string{"a": "1"}, true); changed {
		t.Fatal("unchanged value reported as a change")
	}
	if out, changed := Update(in, map[string]string{"z": "1"}, false); changed || string(out) != string(in) {
		t.Fatal("missing key added without addMissing")
	}
}

func TestWithoutKeepsTheOtherLines(t *testing.T) {
	got := Without([]byte("a:1\r\nb:2\r\nno pair\r\nbb:3\r\nb"), "b", "missing")
	if string(got) != "a:1\r\nno pair\r\nbb:3\r\nb" {
		t.Fatalf("Without = %q", got)
	}
}

func TestWriteSavesBackup(t *testing.T) {
	path := filepath.Join(t.TempDir(), FileName)
	if err := os.WriteFile(path, []byte("gfx_vsync:1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Write(path, map[string]string{"gfx_vsync": "0"}); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(path); string(data) != "gfx_vsync:0\n" {
		t.Fatalf("options = %q", data)
	}
	if data, _ := os.ReadFile(path + BackupSuffix); string(data) != "gfx_vsync:1\n" {
		t.Fatalf("backup = %q", data)
	}
	if err := Write(path, map[string]string{"bad:key": "1"}); err != ErrInvalidKey {
		t.Fatalf("invalid key: %v", err)
	}
	if err := Write(path, map[string]string{"k": "a\nb"}); err != ErrInvalidValue {
		t.Fatalf("invalid value: %v", err)
	}
}
