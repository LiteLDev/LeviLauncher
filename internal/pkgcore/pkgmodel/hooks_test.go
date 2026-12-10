package pkgmodel

import (
	"crypto/sha256"
	"encoding/hex"
	"testing"
)

func TestHooksHashIsJCS(t *testing.T) {
	sum := func(s string) string { h := sha256.Sum256([]byte(s)); return hex.EncodeToString(h[:]) }
	empty := `{"post_install":[],"post_uninstall":[],"pre_install":[],"pre_uninstall":[]}`
	if got := HooksHash(Hooks{}); got != sum(empty) {
		t.Fatalf("empty hooks: %s", got)
	}
	h := Hooks{PreInstall: []string{"echo \"hi\"", "a\\b\tc\u0001é<>&"}, PostUninstall: []string{"rm x"}}
	want := `{"post_install":[],"post_uninstall":["rm x"],"pre_install":["echo \"hi\"","a\\b\tc\u0001é<>&"],"pre_uninstall":[]}`
	if got := HooksHash(h); got != sum(want) {
		t.Fatalf("HooksHash = %s, want sha256 of %s", got, want)
	}
	if !IsHooksHash(HooksHash(h)) || IsHooksHash("ABC") || IsHooksHash(HooksHash(h)[:63]+"G") {
		t.Fatal("IsHooksHash")
	}
}
