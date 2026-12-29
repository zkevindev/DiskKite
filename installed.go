package main

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/zkevindev/DiskKite/internal/scan"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
)

type installedApp struct{ name, version string }

var versionToken = regexp.MustCompile(`(?i)(?:^|[-_. ])v?([0-9]+(?:\.[0-9]+){1,4})(?:$|[-_ (])`)
var platformSuffix = regexp.MustCompile(`(?i)([-_. ](?:macos|mac|darwin|osx|universal|arm64|amd64|x64|intel|aarch64|apple|beta|setup|installer))+$`)
var punctuation = regexp.MustCompile(`[._ ()-]+`)

func appKey(name string) string {
	name = strings.TrimSuffix(name, ".app")
	name = strings.TrimSuffix(name, " (Beta)")
	return strings.ToLower(punctuation.ReplaceAllString(name, ""))
}
func bundleMatch(ctx context.Context, home, name string) (installedApp, string) {
	if runtime.GOOS != "darwin" {
		return installedApp{}, ""
	}
	name = strings.TrimSuffix(name, filepath.Ext(name))
	var v string
	if pos := versionToken.FindStringSubmatchIndex(name); pos != nil {
		v = name[pos[2]:pos[3]]
		name = name[:pos[0]]
	}
	stem := platformSuffix.ReplaceAllString(name, "")
	key := appKey(stem)
	alt := appKey(strings.TrimSuffix(stem, "Mac"))
	if len(alt) < 3 || v == "" {
		alt = key
	}
	if len(key) < 3 {
		return installedApp{}, v
	}
	var match installedApp
	for _, root := range []string{"/Applications", filepath.Join(home, "Applications")} {
		dirs, _ := os.ReadDir(root)
		for _, d := range dirs {
			if !d.IsDir() || !strings.HasSuffix(d.Name(), ".app") || (appKey(d.Name()) != key && appKey(d.Name()) != alt) || strings.HasPrefix(d.Name(), ".") {
				continue
			}
			plist := filepath.Join(root, d.Name(), "Contents/Info.plist")
			if scan.CheckPath(plist) != nil {
				continue
			}
			st, e := os.Stat(plist)
			if e != nil || !st.Mode().IsRegular() || st.Size() > 4<<20 {
				continue
			}
			raw, e := exec.CommandContext(ctx, "/usr/bin/plutil", "-extract", "CFBundleShortVersionString", "raw", plist).Output()
			if e != nil || len(raw) > 128 || strings.TrimSpace(string(raw)) == "" {
				continue
			}
			if match.name != "" {
				return installedApp{}, v
			}
			match = installedApp{strings.TrimSuffix(d.Name(), ".app"), strings.TrimSpace(string(raw))}
		}
	}
	return match, v
}
func numericCompare(installed, download string) (int, bool) {
	a, b := strings.Split(installed, "."), strings.Split(download, ".")
	var diff int
	for j := range max(len(a), len(b)) {
		var x, y int
		var err error
		if j < len(a) {
			x, err = strconv.Atoi(a[j])
			if err != nil || x < 0 {
				return 0, false
			}
		}
		if j < len(b) {
			y, err = strconv.Atoi(b[j])
			if err != nil || y < 0 {
				return 0, false
			}
		}
		if diff == 0 {
			if x < y {
				diff = -1
			} else if x > y {
				diff = 1
			}
		}
	}
	return diff, true
}
func installerGrade(ctx context.Context, home string, i *InstallerItem) string {
	if !i.Eligible || i.Ext != "dmg" {
		return review
	}
	app, v := bundleMatch(ctx, home, i.Name)
	if app.name == "" {
		i.Reason = "未匹配到唯一应用，请核对安装需求"
		return review
	}
	status := fmt.Sprintf("按名称匹配到 %s %s", app.name, app.version)
	if v != "" {
		cmp, ok := numericCompare(app.version, v)
		if !ok || cmp < 0 {
			i.Reason = status + " · 安装包可能更新"
			return review
		}
		i.Reason = status + " · 安装包 " + v
	} else {
		i.Reason = status + " · 包版本未知，确认无需离线重装"
	}
	return recommended
}
func updaterGrade(ctx context.Context, i *AIModelItem) string {
	// Only grade a known updater layout. A new or unknown pending update stays protected.
	root := i.Path
	var payload string
	unknown := false
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if path == root {
			return nil
		}
		rel, _ := filepath.Rel(root, path)
		if d.IsDir() {
			if rel != "pending" {
				unknown = true
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() {
			unknown = true
			return nil
		}
		switch filepath.ToSlash(rel) {
		case "pending/update-info.json", "current.blockmap", "pending/current.blockmap", "update.zip":
		default:
			if filepath.Base(filepath.Dir(path)) == "pending" && strings.HasSuffix(d.Name(), ".zip") && payload == "" {
				payload = path
			} else {
				unknown = true
			}
		}
		return nil
	})
	if err != nil || unknown || payload == "" {
		i.Reason = "更新缓存内容未验证，请确认没有待安装更新"
		return review
	}
	app, v := bundleMatch(ctx, filepath.Dir(filepath.Dir(filepath.Dir(root))), filepath.Base(payload))
	if app.name == "" || appKey(app.name) != appKey(i.Provider) || v == "" {
		i.Eligible = false
		i.Reason = "待安装版本未核实，保留更新包"
		return keep
	}
	cmp, ok := numericCompare(app.version, v)
	if !ok || cmp < 0 {
		i.Eligible = false
		i.Reason = "已安装 " + app.version + " · 待更新 " + v
		return keep
	}
	metadata := filepath.Join(root, "pending/update-info.json")
	if st, err := os.Lstat(metadata); err == nil && (!st.Mode().IsRegular() || st.Size() > 64<<10) {
		i.Reason = "更新元数据无法核实"
		return review
	}
	if meta, e := os.ReadFile(metadata); e == nil {
		var m struct {
			Version  string `json:"version"`
			FileName string `json:"fileName"`
		}
		if json.Unmarshal(meta, &m) != nil || m.Version != "" && m.Version != v || m.FileName != "" && m.FileName != filepath.Base(payload) {
			i.Reason = "更新元数据与文件名不符"
			return review
		}
	}
	if _, e := os.Lstat(filepath.Join(root, "update.zip")); !os.IsNotExist(e) {
		a, e1 := digestFile(ctx, payload)
		b, e2 := digestFile(ctx, filepath.Join(root, "update.zip"))
		if e1 != nil || e2 != nil || a != b {
			i.Reason = "两份更新包内容不同或未核实"
			return review
		}
	}
	i.Reason = fmt.Sprintf("已安装 %s %s · 缓存版本 %s", app.name, app.version, v)
	return recommended
}
