//go:build !classic

package main

import (
	"context"
	"fmt"

	"github.com/egoist/mygo/ui"
)

func (a *nativeDashboard) historyView(c *ui.Context) {
	t := c.Theme()
	inline(c, func() {
		strip(c, []string{nt("清理账单"), nt("容量记录"), nt("时间轴快照")}, a.historyTab, func(n int) { a.historyTab = n; a.from = ""; a.timelineDiff = nil; a.resetFilter(); a.refresh() })
		ui.Spacer(c)
		ui.Button(c, nt("隐形空间")).OnClick(func() { a.navigate(hiddenPage) })
	})
	if !a.loaded {
		return
	}
	if a.historyTab == 2 {
		a.snapshots(c)
		return
	}
	entries := a.extra.ledger
	points := a.extra.points
	isLedger := a.historyTab == 0
	panel(c, "", func() {
		inline(c, func() {
			if isLedger {
				tileIcon(c, "ledger", accentBlue(t))
				ui.Textf(c, nt("%d 次  ·  %d 项  ·  %s"), entries.Runs, entries.TotalCount, nativeSize(entries.TotalBytes)).Bold()
			} else {
				ui.Textf(c, "%d / 90", len(points)).Bold()
				ui.Button(c, nt("记录当前容量")).OnClick(func() {
					p, e := a.disk.RecordSpace()
					a.alert(e)
					if e == nil {
						a.extra.points = p
					}
				})
			}
			ui.Spacer(c)
			ui.Button(c, nt("清空记录…")).OnClick(func() {
				a.runAction(func(ctx context.Context) (string, bool, error) {
					clearFn := a.disk.ClearSpaceHistory
					if isLedger {
						clearFn = a.disk.ClearLedger
					}
					ok, err := clearFn(ctx)
					return nt("记录已清空"), !ok && err == nil, err
				})
			})
		})
		if isLedger {
			note(c, nt("账单统计已处理的容量，实际可用空间以磁盘读数为准。"))
		} else {
			if a.cfg.AutoRecordSpace {
				note(c, nt("体检后自动记录容量已开启，可在偏好设置中关闭。"))
			}
			if len(points) == 0 {
				return
			}
			note(c, nt("各次记录的可用空间占比"))
			ui.Row(c).Height(64).Gap(2).AlignItems(ui.End).Children(func() {
				for _, pt := range points {
					ui.Box(c).Grow(1).Basis(0).Height(max(2, 64*float32(pt.Available)/float32(max(1, pt.Total)))).Radius(2).Background(teal(t)).Tooltip(when(pt.At) + " · " + nativeSize(pt.Available))
				}
			})
		}
	})
	scrollBody(c, a.historyTab, func() {
		if isLedger {
			for _, r := range entries.Entries[:min(a.limit, len(entries.Entries))] {
				inline(c, func() {
					ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
						line(c, r.Summary, 14, ink(t), 600)
						note(c, when(r.Timestamp)+" · "+r.Module+" · "+r.Action)
					})
					ui.Text(c, nativeSize(r.Bytes)).Bold()
				})
				divider(c)
			}
			a.showMore(c, len(entries.Entries))
			if len(entries.Entries) == 0 {
				note(c, nt("暂无清理记录"))
			}
		} else {
			for i := len(points) - 1; i >= 0; i-- {
				p := points[i]
				inline(c, func() {
					ui.Text(c, when(p.At))
					ui.Spacer(c)
					note(c, nt("可用 / 总容量"))
					ui.Text(c, nativeSize(p.Available)+" / "+nativeSize(p.Total)).Bold()
				})
				divider(c)
			}
		}
	})
}

func (a *nativeDashboard) snapshots(c *ui.Context) {
	if r := a.timelineDiff; r != nil {
		inline(c, func() {
			ui.Button(c, nt("返回快照")).OnClick(func() { a.timelineDiff = nil; a.resetFilter() })
			note(c, when(r.From.At)+" → "+when(r.To.At))
			ui.Spacer(c)
			ui.Text(c, changeText(r.NetDelta)).Bold()
		})
		var rows []nativeRow
		for _, item := range r.Items {
			rows = append(rows, nativeRow{title: item.Name, path: item.Path, size: item.After, detail: changeText(item.Delta) + nt(" · 原占用 ") + nativeSize(item.Before)})
		}
		a.rowList(c, a.filtered(rows), nt("搜索名称或路径"))
		return
	}
	inline(c, func() {
		ui.TextInput(c, &a.label).Grow(1).Placeholder(nt("快照名称（可选）"))
		ui.PrimaryButton(c, nt("记录目录快照")).OnClick(func() {
			label := a.label
			a.background(func(ctx context.Context) (func(), error) {
				_, err := a.disk.TakeTimelineSnapshot(ctx, label)
				return func() { a.label = ""; a.refresh() }, err
			})
		})
	})
	note(c, nt("选择一个基准，再与其他快照比较。快照只保留路径与用量。"))
	scrollBody(c, "timeline", func() {
		for _, s := range a.extra.timeline {
			panel(c, "", func() {
				inline(c, func() {
					ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
						line(c, when(s.At)+"  "+s.Label, 14, ink(c.Theme()), 600)
						note(c, nt("可用空间 ")+nativeSize(s.Available))
					})
					if a.from == s.ID {
						ui.Button(c, nt("取消基准")).OnClick(func() { a.from = "" })
					} else if a.from == "" {
						ui.Button(c, nt("设为基准")).OnClick(func() { a.from = s.ID })
					} else {
						ui.Button(c, nt("对比")).OnClick(func() {
							r, err := a.disk.CompareTimeline(a.from, s.ID)
							a.alert(err)
							if err == nil {
								a.timelineDiff = &r
							}
						})
					}
					ui.Button(c, nt("删除…")).OnClick(func() {
						if !a.confirm(nt("删除这份快照记录？"), when(s.At)+" "+s.Label) {
							return
						}
						list, err := a.disk.DeleteTimelineSnapshot(s.ID)
						a.alert(err)
						if err == nil {
							a.extra.timeline = list
							if a.from == s.ID {
								a.from = ""
							}
						}
					})
				})
			})
		}
	})
}

func (a *nativeDashboard) hiddenView(c *ui.Context) {
	h := a.extra.hidden
	inline(c, func() {
		ui.Button(c, nt("返回记录")).OnClick(func() { a.navigate(historyPage) })
		note(c, nt("只读诊断 · 快照和系统数据由操作系统管理"))
	})
	if !a.loaded {
		return
	}
	scrollBody(c, "hidden", func() {
		panel(c, nt("空间构成"), func() {
			for _, s := range []struct {
				name string
				b    int64
			}{{nt("可用空间"), h.AvailableBytes}, {nt("系统可回收"), h.PurgeableBytes}, {nt("系统回收站"), h.TrashBytes}, {nt("DiskKite 回收区"), h.RecoveryBytes}, {nt("设备备份"), h.BackupsBytes}, {nt("诊断文件"), h.DiagnosticsBytes}} {
				field(c, s.name, func() { ui.Text(c, nativeSize(s.b)).Bold() })
			}
			if h.Warnings > 0 {
				note(c, fmt.Sprintf(nt("%d 条扫描警告，结果可能不完整"), h.Warnings))
			}
		})
		for _, s := range h.Snapshots {
			panel(c, s.Name, func() { note(c, s.Date); ui.Text(c, s.Command).Selectable().FontSize(12) })
		}
		for _, b := range h.Backups {
			panel(c, b.Name, func() {
				note(c, b.Device+" · "+when(b.ModifiedAt)+" · "+nativeSize(b.Bytes))
				ui.Text(c, b.Path).Selectable()
			})
		}
		for _, d := range h.Diagnostics {
			panel(c, d.Name+" · "+nativeSize(d.Bytes), func() {
				note(c, d.Detail)
				if d.Path != "" {
					ui.Text(c, d.Path).Selectable()
				}
				if d.Command != "" {
					ui.Text(c, d.Command).Selectable()
				}
			})
		}
	})
}
