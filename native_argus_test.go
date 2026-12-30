//go:build !classic

package main

import (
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
