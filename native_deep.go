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
	return a.page == duplicatePage || a.page == worktreePage || a.page == growthPage
}

func (a *nativeDashboard) deepTabs(c *ui.Context) {
	t := c.Theme()
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		for n, label := range []string{"重复文件", "Git 工作树", "空间趋势"} {
			page := []int{duplicatePage, worktreePage, growthPage}[n]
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
				glyph(c, []string{"file", "ide", "pulse"}[n], 15, color)
				ui.Text(c, label).FontSize(13).TextColor(color).FontWeight(600)
			})
		}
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
			r := nativeRow{title: filepath.Base(file.Path), path: file.Path, size: g.Size}
			status := "只读"
			if file.Recommended {
				status = "保留文件"
			} else if file.ID != "" && keeper.ID != "" && keeper.ID != file.ID && g.Count == len(g.Copies) {
				r.id = file.ID
				r.keeper = keeper.ID
				status = "保留 " + keeper.Path
			}
			r.detail = fmt.Sprintf("第 %d 组 · %d 份 · %s", i+1, g.Count, status)
			rows = append(rows, r)
		}
	}
	return rows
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
		return "减少 " + formatPrettyBytes(-delta)
	}
	if delta > 0 {
		return "增加 " + formatPrettyBytes(delta)
	}
	return "无变化"
}

func (a *nativeDashboard) trends(c *ui.Context) {
	t := c.Theme()
	g := a.growth
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		for i, label := range []string{"目录", "项目", "应用"} {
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
			label := "记录基准…"
			if g.At != 0 {
				label = "替换基准…"
			}
			if a.growthIndex == 2 {
				label = "选择应用…"
			}
			ui.Button(c, label).OnClick(a.chooseBaseline)
		}
	})
	if a.pickingApps {
		ui.Text(c, "勾选 1 至 12 个应用，记录当前占用以便下次比较。").TextColor(hint(t)).FontSize(12)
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
			ui.Textf(c, "已选 %d 个应用", len(a.selected))
			ui.Spacer(c)
			ui.Button(c, "取消").OnClick(func() { a.pickingApps = false; clear(a.selected) })
			if len(a.selected) > 0 && len(a.selected) <= 12 {
				ui.PrimaryButton(c, "记录基准…").OnClick(func() {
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
		a.empty(c, "pulse", "暂无可比较的基准", "先记录当前占用，再次扫描时即可比较变化。")
		return
	}
	ui.Column(c).Padding(13).Gap(6).Radius(10).Background(panelColor(t)).Border(1, rule(t)).Children(func() {
		ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
			glyph(c, "pulse", 18, teal(t))
			ui.Text(c, formatPrettyBytes(g.Before)+"   →   "+formatPrettyBytes(g.Bytes)).FontSize(17).TextColor(ink(t)).Bold()
			ui.Spacer(c)
			ui.Text(c, changeText(g.Bytes-g.Before)).FontSize(13).TextColor(accentBlue(t)).FontWeight(600)
		})
		line(c, "基准  "+time.UnixMilli(g.At).Format("2006-01-02 15:04")+"    "+a.shortPath(g.Root), 12, hint(t), 480)
	})
	var rows []nativeRow
	q := strings.ToLower(strings.TrimSpace(a.query))
	for _, item := range g.Items {
		if q != "" && !strings.Contains(strings.ToLower(item.Name+" "+item.Path), q) {
			continue
		}
		change := changeText(item.Delta)
		if item.State == "new" {
			change = "新增"
		} else if item.State == "missing" {
			change = "已不在原路径"
		}
		rows = append(rows, nativeRow{title: item.Name, path: item.Path, size: item.Bytes, detail: change + " · 原占用 " + formatPrettyBytes(item.Before)})
	}
	a.rowList(c, rows, "搜索名称或路径")
}

func (a *nativeDashboard) chooseBaseline() {
	if a.growthIndex == 2 {
		a.catalog = a.disk.Applications()
		if len(a.catalog) == 0 {
			a.notice = "未找到支持的应用"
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
	prompt := "记录当前空间占用？"
	if expected != 0 {
		prompt = "替换这个分类现有的空间基准？"
	}
	answer, err := mygo.Dialog.Message(mygo.MessageOptions{Parent: a.win, Title: "DiskKite", Message: prompt, Detail: scope + "\n\n仅在本机保存路径和容量记录，保留原始文件。", Buttons: []string{"取消", "确认记录"}, CancelButton: 0, DefaultButton: 0})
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
		return "已记录空间基准", false, err
	})
}
