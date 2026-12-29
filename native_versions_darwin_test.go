//go:build !classic

package main

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestNativeAppVersions(t *testing.T) {
	a := nativeDashboard{disk: testDisk(t), page: versionPage, limit: 60, theme: 1, loaded: true}
	r := AppVersionReport{Scanned: 58, EligibleBytes: 810 << 20, Items: []AppVersion{
		{Name: "Studio", Version: "2.9", Path: "~/Downloads/Studio.app", Source: "download", Level: recommended, Reason: "下载目录的旧副本，已保留更新版本", Keeper: "/Applications/Studio.app", KeeperVersion: "3.1", Bytes: 580 << 20, ID: "download", Eligible: true, BundleID: "org.example.studio"},
		{Name: "Canvas Preview", Version: "1.0", Path: "~/Applications/Canvas Preview.app", Source: "installed", Level: review, Channel: "preview", Reason: "已安装正式版，请确认是否还需测试通道", Keeper: "/Applications/Canvas.app", KeeperVersion: "1.2", Bytes: 230 << 20, ID: "preview", Eligible: true},
		{Name: "Studio", Version: "3.1", Path: "/Applications/Studio.app", Source: "installed", Level: keep, Reason: "正在运行或文件被占用", Bytes: 591 << 20, Running: true, ID: "invalid"},
		{Name: "Terminal", Version: "5.0", Path: "~/Library/Application Support/Terminal/updates/Terminal.app", Source: "update", Level: keep, Reason: "待更新版本，比已安装版本新", Bytes: 122 << 20, KeeperVersion: "4.9"},
	}}
	a.extra.versions = r
	a.entries = versionRows(r)
	if a.entries[2].id != "" {
		t.Fatal("locked item")
	}
	if dir := os.Getenv("DISKKITE_NATIVE_PREVIEWS"); dir != "" {
		f, e := os.Create(filepath.Join(dir, "app-versions.png"))
		if e != nil {
			t.Fatal(e)
		}
		defer f.Close()
		if e := png.Encode(f, ui.Render(a.view, 1000, 670, 1)); e != nil {
			t.Fatal(e)
		}
	}
	win := ui.NewTester(a.view, 840, 580)
	click := func(label string) {
		t.Helper()
		if e := win.Click(label); e != nil {
			t.Fatal(e, win.Texts())
		}
		win.Frame()
	}
	if win.HasText("全选本页") || win.HasText("核对应用副本…") {
		t.Fatal("bulk action")
	}
	click("推荐清理")
	if len(a.filtered(a.entries)) != 1 {
		t.Fatal(win.Texts())
	}
	click("选择 " + a.entries[0].title)
	if !win.HasText("核对应用副本…") {
		t.Fatal(win.Texts())
	}
	click("建议保留")
	if len(a.selected) != 0 || len(a.filtered(a.entries)) != 2 {
		t.Fatal(win.Texts())
	}
	a.groupFilter = ""
	a.query = "org.example.studio"
	if len(a.filtered(a.entries)) != 1 {
		t.Fatal("identity search")
	}
}
