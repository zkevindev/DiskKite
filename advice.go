package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

// A row may contain private data as well as removable files. Only individual
// regular files get tickets. The row itself can never be a trash target.
type Advice struct {
	State  string `json:"state"`
	Reason string `json:"reason"`
	ID     string `json:"id,omitempty"`
	Count  int    `json:"count,omitempty"`
	Bytes  int64  `json:"bytes,omitempty"`
}

type trashFile struct {
	ID            string `json:"id"`
	Path          string `json:"path"`
	Kind          string `json:"kind"`
	Bytes         int64  `json:"bytes"`
	ModifiedAt    int64  `json:"modifiedAt"`
	inode, parent uint64
	changed       unix.Timespec
}

type reviewState struct {
	version uint64
	rows    map[string][]trashFile
}

func (r *reviewState) invalidate() {
	r.version++
	r.rows = nil
}

func (d *Disk) beginReview() uint64 {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.review.invalidate()
	return d.review.version
}

const (
	wechatRoot = "Library/Containers/com.tencent.xinWeChat"
	wecomRoot  = "Library/Containers/com.tencent.WeWorkMac"
	oldLog     = "历史日志"
	codeCache  = "网页编译缓存"
	webCache   = "网页资源缓存"
	archive    = "安装包缓存"
)

var (
	wechatLogName  = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_-]*_[0-9]{8}\.(xlog|clog)$`)
	archiveLogName = regexp.MustCompile(`(?i)^[^/]+\.(log|log\.[0-9]+)(\.gz)?$`)
	chromiumName   = regexp.MustCompile(`^[a-f0-9]{16}_[01]$`)
	chromiumDir    = regexp.MustCompile(`^(?:[^/]+/){0,4}(Code Cache/(js|wasm)|Cache/Cache_Data)$`)
)

func beneath(path, root string) bool { return path == root || strings.HasPrefix(path, root+"/") }

type ruleRoot struct {
	anchor, base string
	depth        int
	kind         string
}

// Keep matching anchored. A user document named "cache" or "old.log" is
// insufficient. In particular, the WeChat Documents tree is not disposable.
func reviewRoots(home string) []ruleRoot {
	var rules []ruleRoot
	add := func(anchor, base string, depth int, kind string) {
		rules = append(rules, ruleRoot{filepath.Join(home, anchor), filepath.Join(home, base), depth, kind})
	}
	for _, app := range []string{wechatRoot, wecomRoot} {
		add(app, app+"/Data/Documents/log", 0, "chatLog")
	}
	add(wechatRoot, wechatRoot+"/Data/Documents/app_data/log", 0, "chatLog")
	add(wecomRoot, wecomRoot+"/Data/Documents/cefcache", 3, "web")
	add("Library/Logs", "Library/Logs", 3, "log")
	add("Library/Caches/Homebrew", "Library/Caches/Homebrew/downloads", 0, "brew")
	// Other applications' conventional Chromium cache layouts only.
	for _, area := range []string{"Google/Chrome", "Microsoft Edge", "BraveSoftware/Brave-Browser", "Chromium"} {
		add("Library/Caches/"+strings.Split(area, "/")[0], "Library/Caches/"+area, 6, "web")
	}
	return rules
}

// Only use conventional Library locations in a third-party app's container.
// Do not expand the rules to arbitrary subtrees of Documents or shared stores.
func appRules(home, path string) []ruleRoot {
	base := filepath.Join(home, "Library/Containers") + "/"
	if !strings.HasPrefix(path, base) {
		return nil
	}
	id, _, _ := strings.Cut(strings.TrimPrefix(path, base), "/")
	if !bundleIdentifier.MatchString(id) || strings.HasPrefix(id, "com.apple.") || strings.HasSuffix(strings.ToLower(id), ".app") {
		return nil
	}
	app := base + id
	return []ruleRoot{
		{app, app + "/Data/Library/Logs", 2, "log"},
		{app, app + "/Data/Library/Caches", 6, "web"},
	}
}

func (r ruleRoot) classify(path string) (string, int) {
	if !beneath(path, r.base) || path == r.base {
		return "", 0
	}
	rel := strings.TrimPrefix(path, r.base+"/")
	if strings.Count(rel, "/") > r.depth {
		return "", 0
	}
	for _, part := range strings.Split(rel, "/") {
		if strings.HasPrefix(part, ".") || strings.HasSuffix(strings.ToLower(part), ".app") {
			return "", 0
		}
	}
	name := filepath.Base(rel)
	switch r.kind {
	case "chatLog":
		if wechatLogName.MatchString(name) {
			return oldLog, 7
		}
	case "log":
		if archiveLogName.MatchString(name) {
			return oldLog, 14
		}
	case "brew":
		if brewArchive.MatchString(name) {
			return archive, 7
		}
	case "web":
		dir := filepath.Dir(rel)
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
			return webCache, 7
		}
		return codeCache, 7
	}
	return "", 0
}

func preserve(home string, row Directory) Advice {
	rel := strings.TrimPrefix(row.Path, home+"/")
	keep := func(reason string) Advice { return Advice{State: "keep", Reason: reason} }
	switch {
	case beneath(rel, wechatRoot+"/Data/Documents/xwechat_files"), beneath(rel, wecomRoot+"/Data/Documents/Profiles"):
		return keep("可能包含聊天记录、图片和附件。请在微信或企业微信的存储管理中处理。")
	case beneath(rel, wechatRoot+"/Data/Documents/mmkv"), beneath(rel, wechatRoot+"/Data/Documents/cacheDir"):
		return keep("可能包含账号、设备标识或应用设置，保留原文件。")
	case beneath(rel, wechatRoot+"/Data/Documents/app_data"):
		return keep("含应用配置、登录状态或运行数据。仅识别独立的历史日志。")
	case row.Category == "shared" || beneath(rel, "Library/Group Containers"):
		return keep("共享容器可能由多个应用使用。")
	case row.Category == "binary" || strings.Contains(strings.ToLower(row.Path)+"/", ".app/"):
		return keep("应用程序或其组件，移除可能导致无法启动。")
	case strings.Contains(rel, "/Service Worker/") || strings.Contains(rel, "/IndexedDB") || strings.Contains(rel, "/cefcache"):
		return keep("可能包含离线内容或登录状态，保留数据库和持久存储。")
	case strings.HasSuffix(rel, ".sqlite") || strings.HasSuffix(rel, ".db") || strings.HasSuffix(rel, ".mmap") || strings.HasSuffix(rel, ".plist"):
		return keep("数据库、配置或运行状态文件。")
	case row.Bytes == 0:
		return keep("未检测到已分配空间。")
	case beneath(rel, "Library/Caches/go-build") || beneath(rel, ".npm/_cacache"):
		return keep("请在「缓存清理」中使用对应的开发工具缓存规则。")
	case strings.HasPrefix(rel, "Library/Containers/") && row.Folder:
		return keep("应用数据可能包含用户资料。没有识别出符合条件的旧日志或缓存。")
	}
	return Advice{State: "unknown", Reason: "用途尚不明确。仅凭名称、大小或修改时间无法判断能否删除。"}
}

// Recheck each ancestor without following links, including nested checkouts.
// The execution path additionally opens the parent by descriptor.
func (d *Disk) safeParent(path string) (uint64, error) {
	parent := filepath.Dir(path)
	if !beneath(parent, filepath.Join(d.home, "Library")) || filepath.Clean(path) != path {
		return 0, errors.New("超出分析范围")
	}
	var ino uint64
	for dir := parent; dir != d.home; dir = filepath.Dir(dir) {
		var st unix.Stat_t
		if unix.Lstat(dir, &st) != nil || st.Dev != d.device || st.Uid != uint32(os.Getuid()) ||
			st.Mode&unix.S_IFMT != unix.S_IFDIR || st.Mode&0002 != 0 {
			return 0, errors.New("目录权限或类型异常")
		}
		if _, err := os.Lstat(filepath.Join(dir, ".git")); !os.IsNotExist(err) {
			return 0, errors.New("包含工作树或无法检查")
		}
		if dir == parent {
			ino = st.Ino
		}
	}
	return ino, nil
}

func safeRegular(st *unix.Stat_t, dev int32) bool {
	return st.Dev == dev && st.Uid == uint32(os.Getuid()) && st.Mode&unix.S_IFMT == unix.S_IFREG &&
		st.Nlink == 1 && st.Mode&0111 == 0 && st.Blocks > 0
}

type rowCheck struct {
	files           []trashFile
	recent, blocked bool
	days            int
}

func (d *Disk) inspectRow(ctx context.Context, root ruleRoot, item Directory, now time.Time, check *rowCheck) {
	start := item.Path
	if !beneath(start, root.anchor) {
		return
	}
	if beneath(root.base, start) && item.Folder {
		start = root.base
	}
	if !beneath(start, root.base) {
		return
	}
	if _, err := os.Lstat(start); os.IsNotExist(err) {
		return
	}
	if actual, err := filepath.EvalSymlinks(start); err != nil || actual != start {
		check.blocked = true
		return
	}
	parents := map[string]uint64{}
	err := filepath.WalkDir(start, func(path string, e os.DirEntry, err error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			check.blocked = true
			return nil
		}
		if e.IsDir() {
			if path != root.base && (strings.Count(strings.TrimPrefix(path, root.base+"/"), "/") >= root.depth || strings.HasPrefix(e.Name(), ".") || strings.HasSuffix(e.Name(), ".app")) {
				return filepath.SkipDir
			}
			if root.kind == "web" {
				switch e.Name() {
				case "Service Worker", "IndexedDB", "databases", "Local Storage", "CacheStorage", "Session Storage", "blob_storage", "WebStorage":
					return filepath.SkipDir
				}
			}
			var st unix.Stat_t
			if unix.Lstat(path, &st) != nil || st.Dev != d.device || st.Mode&unix.S_IFMT != unix.S_IFDIR || st.Uid != uint32(os.Getuid()) {
				check.blocked = true
				return filepath.SkipDir
			}
			if _, err := os.Lstat(filepath.Join(path, ".git")); !os.IsNotExist(err) {
				check.blocked = true
				return filepath.SkipDir
			}
			return nil
		}
		kind, days := root.classify(path)
		if kind == "" {
			return nil
		}
		if check.days == 0 {
			check.days = days
		} else if check.days != days {
			check.days = -1
		}
		var st unix.Stat_t
		if unix.Lstat(path, &st) != nil || !safeRegular(&st, d.device) {
			check.blocked = true
			return nil
		}
		if modifiedAt(&st) > now.Add(-time.Duration(days)*24*time.Hour).UnixMilli() {
			check.recent = true
			return nil
		}
		dir := filepath.Dir(path)
		parent := parents[dir]
		if parent == 0 {
			parent, err = d.safeParent(path)
			if err != nil {
				check.blocked = true
				return nil
			}
			parents[dir] = parent
		}
		check.files = append(check.files, trashFile{Path: path, Kind: kind, Bytes: st.Blocks * 512, ModifiedAt: modifiedAt(&st), inode: st.Ino, parent: parent, changed: st.Ctim})
		return nil
	})
	if err != nil {
		check.blocked = true
	}
}

func openSet(ctx context.Context) (map[string]bool, error) {
	opened, err := openPaths(ctx)
	if err != nil {
		return nil, err
	}
	set := make(map[string]bool, len(opened))
	for _, path := range opened {
		set[strings.ToLower(path)] = true
	}
	return set, nil
}

func (f trashFile) busy(open map[string]bool) bool {
	if open[strings.ToLower(f.Path)] {
		return true
	}
	if f.Kind == webCache || f.Kind == codeCache {
		dir := strings.ToLower(filepath.Dir(f.Path))
		return open[dir+"/index"] || open[dir+"/index-dir/the-real-index"]
	}
	return false
}

func (d *Disk) assess(ctx context.Context, version uint64, result Breakdown) (Breakdown, error) {
	now := time.Now()
	rules := reviewRoots(d.home)
	rows := map[string][]trashFile{}
	var opened map[string]bool
	var openErr error
	for i := range result.Items {
		if ctx.Err() != nil {
			return Breakdown{}, ctx.Err()
		}
		item := &result.Items[i]
		item.Advice = preserve(d.home, *item)
		check := rowCheck{}
		for _, rule := range rules {
			d.inspectRow(ctx, rule, *item, now, &check)
		}
		for _, rule := range appRules(d.home, item.Path) {
			d.inspectRow(ctx, rule, *item, now, &check)
		}
		age := fmt.Sprintf("%d 天", check.days)
		if check.days < 0 {
			age = "7 天或 14 天（按文件类型）"
		}
		if len(check.files) == 0 {
			if check.blocked {
				item.Advice = Advice{State: "keep", Reason: "路径、权限或链接状态无法安全核实，已跳过。"}
			} else if check.recent {
				item.Advice = Advice{State: "keep", Reason: "文件仍在保留期内，保留期限为 " + age + "。"}
			}
			continue
		}
		if opened == nil && openErr == nil {
			opened, openErr = openSet(ctx)
		}
		if openErr != nil {
			item.Advice = Advice{State: "keep", Reason: openErr.Error()}
			continue
		}
		id := fmt.Sprintf("review-%d-%d", version, i)
		var total int64
		var kinds []string
		seen := map[string]bool{}
		for _, file := range check.files {
			if file.busy(opened) {
				continue
			}
			if !seen[file.Kind] {
				kinds = append(kinds, file.Kind)
				seen[file.Kind] = true
			}
			file.ID = fmt.Sprintf("%s-%d", id, len(rows[id]))
			rows[id] = append(rows[id], file)
			total += file.Bytes
		}
		if total == 0 {
			item.Advice = Advice{State: "busy", Reason: "检测到占用，退出相关应用后重新扫描。"}
			continue
		}
		state := "ready"
		if item.Folder && (total != item.Bytes || check.recent || check.blocked || len(rows[id]) != len(check.files)) {
			state = "partial"
		}
		reason := "仅选取已超过保留期且未检测到占用的" + strings.Join(kinds, "、") + "。保留期限为 " + age + "。"
		if item.Folder {
			reason += "目录和其余内容保留。"
		}
		if seen[oldLog] {
			reason += "移除旧日志会减少可供排障的历史记录。"
		}
		if !seen[oldLog] || len(kinds) > 1 {
			reason += "下次使用时可能需要重新下载或生成。"
		}
		item.Advice = Advice{State: state, ID: id, Reason: reason, Count: len(rows[id]), Bytes: total}
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if ctx.Err() != nil {
		return Breakdown{}, ctx.Err()
	}
	if version != d.review.version {
		return Breakdown{}, errors.New("本次分析已被新扫描替换")
	}
	d.review.rows = rows
	return result, nil
}
