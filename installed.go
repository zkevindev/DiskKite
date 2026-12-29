package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"

	"github.com/zkevindev/DiskKite/internal/scan"
)

type installedApp struct{ name, version, bundleID, display, shortName string }
type bundleIndexKey struct{}

// The list is local to one scan. A cleanup must create a fresh index after confirmation.
func withBundleIndex(ctx context.Context, home string) context.Context {
	return context.WithValue(ctx, bundleIndexKey{}, sync.OnceValue(func() []installedApp { return installedBundles(ctx, home) }))
}
func installedBundles(ctx context.Context, home string) []installedApp {
	if runtime.GOOS != "darwin" {
		return nil
	}
	var apps []installedApp
	for _, root := range []string{"/Applications", filepath.Join(home, "Applications")} {
		entries, err := os.ReadDir(root)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return nil
		}
		for _, entry := range entries {
			if ctx.Err() != nil {
				return nil
			}
			if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") || !strings.HasSuffix(entry.Name(), ".app") {
				continue
			}
			path := filepath.Join(root, entry.Name(), "Contents/Info.plist")
			if scan.CheckPath(path) != nil {
				continue
			}
			st, e := os.Stat(path)
			if e != nil || !st.Mode().IsRegular() || st.Size() > 4<<20 {
				continue
			}
			app := installedApp{name: strings.TrimSuffix(entry.Name(), ".app")}
			var meta struct{ CFBundleIdentifier, CFBundleDisplayName, CFBundleName, CFBundleShortVersionString string }
			raw, err := exec.CommandContext(ctx, "/usr/bin/plutil", "-convert", "json", "-o", "-", path).Output()
			if err == nil && json.Unmarshal(raw, &meta) == nil {
				app.version = cleanMetadata(meta.CFBundleShortVersionString)
				app.bundleID = cleanMetadata(meta.CFBundleIdentifier)
				app.display = cleanMetadata(meta.CFBundleDisplayName)
				app.shortName = cleanMetadata(meta.CFBundleName)
			}
			apps = append(apps, app)
		}
	}
	return apps
}
func cleanMetadata(value string) string {
	value = strings.TrimSpace(value)
	if len(value) > 160 || strings.ContainsAny(value, "\r\n\t/") {
		return ""
	}
	return value
}

var versionToken = regexp.MustCompile(`(?i)(?:^|[-_. ])v?([0-9]+(?:\.[0-9]+){1,4})(?:$|[-_ (])`)
var platformSuffix = regexp.MustCompile(`(?i)([-_. ](?:macos|mac|darwin|osx|universal|arm64|amd64|x64|intel|aarch64|apple|setup|installer))+$`)
var punctuation = regexp.MustCompile(`[._ ()-]+`)

func appKey(name string) string {
	name = strings.TrimSuffix(name, ".app")
	return strings.ToLower(punctuation.ReplaceAllString(name, ""))
}
func bundleMatch(ctx context.Context, home, name string) (installedApp, string) {
	get, _ := ctx.Value(bundleIndexKey{}).(func() []installedApp)
	if get == nil {
		get = func() []installedApp { return installedBundles(ctx, home) }
	}
	return matchInstaller(name, get())
}
func installerStem(name string) (string, string) {
	name = strings.TrimSuffix(name, filepath.Ext(name))
	var v string
	if pos := versionToken.FindStringSubmatchIndex(name); pos != nil {
		if suffix := name[pos[3]:]; suffix != "" && platformSuffix.ReplaceAllString(suffix, "") != "" {
			return "", ""
		}
		v = name[pos[2]:pos[3]]
		name = name[:pos[0]]
	}
	return platformSuffix.ReplaceAllString(name, ""), v
}
func matchInstaller(name string, apps []installedApp) (installedApp, string) {
	stem, v := installerStem(name)
	key := appKey(stem)
	alt := appKey(strings.TrimSuffix(stem, "Mac"))
	if len(alt) < 3 || v == "" {
		alt = key
	}
	if len(key) < 3 {
		return installedApp{}, v
	}
	var match installedApp
	for _, app := range apps {
		matches := strings.EqualFold(stem, app.bundleID)
		for _, label := range []string{app.name, app.display, app.shortName} {
			if k := appKey(label); k == key || k == alt {
				matches = true
			}
		}
		if !matches {
			continue
		}
		if match.name != "" {
			return installedApp{}, v
		}
		match = app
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
	status := fmt.Sprintf("匹配到 %s %s", app.name, app.version)
	if app.bundleID != "" {
		status += " (" + app.bundleID + ")"
	}
	if app.version == "" {
		i.Reason = status + " · 已安装版本未知"
		return review
	}
	if v != "" {
		cmp, ok := numericCompare(app.version, v)
		if !ok || cmp < 0 {
			i.Reason = status + " · 安装包可能更新"
			return review
		}
		i.Reason = status + " · 安装包 " + v + " · " + updateCost
	} else {
		i.Reason = status + " · 包版本未知，确认无需离线重装"
		return review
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
