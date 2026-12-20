//go:build darwin

package pkgmgr

import (
	"bytes"
	"context"
	"strings"

	"github.com/LiteLDev/lip/sdk/go/host"
	"github.com/liteldev/LeviLauncher/internal/gameruntime"
)

type unixHookRunner struct{}

func (unixHookRunner) Run(ctx context.Context, directory, command string, _ map[string]string, output host.Reporter) (int, error) {
	var buf bytes.Buffer
	err := gameruntime.RunHook(ctx, directory, command, &buf)
	if output != nil && buf.Len() > 0 {
		for _, line := range strings.Split(strings.TrimRight(buf.String(), "\r\n"), "\n") {
			output.Info(strings.TrimRight(line, "\r"))
		}
	}
	if err != nil {
		return 1, err
	}
	return 0, nil
}

func hostCommandRunner() host.CommandRunner {
	return unixHookRunner{}
}
