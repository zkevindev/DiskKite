// Package rules recognizes file layouts. Matching a rule never authorizes removal.
package rules

import (
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

var (
	shard       = regexp.MustCompile(`^[0-9a-f]{2}$`)
	goArtifact  = regexp.MustCompile(`^[0-9a-f]{64}-[ad]$`)
	brewArchive = regexp.MustCompile(`^[0-9a-f]{64}--.+\.(tar\.(gz|xz|bz2|zst)|zip|dmg|pkg|bottle\.gz)$`)
	npmFile     = regexp.MustCompile(`^(content-v2/sha512/([0-9a-f]{2}/){2}[0-9a-f]{124}|index-v5/([0-9a-f]{2}/){2}[0-9a-f]{60})$`)
	npmDir      = regexp.MustCompile(`^(content-v2|content-v2/sha512|index-v5)(/[0-9a-f]{2}){0,2}$`)
)

// Only explicitly recognised files are candidates. Directory names alone
// never grant permission to recursively remove their contents.
func CacheEntry(kind, relative string, directory bool, mode uint16) bool {
	switch kind {
	case "brew":
		return !directory && !strings.Contains(relative, "/") && brewArchive.MatchString(relative)
	case "npm":
		if directory {
			return npmDir.MatchString(relative)
		}
		return npmFile.MatchString(relative)
	case "go", "temp":
		part, rest, found := strings.Cut(relative, "/")
		if !shard.MatchString(part) {
			return false
		}
		if !found {
			return directory
		}
		key, child, nested := strings.Cut(rest, "/")
		if !goArtifact.MatchString(key) || !strings.HasPrefix(key, part) {
			return false
		}
		if !nested {
			return !directory || strings.HasSuffix(key, "-d")
		}
		return !directory && strings.HasSuffix(key, "-d") && !strings.Contains(child, "/") &&
			!strings.HasPrefix(child, ".") && mode&0111 != 0
	}
	return false
}

const (
	WechatRoot = "Library/Containers/com.tencent.xinWeChat"
	WecomRoot  = "Library/Containers/com.tencent.WeWorkMac"
	OldLog     = "历史日志"
	CodeCache  = "网页编译缓存"
	WebCache   = "网页资源缓存"
	Archive    = "安装包缓存"
)

var (
	wechatLogName  = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_-]*_[0-9]{8}\.(xlog|clog)$`)
	archiveLogName = regexp.MustCompile(`(?i)^[^/]+\.(log|log\.[0-9]+)(\.gz)?$`)
	chromiumName   = regexp.MustCompile(`^[a-f0-9]{16}_[01]$`)
	chromiumDir    = regexp.MustCompile(`^(?:[^/]+/){0,4}(Code Cache/(js|wasm)|Cache/Cache_Data)$`)
)

type Root struct {
	Anchor, Base string
	Depth        int
	Kind         string
}

func (r Root) Classify(path string) (string, int) {
	rel, err := filepath.Rel(r.Base, path)
	if err != nil || !filepath.IsLocal(rel) || rel == "." || filepath.Clean(path) != path {
		return "", 0
	}
	rel = filepath.ToSlash(rel)
	if strings.Count(rel, "/") > r.Depth {
		return "", 0
	}
	for _, part := range strings.Split(rel, "/") {
		if strings.HasPrefix(part, ".") || strings.HasSuffix(strings.ToLower(part), ".app") {
			return "", 0
		}
	}
	name := filepath.Base(rel)
	switch r.Kind {
	case "chatLog":
		if wechatLogName.MatchString(name) {
			return OldLog, 7
		}
	case "log":
		if archiveLogName.MatchString(name) {
			return OldLog, 14
		}
	case "brew":
		if brewArchive.MatchString(name) {
			return Archive, 7
		}
	case "web":
		dir := filepath.ToSlash(filepath.Dir(rel))
		if !chromiumName.MatchString(name) || !chromiumDir.MatchString(dir) {
			return "", 0
		}
		for _, part := range strings.Split(dir, "/") {
			switch strings.ToLower(part) {
			case "service worker", "cachestorage", "indexeddb", "databases", "local storage", "session storage", "xwechat_files", "mmkv", "blob_storage":
				return "", 0
			}
		}
		if strings.HasSuffix(dir, "Cache/Cache_Data") {
			return WebCache, 7
		}
		return CodeCache, 7
	}
	return "", 0
}

// Expired compares filesystem and scan times at the same millisecond precision.
func Expired(modifiedAt int64, now time.Time, days int) bool {
	return days > 0 && modifiedAt > 0 && modifiedAt <= now.Add(-time.Duration(days)*24*time.Hour).UnixMilli()
}
