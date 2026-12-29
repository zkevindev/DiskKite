package main

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"sync"

	"github.com/egoist/mygo"
	"github.com/zkevindev/DiskKite/internal/scan"
)

type ideCacheState struct {
	mu      sync.Mutex
	visible map[string]bool
	tickets map[string]ideCacheTicket
	confirm func(context.Context, []IDECacheItem) (bool, error)
	trash   func(string) error
}

type ideCacheTicket struct {
	item  IDECacheItem
	stamp scan.Stamp
}

type IDECacheItem struct {
	CacheAdvice
	Level      string `json:"level"`
	ID         string `json:"id,omitempty"`
	Category   string `json:"category"`
	Name       string `json:"name"`
	Detail     string `json:"detail,omitempty"`
	Path       string `json:"path"`
	Bytes      int64  `json:"bytes"`
	ModifiedAt int64  `json:"modifiedAt"`
	Eligible   bool   `json:"eligible"`
	Reason     string `json:"reason"`
}

type IDECacheReport struct {
	ReadOnly      bool           `json:"readOnly"`
	Items         []IDECacheItem `json:"items"`
	Bytes         int64          `json:"bytes"`
	EligibleBytes int64          `json:"eligibleBytes"`
	Warnings      int            `json:"warnings"`
}

var jetbrainsVer = regexp.MustCompile(`^([A-Za-z]+)([0-9]+\.[0-9]+.*)$`)

func ideBaseDirs(home, platform string) (cacheBase, appSupportBase string) {
	switch platform {
	case "darwin":
		return filepath.Join(home, "Library", "Caches"), filepath.Join(home, "Library", "Application Support")
	case "windows":
		return filepath.Join(home, "AppData", "Local"), filepath.Join(home, "AppData", "Roaming")
	default:
		return filepath.Join(home, ".cache"), filepath.Join(home, ".config")
	}
}

func inspectIDEDir(ctx context.Context, category, name, detail, dir string, eligible bool, reason string, protected func(string) bool) (ideCacheTicket, bool, int) {
	if scan.CheckPath(dir) != nil {
		return ideCacheTicket{}, false, 1
	}
	stamp, err := scan.Identify(dir, true)
	if err != nil {
		return ideCacheTicket{}, false, 1
	}
	res, err := scan.Tree(ctx, dir, nil)
	if err != nil {
		return ideCacheTicket{}, false, 1
	}
	if res.Bytes <= 0 {
		return ideCacheTicket{}, false, res.Warnings
	}
	if protected != nil && protected(dir) {
		eligible = false
		reason = "已加入永久保护"
	} else if res.Warnings > 0 {
		eligible = false
		reason = "无法完整统计"
	} else if hasGitDir(dir) {
		eligible = false
		reason = "含 Git 目录"
	}
	return ideCacheTicket{
		item: IDECacheItem{
			Category:   category,
			Name:       name,
			Detail:     detail,
			Path:       dir,
			Bytes:      res.Bytes,
			ModifiedAt: max(res.LatestModifiedAt, res.ModifiedAt),
			Eligible:   eligible,
			Reason:     reason,
		},
		stamp: stamp,
	}, true, res.Warnings
}

func scanJetBrains(ctx context.Context, cacheBase string, protected func(string) bool) ([]ideCacheTicket, int) {
	root := filepath.Join(cacheBase, "JetBrains")
	entries, err := os.ReadDir(root)
	if err != nil || scan.CheckPath(root) != nil {
		return nil, 0
	}
	// Group versions by product prefix so older versions stand out.
	latestByProduct := map[string]string{}
	type jbEntry struct {
		name, product, version, path string
	}
	var found []jbEntry
	for _, e := range entries {
		if !e.IsDir() || e.Type()&os.ModeSymlink != 0 || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		m := jetbrainsVer.FindStringSubmatch(e.Name())
		prod, ver := e.Name(), ""
		if len(m) == 3 {
			prod, ver = m[1], m[2]
			if ver > latestByProduct[prod] {
				latestByProduct[prod] = ver
			}
		}
		found = append(found, jbEntry{e.Name(), prod, ver, filepath.Join(root, e.Name())})
	}
	var out []ideCacheTicket
	warnings := 0
	for _, f := range found {
		if ctx.Err() != nil {
			return out, warnings
		}
		reason := "IDE 索引缓存 · 可重建"
		detail := "JetBrains 缓存目录"
		if f.version != "" && latestByProduct[f.product] != "" && f.version < latestByProduct[f.product] {
			reason = "旧版本缓存 · 推荐核对"
			detail = fmt.Sprintf("已有更新版本 %s%s", f.product, latestByProduct[f.product])
		}
		t, ok, w := inspectIDEDir(ctx, "JetBrains", f.name, detail, f.path, true, reason, protected)
		warnings += w
		if ok {
			out = append(out, t)
		}
	}
	return out, warnings
}

func scanTestBrowsers(ctx context.Context, home, cacheBase string, protected func(string) bool) ([]ideCacheTicket, int) {
	var out []ideCacheTicket
	warnings := 0
	roots := []struct {
		category, label, dir string
	}{
		{"Playwright", "Playwright 浏览器", filepath.Join(cacheBase, "ms-playwright")},
		{"Puppeteer", "Puppeteer 浏览器", filepath.Join(home, ".cache", "puppeteer")},
		{"Electron", "Electron 二进制缓存", filepath.Join(cacheBase, "electron")},
	}
	seen := map[string]bool{}
	for _, r := range roots {
		if seen[r.dir] {
			continue
		}
		seen[r.dir] = true
		entries, err := os.ReadDir(r.dir)
		if err != nil || scan.CheckPath(r.dir) != nil {
			continue
		}
		for _, e := range entries {
			if ctx.Err() != nil {
				return out, warnings
			}
			if !e.IsDir() || e.Type()&os.ModeSymlink != 0 || strings.HasPrefix(e.Name(), ".") {
				continue
			}
			p := filepath.Join(r.dir, e.Name())
			t, ok, w := inspectIDEDir(ctx, r.category, e.Name(), r.label, p, true, "测试浏览器缓存 · 可重新下载", protected)
			warnings += w
			if ok {
				out = append(out, t)
			}
		}
	}
	return out, warnings
}

func readWorkspaceFolder(wsDir string) (string, bool) {
	file := filepath.Join(wsDir, "workspace.json")
	if scan.CheckPath(file) != nil {
		return "", false
	}
	st, err := os.Lstat(file)
	if err != nil || !st.Mode().IsRegular() || st.Size() > 64<<10 {
		return "", false
	}
	f, err := os.Open(file)
	if err != nil {
		return "", false
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, 64<<10))
	if err != nil {
		return "", false
	}
	var payload struct {
		Folder string `json:"folder"`
	}
	if json.Unmarshal(raw, &payload) != nil || !strings.HasPrefix(payload.Folder, "file://") {
		return "", false
	}
	u, err := url.Parse(payload.Folder)
	if err != nil || u.Scheme != "file" || (u.Host != "" && u.Host != "localhost") {
		return "", false
	}
	localPath := filepath.FromSlash(u.Path)
	if runtime.GOOS == "windows" && strings.HasPrefix(localPath, `\`) && len(localPath) > 2 && localPath[2] == ':' {
		localPath = localPath[1:]
	}
	if !filepath.IsAbs(localPath) {
		return "", false
	}
	return localPath, true
}

func scanEditors(ctx context.Context, appSupportBase string, protected func(string) bool) ([]ideCacheTicket, int) {
	var out []ideCacheTicket
	warnings := 0
	for _, editor := range []string{"Code", "Cursor", "Windsurf"} {
		base := filepath.Join(appSupportBase, editor)
		if _, err := os.Lstat(base); os.IsNotExist(err) || scan.CheckPath(base) != nil {
			continue
		}
		for _, sub := range []struct{ dir, name string }{
			{"CachedData", editor + " CachedData"},
			{"CachedExtensionVSIXs", editor + " 旧扩展安装包"},
			{"Cache", editor + " 网页缓存"},
			{"Code Cache", editor + " 编译缓存"},
		} {
			p := filepath.Join(base, sub.dir)
			if _, err := os.Lstat(p); err != nil {
				continue
			}
			if editor == "Cursor" && sub.dir == "CachedData" {
				versions, w := scanCursorCommits(ctx, p, protected)
				warnings += w
				out = append(out, versions...)
				continue
			}
			t, ok, w := inspectIDEDir(ctx, editor, sub.name, "编辑器可重建缓存", p, true, "编辑器缓存 · 可移入回收站", protected)
			warnings += w
			if ok {
				out = append(out, t)
			}
		}
		// Scan workspaceStorage for orphaned project folders that no longer exist on disk.
		wsRoot := filepath.Join(base, "User", "workspaceStorage")
		entries, err := os.ReadDir(wsRoot)
		if err != nil || scan.CheckPath(wsRoot) != nil {
			continue
		}
		for _, e := range entries {
			if ctx.Err() != nil {
				return out, warnings
			}
			if !e.IsDir() || e.Type()&os.ModeSymlink != 0 || strings.HasPrefix(e.Name(), ".") {
				continue
			}
			wsDir := filepath.Join(wsRoot, e.Name())
			target, ok := readWorkspaceFolder(wsDir)
			if !ok {
				continue
			}
			if _, err := os.Lstat(target); !os.IsNotExist(err) {
				continue
			}
			t, valid, w := inspectIDEDir(ctx, editor, "孤立工作区 · "+filepath.Base(target), "原目录已不存在："+target, wsDir, true, "孤立工作区缓存 · 可核对", protected)
			warnings += w
			if valid {
				out = append(out, t)
			}
		}
	}
	return out, warnings
}

func scanGradleAndAndroid(ctx context.Context, home string, protected func(string) bool) ([]ideCacheTicket, int) {
	var out []ideCacheTicket
	warnings := 0
	dists := filepath.Join(home, ".gradle", "wrapper", "dists")
	if entries, err := os.ReadDir(dists); err == nil && scan.CheckPath(dists) == nil {
		for _, e := range entries {
			if ctx.Err() != nil {
				return out, warnings
			}
			if !e.IsDir() || e.Type()&os.ModeSymlink != 0 || strings.HasPrefix(e.Name(), ".") {
				continue
			}
			p := filepath.Join(dists, e.Name())
			t, ok, w := inspectIDEDir(ctx, "Gradle Wrapper", e.Name(), "Gradle 历史发行版缓存", p, true, "可重新下载 · 可核对", protected)
			warnings += w
			if ok {
				out = append(out, t)
			}
		}
	}
	androidCache := filepath.Join(home, ".android", "cache")
	if st, err := os.Lstat(androidCache); err == nil && st.IsDir() {
		t, ok, w := inspectIDEDir(ctx, "Android", "Android 构建缓存", "~/.android/cache", androidCache, true, "可重建缓存", protected)
		warnings += w
		if ok {
			out = append(out, t)
		}
	}
	// Android AVDs are listed read-only so users can inspect 10-30 GiB emulator images safely.
	avdRoot := filepath.Join(home, ".android", "avd")
	if entries, err := os.ReadDir(avdRoot); err == nil && scan.CheckPath(avdRoot) == nil {
		for _, e := range entries {
			if ctx.Err() != nil {
				return out, warnings
			}
			if !e.IsDir() || !strings.HasSuffix(e.Name(), ".avd") || e.Type()&os.ModeSymlink != 0 {
				continue
			}
			p := filepath.Join(avdRoot, e.Name())
			t, ok, w := inspectIDEDir(ctx, "Android AVD", strings.TrimSuffix(e.Name(), ".avd"), "Android 模拟器镜像（请用 Android Studio 管理）", p, false, "模拟器镜像（只读）", protected)
			warnings += w
			if ok {
				out = append(out, t)
			}
		}
	}
	return out, warnings
}

func scanIDECaches(ctx context.Context, home string, protected func(string) bool) (IDECacheReport, []ideCacheTicket, error) {
	if err := ctx.Err(); err != nil {
		return IDECacheReport{}, nil, err
	}
	cacheBase, appSupportBase := ideBaseDirs(home, runtime.GOOS)
	var tickets []ideCacheTicket
	warnings := 0
	for _, part := range []struct {
		list []ideCacheTicket
		w    int
	}{
		func() (res struct {
			list []ideCacheTicket
			w    int
		}) {
			res.list, res.w = scanJetBrains(ctx, cacheBase, protected)
			return
		}(),
		func() (res struct {
			list []ideCacheTicket
			w    int
		}) {
			res.list, res.w = scanTestBrowsers(ctx, home, cacheBase, protected)
			return
		}(),
		func() (res struct {
			list []ideCacheTicket
			w    int
		}) {
			res.list, res.w = scanEditors(ctx, appSupportBase, protected)
			return
		}(),
		func() (res struct {
			list []ideCacheTicket
			w    int
		}) {
			res.list, res.w = scanGradleAndAndroid(ctx, home, protected)
			return
		}(),
	} {
		if err := ctx.Err(); err != nil {
			return IDECacheReport{}, nil, err
		}
		tickets = append(tickets, part.list...)
		warnings += part.w
	}
	state := newInspection(ctx)
	evidence := currentIDE(ctx, home)
	if evidence.pw.partial {
		warnings++
	}

	for j := range tickets {
		if ctx.Err() != nil {
			return IDECacheReport{}, nil, ctx.Err()
		}
		i := &tickets[j].item
		grade := evidence.grade(i)
		if i.Eligible {
			i.Impact = ideCost(i)
		}
		i.Level = state.assessCache(i.Category, i.Path, &i.Eligible, &i.Reason, grade, &i.CacheAdvice)
	}
	if ctx.Err() != nil {
		return IDECacheReport{}, nil, ctx.Err()
	}
	sort.SliceStable(tickets, func(i, j int) bool {
		if tickets[i].item.Eligible != tickets[j].item.Eligible {
			return tickets[i].item.Eligible
		}
		return tickets[i].item.Bytes > tickets[j].item.Bytes
	})
	report := IDECacheReport{ReadOnly: true, Items: make([]IDECacheItem, 0, len(tickets)), Warnings: warnings}
	for _, t := range tickets {
		report.Items = append(report.Items, t.item)
		report.Bytes += t.item.Bytes
		if t.item.Eligible {
			report.EligibleBytes += t.item.Bytes
		}
	}
	return report, tickets, nil
}

func (d *Disk) IDECaches(ctx context.Context) (IDECacheReport, error) {
	s := &d.ideCaches
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tickets = nil
	report, tickets, err := scanIDECaches(ctx, d.home, d.protectedChecker())
	if err != nil {
		return IDECacheReport{}, err
	}
	s.visible = map[string]bool{}
	s.tickets = map[string]ideCacheTicket{}
	for i, t := range tickets {
		s.visible[t.item.Path] = true
		if t.item.Eligible {
			id := rand.Text()
			t.item.ID = id
			s.tickets[id] = t
			report.Items[i].ID = id
			report.ReadOnly = false
		}
	}
	return report, nil
}

func confirmIDECaches(ctx context.Context, items []IDECacheItem) (bool, error) {
	parent := confirmationWindow(ctx)
	if parent == nil {
		return false, errors.New("请通过应用窗口确认")
	}
	var lines []string
	var total int64
	for _, item := range items {
		lines = append(lines, fmt.Sprintf("[%s] %s (%s)", item.Category, item.Name, item.Path))
		total += item.Bytes
	}
	answer, err := mygo.Dialog.Message(mygo.MessageOptions{
		Parent: parent, Title: "DiskKite", Type: mygo.MessageWarning,
		Message: fmt.Sprintf("将 %d 个 IDE 与测试工具缓存目录移到系统回收站？", len(items)),
		Detail:  previewDialogLines(lines, 12) + fmt.Sprintf("\n\n共 %.1f MiB。请先退出相关 IDE 与测试进程。移到系统回收站后清倒前可恢复，后续使用时会自动重建或下载。", float64(total)/(1<<20)),
		Buttons: []string{"取消", "移到系统回收站"}, DefaultButton: 0, CancelButton: 0, DestructiveButtons: []int{1},
	})
	return answer.Button == 1, err
}

func (d *Disk) TrashIDECaches(ctx context.Context, ids []string) (ProjectResult, error) {
	s := &d.ideCaches
	s.mu.Lock()
	defer s.mu.Unlock()
	var out ProjectResult
	if len(ids) == 0 || len(ids) > 500 {
		return out, errors.New("请勾选 1 至 500 个 IDE 或工具缓存目录")
	}
	seen := map[string]bool{}
	var chosen []ideCacheTicket
	var display []IDECacheItem
	for _, id := range ids {
		ticket, ok := s.tickets[id]
		if !ok || seen[id] {
			return out, staleFiles
		}
		seen[id] = true
		chosen = append(chosen, ticket)
		display = append(display, ticket.item)
	}
	if !isPresetApproved(ctx) {
		confirm := s.confirm
		if confirm == nil {
			confirm = confirmIDECaches
		}
		ok, err := confirm(ctx, display)
		if err != nil {
			return out, err
		}
		if !ok {
			return ProjectResult{Cancelled: true}, nil
		}
	}
	s.tickets = nil
	if !d.moving.CompareAndSwap(false, true) {
		return out, errors.New("另一项操作正在进行")
	}
	defer d.moving.Store(false)
	busy, err := busyFiles(ctx)
	if err != nil {
		return out, err
	}
	protected := d.protectedChecker()
	trash := s.trash
	if trash == nil {
		trash = mygo.Shell.TrashItem
	}
	out.Moved = []string{}
	out.Skipped = []string{}
	evidence := currentIDE(ctx, d.home)
	apps := processSnapshot(ctx)
	for _, ticket := range chosen {
		if apps == nil || apps.active(ticket.item.Category) {
			out.Skipped = append(out.Skipped, ticket.item.Path)
			continue
		}
		p := ticket.item.Path
		grade := evidence.grade(&ticket.item)
		if !ticket.item.Eligible || ticket.item.Level == recommended && grade != recommended {
			out.Skipped = append(out.Skipped, p)
			continue
		}
		if ctx.Err() != nil || !contains(d.home, p) || scan.CheckPath(p) != nil || hasGitDir(p) || (protected != nil && protected(p)) {
			out.Skipped = append(out.Skipped, p)
			continue
		}
		stamp, err := scan.Identify(p, true)
		if err != nil || stamp != ticket.stamp {
			out.Skipped = append(out.Skipped, p)
			continue
		}
		if busy != nil {
			inUse := runtime.GOOS == "darwin" && busy(p)
			res, treeErr := scan.Tree(ctx, p, func(rel string, _ int64, _ int64, _ fs.FileMode) {
				if !inUse && busy(filepath.Join(p, filepath.FromSlash(rel))) {
					inUse = true
				}
			})
			if treeErr != nil || res.Warnings != 0 || inUse {
				out.Skipped = append(out.Skipped, p)
				continue
			}
		}
		if trash(p) != nil {
			out.Skipped = append(out.Skipped, p)
			continue
		}
		out.Moved = append(out.Moved, p)
		out.Bytes += ticket.item.Bytes
	}
	if len(out.Moved) > 0 {
		d.recordLedger("idecaches", "trash", len(out.Moved), out.Bytes, fmt.Sprintf("移入系统回收站 %d 项 IDE 与测试工具缓存", len(out.Moved)))
	}
	return out, nil
}
