//go:build !classic

package main

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
)

func selectedNative(rows []nativeRow, selected map[string]bool, limit int) ([]string, int64) {
	var ids []string
	var size int64
	seen := make(map[string]bool)
	for _, r := range rows[:min(limit, len(rows))] {
		if r.id != "" && selected[r.id] && !seen[r.id] {
			ids = append(ids, r.id)
			if r.candidate > 0 {
				size += r.candidate
			} else {
				size += r.size
			}
			seen[r.id] = true
		}
	}
	return ids, size
}

func (a *nativeDashboard) action() string {
	if a.advisor.open {
		return ""
	}
	switch a.page {
	case spacePage:
		if a.reviewMode == "uninstall" {
			return "uninstall"
		}
		if a.manifest != nil {
			return "manifest"
		}
		return "preview"
	case toolsPage:
		return "tools"
	case presetPage:
		return "preset"
	case checkupPage:
		if a.category == "appcaches" && a.groupFilter == "icloud" {
			return "evict"
		}
		return a.category
	case versionPage:
		return "versions"
	case duplicatePage:
		return "duplicate"
	case largePage:
		return "large"
	case cachePage:
		return "store"
	case recoveryPage:
		return "restore"
	case projectPage:
		return "projects"
	}
	return ""
}

func (a *nativeDashboard) actionBar(c *ui.Context, rows []nativeRow) {
	action := a.action()
	if action == "" || action == "safe" || a.cancel != nil {
		return
	}
	ids, size := selectedNative(rows, a.selected, a.limit)
	if len(ids) == 0 {
		return
	}
	ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
		ui.Textf(c, nt("已选 %d 项 · %s"), len(ids), nativeSize(size)).FontWeight(600)
		ui.Spacer(c)
		ui.Button(c, nt("取消勾选")).OnClick(func() { clear(a.selected) })
		label := nt("核对移到系统回收站…")
		switch action {
		case "tools":
			label = nt("核对直接清理…")
		case "evict":
			label = nt("释放本地副本…")
		case "versions":
			label = nt("核对应用副本…")
			if len(ids) > 10 {
				note(c, nt("每次最多选择 10 份"))
				return
			}
		case "uninstall":
			label = nt("核对卸载…")
		case "preview":
			label = nt("核对候选文件…")
		case "store", "large", "duplicate":
			label = nt("核对移入回收区…")
		case "restore":
			ui.Button(c, nt("检查冲突")).OnClick(func() {
				a.background(func(ctx context.Context) (func(), error) {
					conflicts, err := a.disk.PreviewRestore(ctx, ids)
					return func() {
						a.conflicts = conflicts
						a.notice = fmt.Sprintf(nt("检测到 %d 项恢复冲突"), len(conflicts))
					}, err
				})
			})
			ui.Button(c, nt("移到系统回收站…")).OnClick(func() { a.perform("trash", ids) })
			label = nt("恢复到原位置…")
		case "docker":
			label = nt("核对引擎清理…")
		}
		if action == "duplicate" && a.disk != nil && a.disk.Platform() != "windows" {
			ui.Button(c, nt("CoW 去重…")).OnClick(func() {
				picks := copyPicks(rows, a.selected, a.limit)
				if len(picks) != len(ids) {
					return
				}
				a.runAction(func(ctx context.Context) (string, bool, error) {
					out, err := a.disk.CloneDuplicates(ctx, picks)
					return fmt.Sprintf(nt("克隆 %d 项，跳过 %d 项 %s"), len(out.Cloned), len(out.Skipped), out.Warning), out.Cancelled, err
				})
			})
		}
		ui.PrimaryButton(c, label).OnClick(func() {
			if action == "preview" {
				files, err := a.disk.manifestRows(ids)
				a.alert(err)
				if err == nil {
					a.resetFilter()
					a.manifest = files
				}
				return
			}
			if action == "duplicate" {
				picks := copyPicks(rows, a.selected, a.limit)
				if len(picks) == len(ids) {
					a.runAction(func(ctx context.Context) (string, bool, error) {
						out, err := a.disk.StoreDuplicates(ctx, picks)
						return fmt.Sprintf(nt("移入回收区 %d 项，跳过 %d 项 %s"), out.Completed, out.Skipped, out.Warning), out.Cancelled, err
					})
				}
				return
			}
			a.perform(action, ids)
		})
	})
}

func (a *nativeDashboard) perform(action string, ids []string) {
	if len(ids) == 0 {
		return
	}
	a.runAction(func(ctx context.Context) (string, bool, error) { return applyNative(ctx, a.disk, action, ids) })
}
func (a *nativeDashboard) runAction(fn func(context.Context) (string, bool, error)) {
	if a.cancel != nil || a.busy || a.win == nil || a.win.IsDestroyed() {
		return
	}
	a.busy = true
	ctx := context.WithValue(context.Background(), nativeCallerKey{}, a.win)
	go func() {
		message, canceled, err := fn(ctx)
		a.win.Update(func() {
			a.busy = false
			if a.win.IsDestroyed() {
				return
			}
			if canceled {
				return
			}
			clear(a.selected)
			if err != nil {
				a.notice = err.Error()
				return
			}
			a.invalidateCheckup()
			a.refresh()
			a.notice = message
		})
	}()
}

func applyNative(ctx context.Context, d *Disk, action string, ids []string) (string, bool, error) {
	if len(ids) == 0 {
		return "", false, staleFiles
	}
	summary := func(n, skipped int) string { return fmt.Sprintf(nt("完成 %d 项，跳过 %d 项"), n, skipped) }
	switch action {
	case "tools", "manifest", "uninstall", "versions":
		return d.nativeMacAction(ctx, action, ids)
	case "preset":
		out, err := d.ExecutePresetClean(ctx, ids)
		return summary(len(out.Moved), len(out.Skipped)), out.Cancelled, err
	case "evict":
		out, err := d.EvictICloudFiles(ctx, ids)
		return summary(len(out.Moved), len(out.Skipped)), out.Cancelled, err
	case "tree", "prune":
		if len(ids) != 1 {
			return "", false, errTreeChanged
		}
		f, message := d.RemoveWorktree, nt("已移除工作树")
		if action == "prune" {
			f, message = d.PruneWorktree, nt("已清理失效登记")
		}
		ok, err := f(ctx, ids[0])
		return message, !ok && err == nil, err
	case "end":
		if len(ids) != 1 {
			return "", false, staleFiles
		}
		ok, err := d.EndListener(ctx, ids[0])
		return nt("已发送退出请求"), !ok && err == nil, err
	case "store", "restore", "trash", "large":
		out, err := d.ApplyFiles(ctx, action, ids)
		return strings.TrimSpace(summary(out.Completed, out.Skipped) + " " + out.Warning), out.Cancelled, err
	case "docker":
		out, err := d.CleanContainers(ctx, ids)
		n := 0
		for _, r := range out.Results {
			if !r.Incomplete {
				n++
			}
		}
		return summary(n, len(out.Results)-n), out.Cancelled, err
	}
	methods := map[string]func(context.Context, []string) (ProjectResult, error){
		"idecaches": d.TrashIDECaches, "toolchains": d.TrashToolchains, "appcaches": d.TrashAppCaches,
		"aimodels": d.TrashAIModels, "installers": d.TrashInstallers, "archives": d.TrashArchives,
		"residuals": d.TrashResiduals, "xcode": d.TrashXcode, "projects": d.TrashProjects,
	}
	fn := methods[action]
	if fn == nil {
		return "", false, errors.New(nt("当前分类不支持此操作"))
	}
	out, err := fn(ctx, ids)
	return summary(len(out.Moved), len(out.Skipped)), out.Cancelled, err
}

func (a *nativeDashboard) rowAction(c *ui.Context, r nativeRow) {
	if a.cancel != nil {
		return
	}
	if r.id == "" {
		return
	}
	if a.page == worktreePage {
		action, label := "tree", nt("移除工作树…")
		if r.prune {
			action, label = "prune", nt("清理登记…")
		}
		ui.Button(c, label).OnClick(func() { a.perform(action, []string{r.id}) })
		return
	}
	if a.selected == nil {
		a.selected = map[string]bool{}
	}
	checked := a.selected[r.id]
	if ui.Checkbox(c, &checked, "").Label(nt("选择 ") + r.title).Changed() {
		if checked {
			a.selected[r.id] = true
		} else {
			delete(a.selected, r.id)
		}
	}
}
