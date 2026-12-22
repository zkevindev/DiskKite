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

func TestDeveloperCacheFilesOnly(t *testing.T) {
	key := "abcde" + strings.Repeat("0", 51)
	shard := "a/b/c/d/e/"
	wheel := "wheels/12/34/56/" + strings.Repeat("a", 50) + "/"
	for _, tc := range []struct {
		kind, name string
		ok         bool
	}{
		{"pip", "http-v2/" + shard + key + ".body", true},
		{"pip", "http/" + shard + key, true},
		{"pip", "http-v2/" + shard + key, false},
		{"pip", "http-v2/0/b/c/d/e/" + key + ".body", false},
		{"pip", "http/" + shard + key + ".body", false},
		{"pip", wheel + "package-1.0-py3-none-any.whl", true},
		{"pip", wheel + "origin.json", false},
		{"pip", "wheels/source.whl", false},
		{"gradle", strings.Repeat("e", 32), true},
		{"gradle", "build-cache-1.lock", false},
		{"gradle", "modules-2/" + strings.Repeat("e", 32), false},
		{"xcode", "7KSMP4M2/Foundation-3JHLBPQ4.pcm", true},
		{"xcode", "SwiftUI-B23456789.swiftmodule", true},
		{"xcode", "Project/MyModule.swiftmodule", false},
		{"xcode", "../Foundation-3JHLBPQ4.pcm", false},
		{"pnpm", "v3/files/ab/" + strings.Repeat("c", 126) + "-exec", true},
		{"pnpm", "v10/files/01/" + strings.Repeat("f", 64), true},
		{"pnpm", "v3/metadata/pkg.json", false},
		{"uv", "wheels-v3/pypi/foo/foo-1.0-py3-none-any.whl", true},
		{"uv", "simple-v15/pypi/requests.rkyv", true},
		{"uv", "sdists-v6/pypi/bar/bar-1.0.tar.gz", true},
		{"uv", "wheels-v3/.hidden/foo-1.0.whl", false},
		{"uv", "CACHEDIR.TAG", false},
		{"bun", "lodash@4.17.21@@@1/package.json", true},
		{"bun", "@types/node@22.0.0/index.d.ts", true},
		{"bun", "@types/node@22.0.0/.env", false},
		{"bun", "global-config.toml", false},
		{"cargo", "index.crates.io-6f17d22bba15001f/serde-1.0.210.crate", true},
		{"cargo", "index.crates.io-6f17d22bba15001f/credentials.toml", false},
		{"cargo", "serde-1.0.210.crate", false},
		{"cocoapods", "Release/Alamofire/0123456789abcdef0123456789abcdef-12345/Source/Session.swift", true},
		{"cocoapods", "Release/Alamofire/.git/config", false},
		{"cocoapods", "search_index.json", false},
	} {
		if CacheEntry(tc.kind, tc.name, false, 0600) != tc.ok || CacheEntry(tc.kind, tc.name, true, 0700) {
			t.Fatal(tc)
		}
	}
}
