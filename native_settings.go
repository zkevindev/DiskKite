//go:build !classic

package main

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
)

func (a *nativeDashboard) saveConfig(cfg Settings) {
	saved, err := a.disk.SaveSettings(cfg)
	a.alert(err)
	if err == nil {
		a.syncConfig(saved)
	}
}
func (a *nativeDashboard) syncConfig(s Settings) {
	a.cfg = s
	englishUI.Store(s.Language == "en")
	decimalUI.Store(s.Unit == "decimal")
	a.theme = map[string]int{"system": 0, "light": 1, "dark": 2}[s.Theme]
	a.cacheAge, a.projectAge, a.largeMin = s.DeveloperDays, s.ProjectDays, s.LargeMinMiB
}
func (a *nativeDashboard) settingsView(c *ui.Context) {
	strip(c, []string{nt("外观与扫描"), nt("保护与排除"), nt("空间预警"), nt("数据与更新")}, a.settingsTab, func(n int) { a.settingsTab = n; a.resetFilter(); a.refresh() })
	if !a.loaded && a.settingsTab != 0 {
		if a.cancel == nil {
			ui.Button(c, nt("重试")).OnClick(a.refresh)
		}
		return
	}
	scrollBody(c, a.settingsTab, func() {
		switch a.settingsTab {
		case 0:
			a.preferences(c)
		case 1:
			a.rulesView(c)
		case 2:
			a.guardView(c)
		case 3:
			a.localView(c)
		}
	})
}
func (a *nativeDashboard) preferences(c *ui.Context) {
	s := a.cfg
	pick := func(label string, values []string, v *string, labels ...string) {
		field(c, label, func() {
			idx := 0
			for i, x := range values {
				if *v == x {
					idx = i
				}
			}
			strip(c, labels, idx, func(n int) { *v = values[n]; a.saveConfig(s) })
		})
	}
	toggle := func(label string, b *bool) {
		field(c, label, func() {
			if ui.Switch(c, b).Label(label).Changed() {
				a.saveConfig(s)
			}
		})
	}
	panel(c, nt("外观与启动"), func() {
		pick(nt("语言"), []string{"zh", "en"}, &s.Language, nt("简体中文"), "English")
		pick(nt("外观"), []string{"system", "light", "dark"}, &s.Theme, nt("跟随系统"), nt("浅色"), nt("深色"))
		pick(nt("空间单位"), []string{"binary", "decimal"}, &s.Unit, "GiB", "GB")
		pick(nt("启动页"), []string{"checkup", "analysis", "cleanup", "safe"}, &s.StartView, nt("空间体检"), nt("空间分析"), nt("工具缓存"), nt("安全清理"))
		toggle(nt("显示菜单栏或托盘图标"), &s.ShowMenuBar)
		if s.ShowMenuBar {
			toggle(nt("关闭窗口时保留在托盘"), &s.CloseToTray)
		}
	})
	panel(c, nt("AI 深入分析"), func() {
		label := nt("本地规则")
		if s.Advisor.Provider != "" {
			label = s.Advisor.Model
		}
		inline(c, func() {
			ui.Text(c, label).FontSize(13).MaxLines(1).Ellipsis("…").Grow(1).MinWidth(0)
			ui.Button(c, nt("模型设置")).OnClick(a.editAdvisor)
		})
	})
	panel(c, nt("扫描默认值"), func() {
		toggle(nt("体检后自动记录容量"), &s.AutoRecordSpace)
		note(c, nt("仅在本机保留最近 90 条容量读数。每小时记录一次，变化达到 1 GiB 时提前记录。"))
		for _, p := range []struct {
			title  string
			field  *int
			values []int
		}{
			{nt("安全清理 · 天"), &s.DeveloperDays, []int{7, 30, 90}},
			{nt("项目清理 · 天"), &s.ProjectDays, []int{30, 90, 180}},
			{nt("大文件 · MiB"), &s.LargeMinMiB, []int{10, 100, 500, 1024}},
		} {
			field(c, p.title, func() { numberStrip(c, *p.field, p.values, func(v int) { *p.field = v; a.saveConfig(s) }) })
		}
	})
	field(c, nt("偏好自动保存在本机"), func() {
		ui.Button(c, nt("恢复默认设置…")).OnClick(func() {
			if !a.confirm(nt("恢复默认设置？"), nt("保留保护路径、快照和回收区记录。")) {
				return
			}
			saved, err := a.disk.ResetSettings()
			a.alert(err)
			if err == nil {
				a.advisor = advisorState{}
				a.syncConfig(saved)
			}
		})
	})
}
func numberStrip(c *ui.Context, v int, values []int, on func(int)) {
	var labels []string
	idx := 0
	for i, x := range values {
		labels = append(labels, strconv.Itoa(x))
		if x == v {
			idx = i
		}
	}
	strip(c, labels, idx, func(n int) { on(values[n]) })
}
func (a *nativeDashboard) rulesView(c *ui.Context) {
	panel(c, nt("永久保护"), func() {
		field(c, nt("受保护路径将从支持的清理候选中排除"), func() {
			ui.Button(c, nt("添加目录…")).OnClick(func() {
				paths, err := a.disk.ChooseProtectedPath()
				a.alert(err)
				if err == nil {
					a.extra.protected = paths
					a.invalidateCheckup()
				}
			})
		})
		for _, path := range a.extra.protected {
			inline(c, func() {
				ui.Text(c, a.shortPath(path)).Grow(1).MinWidth(0).MaxLines(2).Tooltip(path)
				ui.Button(c.Key(path), nt("移除")).OnClick(func() {
					if !a.confirm(nt("取消此路径的保护？"), path) {
						return
					}
					paths, err := a.disk.RemoveProtectedPath(path)
					a.alert(err)
					if err == nil {
						a.extra.protected = paths
						a.invalidateCheckup()
					}
				})
			})
		}
	})
	panel(c, nt("扫描排除规则"), func() {
		note(c, nt("大文件和重复文件扫描会跳过这些名称或相对路径。每行一条。"))
		ui.TextArea(c, &a.exclusions).Height(112).FillWidth()
		inline(c, func() {
			ui.PrimaryButton(c, nt("保存排除规则")).OnClick(func() {
				lines, err := a.disk.SaveExclusions(strings.Split(a.exclusions, "\n"))
				a.alert(err)
				if err == nil {
					a.exclusions = strings.Join(lines, "\n")
					a.notice = nt("已保存")
				}
			})
			ui.Spacer(c)
			ui.Button(c, nt("项目引用目录")).OnClick(func() { a.navigate(referencePage) })
		})
	})
}
func (a *nativeDashboard) guardView(c *ui.Context) {
	status := a.extra.guard
	if !status.Supported {
		note(c, nt("定时预警仅支持 macOS"))
		return
	}
	panel(c, nt("定时检查"), func() {
		field(c, nt("启用本机后台任务"), func() { ui.Switch(c, &a.guard.Enabled) })
		field(c, nt("检查周期"), func() {
			idx := 0
			if a.guard.Interval == "weekly" {
				idx = 1
			}
			strip(c, []string{nt("每天"), nt("每周")}, idx, func(i int) { a.guard.Interval = []string{"daily", "weekly"}[i] })
		})
		field(c, nt("可用空间低于 · GiB"), func() { ui.TextInput(c, &a.low).Width(100) })
		field(c, nt("占用增长超过 · GiB"), func() { ui.TextInput(c, &a.spike).Width(100) })
		note(c, nt("启用后将安装用户级定时任务。只记录快照和提醒，不自动清理。"))
		inline(c, func() {
			for _, save := range []bool{true, false} {
				label := nt("立即检查")
				if save {
					label = nt("保存预警设置…")
				}
				ui.Button(c, label).OnClick(func() {
					cfg := a.guard
					cfg.LowFreeGiB, _ = strconv.Atoi(strings.TrimSpace(a.low))
					cfg.SpikeWarnGiB, _ = strconv.Atoi(strings.TrimSpace(a.spike))
					if _, err := validateGuardConfig(cfg); err != nil {
						a.alert(err)
						return
					}
					if save && !a.confirm(nt("更新本机定时任务？"), nt("将按当前设置启用、修改或停用周期检查。")) {
						return
					}
					a.runAction(func(ctx context.Context) (string, bool, error) {
						var err error
						if save {
							_, err = a.disk.ConfigureGuard(cfg)
						} else {
							_, err = a.disk.RunGuardCheck(ctx, cfg.LowFreeGiB, cfg.SpikeWarnGiB, false)
						}
						return nt("操作完成"), false, err
					})
				})
			}
		})
	})
	panel(c, nt("上次检查"), func() {
		note(c, when(status.LastRunAt)+"  ·  "+nativeSize(status.LastFreeBytes))
		note(c, status.LastAlert)
	})
}
func (a *nativeDashboard) localView(c *ui.Context) {
	d := a.extra.local
	panel(c, nt("数据与权限"), func() {
		note(c, d.ConfigDir+"  ·  "+nativeSize(d.ConfigBytes))
		note(c, d.RecoveryDir+"  ·  "+nativeSize(d.RecoveryBytes))
		note(c, fmt.Sprintf(nt("容量记录 %d  ·  基准 %d  ·  排除规则 %d"), d.HistoryCount, d.GrowthCount, d.ExclusionCount))
		inline(c, func() {
			ui.Button(c, nt("打开数据目录")).OnClick(func() { a.alert(a.disk.RevealLocalData()) })
			if a.disk.Platform() == "darwin" {
				ui.Button(c, nt("完全磁盘访问权限…")).OnClick(func() { a.alert(a.disk.OpenPrivacySettings()) })
				note(c, d.FullDiskAccess)
			}
		})
	})
	panel(c, nt("本地 AI / MCP 接入"), func() {
		note(c, nt("默认关闭，按需在 Claude Code、Cursor 或 Codex 中配置只读 MCP Server，让 AI 直接排查空间占用、文件锁与历史突降，绝不自动删除文件。"))
		ui.Text(c, mcpConfigSnippet()).Selectable().FontSize(11)
	})
	panel(c, "DiskKite  ·  "+a.disk.AppVersion(), func() {
		field(c, nt("启动时从 GitHub 检查更新"), func() {
			s := a.cfg
			if ui.Switch(c, &s.AutoCheckUpdates).Changed() {
				a.saveConfig(s)
			}
		})
		inline(c, func() {
			ui.Button(c, nt("检查更新")).OnClick(func() {
				a.background(func(ctx context.Context) (func(), error) {
					info, err := a.disk.CheckUpdate(ctx)
					return func() {
						a.update = info
						if !info.HasUpdate {
							a.notice = nt("当前已是最新版本")
						}
					}, err
				})
			})
			if a.update.HasUpdate {
				ui.Text(c, a.update.Latest).Bold()
				ui.Button(c, nt("查看发布页")).OnClick(func() { a.alert(a.disk.OpenReleasePage(a.update.URL)) })
				if a.update.AssetURL != "" {
					ui.Button(c, nt("下载并校验…")).OnClick(func() {
						if !a.confirm(nt("下载更新到本机？"), a.update.AssetName) {
							return
						}
						a.background(func(ctx context.Context) (func(), error) {
							result, err := a.disk.DownloadVerifiedUpdate(ctx)
							return func() { a.notice = result.SavedPath }, err
						})
					})
				}
			}
		})
		if a.update.HasUpdate {
			note(c, a.update.Notes)
		}
		inline(c, func() {
			for i, key := range []string{"repo", "guide", "cli", "issues", "releases"} {
				ui.Button(c, []string{nt("项目主页"), nt("使用指南"), nt("命令行"), nt("反馈"), nt("版本记录")}[i]).OnClick(func() { a.alert(a.disk.OpenDocs(key)) })
			}
		})
	})
}
