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
		if folders := d.DuplicateFolders(); len(folders) > 0 {
			return folders[0]
		}
		return ""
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
	rel, err := filepath.Rel(a.source.path, path)
	if err != nil || !filepath.IsLocal(rel) {
		a.notice = nt("请选择当前目录下的文件夹")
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
		description = nt("每组锁定一份保留文件 · 可将副本移入回收区或使用写时复制")
	case worktreePage:
		choose = a.disk.ChooseWorktreeRepo
		description = nt("选择仓库或工作区 · Git 直接移除工作树，不经过回收站，保留分支和远端仓库")
	case spacePage:
		choose = a.disk.ChooseFolder
		description = nt("只读分析 · 按占用大小排列，进入文件夹查看下一级")
	case projectPage:
		choose = a.disk.ChooseProjectFolder
		description = nt("检查过期的项目产物 · 仅可勾选通过核验的目录")
	case largePage:
		choose = a.disk.ChooseLargeFolder
		description = nt("最多显示 500 项，仅可勾选符合条件的个人文件")
	case cachePage:
		description = nt("开发工具缓存 · 移入回收区后仍占用磁盘")
	case recoveryPage:
		description = nt("可恢复到原位置，或移到系统回收站 · 清空系统回收站后释放空间")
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
		a.fileControls(c)
		ui.Column(c).Grow(1).Center().Gap(14).Children(func() {
			ui.Box(c).Size(66, 66).Radius(18).Center().Background(accentBlue(t).Alpha(.09)).Children(func() { glyph(c, "folder", 33, accentBlue(t)) })
			ui.Text(c, nt("选择要扫描的目录")).FontSize(18).Bold().TextColor(ink(t))
			ui.Text(c, description).FontSize(13).TextColor(hint(t)).MaxLines(2)
			ui.PrimaryButton(c, nt("选择目录…")).OnClick(pick)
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
				ui.Button(c, nt("更换目录…")).OnClick(pick)
				if a.relative != "" {
					ui.Button(c, nt("上一级")).OnClick(func() { a.openDirectory(filepath.Dir(path)) })
				}
			}
			glyph(c, "folder", 16, accentBlue(t))
			ui.Text(c, a.shortPath(path)).Grow(1).MinWidth(0).MaxLines(1).Ellipsis("…").Tooltip(path)
		})

	}
	a.fileControls(c)
	rows := a.filtered(a.entries)
	placeholder := nt("搜索文件名、路径或类型")
	if a.page == worktreePage {
		placeholder = nt("搜索仓库、分支或路径")
	}
	a.rowList(c, rows, placeholder)
}

func (d *Disk) nativeFiles(ctx context.Context, page int, relative string) ([]nativeRow, string, error) {
	return d.scanNativeFiles(ctx, page, relative, (&nativeDashboard{}).options(), &pageData{})
}
func (d *Disk) scanNativeFiles(ctx context.Context, page int, relative string, o scanOptions, extra *pageData) ([]nativeRow, string, error) {
	if needsFolder(page) && d.nativeRoot(page) == "" {
		return nil, "", nil
	}
	var rows []nativeRow
	var warnings int
	var note string
	stamp := func(ms int64) string {
		if ms <= 0 {
			return nt("时间未知")
		}
		return time.UnixMilli(ms).Format("2006-01-02 15:04")
	}
	switch page {
	case duplicatePage:
		r, err := d.DuplicateFilesNative(ctx, o.dupMinBytes)
		if err != nil {
			return nil, "", err
		}
		warnings = r.Warnings
		extra.copies = r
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
				title += nt("  ·  主工作树")
			}
			rows = append(rows, nativeRow{title: title, detail: strings.TrimSpace(item.Reason + " " + item.Detail), path: item.Path, id: id, size: item.Bytes, modified: item.ModifiedAt, prune: prune})
		}
	case spacePage:
		r, err := d.AnalyzeChosen(ctx, relative)
		if err != nil {
			return nil, "", err
		}
		warnings = r.Warnings
		for _, i := range r.Items {
			rows = append(rows, nativeRow{title: i.Name, path: i.Path, size: i.Bytes, folder: i.Folder, detail: nt("最近修改 · ") + stamp(i.ModifiedAt)})
		}
	case projectPage:
		r, err := d.ProjectFolders(ctx, o.projectAge)
		if err != nil {
			return nil, "", err
		}
		warnings = r.Warnings
		for _, i := range r.Items {
			rows = append(rows, nativeRow{title: filepath.Base(i.Project) + " · " + i.Kind, id: i.ID, path: i.Path, size: i.Bytes, modified: i.ModifiedAt, detail: i.Reason + " · " + stamp(i.ModifiedAt)})
		}
	case largePage, cachePage, recoveryPage:
		var r FileReport
		var err error
		if page == largePage {
			r, err = d.LargeFiles(ctx, -1, o.largeMin)
		} else {
			if page == cachePage {
				if o.devKind == "" {
					extra.dev, err = d.DeveloperCaches(ctx)
					if err != nil {
						return nil, "", err
					}
				}
				r, err = d.ReviewDeveloper(ctx, o.devKind, o.cacheAge)
			} else {
				r, err = d.ReviewFiles(ctx, true)
				extra.recovery = r.Recovery
			}
		}
		if err != nil {
			return nil, "", err
		}
		warnings = r.Warnings
		if r.Count > len(r.Items) {
			note = fmt.Sprintf(nt("共 %d 项，显示占用最大的 %d 项。"), r.Count, len(r.Items))
		}
		impacts := map[string]string{}
		if page == cachePage {
			for _, item := range d.safeCaches() {
				impacts[item.Name] = item.Impact
			}
		}
		for _, i := range r.Items {
			detail := nt("最近修改 · ") + stamp(i.ModifiedAt)
			if cost := impacts[i.Kind]; cost != "" {
				detail = nt(cost) + " · " + detail
			}
			if page == recoveryPage {
				detail = nt("移入时间 · ") + stamp(i.StoredAt)
			}
			if i.ID == "" {
				detail += nt(" · 只读")
			}
			rows = append(rows, nativeRow{title: filepath.Base(i.Path), id: i.ID, path: i.Path, size: i.Bytes, detail: detail, modified: i.ModifiedAt, group: i.Kind, match: i.BatchID, stored: i.StoredAt})
		}
	}
	if warnings > 0 {
		note += fmt.Sprintf(nt("%d 条扫描警告，结果可能不完整"), warnings)
	}
	return rows, note, ctx.Err()
}
