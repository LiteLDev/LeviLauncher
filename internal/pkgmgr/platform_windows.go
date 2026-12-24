//go:build !darwin

package pkgmgr

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"runtime"
	"strings"

	"github.com/LiteLDev/lip/sdk/go/host"
)

type defaultHookRunner struct{}

func (defaultHookRunner) Run(ctx context.Context, directory, command string, env map[string]string, output host.Reporter) (int, error) {
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		comspec := os.Getenv("ComSpec")
		if strings.TrimSpace(comspec) == "" {
			comspec = "cmd.exe"
		}
		cmd = exec.CommandContext(ctx, comspec, "/d", "/s", "/c", command)
	} else {
		cmd = exec.CommandContext(ctx, "/bin/sh", "-c", command)
	}
	cmd.Dir = directory
	if len(env) > 0 {
		merged := os.Environ()
		for k, v := range env {
			merged = append(merged, k+"="+v)
		}
		cmd.Env = merged
	}
	var buf bytes.Buffer
	cmd.Stdout = &buf
	cmd.Stderr = &buf
	err := cmd.Run()
	if output != nil && buf.Len() > 0 {
		for _, line := range strings.Split(strings.TrimRight(buf.String(), "\r\n"), "\n") {
			output.Info(strings.TrimRight(line, "\r"))
		}
	}
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			return exitErr.ExitCode(), nil
		}
		return -1, err
	}
	return 0, nil
}

func hostCommandRunner() host.CommandRunner {
	return defaultHookRunner{}
}
