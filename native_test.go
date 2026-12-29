package main

import (
	"github.com/egoist/mygo/ui"
	"testing"
)

func TestNativeGradesAndDetails(t *testing.T) {
	for _, width := range []int{840, 1060} {
		d := nativeDashboard{limit: 60}
		totals := GradeTotals{RecommendedBytes: 8 << 20, ReviewBytes: 4 << 20, KeepBytes: 12 << 20}
		d.report = CheckupReport{GradeTotals: totals, ScannedAt: 1, Categories: []CheckupCategory{{GradeTotals: totals, Key: "idecaches", Title: "IDE 与测试工具缓存"}}}
		d.details.ide.Items = []IDECacheItem{{Name: "Cursor", Level: recommended, Bytes: 8 << 20}, {Name: "Gradle", Path: "/test/distribution", Level: review, Bytes: 4 << 20}, {Name: "Playwright", Level: keep, Bytes: 12 << 20}}
		win := ui.NewTester(d.view, width, 580)
		click := func(s string) {
			t.Helper()
			if err := win.Click(s); err != nil {
				t.Fatal(err, win.Texts())
			}
			win.Frame()
		}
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
		click("外观 · 跟随系统")
		if d.theme != 1 {
			t.Fatal(d.theme)
		}
	}
}
