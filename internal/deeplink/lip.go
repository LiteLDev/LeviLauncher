package deeplink

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

// LipURL is where a user who opened a link of the server without lip learns
// how to install it.
const LipURL = "https://levimc.org/lip/"

// ErrLipNotFound is returned by HandToLip when no lip executable is found.
var ErrLipNotFound = errors.New("lip is not installed")

// lipCandidates lists, in order, where lip may be installed besides PATH:
// the install directory its Windows Installer package records, its per-user
// and per-machine defaults, and install.sh's ~/.local/bin elsewhere.
func lipCandidates() []string {
	var out []string
	if runtime.GOOS == "windows" {
		for _, dir := range lipRegistryDirs() {
			out = append(out, filepath.Join(dir, "lip.exe"))
		}
		if d := os.Getenv("LOCALAPPDATA"); d != "" {
			out = append(out, filepath.Join(d, "Programs", "lip", "lip.exe"))
		}
		if d := os.Getenv("ProgramFiles"); d != "" {
			out = append(out, filepath.Join(d, "lip", "lip.exe"))
		}
		return out
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		out = append(out, filepath.Join(home, ".local", "bin", "lip"))
	}
	out = append(out, "/usr/local/bin/lip", "/opt/homebrew/bin/lip")
	return out
}

// FindLip returns the path of the lip executable: the first lip on PATH,
// else the first of its usual install locations that is a regular file.
func FindLip() (string, error) {
	if p, err := exec.LookPath("lip"); err == nil {
		if abs, err := filepath.Abs(p); err == nil {
			return abs, nil
		}
		return p, nil
	}
	for _, p := range lipCandidates() {
		if fi, err := os.Stat(p); err == nil && fi.Mode().IsRegular() {
			return p, nil
		}
	}
	return "", ErrLipNotFound
}

// startLip starts lip with --uri and the link, in a console of its own, and
// does not wait for it. A variable so tests can replace it.
var startLip = func(lip, link string) error {
	cmd, err := lipCommand(lip, link)
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

// findLip is FindLip, replaceable in tests.
var findLip = FindLip

// HandToLip hands a link of the server to lip (`lip --uri <link>`), which
// installs server packages; the launcher only installs those of the client.
// It returns ErrLipNotFound when lip is not installed; the caller then tells
// the user to install it.
func HandToLip(r Request) error {
	lip, err := findLip()
	if err != nil {
		return err
	}
	return startLip(lip, r.String())
}
