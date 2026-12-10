package utils

import "testing"

func TestIsMainlandChina(t *testing.T) {
	for _, tc := range []struct {
		name    string
		tz      string
		locales []string
		want    bool
	}{
		{"Shanghai, English", "Asia/Shanghai", []string{"en_US.UTF-8"}, true},
		{"Urumqi", "Asia/Urumqi", nil, true},
		{"Chungking", "asia/chungking", nil, true},
		{"Harbin", "Asia/Harbin", nil, true},
		{"Chongqing", "Asia/Chongqing", nil, true},
		{"PRC", "PRC", nil, true},
		// Windows: the time zone alone is enough (OR, not AND).
		{"Windows China time, English UI", "China Standard Time", []string{"en-US", "en-US"}, true},
		{"Windows US time, zh-CN format", "Pacific Standard Time", []string{"en-US", "zh-CN"}, true},
		{"Windows US time, zh-CN UI", "Pacific Standard Time", []string{"zh-CN"}, true},
		{"region CN, any language", "America/New_York", []string{"en_CN"}, true},
		{"script and region", "", []string{"zh-Hans-CN"}, true},
		{"bare zh", "Europe/Berlin", []string{"zh"}, true},
		{"bare zh with encoding", "", []string{"zh.UTF-8"}, true},
		{"Taiwan", "Asia/Taipei", []string{"zh_TW.UTF-8", "zh-Hant-TW"}, false},
		{"Hong Kong", "Asia/Hong_Kong", []string{"zh_HK"}, false},
		{"zh-Hans without region", "Asia/Singapore", []string{"zh-Hans"}, false},
		{"Singapore Chinese", "Asia/Singapore", []string{"zh_SG"}, false},
		{"Taipei Standard Time", "Taipei Standard Time", []string{"zh-TW"}, false},
		{"nothing", "", nil, false},
		{"zone substring is not a zone", "Asia/Shanghai2", nil, false},
	} {
		if got := IsMainlandChina(tc.tz, tc.locales); got != tc.want {
			t.Errorf("%s: IsMainlandChina(%q, %q) = %v, want %v", tc.name, tc.tz, tc.locales, got, tc.want)
		}
	}
}

func TestZoneFromPath(t *testing.T) {
	for in, want := range map[string]string{
		"/var/db/timezone/zoneinfo/Asia/Shanghai": "Asia/Shanghai",
		"/usr/share/zoneinfo/PRC":                 "PRC",
		"Asia/Shanghai":                           "Asia/Shanghai",
	} {
		if got := zoneFromPath(in); got != want {
			t.Errorf("zoneFromPath(%q) = %q, want %q", in, got, want)
		}
	}
}
