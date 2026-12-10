package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPlayerOptionsGetSet(t *testing.T) {
	h := newContentHarness(t)
	r := h.addGDK("Survival", "1.21.80", "Steve")
	path := filepath.Join(r.UsersRoot, "Steve", "games", "com.mojang", "minecraftpe", "options.txt")
	mustMkdir(t, filepath.Dir(path))
	if err := os.WriteFile(path, []byte("gfx_vsync:1\nmp_username:Steve\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	if code, out, errOut := h.run("player", "options", "get", "gfx_vsync", "-i", "Survival"); code != 0 || out != "1\n" {
		t.Fatalf("get = %d %q %q", code, out, errOut)
	}
	if code, out, _ := h.run("player", "options", "get", "-i", "Survival", "--json"); code != 0 || !strings.Contains(out, `"key":"mp_username"`) && !strings.Contains(out, `"key": "mp_username"`) {
		t.Fatalf("get --json = %d %q", code, out)
	}
	if code, _, errOut := h.run("player", "options", "set", "gfx_vsync=0", "new_key=x", "-i", "Survival"); code != 0 {
		t.Fatalf("set = %d %q", code, errOut)
	}
	if data, _ := os.ReadFile(path); string(data) != "gfx_vsync:0\nmp_username:Steve\nnew_key:x\n" {
		t.Fatalf("options = %q", data)
	}
	if data, _ := os.ReadFile(path + ".backup"); string(data) != "gfx_vsync:1\nmp_username:Steve\n" {
		t.Fatalf("backup = %q", data)
	}
	if code, _, _ := h.run("player", "options", "get", "missing", "-i", "Survival"); code != ExitNotFound {
		t.Fatalf("missing key exit = %d", code)
	}
	if code, _, _ := h.run("player", "options", "set", "bad", "-i", "Survival"); code != ExitUsage {
		t.Fatalf("bad assignment exit = %d", code)
	}
	if code, _, _ := h.run("player", "options", "frob", "-i", "Survival"); code != ExitUsage {
		t.Fatalf("bad action exit = %d", code)
	}
}
