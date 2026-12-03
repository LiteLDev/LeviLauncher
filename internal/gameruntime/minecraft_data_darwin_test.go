package gameruntime

import (
	"os"
	"os/user"
	"path/filepath"
	"testing"
)

const wineShellFolders = `[Software\\Microsoft\\Windows\\CurrentVersion\\Explorer\\Shell Folders] 123`

func makeRoamingDir(t *testing.T, prefix, profile string) string {
	t.Helper()
	dir := filepath.Join(prefix, "drive_c", "users", profile, "AppData", "Roaming")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	return dir
}

func writeUserRegistry(t *testing.T, prefix, contents string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(prefix, "user.reg"), []byte("WINE REGISTRY Version 2\n\n"+contents), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestRoamingAppDataUsesWineRegistryInsteadOfExistingGameData(t *testing.T) {
	prefix := t.TempDir()
	active := makeRoamingDir(t, prefix, "active")
	stale := makeRoamingDir(t, prefix, "stale")
	if err := os.Mkdir(filepath.Join(stale, "Minecraft Bedrock"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeUserRegistry(t, prefix, wineShellFolders+"\n"+`"AppData"="C:\\users\\active\\AppData\\Roaming"`)
	if got := roamingAppDataInPrefix(prefix); got != active {
		t.Fatalf("Roaming AppData = %q, want %q", got, active)
	}
}

func TestRoamingAppDataUsesRedirectedWineDrive(t *testing.T) {
	prefix := t.TempDir()
	makeRoamingDir(t, prefix, "cached")
	mapped := t.TempDir()
	roaming := filepath.Join(mapped, "数据😀")
	if err := os.Mkdir(roaming, 0o755); err != nil {
		t.Fatal(err)
	}
	dosDevices := filepath.Join(prefix, "dosdevices")
	if err := os.Mkdir(dosDevices, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(mapped, filepath.Join(dosDevices, "d:")); err != nil {
		t.Fatal(err)
	}
	want, err := filepath.EvalSymlinks(roaming)
	if err != nil {
		t.Fatal(err)
	}
	writeUserRegistry(t, prefix, wineShellFolders+"\n"+`"AppData"="C:\\users\\cached\\AppData\\Roaming"

[Software\\Microsoft\\Windows\\CurrentVersion\\Explorer\\User Shell Folders] 123
"AppData"=str(2):"D:\\\x6570\x636e\xd83d\xde00"`)
	if got := roamingAppDataInPrefix(prefix); got != want {
		t.Fatalf("Roaming AppData = %q, want %q", got, want)
	}
}

func TestRoamingAppDataFallbackRequiresAnExistingProfile(t *testing.T) {
	prefix := t.TempDir()
	if err := os.Mkdir(filepath.Join(prefix, "drive_c"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := roamingAppDataInPrefix(prefix); got != "" {
		t.Fatalf("Roaming AppData for partial prefix = %q, want empty", got)
	}
	makeRoamingDir(t, prefix, "Default")
	crossover := makeRoamingDir(t, prefix, "crossover-test-profile")
	if got := roamingAppDataInPrefix(prefix); got != crossover {
		t.Fatalf("Roaming AppData = %q, want %q", got, crossover)
	}

	makeRoamingDir(t, prefix, "another-test-profile")
	if got := roamingAppDataInPrefix(prefix); got != "" {
		t.Fatalf("ambiguous Roaming AppData = %q, want empty", got)
	}
	current, err := user.Current()
	if err != nil {
		t.Fatal(err)
	}
	active := makeRoamingDir(t, prefix, current.Username)
	if got := roamingAppDataInPrefix(prefix); got != active {
		t.Fatalf("Roaming AppData = %q, want host profile %q", got, active)
	}
}
