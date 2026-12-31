//go:build !classic

package main

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/zkevindev/DiskKite/internal/scan"
)

var dupMinOptions = []struct {
	label string
	bytes int64
}{
	{"100 KiB", 100 << 10},
	{"1 MiB", 1 << 20},
	{"10 MiB", 10 << 20},
	{"100 MiB", 100 << 20},
	{"1 GiB", 1 << 30},
}

var dupTypeOptions = []struct {
	key, label string
}{
	{"", "全部"},
	{"images", "图片"},
	{"video", "视频"},
	{"documents", "文档"},
	{"archives", "压缩包"},
	{"audio", "音频"},
	{"other", "其他"},
}

func dupFileCategory(path string) string {
	switch fileKind(filepath.Base(path)) {
	case "images":
		return "images"
	case "video":
		return "video"
	case "documents":
		return "documents"
	case "archives":
		return "archives"
	case "audio":
		return "audio"
	default:
		return "other"
	}
}

func dupTypeLabel(cat string) string {
	for _, opt := range dupTypeOptions {
		if opt.key == cat {
			return nt(opt.label)
		}
	}
	return nt("其他")
}

type dupViewGroup struct {
	origIdx    int
	group      scan.DuplicateGroup
	category   string
	keeper     scan.Copy
	selectable []scan.Copy
	extraBytes int64
}

func (a *nativeDashboard) filterDuplicateGroups() ([]dupViewGroup, int, int64) {
	q := strings.ToLower(strings.TrimSpace(a.query))
	var out []dupViewGroup
	var extraCopies int
	var extraBytes int64
	for i, g := range a.extra.copies.Groups {
		if len(g.Copies) == 0 {
			continue
		}
		cat := dupFileCategory(g.Copies[0].Path)
		if a.dupTypeFilter != "" && cat != a.dupTypeFilter {
			continue
		}
		var keeper scan.Copy
		for _, cp := range g.Copies {
			if cp.Recommended {
				keeper = cp
				break
			}
		}
		var selectable []scan.Copy
		if g.Count == len(g.Copies) && keeper.ID != "" {
			for _, cp := range g.Copies {
				if !cp.Recommended && cp.ID != "" && cp.ID != keeper.ID {
					selectable = append(selectable, cp)
				}
			}
		}
		if a.onlyEligible && len(selectable) == 0 {
			continue
		}
		if q != "" {
			matched := false
			for _, cp := range g.Copies {
				if strings.Contains(strings.ToLower(filepath.Base(cp.Path)+" "+cp.Path), q) {
					matched = true
					break
				}
			}
			if !matched {
				continue
			}
		}
		groupExtra := g.Size * int64(max(0, g.Count-1))
		out = append(out, dupViewGroup{
			origIdx:    i,
			group:      g,
			category:   cat,
			keeper:     keeper,
			selectable: selectable,
			extraBytes: groupExtra,
		})
		extraCopies += max(0, g.Count-1)
		extraBytes += groupExtra
	}
	return out, extraCopies, extraBytes
}

func (a *nativeDashboard) selectAllRecommendedDuplicates(groups []dupViewGroup) int {
	a.selected = map[string]bool{}
	count := 0
	capped := false
	for _, vg := range groups {
		for _, cp := range vg.selectable {
			if count >= maxFiles {
				capped = true
				break
			}
			a.selected[cp.ID] = true
			count++
		}
		if capped {
			break
		}
	}
	if capped {
		a.notice = fmt.Sprintf(nt("单批最多勾选 %d 份，已自动选中前 %d 份推荐副本"), maxFiles, maxFiles)
	} else {
		a.notice = ""
	}
	return count
}

func (a *nativeDashboard) dupThresholdBar(c *ui.Context) {
	o := a.options()
	labels := make([]string, len(dupMinOptions))
	active := 2
	for i, opt := range dupMinOptions {
		labels[i] = opt.label
		if o.dupMinBytes == opt.bytes {
			active = i
		}
	}
	field(c, nt("文件下限"), func() {
		strip(c, labels, active, func(idx int) {
			a.dupMinBytes = dupMinOptions[idx].bytes
			a.dupMin = max(1, int(a.dupMinBytes>>20))
			a.refresh()
		})
	})
}

func (a *nativeDashboard) duplicateView(c *ui.Context) {
	t := c.Theme()
	var folders []string
	if a.disk != nil {
		folders = a.disk.DuplicateFolders()
	}
	pickPrimary := func() {
		if a.disk == nil {
			return
		}
		loc, err := a.disk.ChooseDuplicateFolder()
		if err != nil {
			a.notice = err.Error()
		} else if loc.Path != "" {
			a.navigate(duplicatePage)
		}
	}
	addFolder := func() {
		if a.disk == nil {
			return
		}
		loc, err := a.disk.AddDuplicateFolder()
		if err != nil {
			a.notice = err.Error()
		} else if loc.Path != "" {
			a.refresh()
		}
	}

	if len(folders) == 0 {
		a.dupThresholdBar(c)
		ui.Column(c).Grow(1).Center().Gap(14).Children(func() {
			ui.Box(c).Size(66, 66).Radius(18).Center().Background(accentBlue(t).Alpha(.09)).Children(func() {
				glyph(c, "folder", 33, accentBlue(t))
			})
			ui.Text(c, nt("选择要查重的目录")).FontSize(18).Bold().TextColor(ink(t))
			ui.Text(c, nt("支持单目录或多目录交叉查重 · 可移入回收区、系统回收站或 CoW 无损去重")).FontSize(13).TextColor(hint(t)).MaxLines(2)
			ui.PrimaryButton(c, nt("选择目录…")).OnClick(pickPrimary)
			if a.disk != nil {
				quick := a.disk.DuplicateQuickFolders()
				if len(quick) > 0 {
					ui.Column(c).AlignItems(ui.Center).Gap(8).Padding(10, 0, 0, 0).Children(func() {
						ui.Text(c, nt("快速扫描常用目录")).FontSize(12).TextColor(hint(t))
						ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
							if len(quick) > 1 {
								ui.Button(c, nt("全部个人目录")).OnClick(func() {
									paths := make([]string, 0, len(quick))
									for _, loc := range quick {
										paths = append(paths, loc.Path)
									}
									if _, err := a.disk.SetDuplicateFolders(paths); err != nil {
										a.notice = err.Error()
										return
									}
									a.navigate(duplicatePage)
								})
							}
							limit := min(len(quick), 4)
							for _, loc := range quick[:limit] {
								target := loc
								ui.Button(c.Key(target.Path), nt(target.Name)).Tooltip(target.Path).OnClick(func() {
									if _, err := a.disk.SetDuplicateFolder(target.Path); err != nil {
										a.notice = err.Error()
										return
									}
									a.navigate(duplicatePage)
								})
							}
						})
						if len(quick) > 4 {
							ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
								for _, loc := range quick[4:] {
									target := loc
									ui.Button(c.Key(target.Path), nt(target.Name)).Tooltip(target.Path).OnClick(func() {
										if _, err := a.disk.SetDuplicateFolder(target.Path); err != nil {
											a.notice = err.Error()
											return
										}
										a.navigate(duplicatePage)
									})
								}
							})
						}
					})
				}
			}
		})
		return
	}

	// Active folders bar with multi-directory controls.
	ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
		if a.cancel == nil {
			ui.Button(c, nt("更换目录…")).OnClick(pickPrimary)
			ui.Button(c, nt("添加对比目录…")).OnClick(addFolder)
		}
		for i, p := range folders {
			if i >= 3 {
				ui.Textf(c, nt("+%d 个目录"), len(folders)-3).FontSize(11).TextColor(hint(t))
				break
			}
			folderPath := p
			ui.Row(c.Key(folderPath)).Gap(6).Padding(4, 9).Radius(7).Background(panelColor(t)).Border(1, rule(t)).AlignItems(ui.Center).Children(func() {
				glyph(c, "folder", 13, accentBlue(t))
				ui.Text(c, a.shortPath(folderPath)).FontSize(12).TextColor(ink(t)).MaxLines(1).Ellipsis("…").Tooltip(folderPath)
				if a.cancel == nil {
					ui.Text(c, "×").Label(nt("移除目录 ") + filepath.Base(folderPath)).FontSize(12).Bold().TextColor(hint(t)).OnClick(func() {
						a.disk.RemoveDuplicateFolder(folderPath)
						if len(a.disk.DuplicateFolders()) == 0 {
							a.entries = nil
							a.extra.copies = scan.DuplicateReport{}
							clear(a.selected)
						} else {
							a.refresh()
						}
					})
				}
			})
		}
		ui.Spacer(c)
	})

	// Threshold + file type filter controls.
	w, _ := c.Size()
	a.dupThresholdBar(c)
	typeLabels := make([]string, len(dupTypeOptions))
	typeActive := 0
	for i, opt := range dupTypeOptions {
		typeLabels[i] = nt(opt.label)
		if a.dupTypeFilter == opt.key {
			typeActive = i
		}
	}
	field(c, nt("文件类型"), func() {
		strip(c, typeLabels, typeActive, func(idx int) {
			a.dupTypeFilter = dupTypeOptions[idx].key
			clear(a.selected)
			a.dupGroupLimit = 40
		})
	})

	// Fallback for preview tests that inject flat entries without DuplicateReport.
	if len(a.extra.copies.Groups) == 0 && len(a.entries) > 0 {
		a.rowList(c, a.filtered(a.entries), nt("搜索文件名或路径"))
		return
	}

	if a.cancel != nil && len(a.extra.copies.Groups) == 0 {
		a.empty(c, "folder", nt("正在扫描重复文件…"), nt("先按大小与首尾摘要初筛，再以 SHA-256 逐字节核验"))
		return
	}

	groups, extraCopies, extraBytes := a.filterDuplicateGroups()
	totalSelectable := 0
	for _, vg := range groups {
		totalSelectable += len(vg.selectable)
	}

	// Summary metrics cards when results exist.
	if len(a.extra.copies.Groups) > 0 {
		ui.Row(c).Gap(10).Children(func() {
			dupStatCard(c, "grid", nt("重复组数"), fmt.Sprintf("%d", len(groups)), accentBlue(t))
			dupStatCard(c, "file", nt("多余副本"), fmt.Sprintf("%d", extraCopies), violet(t))
			dupStatCard(c, "clean", nt("可释放空间"), nativeSize(extraBytes), teal(t))
		})
	}

	// Search & batch controls toolbar.
	ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
		glyph(c, "search", 16, hint(t))
		placeholder := nt("搜索文件名或路径")
		if w < 960 {
			placeholder = nt("搜索")
		}
		a.search(c, placeholder)
		if ui.Checkbox(c, &a.onlyEligible, nt("仅可选")).Changed() {
			clear(a.selected)
			a.dupGroupLimit = 40
		}
		if a.cancel == nil && totalSelectable > 0 {
			ui.Button(c, nt("勾选全部推荐副本")).OnClick(func() {
				a.selectAllRecommendedDuplicates(groups)
			})
		}
	})

	if len(groups) == 0 {
		title, detail := nt("未发现重复文件"), nt("可尝试调低文件下限、切换文件类型或添加其他目录")
		if a.query != "" || a.dupTypeFilter != "" || a.onlyEligible {
			title, detail = nt("暂无匹配的重复文件"), nt("可清空搜索条件或切换文件类型筛选")
		}
		a.empty(c, "folder", title, detail)
		return
	}

	limit := a.dupGroupLimit
	if limit <= 0 {
		limit = 40
	}
	if a.dupCollapsed == nil {
		a.dupCollapsed = map[int]bool{}
	}

	// Grouped cards list.
	ui.Scroll(c.Key(fmt.Sprint("dup", a.query, a.dupTypeFilter, a.onlyEligible, len(folders)))).Grow(1).Basis(0).MinHeight(0).Children(func() {
		ui.Column(c).FillWidth().Gap(10).Children(func() {
			for _, vg := range groups[:min(len(groups), limit)] {
				vg := vg
				collapsed := a.dupCollapsed[vg.origIdx]
				allGroupSelected := len(vg.selectable) > 0
				for _, cp := range vg.selectable {
					if !a.selected[cp.ID] {
						allGroupSelected = false
						break
					}
				}
				ui.Column(c.Key(vg.origIdx)).Radius(10).Background(panelColor(t)).Border(1, rule(t)).Padding(10, 12).Gap(8).Children(func() {
					// Group header.
					ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
						arrow := "▾"
						if collapsed {
							arrow = "▸"
						}
						ui.Text(c, arrow).Label(fmt.Sprintf(nt("折叠第 %d 组"), vg.origIdx+1)).FontSize(13).Bold().TextColor(hint(t)).Padding(2, 4).OnClick(func() {
							a.dupCollapsed[vg.origIdx] = !collapsed
						})
						chip(c, fmt.Sprintf(nt("第 %d 组"), vg.origIdx+1), accentBlue(t))
						chip(c, dupTypeLabel(vg.category), violet(t))
						summary := fmt.Sprintf(nt("%d 份 · 单份 %s · 可省 %s"), vg.group.Count, nativeSize(vg.group.Size), nativeSize(vg.extraBytes))
						ui.Text(c, summary).FontSize(12).FontWeight(580).TextColor(ink(t)).MaxLines(1).Ellipsis("…").Tooltip(summary)
						ui.Spacer(c)
						if len(vg.selectable) > 0 && a.cancel == nil {
							btnText := nt("勾选本组副本")
							if allGroupSelected {
								btnText = nt("取消本组")
							}
							ui.Button(c, btnText).Label(fmt.Sprintf("%s %d", btnText, vg.origIdx+1)).OnClick(func() {
								if a.selected == nil {
									a.selected = map[string]bool{}
								}
								for _, cp := range vg.selectable {
									if allGroupSelected {
										delete(a.selected, cp.ID)
									} else if len(a.selected) < maxFiles {
										a.selected[cp.ID] = true
									}
								}
							})
						} else if len(vg.selectable) == 0 {
							chip(c, nt("只读"), hint(t))
						}
					})
					if !collapsed {
						divider(c)
						for idx, cp := range vg.group.Copies {
							cp := cp
							eligible := !cp.Recommended && cp.ID != "" && vg.keeper.ID != "" && vg.keeper.ID != cp.ID && vg.group.Count == len(vg.group.Copies)
							rowCopy := nativeRow{
								groupIdx:  vg.origIdx,
								modified:  cp.ModifiedAt,
								title:     filepath.Base(cp.Path),
								path:      cp.Path,
								size:      vg.group.Size,
								trashOnly: cp.TrashOnly,
							}
							if eligible {
								rowCopy.id = cp.ID
								rowCopy.keeper = vg.keeper.ID
								rowCopy.detail = fmt.Sprintf(nt("第 %d 组 · %d 份 · 保留 %s"), vg.origIdx+1, vg.group.Count, vg.keeper.Path)
							} else if cp.Recommended {
								rowCopy.detail = fmt.Sprintf(nt("第 %d 组 · %d 份 · 保留文件"), vg.origIdx+1, vg.group.Count)
							} else {
								rowCopy.detail = fmt.Sprintf(nt("第 %d 组 · %d 份 · 只读"), vg.origIdx+1, vg.group.Count)
							}

							row := ui.Row(c.Key(fmt.Sprintf("%d-%d", vg.origIdx, idx))).Gap(10).Padding(7, 8).Radius(7).AlignItems(ui.Center)
							if row.Hovered() && a.disk != nil && a.disk.Platform() == "darwin" && cp.Path != "" && !c.FocusTakesText() && c.Shortcut(0, ui.KeySpace) {
								a.alert(a.disk.QuickLook(cp.Path))
							}
							if eligible && a.selected[cp.ID] {
								row.Background(accentBlue(t).Alpha(.09))
							} else if row.Hovered() {
								row.Background(t.Background)
							}
							row.Children(func() {
								if cp.Recommended {
									glyph(c, "check", 15, teal(t))
								} else if eligible && a.cancel == nil {
									if a.selected == nil {
										a.selected = map[string]bool{}
									}
									checked := a.selected[cp.ID]
									if ui.Checkbox(c, &checked, "").Label(nt("选择 ") + filepath.Base(cp.Path)).Changed() {
										if checked {
											a.selected[cp.ID] = true
										} else {
											delete(a.selected, cp.ID)
										}
									}
								} else {
									glyph(c, "lock", 15, hint(t))
								}

								ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
									ui.Row(c).Gap(7).AlignItems(ui.Center).Children(func() {
										ui.Text(c, filepath.Base(cp.Path)).Label(nt("详情 ") + filepath.Base(cp.Path)).FontSize(13).FontWeight(610).TextColor(ink(t)).MaxLines(1).Ellipsis("…").Tooltip(cp.Path).OnClick(func() {
											focused := rowCopy
											a.focus = &focused
										})
										if cp.Recommended {
											chip(c, nt("保留"), teal(t))
										} else if cp.TrashOnly {
											chip(c, nt("仅回收站"), t.Warning)
										} else if cp.ID == "" {
											chip(c, nt("只读"), hint(t))
										}
									})
									meta := a.shortPath(cp.Path) + "  ·  " + when(cp.ModifiedAt)
									ui.Text(c, meta).FontSize(11).TextColor(hint(t)).MaxLines(1).Ellipsis("…").Tooltip(cp.Path)
								})

								if eligible && a.cancel == nil {
									ui.Button(c, nt("设为保留")).Label(nt("设为保留 ") + filepath.Base(cp.Path)).OnClick(func() {
										a.keepCopy(cp.ID)
									})
								}
								if w >= 960 && a.disk != nil {
									ui.Button(c, nt("定位")).Label(nt("定位 ") + filepath.Base(cp.Path)).OnClick(func() {
										a.alert(a.disk.Reveal(cp.Path))
									})
								}
							})
						}
					}
				})
			}
			if len(groups) > limit {
				ui.Button(c, nt("显示更多")).OnClick(func() { a.dupGroupLimit = limit + 40 })
			}
		})
	})

	a.duplicateActionBar(c)
}

func dupStatCard(c *ui.Context, icon, title, value string, color ui.Color) {
	t := c.Theme()
	ui.Row(c).Grow(1).Basis(0).MinWidth(0).Padding(10, 12).AlignItems(ui.Center).Gap(9).Border(1, rule(t)).Radius(10).Background(panelColor(t)).Children(func() {
		tileIcon(c, icon, color)
		ui.Column(c).MinWidth(0).Gap(2).Children(func() {
			ui.Text(c, title).FontSize(11).TextColor(hint(t)).MaxLines(1)
			ui.Text(c, value).FontSize(16).Bold().TextColor(ink(t)).MaxLines(1)
		})
	})
}

func (a *nativeDashboard) duplicateActionBar(c *ui.Context) {
	if a.cancel != nil || len(a.entries) == 0 {
		return
	}
	picks := copyPicks(a.entries, a.selected, len(a.entries))
	if len(picks) == 0 {
		return
	}
	var total int64
	hasTrashOnly := false
	for _, r := range a.entries {
		if r.id != "" && a.selected[r.id] {
			total += r.size
			if r.trashOnly {
				hasTrashOnly = true
			}
		}
	}
	ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
		ui.Column(c).Gap(2).Children(func() {
			ui.Textf(c, nt("已选 %d 项 · %s"), len(picks), nativeSize(total)).FontWeight(600)
			if hasTrashOnly {
				ui.Text(c, nt("含自定义目录副本，仅支持移到系统回收站或 CoW 去重")).FontSize(11).TextColor(hint(c.Theme()))
			}
		})
		ui.Spacer(c)
		ui.Button(c, nt("取消勾选")).OnClick(func() { clear(a.selected) })
		if a.disk != nil && a.disk.Platform() != "windows" {
			ui.Button(c, nt("CoW 去重…")).OnClick(func() {
				a.runAction(func(ctx context.Context) (string, bool, error) {
					out, err := a.disk.CloneDuplicates(ctx, picks)
					return fmt.Sprintf(nt("克隆 %d 项，跳过 %d 项 %s"), len(out.Cloned), len(out.Skipped), out.Warning), out.Cancelled, err
				})
			})
		}
		runTrash := func() {
			a.runAction(func(ctx context.Context) (string, bool, error) {
				out, err := a.disk.TrashDuplicates(ctx, picks)
				return fmt.Sprintf(nt("移到系统回收站 %d 项，跳过 %d 项 %s"), out.Completed, out.Skipped, out.Warning), out.Cancelled, err
			})
		}
		if hasTrashOnly {
			ui.PrimaryButton(c, nt("移到系统回收站…")).OnClick(runTrash)
		} else {
			ui.Button(c, nt("移到系统回收站…")).OnClick(runTrash)
			ui.PrimaryButton(c, nt("核对移入回收区…")).OnClick(func() {
				a.runAction(func(ctx context.Context) (string, bool, error) {
					out, err := a.disk.StoreDuplicates(ctx, picks)
					return fmt.Sprintf(nt("移入回收区 %d 项，跳过 %d 项 %s"), out.Completed, out.Skipped, out.Warning), out.Cancelled, err
				})
			})
		}
	})
}
