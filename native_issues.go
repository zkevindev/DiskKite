//go:build !classic

package main

import (
	"fmt"

	"github.com/egoist/mygo/ui"
)

func (a *nativeDashboard) issueButton(c *ui.Context) {
	if len(a.report.Issues) == 0 {
		return
	}
	label := nt("保护详情")
	if a.report.Warnings > 0 {
		label = fmt.Sprintf(nt("扫描警告 · %d"), a.report.Warnings)
	}
	ui.Button(c, label).OnClick(func() { a.issuesOpen = true })
}

func (a *nativeDashboard) issueView(c *ui.Context) {
	t := c.Theme()
	inline(c, func() {
		ui.Button(c, nt("返回")).OnClick(func() { a.issuesOpen = false })
		ui.Text(c, nt("扫描详情")).FontSize(18).Bold().TextColor(ink(t))
		ui.Spacer(c)
		ui.Textf(c, nt("扫描警告 · %d"), a.report.Warnings).FontSize(12).TextColor(hint(t))
	})
	divider(c)
	note(c, nt("保护规则跳过的项目不计为警告。仅比较两次体检中都完整的分类。"))
	scrollBody(c, "checkup-issues", func() {
		for _, issue := range a.report.Issues {
			title := nt(map[string]string{
				"safe": "开发工具缓存", "docker": "容器与镜像", "aimodels": "AI 模型与本地 Agent", "xcode": "Xcode 开发占用",
				"residuals": "疑似卸载残留", "bin": "DiskKite 回收区", "hidden": "隐形空间", "idecaches": "IDE 与测试工具缓存",
				"toolchains": "历史工具链版本", "appcaches": "浏览器、通讯与云盘缓存", "installers": "遗留安装包", "archives": "已解压压缩包与镜像",
			}[issue.Category])
			for _, cat := range a.report.Categories {
				if cat.Key == issue.Category {
					title = nt(cat.Title)
					break
				}
			}
			label, color := nt("读取异常"), t.Warning
			switch issue.Kind {
			case "protected":
				label, color = nt("正常保护"), teal(t)
			case "permission":
				label = nt("权限不足")
			case "access":
				label = nt("访问受限")
			case "limit":
				label = nt("扫描上限")
			}
			panel(c, "", func() {
				inline(c, func() {
					chip(c, label, color)
					ui.Text(c, title).Grow(1).MinWidth(0).MaxLines(1).Ellipsis("…").FontSize(14).Bold()
					ui.Textf(c, "× %d", issue.Count).FontSize(13).TextColor(hint(t))
				})
				note(c, nt(issue.Message))
			})
		}
	})
}
