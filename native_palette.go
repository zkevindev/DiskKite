//go:build !classic

package main

import (
	"github.com/egoist/mygo/ui"
	"strings"
)

type jumpItem struct {
	title string
	run   func()
}

func (a *nativeDashboard) shortcuts(c *ui.Context) bool {
	if c.Shortcut(ui.Cmd, ui.KeyK) {
		a.palette = !a.palette
		a.jump = ""
		a.cursor = 0
	}
	if c.Shortcut(0, ui.KeyEscape) {
		if a.palette {
			a.palette = false
		} else if a.issuesOpen {
			a.issuesOpen = false
		} else if a.locks.open {
			a.closeLockInspector()
		} else if a.advisor.open {
			a.leaveAdvisor()
		} else if a.focus != nil {
			a.focus = nil
		} else {
			a.stop()
		}
	}
	if c.Shortcut(ui.Cmd, ui.KeyComma) {
		a.palette = false
		a.navigate(settingsPage)
	}
	if !a.palette && !a.advisor.open && c.Shortcut(ui.Cmd, ui.KeyR) && a.page != settingsPage && a.cancel == nil {
		a.refresh()
	}
	if !a.palette {
		return false
	}
	var items []jumpItem
	add := func(title string, run func()) {
		if strings.Contains(strings.ToLower(title), strings.ToLower(a.jump)) {
			items = append(items, jumpItem{title, run})
		}
	}
	for page, name := range nativePages {
		if page == versionPage && a.disk.Platform() != "darwin" {
			continue
		}
		if page >= duplicatePage && page <= growthPage {
			name = []string{"重复文件", "Git 工作树", "空间趋势"}[page-duplicatePage]
		}
		add(nt(name), func() { a.navigate(page) })
	}
	add(nt("文件占用排查"), func() { a.openLockInspector("") })
	for _, p := range a.disk.PresetModules() {
		if p.MacOnly && a.disk.Platform() != "darwin" {
			continue
		}
		title := p.Title
		if a.cfg.Language == "en" {
			title = p.TitleEn
		}
		add(title, func() { a.openCategory(p.Key) })
	}
	for n, l := range a.disk.Locations() {
		add(l.Name+" · "+a.shortPath(l.Path), func() {
			a.navigate(spacePage)
			a.selectSource(sourceChoice{mode: locationMode, index: n, path: l.Path, name: l.Name})
		})
	}
	if c.Shortcut(0, ui.KeyDown) {
		a.cursor++
	}
	if c.Shortcut(0, ui.KeyUp) {
		a.cursor--
	}
	a.cursor = max(0, min(a.cursor, len(items)-1))
	if c.Shortcut(0, ui.KeyEnter) && len(items) > 0 {
		a.palette = false
		items[a.cursor].run()
		return false
	}
	t := c.Theme()
	ui.Column(c).Fill().Center().Background(sidebarColor(t)).Children(func() {
		ui.Column(c).Width(540).Height(430).Gap(10).Padding(18).Radius(14).Background(t.Background).Border(1, rule(t)).Children(func() {
			inline(c, func() {
				glyph(c, "search", 16, accentBlue(t))
				if ui.TextInput(c, &a.jump).AutoFocus().Grow(1).Placeholder(nt("快速跳转")).Changed() {
					a.cursor = 0
				}
				ui.Button(c, "Esc").OnClick(func() { a.palette = false })
			})
			scrollBody(c, a.jump, func() {
				if len(items) == 0 {
					note(c, nt("暂无匹配项"))
				}
				for n, item := range items {
					row := ui.Row(c.Key(n)).Radius(7).Padding(8, 10)
					if n == a.cursor {
						row.Background(accentBlue(t).Alpha(.1)).ScrollIntoView()
					} else if row.Hovered() {
						row.Background(panelColor(t))
					}
					row.OnClick(func() { a.palette = false; item.run() }).Children(func() { line(c, item.title, 13, ink(t), 560) })
				}
			})
		})
	})
	return true
}
