//go:build !classic

package main

import (
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

// IPv4 and IPv6 bindings often describe one service. Group them for display
// only. EndListener still verifies the entire original owner and endpoint set.
type listenerKey struct {
	pid, port    int
	protocol, id string
	start        int64
}
type listenerGroup struct {
	key       listenerKey
	row       PortRow
	endpoints []string
	local     bool
}

func groupListeners(rows []PortRow) []listenerGroup {
	index := make(map[listenerKey]int)
	var groups []listenerGroup
	for _, r := range rows {
		k := listenerKey{r.PID, r.Port, r.Protocol, r.ID, r.StartedAt}
		n, ok := index[k]
		if !ok || r.PID <= 0 {
			n = len(groups)
			index[k] = n
			groups = append(groups, listenerGroup{key: k, row: r, local: true})
		}
		g := &groups[n]
		g.endpoints = append(g.endpoints, r.endpoint())
		g.local = g.local && (net.ParseIP(r.Address).IsLoopback() || strings.EqualFold(r.Address, "localhost"))
	}
	return groups
}

func (a *nativeDashboard) listeners(c *ui.Context) {
	t := c.Theme()
	groups := groupListeners(a.ports.Items)
	owners := map[int]bool{}
	local := 0
	counts := map[string]int{"": len(groups)}
	for _, g := range groups {
		if g.row.PID > 0 {
			owners[g.row.PID] = true
		}
		counts[g.row.Protocol]++
		if g.local {
			local++
		}
	}
	ui.Row(c).Gap(10).Children(func() {
		metric(c, "ports", nt("监听服务"), len(groups), accentBlue(t))
		metric(c, "cpu", nt("关联进程"), len(owners), violet(t))
		metric(c, "lock", nt("仅本机监听"), local, teal(t))
	})
	ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
		ui.Row(c).Background(sidebarColor(t)).Padding(3).Gap(2).Radius(9).Children(func() {
			for _, p := range []string{"", "TCP", "UDP"} {
				label := p
				if p == "" {
					label = nt("全部")
				}
				tab := ui.Row(c.Key(label)).Padding(6, 10).Radius(7).Label(label)
				color := hint(t)
				if a.protocol == p {
					tab.Background(t.Background).Border(1, rule(t))
					color = accentBlue(t)
				} else if tab.Hovered() {
					tab.Background(t.SurfaceHover)
				}
				tab.OnClick(func() { a.protocol = p; a.expanded = nil; a.limit = 60 }).Children(func() {
					ui.Textf(c, "%s  %d", label, counts[p]).TextColor(color).FontSize(12).FontWeight(600)
				})
			}
		})
		a.search(c, nt("搜索进程、端口、地址或 PID"))
		ui.Button(c, nt("文件占用排查")).OnClick(func() { a.openLockInspector("") })
	})
	q := strings.ToLower(strings.TrimSpace(a.query))
	matches := groups[:0]
	for _, g := range groups {
		p := g.row
		if a.protocol != "" && a.protocol != p.Protocol {
			continue
		}
		status := nt(p.ProtectionReason)
		if p.Residual {
			status += " " + nt("残留进程")
		}
		if p.InTrash {
			status += " " + nt("应用已移至废纸篓")
		}
		if q != "" && !strings.Contains(strings.ToLower(status+" "+p.Process+" "+strconv.Itoa(p.PID)+" "+p.Path+" "+p.Command+" "+p.CWD+" "+strings.Join(g.endpoints, " ")), q) {
			continue
		}
		matches = append(matches, g)
	}
	if len(matches) == 0 {
		a.empty(c, "ports", nt("暂无匹配的监听服务"), nt("可切换协议或清空搜索条件"))
		return
	}
	w, _ := c.Size()
	compact := w < 990
	addressWidth := float32(134)
	if compact {
		addressWidth = 94
	}
	ui.Row(c).AlignItems(ui.Center).Gap(10).Padding(8, 12).Background(sidebarColor(t)).Radius(7).Children(func() {
		head := func(label string, width float32) {
			text := ui.Text(c, label).FontSize(12).TextColor(hint(t)).FontWeight(580)
			if width == 0 {
				text.Grow(1).MinWidth(0)
			} else {
				text.Width(width)
			}
		}
		head(nt("端口"), 62)
		head(nt("进程 / PID"), 0)
		head(nt("监听地址"), addressWidth)
		head(nt("启动时间"), 94)
		head(nt("已运行"), 105)
		head(nt("详情"), 34)
	})
	now := time.Now().UnixMilli()
	c.After(time.Second)
	ui.Scroll(c.Key(a.protocol + a.query)).Grow(1).Basis(0).MinHeight(0).Children(func() {
		ui.Column(c).FillWidth().Children(func() {
			for i, g := range matches[:min(len(matches), a.limit)] {
				p := g.row
				start, elapsed := p.timing(now)
				date, clock, _ := strings.Cut(start, " ")
				open := a.expanded != nil && *a.expanded == g.key
				color := accentBlue(t)
				if p.Protocol == "UDP" {
					color = violet(t)
				}
				key := g.key
				row := ui.Row(c.Key(i)).Gap(10).Padding(10, 12).AlignItems(ui.Center).Radius(7).Label(fmt.Sprintf("%s %d · %s · PID %d", p.Protocol, p.Port, p.Process, p.PID))
				if open {
					row.Background(accentBlue(t).Alpha(.08))
				} else if row.Hovered() {
					row.Background(panelColor(t))
				}
				row.OnClick(func() {
					if open {
						a.expanded = nil
					} else {
						a.expanded = &key
					}
				}).Children(func() {
					ui.Column(c).Width(62).Gap(3).AlignItems(ui.Start).Children(func() {
						ui.Textf(c, "%d", p.Port).FontSize(15).Bold().TextColor(ink(t))
						chip(c, p.Protocol, color)
					})
					ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
						line(c, p.Process, 14, ink(t), 620)
						ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
							ui.Textf(c, "PID %d", p.PID).TextColor(hint(t)).FontSize(11)
							if p.Residual {
								chip(c, nt("残留进程"), violet(t))
							}
						})
					})
					ui.Column(c).Width(addressWidth).Gap(4).Children(func() {
						addr := p.Address
						if len(g.endpoints) > 1 {
							addr = fmt.Sprintf(nt("%d 个地址"), len(g.endpoints))
						}
						line(c, addr, 12, ink(t), 520)
						scope := nt("指定接口")
						if g.local {
							scope = nt("仅本机")
						} else if p.Address == "0.0.0.0" || p.Address == "::" {
							scope = nt("全部接口")
						}
						ui.Text(c, scope).FontSize(11).TextColor(hint(t))
					})
					ui.Column(c).Width(94).Gap(4).Children(func() {
						ui.Text(c, date).FontSize(12).TextColor(ink(t))
						ui.Text(c, clock).FontSize(11).TextColor(hint(t))
					})
					ui.Text(c, elapsed).Width(105).FontSize(12).FontWeight(560).TextColor(ink(t)).MaxLines(1).Ellipsis("…").Tooltip(elapsed)
					ui.Box(c).Width(34).Center().Children(func() {
						if open {
							ui.Text(c, nt("收起")).FontSize(12).TextColor(accentBlue(t))
						} else {
							glyph(c, "right", 15, hint(t))
						}
					})
				})
				if open {
					ui.Column(c).Gap(7).Padding(12).Radius(8).Background(panelColor(t)).Children(func() {
						ui.Text(c, strings.Join(g.endpoints, "   ·   ")).FontSize(12).TextColor(ink(t))
						if p.Residual {
							inline(c, func() {
								label := nt("原可执行文件路径已失效或无法访问")
								if p.InTrash {
									label = nt("应用已移至废纸篓")
								}
								ui.Text(c, label).FontSize(12).FontWeight(600).TextColor(violet(t))
								if p.AppName != "" && !p.Protected {
									ui.Button(c, nt("查看关联数据")).OnClick(func() {
										a.invalidateCheckup()
										a.openCategory("residuals")
										a.grade = 2
										a.query = p.AppName
									})
								}
							})
						}
						if p.CWD != "" && p.CWD != "/" {
							inline(c, func() {
								ui.Button(c, nt("定位")).OnClick(func() { a.alert(a.disk.Reveal(p.CWD)) })
								ui.Text(c, p.CWD).Grow(1).MinWidth(0).MaxLines(1).Ellipsis("…").FontSize(12).TextColor(hint(t)).Tooltip(p.CWD)
							})
						}
						if p.Command != "" {
							note(c, p.Command)
						}
						if p.Path != "" {
							path := p.Path
							if p.PathSource == "lsof" {
								path = nt("lsof 映射记录") + " · " + path
							}
							line(c, path, 12, hint(t), 450)
						}
						ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
							if localPortURL(p.Protocol, p.Address, p.Port) != "" {
								ui.Button(c, nt("浏览器打开")).OnClick(func() { a.alert(a.disk.OpenLocalPort(p.Port, p.Address)) })
							}
							if p.ID == "" || p.Protected {
								glyph(c, "lock", 13, hint(t))
								reason := p.ProtectionReason
								if reason == "" {
									reason = "本次扫描仅供查看"
								}
								ui.Text(c, nt(reason)+" · "+nt("仅供查看")).TextColor(hint(t)).FontSize(12)
							} else {
								ui.Text(c, nt("结束进程会关闭该进程的全部监听端口")).FontSize(12).TextColor(hint(t))
								ui.Spacer(c)
								ui.Button(c, nt("结束进程…")).OnClick(func() { a.perform("end", []string{p.ID}) })
							}
						})
					})
				}
				divider(c)
			}
			a.showMore(c, len(matches))
		})
	})
	ui.Row(c).Gap(7).AlignItems(ui.Center).Children(func() {
		glyph(c, "info", 14, hint(t))
		ui.Textf(c, nt("显示 %d 项   ·   点击任意一行查看完整地址、路径与进程操作"), len(matches)).FontSize(12).TextColor(hint(t))
	})
}
