//go:build !classic

package main

import (
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func advisorFixture(t *testing.T) *nativeDashboard {
	t.Helper()
	a := &nativeDashboard{disk: testDisk(t), limit: 60, grade: 3, loaded: true, selected: map[string]bool{"sentinel-ticket": true}}
	a.syncConfig(defaultSettings())
	a.theme = 1
	stamp := time.Date(2026, 12, 29, 10, 30, 0, 0, time.Local).UnixMilli()
	a.report = CheckupReport{ScannedAt: stamp, ReadOnly: true, Volume: Volume{Total: 512 << 30, Data: 340 << 30, Available: 128 << 30}, ActionableBytes: 10 << 30,
		GradeTotals: GradeTotals{RecommendedBytes: 4 << 30, ReviewBytes: 6 << 30, KeepBytes: 8 << 30},
		Categories: []CheckupCategory{
			{Key: "appcaches", Title: "浏览器、通讯与云盘缓存", Subtitle: "sentinel-path", Count: 5, TotalBytes: 5 << 30, ActionableBytes: 5 << 30, GradeTotals: GradeTotals{RecommendedBytes: 3 << 30, ReviewBytes: 2 << 30}},
			{Key: "installers", Title: "遗留安装包", TotalBytes: 1 << 30, ActionableBytes: 1 << 30, GradeTotals: GradeTotals{RecommendedBytes: 1 << 30}},
			{Key: "docker", Title: "容器与镜像", TotalBytes: 4 << 30, ActionableBytes: 4 << 30, GradeTotals: GradeTotals{ReviewBytes: 4 << 30}},
			{Key: "aimodels", Title: "AI 模型与本地 Agent", TotalBytes: 8 << 30, GradeTotals: GradeTotals{KeepBytes: 8 << 30}},
		}}
	a.details.apps.Items = []AppCacheItem{{Level: recommended, Group: "browser", Bytes: 3 << 30, Action: "trash", ModifiedAt: stamp - (95 * 24 * time.Hour).Milliseconds(), Path: "/Users/sentinel-path", Name: "sentinel-name", ID: "sentinel-ticket", App: "sentinel-app", Reason: "sentinel-reason"}, {Group: "sentinel-group", Level: review, Bytes: 2 << 30}}
	return a
}

func TestAdvisorUI(t *testing.T) {
	a := advisorFixture(t)
	win := ui.NewTester(a.view, 840, 580)
	click := func(label string) {
		t.Helper()
		if e := win.Click(label); e != nil {
			t.Fatal(e, win.Texts())
		}
		win.Frame()
	}
	click("AI 深入分析")
	if len(a.selected) != 0 || !a.advisor.open || a.action() != "" || a.cancel != nil || !win.HasText("连接模型") {
		t.Fatal(win.Texts())
	}
	click("发送内容")
	click("返回")
	click("连接模型")
	click("Ollama")
	a.advisor.draft.Model = "demo"
	a.advisor.draftKey = "sentinel-secret"
	click("保存设置")
	raw, e := os.ReadFile(filepath.Join(a.disk.home, ".diskkite", settingsName))
	if e != nil || strings.Contains(string(raw), "sentinel") || !strings.Contains(string(raw), "demo") || a.advisor.secret != "sentinel-secret" || a.advisor.draftKey != "" {
		t.Fatal(e, string(raw))
	}
	a.advisor.question = "/Users/private/doc"
	a.askAdvisor()
	if a.notice == "" {
		t.Fatal("private path")
	}
	a.advisor.question = ""
	win.Frame()
	click("查看明细")
	if a.category != "appcaches" || a.grade != 0 || a.advisor.open || len(a.selected) != 0 || a.cancel != nil {
		t.Fatal(a.category, a.grade, win.Texts())
	}
	a.openAdvisor(a.category)
	a.advisor.turns = []advisorTurn{{Question: "old"}}
	a.invalidateCheckup()
	if a.advisor.open || len(a.advisor.turns) > 0 || a.advisor.secret == "" {
		t.Fatal("stale scan")
	}
}

func TestAdvisorPreview(t *testing.T) {
	dir := os.Getenv("DISKKITE_NATIVE_PREVIEWS")
	if dir == "" {
		t.Skip("preview export disabled")
	}
	a := advisorFixture(t)
	defer a.syncConfig(defaultSettings())
	save := func(name string, w, h int) {
		f, e := os.Create(filepath.Join(dir, "advisor"+name+".png"))
		if e != nil {
			t.Fatal(e)
		}
		if e = png.Encode(f, ui.Render(a.view, w, h, 1)); e != nil {
			t.Fatal(e)
		}
		if e = f.Close(); e != nil {
			t.Fatal(e)
		}
	}
	a.openAdvisor("")
	s := &a.advisor
	s.goal = "4"
	s.facts.Trend = []advisorSample{{72, 135 << 30}, {24, 134 << 30}}
	s.facts.Change = map[string]int64{"appcaches": 2 << 30}
	save("-local", 840, 580)
	a.cfg.Advisor = AdvisorConfig{"ollama", "http://127.0.0.1:11434/v1", "demo-local"}
	s.turns = []advisorTurn{{"想释放 4 GiB，同时保留开发环境，先看哪些？", advisorAnswer{Summary: "先核对浏览器缓存和遗留安装包。两类候选量合计刚好覆盖目标，无需动容器镜像或本地模型。", Priorities: []advisorPriority{{"appcaches", "浏览器缓存可以重新生成。", "先退出浏览器，保留离线资料。"}, {"installers", "核实应用已正常安装。", "保留无法重新下载的版本。"}}}}}
	s.avoidDev = true
	save("", 1060, 842)
	a.editAdvisor()
	save("-config", 840, 580)
	a.leaveAdvisor()
	s.clearTurns()
	a.cfg.Language = "en"
	a.cfg.Theme = "dark"
	a.syncConfig(a.cfg)
	save("-en", 840, 580)
}
