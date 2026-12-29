package main

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/zkevindev/DiskKite/internal/scan"
)

type appCacheState struct {
	mu      sync.Mutex
	visible map[string]bool
	tickets map[string]appCacheTicket
	confirm func(context.Context, []AppCacheItem, string) (bool, error)
	trash   func(string) error
	evict   func(context.Context, string) error
}

type appCacheTicket struct {
	item  AppCacheItem
	stamp scan.Stamp
}

type AppCacheItem struct {
	CacheAdvice
	Level      string `json:"level"`
	ID         string `json:"id,omitempty"`
	Group      string `json:"group"` // "browser", "messenger", "logs", "icloud"
	App        string `json:"app"`
	Name       string `json:"name"`
	Detail     string `json:"detail,omitempty"`
	Path       string `json:"path"`
	Bytes      int64  `json:"bytes"`
	ModifiedAt int64  `json:"modifiedAt"`
	Action     string `json:"action"` // "trash", "evict", "readonly"
	Eligible   bool   `json:"eligible"`
	Reason     string `json:"reason"`
}

type AppCacheReport struct {
	ReadOnly      bool           `json:"readOnly"`
	Items         []AppCacheItem `json:"items"`
	Bytes         int64          `json:"bytes"`
	EligibleBytes int64          `json:"eligibleBytes"`
	Warnings      int            `json:"warnings"`
}

func inspectAppCacheDir(ctx context.Context, group, appName, name, detail, dir string, eligible bool, reason string, protected func(string) bool) (appCacheTicket, bool, int) {
	if err := scan.CheckPath(dir); err != nil {
		cacheIssue(ctx, group, appName, err)
		return appCacheTicket{}, false, 1
	}
	stamp, err := scan.Identify(dir, true)
	if err != nil {
		cacheIssue(ctx, group, appName, err)
		return appCacheTicket{}, false, 1
	}
	res, err := scan.Tree(ctx, dir, nil)
	if err != nil {
		cacheIssue(ctx, group, appName, err)
		return appCacheTicket{}, false, 1
	}
	if res.Bytes <= 0 {
		return appCacheTicket{}, false, res.Warnings
	}
	action := "trash"
	if protected != nil && protected(dir) {
		eligible = false
		action = "readonly"
		reason = "已加入永久保护"
	} else if res.Warnings > 0 {
		eligible = false
		action = "readonly"
		reason = "无法完整统计"
	} else if hasGitDir(dir) {
		eligible = false
		action = "readonly"
		reason = "含 Git 目录"
	} else if !eligible {
		action = "readonly"
	}
	return appCacheTicket{
		item: AppCacheItem{
			Group:      group,
			App:        appName,
			Name:       name,
			Detail:     detail,
			Path:       dir,
			Bytes:      res.Bytes,
			ModifiedAt: max(res.LatestModifiedAt, res.ModifiedAt),
			Action:     action,
			Eligible:   eligible,
			Reason:     reason,
		},
		stamp: stamp,
	}, true, res.Warnings
}

func scanBrowserCaches(ctx context.Context, home string, protected func(string) bool) ([]appCacheTicket, int) {
	var out []appCacheTicket
	warnings := 0
	cacheBase, _ := ideBaseDirs(home, runtime.GOOS)
	type browserDef struct {
		app, name, rel string
	}
	var defs []browserDef
	switch runtime.GOOS {
	case "darwin":
		defs = []browserDef{
			{"Chrome", "Google Chrome 缓存", "Google/Chrome"},
			{"Arc", "Arc 浏览器缓存", "company.thebrowser.Browser"},
			{"Edge", "Microsoft Edge 缓存", "Microsoft Edge"},
			{"Brave", "Brave 浏览器缓存", "BraveSoftware/Brave-Browser"},
			{"Firefox", "Firefox 浏览器缓存", "Firefox/Profiles"},
			{"Safari", "Safari 网页缓存", "com.apple.Safari/WebKitCache"},
		}
	case "linux":
		defs = []browserDef{
			{"Chrome", "Google Chrome 缓存", "google-chrome"},
			{"Chromium", "Chromium 缓存", "chromium"},
			{"Brave", "Brave 浏览器缓存", "BraveSoftware/Brave-Browser"},
			{"Edge", "Microsoft Edge 缓存", "microsoft-edge"},
			{"Firefox", "Firefox 浏览器缓存", "mozilla/firefox"},
		}
	case "windows":
		defs = []browserDef{
			{"Chrome", "Google Chrome 缓存", "Google/Chrome/User Data/Default/Cache"},
			{"Edge", "Microsoft Edge 缓存", "Microsoft/Edge/User Data/Default/Cache"},
			{"Brave", "Brave 浏览器缓存", "BraveSoftware/Brave-Browser/User Data/Default/Cache"},
		}
	}
	for _, b := range defs {
		if ctx.Err() != nil {
			return out, warnings
		}
		p := filepath.Join(cacheBase, filepath.FromSlash(b.rel))
		if st, err := os.Lstat(p); err != nil || !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
			continue
		}
		t, ok, w := inspectAppCacheDir(ctx, "browser", b.app, b.name, "网页与脚本缓存（不影响书签与密码，请先退出浏览器）", p, true, "浏览器缓存 · 可移入回收站", protected)
		warnings += w
		if ok {
			out = append(out, t)
		}
	}
	return out, warnings
}

func scanMessengerCaches(ctx context.Context, home string, protected func(string) bool) ([]appCacheTicket, int) {
	var out []appCacheTicket
	warnings := 0
	_, appSupportBase := ideBaseDirs(home, runtime.GOOS)
	type msgDef struct {
		app, name, detail, path string
		eligible                bool
	}
	var defs []msgDef
	if runtime.GOOS == "darwin" && checkFullDiskAccess(home) == "granted" {
		defs = append(defs,
			msgDef{"WeChat", "微信缓存目录", "仅缓存与临时文件，不触碰聊天记录数据库", filepath.Join(home, "Library/Containers/com.tencent.xinWeChat/Data/Library/Caches"), true},
			msgDef{"WeCom", "企业微信缓存", "仅缓存目录，不影响聊天记录", filepath.Join(home, "Library/Containers/com.tencent.WeWorkMac/Data/Library/Caches"), true},
			msgDef{"Telegram", "Telegram 媒体缓存", "本地图片/视频缓存，可从云端重新加载", filepath.Join(home, "Library/Group Containers/6N38VWS5BX.ru.keepcoder.Telegram/appstore/account-cache"), true},
			msgDef{"Telegram", "Telegram 临时缓存", "桌面版应用缓存目录", filepath.Join(home, "Library/Containers/ru.keepcoder.Telegram/Data/Library/Caches"), true},
			msgDef{"DingTalk", "钉钉缓存", "本地缓存，不影响聊天数据", filepath.Join(home, "Library/Containers/com.alibaba.DingTalkMac/Data/Library/Caches"), true},
			msgDef{"QQ", "QQ 缓存", "本地缓存，不触碰消息数据库", filepath.Join(home, "Library/Containers/com.tencent.qq/Data/Library/Caches"), true},
		)
	}
	// Cross-platform Electron messengers (Slack, Discord, Feishu/Lark)
	for _, pair := range []struct{ app, dir string }{
		{"Slack", "Slack"},
		{"Discord", "discord"},
		{"Lark", "LarkShell"},
	} {
		base := filepath.Join(appSupportBase, pair.dir)
		for _, sub := range []struct{ label, rel string }{
			{"网页缓存", "Cache"},
			{"代码缓存", "Code Cache"},
			{"服务缓存", filepath.Join("Service Worker", "CacheStorage")},
		} {
			defs = append(defs, msgDef{
				pair.app, pair.app + " " + sub.label, "可自动重建的客户端缓存", filepath.Join(base, sub.rel), true,
			})
		}
	}
	for _, m := range defs {
		if ctx.Err() != nil {
			return out, warnings
		}
		if st, err := os.Lstat(m.path); err != nil || !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
			continue
		}
		t, ok, w := inspectAppCacheDir(ctx, "messenger", m.app, m.name, m.detail, m.path, m.eligible, "应用缓存 · 可移入回收站", protected)
		warnings += w
		if ok {
			out = append(out, t)
		}
	}
	return out, warnings
}

func scanUserLogsAndCrashes(ctx context.Context, home string, protected func(string) bool) ([]appCacheTicket, int) {
	if runtime.GOOS != "darwin" {
		return nil, 0
	}
	var out []appCacheTicket
	warnings := 0
	// DiagnosticReports crash logs
	crashDir := filepath.Join(home, "Library", "Logs", "DiagnosticReports")
	if st, err := os.Lstat(crashDir); err == nil && st.IsDir() && st.Mode()&os.ModeSymlink == 0 {
		t, ok, w := inspectAppCacheDir(ctx, "logs", "macOS", "应用崩溃报告（DiagnosticReports）", "~/Library/Logs/DiagnosticReports", crashDir, true, "崩溃日志 · 可移入回收站", protected)
		warnings += w
		if ok {
			out = append(out, t)
		}
	}
	// Large subdirectories under ~/Library/Logs (> 10 MiB)
	logsDir := filepath.Join(home, "Library", "Logs")
	entries, err := os.ReadDir(logsDir)
	if err != nil || scan.CheckPath(logsDir) != nil {
		return out, warnings
	}
	for _, e := range entries {
		if ctx.Err() != nil {
			return out, warnings
		}
		if !e.IsDir() || e.Type()&os.ModeSymlink != 0 || strings.HasPrefix(e.Name(), ".") || e.Name() == "DiagnosticReports" {
			continue
		}
		p := filepath.Join(logsDir, e.Name())
		t, ok, w := inspectAppCacheDir(ctx, "logs", e.Name(), e.Name()+" 运行日志", "~/Library/Logs/"+e.Name(), p, true, "用户应用日志 · 可移入回收站", protected)
		warnings += w
		if ok && t.item.Bytes >= 5<<20 {
			out = append(out, t)
		}
	}
	return out, warnings
}

func scanICloudLocalFiles(ctx context.Context, home string, protected func(string) bool) ([]appCacheTicket, int) {
	if runtime.GOOS != "darwin" || checkFullDiskAccess(home) != "granted" {
		return nil, 0
	}
	cloudRoot := filepath.Join(home, "Library", "Mobile Documents", "com~apple~CloudDocs")
	if st, err := os.Lstat(cloudRoot); err != nil || !st.IsDir() || scan.CheckPath(cloudRoot) != nil {
		return nil, 0
	}
	const minBytes = 20 << 20 // 20 MiB
	cutoff := time.Now().Add(-30 * 24 * time.Hour).UnixMilli()
	var out []appCacheTicket
	warnings := 0
	res, err := scan.Tree(ctx, cloudRoot, func(rel string, size, modified int64, mode fs.FileMode) {
		if size < minBytes || modified > cutoff {
			return
		}
		base := filepath.Base(rel)
		if strings.HasSuffix(base, ".icloud") || strings.HasPrefix(base, ".") {
			return
		}
		full := filepath.Join(cloudRoot, filepath.FromSlash(rel))
		if scan.CheckPath(full) != nil {
			return
		}
		stamp, err := scan.Identify(full, false)
		if err != nil {
			return
		}
		eligible := true
		action := "evict"
		reason := "已下载到本地（30 天未改 · 可仅释放本地副本，保留云端）"
		if protected != nil && protected(full) {
			eligible = false
			action = "readonly"
			reason = "已加入永久保护"
		}
		out = append(out, appCacheTicket{
			item: AppCacheItem{
				Group:      "icloud",
				App:        "iCloud Drive",
				Name:       base,
				Detail:     "仅驱逐本地缓存块（brctl evict），云端原文件保持不变",
				Path:       full,
				Bytes:      size,
				ModifiedAt: modified,
				Action:     action,
				Eligible:   eligible,
				Reason:     reason,
			},
			stamp: stamp,
		})
	})
	if err != nil {
		warnings++
	} else {
		warnings += res.Warnings
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].item.Bytes > out[j].item.Bytes })
	if len(out) > 40 {
		out = out[:40]
	}
	return out, warnings
}

func scanAppCaches(ctx context.Context, home string, protected func(string) bool) (AppCacheReport, []appCacheTicket, error) {
	if err := ctx.Err(); err != nil {
		return AppCacheReport{}, nil, err
	}
	var tickets []appCacheTicket
	warnings := 0
	appendPart := func(list []appCacheTicket, w int) {
		tickets = append(tickets, list...)
		warnings += w
	}
	appendPart(scanBrowserCaches(ctx, home, protected))
	appendPart(scanMessengerCaches(ctx, home, protected))
	appendPart(scanUserLogsAndCrashes(ctx, home, protected))
	appendPart(scanICloudLocalFiles(ctx, home, protected))

	state := newInspection(ctx)

	for j := range tickets {
		if ctx.Err() != nil {
			return AppCacheReport{}, nil, ctx.Err()
		}
		i := &tickets[j].item

		grade := review
		if i.Eligible {
			i.Impact = appCost(i)
		}
		i.Level = state.assessCache(i.App, i.Path, &i.Eligible, &i.Reason, grade, &i.CacheAdvice)
	}
	if ctx.Err() != nil {
		return AppCacheReport{}, nil, ctx.Err()
	}
	sort.SliceStable(tickets, func(i, j int) bool {
		if tickets[i].item.Eligible != tickets[j].item.Eligible {
			return tickets[i].item.Eligible
		}
		return tickets[i].item.Bytes > tickets[j].item.Bytes
	})
	report := AppCacheReport{ReadOnly: true, Items: make([]AppCacheItem, 0, len(tickets)), Warnings: warnings}
	for _, t := range tickets {
		report.Items = append(report.Items, t.item)
		report.Bytes += t.item.Bytes
		if t.item.Eligible {
			report.EligibleBytes += t.item.Bytes
		}
	}
	return report, tickets, nil
}

func (d *Disk) AppCaches(ctx context.Context) (AppCacheReport, error) {
	s := &d.appCaches
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tickets = nil
	report, tickets, err := scanAppCaches(ctx, d.home, d.protectedChecker())
	if err != nil {
		return AppCacheReport{}, err
	}
	s.visible = map[string]bool{}
	s.tickets = map[string]appCacheTicket{}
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

func confirmAppCaches(ctx context.Context, items []AppCacheItem, mode string) (bool, error) {
	parent := confirmationWindow(ctx)
	if parent == nil {
		return false, errors.New("请通过应用窗口确认")
	}
	var lines []string
	var total int64
	for _, item := range items {
		lines = append(lines, fmt.Sprintf("[%s] %s (%s)", item.App, item.Name, item.Path))
		total += item.Bytes
	}
	if mode == "evict" {
		answer, err := mygo.Dialog.Message(mygo.MessageOptions{
			Parent: parent, Title: "DiskKite", Type: mygo.MessageWarning,
			Message: fmt.Sprintf("释放 %d 个 iCloud 文件的本地下载副本？", len(items)),
			Detail:  previewDialogLines(lines, 12) + fmt.Sprintf("\n\n预计释放 %.1f MiB 本地磁盘空间。云端文件完整保留，下次访问时会自动从 iCloud 下载。", float64(total)/(1<<20)),
			Buttons: []string{"取消", "释放本地副本"}, DefaultButton: 0, CancelButton: 0,
		})
		return answer.Button == 1, err
	}
	answer, err := mygo.Dialog.Message(mygo.MessageOptions{
		Parent: parent, Title: "DiskKite", Type: mygo.MessageWarning,
		Message: fmt.Sprintf("将 %d 个浏览器、通讯或日志缓存移到系统回收站？", len(items)),
		Detail:  previewDialogLines(lines, 12) + fmt.Sprintf("\n\n共 %.1f MiB。请先退出对应浏览器或通讯软件。移到系统回收站后清倒前可恢复。", float64(total)/(1<<20)),
		Buttons: []string{"取消", "移到系统回收站"}, DefaultButton: 0, CancelButton: 0, DestructiveButtons: []int{1},
	})
	return answer.Button == 1, err
}

func defaultEvictICloud(ctx context.Context, path string) error {
	if runtime.GOOS != "darwin" {
		return errors.New("仅 macOS 支持释放 iCloud 本地副本")
	}
	cmd := exec.CommandContext(ctx, "/usr/bin/brctl", "evict", path)
	return cmd.Run()
}

func (d *Disk) TrashAppCaches(ctx context.Context, ids []string) (ProjectResult, error) {
	s := &d.appCaches
	s.mu.Lock()
	defer s.mu.Unlock()
	var out ProjectResult
	if len(ids) == 0 || len(ids) > 100 {
		return out, errors.New("请勾选 1 至 100 个应用或日志缓存项")
	}
	seen := map[string]bool{}
	var chosen []appCacheTicket
	var display []AppCacheItem
	for _, id := range ids {
		ticket, ok := s.tickets[id]
		if !ok || seen[id] || ticket.item.Action != "trash" {
			return out, staleFiles
		}
		seen[id] = true
		chosen = append(chosen, ticket)
		display = append(display, ticket.item)
	}
	if !isPresetApproved(ctx) {
		confirm := s.confirm
		if confirm == nil {
			confirm = confirmAppCaches
		}
		ok, err := confirm(ctx, display, "trash")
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
	apps := processSnapshot(ctx)
	for _, ticket := range chosen {
		if apps == nil || apps.active(ticket.item.App) {
			out.Skipped = append(out.Skipped, ticket.item.Path)
			continue
		}
		p := ticket.item.Path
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
		d.recordLedger("appcaches", "trash", len(out.Moved), out.Bytes, fmt.Sprintf("移入系统回收站 %d 项浏览器/通讯/日志缓存", len(out.Moved)))
	}
	return out, nil
}

func (d *Disk) EvictICloudFiles(ctx context.Context, ids []string) (ProjectResult, error) {
	s := &d.appCaches
	s.mu.Lock()
	defer s.mu.Unlock()
	var out ProjectResult
	if len(ids) == 0 || len(ids) > 100 {
		return out, errors.New("请勾选 1 至 100 个 iCloud 本地文件")
	}
	seen := map[string]bool{}
	var chosen []appCacheTicket
	var display []AppCacheItem
	for _, id := range ids {
		ticket, ok := s.tickets[id]
		if !ok || seen[id] || ticket.item.Action != "evict" {
			return out, staleFiles
		}
		seen[id] = true
		chosen = append(chosen, ticket)
		display = append(display, ticket.item)
	}
	confirm := s.confirm
	if confirm == nil {
		confirm = confirmAppCaches
	}
	ok, err := confirm(ctx, display, "evict")
	if err != nil {
		return out, err
	}
	if !ok {
		return ProjectResult{Cancelled: true}, nil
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
	evict := s.evict
	if evict == nil {
		evict = defaultEvictICloud
	}
	cloudRoot := filepath.Join(d.home, "Library", "Mobile Documents", "com~apple~CloudDocs")
	out.Moved = []string{}
	out.Skipped = []string{}
	for _, ticket := range chosen {
		p := ticket.item.Path
		if ctx.Err() != nil || !contains(cloudRoot, p) || scan.CheckPath(p) != nil || (protected != nil && protected(p)) {
			out.Skipped = append(out.Skipped, p)
			continue
		}
		stamp, err := scan.Identify(p, false)
		if err != nil || stamp != ticket.stamp || (busy != nil && busy(p)) {
			out.Skipped = append(out.Skipped, p)
			continue
		}
		if evict(ctx, p) != nil {
			out.Skipped = append(out.Skipped, p)
			continue
		}
		out.Moved = append(out.Moved, p)
		out.Bytes += ticket.item.Bytes
	}
	if len(out.Moved) > 0 {
		d.recordLedger("icloud", "evict", len(out.Moved), out.Bytes, fmt.Sprintf("释放 %d 个 iCloud 文件本地副本", len(out.Moved)))
	}
	return out, nil
}
