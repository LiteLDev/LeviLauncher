package utils

import (
	"strings"

	"golang.org/x/sys/windows"
	winreg "golang.org/x/sys/windows/registry"
)

// systemTimeZone is the Windows time zone id, such as "China Standard Time".
func systemTimeZone() string {
	k, err := winreg.OpenKey(winreg.LOCAL_MACHINE, `SYSTEM\CurrentControlSet\Control\TimeZoneInformation`, winreg.QUERY_VALUE)
	if err != nil {
		return ""
	}
	defer k.Close()
	for _, field := range []string{"TimeZoneKeyName", "StandardName"} {
		if val, _, err := k.GetStringValue(field); err == nil && strings.TrimSpace(val) != "" {
			return val
		}
	}
	return ""
}

// systemLocales are the user's UI culture (the first preferred UI language)
// and format culture (Control Panel\International LocaleName), as lip reads
// them on Windows.
func systemLocales() []string {
	var out []string
	if langs, err := windows.GetUserPreferredUILanguages(windows.MUI_LANGUAGE_NAME); err == nil && len(langs) > 0 {
		out = append(out, langs[0])
	}
	if k, err := winreg.OpenKey(winreg.CURRENT_USER, `Control Panel\International`, winreg.QUERY_VALUE); err == nil {
		if val, _, err := k.GetStringValue("LocaleName"); err == nil {
			out = append(out, val)
		}
		k.Close()
	}
	return out
}
