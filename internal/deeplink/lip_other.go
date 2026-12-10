//go:build !windows

package deeplink

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

func lipRegistryDirs() []string { return nil }

// shellQuote quotes s for the POSIX shell.
func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// lipCommand runs `lip --uri <link>` in a terminal, which lip's interface
// needs: on macOS a .command file that Terminal opens, elsewhere
// x-terminal-emulator when there is one, else lip itself.
func lipCommand(lip, link string) (*exec.Cmd, error) {
	line := shellQuote(lip) + " " + URIFlag + " " + shellQuote(link)
	if runtime.GOOS == "darwin" {
		dir, err := os.MkdirTemp("", "levilauncher-lip-")
		if err != nil {
			return nil, err
		}
		script := filepath.Join(dir, "lip.command")
		body := "#!/bin/sh\nrm -rf " + shellQuote(dir) + "\nexec " + line + "\n"
		if err := os.WriteFile(script, []byte(body), 0o700); err != nil {
			return nil, err
		}
		return exec.Command("open", "-a", "Terminal", script), nil
	}
	if term, err := exec.LookPath("x-terminal-emulator"); err == nil {
		return exec.Command(term, "-e", "sh", "-c", line), nil
	}
	return exec.Command(lip, URIFlag, link), nil
}
