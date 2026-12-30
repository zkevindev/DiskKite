//go:build !classic

package main

import (
	"context"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
)

type lockInspectorState struct {
	open    bool
	loading bool
	target  string
	report  *FileLockReport
	errText string
}

func (a *nativeDashboard) openLockInspector(target string) {
	a.issuesOpen = false
	if a.advisor.open {
		a.leaveAdvisor()
	}
	a.palette = false
	a.locks = lockInspectorState{open: true, target: strings.TrimSpace(target)}
	if a.locks.target != "" {
		a.runLockInspect(a.locks.target)
	}
}

func (a *nativeDashboard) closeLockInspector() {
	a.stop()
	a.locks = lockInspectorState{}
}

func (a *nativeDashboard) runLockInspect(target string) {
	target = strings.TrimSpace(target)
	if target == "" {
		a.locks.errText = nt("请选择或拖入一个文件或目录")
		return
	}
	a.locks.open = true
	a.locks.target = target
	a.locks.loading = true
	a.locks.errText = ""
	a.locks.report = nil
	a.background(func(ctx context.Context) (func(), error) {
		rep, err := a.disk.InspectFileLocks(ctx, target)
		if err != nil {
			return func() {
				a.locks.loading = false
				a.locks.errText = err.Error()
			}, nil
		}
		return func() {
			a.locks.loading = false
			a.locks.report = &rep
		}, nil
	})
}

func (a *nativeDashboard) lockInspectorView(c *ui.Context) {
	t := c.Theme()
	ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
		ui.Button(c, nt("返回")).OnClick(a.closeLockInspector)
		ui.Text(c, nt("文件占用排查")).FontSize(19).Bold().TextColor(ink(t))
		ui.Spacer(c)
		if a.locks.loading {
			ui.Spinner(c)
			ui.Button(c, nt("停止扫描")).OnClick(func() { a.stop(); a.locks.loading = false })
		} else {
			ui.Button(c, nt("选择文件…")).OnClick(func() {
				p, err := a.disk.ChooseLockPath(false)
				if err != nil {
					a.alert(err)
				} else if p != "" {
					a.runLockInspect(p)
				}
			})
			ui.Button(c, nt("选择目录…")).OnClick(func() {
				p, err := a.disk.ChooseLockPath(true)
				if err != nil {
					a.alert(err)
				} else if p != "" {
					a.runLockInspect(p)
				}
			})
			if a.locks.target != "" {
				ui.PrimaryButton(c, nt("重新检查")).OnClick(func() { a.runLockInspect(a.locks.target) })
			}
		}
	})
	ui.Box(c).Height(1).Background(rule(t))
	note(c, nt("将删不掉或被占用的文件、文件夹直接拖入 DiskKite 窗口，可立即排查占用进程（只读）。"))

	if a.locks.errText != "" {
		ui.Text(c, a.locks.errText).TextColor(t.Warning).FontSize(13)
	}
	if a.locks.loading {
		ui.Column(c).Grow(1).Center().Gap(10).Children(func() {
			ui.Spinner(c)
			ui.Text(c, nt("正在排查占用进程…")).TextColor(hint(t))
			if a.locks.target != "" {
				note(c, a.shortPath(a.locks.target))
			}
		})
		return
	}
	rep := a.locks.report
	if rep == nil {
		a.empty(c, "lock", nt("拖入或选择要排查的文件/目录"), nt("当缓存、安装包或目录因被占用而无法清理时，这里会列出持有句柄的进程。"))
		return
	}

	panel(c, filepath.Base(rep.Target), func() {
		ui.Text(c, rep.Target).Selectable().FontSize(12).TextColor(hint(t))
		inline(c, func() {
			if rep.IsDir {
				chip(c, nt("目录"), accentBlue(t))
			} else {
				chip(c, nt("文件")+" · "+nativeSize(rep.SizeBytes), teal(t))
			}
			if rep.Count == 0 {
				chip(c, nt("未被占用"), teal(t))
			} else {
				chip(c, fmt.Sprintf(nt("%d 条占用句柄"), rep.Count), t.Warning)
			}
			ui.Spacer(c)
			ui.Button(c, nt("定位")).OnClick(func() { a.alert(a.disk.Reveal(rep.Target)) })
			if a.disk != nil && a.disk.Platform() == "darwin" {
				ui.Button(c, nt("快速查看")).OnClick(func() { a.alert(a.disk.QuickLook(rep.Target)) })
			}
			if rep.IsDir && a.disk != nil {
				ui.Button(c, nt("分析空间占用")).OnClick(func() {
					loc, err := a.disk.SetChosenFolder(rep.Target)
					if err != nil {
						a.alert(err)
						return
					}
					a.closeLockInspector()
					a.navigate(spacePage)
					a.selectSource(sourceChoice{mode: chosenMode, name: loc.Name, path: loc.Path})
				})
			}
		})
		for _, w := range rep.Warnings {
			ui.Text(c, nt(w)).FontSize(12).TextColor(t.Warning)
		}
	})

	if rep.Count == 0 {
		a.empty(c, "clean", nt("未发现占用进程"), nt(rep.Note))
		return
	}

	scrollBody(c, "locks:"+rep.Target, func() {
		for i, h := range rep.Holders {
			holder := h
			panel(c, "", func() {
				inline(c, func() {
					tileIcon(c, "cpu", violet(t))
					ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
						inline(c, func() {
							ui.Text(c, holder.Process).FontSize(14).Bold().TextColor(ink(t))
							chip(c, fmt.Sprintf("PID %d", holder.PID), accentBlue(t))
							if holder.Mode != "" {
								chip(c, holder.Mode, hint(t))
							}
							if holder.FD != "" {
								chip(c, "FD "+holder.FD, hint(t))
							}
						})
						if holder.FilePath != "" && holder.FilePath != rep.Target {
							line(c, a.shortPath(holder.FilePath), 12, ink(t), 500)
						}
						if holder.Command != "" {
							line(c, holder.Command, 11, hint(t), 450)
						} else if holder.Executable != "" {
							line(c, a.shortPath(holder.Executable), 11, hint(t), 450)
						}
					})
					ui.Button(c.Key(i), nt("在监听端口中查看")).OnClick(func() {
						a.closeLockInspector()
						a.navigate(portPage)
						a.query = strconv.Itoa(holder.PID)
					})
				})
			})
		}
	})
}
