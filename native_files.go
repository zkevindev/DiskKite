//go:build !classic

package main

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

func (d *Disk) nativeRoot(page int) string {
	switch page {
	case duplicatePage:
		return d.duplicateChoice.current()
	case worktreePage:
		return d.worktrees.root.current()
	case spacePage:
		return d.choice.current()
	case largePage:
		return d.largeChoice.current()
	case projectPage:
		return d.projects.root.current()
	}
	return ""
}

func (a *nativeDashboard) openDirectory(path string) {
	rel, err := filepath.Rel(a.disk.choice.current(), path)
	if err != nil || !filepath.IsLocal(rel) {
		a.notice = "请选择当前目录下的文件夹"
		return
	}
	if rel == "." {
		rel = ""
	}
	a.relative = rel
	a.resetFilter()
	a.refresh()
}

func (a *nativeDashboard) fileView(c *ui.Context) {
	t := c.Theme()
	var choose func() (Location, error)
	var description string
	switch a.page {
	case duplicatePage:
		choose = a.disk.ChooseDuplicateFolder
		description = "对比 ≥ 10 MiB 的文件 · 每组锁定一份保留文件，勾选的副本移入回收区"
	case worktreePage:
		choose = a.disk.ChooseWorktreeRepo
		description = "选择仓库或工作区 · Git 直接移除工作树，不经过回收站，保留分支和远端仓库"
	case spacePage:
		choose = a.disk.ChooseFolder
		description = "只读分析 · 按占用大小排列，进入文件夹查看下一级"
	case projectPage:
		choose = a.disk.ChooseProjectFolder
		description = "检查 30 天未使用的项目产物 · 仅可勾选通过核验的目录"
	case largePage:
		choose = a.disk.ChooseLargeFolder
		description = "至少 100 MiB · 最多显示 500 项，仅可勾选符合条件的个人文件"
	case cachePage:
		description = "至少 7 天未修改的开发缓存 · 移入回收区后仍占用磁盘"
	case recoveryPage:
		description = "可恢复到原位置，或移到系统回收站 · 清空系统回收站后释放空间"
	}
	var root string
	if choose != nil {
		root = a.disk.nativeRoot(a.page)
	}
	pick := func() {
		loc, err := choose()
		if err != nil {
			a.notice = err.Error()
		} else if loc.Path != "" {
			a.navigate(a.page)
		}
	}
	if choose != nil && root == "" {
		ui.Column(c).Grow(1).Center().Gap(14).Children(func() {
			ui.Box(c).Size(66, 66).Radius(18).Center().Background(accentBlue(t).Alpha(.09)).Children(func() { glyph(c, "folder", 33, accentBlue(t)) })
			ui.Text(c, "选择要扫描的目录").FontSize(18).Bold().TextColor(ink(t))
			ui.Text(c, description).FontSize(13).TextColor(hint(t)).MaxLines(2)
			ui.PrimaryButton(c, "选择目录…").OnClick(pick)
		})
		return
	}
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		glyph(c, "info", 14, hint(t))
		ui.Text(c, description).TextColor(hint(t)).FontSize(12).MaxLines(2)
	})
	if choose != nil {
		path := filepath.Join(root, a.relative)
		ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
			if a.cancel == nil {
				ui.Button(c, "更换目录…").OnClick(pick)
				if a.relative != "" {
					ui.Button(c, "上一级").OnClick(func() { a.openDirectory(filepath.Dir(path)) })
				}
			}
			glyph(c, "folder", 16, accentBlue(t))
			ui.Text(c, a.shortPath(path)).Grow(1).MinWidth(0).MaxLines(1).Ellipsis("…").Tooltip(path)
		})

	}
	rows := a.entries
	if q := strings.ToLower(strings.TrimSpace(a.query)); q != "" {
		rows = nil
		for _, r := range a.entries {
			if strings.Contains(strings.ToLower(r.title+" "+r.path+" "+r.detail), q) {
				rows = append(rows, r)
			}
		}
	}
	placeholder := "搜索文件名、路径或类型"
	if a.page == worktreePage {
		placeholder = "搜索仓库、分支或路径"
	}
	a.rowList(c, rows, placeholder)
}

func (d *Disk) nativeFiles(ctx context.Context, page int, relative string) ([]nativeRow, string, error) {
	if needsFolder(page) && d.nativeRoot(page) == "" {
		return nil, "", nil
	}
	var rows []nativeRow
	var warnings int
	var note string
	stamp := func(ms int64) string {
		if ms <= 0 {
			return "时间未知"
		}
		return time.UnixMilli(ms).Format("2006-01-02 15:04")
	}
	switch page {
	case duplicatePage:
		r, err := d.DuplicateFiles(ctx, 10)
		if err != nil {
			return nil, "", err
		}
		warnings = r.Warnings
		rows = duplicateRows(r)
	case worktreePage:
		r, err := d.Worktrees(ctx)
		if err != nil {
			return nil, "", err
		}
		for _, item := range r.Items {
			id := item.ID
			prune := item.PruneID != ""
			if prune {
				id = item.PruneID
			}
			title := item.Branch
			if title == "" {
				title = filepath.Base(item.Path)
			}
			if item.Repo != "" {
				title = item.Repo + " · " + title
			}
			if item.Main {
				title += "  ·  主工作树"
			}
			rows = append(rows, nativeRow{title: title, detail: strings.TrimSpace(item.Reason + " " + item.Detail), path: item.Path, id: id, size: item.Bytes, prune: prune})
		}
	case spacePage:
		r, err := d.AnalyzeChosen(ctx, relative)
		if err != nil {
			return nil, "", err
		}
		warnings = r.Warnings
		for _, i := range r.Items {
			rows = append(rows, nativeRow{title: i.Name, path: i.Path, size: i.Bytes, folder: i.Folder, detail: "最近修改 · " + stamp(i.ModifiedAt)})
		}
	case projectPage:
		r, err := d.ProjectFolders(ctx, 30)
		if err != nil {
			return nil, "", err
		}
		warnings = r.Warnings
		for _, i := range r.Items {
			rows = append(rows, nativeRow{title: filepath.Base(i.Project) + " · " + i.Kind, id: i.ID, path: i.Path, size: i.Bytes, detail: i.Reason + " · " + stamp(i.ModifiedAt)})
		}
	case largePage, cachePage, recoveryPage:
		var r FileReport
		var err error
		if page == largePage {
			r, err = d.LargeFiles(ctx, -1, 100)
		} else {
			r, err = d.ReviewFiles(ctx, page == recoveryPage)
		}
		if err != nil {
			return nil, "", err
		}
		warnings = r.Warnings
		if r.Count > len(r.Items) {
			note = fmt.Sprintf("共 %d 项，显示占用最大的 %d 项。", r.Count, len(r.Items))
		}
		for _, i := range r.Items {
			detail := "最近修改 · " + stamp(i.ModifiedAt)
			if page == recoveryPage {
				detail = "移入时间 · " + stamp(i.StoredAt)
			}
			if i.ID == "" {
				detail += " · 只读"
			}
			rows = append(rows, nativeRow{title: filepath.Base(i.Path), id: i.ID, path: i.Path, size: i.Bytes, detail: detail})
		}
	}
	if warnings > 0 {
		note += fmt.Sprintf("%d 条扫描警告，结果可能不完整", warnings)
	}
	return rows, note, ctx.Err()
}
