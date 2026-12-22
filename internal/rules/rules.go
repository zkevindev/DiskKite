// Package rules recognizes file layouts. Matching a rule never authorizes removal.
package rules

import (
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

var (
	pipHTTP        = regexp.MustCompile(`^http(-v2)?/([0-9a-f]/){5}[0-9a-f]{56}(\.body)?$`)
	pipWheel       = regexp.MustCompile(`^wheels/([0-9a-f]{2}/){3}[0-9a-f]{50}/[A-Za-z0-9_.]+(-[A-Za-z0-9_.+!]+){4,5}\.whl$`)
	gradleEntry    = regexp.MustCompile(`^[0-9a-f]{32}$`)
	xcodeModule    = regexp.MustCompile(`^([A-Z0-9]{6,32}/[A-Za-z_][A-Za-z0-9_]*-[A-Z0-9]{6,32}\.pcm|[A-Za-z_][A-Za-z0-9_]*-[A-Z0-9]{6,32}\.swiftmodule)$`)
	pnpmFile       = regexp.MustCompile(`^v(3|10)/files/[0-9a-f]{2}/[0-9a-f]{62,128}(-[a-z]+)?$`)
	uvFile         = regexp.MustCompile(`^(wheels-v[0-9]+/.+\.(whl|rkyv|http)|sdists-v[0-9]+/.+\.(tar\.gz|zip|rkyv|http)|simple-v[0-9]+/.+\.rkyv)$`)
	bunFile        = regexp.MustCompile(`^(@[A-Za-z0-9._-]+/)?[A-Za-z0-9._-]+@[0-9][A-Za-z0-9._+-]*(@@@\d+)?/.+$`)
	cargoCrate     = regexp.MustCompile(`^[^/.][^/]*/[A-Za-z0-9_-]+-[0-9][A-Za-z0-9._+-]*\.crate$`)
	cocoapodsEntry = regexp.MustCompile(`^(Release|External)/[^/.][^/]*/[0-9a-f]{16,64}(-[0-9a-f]+)?/.+$`)
	shard          = regexp.MustCompile(`^[0-9a-f]{2}$`)
	goArtifact     = regexp.MustCompile(`^[0-9a-f]{64}-[ad]$`)
	brewArchive    = regexp.MustCompile(`^[0-9a-f]{64}--.+\.(tar\.(gz|xz|bz2|zst)|zip|dmg|pkg|bottle\.gz)$`)
	npmFile        = regexp.MustCompile(`^(content-v2/sha512/([0-9a-f]{2}/){2}[0-9a-f]{124}|index-v5/([0-9a-f]{2}/){2}[0-9a-f]{60})$`)
	npmDir         = regexp.MustCompile(`^(content-v2|content-v2/sha512|index-v5)(/[0-9a-f]{2}){0,2}$`)
)

func safeSegments(relative string) bool {
	if relative == "" || strings.HasPrefix(relative, "/") || strings.HasSuffix(relative, "/") {
		return false
	}
	for part := range strings.SplitSeq(relative, "/") {
		if part == "" || part == "." || part == ".." || strings.HasPrefix(part, ".") {
			return false
		}
	}
	return true
}

// Only explicitly recognised files are candidates. Directory names alone
// never grant permission to recursively remove their contents.
func CacheEntry(kind, relative string, directory bool, mode uint16) bool {
	switch kind {
	case "gradle":
		return !directory && gradleEntry.MatchString(relative)
	case "xcode":
		return !directory && xcodeModule.MatchString(relative)
	case "pnpm":
		return !directory && pnpmFile.MatchString(relative)
	case "uv":
		return !directory && safeSegments(relative) && uvFile.MatchString(relative)
	case "bun":
		return !directory && safeSegments(relative) && bunFile.MatchString(relative)
	case "cargo":
		return !directory && safeSegments(relative) && cargoCrate.MatchString(relative)
	case "cocoapods":
		return !directory && safeSegments(relative) && cocoapodsEntry.MatchString(relative)
	case "pip":
		if directory {
			return false
		}
		if pipWheel.MatchString(relative) {
			return true
		}
		if !pipHTTP.MatchString(relative) || strings.HasPrefix(relative, "http-v2/") != strings.HasSuffix(relative, ".body") {
			return false
		}
		// pip shards each response by the first five hexadecimal digits.
		_, rest, _ := strings.Cut(relative, "/")
		return strings.HasPrefix(rest[10:], strings.ReplaceAll(rest[:10], "/", ""))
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
