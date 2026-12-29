//go:build !classic

package main

import (
	"fmt"
	"path/filepath"
	"time"

	"github.com/egoist/mygo/ui"
)

func (a *nativeDashboard) system(c *ui.Context) {
	t := c.Theme()
	h := a.health
	if h.CollectedAt == 0 {
		a.empty(c, "pulse", "暂无系统状态", "点击重新扫描获取当前状态")
		return
	}
	ui.Row(c).Gap(9).AlignItems(ui.Center).Children(func() {
		glyph(c, "pulse", 17, teal(t))
		ui.Text(c, h.OSVersion+"  ·  "+h.Arch).TextColor(ink(t)).FontSize(13).FontWeight(580)
		ui.Spacer(c)
		ui.Text(c, "已运行 "+formatPrettyUptime(h.UptimeSeconds)).TextColor(hint(t)).FontSize(12)
	})
	ui.Scroll(c).Grow(1).Basis(0).MinHeight(0).Children(func() {
		ui.Column(c).Gap(12).FillWidth().Children(func() {
			meter := func(icon, title, sub string, used float64, color ui.Color) {
				ui.Column(c).Gap(12).Padding(16).Grow(1).Basis(0).MinWidth(0).Background(panelColor(t)).Border(1, rule(t)).Radius(12).Children(func() {
					ui.Row(c).Gap(9).AlignItems(ui.Center).Children(func() {
						tileIcon(c, icon, color)
						ui.Text(c, title).FontWeight(600).TextColor(ink(t))
						ui.Spacer(c)
						ui.Textf(c, "%.1f%%", used).FontSize(21).Bold().TextColor(color)
					})
					ui.Row(c).Height(6).Radius(3).Background(rule(t)).Children(func() {
						pct := float32(max(0, min(100, used)))
						ui.Box(c).Basis(0).Grow(pct).Height(6).Radius(3).Background(color)
						ui.Box(c).Basis(0).Grow(100 - pct)
					})
					line(c, sub, 12, hint(t), 500)
				})
			}
			ui.Row(c).Gap(12).Children(func() {
				meter("cpu", "CPU 使用率", fmt.Sprintf("%s · %d 核", h.CPU.Model, h.CPU.Cores), h.CPU.UsedPct, accentBlue(t))
				meter("grid", "内存占用", formatPrettyBytes(int64(h.Memory.AvailableBytes))+" 可用 · 共 "+formatPrettyBytes(int64(h.Memory.TotalBytes)), h.Memory.UsedPct, violet(t))
			})
			ui.Row(c).Gap(12).Children(func() {
				if h.Volume.Total > 0 {
					meter("drive", "磁盘占用", formatPrettyBytes(h.Volume.Available)+" 可用 · 共 "+formatPrettyBytes(h.Volume.Total), 100*(1-float64(h.Volume.Available)/float64(h.Volume.Total)), teal(t))
				}
				if h.Battery.Present {
					meter("pulse", "剩余电量", fmt.Sprintf("电池循环 %d 次", h.Battery.Cycles), float64(h.Battery.Percent), accentBlue(t))
				}
			})
			if len(h.LaunchAgents) > 0 {
				ui.Textf(c, "启动项  ·  %d", len(h.LaunchAgents)).FontSize(15).Bold().TextColor(ink(t))
				for _, item := range h.LaunchAgents[:min(a.limit, len(h.LaunchAgents))] {
					ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
						glyph(c, "settings", 16, hint(t))
						ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() { line(c, item.Label, 13, ink(t), 580); line(c, a.shortPath(item.Path), 12, hint(t), 450) })
						if item.Disabled {
							chip(c, "已禁用", hint(t))
						} else if item.RunAtLoad {
							chip(c, "加载时运行", teal(t))
						}
					})
					divider(c)
				}
				a.showMore(c, len(h.LaunchAgents))
			}
		})
	})
	ui.Text(c, "采集时间  ·  "+time.UnixMilli(h.CollectedAt).Format("2006-01-02 15:04:05")).FontSize(12).TextColor(hint(t))
}
func (a *nativeDashboard) references(c *ui.Context) {
	t := c.Theme()
	ui.Row(c).Padding(14).Radius(10).Background(panelColor(t)).Border(1, rule(t)).AlignItems(ui.Center).Gap(12).Children(func() {
		tileIcon(c, "search", accentBlue(t))
		ui.Column(c).Grow(1).MinWidth(0).Gap(5).Children(func() {
			ui.Text(c, "扫描项目依赖").FontSize(14).Bold().TextColor(ink(t))
			ui.Text(c, "体检时会额外检查这些目录对工具链和容器镜像的引用。更改后请重新体检。").FontSize(12).TextColor(hint(t)).MaxLines(2)
		})
	})
	if len(a.roots) == 0 {
		a.empty(c, "folder", "还没有添加目录", "点击右上角的「添加项目目录」选择工作区")
		return
	}
	ui.Textf(c, "已添加目录  ·  %d", len(a.roots)).FontWeight(600).FontSize(13).TextColor(hint(t))
	ui.Scroll(c).Grow(1).Basis(0).MinHeight(0).Children(func() {
		ui.Column(c).FillWidth().Children(func() {
			for _, root := range a.roots {
				ui.Row(c.Key(root)).Gap(12).Padding(12, 6).AlignItems(ui.Center).Children(func() {
					tileIcon(c, "folder", accentBlue(t))
					ui.Column(c).Grow(1).MinWidth(0).Gap(5).Children(func() {
						line(c, filepath.Base(root), 14, ink(t), 600)
						ui.Text(c, a.shortPath(root)).TextColor(hint(t)).FontSize(12).MaxLines(2).Ellipsis("…").Tooltip(root)
					})
					ui.Button(c, "移除").OnClick(func() { a.showRoots(a.disk.RemoveReferenceRoot(root)) })
				})
				divider(c)
			}
		})
	})
	ui.Text(c, "移除目录只会更新扫描范围，保留原始文件。").FontSize(12).TextColor(hint(t))
}
