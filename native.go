package main

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// Set only on the separately packaged preview. Normal builds use --native.
var nativeDefault string
var nativeLevels = []string{recommended, review, keep}
var nativeLabels = []string{"推荐清理", "需人工确认", "建议保留"}
var nativePages = []string{"空间体检", "系统状态", "监听端口", "项目引用目录"}

type nativeDashboard struct {
	disk                    *Disk
	win, web                *mygo.Window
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
}

func startNative(d *Disk) {
	a := &nativeDashboard{disk: d, limit: 60}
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
	a.win.OnClosed(func() { a.stop() })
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
	a.notice = ""
	if a.page == 3 {
		list, err := a.disk.ReferenceRoots()
		a.showRoots(list, err)
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.cancel = cancel
	id, page := a.request, a.page
	go func() {
		defer cancel()
		var detail checkupDetails
		var r CheckupReport
		var health SystemHealthReport
		var ports PortReport
		var err error
		switch page {
		case 0:
			r, err = a.disk.spaceCheckup(ctx, &detail)
		case 1:
			health, err = a.disk.SystemHealth(ctx)
		case 2:
			ports, err = new(portState).report(ctx, false)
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
			case 0:
				a.report = r
				a.details = detail
				if a.category == "" && a.value(r.GradeTotals) == 0 {
					a.grade = 1
				}
			case 1:
				a.health = health
			case 2:
				a.ports = ports
			}
		})
	}()
}
func (a *nativeDashboard) showRoots(list []string, err error) {
	if err != nil {
		a.notice = err.Error()
		return
	}
	a.roots = list
}
func (a *nativeDashboard) value(g GradeTotals) int64 {
	return [3]int64{g.RecommendedBytes, g.ReviewBytes, g.KeepBytes}[a.grade]
}
func (a *nativeDashboard) resetFilter() {
	a.category = ""
	a.query = ""
	a.limit = 60
}
func (a *nativeDashboard) navigate(n int) {
	a.page = n
	a.resetFilter()
	if n == 0 && a.report.ScannedAt != 0 {
		a.stop()
		a.notice = ""
		return
	}
	a.refresh()
}
func (a *nativeDashboard) openFull() {
	if a.web == nil || a.web.IsDestroyed() {
		a.web = openWebWindow(a.disk)
	}
	a.web.Show()
	a.web.Focus()
}
func (a *nativeDashboard) view(c *ui.Context) {
	switch a.theme {
	case 1:
		c.SetTheme(ui.LightTheme())
	case 2:
		c.SetTheme(ui.DarkTheme())
	}
	t := c.Theme()
	ui.Row(c).Fill().AlignItems(ui.Stretch).Background(t.Background).Children(func() {
		ui.Column(c).Width(184).FillHeight().Shrink(0).Padding(22, 14).Gap(7).Background(t.Text.Alpha(.035)).Children(func() {
			ui.Row(c).Gap(9).Padding(0, 8, 20, 8).AlignItems(ui.Center).Children(func() {
				ui.Box(c).Width(13).Height(13).Radius(5).Background(t.Accent)
				ui.Text(c, "DiskKite").FontSize(19).Bold()
			})
			for n, title := range nativePages {
				row := ui.Row(c.Key(title)).Height(38).Padding(0, 12).Radius(8).AlignItems(ui.Center).Label(title)
				color := t.Text
				if n == a.page {
					row.Background(t.Accent.Alpha(.14))
					color = t.Accent
				} else if row.Hovered() {
					row.Background(t.SurfaceHover)
				}
				row.OnClick(func() {
					if n != a.page {
						a.navigate(n)
					}
				}).Children(func() { ui.Text(c, title).TextColor(color).FontWeight(550) })
			}
			ui.Spacer(c)
			if v := a.report.Volume; v.Total > 0 {
				ui.Text(c, "用户目录所在卷").TextColor(t.TextMuted).FontSize(12)
				ui.Text(c, formatPrettyBytes(v.Available)+" 可用").FontSize(15).Bold()
				ui.Progress(c, 1-float64(v.Available)/float64(v.Total)).FillWidth()
				ui.Text(c, "总容量 "+formatPrettyBytes(v.Total)).FontSize(12).TextColor(t.TextMuted)
			}
			ui.Box(c).Height(8)
			ui.Button(c, "外观 · "+[]string{"跟随系统", "浅色", "深色"}[a.theme]).OnClick(func() { a.theme = (a.theme + 1) % 3 })
			ui.Button(c, "打开完整界面").OnClick(a.openFull)
		})
		ui.Column(c).Grow(1).FillHeight().MinWidth(0).Padding(24).Gap(16).Children(func() {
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
				ui.Text(c, title).FontSize(22).Bold().MaxLines(1)
				ui.Spacer(c)
				if a.cancel != nil {
					ui.Spinner(c)
					ui.Button(c, "停止扫描").OnClick(a.stop)
				} else {
					ui.Button(c, "刷新").OnClick(a.refresh)
				}
			})
			if a.notice != "" {
				ui.Text(c, a.notice).TextColor(t.Warning).MaxLines(2)
			}
			switch a.page {
			case 0:
				a.checkup(c)
			case 1:
				a.system(c)
			case 2:
				a.listeners(c)
			case 3:
				a.references(c)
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
	colors := [3]ui.Color{t.Success, t.Warning, t.TextMuted}
	ui.Row(c).Gap(10).Children(func() {
		for n, label := range nativeLabels {
			g := a.report.GradeTotals
			size := [3]int64{g.RecommendedBytes, g.ReviewBytes, g.KeepBytes}[n]
			card := ui.Column(c.Key(label)).Grow(1).Basis(0).MinWidth(0).Radius(12).Gap(6).Padding(14).Border(1, t.Border).Label(label)
			if a.grade == n {
				card.Background(colors[n].Alpha(.09)).Border(1.5, colors[n])
			} else if card.Hovered() {
				card.Background(t.SurfaceHover)
			}
			card.OnClick(func() { a.grade = n; a.query = ""; a.limit = 60 }).Children(func() {
				ui.Row(c).Gap(7).AlignItems(ui.Center).Children(func() {
					ui.Box(c).Width(8).Height(8).Radius(4).Background(colors[n])
					ui.Text(c, label).FontSize(13).TextColor(t.TextMuted)
				})
				ui.Text(c, formatPrettyBytes(size)).Bold().FontSize(21)
			})
		}
	})
	if a.category != "" {
		rows := a.details.rows(a.category, nativeLevels[a.grade], a.query)
		a.rowList(c, rows, "搜索名称、路径或判断依据")
	} else {
		ui.Row(c).AlignItems(ui.Center).Children(func() {
			ui.Text(c, nativeLabels[a.grade]+" · 按占用排序").TextColor(t.TextMuted)
			ui.Spacer(c)
			ui.Text(c, time.UnixMilli(a.report.ScannedAt).Format("01-02 15:04")+" 更新").TextColor(t.TextMuted)
		})
		cats := append([]CheckupCategory{}, a.report.Categories...)
		sort.SliceStable(cats, func(i, j int) bool { return a.value(cats[i].GradeTotals) > a.value(cats[j].GradeTotals) })
		ui.Scroll(c.Key(a.grade)).Grow(1).Basis(0).MinHeight(0).Children(func() {
			ui.Column(c).FillWidth().Gap(4).Children(func() {
				if a.value(a.report.GradeTotals) == 0 {
					ui.Text(c, "当前等级没有文件")
				}
				for _, cat := range cats {
					b := a.value(cat.GradeTotals)
					if b <= 0 || cat.InfoOnly {
						continue
					}
					row := ui.Row(c.Key(cat.Key)).AlignItems(ui.Center).Gap(16).Height(56).Padding(0, 12).Radius(8).Label(cat.Title)
					if row.Hovered() {
						row.Background(t.SurfaceHover)
					}
					row.OnClick(func() { a.category = cat.Key; a.query = ""; a.limit = 60 }).Children(func() {
						ui.Column(c).Grow(1).MinWidth(0).Gap(8).Children(func() {
							ui.Text(c, cat.Title).FontWeight(550)
							ui.Box(c).Height(5).Radius(3).Background(t.Border.Alpha(.45)).Children(func() {
								ui.Box(c).Height(5).Radius(3).Background(colors[a.grade]).WidthPercent(100 * float32(b) / float32(max(1, a.value(cats[0].GradeTotals))))
							})
						})
						ui.Text(c, formatPrettyBytes(b)).Width(110).TextAlign(ui.End).Bold()
						ui.Text(c, "›").FontSize(20).TextColor(t.TextMuted)
					})
				}
			})
		})
	}
	footer := "只读预览 · 清理操作请在完整界面核对"
	if a.report.Warnings > 0 {
		footer += fmt.Sprintf("   ·   %d 条扫描警告，结果可能不完整", a.report.Warnings)
	}
	ui.Text(c, footer).TextColor(t.TextMuted).FontSize(12)
}

func (a *nativeDashboard) rowList(c *ui.Context, rows []nativeRow, hint string) {
	t := c.Theme()
	ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
		ui.TextInput(c, &a.query).Grow(1).Placeholder(hint)
		ui.Textf(c, "%d 项", len(rows)).TextColor(t.TextMuted)
	})
	ui.Scroll(c.Key(a.category + a.query + fmt.Sprint(a.grade))).Grow(1).Basis(0).MinHeight(0).Children(func() {
		ui.Column(c).FillWidth().Gap(8).Children(func() {
			if len(rows) == 0 && a.cancel == nil {
				ui.Text(c, "暂无匹配项").TextColor(t.TextMuted)
			}
			for n, r := range rows[:min(len(rows), a.limit)] {
				ui.Column(c.Key(n)).Gap(5).Padding(12).Radius(9).Border(1, t.Border).Children(func() {
					ui.Row(c).Gap(12).Children(func() {
						ui.Text(c, r.title).Grow(1).MinWidth(0).MaxLines(1).Ellipsis("…").Bold().Tooltip(r.title)
						if r.size >= 0 {
							ui.Text(c, formatPrettyBytes(r.size)).Bold()
						}
					})
					ui.Text(c, r.detail).MaxLines(2).Tooltip(r.detail)
					if r.path != "" {
						ui.Text(c, r.path).TextColor(t.TextMuted).MaxLines(1).Ellipsis("…").Tooltip(r.path)
					}
				})
			}
			if a.limit < len(rows) {
				ui.Button(c, "显示更多").OnClick(func() { a.limit += 60 })
			}
		})
	})
}
func (a *nativeDashboard) listeners(c *ui.Context) {
	var rows []nativeRow
	for _, p := range a.ports.Items {
		start, uptime := p.timing(time.Now().UnixMilli())
		row := nativeRow{fmt.Sprintf("%s    %s", p.Process, p.endpoint()), fmt.Sprintf("PID %d    启动 %s    运行 %s", p.PID, start, uptime), p.Path, -1}
		if strings.Contains(strings.ToLower(row.title+" "+row.detail+" "+row.path), strings.ToLower(a.query)) {
			rows = append(rows, row)
		}
	}
	a.rowList(c, rows, "搜索进程、端口或 PID")
}
func (a *nativeDashboard) system(c *ui.Context) {
	t := c.Theme()
	h := a.health
	if h.CollectedAt == 0 {
		return
	}
	ui.Text(c, h.OSVersion+" · "+h.Arch+" · 已运行 "+formatPrettyUptime(h.UptimeSeconds)).TextColor(t.TextMuted)
	ui.Scroll(c).Grow(1).Basis(0).MinHeight(0).Children(func() {
		ui.Column(c).Gap(14).FillWidth().Children(func() {
			meter := func(title, sub string, used float64) {
				ui.Column(c).Gap(10).Padding(16).Border(1, t.Border).Radius(12).Children(func() {
					ui.Row(c).Children(func() { ui.Text(c, title).Bold(); ui.Spacer(c); ui.Textf(c, "%.1f%%", used) })
					ui.Progress(c, used/100).FillWidth()
					ui.Text(c, sub).TextColor(t.TextMuted).MaxLines(2)
				})
			}
			meter("CPU", fmt.Sprintf("%s · %d 核", h.CPU.Model, h.CPU.Cores), h.CPU.UsedPct)
			meter("内存", formatPrettyBytes(int64(h.Memory.AvailableBytes))+" 可用", h.Memory.UsedPct)
			if h.Volume.Total > 0 {
				meter("磁盘", formatPrettyBytes(h.Volume.Available)+" 可用", 100*(1-float64(h.Volume.Available)/float64(h.Volume.Total)))
			}
			if h.Battery.Present {
				ui.Textf(c, "电池 %d%% · %d 次循环", h.Battery.Percent, h.Battery.Cycles)
			}
		})
	})
}
func (a *nativeDashboard) references(c *ui.Context) {
	ui.Text(c, "额外检查这些目录中的工具链和容器引用。移除目录不会删除文件，修改后请重新体检。").MaxLines(3)
	ui.PrimaryButton(c, "添加项目目录…").OnClick(func() { a.showRoots(a.disk.ChooseReferenceRoot()) })
	ui.Scroll(c).Grow(1).Basis(0).MinHeight(0).Children(func() {
		ui.Column(c).FillWidth().Gap(12).Children(func() {
			if len(a.roots) == 0 {
				ui.Text(c, "尚未添加额外目录")
			}
			for _, root := range a.roots {
				ui.Row(c.Key(root)).Gap(12).AlignItems(ui.Center).Children(func() {
					ui.Text(c, root).Grow(1).MinWidth(0).MaxLines(2).Tooltip(root)
					ui.Button(c, "移除").OnClick(func() { a.showRoots(a.disk.RemoveReferenceRoot(root)) })
				})
			}
		})
	})
}
