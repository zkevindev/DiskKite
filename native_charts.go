//go:build !classic

package main

import (
	"math"
	"sort"

	"github.com/egoist/mygo/ui"
)

var chartColors = []ui.Color{
	ui.RGB(50, 115, 229), ui.RGB(15, 159, 144), ui.RGB(133, 103, 212), ui.RGB(213, 129, 38),
	ui.RGB(42, 149, 189), ui.RGB(188, 84, 126), ui.RGB(103, 129, 162), ui.RGB(96, 153, 78),
}

type segment struct {
	row   nativeRow
	color ui.Color
	other bool
}

func chartSegments(rows []nativeRow) ([]segment, int64) {
	var segments []segment
	var total int64
	for _, r := range rows {
		if r.size <= 0 {
			continue
		}
		total += r.size
		segments = append(segments, segment{row: r})
	}
	sort.SliceStable(segments, func(i, j int) bool { return segments[i].row.size > segments[j].row.size })
	if len(segments) > len(chartColors) {
		var rest int64
		for _, s := range segments[len(chartColors)-1:] {
			rest += s.row.size
		}
		segments = append(segments[:len(chartColors)-1], segment{row: nativeRow{title: nt("其他"), size: rest}, other: true})
	}
	for i := range segments {
		segments[i].color = chartColors[i]
	}
	return segments, total
}

func (a *nativeDashboard) chart(c *ui.Context, rows []nativeRow, ring bool) {
	t := c.Theme()
	values, total := chartSegments(rows)
	if total <= 0 {
		return
	}
	_, height := c.Size()
	h := float32(166)
	if height < 650 {
		h = 118
	}
	click := func(s segment) {
		r := s.row
		if s.other {
			a.spaceMap = false
			return
		}
		if r.typeIndex > 0 {
			a.largeType = r.typeIndex - 1
			a.resetFilter()
			return
		}
		if r.folder && a.source.mode != applicationMode {
			a.openDirectory(r.path)
			return
		}
		a.focus = &r
	}
	ui.Row(c).Height(h).Gap(14).AlignItems(ui.Stretch).Children(func() {
		if ring {
			ui.Column(c).Width(h).Center().Draw(func(p *ui.Painter, r ui.Rect) {
				radius := min(r.W, r.H)/2 - 9
				start := -math.Pi / 2
				for _, s := range values {
					sweep := 2 * math.Pi * float64(s.row.size) / float64(total)
					gap := min(.018, sweep*.1)
					var path ui.Path
					for j := 0; j <= 96; j++ {
						angle := start + gap + (sweep-2*gap)*float64(j)/96
						x, y := r.X+r.W/2+radius*float32(math.Cos(angle)), r.Y+r.H/2+radius*float32(math.Sin(angle))
						if j == 0 {
							path.MoveTo(x, y)
						} else {
							path.LineTo(x, y)
						}
					}
					p.StrokePath(&path, h*.078, s.color)
					start += sweep
				}
			}).Children(func() {
				ui.Text(c, nativeSize(total)).FontSize(14).Bold().TextColor(ink(t))
				note(c, nt("文件类型"))
			})
		} else {
			ui.Row(c).Grow(1).MinWidth(0).AlignItems(ui.Stretch).Children(func() { splitMap(c, values, total, true, click) })
		}
		list := ui.Scroll(c)
		if ring {
			list.Grow(1)
		} else {
			list.Width(218)
		}
		list.Children(func() {
			ui.Column(c).FillWidth().Gap(3).Children(func() {
				for i, s := range values {
					row := ui.Row(c.Key(i)).AlignItems(ui.Center).Gap(7).Padding(5, 6).Radius(6)
					if row.Hovered() {
						row.Background(panelColor(t))
					}
					row.OnClick(func() { click(s) }).Children(func() {
						ui.Box(c).Size(8, 8).Radius(3).Background(s.color)
						ui.Text(c, s.row.title).Grow(1).MinWidth(0).MaxLines(1).Ellipsis("…").Tooltip(s.row.title).FontSize(12)
						ui.Textf(c, "%.1f%%", 100*float64(s.row.size)/float64(total)).TextColor(hint(t)).FontSize(12)
					})
				}
			})
		})
	})
}

// Partition near half of the total area, alternating the split axis.
func splitMap(c *ui.Context, values []segment, total int64, horizontal bool, click func(segment)) {
	if len(values) == 1 {
		s := values[0]
		box := ui.Column(c).Grow(1).MinWidth(0).MinHeight(0).Center().Clip().Radius(7).Background(s.color.Alpha(.16)).Border(1, s.color.Alpha(.35)).Tooltip(s.row.title + " · " + nativeSize(s.row.size))
		if box.Hovered() {
			box.Background(s.color.Alpha(.27))
		}
		box.OnClick(func() { click(s) }).Children(func() {
			ui.Text(c, s.row.title).FillWidth().TextAlign(ui.Center).MaxLines(1).Ellipsis("…").FontSize(12).FontWeight(600).TextColor(ink(c.Theme()))
			ui.Text(c, nativeSize(s.row.size)).FillWidth().TextAlign(ui.Center).MaxLines(1).Ellipsis("…").FontSize(11).TextColor(hint(c.Theme()))
		})
		return
	}
	n, part := 1, values[0].row.size
	for n < len(values)-1 && part < total/2 {
		part += values[n].row.size
		n++
	}
	group := ui.Row
	if !horizontal {
		group = ui.Column
	}
	group(c).Grow(1).MinHeight(0).MinWidth(0).Clip().Gap(4).AlignItems(ui.Stretch).Children(func() {
		for i, chunk := range [][]segment{values[:n], values[n:]} {
			size := []int64{part, total - part}[i]
			ui.Column(c).Grow(float32(size) / float32(total) * 100).Basis(0).MinWidth(0).MinHeight(0).AlignItems(ui.Stretch).Children(func() { splitMap(c, chunk, size, !horizontal, click) })
		}
	})
}
