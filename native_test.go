//go:build !classic

package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestNativeGradesAndDetails(t *testing.T) {
	for _, width := range []int{840, 1060} {
		d := nativeDashboard{limit: 60, grade: 3}
		totals := GradeTotals{RecommendedBytes: 8 << 20, ReviewBytes: 4 << 20, KeepBytes: 12 << 20}
		d.report = CheckupReport{Volume: Volume{Total: 10 << 30, Data: 6 << 30, Available: 3 << 30}, GradeTotals: totals, ScannedAt: 1, Categories: []CheckupCategory{{GradeTotals: totals, Key: "idecaches", Title: "IDE 与测试工具缓存"}}}
		d.details.ide.Items = []IDECacheItem{{Name: "Cursor", ID: "cursor-cache", Level: recommended, Bytes: 8 << 20}, {Name: "Gradle", Path: "/test/distribution", Level: review, Bytes: 4 << 20}, {Name: "Playwright", Level: keep, Bytes: 12 << 20}}
		win := ui.NewTester(d.view, width, 580)
		click := func(s string) {
			t.Helper()
			if err := win.Click(s); err != nil {
				t.Fatal(err, win.Texts())
			}
			win.Frame()
		}
		if !win.HasText("可核对释放") || !win.HasText("主磁盘可用") {
			t.Fatal(win.Texts())
		}
		click("IDE 与测试工具缓存")
		if !win.HasText("Cursor") || !win.HasText("Gradle") || win.HasText("Playwright") {
			t.Fatal(win.Texts())
		}
		click("选择 Cursor")
		if !d.selected["cursor-cache"] || !win.HasText("核对移到系统回收站…") {
			t.Fatal(d.selected, win.Texts())
		}
		click("需人工确认")
		if len(d.selected) != 0 || win.HasText("核对移到系统回收站…") {
			t.Fatal("hidden selection")
		}
		click("返回")
		click("需人工确认")
		if d.grade != 1 {
			t.Fatal(d.grade)
		}
		click("IDE 与测试工具缓存")
		if d.category != "idecaches" || !win.HasText("Gradle") || win.HasText("Cursor") {
			t.Fatal(win.Texts())
		}
		click("建议保留")
		if !win.HasText("Playwright") {
			t.Fatal(win.Texts())
		}
		click("推荐清理")
		if !win.HasText("Cursor") {
			t.Fatal(win.Texts())
		}
		click("返回")
		if d.category != "" {
			t.Fatal("back")
		}
		win.SetDark(true)
		click("外观 · 浅色")
		if d.theme != 1 {
			t.Fatal(d.theme)
		}
	}
}

func TestNativeSidebarResizeAndTheme(t *testing.T) {
	a := nativeDashboard{disk: testDisk(t), limit: 60, page: portPage}
	a.syncConfig(defaultSettings())
	defer a.syncConfig(defaultSettings())
	a.report.Volume = Volume{Total: 512 << 30, Available: 128 << 30, Data: 320 << 30}
	w := ui.NewTester(a.view, 1060, 692)
	for _, v := range []struct {
		width, height int
		label         string
	}{
		{1060, 692, "128.0"}, {840, 650, "128.0"}, {840, 649, "25%"}, {840, 610, "25%"}, {840, 580, "25%"}, {840, 552, "25%"}, {1060, 720, "128.0"},
	} {
		w.SetSize(v.width, v.height)
		w.Frame()
		ring, ok := w.Find(v.label)
		button, found := w.Find("外观 · 深色")
		if !ok || !found || ring.Y+ring.H >= button.Y || button.Y+button.H > float32(v.height) {
			t.Fatalf("%dx%d ring %v, theme %v, labels %v", v.width, v.height, ring, button, w.Texts())
		}
		if w.HasText("系统及其他") != (v.height >= 610) || v.height < 650 && !w.HasText("128.0 GiB") {
			t.Fatal(w.Texts())
		}
	}
	for _, mode := range []struct{ label, theme string }{{"深色", "dark"}, {"浅色", "light"}, {"跟随系统", "system"}} {
		if err := w.Click("外观 · " + mode.label); err != nil {
			t.Fatal(err)
		}
		w.Frame()
		cfg, err := a.disk.Settings()
		if err != nil || cfg.Theme != mode.theme || !w.HasText(mode.label) {
			t.Fatal(mode, err, cfg.Theme)
		}
	}
}

func TestNativeCacheGradesAndCosts(t *testing.T) {
	details := checkupDetails{}
	details.developer.Groups = []DeveloperGroup{
		{Name: "npm", Level: recommended, Status: readyStatus, Impact: downloadCost, Recognized: RecoveryTotals{Bytes: 120}, Eligible: map[int]*RecoveryTotals{7: {Bytes: 100, Count: 1}}},
		{Name: "pnpm", Level: review, Status: reviewStatus, Impact: downloadCost, Recognized: RecoveryTotals{Bytes: 80}, Eligible: map[int]*RecoveryTotals{7: {Bytes: 80, Count: 1}}},
	}
	for grade, total := range map[string]int64{recommended: 100, review: 80, keep: 20, "actionable": 180} {
		var size int64
		for _, r := range details.rows("safe", grade, "") {
			size += r.size
		}
		if size != total {
			t.Fatalf("grade %s = %d, want %d", grade, size, total)
		}
	}
	if rows := details.rows("safe", recommended, nt(downloadCost)); len(rows) != 1 || rows[0].title != "npm" {
		t.Fatal(rows)
	}
	details.ide.Items = []IDECacheItem{{CacheAdvice: CacheAdvice{Status: quitStatus, Impact: rebuildCost}, Level: keep, Name: "Cursor", Bytes: 35}}
	if rows := details.rows("idecaches", keep, nt("退出应用或结束任务后重新扫描")); len(rows) != 1 || rows[0].id != "" {
		t.Fatal(rows)
	}
}
