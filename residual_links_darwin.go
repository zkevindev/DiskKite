package main

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/zkevindev/DiskKite/internal/scan"
)

var linkedAppName = regexp.MustCompile("^[\\pL\\pN][\\pL\\pN ._+-]{2,79}$")

// Only probe direct, app-specific children of the known roots. A name match
// can help locate data but cannot establish that it is disposable.
func (d *Disk) appendLinkedResidues(ctx context.Context, r *FileReport) error {
	installed := map[string]bool{}
	for _, app := range d.Applications() {
		installed[appKey(app.Name)] = true
	}
	names := map[string]string{}
	d.residuals.apps.Range(func(k, v any) bool { names[k.(string)] = v.(string); return true })
	// After a restart the listener may be gone. Require two independent hints:
	// a versioned installer and a corresponding app-named log in its dot folder.
	downloads := filepath.Join(d.home, "Downloads")
	if localDirectory(downloads, d.device) == nil {
		entries, err := os.ReadDir(downloads)
		if err != nil {
			r.Warnings++
		}
		for _, entry := range entries {
			if err := ctx.Err(); err != nil {
				return err
			}
			ext := strings.ToLower(filepath.Ext(entry.Name()))
			if (ext != ".dmg" && ext != ".pkg") || !entry.Type().IsRegular() {
				continue
			}
			name, v := installerStem(entry.Name())
			if v == "" || !linkedAppName.MatchString(name) || installed[appKey(name)] {
				continue
			}
			lower := strings.ToLower(name)
			dir := filepath.Join(d.home, "."+lower)
			if localDirectory(dir, d.device) != nil {
				continue
			}
			if _, known := names[name]; known {
				continue
			}
			if st, err := os.Lstat(filepath.Join(dir, lower+".log")); err == nil && st.Mode().IsRegular() {
				names[name] = ""
			}
		}
	}
	seen := map[string]int{}
	for i, item := range r.Items {
		seen[strings.ToLower(item.Path)] = i
	}
	add := func(app, path, kind, reason string) {
		key := strings.ToLower(path)
		if i, found := seen[key]; found {
			// A live or previously observed remnant overrides the age-only rule.
			row := &r.Items[i]
			row.Level, row.AppName, row.Reason = keep, app, reason
			return
		}
		if localDirectory(path, d.device) != nil || hasGitDir(path) {
			return
		}
		tree, err := scan.Tree(ctx, path, nil)
		if err != nil || tree.Warnings > 0 {
			r.Warnings++
			return
		}
		if tree.Bytes <= 0 {
			return
		}
		seen[key] = len(r.Items)
		r.Items = append(r.Items, FileRow{Level: keep, Kind: kind, AppName: app, Reason: reason, Path: path, Bytes: tree.Bytes, ModifiedAt: tree.LatestModifiedAt})
		r.Bytes += tree.Bytes
	}
	for name, exe := range names {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if !linkedAppName.MatchString(name) || installed[appKey(name)] {
			continue
		}
		reason := "安装包与应用日志名称匹配，可能包含曲库、设置或数据库"
		if exe != "" {
			reason = "关联残留进程，可能包含设置或数据库"
		}
		// An arbitrary app name is not sufficient evidence to walk a hidden
		// home directory. Require an app-specific regular file inside it.
		lower := strings.ToLower(name)
		hidden := filepath.Join(d.home, "."+lower)
		if localDirectory(hidden, d.device) == nil {
			for _, ext := range []string{".log", ".db", ".sqlite", ".json"} {
				if st, e := os.Lstat(filepath.Join(hidden, lower+ext)); e == nil && st.Mode().IsRegular() {
					add(name, hidden, "应用数据", reason)
					break
				}
			}
		}
		add(name, filepath.Join(d.home, "Music", name), "个人音乐", "可能包含音乐、歌词及封面，请保留个人文件")
		if exe == "" {
			continue
		}
		// Reuse declared identifiers only while the bundle is still readable.
		bundle := filepath.Dir(filepath.Dir(filepath.Dir(exe)))
		id := appIdentifier(ctx, bundle)
		for _, key := range []string{name, id} {
			if key == "" {
				continue
			}
			for _, area := range []struct{ dir, label string }{
				{"Application Support", "应用支持"}, {"Caches", "应用缓存"}, {"Logs", "应用日志"}, {"HTTPStorages", "网络存储"}, {"WebKit", "网页数据"}, {"Containers", "应用容器"},
			} {
				add(name, filepath.Join(d.home, "Library", area.dir, key), area.label, reason)
			}
		}
	}
	sort.SliceStable(r.Items, func(i, j int) bool {
		a, b := r.Items[i], r.Items[j]
		if a.Bytes == b.Bytes {
			return a.Path < b.Path
		}
		return a.Bytes > b.Bytes
	})
	r.Count = len(r.Items)
	return ctx.Err()
}
