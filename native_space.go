//go:build !classic

package main

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo/ui"
)

const (
	locationMode = iota
	applicationMode
	volumeMode
	chosenMode
)

func (d *Disk) spaceData(ctx context.Context, relative string, o scanOptions) (p pageData, err error) {
	src := o.source
	if src.path == "" {
		switch src.mode {
		case applicationMode:
			p.sources = d.Applications()
		case volumeMode:
			p.volumes, err = d.Volumes()
			for _, v := range p.volumes {
				p.sources = append(p.sources, Location{Name: v.Name, Path: v.Path})
			}
		default:
			p.sources = d.Locations()
		}
		return
	}
	if o.reviewMode == "uninstall" {
		p.rows, p.note, err = d.uninstallRows(ctx, src.path)
		return
	}
	switch src.mode {
	case locationMode:
		list := d.Locations()
		if src.index < 0 || src.index >= len(list) || list[src.index].Path != src.path {
			return p, errors.New(nt("位置已变化，请重新选择"))
		}
		p.analysis, err = d.Analyze(ctx, src.index, relative)
	case applicationMode:
		p.analysis, err = d.AnalyzeApp(ctx, src.path)
	case volumeMode:
		p.analysis, err = d.AnalyzeVolume(ctx, src.path, relative)
	case chosenMode:
		p.analysis, err = d.AnalyzeChosen(ctx, relative)
	}
	if err != nil {
		return
	}
	if p.analysis.Warnings > 0 {
		p.note = fmt.Sprintf(nt("%d 条扫描警告，结果可能不完整"), p.analysis.Warnings)
	}
	for _, item := range p.analysis.Items {
		r := nativeRow{title: item.Name, path: item.Path, size: item.Bytes, folder: item.Folder, modified: item.ModifiedAt, detail: when(item.ModifiedAt)}
		if item.Advice.Reason != "" {
			r.detail += "  ·  " + item.Advice.Reason
		}
		if !p.analysis.ReadOnly {
			r.id = item.Advice.ID
			r.candidate = item.Advice.Bytes
		}
		p.rows = append(p.rows, r)
	}
	return
}
func (a *nativeDashboard) selectSource(src sourceChoice) {
	a.source = src
	a.relative = ""
	a.reviewMode = ""
	a.resetFilter()
	a.refresh()
}
func (a *nativeDashboard) space(c *ui.Context) {
	t := c.Theme()
	src := a.source
	if a.manifest != nil {
		inline(c, func() {
			ui.Button(c, nt("返回分析")).OnClick(func() { a.manifest = nil; a.resetFilter() })
			note(c, nt("只会移动再次勾选的文件，文件夹本身保留。"))
		})
		a.rowList(c, a.filtered(a.manifest), nt("搜索候选文件"))
		return
	}
	if src.path == "" {
		inline(c, func() {
			strip(c, []string{nt("按目录"), nt("按应用"), nt("磁盘卷")}, src.mode, func(i int) { a.selectSource(sourceChoice{mode: i}) })
			ui.Spacer(c)
			ui.Button(c, nt("选择目录…")).OnClick(func() {
				loc, err := a.disk.ChooseFolder()
				if err != nil {
					a.alert(err)
				} else if loc.Path != "" {
					a.selectSource(sourceChoice{mode: chosenMode, path: loc.Path, name: loc.Name})
				}
			})
		})
		inline(c, func() { glyph(c, "search", 15, hint(t)); a.search(c, nt("搜索名称或路径")) })
		q := strings.ToLower(strings.TrimSpace(a.query))
		scrollBody(c, fmt.Sprint(src.mode, q), func() {
			shown := 0
			for n, loc := range a.extra.sources {
				if !strings.Contains(strings.ToLower(loc.Name+" "+loc.Path), q) {
					continue
				}
				shown++
				if shown > a.limit {
					a.showMore(c, shown)
					break
				}
				row := ui.Row(c.Key(n)).Label(loc.Name).AlignItems(ui.Center).Gap(12).Padding(12).Border(1, rule(t)).Radius(10)
				if row.Hovered() {
					row.Background(panelColor(t))
				}
				row.OnClick(func() { a.selectSource(sourceChoice{mode: src.mode, index: n, path: loc.Path, name: loc.Name}) }).Children(func() {
					tileIcon(c, []string{"folder", "grid", "drive"}[src.mode], accentBlue(t))
					ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() { line(c, loc.Name, 14, ink(t), 620); line(c, a.shortPath(loc.Path), 12, hint(t), 450) })
					if src.mode == volumeMode {
						v := a.extra.volumes[n]
						note(c, nativeSize(v.Available)+" / "+nativeSize(v.Total))
					}
					glyph(c, "right", 16, hint(t))
				})
			}
			if shown == 0 && a.cancel == nil {
				note(c, nt("暂无匹配项"))
			}
		})
		return
	}
	inline(c, func() {
		ui.Button(c, nt("返回列表")).OnClick(func() {
			mode := src.mode
			if mode == chosenMode {
				mode = locationMode
			}
			a.selectSource(sourceChoice{mode: mode})
		})
		if a.relative != "" {
			if filepath.Dir(a.relative) != "." {
				ui.Button(c, nt("起始目录")).Tooltip(src.path).OnClick(func() { a.openDirectory(src.path) })
			}
			ui.Button(c, nt("上一级")).OnClick(func() { a.openDirectory(filepath.Dir(filepath.Join(src.path, a.relative))) })
		}
		desc := a.shortPath(filepath.Join(src.path, a.relative))
		if src.mode == applicationMode {
			desc = src.name
		}
		ui.Text(c, desc).Bold().MinWidth(0).Grow(1).MaxLines(1).Ellipsis("…").Tooltip(filepath.Join(src.path, a.relative))
		if src.mode == applicationMode && a.disk.Platform() == "darwin" && a.cancel == nil {
			label := nt("核对卸载…")
			if a.reviewMode == "uninstall" {
				label = nt("返回占用")
			}
			ui.Button(c, label).OnClick(func() {
				if a.reviewMode == "uninstall" {
					a.reviewMode = ""
				} else {
					a.reviewMode = "uninstall"
				}
				a.resetFilter()
				a.refresh()
			})
		}
	})
	if a.cancel != nil || !a.loaded {
		return
	}
	if a.reviewMode == "uninstall" {
		note(c, nt("需勾选应用本身。请核对关联数据，移到系统回收站后应用将不可用。"))
		a.rowList(c, a.filtered(a.entries), nt("搜索关联文件"))
		return
	}
	b := a.extra.analysis
	if u := b.App; u != nil {
		note(c, fmt.Sprintf(nt("应用 %s  ·  数据 %s  ·  共享 %s  ·  缓存 %s  ·  最近使用 %s"), nativeSize(u.Binary), nativeSize(u.Data), nativeSize(u.Shared), nativeSize(u.Cache), when(u.LastUsedAt)))
	}
	if a.largeType >= 0 && a.largeType < len(b.FileTypes) {
		k := b.FileTypes[a.largeType]
		inline(c, func() {
			ui.Button(c, nt("返回类型")).OnClick(func() { a.largeType = -1; a.resetFilter() })
			note(c, fileKindName(k.Kind)+nt(" · 占用最大的文件"))
		})
		var rows []nativeRow
		for _, f := range k.Largest {
			rows = append(rows, nativeRow{title: filepath.Base(f.Path), path: f.Path, size: f.Bytes, modified: f.ModifiedAt, detail: when(f.ModifiedAt)})
		}
		a.rowList(c, a.filtered(rows), nt("搜索文件名或路径"))
		return
	}
	inline(c, func() {
		labels := []string{nt("项目"), nt("空间图")}
		if len(b.FileTypes) > 0 {
			labels = append(labels, nt("文件类型"))
		}
		idx := 0
		if a.spaceMap {
			idx = 1
		} else if a.fileTypes {
			idx = 2
		}
		strip(c, labels, idx, func(n int) { a.fileTypes = n == 2; a.spaceMap = n == 1; a.resetFilter() })
		ui.Spacer(c)
		if b.ReadOnly {
			chip(c, nt("只读"), hint(t))
		}
		ui.Text(c, nativeSize(b.Bytes)).TextColor(accentBlue(t)).Bold()
	})
	rows := a.entries
	if a.fileTypes {
		rows = nil
		for i, k := range b.FileTypes {
			r := nativeRow{title: fileKindName(k.Kind), detail: fmt.Sprintf(nt("%d 个文件"), k.Count), size: k.Bytes, typeIndex: i + 1}
			if k.Advice != nil && !b.ReadOnly {
				r.id = k.Advice.ID
				r.candidate = k.Advice.Bytes
				r.detail += " · " + k.Advice.Reason
			}
			rows = append(rows, r)
		}
	}
	rows = a.filtered(rows)
	if a.spaceMap || a.fileTypes {
		a.chart(c, rows, a.fileTypes)
	}
	a.rowList(c, rows, nt("搜索名称、路径或类型"))
}
func fileKindName(kind string) string {
	names := map[string]string{"video": nt("视频"), "images": nt("图片"), "audio": nt("音频"), "documents": nt("文档"), "archives": nt("压缩包"), "models": nt("模型文件"), "code": nt("代码与配置"), "other": nt("其他"), "apps": nt("应用与安装包"), "databases": nt("数据库"), "logs": nt("日志"), "noExtension": nt("无扩展名")}
	if name := names[kind]; name != "" {
		return name
	}
	return kind
}
func (a *nativeDashboard) spaceButtons(c *ui.Context, r nativeRow) {
	if a.manifest != nil || a.reviewMode != "" {
		return
	}
	if r.typeIndex > 0 {
		ui.Button(c, nt("明细")).OnClick(func() { a.largeType = r.typeIndex - 1; a.resetFilter() })
		return
	}
	if r.folder && a.source.mode != applicationMode {
		ui.Button(c, nt("进入")).OnClick(func() { a.openDirectory(r.path) })
	}
	ui.Button(c, nt("详情")).OnClick(func() { a.focus = &r })
}
