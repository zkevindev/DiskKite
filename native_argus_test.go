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

func TestNativeLockInspectorView(t *testing.T) {
	a := nativeDashboard{
		disk:  testDisk(t),
		limit: 60,
		locks: lockInspectorState{
			open:   true,
			target: "/tmp/demo-cache",
			report: &FileLockReport{
				ReadOnly: true,
				Target:   "/tmp/demo-cache",
				IsDir:    true,
				Count:    1,
				Holders: []FileLockHolder{
					{PID: 4321, Process: "node", Mode: "read/write", FD: "14u", FilePath: "/tmp/demo-cache/data.db", Command: "node server.js"},
				},
			},
		},
	}
	win := ui.NewTester(a.view, 960, 620)
	for _, want := range []string{"文件占用排查", "1 条占用句柄", "node", "PID 4321", "分析空间占用", "在监听端口中查看"} {
		if !win.HasText(want) {
			t.Fatalf("missing %q in %v", want, win.Texts())
		}
	}
	if err := win.Click("在监听端口中查看"); err != nil {
		t.Fatal(err)
	}
	win.Frame()
	if a.locks.open || a.page != portPage || a.query != "4321" {
		t.Fatalf("expected jump to portPage filtered by 4321, got open=%v page=%d query=%q", a.locks.open, a.page, a.query)
	}
}

func TestNativeHistoryDropAttributionScrubbing(t *testing.T) {
	now := time.Now().Truncate(time.Minute).UnixMilli()
	p1 := SpacePoint{
		At:         now - 3*time.Hour.Milliseconds(),
		Total:      512 << 30,
		Available:  140 << 30,
		Source:     "checkup",
		Categories: map[string]int64{"xcode": 10 << 30, "docker": 5 << 30},
	}
	p2 := SpacePoint{
		At:         now - time.Hour.Milliseconds(),
		Total:      512 << 30,
		Available:  126 << 30,
		Source:     "checkup",
		Categories: map[string]int64{"xcode": 20 << 30, "docker": 9 << 30},
	}
	a := nativeDashboard{
		disk:  testDisk(t),
		limit: 60,
		page:  historyPage,
		nativeWorkspace: nativeWorkspace{
			loaded:      true,
			scanOptions: scanOptions{historyTab: 1},
			extra:       pageData{points: []SpacePoint{p1, p2}},
		},
	}
	win := ui.NewTester(a.view, 960, 620)
	for _, want := range []string{"空间变化回溯", "Xcode 衍生数据与归档", "容器与镜像", "去查看"} {
		if !win.HasText(want) {
			t.Fatalf("missing %q in %v", want, win.Texts())
		}
	}
}

func TestNativeSystemHealthSmartAndOrphanLaunchAgent(t *testing.T) {
	a := nativeDashboard{
		disk:  testDisk(t),
		limit: 60,
		page:  healthPage,
		health: SystemHealthReport{
			ReadOnly:      true,
			OSVersion:     "macOS 15.4",
			Arch:          "arm64",
			UptimeSeconds: 7200,
			CollectedAt:   time.Now().UnixMilli(),
			CPU:           SystemCPU{Model: "Apple M3", Cores: 8, UsedPct: 18},
			Memory:        SystemMemory{TotalBytes: 24 << 30, AvailableBytes: 10 << 30, UsedPct: 58},
			Volume:        Volume{Total: 512 << 30, Available: 120 << 30},
			Disk: DiskHealth{
				Available:     true,
				Model:         "APPLE SSD AP0512Z",
				Protocol:      "Apple Fabric",
				SmartStatus:   "Verified",
				WearPercent:   3,
				DataWrittenTB: 64.5,
				PowerOnHours:  1800,
				TemperatureC:  37,
			},
			LaunchAgents: []LaunchAgentInfo{
				{
					Label:         "com.oldapp.updater",
					Path:          "/Users/demo/Library/LaunchAgents/com.oldapp.updater.plist",
					TargetMissing: true,
					StatusNote:    "目标程序已缺失，疑似卸载残留",
				},
			},
		},
	}
	win := ui.NewTester(a.view, 960, 640)
	for _, want := range []string{"SSD / 磁盘健康", "APPLE SSD AP0512Z", "SMART 健康", "发现 1 项疑似残留", "目标缺失", "com.oldapp.updater"} {
		if !win.HasText(want) {
			t.Fatalf("missing %q in %v", want, win.Texts())
		}
	}
}

func TestNativeDocScreenshots(t *testing.T) {
	dir := os.Getenv("DISKKITE_DOC_SCREENSHOTS")
	if dir == "" {
		t.Skip("set DISKKITE_DOC_SCREENSHOTS to regenerate unified light-theme native screenshots")
	}
	demoVol := Volume{Total: 512 << 30, Data: 310 << 30, Available: 153 << 30}
	save := func(name string, a *nativeDashboard) {
		t.Helper()
		f, err := os.Create(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, ui.Render(a.view, 1060, 720, 1)); err != nil {
			t.Fatal(err)
		}
	}

	// 1. Listening ports (with File Lock Inspector button)
	portsDash := &nativeDashboard{disk: &Disk{}, theme: 1, limit: 60, page: portPage, ports: demoListeners()}
	portsDash.report.Volume = demoVol
	save("native-ports.png", portsDash)

	// 2. App versions (unified 1060x720 with sidebar ring)
	verReport := AppVersionReport{Scanned: 58, EligibleBytes: 810 << 20, Items: []AppVersion{
		{Name: "Studio", Version: "2.9", Path: "~/Downloads/Studio.app", Source: "download", Level: recommended, Reason: "下载目录的旧副本，已保留更新版本", Keeper: "/Applications/Studio.app", KeeperVersion: "3.1", Bytes: 580 << 20, ID: "download", Eligible: true, BundleID: "org.example.studio"},
		{Name: "Canvas Preview", Version: "1.0", Path: "~/Applications/Canvas Preview.app", Source: "installed", Level: review, Channel: "preview", Reason: "已安装正式版，请确认是否还需测试通道", Keeper: "/Applications/Canvas.app", KeeperVersion: "1.2", Bytes: 230 << 20, ID: "preview", Eligible: true},
		{Name: "Studio", Version: "3.1", Path: "/Applications/Studio.app", Source: "installed", Level: keep, Reason: "正在运行或文件被占用", Bytes: 591 << 20, Running: true, ID: "invalid"},
		{Name: "Terminal", Version: "5.0", Path: "~/Library/Application Support/Terminal/updates/Terminal.app", Source: "update", Level: keep, Reason: "待更新版本，比已安装版本新", Bytes: 122 << 20, KeeperVersion: "4.9"},
	}}
	verDash := &nativeDashboard{
		disk: &Disk{}, theme: 1, limit: 60, page: versionPage,
		entries: versionRows(verReport),
		nativeWorkspace: nativeWorkspace{
			loaded: true,
			extra:  pageData{versions: verReport},
		},
	}
	verDash.report.Volume = demoVol
	save("app-versions.png", verDash)

	// 3. Space Map review (replaces dark classic map-review.png)
	mapEntries := []nativeRow{
		{title: "播放器", path: "/Users/demo/Library/Logs/Player", size: 7470 << 10, folder: true, id: "player", candidate: 4200 << 10, detail: "最近修改 · 2026-04-02 15:04  ·  可清理 1 个 · 4.1 MiB"},
		{title: "图像处理", path: "/Users/demo/Library/Logs/Image", size: 3600 << 10, folder: true, id: "image", candidate: 2450 << 10, detail: "最近修改 · 2026-04-01 11:20  ·  可清理 1 个 · 2.4 MiB"},
		{title: "开发工具", path: "/Users/demo/Library/Logs/DevTools", size: 2450 << 10, folder: true, detail: "最近修改 · 2026-04-05 09:10"},
		{title: "项目归档", path: "/Users/demo/Library/Logs/Archive", size: 1920 << 10, folder: true, detail: "最近修改 · 2026-03-28 18:45"},
		{title: "设计文档", path: "/Users/demo/Library/Logs/Design", size: 1410 << 10, folder: true, detail: "最近修改 · 2026-03-25 14:12"},
		{title: "录音", path: "/Users/demo/Library/Logs/Audio", size: 1120 << 10, folder: true, detail: "最近修改 · 2026-03-20 20:03"},
	}
	mapDash := &nativeDashboard{
		disk: &Disk{}, theme: 1, limit: 60, page: spacePage,
		entries:  mapEntries,
		selected: map[string]bool{"player": true},
		nativeWorkspace: nativeWorkspace{
			loaded:      true,
			spaceMap:    true,
			largeType:   -1,
			scanOptions: scanOptions{source: sourceChoice{mode: locationMode, name: "用户日志", path: "/Users/demo/Library/Logs"}},
			extra: pageData{
				analysis: Breakdown{
					Bytes: 17970 << 10,
					FileTypes: []FileType{
						{Kind: "logs", Bytes: 7600 << 10, Count: 3},
						{Kind: "images", Bytes: 4340 << 10, Count: 3},
						{Kind: "archives", Bytes: 4130 << 10, Count: 2},
						{Kind: "code", Bytes: 1900 << 10, Count: 18},
					},
				},
			},
		},
	}
	mapDash.report.Volume = demoVol
	save("map-review.png", mapDash)

	// 4. File types review (replaces dark classic file-types.png)
	mapDash.spaceMap = false
	mapDash.fileTypes = true
	save("file-types.png", mapDash)

	// 5. Large files review (replaces dark classic large-review.png)
	largeDisk := &Disk{}
	largeDisk.largeChoice.path = "/Users/demo/Downloads"
	largeEntries := []nativeRow{
		{id: "l1", title: "海岛日落.mov", path: "/Users/demo/Downloads/旅行视频/海岛日落.mov", size: 350 << 20, detail: "最近修改 · 2026-03-12 15:35"},
		{id: "l2", title: "设计源文件.zip", path: "/Users/demo/Downloads/归档/设计源文件.zip", size: 240 << 20, detail: "最近修改 · 2026-03-01 15:24"},
		{id: "l3", title: "城市夜景.tiff", path: "/Users/demo/Downloads/摄影/城市夜景.tiff", size: 180 << 20, detail: "最近修改 · 2026-02-19 15:18"},
		{title: "模型权重.gguf", path: "/Users/demo/Downloads/models/模型权重.gguf", size: 1420 << 20, detail: "最近修改 · 2026-04-01 09:40 · 只读"},
	}
	largeDash := &nativeDashboard{
		disk: largeDisk, theme: 1, limit: 60, page: largePage,
		entries:  largeEntries,
		selected: map[string]bool{"l1": true, "l2": true},
		nativeWorkspace: nativeWorkspace{
			loaded:      true,
			scanOptions: scanOptions{largeMin: 100},
		},
	}
	largeDash.report.Volume = demoVol
	save("large-review.png", largeDash)

	// 6. Recovery batch review with conflict warning (replaces dark classic recovery-review.png)
	recEntries := []nativeRow{
		{id: "r1", title: "海岛日落.mov", path: "/Users/demo/Downloads/旅行视频/海岛日落.mov", size: 350 << 20, match: "batch-01", detail: "移入时间 · 2026-04-08 15:23"},
		{id: "r2", title: "设计源文件.zip", path: "/Users/demo/Downloads/归档/设计源文件.zip", size: 240 << 20, match: "batch-01", detail: "移入时间 · 2026-04-08 15:23"},
		{id: "r3", title: "城市夜景.tiff", path: "/Users/demo/Downloads/摄影/城市夜景.tiff", size: 180 << 20, match: "batch-01", detail: "移入时间 · 2026-04-08 15:23"},
	}
	recDash := &nativeDashboard{
		disk: &Disk{}, theme: 1, limit: 60, page: recoveryPage,
		entries:  recEntries,
		selected: map[string]bool{"r1": true, "r3": true},
		nativeWorkspace: nativeWorkspace{
			loaded:    true,
			conflicts: map[string]string{"r2": "目标位置已有同名文件，恢复时将跳过"},
		},
	}
	recDash.report.Volume = demoVol
	save("recovery-review.png", recDash)

	// 7. File Lock Inspector (new feature)
	lockDash := &nativeDashboard{
		disk: &Disk{}, theme: 1, limit: 60, page: portPage,
		locks: lockInspectorState{
			open:   true,
			target: "/Users/demo/Library/Caches/ExampleApp",
			report: &FileLockReport{
				ReadOnly: true,
				Target:   "/Users/demo/Library/Caches/ExampleApp",
				IsDir:    true,
				Count:    2,
				Holders: []FileLockHolder{
					{PID: 4321, Process: "node", Mode: "read/write", FD: "14u", FilePath: "/Users/demo/Library/Caches/ExampleApp/cache.sqlite", Command: "node dev-server.mjs --port 3000"},
					{PID: 5102, Process: "ExampleHelper", Mode: "read", FD: "22r", FilePath: "/Users/demo/Library/Caches/ExampleApp/index.db", Command: "ExampleHelper --background"},
				},
			},
		},
	}
	lockDash.report.Volume = demoVol
	save("native-locks.png", lockDash)

	// 8. Capacity History drop attribution (new feature)
	baseTime := time.Date(2026, 4, 10, 9, 0, 0, 0, time.Local).UnixMilli()
	hr := time.Hour.Milliseconds()
	pts := []SpacePoint{
		{At: baseTime - 30*hr, Total: 512 << 30, Available: 174 << 30, Source: "checkup", Categories: map[string]int64{"xcode": 10 << 30, "docker": 6 << 30, "aimodels": 18 << 30}},
		{At: baseTime - 24*hr, Total: 512 << 30, Available: (174 << 30) - (400 << 20), Source: "checkup", Categories: map[string]int64{"xcode": 10 << 30, "docker": 6 << 30, "aimodels": 18 << 30}},
		{At: baseTime - 18*hr, Total: 512 << 30, Available: 174 << 30, Source: "checkup", Categories: map[string]int64{"xcode": 10 << 30, "docker": 6 << 30, "aimodels": 18 << 30}},
		{At: baseTime - 12*hr, Total: 512 << 30, Available: 170 << 30, Source: "checkup", Categories: map[string]int64{"xcode": 13 << 30, "docker": 7 << 30, "aimodels": 18 << 30}},
		{At: baseTime - 6*hr, Total: 512 << 30, Available: 168 << 30, Source: "checkup", Categories: map[string]int64{"xcode": 13 << 30, "docker": 8 << 30, "aimodels": 18 << 30}},
		{At: baseTime, Total: 512 << 30, Available: 153 << 30, Source: "checkup", Categories: map[string]int64{"xcode": 23 << 30, "docker": 12 << 30, "aimodels": 19 << 30}},
	}
	histDash := &nativeDashboard{
		disk: &Disk{}, theme: 1, limit: 60, page: historyPage,
		nativeWorkspace: nativeWorkspace{
			loaded:        true,
			cfg:           defaultSettings(),
			scanOptions:   scanOptions{historyTab: 1},
			historyPickAt: baseTime,
			extra:         pageData{points: pts},
		},
	}
	histDash.report.Volume = demoVol
	save("native-history.png", histDash)

	// 9. System Status with SSD SMART & Orphan LaunchAgent (new feature)
	healthDash := &nativeDashboard{
		disk: &Disk{}, theme: 1, limit: 60, page: healthPage,
		health: SystemHealthReport{
			ReadOnly:      true,
			OSVersion:     "macOS 15.5",
			Arch:          "arm64",
			UptimeSeconds: 618420,
			CollectedAt:   baseTime,
			CPU:           SystemCPU{Model: "Apple M3", Cores: 8, UsedPct: 24.5},
			Memory:        SystemMemory{TotalBytes: 24 << 30, AvailableBytes: 9 << 30, UsedPct: 62.5},
			Volume:        demoVol,
			Battery:       SystemBattery{Present: true, Percent: 92, Cycles: 118},
			Disk: DiskHealth{
				Available:     true,
				Model:         "APPLE SSD AP0512Z",
				Protocol:      "Apple Fabric",
				SmartStatus:   "Verified",
				WearPercent:   2,
				DataWrittenTB: 72.6,
				DataReadTB:    156.8,
				PowerOnHours:  2348,
				TemperatureC:  36,
			},
			LaunchAgents: []LaunchAgentInfo{
				{Label: "com.oldapp.updater", Path: "/Users/demo/Library/LaunchAgents/com.oldapp.updater.plist", TargetMissing: true, StatusNote: "目标程序已缺失，疑似卸载残留"},
				{Label: "io.github.zkevindev.diskkite.guard", Path: "/Users/demo/Library/LaunchAgents/io.github.zkevindev.diskkite.guard.plist", RunAtLoad: true},
				{Label: "com.example.sync", Path: "/Users/demo/Library/LaunchAgents/com.example.sync.plist", Disabled: true},
			},
		},
	}
	healthDash.report.Volume = demoVol
	save("native-health.png", healthDash)
}
