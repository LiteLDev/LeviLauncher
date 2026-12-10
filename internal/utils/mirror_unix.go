//go:build !windows

package utils

import (
	"os"
	"os/exec"
	"runtime"
	"strings"
)

var (
	readUnixTimezoneFile = func() (string, error) {
		b, err := os.ReadFile("/etc/timezone")
		return string(b), err
	}
	readUnixLocaltimeLink = func() (string, error) {
		return os.Readlink("/etc/localtime")
	}
	readDarwinAppleLocale = func() string {
		if runtime.GOOS != "darwin" {
			return ""
		}
		out, err := exec.Command("/usr/bin/defaults", "read", "-g", "AppleLocale").Output()
		if err != nil {
			return ""
		}
		return strings.TrimSpace(string(out))
	}
)

// systemTimeZone is the IANA id of the local time zone: $TZ, else
// /etc/timezone, else the target of /etc/localtime.
func systemTimeZone() string {
	if tz := strings.TrimPrefix(strings.TrimSpace(os.Getenv("TZ")), ":"); tz != "" {
		return zoneFromPath(tz)
	}
	if s, err := readUnixTimezoneFile(); err == nil && strings.TrimSpace(s) != "" {
		return strings.TrimSpace(s)
	}
	if p, err := readUnixLocaltimeLink(); err == nil {
		return zoneFromPath(p)
	}
	return ""
}

// systemLocales are LC_ALL, LC_MESSAGES and LANG, each when not empty, as
// lip reads them, and on macOS the AppleLocale (an app started from Finder
// has no LANG).
func systemLocales() []string {
	var out []string
	for _, key := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if v := strings.TrimSpace(os.Getenv(key)); v != "" {
			out = append(out, v)
		}
	}
	if v := readDarwinAppleLocale(); v != "" {
		out = append(out, v)
	}
	return out
}
