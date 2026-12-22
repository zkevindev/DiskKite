package main

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

// The list is cheap to build. No other application's data is scanned when
// a user selects one bundle.
func (d *Disk) Applications() []Location {
	apps := []Location{}
	for _, root := range []string{"/Applications", filepath.Join(d.home, "Applications")} {
		if localDirectory(root, d.device) != nil {
			continue
		}
		entries, err := os.ReadDir(root)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if !e.IsDir() || !strings.HasSuffix(e.Name(), ".app") || strings.HasPrefix(e.Name(), ".") {
				continue
			}
			path := filepath.Join(root, e.Name())
			if localDirectory(path, d.device) == nil {
				apps = append(apps, Location{strings.TrimSuffix(e.Name(), ".app"), path})
			}
		}
	}
	sort.SliceStable(apps, func(i, j int) bool { return strings.ToLower(apps[i].Name) < strings.ToLower(apps[j].Name) })
	return apps
}

var bundleIdentifier = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_-]*(\.[A-Za-z0-9_-]+)+$`)

// Read the application's own declared groups. Using the developer's team
// prefix alone would also include data from unrelated apps by that team.
func applicationGroups(plist []byte) ([]string, error) {
	if len(bytes.TrimSpace(plist)) == 0 {
		return nil, nil
	}
	var doc struct {
		Dict struct {
			Entries []struct {
				XMLName xml.Name
				Text    string   `xml:",chardata"`
				Values  []string `xml:"string"`
			} `xml:",any"`
		} `xml:"dict"`
	}
	if err := xml.Unmarshal(plist, &doc); err != nil {
		return nil, err
	}
	for i, e := range doc.Dict.Entries {
		if e.XMLName.Local == "key" && e.Text == "com.apple.security.application-groups" {
			if i+1 >= len(doc.Dict.Entries) || doc.Dict.Entries[i+1].XMLName.Local != "array" {
				return nil, errors.New("无效的共享容器声明")
			}
			return doc.Dict.Entries[i+1].Values, nil
		}
	}
	return nil, nil
}

type appPart struct {
	path, label, kind string
}

func appParts(home, app, id string, groups []string) ([]appPart, int) {
	parts := []appPart{{app, "应用本体", "binary"}}
	warnings := 0
	lib := filepath.Join(home, "Library")
	containers := filepath.Join(lib, "Containers")
	if id != "" {
		entries, err := os.ReadDir(containers)
		if err != nil && !os.IsNotExist(err) {
			warnings++
		}
		for _, e := range entries {
			name := e.Name()
			if name == id {
				parts = append(parts, appPart{filepath.Join(containers, name), "应用容器", "data"})
				continue
			}
			// Some extensions prefix their bundle ID with a ten-character team ID.
			base := name
			if team, rest, found := strings.Cut(name, "."); found && len(team) == 10 && strings.HasPrefix(rest, id+".") {
				base = rest
			}
			if strings.HasPrefix(base, id+".") && e.IsDir() {
				parts = append(parts, appPart{filepath.Join(containers, name), "扩展容器", "data"})
			}
		}
	}
	for _, group := range groups {
		if bundleIdentifier.MatchString(group) {
			parts = append(parts, appPart{filepath.Join(lib, "Group Containers", group), "共享容器", "shared"})
		}
	}
	stem := strings.TrimSuffix(filepath.Base(app), ".app")
	for _, name := range []string{id, stem} {
		if name == "" || name == "." || name == ".." {
			continue
		}
		for _, area := range [][2]string{
			{"Application Support", "应用支持"}, {"Caches", "缓存"}, {"Logs", "日志"},
			{"HTTPStorages", "网络存储"}, {"WebKit", "网页数据"},
		} {
			parts = append(parts, appPart{filepath.Join(lib, area[0], name), area[1], "data"})
		}
	}
	return parts, warnings
}

func bundleValue(ctx context.Context, app, key string) string {
	info := filepath.Join(app, "Contents", "Info.plist")
	if canonical, err := filepath.EvalSymlinks(info); err == nil && canonical == info {
		if st, err := os.Lstat(info); err == nil && st.Mode().IsRegular() {
			raw, err := exec.CommandContext(ctx, "/usr/bin/plutil", "-extract", key, "raw", "-o", "-", info).Output()
			if err == nil {
				return strings.TrimSpace(string(raw))
			}
		}
	}
	return ""
}

func appIdentifier(ctx context.Context, app string) string {
	id := bundleValue(ctx, app, "CFBundleIdentifier")
	if !bundleIdentifier.MatchString(id) {
		return ""
	}
	return id
}

func (d *Disk) AnalyzeApp(ctx context.Context, app string) (Breakdown, error) {
	version := d.beginReview()
	result, err := d.appFootprint(ctx, app)
	if err != nil {
		return Breakdown{}, err
	}
	return d.assess(ctx, version, result)
}

// Growth comparisons must not issue cleanup tickets or invalidate an open review.
func (d *Disk) appFootprint(ctx context.Context, app string) (Breakdown, error) {
	var selected bool
	for _, loc := range d.Applications() {
		if loc.Path == app {
			selected = true
			break
		}
	}
	if !selected {
		return Breakdown{}, errors.New("请选择本机已安装的应用")
	}
	ctx, cancel := context.WithTimeout(ctx, 4*time.Minute)
	defer cancel()
	usage := &AppUsage{}
	result := Breakdown{App: usage, Items: []Directory{}}
	usage.BundleID = appIdentifier(ctx, app)
	if usage.BundleID == "" {
		result.Warnings++
	}
	entitlements, err := exec.CommandContext(ctx, "/usr/bin/codesign", "--display", "--entitlements", "-", "--xml", app).Output()
	groups, parseErr := applicationGroups(entitlements)
	if err != nil || parseErr != nil {
		result.Warnings++
		groups = nil
	}
	if raw, err := exec.CommandContext(ctx, "/usr/bin/mdls", "-raw", "-name", "kMDItemLastUsedDate", app).Output(); err == nil {
		if last, err := time.Parse("2006-01-02 15:04:05 -0700", strings.TrimSpace(string(raw))); err == nil {
			usage.LastUsedAt = last.UnixMilli()
		}
	}
	parts, warnings := appParts(d.home, app, usage.BundleID, groups)
	result.Warnings += warnings
	if err := measureApp(ctx, &result, parts, d.device); err != nil {
		return Breakdown{}, err
	}
	return result, nil
}

// Pass disjoint roots to a single du so a hard link contributes only once.
// The resulting rows can be opened for analysis but are never cleanup plans.
func measureApp(ctx context.Context, result *Breakdown, parts []appPart, device int32) error {
	args := []string{"-x", "-k", "-s"}
	pending := map[string]appPart{}
	seen := map[uint64]bool{}
	for _, p := range parts {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err := localDirectory(p.path, device); err != nil {
			if !os.IsNotExist(err) {
				result.Warnings++
			}
			continue
		}
		var st unix.Stat_t
		if unix.Lstat(p.path, &st) != nil || st.Dev != device || st.Mode&unix.S_IFMT != unix.S_IFDIR {
			result.Warnings++
			continue
		}
		if seen[st.Ino] {
			continue
		}
		seen[st.Ino] = true
		pending[p.path] = p
		args = append(args, p.path)
	}
	if len(pending) == 0 {
		return errors.New("无法读取应用目录")
	}
	cmd := exec.CommandContext(ctx, "/usr/bin/du", args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil && len(out) == 0 {
		return errors.New("统计失败，请检查目录权限")
	}
	result.Warnings += bytes.Count(stderr.Bytes(), []byte{'\n'})
	for line := range strings.SplitSeq(string(out), "\n") {
		number, path, ok := strings.Cut(line, "\t")
		part, known := pending[path]
		kib, err := strconv.ParseInt(number, 10, 64)
		if !ok || !known || err != nil || kib < 0 {
			continue
		}
		st, err := os.Lstat(path)
		if err != nil || !st.IsDir() {
			continue
		}
		delete(pending, path)
		size := kib * 1024
		switch part.kind {
		case "binary":
			result.App.Binary += size
		case "shared":
			result.App.Shared += size
		default:
			result.App.Data += size
		}
		result.Bytes += size
		result.Items = append(result.Items, Directory{
			Name: part.label + " · " + filepath.Base(path), Path: path, Bytes: size, Folder: true,
			ModifiedAt: st.ModTime().UnixMilli(), Category: part.kind,
		})
	}
	result.Warnings += len(pending)
	if len(result.Items) == 0 {
		return errors.New("无法读取应用占用")
	}
	sort.SliceStable(result.Items, func(i, j int) bool { return result.Items[i].Bytes > result.Items[j].Bytes })
	return nil
}
