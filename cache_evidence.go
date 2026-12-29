package main

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"

	"github.com/zkevindev/DiskKite/internal/scan"
)

var commitName = regexp.MustCompile("^[0-9a-f]{40}$")

func cursorVersion(home string) string {
	var files []string
	switch runtime.GOOS {
	case "darwin":
		for _, p := range []string{"/Applications", filepath.Join(home, "Applications")} {
			files = append(files, filepath.Join(p, "Cursor.app/Contents/Resources/app/product.json"))
		}
	case "linux":
		files = []string{"/opt/Cursor/resources/app/product.json", "/usr/share/cursor/resources/app/product.json"}
	case "windows":
		files = []string{filepath.Join(home, "AppData/Local/Programs/cursor/resources/app/product.json")}
	}
	version := ""
	for _, f := range files {
		if _, err := os.Lstat(f); os.IsNotExist(err) {
			continue
		}
		data, err := smallFile(f, 4<<20)
		var meta struct{ Commit string }
		if err != nil || json.Unmarshal(data, &meta) != nil || !commitName.MatchString(meta.Commit) || version != "" && version != meta.Commit {
			return ""
		}
		version = meta.Commit
	}
	return version
}

func scanCursorCommits(ctx context.Context, root string, protected func(string) bool) ([]ideCacheTicket, int) {
	if scan.CheckPath(root) != nil {
		return nil, 1
	}
	dirs, e := os.ReadDir(root)
	if e != nil {
		return nil, 1
	}
	var result []ideCacheTicket
	warnings := 0
	for _, dir := range dirs {
		if ctx.Err() != nil {
			break
		}
		if !dir.IsDir() {
			continue
		}
		name := dir.Name()
		label := name
		if commitName.MatchString(name) {
			label = name[:7]
		}
		t, ok, w := inspectIDEDir(ctx, "Cursor", "Cursor · "+label, "CachedData", filepath.Join(root, name), true, "按编辑器版本核对", protected)
		warnings += w
		if ok {
			result = append(result, t)
		}
	}
	return result, warnings
}

type browserReferences struct {
	required map[string]bool
	clients  []string
	partial  bool
}

func playwrightReferences(ctx context.Context, home string) browserReferences {
	base, _ := ideBaseDirs(home, runtime.GOOS)
	links := filepath.Join(base, "ms-playwright", ".links")
	refs := browserReferences{required: map[string]bool{}}
	if _, err := os.Lstat(links); os.IsNotExist(err) {
		return refs
	}
	if scan.CheckPath(links) != nil {
		refs.partial = true
		return refs
	}
	entries, err := os.ReadDir(links)
	if err != nil || len(entries) > 512 {
		refs.partial = true
		return refs
	}
	for _, entry := range entries {
		if ctx.Err() != nil {
			refs.partial = true
			break
		}
		if strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		raw, err := smallFile(filepath.Join(links, entry.Name()), 4096)
		root := strings.TrimSpace(string(raw))
		if err != nil || !filepath.IsAbs(root) || filepath.Clean(root) != root || strings.HasPrefix(root, "\\\\") {
			refs.partial = true
			continue
		}
		if _, err := os.Lstat(root); os.IsNotExist(err) {
			continue
		}
		refs.clients = append(refs.clients, root)
		raw, err = smallFile(filepath.Join(root, "browsers.json"), 256<<10)
		var manifest struct {
			Browsers []struct {
				Name, Revision    string
				RevisionOverrides map[string]string
			}
		}
		if err != nil || json.Unmarshal(raw, &manifest) != nil || len(manifest.Browsers) == 0 {
			refs.partial = true
			continue
		}
		for _, b := range manifest.Browsers {
			if b.Name == "" || b.Revision == "" {
				refs.partial = true
				continue
			}
			name := strings.ReplaceAll(b.Name, "-", "_") + "-"
			refs.required[name+b.Revision] = true
			for _, rev := range b.RevisionOverrides {
				refs.required[name+rev] = true
			}
		}
	}
	return refs
}

type ideEvidence struct {
	cursor string
	pw     browserReferences
}

func currentIDE(ctx context.Context, home string) ideEvidence {
	return ideEvidence{cursorVersion(home), playwrightReferences(ctx, home)}
}
func (e ideEvidence) grade(i *IDECacheItem) string {
	if !i.Eligible {
		return keep
	}
	base := filepath.Base(i.Path)
	switch {
	case i.Category == "Playwright":
		if e.pw.required[base] || e.pw.partial {
			i.Eligible = false
			i.Reason = "Playwright 已安装客户端引用此版本"
			if !e.pw.required[base] {
				i.Reason = "无法完整核对 Playwright 客户端，保留浏览器"
			}
			return keep
		}
	case i.Category == "Cursor" && filepath.Base(filepath.Dir(i.Path)) == "CachedData":
		if e.cursor == "" || !commitName.MatchString(base) || base == e.cursor {
			i.Eligible = false
			i.Reason = "编辑器版本未核实，已保护"
			if base == e.cursor && base != "" {
				i.Reason = "当前 Cursor 版本，已保护"
			}
			return keep
		}
		i.Reason = "当前 Cursor " + e.cursor[:7] + " · 其他版本的编译缓存，可重建"
		return recommended
	case strings.Contains(filepath.ToSlash(i.Path), "/User/workspaceStorage/"):
		i.Eligible = false
		i.Reason = "工作区状态可能包含恢复数据，已保护"
		return keep
	}
	if ideCost(i) != "" && oldCache(i.ModifiedAt) {
		return recommended
	}
	return review
}

func geminiUpdates(ctx context.Context, root string) ([]aiModelTicket, int) {
	if runtime.GOOS != "darwin" || scan.CheckPath(root) != nil {
		return nil, 0
	}
	dirs, err := os.ReadDir(root)
	if err != nil {
		return nil, 1
	}
	var list []aiModelTicket
	warnings := 0
	for _, d := range dirs {
		if ctx.Err() != nil {
			break
		}
		if !d.IsDir() {
			continue
		}
		p := filepath.Join(root, d.Name(), "update.dmg")
		t, ok, w := inspectAIFile(ctx, "agent-cache", "Gemini", "Gemini 更新包 "+d.Name(), "独立更新镜像", p, true, "核对版本与挂载状态")
		warnings += w
		if ok {
			list = append(list, t)
		}
	}
	return list, warnings
}

func installedGemini(ctx context.Context, home string) string {
	if runtime.GOOS != "darwin" {
		return ""
	}
	v := ""
	for _, dir := range []string{"/Applications", filepath.Join(home, "Applications")} {
		p := filepath.Join(dir, "Gemini.app/Contents/Info.plist")
		if _, err := os.Lstat(p); os.IsNotExist(err) {
			continue
		}
		if scan.CheckPath(p) != nil || v != "" {
			return ""
		}
		read := func(key string) string {
			raw, err := exec.CommandContext(ctx, "/usr/bin/plutil", "-extract", key, "raw", p).Output()
			if err != nil {
				return ""
			}
			return strings.TrimSpace(string(raw))
		}
		if read("CFBundleIdentifier") != "com.google.GeminiMacOS" {
			return ""
		}
		v = read("CFBundleShortVersionString")
	}
	return v
}
func gradeGemini(i *AIModelItem, installed string, mounted map[string]bool) string {
	version := filepath.Base(filepath.Dir(i.Path))
	cmp, ok := numericCompare(installed, version)
	switch {
	case mounted == nil || mounted[i.Path]:
		i.Reason = "更新镜像已挂载或状态未知"
	case !ok:
		i.Reason = "无法确认 Gemini 安装版本"
	case cmp < 0:
		i.Reason = "尚有更新版本待安装 · " + version
	default:
		i.Reason = "已安装 Gemini " + installed + " · 更新包 " + version + "，仅移除镜像"
		return recommended
	}
	i.Eligible = false
	return keep
}

// A temporary marketplace or plugin directory may contain real checkouts.
func nestedRepository(ctx context.Context, root string) bool {
	seen := 0
	err := filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		seen++
		if err != nil || ctx.Err() != nil || seen > 50000 || d.Name() == ".git" {
			return unverified
		}
		return nil
	})
	return err != nil
}
