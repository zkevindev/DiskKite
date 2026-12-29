//go:build !classic

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

type advisorState struct {
	open, configuring, preview bool
	tested                     bool
	draft                      AdvisorConfig
	secret, draftKey           string // Only live in the window. Never copied to Settings.
	models                     []string
	scope, goal, question      string
	includeReview, avoidDev    bool
	previous                   CheckupReport
	facts                      advisorFacts
	turns                      []advisorTurn
}

func (s *advisorState) resetScan() {
	*s = advisorState{secret: s.secret}
}
func (s *advisorState) clearTurns() {
	s.turns = nil
	s.preview = false
}
func (a *nativeDashboard) openAdvisor(scope string) {
	if a.cancel != nil || a.report.ScannedAt == 0 {
		return
	}
	clear(a.selected)
	a.notice = ""
	s := &a.advisor
	if scope != s.scope {
		s.clearTurns()
		s.question = ""
	}
	s.open = true
	s.scope = scope
	s.preview = false
	s.configuring = false
	var points []SpacePoint
	var err error
	if a.disk != nil {
		points, err = a.disk.SpaceHistory()
	}
	s.facts = projectAdvisor(a.report, &a.details, points, scope)
	s.facts.HistoryUnavailable = err != nil
	s.facts.compare(s.previous, a.report)
}
func (a *nativeDashboard) editAdvisor() {
	if a.cancel != nil {
		return
	}
	a.notice = ""
	s := &a.advisor
	s.open = true
	s.configuring = true
	s.tested = false
	s.draft = a.cfg.Advisor
	s.draftKey = s.secret
	s.models = nil
}
func (a *nativeDashboard) leaveAdvisor() {
	s := &a.advisor
	a.stop()
	a.notice = ""
	if s.configuring {
		s.configuring = false
		s.draftKey = ""
		s.models = nil
		if a.page == checkupPage {
			return
		}
	}
	if s.preview {
		s.preview = false
		return
	}
	s.open = false
}
func (a *nativeDashboard) advisorView(c *ui.Context) {
	s := &a.advisor
	t := c.Theme()
	inline(c, func() {
		ui.Button(c, nt("返回")).OnClick(a.leaveAdvisor)
		title := nt("AI 深入分析")
		if s.configuring {
			title = nt("模型设置")
		} else if s.preview {
			title = nt("发送内容")
		}
		ui.Text(c, title).FontSize(18).Bold().TextColor(ink(t))
		ui.Spacer(c)
		if a.cancel != nil {
			ui.Spinner(c)
			ui.Button(c, nt("停止请求")).OnClick(func() { a.stop(); a.notice = nt("请求已取消") })
		} else if !s.configuring && !s.preview {
			label := nt("本地规则")
			if a.cfg.Advisor.Provider != "" {
				label = a.cfg.Advisor.Model
			}
			ui.Text(c, label).MaxWidth(175).MaxLines(1).Ellipsis("…").Tooltip(label).TextColor(hint(t)).FontSize(12)
			ui.Button(c, nt("模型设置")).OnClick(a.editAdvisor)
		}
	})
	divider(c)
	if a.notice != "" {
		ui.Text(c, a.notice).MaxLines(3).Tooltip(a.notice).TextColor(t.Warning).FontSize(13)
	}
	if s.configuring {
		a.advisorSettings(c)
		return
	}
	if s.preview {
		p, e := s.prompt()
		if e != nil {
			note(c, e.Error())
			return
		}
		b, _ := json.MarshalIndent(p, "", "  ")
		note(c, nt("这是将发送给模型的数据，不含系统提示和鉴权头。问题与最近三轮对话按原文发送。"))
		scrollBody(c, "payload", func() { ui.Text(c, string(b)).Selectable().FontSize(12) })
		return
	}
	a.advisorResults(c)
}

func (a *nativeDashboard) advisorSettings(c *ui.Context) {
	s := &a.advisor
	edit := &s.draft
	busy := a.cancel != nil
	scrollBody(c, "advisor-config", func() {
		panel(c, nt("模型服务"), func() {
			names := []string{nt("关闭"), "Ollama", "LM Studio", nt("兼容 API")}
			ids := []string{"", "ollama", "lmstudio", "custom"}
			if !busy {
				strip(c, names, max(0, slices.Index(ids, edit.Provider)), func(i int) {
					if edit.Provider == ids[i] {
						return
					}
					*edit = AdvisorConfig{Provider: ids[i], BaseURL: []string{"", "http://127.0.0.1:11434/v1", "http://127.0.0.1:1234/v1", ""}[i]}
					s.draftKey = ""
					s.models = nil
					s.tested = false
					a.notice = ""
				})
			}
			if edit.Provider == "" {
				note(c, nt("模型默认关闭。目标方案和容量变化仍在本机计算。"))
				return
			}
			note(c, nt("服务地址"))
			if ui.TextInput(c, &edit.BaseURL).Disabled(busy).FillWidth().MaxLength(512).Placeholder("https://example.com/v1").Changed() {
				s.draftKey = ""
				s.tested = false
				s.models = nil
			}
			note(c, nt("API 密钥 · 选填，仅本次运行有效"))
			if ui.TextInput(c, &s.draftKey).Password().Disabled(busy).MaxLength(4096).FillWidth().Changed() {
				s.tested = false
			}
			inline(c, func() {
				if ui.TextInput(c, &edit.Model).Disabled(busy).Grow(1).MinWidth(0).MaxLength(180).Placeholder(nt("模型名称")).Changed() {
					s.tested = false
				}
				ui.Button(c, nt("获取模型列表")).Disabled(busy).OnClick(a.listAdvisorModels)
			})
			if len(s.models) > 0 {
				current := edit.Model
				if ui.Select(c, &current, s.models).Disabled(busy).FillWidth().Changed() {
					edit.Model = current
					s.tested = false
				}
			}
			inline(c, func() {
				ui.Button(c, nt("测试连接")).Disabled(busy).OnClick(a.testAdvisor)
				if s.tested {
					chip(c, nt("连接成功 · 模型已响应"), teal(c.Theme()))
				} else {
					note(c, nt("只发送固定测试消息，不发送体检或对话。"))
				}
			})
			note(c, nt("支持 Chat Completions。本机地址也可能转发到云端，请核对服务。获取列表仅发送认证信息。"))
		})
		note(c, nt("只在主动请求时连接。远程调用可能收费。不要在地址、模型名或问题中填入密钥和私人路径。"))
		inline(c, func() {
			ui.PrimaryButton(c, nt("保存设置")).Disabled(busy).OnClick(a.saveAdvisor)
			if s.draftKey != "" {
				ui.Button(c, nt("清除密钥")).Disabled(busy).OnClick(func() { s.draftKey = ""; s.tested = false })
			}
		})
	})
}
func (a *nativeDashboard) saveAdvisor() {
	s := &a.advisor
	cfg := a.cfg
	cfg.Advisor = s.draft
	cfg.Advisor.Model = strings.TrimSpace(cfg.Advisor.Model)
	cfg.Advisor.BaseURL = strings.TrimSpace(cfg.Advisor.BaseURL)
	if cfg.Advisor.Provider == "" {
		cfg.Advisor = AdvisorConfig{}
		s.draftKey = ""
	} else {
		if _, e := parseAdvisorService(cfg.Advisor, s.draftKey); e != nil {
			a.alert(e)
			return
		}
		if cfg.Advisor.Model == "" {
			a.notice = nt("请填写模型名称")
			return
		}
	}
	saved, e := a.disk.SaveSettings(cfg)
	if e != nil {
		a.alert(e)
		return
	}
	a.syncConfig(saved)
	s.secret = s.draftKey
	s.clearTurns()
	s.question = ""
	a.leaveAdvisor()
}
func (a *nativeDashboard) testAdvisor() {
	s := &a.advisor
	s.tested = false
	svc, err := parseAdvisorService(s.draft, s.draftKey)
	if err != nil {
		a.alert(err)
		return
	}
	if svc.model == "" {
		a.notice = nt("请填写模型名称")
		return
	}
	if !svc.local && !a.confirm(nt("测试远程模型连接？"), svc.base+"\n"+svc.model+"\n"+nt("仅发送固定测试消息和已填写的认证信息。可能产生费用。")) {
		return
	}
	a.background(func(ctx context.Context) (func(), error) {
		err := svc.probe(ctx)
		return func() { s.tested = true }, err
	})
}

func (a *nativeDashboard) listAdvisorModels() {
	s := &a.advisor
	svc, e := parseAdvisorService(s.draft, s.draftKey)
	if e != nil {
		a.alert(e)
		return
	}
	if !svc.local && !a.confirm(nt("向此服务请求模型列表？"), svc.base+"\n"+nt("如已填写密钥，将随请求发送。")) {
		return
	}
	s.models = nil
	s.tested = false
	a.background(func(ctx context.Context) (func(), error) {
		models, e := svc.models(ctx)
		return func() {
			s.models = models
			if s.draft.Model == "" {
				s.draft.Model = models[0]
			}
		}, e
	})
}
func (s *advisorState) prompt() (advisorPrompt, error) {
	goal, e := readGoal(s.goal, s.includeReview, s.avoidDev)
	if e != nil {
		return advisorPrompt{}, e
	}
	q := strings.TrimSpace(s.question)
	if q == "" {
		q = nt("根据当前体检、历史变化和目标，建议先核对哪些项目？解释风险和不确定性。")
	}
	if goal.AvoidDev && s.scope != "" && !goal.allows(s.scope) {
		return advisorPrompt{}, fmt.Errorf("%s", nt("此分类已被排除，请切换分类或调整范围。"))
	}
	p := advisorPrompt{Facts: s.facts, Goal: goal, Question: q, History: slices.Clone(s.turns)}
	return p.prepared(s.secret)
}
func (a *nativeDashboard) askAdvisor() {
	s := &a.advisor
	svc, e := parseAdvisorService(a.cfg.Advisor, s.secret)
	if e != nil {
		a.alert(e)
		return
	}
	p, e := s.prompt()
	if e != nil {
		a.alert(e)
		return
	}
	if !svc.local && !a.confirm(nt("发送至远程模型？"), svc.base+"\n"+svc.model+"\n\n"+nt("将发送脱敏体检、历史容量、目标、问题及最近三轮对话。可能产生费用。")) {
		return
	}
	english := a.cfg.Language == "en"
	a.background(func(ctx context.Context) (func(), error) {
		answer, e := svc.analyze(ctx, p, english)
		return func() {
			s.turns = append(p.History, advisorTurn{p.Question, answer})
			s.question = ""
		}, e
	})
}

func (a *nativeDashboard) clearConversation() {
	a.advisor.clearTurns()
	a.advisor.question = ""
	a.notice = ""
}

func (a *nativeDashboard) advisorResults(c *ui.Context) {
	s := &a.advisor
	t := c.Theme()
	busy := a.cancel != nil
	if !busy {
		inline(c, func() {
			titles, keys := []string{nt("全部分类")}, []string{""}
			current := titles[0]
			for _, cat := range a.report.Categories {
				if cat.InfoOnly {
					continue
				}
				titles = append(titles, nt(cat.Title))
				keys = append(keys, cat.Key)
				if cat.Key == s.scope {
					current = nt(cat.Title)
				}
			}
			if ui.Select(c, &current, titles).Width(200).Changed() {
				if i := slices.Index(titles, current); i >= 0 {
					a.openAdvisor(keys[i])
				}
			}
			ui.Spacer(c)
			note(c, nt("释放目标 · GiB"))
			if ui.TextInput(c, &s.goal).Width(100).Placeholder(nt("不限")).MaxLength(10).Changed() {
				s.clearTurns()
			}
		})
		inline(c, func() {
			if ui.Checkbox(c, &s.includeReview, nt("纳入需人工确认项")).Changed() {
				s.clearTurns()
			}
			if ui.Checkbox(c, &s.avoidDev, nt("避开开发工具和模型")).Changed() {
				s.clearTurns()
			}
			ui.Spacer(c)
			ui.Button(c, nt("发送内容")).OnClick(func() { s.preview = true })
		})
	}
	var answer advisorAnswer
	if len(s.turns) > 0 {
		answer = s.turns[len(s.turns)-1].Answer
	}
	g, e := readGoal(s.goal, s.includeReview, s.avoidDev)
	excluded := g.AvoidDev && s.scope != "" && !g.allows(s.scope)
	scrollBody(c, fmt.Sprint("advisor", s.scope, len(s.turns), s.includeReview, s.avoidDev), func() {
		if e != nil {
			note(c, e.Error())
			return
		}
		if excluded {
			note(c, nt("此分类已被排除，请切换分类或调整范围。"))
			return
		}
		if len(a.report.Issues) > 0 && !busy {
			inline(c, func() {
				ui.Text(c, nt("仅比较两次体检中都完整的分类")).TextColor(hint(t)).FontSize(12)
				ui.Spacer(c)
				a.issueButton(c)
			})
		}
		if answer.Summary != "" {
			panel(c, "", func() {
				inline(c, func() {
					chip(c, nt("AI 解读"), violet(t))
					ui.Spacer(c)
					if !busy {
						ui.Button(c, nt("清空对话")).OnClick(a.clearConversation)
					}
				})
				note(c, s.turns[len(s.turns)-1].Question)
				ui.Text(c, answer.Summary).Selectable().FontSize(14).TextColor(ink(t))
				if answer.Trend != "" {
					ui.Text(c, answer.Trend).Selectable().FontSize(13)
				}
			})
		}
		a.planView(c, g, answer)
		a.advisorTrendView(c, g)
		for i := len(s.turns) - 2; i >= 0; i-- {
			turn := s.turns[i]
			panel(c, nt("之前的提问"), func() { note(c, turn.Question); ui.Text(c, turn.Answer.Summary).Selectable().FontSize(13) })
		}
	})
	if busy {
		note(c, nt("正在请求模型，可随时停止…"))
	} else if a.cfg.Advisor.Provider == "" {
		inline(c, func() {
			note(c, nt("当前只用本地规则。连接模型后可解读并追问。"))
			ui.Spacer(c)
			ui.PrimaryButton(c, nt("连接模型")).OnClick(a.editAdvisor)
		})
	} else {
		note(c, nt("按需发送摘要和对话。AI 仅供参考，不能选中文件或执行清理。"))
		inline(c, func() {
			submitted := ui.TextInput(c, &s.question).Grow(1).MinWidth(0).MaxLength(600).Placeholder(nt("输入问题，留空获取综合建议")).Submitted()
			label := nt("开始分析")
			if len(s.turns) > 0 {
				label = nt("继续追问")
			}
			if len(s.turns) == 0 && (s.question != "" || a.notice != "") {
				ui.Button(c, nt("清空对话")).OnClick(a.clearConversation)
			}
			ui.PrimaryButton(c, label).Disabled(e != nil || excluded).OnClick(a.askAdvisor)
			if submitted && e == nil && !excluded {
				a.askAdvisor()
			}
		})
	}
}
func (a *nativeDashboard) planView(c *ui.Context, g advisorGoal, answer advisorAnswer) {
	t := c.Theme()
	plan := planFor(a.advisor.facts, g, answer)
	panel(c, "", func() {
		inline(c, func() {
			glyph(c, "radar", 17, accentBlue(t))
			ui.Text(c, nt("优先核对")).Bold().FontSize(14)
			ui.Text(c, nativeSize(plan.total)).FontSize(18).Bold().TextColor(accentBlue(t))
			ui.Spacer(c)
			if g.Bytes > plan.total {
				chip(c, nt("还差 ")+nativeSize(g.Bytes-plan.total), t.Warning)
			} else if g.Bytes > 0 {
				chip(c, nt("候选量覆盖目标"), teal(t))
			}
		})
		note(c, nt("按分类统计候选量，实际释放取决于勾选和回收站状态。受保护项不参与。"))
		var reviewBytes, keepBytes int64
		for _, cat := range a.advisor.facts.Categories {
			if !cat.Info && g.allows(cat.Key) {
				reviewBytes += cat.ReviewBytes
				keepBytes += cat.KeepBytes
			}
		}
		if !g.IncludeReview && reviewBytes > 0 && (g.Bytes > plan.total || len(plan.steps) == 0) {
			note(c, fmt.Sprintf(nt("另有 %s 需人工确认，当前未计入。"), nativeSize(reviewBytes)))
		} else if len(plan.steps) == 0 && keepBytes > 0 {
			note(c, fmt.Sprintf(nt("建议保留 %s，没有可核对的候选。"), nativeSize(keepBytes)))
		} else if len(plan.steps) == 0 {
			note(c, nt("没有符合条件的候选。可调整分类或核对范围。"))
		}
		for _, step := range plan.steps {
			var cat CheckupCategory
			for _, v := range a.report.Categories {
				if v.Key == step.key {
					cat = v
					break
				}
			}
			if cat.Key == "" {
				continue
			}
			divider(c)
			inline(c, func() {
				style := visualKeys[step.key]
				tileIcon(c, style.icon, style.color)
				ui.Text(c, nt(cat.Title)).Grow(1).MinWidth(0).MaxLines(1).Ellipsis("…").FontSize(13).FontWeight(600)
				color := teal(t)
				if step.grade == 1 {
					color = t.Warning
				}
				chip(c, nt(nativeLabels[step.grade]), color)
				ui.Text(c, nativeSize(step.bytes)).FontSize(13).Bold()
				ui.Button(c, nt("查看明细")).Disabled(a.cancel != nil).OnClick(func() {
					a.leaveAdvisor()
					a.resetFilter()
					a.category = step.key
					a.grade = step.grade
				})
			})
			for _, why := range answer.Priorities {
				if why.Category == step.key {
					ui.Text(c, why.Why+" "+why.Check).FontSize(13).Selectable().TextColor(hint(t))
					break
				}
			}
		}
	})
}

func (a *nativeDashboard) advisorTrendView(c *ui.Context, g advisorGoal) {
	f := a.advisor.facts.filtered(g)
	panel(c, nt("容量变化"), func() {
		inline(c, func() {
			note(c, time.UnixMilli(a.report.ScannedAt).Format("2006-01-02 15:04"))
			ui.Spacer(c)
			ui.Text(c, nt("主磁盘可用")+"  "+nativeSize(f.Free)).Bold().FontSize(13)
		})
		var growth int64
		var title string
		for _, cat := range a.report.Categories {
			if delta := f.Change[cat.Key]; delta > growth {
				growth, title = delta, nt(cat.Title)
			}
		}
		if growth == 0 && len(f.Change) > 0 {
			note(c, nt("可比较的分类中没有增长项。"))
		}
		if growth > 0 {
			ui.Textf(c, nt("相比上次体检，增长最多的是%s，增加 %s"), title, nativeSize(growth)).FontSize(13).TextColor(accentBlue(c.Theme()))
		}
		if f.HistoryUnavailable {
			note(c, nt("历史记录读取失败，仅使用本次体检。"))
			return
		}
		if len(f.Trend) == 0 {
			note(c, nt("暂无历史对照。可在「记录与快照」查看容量记录。"))
			return
		}
		trend := trendFor(f)
		if trend.elapsed == 0 {
			ui.Textf(c, nt("与一小时内的记录相比，可用空间%s"), changeText(trend.delta)).FontSize(13)
		} else {
			ui.Textf(c, nt("与约 %d 小时前相比，可用空间%s"), trend.elapsed, changeText(trend.delta)).FontSize(13)
		}
		if trend.largestLoss > 0 {
			color := hint(c.Theme())
			inline(c, func() {
				if trend.largestLoss >= 5<<30 {
					color = c.Theme().Warning
					chip(c, nt("明显下降 · 建议核对快照"), color)
				}
				ui.Text(c, nt("相邻记录最大降幅 ")+nativeSize(trend.largestLoss)).FontSize(12).TextColor(color)
			})
		}
		note(c, nt("容量记录不能定位增长来源。要查具体目录，请比较两份目录快照。"))
	})
}
