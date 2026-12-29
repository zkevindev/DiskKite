//go:build !classic

package main

import (
	"fmt"
	"math"
	"net/url"
	"sort"
	"strings"
	"sync"

	"github.com/egoist/mygo/ui"
)

// Reuse DiskKite's shipped SVG paths. No document, JS engine or WebView is
// involved when rendering the native sidebar and category icons.
var nativeSymbols = sync.OnceValue(func() map[string]*ui.SVG {
	icons := map[string]*ui.SVG{}
	for line := range strings.SplitSeq(symbols, "\n") {
		key, _, ok := strings.Cut(line, " ")
		if !ok || !strings.HasPrefix(key, ".i-") {
			continue
		}
		_, raw, ok := strings.Cut(line, "data:image/svg+xml,")
		if !ok {
			continue
		}
		raw, _, _ = strings.Cut(raw, "\"")
		svg, e := url.PathUnescape(raw)
		if e != nil {
			continue
		}
		svg = strings.ReplaceAll(svg, "'black'", "'currentColor'")
		if icon, e := ui.ParseSVG([]byte(svg)); e == nil {
			icons[key[3:]] = icon
		}
	}
	return icons
})

func glyph(c *ui.Context, name string, sz float32, color ui.Color) {
	if ico := nativeSymbols()[name]; ico != nil {
		ui.Icon(c, ico).Size(sz, sz).TextColor(color)
	}
}

type categoryStyle struct {
	icon  string
	color ui.Color
}

var visualKeys = map[string]categoryStyle{
	"safe": {"clean", ui.RGB(39, 117, 225)}, "aimodels": {"ai", ui.RGB(9, 161, 145)},
	"docker": {"docker", ui.RGB(131, 100, 220)}, "idecaches": {"ide", ui.RGB(210, 100, 47)},
	"toolchains": {"cpu", ui.RGB(99, 100, 201)}, "installers": {"pkg", ui.RGB(24, 149, 183)},
	"archives": {"folder", ui.RGB(205, 142, 26)}, "residuals": {"trash", ui.RGB(184, 96, 111)},
	"appcaches": {"globe", ui.RGB(49, 160, 112)}, "xcode": {"xcode", ui.RGB(27, 135, 189)},
}

func sidebarColor(t *ui.Theme) ui.Color {
	if t.Dark {
		return ui.RGB(32, 37, 46)
	}
	return ui.RGB(243, 246, 251)
}
func panelColor(t *ui.Theme) ui.Color {
	if t.Dark {
		return ui.RGB(36, 42, 52)
	}
	return ui.RGB(248, 250, 253)
}
func accentBlue(t *ui.Theme) ui.Color {
	if t.Dark {
		return ui.RGB(114, 171, 255)
	}
	return ui.RGB(29, 100, 224)
}
func ink(t *ui.Theme) ui.Color {
	if t.Dark {
		return t.Text
	}
	return ui.RGB(20, 35, 58)
}
func hint(t *ui.Theme) ui.Color {
	if t.Dark {
		return ui.RGB(166, 181, 204)
	}
	return ui.RGB(94, 112, 139)
}
func rule(t *ui.Theme) ui.Color {
	if t.Dark {
		return ui.RGB(60, 69, 84)
	}
	return ui.RGB(220, 228, 239)
}
func (a *nativeDashboard) sidebar(c *ui.Context) {
	t := c.Theme()
	w, h := c.Size()
	width := float32(225)
	if w < 960 {
		width = 194
	}
	ui.Column(c).Width(width).FillHeight().Shrink(0).Padding(13, 12).Gap(3).Background(sidebarColor(t)).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(9).Padding(0, 6, 9, 6).Children(func() {
			ui.Box(c).Size(11, 11).Radius(3).Gradient(ui.RGB(50, 115, 235), ui.RGB(14, 174, 162), 45)
			ui.Text(c, "DiskKite").Tooltip(nt("快速跳转") + " · ⌘/Ctrl K").OnClick(func() { a.palette = true; a.cursor = 0; a.jump = "" }).FontSize(18).Bold().TextColor(ink(t))
			ui.Spacer(c)
			ui.Text(c, nt("原生")).MaxLines(1).FontSize(11).TextColor(hint(t)).Padding(3, 7).Background(rule(t)).Radius(9)
		})
		for _, n := range []int{checkupPage, healthPage, portPage, spacePage, largePage, projectPage, duplicatePage, toolsPage, cachePage, recoveryPage, historyPage, settingsPage} {
			title := nt(nativePages[n])
			if n == spacePage || n == toolsPage {
				label := nt("文件与项目")
				if n == toolsPage {
					label = nt("清理与设置")
				}
				ui.Text(c, label).FontSize(11).TextColor(hint(t)).Padding(9, 10, 3, 10)
			}
			row := ui.Row(c.Key(title)).Height(27).Shrink(0).Padding(0, 11).Gap(10).Radius(8).AlignItems(ui.Center).Label(title)
			color := ink(t)
			active := n == a.page || n == duplicatePage && a.deep() || n == settingsPage && a.page == referencePage || n == historyPage && a.page == hiddenPage || n == checkupPage && a.page == presetPage
			if active {
				color = accentBlue(t)
				row.Background(color.Alpha(.09)).Border(1, color.Alpha(.20))
			} else if row.Hovered() {
				row.Background(t.Text.Alpha(.05))
			}
			row.OnClick(func() {
				if n != a.page {
					a.navigate(n)
				} else if n == 0 {
					a.resetFilter()
				}
			}).Children(func() {
				iconColor := hint(t)
				if active {
					iconColor = color
				}
				glyph(c, []string{"radar", "pulse", "ports", "settings", "storage", "file", "clean", "trash", "ide", "grid", "grid", "grid", "clean", "settings", "ledger"}[n], 16, iconColor)
				ui.Text(c, title).FontSize(14).TextColor(color).FontWeight(570)
				if n == settingsPage && a.update.HasUpdate {
					ui.Spacer(c)
					ui.Box(c).Size(7, 7).Radius(4).Background(accentBlue(t))
				}
			})
		}
		ui.Spacer(c)
		if a.report.Volume.Total > 0 {
			diskRing(c, a.report.Volume, h)
		}
		ui.Box(c).Height(2)
		ui.Button(c, nt("外观 · ")+[]string{nt("跟随系统"), nt("浅色"), nt("深色")}[a.theme]).OnClick(func() {
			a.theme = (a.theme + 1) % 3
			if a.disk != nil && a.cfg.Language != "" {
				cfg := a.cfg
				cfg.Theme = []string{"system", "light", "dark"}[a.theme]
				a.saveConfig(cfg)
			}
		})

	})
	ui.Box(c).Width(1).Background(rule(t))
}
func diskRing(c *ui.Context, v Volume, h float32) {
	t := c.Theme()
	colors := [3]ui.Color{ui.RGB(56, 114, 234), ui.RGB(142, 123, 227), ui.RGB(17, 166, 149)}
	base, unit := mainUnit()
	sizes := [3]int64{max(0, min(v.Data, v.Total-v.Available)), max(0, v.Total-v.Available-v.Data), max(0, v.Available)}
	if h < 694 {
		ui.Text(c, nt("主磁盘可用  ")+nativeSize(v.Available)).FontSize(12).TextColor(hint(t))
		ui.Progress(c, 1-float64(v.Available)/float64(v.Total)).FillWidth()
		return
	}
	size := min(float32(124), h-620)
	ui.Column(c).Radius(13).Border(1, rule(t)).Background(panelColor(t)).Gap(7).Padding(12).Shrink(0).Children(func() {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			glyph(c, "drive", 15, accentBlue(t))
			ui.Text(c, nt("主磁盘")).FontSize(12).Bold().TextColor(ink(t))
			ui.Spacer(c)
			ui.Textf(c, "%.1f %s", float64(v.Total)/base, unit).FontSize(11).TextColor(hint(t))
		})
		ui.Column(c).Center().Height(size).Draw(func(p *ui.Painter, r ui.Rect) {
			cx, cy := r.X+r.W/2, r.Y+r.H/2
			radius := min(r.W, r.H)/2 - 8
			if radius < 1 {
				return
			}
			angle := -math.Pi / 2
			for i, b := range sizes {
				arc := 2 * math.Pi * float64(b) / float64(v.Total)
				if arc > .035 {
					var curve ui.Path
					for j := 0; j <= 90; j++ {
						a := angle + .017 + (arc-.034)*float64(j)/90
						x, y := cx+radius*float32(math.Cos(a)), cy+radius*float32(math.Sin(a))
						if j == 0 {
							curve.MoveTo(x, y)
						} else {
							curve.LineTo(x, y)
						}
					}
					p.StrokePath(&curve, size*.076, colors[i])
				}
				angle += arc
			}
		}).Children(func() {
			ui.Textf(c, "%.1f", float64(v.Available)/base).Bold().FontSize(size * .188).TextColor(ink(t))
			ui.Text(c, unit+" "+nt("可用")).FontSize(11).TextColor(hint(t))
		})
		for i, label := range []string{nt("数据卷"), nt("系统及其他"), nt("可用空间")} {
			ui.Row(c).AlignItems(ui.Center).Gap(5).Children(func() {
				ui.Box(c).Size(7, 7).Background(colors[i]).Radius(4)
				ui.Text(c, label).FontSize(11).TextColor(hint(t))
				ui.Spacer(c)
				ui.Textf(c, "%.1f %s", float64(sizes[i])/base, unit).FontSize(11).FontWeight(600).TextColor(ink(t))
			})
		}
	})
}
func (a *nativeDashboard) overview(c *ui.Context) {
	t := c.Theme()
	r := a.report
	free := r.Volume.Available
	base, unit := mainUnit()
	footer := fmt.Sprintf(strings.Replace(nt("总计 %.1f GiB · 剩余 %.0f%%"), "GiB", unit, 1), float64(r.Volume.Total)/base, 100*float64(free)/float64(max(1, r.Volume.Total)))
	ui.Row(c).Gap(12).Children(func() {
		for n, title := range []string{nt("可核对释放"), nt("隐形与待清空"), nt("主磁盘可用")} {
			value := []int64{r.ActionableBytes, r.HiddenBytes, free}[n]
			color := []ui.Color{accentBlue(t), hint(t), ui.RGB(15, 164, 149)}[n]
			card := ui.Column(c).Grow(1).Basis(0).MinWidth(0).Radius(12).Padding(14).Gap(5)
			if n == 1 {
				card.OnClick(func() { a.navigate(hiddenPage) })
			}
			if n == 2 {
				card.OnClick(func() { a.historyTab = 1; a.navigate(historyPage) })
			}
			if n == 1 {
				card.Background(panelColor(t)).Border(1, rule(t))
			} else {
				card.Background(color.Alpha(.085)).Border(1, color.Alpha(.25))
			}
			card.Children(func() {
				ui.Text(c, title).FontSize(13).FontWeight(550).TextColor(hint(t))
				amount, unit, _ := strings.Cut(nativeSize(value), " ")
				ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
					fg := ink(t)
					if n == 0 {
						fg = accentBlue(t)
					}
					ui.Text(c, amount).FontSize(26).Bold().TextColor(fg)
					ui.Text(c, unit).FontSize(13).Bold().TextColor(ink(t))
				})
				sub := []string{nt("推荐清理及需人工确认"), nt("快照、备份与回收区"), footer}[n]
				ui.Text(c, sub).MaxLines(1).Ellipsis("…").FontSize(12).TextColor(hint(t))
			})
		}
	})
	if r.ActionableBytes > 0 {
		ui.Row(c).Height(7).Gap(2).Children(func() {
			for _, cat := range r.Categories {
				if !cat.InfoOnly && cat.ActionableBytes > 0 {
					ui.Box(c).Basis(0).MinWidth(2).Height(7).Grow(float32(cat.ActionableBytes) / float32(r.ActionableBytes) * 100).Radius(3).Background(visualKeys[cat.Key].color).Tooltip(cat.Title + " · " + nativeSize(cat.ActionableBytes))
				}
			}
		})
	}
}
func (a *nativeDashboard) categoryCards(c *ui.Context) {
	t := c.Theme()
	var cats []CheckupCategory
	for _, v := range a.report.Categories {
		if !v.InfoOnly && a.value(v.GradeTotals) > 0 {
			cats = append(cats, v)
		}
	}
	sort.SliceStable(cats, func(i, j int) bool { return a.value(cats[i].GradeTotals) > a.value(cats[j].GradeTotals) })
	ui.Scroll(c.Key(a.grade)).Grow(1).Basis(0).MinHeight(0).Children(func() {
		ui.Column(c).FillWidth().Gap(10).Children(func() {
			if len(cats) == 0 {
				ui.Text(c, nt("当前等级没有文件"))
			}
			for j := 0; j < len(cats); j += 2 {
				ui.Row(c).Gap(10).Children(func() {
					for _, cat := range cats[j:min(j+2, len(cats))] {
						look := visualKeys[cat.Key]
						card := ui.Column(c.Key(cat.Key)).Grow(1).Basis(0).MinWidth(0).Padding(9, 14).Gap(5).Background(panelColor(t)).Border(1, rule(t)).Radius(12).Label(nt(cat.Title))
						if card.Hovered() {
							card.Border(1, accentBlue(t)).Background(accentBlue(t).Alpha(.055))
						}
						card.OnClick(func() { a.resetFilter(); a.category = cat.Key }).Children(func() {
							ui.Row(c).Gap(9).AlignItems(ui.Center).Children(func() {
								ui.Box(c).Size(26, 26).Radius(8).Center().Background(look.color.Alpha(.14)).Children(func() { glyph(c, look.icon, 18, look.color) })
								ui.Text(c, nt(cat.Title)).MinWidth(0).Grow(1).MaxLines(1).Ellipsis("…").FontSize(14).Bold().TextColor(ink(t)).Tooltip(cat.Title)
							})
							ui.Text(c, nativeSize(a.value(cat.GradeTotals))).FontSize(22).Bold().TextColor(ink(t))
							note := cat.Subtitle
							if a.grade == 3 {
								if cat.RecommendedBytes > 0 {
									note = nt("推荐 ") + nativeSize(cat.RecommendedBytes) + nt("  ·  待确认 ") + nativeSize(cat.ReviewBytes)
								} else if cat.Key == "safe" {
									note = fmt.Sprintf(nt("%d 个候选文件 · 已超过 7 天未修改"), cat.Count)
								} else {
									note = fmt.Sprintf(nt("%d 项需确认用途"), cat.Count)
								}
							} else if a.grade == 0 {
								note = nt("已核实清理依据，操作前请确认")
							} else if a.grade == 1 {
								note = nt("请核对使用情况和恢复条件")
							}
							if a.grade == 2 {
								note = nt("只读及已保护内容，不计入可核对释放")
							}
							ui.Text(c, note).MaxLines(1).Ellipsis("…").TextColor(hint(t)).FontSize(12).Tooltip(note)
							ui.Box(c).Height(1).Background(rule(t))
							ui.Row(c).AlignItems(ui.Center).Children(func() {
								ui.Text(c, nt("总占用 ")+nativeSize(cat.TotalBytes)).FontSize(12).TextColor(hint(t))
								ui.Spacer(c)
								ui.Text(c, nt("查看明细  ›")).TextColor(accentBlue(t)).FontWeight(550).FontSize(12)
							})
						})
					}
					if j+1 == len(cats) {
						ui.Box(c).Grow(1).Basis(0).Padding(9, 14)
					}
				})
			}
		})
	})
}
