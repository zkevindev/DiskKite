//go:build !classic

package main

import (
	"context"
	"errors"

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
var nativePages = []string{"空间体检", "系统状态", "监听端口", "项目引用目录", "空间分析", "大文件", "安全清理", "回收区", "项目清理", "深度分析", "深度分析", "深度分析"}

type nativeDashboard struct {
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
	if prefs, err := d.Settings(); err == nil {
		switch prefs.Theme {
		case "light":
			a.theme = 1
		case "dark":
			a.theme = 2
		}
	}
	a.report.Volume, _ = d.Volume()
	a.win = mygo.NewWindow(mygo.WindowOptions{
		Title: "DiskKite · 原生预览", Width: 1060, Height: 720, MinWidth: 840, MinHeight: 580,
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
	a.refresh()
}

func (a *nativeDashboard) stop() {
	a.request++
	if a.cancel != nil {
		a.cancel()
		a.cancel = nil
		a.notice = "扫描已取消"
	}
}

func (a *nativeDashboard) refresh() {
	a.stop()
	a.expanded = nil
	a.pickingApps = false
	a.catalog = nil
	clear(a.selected)
	a.entries = nil
	// A cancelled rescan may already have invalidated earlier action IDs.
	if a.page == portPage {
		a.ports = PortReport{}
	}
	if a.page == checkupPage {
		a.report = CheckupReport{Volume: a.report.Volume}
		a.details = checkupDetails{}
	}

	a.limit = 60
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
	go func() {
		defer cancel()
		var detail checkupDetails
		var r CheckupReport
		var health SystemHealthReport
		var ports PortReport
		var entries []nativeRow
		var growth GrowthReport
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
		case spacePage, largePage, cachePage, recoveryPage, projectPage, duplicatePage, worktreePage:
			entries, note, err = a.disk.nativeFiles(ctx, page, relative)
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
			switch page {
			case checkupPage:
				a.report = r
				a.details = detail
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
	a.category = ""
	a.query = ""
	a.limit = 60
}
func (a *nativeDashboard) navigate(n int) {
	a.relative = ""
	a.protocol = ""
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
		ui.Column(c).Fill().Center().Gap(12).Background(t.Background).Children(func() { ui.Spinner(c); ui.Text(c, "正在核对所选内容…") })
		return
	}
	ui.Row(c).Fill().AlignItems(ui.Stretch).Background(t.Background).Children(func() {
		a.sidebar(c)
		ui.Column(c).Grow(1).FillHeight().MinWidth(0).Padding(16, 24).Gap(13).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(12).Children(func() {
				if a.category != "" {
					ui.Button(c, "返回").OnClick(a.resetFilter)
				}
				title := nativePages[a.page]
				for _, cat := range a.report.Categories {
					if a.category != "" && cat.Key == a.category {
						title = cat.Title
					}
				}
				ui.Text(c, title).FontSize(19).Bold().TextColor(ink(t)).MaxLines(1)
				ui.Spacer(c)
				if a.cancel != nil {
					ui.Spinner(c)
					ui.Button(c, "停止扫描").OnClick(a.stop)
				} else {
					if a.page == checkupPage && a.category == "" && a.report.ScannedAt != 0 {
						ui.Text(c, "体检完成  ·  "+time.UnixMilli(a.report.ScannedAt).Format("15:04")).TextColor(hint(t)).FontSize(12)
					}
					if a.page == referencePage {
						ui.PrimaryButton(c, "添加项目目录…").OnClick(func() { a.showRoots(a.disk.ChooseReferenceRoot()) })
					} else if !needsFolder(a.page) || a.disk.nativeRoot(a.page) != "" {
						ui.Button(c, "重新扫描").OnClick(a.refresh)
					}
				}
			})
			ui.Box(c).Height(1).Background(rule(t))
			if a.notice != "" {
				ui.Text(c, a.notice).TextColor(t.Warning).MaxLines(2)
			}
			if a.deep() {
				a.deepTabs(c)
			}
			switch a.page {
			case growthPage:
				a.trends(c)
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
				ui.Text(c, "正在核对文件占用、项目依赖和版本…")
			} else {
				ui.Text(c, "尚无体检结果")
				ui.PrimaryButton(c, "开始扫描").OnClick(a.refresh)
			}
		})
		return
	}
	if a.category == "" {
		a.overview(c)
	}
	ui.Row(c).AlignItems(ui.Center).Gap(7).Children(func() {
		for _, n := range []int{3, 0, 1, 2} {
			label := nativeLabels[n]
			pill := ui.Row(c.Key(label)).Gap(5).Padding(6, 10).AlignItems(ui.Center).Radius(16).Border(1, rule(t)).Background(panelColor(t)).Label(label)
			color := hint(t)
			if a.grade == n {
				color = accentBlue(t)
				pill.Background(color.Alpha(.11)).Border(1, color.Alpha(.45))
			} else if pill.Hovered() {
				pill.Background(t.SurfaceHover)
			}
			pill.OnClick(func() { clear(a.selected); a.grade = n; a.query = ""; a.limit = 60 }).Children(func() {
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
					ui.Text(c, formatPrettyBytes([3]int64{g.RecommendedBytes, g.ReviewBytes, g.KeepBytes}[n])).FontSize(11).TextColor(color)
				}
			})
		}
	})
	if a.category != "" {
		if a.category == "safe" && a.grade != 2 && a.cancel == nil {
			ui.Button(c, "逐项核对缓存…").OnClick(func() { a.navigate(cachePage) })
		}
		a.rowList(c, a.details.rows(a.category, nativeLevels[a.grade], a.query), "搜索名称、路径或判断依据")
	} else {
		a.categoryCards(c)
	}
	ui.Box(c).Height(1).Background(rule(t))
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		glyph(c, "lock", 14, hint(t))
		ui.Text(c, "默认不勾选，清理前需手动确认").TextColor(hint(t)).FontSize(12)
		ui.Spacer(c)
		if a.report.Warnings > 0 {
			ui.Textf(c, "%d 条扫描警告，结果可能不完整", a.report.Warnings).TextColor(hint(t)).FontSize(12).Tooltip(strings.Join(a.details.warnings, "\n"))
		}
	})
}
