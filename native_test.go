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
		click("外观 · 跟随系统")
		if d.theme != 1 {
			t.Fatal(d.theme)
		}
	}
}
