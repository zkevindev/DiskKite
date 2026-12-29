//go:build !classic

package main

import (
	"context"
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
)

func (a *nativeDashboard) categoryDetails(c *ui.Context) {
	var labels, groups []string
	switch a.category {
	case "docker":
		if n := a.details.images.SharedBytes; n > 0 {
			note(c, fmt.Sprintf(nt("共享及未归属镜像层 %s · 计入建议保留，明细按独占层统计。"), nativeSize(n)))
		}
	case "appcaches":
		labels = []string{nt("全部来源"), nt("浏览器"), nt("通讯"), nt("日志"), "iCloud"}
		groups = []string{"", "browser", "messenger", "logs", "icloud"}
	case "aimodels":
		labels = []string{nt("全部分类"), nt("模型"), nt("Agent 缓存"), nt("Agent 数据")}
		groups = []string{"", "model", "agent-cache", "agent-data"}
	case "xcode":
		field(c, nt("至少未修改 · 天"), func() {
			numberStrip(c, a.xcodeDays, []int{0, 30, 90}, func(days int) {
				clear(a.selected)
				a.background(func(ctx context.Context) (func(), error) {
					r, e := a.disk.XcodeStorage(ctx, days)
					return func() { a.xcodeDays = days; a.details.xcode = r; a.syncXcodeTotals() }, e
				})
			})
		})
	}
	if len(groups) > 0 {
		idx := 0
		for i, g := range groups {
			if a.groupFilter == g {
				idx = i
			}
		}
		strip(c, labels, idx, func(n int) { clear(a.selected); a.limit = 60; a.groupFilter = groups[n] })
	}
	if a.groupFilter == "icloud" {
		note(c, nt("释放已同步文件的本地副本，保留云端文件。"))
	}
	rows := a.details.categoryRows(a.category, nativeLevels[a.grade], "", a.groupFilter == "icloud")
	a.rowList(c, a.filtered(rows), nt("搜索名称、路径或判断依据"))
}
func (a *nativeDashboard) syncXcodeTotals() {
	a.advisor.resetScan()
	for n, cat := range a.report.Categories {
		if cat.Key != "xcode" {
			continue
		}
		a.report.ActionableBytes -= cat.ActionableBytes
		a.report.RecommendedBytes -= cat.RecommendedBytes
		a.report.ReviewBytes -= cat.ReviewBytes
		a.report.KeepBytes -= cat.KeepBytes
		a.report.Warnings += a.details.xcode.Warnings - cat.Warnings
		cat.Warnings = a.details.xcode.Warnings
		kept := a.report.Issues[:0]
		for _, item := range a.report.Issues {
			if item.Category != "xcode" {
				kept = append(kept, item)
			}
		}
		a.report.Issues = kept
		new(scanIssues).appendTo(&a.report, "xcode", cat.Warnings, true)
		cat.GradeTotals = GradeTotals{}
		cat.TotalBytes = 0
		for _, i := range a.details.xcode.Items {
			cat.TotalBytes += i.Bytes
			switch i.Level {
			case recommended:
				cat.RecommendedBytes += i.Bytes
			case review:
				cat.ReviewBytes += i.Bytes
			default:
				cat.KeepBytes += i.Bytes
			}
		}
		cat.ActionableBytes = cat.RecommendedBytes + cat.ReviewBytes
		a.report.Categories[n] = cat
		a.report.ActionableBytes += cat.ActionableBytes
		a.report.RecommendedBytes += cat.RecommendedBytes
		a.report.ReviewBytes += cat.ReviewBytes
		a.report.KeepBytes += cat.KeepBytes
	}
}
func (a *nativeDashboard) fileControls(c *ui.Context) {
	o := a.options()
	switch a.page {
	case projectPage, largePage, duplicatePage, cachePage:
		field(c, map[int]string{projectPage: nt("至少未修改 · 天"), cachePage: nt("至少未修改 · 天"), duplicatePage: nt("文件下限 · MiB"), largePage: nt("文件下限 · MiB")}[a.page], func() {
			switch a.page {
			case cachePage:
				numberStrip(c, o.cacheAge, []int{7, 30, 90}, func(v int) { a.cacheAge = v; a.refresh() })
			case projectPage:
				numberStrip(c, o.projectAge, []int{30, 90, 180}, func(v int) { a.projectAge = v; a.refresh() })
			case largePage:
				numberStrip(c, o.largeMin, []int{10, 100, 500, 1024}, func(v int) { a.largeMin = v; a.refresh() })
			case duplicatePage:
				numberStrip(c, o.dupMin, []int{1, 10, 100, 1024}, func(v int) { a.dupMin = v; a.refresh() })
			}
		})
		if a.page == cachePage {
			if a.devKind != "" {
				ui.Button(c, nt("全部工具")).OnClick(func() { a.devKind = ""; a.refresh() })
			} else if len(a.extra.dev.Groups) > 0 {
				labels := []string{nt("全部工具")}
				for _, g := range a.extra.dev.Groups {
					size := int64(0)
					if v := g.Eligible[o.cacheAge]; v != nil {
						size = v.Bytes
					}
					labels = append(labels, g.Name+"  ·  "+nativeSize(size)+" / "+nativeSize(g.Recognized.Bytes))
				}
				label := labels[0]
				inline(c, func() {
					if ui.Select(c, &label, labels).Width(315).Changed() {
						for i, x := range labels {
							if x == label && i > 0 {
								a.devKind = a.extra.dev.Groups[i-1].Kind
								a.refresh()
								break
							}
						}
					}
					note(c, nt("可移入 / 已识别"))
				})
			}
		}
	case recoveryPage:
		if r := a.extra.recovery; r != nil {
			inline(c, func() {
				note(c, fmt.Sprintf(nt("%d 批 · 实际占用 %s · 超过 30 天 %s"), r.Batches, nativeSize(r.AllocatedBytes), nativeSize(r.ThirtyDays.Bytes)))
				ui.Spacer(c)
				ui.Button(c, nt("查看回收区")).OnClick(func() { a.alert(a.disk.RevealRecovery()) })
			})
			if len(a.entries) > 0 {
				inline(c, func() {
					labels := []string{nt("全部批次")}
					batches := map[string]string{}
					choice := labels[0]
					for _, item := range a.entries {
						if item.match == "" || batches[item.match] != "" {
							continue
						}
						label := fmt.Sprintf("%d · %s", len(labels), when(item.stored))
						batches[item.match] = label
						labels = append(labels, label)
						if item.match == a.recoveryBatch {
							choice = label
						}
					}
					if ui.Select(c, &choice, labels).Width(227).Changed() {
						a.recoveryBatch = ""
						for id, label := range batches {
							if label == choice {
								a.recoveryBatch = id
								break
							}
						}
						clear(a.selected)
						a.limit = 60
					}
					if ui.Checkbox(c, &a.agedOnly, nt("已存放 30 天以上")).Changed() {
						clear(a.selected)
						a.limit = 60
					}
				})
			}
		}
	}
}
func (a *nativeDashboard) categoryPicker(c *ui.Context) {
	labels := []string{nt("更多分析")}
	keys := []string{""}
	for _, m := range a.disk.PresetModules() {
		if m.MacOnly && a.disk.Platform() != "darwin" {
			continue
		}
		label := m.Title
		if a.cfg.Language == "en" {
			label = m.TitleEn
		}
		labels = append(labels, label)
		keys = append(keys, m.Key)
	}
	label := labels[0]
	if ui.Select(c, &label, labels).Width(135).Changed() {
		for i, x := range labels {
			if i > 0 && strings.EqualFold(label, x) {
				a.openCategory(keys[i])
				return
			}
		}
	}
}
