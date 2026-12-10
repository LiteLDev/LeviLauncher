package cli

import (
	"bufio"
	"context"
	"strings"

	"github.com/liteldev/LeviLauncher/internal/pkgmgr"
)

// confirmHooks asks, once for all the packages, whether to run the hook
// commands that need a confirmation, as lip does (protocol/lip-workspace.md,
// "Confirming hook commands"): it lists each package with its commands, and
// answers yes without asking under --yes or when it cannot prompt. No skips
// those packages' hook commands; the operation goes on.
func (c *Ctx) confirmHooks(_ context.Context, packages []pkgmgr.HookConfirmation) (bool, error) {
	c.errf("These packages run hook commands:\n")
	for _, p := range packages {
		action := "install"
		if p.Uninstall {
			action = "uninstall"
		}
		c.errf("  %s %s (%s)\n", p.Identity, p.Version, action)
		for _, cmd := range p.Commands {
			c.errf("    %s\n", cmd)
		}
	}
	if c.G.Yes || !c.CanPrompt() {
		return true, nil
	}
	c.errf("Run these hook commands? (--no-hooks skips them; 'config set run-hooks off' always does) [y/N] ")
	if c.in == nil {
		c.in = bufio.NewReader(c.Stdin)
	}
	line, _ := c.in.ReadString('\n')
	switch strings.ToLower(strings.TrimSpace(line)) {
	case "y", "yes":
		return true, nil
	}
	c.Warn("skipping the hook commands of these packages")
	return false, nil
}
