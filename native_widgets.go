//go:build !classic

package main

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo/ui"
)

func teal(t *ui.Theme) ui.Color {
	if t.Dark {
		return ui.RGB(68, 205, 184)
	}
	return ui.RGB(13, 139, 123)
}
func violet(t *ui.Theme) ui.Color {
	if t.Dark {
		return ui.RGB(183, 156, 255)
	}
	return ui.RGB(112, 83, 202)
}
func divider(c *ui.Context) { ui.Box(c).Height(1).Background(rule(c.Theme())) }
func chip(c *ui.Context, label string, color ui.Color) {
	ui.Text(c, label).FontSize(10).FontWeight(630).TextColor(color).Background(color.Alpha(.10)).Padding(2, 6).Radius(5)
}
func line(c *ui.Context, label string, size float32, color ui.Color, weight int) {
	ui.Text(c, label).FontSize(size).TextColor(color).FontWeight(weight).MaxLines(1).Ellipsis("…").Tooltip(label)
}
func tileIcon(c *ui.Context, name string, color ui.Color) {
	ui.Box(c).Size(32, 32).Radius(9).Center().Background(color.Alpha(.11)).Children(func() { glyph(c, name, 17, color) })
}
func metric(c *ui.Context, icon, title string, value int, color ui.Color) {
	t := c.Theme()
	ui.Row(c).Grow(1).Basis(0).MinWidth(0).Padding(12).AlignItems(ui.Center).Gap(9).Border(1, rule(t)).Radius(11).Background(panelColor(t)).Children(func() {
		tileIcon(c, icon, color)
		ui.Text(c, title).FontSize(12).TextColor(hint(t))
		ui.Spacer(c)
		ui.Textf(c, "%d", value).FontSize(20).Bold().TextColor(ink(t))
	})
}
func (a *nativeDashboard) search(c *ui.Context, placeholder string) {
	if ui.TextInput(c, &a.query).Grow(1).MinWidth(0).Placeholder(placeholder).Changed() {
		clear(a.selected)
		a.limit = 60
		a.expanded = nil
	}
	if a.query != "" {
		ui.Button(c, "清空").OnClick(func() { a.query = ""; clear(a.selected); a.limit = 60; a.expanded = nil })
	}
}
func (a *nativeDashboard) empty(c *ui.Context, icon, title, detail string) {
	t := c.Theme()
	ui.Column(c).Grow(1).Center().Gap(10).Children(func() {
		if a.cancel != nil {
			ui.Spinner(c)
			ui.Text(c, "正在读取…").TextColor(hint(t))
			return
		}
		tileIcon(c, icon, accentBlue(t))
		ui.Text(c, title).Bold().FontSize(16).TextColor(ink(t))
		ui.Text(c, detail).TextColor(hint(t)).FontSize(12).MaxLines(2)
	})
}
func (a *nativeDashboard) showMore(c *ui.Context, n int) {
	if n > a.limit {
		ui.Button(c, "显示更多").OnClick(func() { a.limit += 60 })
	}
}
func (a *nativeDashboard) shortPath(path string) string {
	if a.disk != nil && a.disk.home != "" && strings.HasPrefix(path, a.disk.home+string(filepath.Separator)) {
		return "~" + strings.TrimPrefix(path, a.disk.home)
	}
	return path
}
func (a *nativeDashboard) rowList(c *ui.Context, rows []nativeRow, placeholder string) {
	t := c.Theme()
	var total, largest int64
	for _, r := range rows {
		total += r.size
		largest = max(largest, r.size)
	}
	ui.Row(c).AlignItems(ui.Center).Gap(12).Children(func() {
		glyph(c, "search", 16, hint(t))
		a.search(c, placeholder)
		ui.Textf(c, "%d 项  ·  %s", len(rows), formatPrettyBytes(total)).TextColor(hint(t)).FontSize(12)
	})
	if len(rows) == 0 {
		title, detail := "暂无匹配项", "可切换分类或清空搜索条件"
		if a.query == "" && a.page == recoveryPage {
			title, detail = "回收区是空的", "暂存的文件会显示在这里，方便核对和恢复"
		} else if a.query == "" && a.page != checkupPage {
			title, detail = "没有找到符合条件的项目", "可稍后重新扫描"
		}
		a.empty(c, "folder", title, detail)
		return
	}
	ui.Scroll(c.Key(fmt.Sprint(a.page, a.category, a.query, a.grade, a.relative))).Grow(1).Basis(0).MinHeight(0).Children(func() {
		ui.Column(c).FillWidth().Children(func() {
			for n, r := range rows[:min(len(rows), a.limit)] {
				row := ui.Row(c.Key(n)).Gap(11).Padding(10, 9).AlignItems(ui.Center).Radius(8)
				if a.selected[r.id] {
					row.Background(accentBlue(t).Alpha(.08))
				} else if row.Hovered() {
					row.Background(panelColor(t))
				}
				row.Children(func() {
					if a.page != spacePage && a.page != worktreePage {
						if r.id != "" {
							a.rowAction(c, r)
						} else if a.category != "safe" {
							glyph(c, "lock", 15, hint(t))
						}
					}
					icon, color := "file", accentBlue(t)
					if style, ok := visualKeys[a.category]; ok {
						icon, color = style.icon, style.color
					} else if r.folder {
						icon = "folder"
					} else if a.page == projectPage || a.page == worktreePage {
						icon = "ide"
						color = violet(t)
					} else if a.page == cachePage {
						icon = "clean"
						color = teal(t)
					} else if a.page == recoveryPage {
						icon = "trash"
						color = violet(t)
					}
					tileIcon(c, icon, color)
					ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
						line(c, r.title, 14, ink(t), 620)
						if r.detail != "" {
							ui.Text(c, r.detail).FontSize(12).TextColor(hint(t)).MaxLines(2).Ellipsis("…").Tooltip(r.detail)
						}
						if r.path != "" && a.page != spacePage {
							ui.Text(c, a.shortPath(r.path)).MaxLines(1).Ellipsis("…").FontSize(11).TextColor(hint(t)).Tooltip(r.path)
						}
					})
					ui.Column(c).Width(94).AlignItems(ui.End).Gap(6).Children(func() {
						ui.Text(c, formatPrettyBytes(r.size)).FontSize(13).FontWeight(620).TextColor(ink(t))
						if largest > 0 {
							ui.Row(c).Width(88).Height(4).Radius(2).Background(rule(t)).Children(func() { ui.Box(c).Width(88 * float32(r.size) / float32(largest)).Height(4).Radius(2).Background(color) })
						}
					})
					if a.page == worktreePage {
						ui.Row(c).Width(108).AlignItems(ui.Center).Children(func() {
							ui.Spacer(c)
							if r.id != "" {
								a.rowAction(c, r)
							} else {
								glyph(c, "lock", 14, hint(t))
								ui.Text(c, "  已保护").FontSize(12).TextColor(hint(t))
							}
						})
					}
					if a.page == spacePage {
						ui.Row(c).Width(120).Gap(8).AlignItems(ui.Center).Children(func() { ui.Spacer(c); a.rowAction(c, r) })
					}
				})
				divider(c)
			}
			a.showMore(c, len(rows))
		})
	})
	a.actionBar(c, rows)
}
