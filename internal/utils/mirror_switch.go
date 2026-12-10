package utils

import (
	"strings"

	"github.com/liteldev/LeviLauncher/internal/config"
)

// IsMirrorEnabled reports whether mirrors should be used. A value saved from
// the global mirror switch takes precedence; without one, it falls back to the
// time zone and locale based China-user detection.
func IsMirrorEnabled() bool {
	if enabled, ok := config.GetMirrorSourceOverride(); ok {
		return enabled
	}
	return detectsChinaUser()
}

// detectsChinaUser reports whether the current session appears to be used from
// mainland China, by the rule lip and LeviLauncher-Android share
// (IsMainlandChina) applied to this system's time zone and locales.
func detectsChinaUser() bool {
	return IsMainlandChina(systemTimeZone(), systemLocales())
}

// mainlandChinaTimeZones are the time zones of mainland China: the IANA ids
// and the Windows id "China Standard Time".
var mainlandChinaTimeZones = []string{
	"Asia/Shanghai", "Asia/Chongqing", "Asia/Chungking", "Asia/Harbin", "Asia/Urumqi", "PRC",
	"China Standard Time",
}

// IsMainlandChina is the region rule of the automatic mirror, the same in lip
// (protocol/config.toml.md, "Region") and LeviLauncher-Android: the time zone
// is one of mainland China (compared case-insensitively), OR one of the
// locales has the region CN (IsMainlandChinaLocale) or is the bare language
// "zh", with no region or script. Either condition is enough.
func IsMainlandChina(timeZone string, locales []string) bool {
	tz := strings.TrimSpace(timeZone)
	for _, z := range mainlandChinaTimeZones {
		if strings.EqualFold(tz, z) {
			return true
		}
	}
	for _, l := range locales {
		if IsMainlandChinaLocale(l) || isBareChinese(l) {
			return true
		}
	}
	return false
}

// isBareChinese reports whether locale is the language "zh" alone, after
// cutting an encoding (.UTF-8) or modifier (@...).
func isBareChinese(locale string) bool {
	tag := strings.TrimSpace(locale)
	tag, _, _ = strings.Cut(tag, "@")
	tag, _, _ = strings.Cut(tag, ".")
	return strings.EqualFold(tag, "zh")
}

// IsMainlandChinaLocale reports whether a POSIX/BCP-47/AppleLocale tag targets
// mainland China (region subtag CN), e.g. "zh_CN", "zh_CN.UTF-8", "en_CN",
// "zh-Hans-CN", or "zh_CN@calendar=chinese".
func IsMainlandChinaLocale(locale string) bool {
	tag := strings.TrimSpace(locale)
	tag, _, _ = strings.Cut(tag, "@")
	tag, _, _ = strings.Cut(tag, ".")
	parts := strings.FieldsFunc(tag, func(c rune) bool { return c == '_' || c == '-' })
	for i, part := range parts {
		if i == 0 {
			continue
		}
		if strings.EqualFold(part, "CN") {
			return true
		}
	}
	return false
}

// zoneFromPath returns the IANA id of a zoneinfo path such as
// /var/db/timezone/zoneinfo/Asia/Shanghai, or the text itself.
func zoneFromPath(p string) string {
	p = strings.TrimSpace(p)
	if _, after, ok := strings.Cut(p, "zoneinfo/"); ok {
		return after
	}
	return p
}
