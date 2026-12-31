//go:build !classic

package main

import (
	"context"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/zkevindev/DiskKite/internal/scan"
)

type sourceChoice struct {
	mode, index int
	name, path  string
}
type scanOptions struct {
	source                                 sourceChoice
	reviewMode, devKind, presetID          string
	cacheAge, projectAge, largeMin, dupMin int
	dupMinBytes                            int64
	settingsTab, historyTab                int
}
type nativeWorkspace struct {
	spaceMap      bool
	recoveryBatch string
	agedOnly      bool
	changes       int
	palette       bool
	jump          string
	cursor        int
	scanOptions
	extra                                                                    pageData
	cfg                                                                      Settings
	loaded, fileTypes, onlyEligible, creating                                bool
	largeType, sortBy, dupGroupLimit                                         int
	dupTypeFilter                                                            string
	dupCollapsed                                                             map[int]bool
	manifest                                                                 []nativeRow
	conflicts                                                                map[string]string
	focus                                                                    *nativeRow
	groupFilter, exclusions, low, spike, from, label, presetName, presetDesc string
	guard                                                                    GuardConfig
	update                                                                   UpdateInfo
	timelineDiff                                                             *TimelineDiffReport
	historyPickAt                                                            int64
}
type pageData struct {
	versions              AppVersionReport
	copies                scan.DuplicateReport
	note                  string
	rows                  []nativeRow
	sources               []Location
	volumes               []VolumeInfo
	analysis              Breakdown
	local                 LocalDataStatus
	guard                 GuardStatus
	protected, exclusions []string
	ledger                LedgerReport
	points                []SpacePoint
	timeline              []TimelineSnapshot
	hidden                HiddenSpaceReport
	presets               []CleanupPreset
	review                PresetReviewReport
	dev                   DeveloperReport
	recovery              *RecoveryStats
}

func (a *nativeDashboard) options() scanOptions {
	o := a.scanOptions
	if o.cacheAge == 0 {
		o.cacheAge = a.cfg.DeveloperDays
	}
	if o.projectAge == 0 {
		o.projectAge = a.cfg.ProjectDays
	}
	if o.largeMin == 0 {
		o.largeMin = a.cfg.LargeMinMiB
	}
	if o.cacheAge == 0 {
		o.cacheAge = 7
	}
	if o.projectAge == 0 {
		o.projectAge = 30
	}
	if o.largeMin == 0 {
		o.largeMin = 100
	}
	if o.dupMin == 0 {
		o.dupMin = 10
	}
	if o.dupMinBytes == 0 {
		o.dupMinBytes = int64(o.dupMin) << 20
	}
	return o
}
func when(ms int64) string {
	if ms <= 0 {
		return "—"
	}
	return time.UnixMilli(ms).Format("2006-01-02 15:04")
}
func (d *Disk) loadPage(ctx context.Context, page int, relative string, o scanOptions) (p pageData, err error) {
	switch page {
	case spacePage:
		return d.spaceData(ctx, relative, o)
	case versionPage:
		p.versions, err = d.appVersions(ctx, true)
		p.rows = versionRows(p.versions)
	case toolsPage:
		var report Report
		report, err = d.Scan(ctx)
		p.rows = toolRows(report.Items)
		if report.Skipped > 0 {
			p.note = fmt.Sprintf(nt("跳过 %d 项"), report.Skipped)
		}
	case settingsPage:
		switch o.settingsTab {
		case 1:
			p.protected, err = d.ProtectedPaths()
			if err == nil {
				p.exclusions, err = d.Exclusions()
			}
		case 2:
			p.guard = d.GuardStatus()
		case 3:
			p.local, err = d.LocalData(ctx)
		}
	case historyPage:
		switch o.historyTab {
		case 0:
			p.ledger, err = d.CleanupLedger()
		case 1:
			p.points, err = d.SpaceHistory()
		case 2:
			p.timeline, err = d.TimelineSnapshots()
		}
	case hiddenPage:
		p.hidden, err = d.HiddenSpace(ctx)
	case presetPage:
		if o.presetID == "" {
			p.presets, err = d.Presets()
		} else {
			p.review, err = d.ReviewPreset(ctx, o.presetID)
			for _, g := range p.review.Groups {
				for _, i := range g.Items {
					id := i.ID
					if i.Level == keep {
						id = ""
					}
					p.rows = append(p.rows, nativeRow{id: id, title: i.Name, path: i.Path, detail: g.Title + " · " + i.Reason, size: i.Bytes, modified: i.ModifiedAt, group: g.Title})
				}
			}
			if p.review.Warnings > 0 {
				p.note = fmt.Sprintf(nt("%d 条扫描警告，结果可能不完整"), p.review.Warnings)
			}
		}
	}
	return p, err
}

func toolRows(items []Item) []nativeRow {
	var rows []nativeRow
	for _, i := range items {
		id, detail := i.ID, i.Impact
		if i.Blocked != "" || i.Bytes <= 0 {
			id = ""
			detail = i.Blocked + " " + detail
		}
		rows = append(rows, nativeRow{id: id, detail: detail, title: i.Name, path: i.Path, size: i.Bytes, modified: i.ModifiedAt})
	}
	return rows
}
func (a *nativeDashboard) alert(err error) {
	a.notice = ""
	if err != nil {
		a.notice = err.Error()
	}
}
func (a *nativeDashboard) confirm(title, note string) bool {
	if a.win == nil || a.win.IsDestroyed() {
		return false
	}
	out, err := mygo.Dialog.Message(mygo.MessageOptions{Parent: a.win, Title: "DiskKite", Message: title, Detail: note, Buttons: []string{nt("取消"), nt("确认")}, CancelButton: 0, DefaultButton: 0})
	if err != nil {
		a.alert(err)
		return false
	}
	return out.Button == 1
}

// Keep slow, non-mutating operations off the window thread. Navigation
// cancels them, and only the request that still owns the view may publish.
func (a *nativeDashboard) background(fn func(context.Context) (func(), error)) {
	if a.cancel != nil || a.busy || a.win == nil {
		return
	}
	a.stop()
	a.notice = ""
	id := a.request
	ctx, cancel := context.WithCancel(context.WithValue(context.Background(), nativeCallerKey{}, a.win))
	a.cancel = cancel
	go func() {
		defer cancel()
		done, err := fn(ctx)
		a.win.Update(func() {
			if a.request != id || a.win.IsDestroyed() {
				return
			}
			a.cancel = nil
			if err != nil {
				a.alert(err)
			} else if done != nil {
				done()
			}
		})
	}()
}
func strip(c *ui.Context, labels []string, index int, selectIndex func(int)) {
	t := c.Theme()
	ui.Row(c).Gap(3).Padding(3).Radius(9).Background(sidebarColor(t)).Children(func() {
		for i, label := range labels {
			tab := ui.Row(c.Key(label)).Label(label).Padding(6, 9).Radius(7)
			color := hint(t)
			if i == index {
				tab.Background(t.Background).Border(1, rule(t))
				color = accentBlue(t)
			} else if tab.Hovered() {
				tab.Background(t.SurfaceHover)
			}
			tab.OnClick(func() {
				if index != i {
					selectIndex(i)
				}
			}).Children(func() { ui.Text(c, label).FontSize(12).TextColor(color).FontWeight(600) })
		}
	})
}
func scrollBody(c *ui.Context, key any, fn func()) {
	ui.Scroll(c.Key(key)).Grow(1).MinHeight(0).Basis(0).Children(func() { ui.Column(c).FillWidth().Gap(10).Children(fn) })
}
func panel(c *ui.Context, title string, fn func()) {
	t := c.Theme()
	ui.Column(c).Gap(12).Padding(15).Radius(11).Background(panelColor(t)).Border(1, rule(t)).Children(func() {
		if title != "" {
			ui.Text(c, title).FontSize(14).FontWeight(640).TextColor(ink(t))
		}
		fn()
	})
}
func note(c *ui.Context, label string) {
	ui.Text(c, label).TextColor(hint(c.Theme())).FontSize(12).MaxLines(3).Ellipsis("…").Tooltip(label)
}
func inline(c *ui.Context, fn func()) { ui.Row(c).AlignItems(ui.Center).Gap(9).Children(fn) }
func field(c *ui.Context, title string, fn func()) {
	inline(c, func() { ui.Text(c, title).FontSize(13).TextColor(ink(c.Theme())); ui.Spacer(c); fn() })
}
func (a *nativeDashboard) filtered(rows []nativeRow) []nativeRow {
	q := strings.ToLower(strings.TrimSpace(a.query))
	if q == "" && !a.onlyEligible && a.sortBy == 0 && a.groupFilter == "" && a.recoveryBatch == "" && !a.agedOnly {
		return rows
	}
	var list []nativeRow
	for _, r := range rows {
		if a.page == recoveryPage {
			if a.recoveryBatch != "" && r.match != a.recoveryBatch {
				continue
			}
			if a.agedOnly && (a.extra.recovery == nil || r.stored <= 0 || r.stored > a.extra.recovery.Cutoff) {
				continue
			}
		}
		if a.onlyEligible && r.id == "" || a.groupFilter != "" && a.groupFilter != r.group {
			continue
		}
		if q == "" || strings.Contains(strings.ToLower(r.title+" "+r.path+" "+r.detail+" "+r.match), q) {
			list = append(list, r)
		}
	}
	switch a.sortBy {
	case 1:
		sort.SliceStable(list, func(i, j int) bool { return list[i].size > list[j].size })
	case 2:
		sort.SliceStable(list, func(i, j int) bool { return list[i].modified > list[j].modified })
	case 3:
		sort.SliceStable(list, func(i, j int) bool { return list[i].title < list[j].title })
	}
	return list
}
func (a *nativeDashboard) inspectRow(c *ui.Context) {
	r := *a.focus
	inline(c, func() {
		ui.Button(c, nt("返回列表")).OnClick(func() { a.focus = nil })
		ui.Spacer(c)
		ui.Text(c, nativeSize(r.size)).Bold()
	})
	scrollBody(c, "inspect", func() {
		panel(c, r.title, func() {
			if r.detail != "" {
				ui.Text(c, r.detail).Selectable()
			}
			if r.path != "" {
				ui.Text(c, r.path).Selectable().FontSize(13)
			}
			if r.modified > 0 && a.page != versionPage {
				note(c, when(r.modified))
			}
			if a.page == versionPage {
				a.versionEvidence(c, r.path)
			}
			if a.page == duplicatePage && r.id != "" {
				ui.Button(c, nt("设为保留")).OnClick(func() { a.keepCopy(r.id) })
			}
			if filepath.IsAbs(r.path) {
				inline(c, func() {
					ui.Button(c, nt("定位")).OnClick(func() { a.alert(a.disk.Reveal(r.path)) })
					ui.Button(c, nt("查看占用进程")).OnClick(func() { a.openLockInspector(r.path) })
					if a.disk.Platform() == "darwin" {
						ui.Button(c, nt("快速查看")).OnClick(func() { a.alert(a.disk.QuickLook(r.path)) })
					}
					ui.Button(c, nt("永久保护…")).OnClick(func() {
						if a.confirm(nt("将此路径加入永久保护？"), r.path) {
							_, err := a.disk.AddProtectedPath(r.path)
							if err != nil {
								a.alert(err)
								return
							}
							a.focus = nil
							a.invalidateCheckup()
							a.refresh()
						}
					})
				})
			}
		})
	})
}
func (a *nativeDashboard) invalidateCheckup() {
	a.advisor.resetScan()
	a.report = CheckupReport{Volume: a.report.Volume}
	a.details = checkupDetails{}
}
func (a *nativeDashboard) toolsView(c *ui.Context) {
	note(c, nt("工具缓存由对应的清理命令处理。执行前请核对影响，部分操作无法撤销。"))
	a.rowList(c, a.filtered(a.entries), nt("搜索缓存或路径"))
}
func (a *nativeDashboard) exportMenu(c *ui.Context) {
	choice := nt("导出")
	if ui.Select(c, &choice, []string{nt("导出"), "Markdown", "JSON"}).Width(96).Changed() && choice != nt("导出") {
		a.background(func(ctx context.Context) (func(), error) {
			path, err := a.disk.ExportCheckupReport(ctx, strings.ToLower(choice))
			return func() { a.notice = path }, err
		})
	}
}
