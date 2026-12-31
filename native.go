//go:build !classic

package main

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

const (
	checkupPage = iota
	healthPage
	portPage
	referencePage
	spacePage
	largePage
	cachePage
	recoveryPage
	projectPage
	duplicatePage
	worktreePage
	growthPage
	toolsPage
	settingsPage
	historyPage
	presetPage
	hiddenPage
	versionPage
)

const guiMode = "native"

var nativeWindow *nativeDashboard

func navigateFromTray(win *mygo.Window, target string) {
	win.Update(func() {
		a := nativeWindow
		if a != nil && a.win == win && !win.IsDestroyed() && !a.busy {
			a.navigate(map[string]int{"checkup": checkupPage, "health": healthPage, "analysis": spacePage, "bin": recoveryPage}[target])
		}
	})
}
func prepareGUI(d *Disk) { mygo.App.WhenReady(func() { startNative(d) }) }

var nativeLevels = []string{recommended, review, keep, "actionable"}
var nativeLabels = []string{"推荐清理", "需人工确认", "建议保留", "全部可核对"}
var nativePages = []string{"空间体检", "系统状态", "监听端口", "项目引用目录", "空间分析", "大文件", "安全清理", "回收区", "项目清理", "重复与深度", "深度分析", "深度分析", "工具缓存", "偏好设置", "记录与快照", "清理方案", "隐形空间", "应用版本与重复安装"}

type nativeDashboard struct {
	advisor    advisorState
	locks      lockInspectorState
	issuesOpen bool
	nativeWorkspace
	xcodeDays   int
	growth      GrowthReport
	growthIndex int
	catalog     []Location
	pickingApps bool
	protocol    string
	expanded    *listenerKey

	disk                    *Disk
	win                     *mygo.Window
	report                  CheckupReport
	details                 checkupDetails
	health                  SystemHealthReport
	ports                   PortReport
	roots                   []string
	theme, page, grade      int
	category, query, notice string
	limit                   int
	cancel                  context.CancelFunc
	request                 uint64
	selected                map[string]bool
	busy                    bool
	entries                 []nativeRow
	relative                string
}

func startNative(d *Disk) {
	a := &nativeDashboard{disk: d, limit: 60, grade: 3}
	a.cfg = defaultSettings()
	if prefs, err := d.Settings(); err == nil {
		a.cfg = prefs
		a.page = map[string]int{"analysis": spacePage, "cleanup": toolsPage, "safe": cachePage}[prefs.StartView]

	}
	a.syncConfig(a.cfg)
	a.report.Volume, _ = d.Volume()
	a.win = mygo.NewWindow(mygo.WindowOptions{
		Title: "DiskKite", Width: 1060, Height: 720, MinWidth: 840, MinHeight: 580,
		Content: ui.View(a.view),
	})
	nativeWindow = a
	initTray(d, a.win)
	a.win.OnClose(func(e *mygo.CloseEvent) {
		if a.busy || d.moving.Load() {
			e.PreventDefault()
			return
		}
		if shouldHideOnClose() {
			e.PreventDefault()
			a.win.Hide()
		}
	})
	a.win.OnClosed(func() { nativeWindow = nil; a.stop() })
	a.win.OnFileDrop(func(e *mygo.FileDropEvent) {
		if e == nil || len(e.Paths) == 0 || a.busy {
			return
		}
		target := e.Paths[0]
		a.win.Update(func() {
			if !a.win.IsDestroyed() && !a.busy {
				a.openLockInspector(target)
			}
		})
	})
	a.refresh()
	if a.cfg.AutoCheckUpdates {
		go func() {
			if info, err := d.CheckUpdate(context.Background()); err == nil && info.HasUpdate {
				a.win.Update(func() {
					if !a.win.IsDestroyed() && a.cfg.AutoCheckUpdates {
						a.update = info
					}
				})
			}
		}()
	}
}

func (a *nativeDashboard) stop() {
	a.request++
	if a.cancel != nil {
		a.cancel()
		a.cancel = nil
		a.notice = nt("扫描已取消")
	}
}

func (a *nativeDashboard) refresh() {
	a.issuesOpen = false
	a.advisor.open = false
	a.advisor.draftKey = ""
	a.stop()
	a.expanded = nil
	a.recoveryBatch = ""
	a.agedOnly = false
	a.pickingApps = false
	a.catalog = nil
	clear(a.selected)
	a.entries = nil
	a.extra = pageData{}
	a.loaded = false
	a.conflicts = nil
	a.manifest = nil
	a.timelineDiff = nil
	a.fileTypes = false
	a.spaceMap = false
	a.largeType = -1
	a.focus = nil
	// A cancelled rescan may already have invalidated earlier action IDs.
	if a.page == portPage {
		a.ports = PortReport{}
	}
	if a.page == checkupPage {
		previous := a.report
		a.invalidateCheckup()
		a.advisor.previous = previous
	}

	a.limit = 60
	a.dupGroupLimit = 40
	a.dupCollapsed = nil
	a.notice = ""
	if a.page == referencePage {
		list, err := a.disk.ReferenceRoots()
		a.showRoots(list, err)
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.cancel = cancel
	id, page, relative, kind := a.request, a.page, a.relative, growthKinds[a.growthIndex]
	a.growth = GrowthReport{}
	opts := a.options()
	go func() {
		defer cancel()
		var detail checkupDetails
		var r CheckupReport
		var health SystemHealthReport
		var ports PortReport
		var entries []nativeRow
		var growth GrowthReport
		var extra pageData
		var note string
		var err error
		switch page {
		case checkupPage:
			r, err = a.disk.spaceCheckup(ctx, &detail)
		case healthPage:
			health, err = a.disk.SystemHealth(ctx)
		case portPage:
			ports, err = a.disk.ListeningPorts(ctx)
		case growthPage:
			growth, err = a.disk.CompareGrowth(ctx, kind)
			if errors.Is(err, noBaseline) {
				err = nil
			}
		case spacePage, toolsPage, settingsPage, historyPage, presetPage, hiddenPage, versionPage:
			extra, err = a.disk.loadPage(ctx, page, relative, opts)
			entries = extra.rows
			note = extra.note
		case largePage, cachePage, recoveryPage, projectPage, duplicatePage, worktreePage:
			entries, note, err = a.disk.scanNativeFiles(ctx, page, relative, opts, &extra)
		}
		a.win.Update(func() {
			if id != a.request || a.win.IsDestroyed() {
				return
			}
			a.cancel = nil
			if err != nil {
				if !errors.Is(err, context.Canceled) {
					a.notice = err.Error()
				}
				return
			}
			a.loaded = true
			a.extra = extra
			if page == settingsPage {
				a.exclusions = strings.Join(extra.exclusions, "\n")
				a.guard = extra.guard.Config
				a.low = fmt.Sprint(a.guard.LowFreeGiB)
				a.spike = fmt.Sprint(a.guard.SpikeWarnGiB)
			}
			switch page {
			case checkupPage:
				a.report = r
				if err := a.disk.recordCheckupSpace(r, a.cfg.AutoRecordSpace); err != nil {
					a.notice = nt("自动记录容量失败，请检查本地容量记录。")
				}
				a.details = detail
				a.xcodeDays = 30
				if a.category == "" && a.value(r.GradeTotals) == 0 && r.ActionableBytes > 0 {
					a.grade = 3
				}
			case healthPage:
				a.health = health
			case portPage:
				a.ports = ports
			case growthPage:
				a.growth = growth
			default:
				a.entries = entries
				if note != "" {
					a.notice = strings.TrimSpace(a.notice + " " + note)
				}
			}
		})
	}()
}
func (a *nativeDashboard) showRoots(list []string, err error) {
	if err != nil {
		a.notice = err.Error()
		return
	}
	a.notice = ""
	a.roots = list
}
func (a *nativeDashboard) value(g GradeTotals) int64 {
	return [4]int64{g.RecommendedBytes, g.ReviewBytes, g.KeepBytes, g.RecommendedBytes + g.ReviewBytes}[a.grade]
}
func (a *nativeDashboard) resetFilter() {
	clear(a.selected)
	a.focus = nil
	a.changes = 0
	a.onlyEligible = false
	a.sortBy = 0
	a.groupFilter = ""
	a.category = ""
	a.query = ""
	a.limit = 60
	a.dupGroupLimit = 40
}
func (a *nativeDashboard) navigate(n int) {
	a.issuesOpen = false
	if a.locks.open {
		a.locks = lockInspectorState{}
	}
	if a.advisor.open {
		a.stop()
		a.advisor.open = false
		a.advisor.draftKey = ""
	}
	a.relative = ""
	a.protocol = ""
	if a.page != n {
		a.source = sourceChoice{}
		a.reviewMode = ""
		a.devKind = ""
		a.presetID = ""
		a.from = ""
		a.timelineDiff = nil
		a.creating = false

		a.groupFilter = ""
		a.dupMin = 10
		a.dupMinBytes = 10 << 20
		a.dupTypeFilter = ""
		a.dupCollapsed = nil
		a.cacheAge = a.cfg.DeveloperDays
		a.projectAge = a.cfg.ProjectDays
		a.largeMin = a.cfg.LargeMinMiB
	}
	a.page = n
	a.resetFilter()
	if n == checkupPage && a.report.ScannedAt != 0 {
		a.stop()
		a.notice = ""
		return
	}
	a.refresh()
}
func (a *nativeDashboard) view(c *ui.Context) {
	switch a.theme {
	case 1:
		c.SetTheme(ui.LightTheme())
	case 2:
		c.SetTheme(ui.DarkTheme())
	}
	t := c.Theme()
	if a.busy {
		ui.Column(c).Fill().Center().Gap(12).Background(t.Background).Children(func() { ui.Spinner(c); ui.Text(c, nt("正在核对所选内容…")) })
		return
	}
	if a.shortcuts(c) {
		return
	}
	ui.Row(c).Fill().AlignItems(ui.Stretch).Background(t.Background).Children(func() {
		a.sidebar(c)
		ui.Column(c).Grow(1).FillHeight().MinWidth(0).Padding(16, 24).Gap(13).Children(func() {
			if a.issuesOpen {
				a.issueView(c)
				return
			}
			if a.locks.open {
				a.lockInspectorView(c)
				return
			}
			if a.advisor.open {
				a.advisorView(c)
				return
			}
			ui.Row(c).AlignItems(ui.Center).Gap(12).Children(func() {
				if a.category != "" {
					ui.Button(c, nt("返回")).OnClick(a.resetFilter)
				}
				title := nt(nativePages[a.page])
				if a.page == duplicatePage {
					title = nt("重复文件")
				}
				for _, cat := range a.report.Categories {
					if a.category != "" && cat.Key == a.category {
						title = nt(cat.Title)
					}
				}
				ui.Text(c, title).FontSize(19).Bold().TextColor(ink(t)).MaxLines(1)
				ui.Spacer(c)
				if a.cancel != nil {
					ui.Spinner(c)
					ui.Button(c, nt("停止扫描")).OnClick(a.stop)
				} else {
					width, _ := c.Size()
					if a.page == checkupPage && a.report.ScannedAt != 0 && a.focus == nil {
						if a.category == "" && width >= 1140 {
							ui.Text(c, nt("体检完成  ·  ")+time.UnixMilli(a.report.ScannedAt).Format("15:04")).TextColor(hint(t)).FontSize(12)
						}
						ui.Button(c, nt("AI 深入分析")).OnClick(func() { a.openAdvisor(a.category) })
					}
					if a.page == checkupPage && a.category == "" {
						ui.Button(c, nt("清理方案")).OnClick(func() { a.navigate(presetPage) })
						a.exportMenu(c)
					}
					if a.page == referencePage {
						ui.Button(c, nt("返回设置")).OnClick(func() { a.settingsTab = 1; a.navigate(settingsPage) })
						ui.PrimaryButton(c, nt("添加项目目录…")).OnClick(func() { a.showRoots(a.disk.ChooseReferenceRoot()) })
					} else if a.page != settingsPage && (!needsFolder(a.page) || a.page == spacePage || a.disk.nativeRoot(a.page) != "") {
						ui.Button(c, nt("重新扫描")).OnClick(a.refresh)
					}
				}
			})
			ui.Box(c).Height(1).Background(rule(t))
			if a.notice != "" {
				ui.Text(c, nt(a.notice)).TextColor(t.Warning).MaxLines(2).Tooltip(a.notice)
			}
			if a.focus != nil {
				a.inspectRow(c)
				return
			}
			if a.deep() {
				a.deepTabs(c)
			}
			switch a.page {
			case spacePage:
				a.space(c)
			case toolsPage:
				a.toolsView(c)
			case settingsPage:
				a.settingsView(c)
			case historyPage:
				a.historyView(c)
			case presetPage:
				a.presetView(c)
			case hiddenPage:
				a.hiddenView(c)
			case versionPage:
				a.versionView(c)
			case growthPage:
				a.trends(c)
			case duplicatePage:
				a.duplicateView(c)
			case checkupPage:
				a.checkup(c)
			case healthPage:
				a.system(c)
			case portPage:
				a.listeners(c)
			case referencePage:
				a.references(c)
			default:
				a.fileView(c)
			}
		})
	})
}

func (a *nativeDashboard) checkup(c *ui.Context) {
	t := c.Theme()
	if a.report.ScannedAt == 0 {
		ui.Column(c).Grow(1).Center().Gap(12).Children(func() {
			if a.cancel != nil {
				ui.Text(c, nt("正在核对文件占用、项目依赖和版本…"))
			} else {
				ui.Text(c, nt("尚无体检结果"))
				ui.PrimaryButton(c, nt("开始扫描")).OnClick(a.refresh)
			}
		})
		return
	}
	if a.category == "" {
		a.overview(c)
	}
	ui.Row(c).AlignItems(ui.Center).Gap(7).Children(func() {
		for _, n := range []int{3, 0, 1, 2} {
			label := nt(nativeLabels[n])
			pill := ui.Row(c.Key(label)).Gap(5).Padding(6, 10).AlignItems(ui.Center).Radius(16).Border(1, rule(t)).Background(panelColor(t)).Label(label)
			color := hint(t)
			if a.grade == n {
				color = accentBlue(t)
				pill.Background(color.Alpha(.11)).Border(1, color.Alpha(.45))
			} else if pill.Hovered() {
				pill.Background(t.SurfaceHover)
			}
			pill.OnClick(func() { clear(a.selected); a.groupFilter = ""; a.grade = n; a.query = ""; a.limit = 60 }).Children(func() {
				ui.Text(c, label).FontWeight(580).FontSize(12).TextColor(color)
				if n != 3 {
					g := a.report.GradeTotals
					if a.category != "" {
						for _, cat := range a.report.Categories {
							if cat.Key == a.category {
								g = cat.GradeTotals
							}
						}
					}
					ui.Text(c, nativeSize([3]int64{g.RecommendedBytes, g.ReviewBytes, g.KeepBytes}[n])).FontSize(11).TextColor(color)
				}
			})
		}
	})
	if a.category != "" {
		if a.category == "safe" && a.grade != 2 && a.cancel == nil {
			ui.Button(c, nt("逐项核对缓存…")).OnClick(func() { a.navigate(cachePage) })
		}
		a.categoryDetails(c)
	} else {
		a.categoryCards(c)
	}
	ui.Box(c).Height(1).Background(rule(t))
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		glyph(c, "lock", 14, hint(t))
		ui.Text(c, nt("默认不勾选，清理前需手动确认")).TextColor(hint(t)).FontSize(12)
		ui.Spacer(c)
		a.issueButton(c)
	})
}
