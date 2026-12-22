package rules

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCacheLayouts(t *testing.T) {
	key := strings.Repeat("a", 64)
	for _, tc := range []struct {
		kind, rel string
		match     bool
	}{
		{"go", "aa/" + key + "-d", true},
		{"go", "bb/" + key + "-d", false},
		{"go", "aa/" + key + "-d/private", false},
		{"npm", "content-v2/sha512/aa/bb/" + strings.Repeat("0", 124), true},
		{"npm", "_cacache/file", false},
		{"brew", key + "--name.tar.gz", true},
		{"brew", "sub/" + key + "--name.tar.gz", false},
	} {
		if CacheEntry(tc.kind, tc.rel, false, 0600) != tc.match {
			t.Error(tc)
		}
	}
}

func TestWebScopeAndRetention(t *testing.T) {
	rule := Root{Base: filepath.Join(t.TempDir(), "Chromium"), Kind: "web", Depth: 6}
	suffix := "Cache/Cache_Data/0123456789abcdef_0"
	for _, prefix := range []string{"../", "Default/Service Worker/", "IndexedDB/", "profile.app/", ".git/", "xwechat_files/"} {
		if kind, _ := rule.Classify(filepath.Join(rule.Base, prefix, suffix)); kind != "" {
			t.Error(prefix, kind)
		}
	}
	kind, days := rule.Classify(filepath.Join(rule.Base, "Default", suffix))
	now := time.Now()
	edge := now.Add(-7 * 24 * time.Hour).UnixMilli()
	if kind != WebCache || days != 7 || Expired(edge+1, now, days) || !Expired(edge, now, days) || Expired(0, now, days) {
		t.Fatal(kind, days)
	}
}
