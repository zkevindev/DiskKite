//go:build !classic

package main

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
)

var versionSources = map[string]string{
	"installed": "已安装", "backup": "旧版备份", "rollback": "回退备份", "hidden": "隐藏应用",
	"desktop": "桌面", "download": "下载目录", "icloud": "iCloud", "update": "更新暂存",
}

func versionRows(r AppVersionReport) []nativeRow {
	var rows []nativeRow
	for _, v := range r.Items {
		labels := []string{nt(map[string]string{recommended: "推荐清理", review: "需人工确认", keep: "建议保留"}[v.Level]), nt(versionSources[v.Source])}
		if v.Channel != "" {
			labels = append(labels, v.Channel)
		}
		labels = append(labels, nt(v.Reason))
		title := v.Name
		if v.Version != "" {
			title += "  " + v.Version
		}
		if v.KeeperVersion != "" && v.KeeperVersion != v.Version {
			title += fmt.Sprintf(nt("  ·  已安装 %s"), v.KeeperVersion)
		}
		id := v.ID
		if v.Level == keep || !v.Eligible {
			id = ""
		}
		rows = append(rows, nativeRow{title: title, detail: strings.Join(labels, " · "), path: v.Path, size: v.Bytes, group: v.Level, id: id, modified: v.ModifiedAt, match: v.BundleID + " " + v.Team + " " + v.Fingerprint})
	}
	return rows
}

func (a *nativeDashboard) versionView(c *ui.Context) {
	r := a.extra.versions
	if a.cancel != nil {
		note(c, nt("正在核对版本、签名与文件占用…"))
		return
	}
	if !a.loaded {
		return
	}
	t := c.Theme()
	counts := map[string]int{"": len(r.Items)}
	for _, v := range r.Items {
		counts[v.Level]++
	}
	ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
		for _, grade := range []string{"", recommended, review, keep} {
			text := nt(map[string]string{"": "全部", recommended: "推荐清理", review: "需人工确认", keep: "建议保留"}[grade])
			tab := ui.Row(c.Key(text)).Label(text).Padding(6, 9).Radius(8)
			color := hint(t)
			if a.groupFilter == grade {
				color = accentBlue(t)
				tab.Background(color.Alpha(.1))
			} else if tab.Hovered() {
				tab.Background(panelColor(t))
			}
			tab.OnClick(func() { clear(a.selected); a.onlyEligible = false; a.groupFilter = grade; a.limit = 60 }).Children(func() {
				ui.Textf(c, "%s  %d", text, counts[grade]).FontSize(12).FontWeight(600).TextColor(color)
			})
		}
	})
	note(c, fmt.Sprintf(nt("已检查 %d 项 · 可选副本 %s · 仅移走程序包，保留共享数据与设置"), r.Scanned, nativeSize(r.EligibleBytes)))
	if r.Warnings > 0 {
		note(c, fmt.Sprintf(nt("有 %d 项无法完整核实，已跳过或锁定"), r.Warnings))
	}
	a.rowList(c, a.filtered(a.entries), nt("搜索应用、通道、标识或路径"))
}

func (a *nativeDashboard) versionEvidence(c *ui.Context, path string) {
	for _, v := range a.extra.versions.Items {
		if v.Path != path {
			continue
		}
		if v.Running && v.Reason != "正在运行或文件被占用" {
			note(c, nt("正在运行或文件被占用"))
		}
		if v.Keeper != "" {
			ui.Text(c, nt("保留版本")+"  "+v.KeeperVersion+"\n"+v.Keeper).Selectable().FontSize(13)
		}
		team := v.Team
		if v.AdHoc {
			team = nt("本地临时签名")
		}
		for _, pair := range [][2]string{
			{"Bundle ID", v.BundleID}, {"构建版本", v.Build}, {"签名团队", team}, {"CDHash", v.Fingerprint},
			{"最近使用", when(v.LastUsedAt)}, {"最近修改", when(v.ModifiedAt)},
		} {
			if pair[1] != "" {
				ui.Text(c, nt(pair[0])+"  "+pair[1]).FontSize(12).Selectable()
			}
		}
		return
	}
}
