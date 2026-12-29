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
			size += r.size
			seen[r.id] = true
		}
	}
	return ids, size
}

func (a *nativeDashboard) action() string {
	switch a.page {
	case checkupPage:
		return a.category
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
		ui.Textf(c, "已选 %d 项 · %s", len(ids), formatPrettyBytes(size)).FontWeight(600)
		ui.Spacer(c)
		ui.Button(c, "取消勾选").OnClick(func() { clear(a.selected) })
		label := "核对移到系统回收站…"
		switch action {
		case "store", "large", "duplicate":
			label = "核对移入回收区…"
		case "restore":
			ui.Button(c, "移到系统回收站…").OnClick(func() { a.perform("trash", ids) })
			label = "恢复到原位置…"
		case "docker":
			label = "核对引擎清理…"
		}
		ui.PrimaryButton(c, label).OnClick(func() {
			if action == "duplicate" {
				picks := copyPicks(rows, a.selected, a.limit)
				if len(picks) == len(ids) {
					a.runAction(func(ctx context.Context) (string, bool, error) {
						out, err := a.disk.StoreDuplicates(ctx, picks)
						return fmt.Sprintf("移入回收区 %d 项，跳过 %d 项 %s", out.Completed, out.Skipped, out.Warning), out.Cancelled, err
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
			a.report = CheckupReport{Volume: a.report.Volume}
			a.details = checkupDetails{}
			a.refresh()
			a.notice = message
		})
	}()
}

func applyNative(ctx context.Context, d *Disk, action string, ids []string) (string, bool, error) {
	if len(ids) == 0 {
		return "", false, staleFiles
	}
	summary := func(n, skipped int) string { return fmt.Sprintf("完成 %d 项，跳过 %d 项", n, skipped) }
	switch action {
	case "tree", "prune":
		if len(ids) != 1 {
			return "", false, errTreeChanged
		}
		f, message := d.RemoveWorktree, "已移除工作树"
		if action == "prune" {
			f, message = d.PruneWorktree, "已清理失效登记"
		}
		ok, err := f(ctx, ids[0])
		return message, !ok && err == nil, err
	case "end":
		if len(ids) != 1 {
			return "", false, staleFiles
		}
		ok, err := d.EndListener(ctx, ids[0])
		return "已发送退出请求", !ok && err == nil, err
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
		return "", false, errors.New("当前分类不支持此操作")
	}
	out, err := fn(ctx, ids)
	return summary(len(out.Moved), len(out.Skipped)), out.Cancelled, err
}

func (a *nativeDashboard) rowAction(c *ui.Context, r nativeRow) {
	if a.cancel != nil {
		return
	}
	if a.page == spacePage {
		if r.folder {
			ui.Button(c, "进入").OnClick(func() { a.openDirectory(r.path) })
		}
		ui.Button(c, "定位").OnClick(func() {
			if err := a.disk.Reveal(r.path); err != nil {
				a.notice = err.Error()
			}
		})
		return
	}
	if r.id == "" {
		return
	}
	if a.page == worktreePage {
		action, label := "tree", "移除工作树…"
		if r.prune {
			action, label = "prune", "清理登记…"
		}
		ui.Button(c, label).OnClick(func() { a.perform(action, []string{r.id}) })
		return
	}
	if a.selected == nil {
		a.selected = map[string]bool{}
	}
	checked := a.selected[r.id]
	if ui.Checkbox(c, &checked, "").Label("选择 " + r.title).Changed() {
		if checked {
			a.selected[r.id] = true
		} else {
			delete(a.selected, r.id)
		}
	}
}
