//go:build !classic

package main

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func demoListeners() PortReport {
	var r PortReport
	add := func(name, proto, id string, pid, port, seconds int, hosts ...string) {
		start := time.Now().Truncate(time.Second).Add(-time.Duration(seconds) * time.Second).UnixMilli()
		for _, host := range hosts {
			r.Items = append(r.Items, PortRow{Process: name, Protocol: proto, Address: host, ID: id, PID: pid, Port: port, StartedAt: start, Path: "/opt/demo/bin/" + name, Protected: id == ""})
		}
	}
	add("node", "TCP", "node", 1024, 3000, 5420, "127.0.0.1", "::1")
	add("dev-server", "TCP", "dev", 2148, 5173, 2124, "127.0.0.1")
	add("postgres", "TCP", "db", 3852, 5432, 432432, "127.0.0.1")
	add("LocalDiscovery", "UDP", "", 387, 5353, 1220000, "0.0.0.0", "::")
	add("redis-server", "TCP", "redis", 6423, 6379, 551000, "127.0.0.1")
	add("LocalDevelopmentServerHelper", "TCP", "test", 12245, 8080, 16520, "0.0.0.0")
	add("preview", "UDP", "preview", 1945, 9090, 4201, "127.0.0.1")
	return r
}
func TestNativeListeners(t *testing.T) {
	a := nativeDashboard{page: portPage, limit: 60, ports: demoListeners()}
	groups := groupListeners(a.ports.Items)
	if len(groups) != 7 || len(groups[0].endpoints) != 2 || !groups[0].local || groups[3].local {
		t.Fatal(groups)
	}
	win := ui.NewTester(a.view, 840, 580)
	click := func(label string) {
		t.Helper()
		if err := win.Click(label); err != nil {
			t.Fatal(err, win.Texts())
		}
		win.Frame()
	}
	if win.HasText("结束进程…") {
		t.Fatal("unexpected direct action")
	}
	click("TCP 3000 · node · PID 1024")
	if !win.HasText("结束进程…") {
		t.Fatal(win.Texts())
	}
	click("UDP")
	if win.HasText("node") || !win.HasText("LocalDiscovery") {
		t.Fatal(win.Texts())
	}
	click("UDP 5353 · LocalDiscovery · PID 387")
	if win.HasText("结束进程…") {
		t.Fatal("protected service")
	}
}

func demoResidual() PortRow {
	return PortRow{PID: 23109, Protocol: "TCP", Address: "127.0.0.1", Port: 8765, Process: "AudioDemo", AppName: "AudioDemo", CWD: "/", Path: "/Users/demo/.Trash/AudioDemo.app/Contents/MacOS/AudioDemo", PathSource: "lsof", ID: "demo", Residual: true, InTrash: true, StartedAt: time.Now().Add(-6 * time.Hour).UnixMilli()}
}

func TestNativeResidualLabels(t *testing.T) {
	p := demoResidual()
	a := nativeDashboard{page: portPage, limit: 60, ports: PortReport{Items: []PortRow{p}}, query: "残留进程"}
	win := ui.NewTester(a.view, 840, 580)
	if err := win.Click("TCP 8765 · AudioDemo · PID 23109"); err != nil {
		t.Fatal(err)
	}
	win.Frame()
	for _, label := range []string{"残留进程", "应用已移至废纸篓", "查看关联数据", "结束进程…"} {
		if !win.HasText(label) {
			t.Fatal(label, win.Texts())
		}
	}
	if win.HasText("定位") {
		t.Fatal("root folder is not an app location")
	}
	a.ports.Items[0].InTrash = false
	a.ports.Items[0].Protected = true
	a.ports.Items[0].ProtectionReason = "映射文件与磁盘文件不一致"
	win.Frame()
	if win.HasText("结束进程…") || win.HasText("查看关联数据") || !win.HasText("映射文件与磁盘文件不一致 · 仅供查看") {
		t.Fatal(win.Texts())
	}
}

func TestNativePagePreviews(t *testing.T) {
	dir := os.Getenv("DISKKITE_NATIVE_PREVIEWS")
	if dir == "" {
		t.Skip("set DISKKITE_NATIVE_PREVIEWS to export local screenshots")
	}
	a := nativeDashboard{disk: &Disk{}, theme: 1, limit: 60, ports: demoListeners(), grade: 3}
	a.report.Volume = Volume{Total: 512 << 30, Data: 310 << 30, Available: 153 << 30}
	save := func(name string, page, w, h int) {
		a.page = page
		f, e := os.Create(filepath.Join(dir, name+".png"))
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
	save("ports", portPage, 1060, 720)
	a.ports.Items = append([]PortRow{demoResidual()}, a.ports.Items...)
	a.expanded = &groupListeners(a.ports.Items)[0].key
	save("residual-port", portPage, 840, 580)
	a.ports = demoListeners()
	a.theme = 2
	a.expanded = &groupListeners(a.ports.Items)[0].key
	save("narrow", portPage, 840, 580)
	a.theme = 1
	a.health = SystemHealthReport{OSVersion: "macOS", Arch: "arm64", CollectedAt: time.Now().UnixMilli(), UptimeSeconds: 345904, CPU: SystemCPU{Model: "Apple Silicon", Cores: 10, UsedPct: 30}, Memory: SystemMemory{UsedPct: 65, TotalBytes: 32 << 30, AvailableBytes: 11 << 30}, Battery: SystemBattery{Present: true, Percent: 81, Cycles: 85}, Volume: a.report.Volume}
	save("health", healthPage, 840, 580)
	a.roots = []string{"/Projects/Design", "/Projects/App"}
	save("roots", referencePage, 840, 580)
	save("empty", spacePage, 840, 580)
	a.disk.choice.path = "/Projects"
	a.entries = []nativeRow{{title: "Demo", size: 123 << 20, folder: true, detail: "最近修改 · 2026-04-02 15:04"}, {title: "Photo.jpg", size: 15 << 20, detail: "最近修改 · 2026-04-02 15:04"}}
	a.loaded = true
	a.source = sourceChoice{path: "/Projects", mode: chosenMode}
	a.extra.analysis = Breakdown{Items: []Directory{}, Bytes: 138 << 20, ReadOnly: true}
	a.largeType = -1
	save("files", spacePage, 840, 580)
	a.spaceMap = true
	for i, title := range []string{"Library", "Media", "node_modules", "Downloads", "Photos", "Development", "Temp", "Notes"} {
		a.entries = append(a.entries, nativeRow{title: title, size: int64(8-i) * 42 << 20, folder: true, detail: "2026-04-02 15:04"})
	}
	a.extra.analysis.Bytes = 1650 << 20
	a.extra.analysis.FileTypes = []FileType{{Kind: "video", Bytes: 740 << 20, Count: 8}, {Kind: "images", Bytes: 490 << 20, Count: 256}, {Kind: "code", Bytes: 420 << 20, Count: 84}}
	save("map", spacePage, 1060, 720)
	a.spaceMap = false
	a.fileTypes = true
	save("types", spacePage, 1060, 720)
	a.fileTypes = false
	a.source = sourceChoice{}
	a.disk.worktrees.root.path = "/Projects"
	a.entries = []nativeRow{{title: "demo · feature", size: 16 << 20, path: "/Projects/demo-feature", detail: "未发现未提交的更改", id: "demo"}, {title: "demo · main", size: 18 << 20, path: "/Projects/demo", detail: "主工作树受保护"}}
	save("trees", worktreePage, 840, 580)
	a.growth = GrowthReport{At: time.Now().Add(-time.Hour).UnixMilli(), Root: "/Projects", Before: 100 << 20, Bytes: 120 << 20, Items: []GrowthRow{{GrowthEntry: GrowthEntry{Name: "Design", Path: "/Projects/Design", Bytes: 120 << 20}, Before: 100 << 20, Delta: 20 << 20}}}
	save("growth", growthPage, 840, 580)
	a.disk.duplicateChoice.path = "/Projects"
	a.entries = []nativeRow{{title: "Demo.zip", path: "/Projects/Demo.zip", size: 50 << 20, detail: "第 1 组 · 2 份 · 保留文件"}, {title: "Demo-2.zip", path: "/Projects/Demo-2.zip", size: 50 << 20, id: "copy", keeper: "keep", detail: "第 1 组 · 2 份 · 保留 /Projects/Demo.zip"}}
	a.selected = map[string]bool{"copy": true}
	save("copies", duplicatePage, 840, 580)
	a.syncConfig(defaultSettings())
	defer a.syncConfig(defaultSettings())
	a.entries = nil
	a.selected = nil
	a.extra.presets = builtInPresets()
	save("presets", presetPage, 1060, 720)
	a.extra.sources = []Location{{Name: "Mail", Path: "/Applications/Mail.app"}, {Name: "Xcode", Path: "/Applications/Xcode.app"}}
	a.source = sourceChoice{mode: applicationMode}
	save("catalog", spacePage, 840, 580)
	a.extra.points = []SpacePoint{{At: 1, Total: 512 << 30, Available: 123 << 30}, {At: 86400001, Total: 512 << 30, Available: 140 << 30}}
	a.historyTab = 1
	save("history", historyPage, 840, 580)
	save("settings", settingsPage, 1060, 720)
	a.settingsTab = 1
	save("rules", settingsPage, 840, 580)
	a.settingsTab = 0
	cfg := defaultSettings()
	cfg.Language = "en"
	cfg.Unit = "decimal"
	a.syncConfig(cfg)
	save("settings-en", settingsPage, 840, 580)
	a.report.ScannedAt = 1
	a.report.ReviewBytes = 140 << 30
	a.report.ActionableBytes = a.report.ReviewBytes
	a.report.Categories = []CheckupCategory{{Key: "aimodels", Title: "AI 模型与本地 Agent", GradeTotals: GradeTotals{ReviewBytes: 140 << 30}, TotalBytes: 140 << 30}}
	save("home-en", checkupPage, 840, 580)
	a.entries = []nativeRow{{id: "restore", path: "/Projects/Demo.zip", title: "Demo.zip", size: 10 << 20}}
	a.selected = map[string]bool{"restore": true}
	save("bin-en", recoveryPage, 840, 580)
}
