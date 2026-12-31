//go:build !classic

package main

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/zkevindev/DiskKite/internal/scan"
)

func needsFolder(page int) bool {
	switch page {
	case spacePage, largePage, projectPage, duplicatePage, worktreePage:
		return true
	}
	return false
}
func (a *nativeDashboard) deep() bool {
	return a.page == duplicatePage || a.page == worktreePage || a.page == growthPage || a.page == versionPage
}

func (a *nativeDashboard) deepTabs(c *ui.Context) {
	t := c.Theme()
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		tabs := []struct {
			page        int
			label, icon string
		}{{duplicatePage, "重复文件", "file"}, {worktreePage, "Git 工作树", "ide"}, {growthPage, "空间趋势", "pulse"}, {versionPage, "应用版本", "pkg"}}
		w, _ := c.Size()
		for _, item := range tabs {
			page, label := item.page, nt(item.label)
			if page == versionPage && a.disk.Platform() != "darwin" {
				continue
			}
			color := hint(t)
			tab := ui.Row(c.Key(label)).Label(label).Radius(8).Gap(7).Padding(7, 12).AlignItems(ui.Center)
			if a.page == page {
				color = accentBlue(t)
				tab.Background(color.Alpha(.10))
			} else if tab.Hovered() {
				tab.Background(panelColor(t))
			}
			tab.OnClick(func() {
				if page != a.page {
					a.navigate(page)
				}
			}).Children(func() {
				if w >= 1020 {
					glyph(c, item.icon, 15, color)
				}
				ui.Text(c, label).FontSize(13).TextColor(color).FontWeight(600)
			})
		}
		ui.Spacer(c)
		a.categoryPicker(c)
	})
}

func duplicateRows(report scan.DuplicateReport) []nativeRow {
	var rows []nativeRow
	for i, g := range report.Groups {
		var keeper scan.Copy
		for _, file := range g.Copies {
			if file.Recommended {
				keeper = file
				break
			}
		}
		for _, file := range g.Copies {
			r := nativeRow{
				groupIdx:  i,
				modified:  file.ModifiedAt,
				title:     filepath.Base(file.Path),
				path:      file.Path,
				size:      g.Size,
				trashOnly: file.TrashOnly,
			}
			status := nt("只读")
			if file.Recommended {
				status = nt("保留文件")
			} else if file.ID != "" && keeper.ID != "" && keeper.ID != file.ID && g.Count == len(g.Copies) {
				r.id = file.ID
				r.keeper = keeper.ID
				status = nt("保留 ") + keeper.Path
				if file.TrashOnly {
					status += nt(" · 仅系统回收站/CoW")
				}
			}
			r.detail = fmt.Sprintf(nt("第 %d 组 · %d 份 · %s"), i+1, g.Count, status)
			rows = append(rows, r)
		}
	}
	return rows
}

// Keep the new keeper inside its original verified group. Refreshing or
// changing the keeper drops all previous checks before any file operation.
func (a *nativeDashboard) keepCopy(id string) {
	if id == "" {
		return
	}
	for _, g := range a.extra.copies.Groups {
		if g.Count != len(g.Copies) {
			continue
		}
		for _, file := range g.Copies {
			if file.ID != id {
				continue
			}
			for i := range g.Copies {
				g.Copies[i].Recommended = g.Copies[i].ID == id
			}
			a.resetFilter()
			a.entries = duplicateRows(a.extra.copies)
			return
		}
	}
}

func copyPicks(rows []nativeRow, selected map[string]bool, limit int) []CopySelection {
	var picks []CopySelection
	for _, r := range rows[:min(len(rows), limit)] {
		if r.id != "" && r.keeper != "" && selected[r.id] && r.keeper != r.id {
			picks = append(picks, CopySelection{ID: r.id, Keep: r.keeper})
		}
	}
	return picks
}

var growthKinds = []string{"folders", "projects", "apps"}

func changeText(delta int64) string {
	if delta < 0 {
		return nt("减少 ") + nativeSize(-delta)
	}
	if delta > 0 {
		return nt("增加 ") + nativeSize(delta)
	}
	return nt("无变化")
}

func (a *nativeDashboard) trends(c *ui.Context) {
	t := c.Theme()
	g := a.growth
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		for i, label := range []string{nt("目录"), nt("项目"), nt("应用")} {
			tab := ui.Row(c.Key(label)).Label(label).Radius(7).Padding(6, 12)
			color := hint(t)
			if a.growthIndex == i {
				color = accentBlue(t)
				tab.Background(color.Alpha(.09))
			} else if tab.Hovered() {
				tab.Background(panelColor(t))
			}
			tab.OnClick(func() {
				if a.growthIndex != i {
					a.growthIndex = i
					a.navigate(growthPage)
				}
			}).Children(func() { ui.Text(c, label).FontWeight(600).FontSize(13).TextColor(color) })
		}
		ui.Spacer(c)
		if a.cancel == nil {
			label := nt("记录基准…")
			if g.At != 0 {
				label = nt("替换基准…")
			}
			if a.growthIndex == 2 {
				label = nt("选择应用…")
			}
			if g.At != 0 {
				ui.Button(c, nt("清除基准…")).OnClick(func() {
					if a.confirm(nt("清除当前基准？"), nt("保留所有原始文件。")) {
						err := a.disk.ClearGrowth(g.Kind, g.At)
						if err == nil {
							a.refresh()
						} else {
							a.alert(err)
						}
					}
				})
			}
			ui.Button(c, label).OnClick(a.chooseBaseline)
		}
	})
	if a.pickingApps {
		ui.Text(c, nt("勾选 1 至 12 个应用，记录当前占用以便下次比较。")).TextColor(hint(t)).FontSize(12)
		ui.Scroll(c).Grow(1).Basis(0).MinHeight(0).Children(func() {
			ui.Column(c).FillWidth().Gap(10).Children(func() {
				for _, app := range a.catalog {
					checked := a.selected[app.Path]
					if ui.Checkbox(c.Key(app.Path), &checked, app.Name).Tooltip(app.Path).Changed() {
						if checked {
							a.selected[app.Path] = true
						} else {
							delete(a.selected, app.Path)
						}
					}
				}
			})
		})
		ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
			ui.Textf(c, nt("已选 %d 个应用"), len(a.selected))
			ui.Spacer(c)
			ui.Button(c, nt("取消")).OnClick(func() { a.pickingApps = false; clear(a.selected) })
			if len(a.selected) > 0 && len(a.selected) <= 12 {
				ui.PrimaryButton(c, nt("记录基准…")).OnClick(func() {
					var paths []string
					for _, app := range a.catalog {
						if a.selected[app.Path] {
							paths = append(paths, app.Path)
						}
					}
					a.recordBaseline(paths, strings.Join(paths, "\n"))
				})
			}
		})
		return
	}
	if g.At == 0 {
		a.empty(c, "pulse", nt("暂无可比较的基准"), nt("先记录当前占用，再次扫描时即可比较变化。"))
		return
	}
	ui.Column(c).Padding(13).Gap(6).Radius(10).Background(panelColor(t)).Border(1, rule(t)).Children(func() {
		ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
			glyph(c, "pulse", 18, teal(t))
			ui.Text(c, nativeSize(g.Before)+"   →   "+nativeSize(g.Bytes)).FontSize(17).TextColor(ink(t)).Bold()
			ui.Spacer(c)
			ui.Text(c, changeText(g.Bytes-g.Before)).FontSize(13).TextColor(accentBlue(t)).FontWeight(600)
		})
		line(c, nt("基准  ")+time.UnixMilli(g.At).Format("2006-01-02 15:04")+"    "+a.shortPath(g.Root), 12, hint(t), 480)
	})
	strip(c, []string{nt("所有项目"), nt("全部变化"), nt("占用增长"), nt("占用减少")}, a.changes, func(n int) { a.changes = n; a.limit = 60 })
	var rows []nativeRow
	for _, item := range g.Items {
		if (a.changes == 1 && item.State == "same") || (a.changes == 2 && item.Delta <= 0) || (a.changes == 3 && item.Delta >= 0) {
			continue
		}
		change := changeText(item.Delta)
		if item.State == "new" {
			change = nt("新增")
		} else if item.State == "missing" {
			change = nt("已不在原路径")
		}
		rows = append(rows, nativeRow{title: item.Name, path: item.Path, size: item.Bytes, detail: change + nt(" · 原占用 ") + nativeSize(item.Before)})
	}
	a.rowList(c, a.filtered(rows), nt("搜索名称或路径"))
}

func (a *nativeDashboard) chooseBaseline() {
	if a.growthIndex == 2 {
		a.catalog = a.disk.Applications()
		if len(a.catalog) == 0 {
			a.notice = nt("未找到支持的应用")
			return
		}
		a.selected = map[string]bool{}
		a.pickingApps = true
		return
	}
	loc, err := a.disk.ChooseGrowthFolder()
	if err != nil {
		a.notice = err.Error()
		return
	}
	if loc.Path != "" {
		a.recordBaseline(nil, loc.Path)
	}
}

func (a *nativeDashboard) recordBaseline(paths []string, scope string) {
	expected, kind := a.growth.At, growthKinds[a.growthIndex]
	prompt := nt("记录当前空间占用？")
	if expected != 0 {
		prompt = nt("替换这个分类现有的空间基准？")
	}
	answer, err := mygo.Dialog.Message(mygo.MessageOptions{Parent: a.win, Title: "DiskKite", Message: prompt, Detail: scope + nt("\n\n仅在本机保存路径和容量记录，保留原始文件。"), Buttons: []string{nt("取消"), nt("确认记录")}, CancelButton: 0, DefaultButton: 0})
	if err != nil {
		a.notice = err.Error()
		return
	}
	if answer.Button != 1 {
		return
	}
	a.pickingApps = false
	a.runAction(func(ctx context.Context) (string, bool, error) {
		_, err := a.disk.RecordGrowth(ctx, kind, paths, expected)
		return nt("已记录空间基准"), false, err
	})
}
