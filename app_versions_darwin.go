package main

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/zkevindev/DiskKite/internal/scan"
	"golang.org/x/sys/unix"
)

type versionState struct {
	mu         sync.Mutex
	systemRoot string
	tickets    map[string]versionTicket
	confirm    func(context.Context, []AppVersion) (bool, error)
}

func (s *versionState) applications() string {
	if s.systemRoot != "" {
		return s.systemRoot
	}
	return "/Applications"
}

type versionTicket struct {
	item            AppVersion
	stamp, retained string
}

var channelPattern = regexp.MustCompile(`(?i)(?:^|[-_. ()])(preview|beta|alpha|canary|nightly|insiders?|dev|prototype|debug|local|rc|预览版?|测试版?|内测版?|开发版?)[0-9]*(?:$|[-_. ()])`)

func appChannel(name, id, version, build string) string {
	// Reverse-DNS prefixes like dev.warp and dev.zed are not release channels.
	if idx := strings.LastIndexByte(id, '.'); idx >= 0 {
		id = id[idx+1:]
	} else {
		id = ""
	}
	for _, label := range []string{name, version, build, id} {
		if m := channelPattern.FindStringSubmatch(label); len(m) > 0 {
			return strings.ToLower(m[1])
		}
	}
	return ""
}

func appFamily(name string) string {
	return appKey(channelPattern.ReplaceAllString(name, " "))
}

func versionIdentity(ctx context.Context, p string) (team, hash string, adhoc bool) {
	data, err := exec.CommandContext(ctx, "/usr/bin/codesign", "-dvvv", p).CombinedOutput()
	if err != nil {
		return "", "", false
	}
	for line := range strings.SplitSeq(string(data), "\n") {
		if line == "Signature=adhoc" {
			adhoc = true
		}
		if v, ok := strings.CutPrefix(line, "TeamIdentifier="); ok && v != "not set" {
			team = cleanMetadata(v)
		}
		if v, ok := strings.CutPrefix(line, "CDHash="); ok {
			hash = cleanMetadata(v)
		}
	}
	return
}

func appLastUse(ctx context.Context, p string) int64 {
	raw, err := exec.CommandContext(ctx, "/usr/bin/mdls", "-raw", "-name", "kMDItemLastUsedDate", p).Output()
	if err == nil {
		if last, e := time.Parse("2006-01-02 15:04:05 -0700", strings.TrimSpace(string(raw))); e == nil {
			return last.UnixMilli()
		}
	}
	return 0
}

func localVersionFile(p string, device int32) bool {
	var st unix.Stat_t
	return scan.CheckPath(p) == nil && unix.Lstat(p, &st) == nil && st.Dev == device && st.Flags&unix.SF_DATALESS == 0 && st.Mode&unix.S_IFMT == unix.S_IFREG
}

func (d *Disk) versionBundle(ctx context.Context, p, source string) (AppVersion, bool) {
	var st unix.Stat_t
	if localDirectory(p, d.device) != nil || unix.Lstat(p, &st) != nil || strings.IndexFunc(p, unicode.IsControl) >= 0 {
		return AppVersion{}, false
	}
	v := AppVersion{Path: p, Source: source, ModifiedAt: modifiedAt(&st), Name: strings.TrimSuffix(filepath.Base(p), ".app")}
	info := filepath.Join(p, "Contents", "Info.plist")
	if st.Flags&unix.SF_DATALESS != 0 || !localVersionFile(info, d.device) {
		return v, source == "icloud"
	}
	meta, err := os.Stat(info)
	if err != nil || meta.Size() > 4<<20 {
		return v, false
	}
	var m struct{ CFBundleIdentifier, CFBundleExecutable, CFBundleDisplayName, CFBundleName, CFBundleShortVersionString, CFBundleVersion string }
	raw, err := exec.CommandContext(ctx, "/usr/bin/plutil", "-convert", "json", "-o", "-", info).Output()
	if err != nil || json.Unmarshal(raw, &m) != nil {
		// plists containing data, dates or numeric builds may not map to JSON strings.
		m.CFBundleIdentifier = bundleValue(ctx, p, "CFBundleIdentifier")
		m.CFBundleExecutable = bundleValue(ctx, p, "CFBundleExecutable")
		m.CFBundleDisplayName = bundleValue(ctx, p, "CFBundleDisplayName")
		m.CFBundleName = bundleValue(ctx, p, "CFBundleName")
		m.CFBundleShortVersionString = bundleValue(ctx, p, "CFBundleShortVersionString")
		m.CFBundleVersion = bundleValue(ctx, p, "CFBundleVersion")
	}
	if !bundleIdentifier.MatchString(m.CFBundleIdentifier) {
		return v, false
	}
	exe := m.CFBundleExecutable
	bin := filepath.Join(p, "Contents", "MacOS", exe)
	if exe == "" || filepath.Base(exe) != exe || !localVersionFile(bin, d.device) || unix.Access(bin, unix.X_OK) != nil {
		return v, false
	}
	v.BundleID = m.CFBundleIdentifier
	v.Version = cleanMetadata(m.CFBundleShortVersionString)
	v.Build = cleanMetadata(m.CFBundleVersion)
	if source == "backup" || source == "rollback" || source == "update" || strings.HasPrefix(v.Name, ".") {
		v.Name = cleanMetadata(m.CFBundleDisplayName)
		if v.Name == "" {
			v.Name = cleanMetadata(m.CFBundleName)
		}
		if v.Name == "" {
			v.Name = filepath.Base(p)
		}
	}
	v.Channel = appChannel(v.Name, v.BundleID, v.Version, v.Build)
	if v.Channel == "" {
		v.Channel = appChannel(m.CFBundleDisplayName, "", m.CFBundleName, "")
	}
	return v, true
}

// Limit discovery to application locations and conventional update/rollback
// directories. Do not descend into an app or collect arbitrary profile files.
func (d *Disk) versionInventory(ctx context.Context, systemRoot string) ([]AppVersion, []string) {
	var list []AppVersion
	var skipped []string
	seen := map[string]bool{}
	dirs := func(path string) []string {
		var st unix.Stat_t
		if ctx.Err() != nil || localDirectory(path, d.device) != nil || unix.Lstat(path, &st) != nil || st.Flags&unix.SF_DATALESS != 0 {
			return nil
		}
		entries, e := os.ReadDir(path)
		if e != nil {
			skipped = append(skipped, path)
			return nil
		}
		var out []string
		for _, f := range entries {
			if f.IsDir() {
				out = append(out, filepath.Join(path, f.Name()))
			}
		}
		return out
	}
	add := func(path, source string) {
		if seen[path] || ctx.Err() != nil {
			return
		}
		seen[path] = true
		if v, ok := d.versionBundle(ctx, path, source); ok {
			list = append(list, v)
		} else {
			skipped = append(skipped, path)
		}
	}
	var walk func(string, string, int)
	walk = func(root, source string, depth int) {
		for _, path := range dirs(root) {
			name := filepath.Base(path)
			switch {
			case strings.HasSuffix(strings.ToLower(name), ".app"):
				kind := source
				if kind == "installed" && strings.HasPrefix(name, ".") {
					kind = "hidden"
				}
				add(path, kind)
			case source == "installed" && strings.HasSuffix(name, ".previous"):
				add(path, "backup")
			case depth > 0 && !strings.HasPrefix(name, ".") && name != "Contents" && name != "node_modules":
				walk(path, source, depth-1)
			}
		}
	}
	walk(systemRoot, "installed", 2)
	walk(filepath.Join(d.home, "Applications"), "installed", 2)
	walk(filepath.Join(d.home, "Downloads"), "download", 1)
	walk(filepath.Join(d.home, "Desktop"), "desktop", 1)
	cloud := filepath.Join(d.home, "Library/Mobile Documents/com~apple~CloudDocs")
	for _, dir := range []string{"Desktop", "Downloads", "Applications"} {
		walk(filepath.Join(cloud, dir), "icloud", 1)
	}
	support := filepath.Join(d.home, "Library/Application Support")
	for _, base := range dirs(support) {
		if ctx.Err() != nil {
			break
		}
		if strings.HasSuffix(base, ".app") || strings.HasPrefix(filepath.Base(base), ".") {
			continue
		}
		for _, dir := range []string{"updates", "autoupdate", "Pending Updates"} {
			walk(filepath.Join(base, dir), "update", 1)
		}
		backups := filepath.Join(base, "Backups")
		if strings.HasSuffix(base, " Backups") {
			backups = base
		}
		for _, entry := range dirs(backups) {
			if strings.HasSuffix(entry, ".app") || strings.HasSuffix(entry, ".previous") {
				add(entry, "rollback")
				continue
			}
			if localDirectory(entry, d.device) != nil {
				continue
			}
			if localVersionFile(filepath.Join(entry, "Contents/Info.plist"), d.device) {
				add(entry, "rollback")
				continue
			}
			for _, p := range dirs(entry) {
				if filepath.Base(p) == "Previous" || strings.HasSuffix(p, ".app") || strings.HasSuffix(p, ".previous") {
					add(p, "rollback")
				}
			}
		}
	}
	return list, skipped
}

func versionCompare(a, b AppVersion) (int, bool) {
	cmp, ok := numericCompare(a.Version, b.Version)
	if !ok || cmp != 0 || a.Build == b.Build {
		return cmp, ok
	}
	return numericCompare(a.Build, b.Build)
}

func preferVersion(a, b AppVersion) bool {
	if a.Running != b.Running {
		return a.Running
	}
	if (a.Channel == "") != (b.Channel == "") {
		return a.Channel == ""
	}
	if cmp, ok := versionCompare(a, b); ok && cmp != 0 {
		return cmp > 0
	}
	if a.LastUsedAt != b.LastUsedAt {
		return a.LastUsedAt > b.LastUsedAt
	}
	return a.Path < b.Path
}

// A preview can use a separate ID. Do not pair by display name alone.
func channelParent(v AppVersion) string {
	if v.Channel == "" {
		return ""
	}
	id := strings.ToLower(v.BundleID)
	for _, sep := range []string{".", "-", "_"} {
		if parent, ok := strings.CutSuffix(id, sep+v.Channel); ok {
			return parent
		}
	}
	return ""
}

func gradeVersion(a *AppVersion, k *AppVersion, now time.Time) {
	a.Level = keep
	same := k != nil && k.Path != a.Path
	if same {
		a.Keeper = k.Path
		a.KeeperVersion = k.Version
	}
	switch {
	case a.Source == "icloud":
		a.Reason = "iCloud 同步副本，移除可能影响其他设备"
	case a.Running:
		a.Reason = "正在运行或文件被占用"
	case a.Source == "rollback":
		a.Reason = "应用管理的回退备份，保留配置和恢复点"
	case a.Source == "update":
		a.Reason = "更新暂存，交由应用管理"
		if same {
			if c, ok := versionCompare(*a, *k); ok {
				if c > 0 {
					a.Reason = "待更新版本，比已安装版本新"
				} else if c < 0 {
					a.Reason = "旧版更新暂存，请先确认更新已完成"
				} else if a.Fingerprint != "" && a.Fingerprint == k.Fingerprint && a.Team == k.Team {
					a.Reason = "同版本同指纹的更新暂存"
				}
			}
		}
	case a.Source == "hidden":
		a.Reason = "隐藏的应用或升级备份，请核实用途"
	case strings.EqualFold(a.BundleID, "com.apple") || strings.HasPrefix(strings.ToLower(a.BundleID), "com.apple.") || strings.EqualFold(a.BundleID, "io.github.zkevindev.diskkite") || a.BundleID == "":
		a.Reason = "系统应用、DiskKite 或身份不明"
	case !same:
		a.Reason = "优先保留已安装的应用"
		if a.Source != "installed" {
			a.Reason = "未匹配可保留的已安装版本"
		}
		if a.Channel != "" {
			a.Reason = "未找到可替代的正式版，保留此通道"
		}
	case a.Channel == "" && k.Channel != "":
		a.Reason = "保留正式版，测试通道不能替代它"
	case a.Team != k.Team || a.Fingerprint == "" || k.Fingerprint == "":
		a.Reason = "签名团队不同或程序指纹不完整"
	default:
		cmp, ok := versionCompare(*a, *k)
		switch {
		case a.LastUsedAt > now.Add(-7*24*time.Hour).UnixMilli() && a.Source != "backup":
			a.Reason = "最近七天使用过，建议保留"
		case a.Source == "backup" && (!ok || cmp > 0):
			a.Reason = "版本顺序不明或比保留版本新"
		case a.Source == "backup":
			a.Level = review
			a.Reason = "旧版回退副本，移除后无法用它回滚"
		case a.Channel != "" && k.Channel == "":
			a.Level = review
			a.Reason = "已安装正式版，请确认是否还需测试通道"
		case !ok || cmp > 0:
			a.Reason = "版本顺序不明或比保留版本新"
		case cmp == 0 && a.Fingerprint != k.Fingerprint:
			a.Reason = "版本相同但程序指纹不同"
		case a.Team == "":
			a.Reason = "无法核实签名团队"
		case a.Source == "download" && k.Channel == "" && a.Channel == "" && a.ModifiedAt > 0 && a.ModifiedAt < now.Add(-7*24*time.Hour).UnixMilli():
			a.Level = recommended
			a.Reason = "下载目录的旧副本，已保留更新版本"
			if cmp == 0 {
				a.Reason = "下载目录与已安装版本的签名指纹一致"
			}
		default:
			a.Level = review
			a.Reason = "另一份已安装的应用可用，请核对安装位置"
		}
	}
}

func (d *Disk) scanVersions(ctx context.Context, systemRoot string) (AppVersionReport, map[string]versionTicket, error) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	r := AppVersionReport{ReadOnly: true, Items: []AppVersion{}}
	plans := map[string]versionTicket{}
	paths, openErr := openPaths(ctx)
	rules, ruleErr := d.ProtectedPaths()
	if openErr != nil || ruleErr != nil {
		r.Warnings++
	}
	all, skipped := d.versionInventory(ctx, systemRoot)
	r.Skipped = skipped
	r.Scanned = len(all)
	r.Warnings += len(skipped)
	ids, names := map[string]int{}, map[string]int{}
	interesting := map[string]bool{}
	for _, v := range all {
		key := strings.ToLower(v.BundleID)
		ids[key]++
		names[appFamily(v.Name)]++
		if parent := channelParent(v); parent != "" {
			interesting[parent] = true
		}
		if v.Channel != "" || v.Source != "installed" {
			interesting[key] = true
		}
	}
	installed := map[string]AppVersion{}
	for i := range all {
		v := &all[i]
		key := strings.ToLower(v.BundleID)
		if !interesting[key] && ids[key] < 2 && names[appFamily(v.Name)] < 2 {
			continue
		}
		v.Running = inUse(paths, v.Path)
		if v.Source != "icloud" {
			v.Team, v.Fingerprint, v.AdHoc = versionIdentity(ctx, v.Path)
			v.LastUsedAt = appLastUse(ctx, v.Path)
		}
		if v.Source == "installed" {
			if k, ok := installed[key]; !ok || preferVersion(*v, k) {
				installed[key] = *v
			}
		}
	}
	now := time.Now()
	for _, v := range all {
		if ctx.Err() != nil {
			return r, nil, ctx.Err()
		}
		key := strings.ToLower(v.BundleID)
		related := names[appFamily(v.Name)] > 1
		if ids[key] < 2 && !related && v.Channel == "" && (v.Source == "installed" || v.Source == "download" || v.Source == "desktop") {
			continue
		}
		k, has := installed[key]
		if !has || k.Path == v.Path {
			if parent, found := installed[channelParent(v)]; found && parent.Channel == "" && appFamily(v.Name) == appFamily(parent.Name) && v.Team == parent.Team {
				k, has = parent, true
			}
		}
		var keeper *AppVersion
		if has {
			keeper = &k
		}
		gradeVersion(&v, keeper, now)
		if has && v.Source == "rollback" {
			v.Name = k.Name
		}
		if v.Level == review && v.AdHoc {
			v.Reason = "本地临时签名，移除前请确认无需回退"
		}
		if v.Source == "download" && v.Level == recommended && filepath.Dir(v.Path) != filepath.Join(d.home, "Downloads") {
			v.Level = review
			v.Reason = "下载子目录内的程序，请核对用途"
		}
		if related && ids[key] == 1 && !v.Running && v.Channel == "" && v.Source == "installed" && !interesting[key] {
			v.Reason = "名称相似但应用标识不同，不能视为重复"
		}
		if openErr != nil || ruleErr != nil {
			v.Level = keep
			v.Reason = "无法核实占用或保护规则"
		}
		for _, rule := range rules {
			if contains(rule, v.Path) || contains(v.Path, rule) {
				v.Level = keep
				v.Reason = "已设置路径保护"
			}
		}
		if v.Level != keep {
			plan, err := d.versionPlan(ctx, v, k)
			if err != nil {
				v.Level = keep
				v.Reason = "签名、权限或应用包完整性无法核实"
			} else {
				v = plan.item
				plans[v.Path] = plan
				r.EligibleBytes += v.Bytes
			}
		}
		if !v.Eligible {
			out, err := exec.CommandContext(ctx, "/usr/bin/du", "-skx", v.Path).Output()
			if err == nil && len(strings.Fields(string(out))) > 0 {
				size, e := strconv.ParseInt(strings.Fields(string(out))[0], 10, 64)
				if e == nil {
					v.Bytes = size * 1024
				}
			} else {
				r.Warnings++
			}
		}
		r.Items = append(r.Items, v)
	}
	grades := map[string]int{recommended: 0, review: 1, keep: 2}
	sort.SliceStable(r.Items, func(i, j int) bool {
		a, b := r.Items[i], r.Items[j]
		if a.Level != b.Level {
			return grades[a.Level] < grades[b.Level]
		}
		if a.Name != b.Name {
			return a.Name < b.Name
		}
		return a.Path < b.Path
	})
	return r, plans, ctx.Err()
}

func (d *Disk) appVersions(ctx context.Context, interactive bool) (AppVersionReport, error) {
	s := &d.versions
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tickets = nil
	r, plans, err := d.scanVersions(ctx, s.applications())
	if err != nil {
		return AppVersionReport{}, err
	}
	if interactive {
		s.tickets = map[string]versionTicket{}
		for i, v := range r.Items {
			if plan, ok := plans[v.Path]; ok {
				id := rand.Text()
				s.tickets[id] = plan
				r.Items[i].ID = id
				r.ReadOnly = false
			}
		}
	}
	return r, nil
}
