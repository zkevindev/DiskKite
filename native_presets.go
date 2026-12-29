//go:build !classic

package main

import (
	"context"
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
)

func (a *nativeDashboard) presetView(c *ui.Context) {
	if a.presetID != "" {
		r := a.extra.review
		inline(c, func() {
			ui.Button(c, nt("返回方案")).OnClick(func() { a.presetID = ""; a.resetFilter(); a.refresh() })
			name := r.PresetName
			if a.cfg.Language == "en" && r.PresetNameEn != "" {
				name = r.PresetNameEn
			}
			ui.Text(c, name).Grow(1).MinWidth(0).MaxLines(1).Bold()
			ui.Text(c, nativeSize(r.TotalBytes)).Bold()
		})
		for _, item := range r.ExternalModules {
			inline(c, func() {
				ui.Text(c, item.Title+" · "+nativeSize(item.ActionableBytes)).FontSize(12).Tooltip(item.Note)
				ui.Spacer(c)
				ui.Button(c.Key(item.Key), nt("单独核对")).OnClick(func() { a.openCategory(item.Key) })
			})
		}
		a.rowList(c, a.filtered(a.entries), nt("搜索方案中的文件"))
		return
	}
	if a.creating {
		ui.TextInput(c, &a.presetName).Placeholder(nt("方案名称")).FillWidth()
		ui.TextInput(c, &a.presetDesc).Placeholder(nt("说明（可选）")).FillWidth()
		modules := a.disk.PresetModules()
		scrollBody(c, "modules", func() {
			for _, m := range modules {
				title := m.Title
				if a.cfg.Language == "en" {
					title = m.TitleEn
				}
				yes := a.selected[m.Key]
				if ui.Checkbox(c.Key(m.Key), &yes, title).Changed() {
					a.selected[m.Key] = yes
				}
			}
		})
		inline(c, func() {
			ui.Button(c, nt("取消")).OnClick(func() { a.creating = false; clear(a.selected) })
			ui.Spacer(c)
			ui.PrimaryButton(c, nt("保存方案")).OnClick(func() {
				var keys []string
				for _, m := range modules {
					if a.selected[m.Key] {
						keys = append(keys, m.Key)
					}
				}
				list, err := a.disk.SavePreset(strings.TrimSpace(a.presetName), a.presetDesc, keys)
				a.alert(err)
				if err == nil {
					a.extra.presets = list
					a.creating = false
					clear(a.selected)
				}
			})
		})
		return
	}
	inline(c, func() {
		ui.Button(c, nt("返回体检")).OnClick(func() { a.navigate(checkupPage) })
		ui.Spacer(c)
		ui.PrimaryButton(c, nt("新建方案")).OnClick(func() { a.creating = true; a.presetName = ""; a.presetDesc = ""; a.selected = map[string]bool{} })
	})
	scrollBody(c, "presets", func() {
		for _, p := range a.extra.presets {
			title, desc := p.Name, p.Description
			if a.cfg.Language == "en" && p.NameEn != "" {
				title, desc = p.NameEn, p.DescEn
			}
			panel(c, title, func() {
				note(c, desc)
				inline(c, func() {
					if !p.BuiltIn {
						ui.Button(c, nt("删除方案…")).OnClick(func() {
							if !a.confirm(nt("删除这个自定义方案？"), p.Name) {
								return
							}
							list, err := a.disk.DeletePreset(p.ID)
							a.alert(err)
							if err == nil {
								a.extra.presets = list
							}
						})
					}
					ui.Spacer(c)
					ui.Button(c, nt("只读扫描")).OnClick(func() {
						a.background(func(ctx context.Context) (func(), error) {
							report, err := a.disk.RunPreset(ctx, p.ID)
							return func() {
								var lines []string
								for _, cat := range report.Categories {
									lines = append(lines, cat.Title+" · "+nativeSize(cat.ActionableBytes))
								}
								a.notice = fmt.Sprintf("%s  ·  %s", nativeSize(report.ActionableBytes), strings.Join(lines, "    "))
							}, err
						})
					})
					ui.Button(c, nt("聚合核对…")).OnClick(func() { a.invalidateCheckup(); a.presetID = p.ID; a.resetFilter(); a.refresh() })
				})
			})
		}
	})
}
func (a *nativeDashboard) openCategory(key string) {
	if key == "safe" {
		a.navigate(cachePage)
		return
	}
	a.navigate(checkupPage)
	a.category = key
	a.grade = 3
}
