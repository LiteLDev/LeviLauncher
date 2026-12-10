//go:build windows

package deeplink

import (
	"os/exec"
	"strings"
	"syscall"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// lipRegistryDirs returns the install directory that lip's Windows Installer
// package records in SOFTWARE\LiteLDev\lip (InstallDir), per user first.
func lipRegistryDirs() []string {
	var out []string
	for _, root := range []registry.Key{registry.CURRENT_USER, registry.LOCAL_MACHINE} {
		k, err := registry.OpenKey(root, `SOFTWARE\LiteLDev\lip`, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		v, _, err := k.GetStringValue("InstallDir")
		k.Close()
		if v = strings.TrimSpace(v); err == nil && v != "" {
			out = append(out, v)
		}
	}
	return out
}

// lipCommand runs lip, a console program, in a console of its own: the
// launcher has none.
func lipCommand(lip, link string) (*exec.Cmd, error) {
	cmd := exec.Command(lip, URIFlag, link)
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NEW_CONSOLE}
	return cmd, nil
}
