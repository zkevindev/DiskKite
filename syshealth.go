package main

import (
	"context"
	"errors"
	"os/exec"
	"runtime"
	"sync"
)

type sysHealthState struct {
	mu      sync.Mutex
	visible map[string]bool
}

type SystemCPU struct {
	Model   string  `json:"model"`
	Cores   int     `json:"cores"`
	Load1   float64 `json:"load1"`
	Load5   float64 `json:"load5"`
	Load15  float64 `json:"load15"`
	UsedPct float64 `json:"usedPct"`
}

type SystemMemory struct {
	TotalBytes      uint64  `json:"totalBytes"`
	UsedBytes       uint64  `json:"usedBytes"`
	AvailableBytes  uint64  `json:"availableBytes"`
	CompressedBytes uint64  `json:"compressedBytes,omitempty"`
	UsedPct         float64 `json:"usedPct"`
	Pressure        string  `json:"pressure"` // "normal", "elevated", "high"
}

type SystemBattery struct {
	Present     bool   `json:"present"`
	Percent     int    `json:"percent"`
	State       string `json:"state"`
	Cycles      int    `json:"cycles,omitempty"`
	MaxCapacity int    `json:"maxCapacity,omitempty"`
}

type DiskHealth struct {
	Available      bool    `json:"available"`
	Device         string  `json:"device,omitempty"`
	Model          string  `json:"model,omitempty"`
	Protocol       string  `json:"protocol,omitempty"`
	SolidState     bool    `json:"solidState,omitempty"`
	SmartStatus    string  `json:"smartStatus,omitempty"`
	WearPercent    int     `json:"wearPercent"` // 0..100, -1 if unknown
	AvailableSpare int     `json:"availableSpare,omitempty"`
	DataWrittenTB  float64 `json:"dataWrittenTB,omitempty"`
	DataReadTB     float64 `json:"dataReadTB,omitempty"`
	PowerOnHours   int64   `json:"powerOnHours,omitempty"`
	TemperatureC   int     `json:"temperatureC,omitempty"`
	MediaErrors    int64   `json:"mediaErrors,omitempty"`
	Source         string  `json:"source,omitempty"`
}

type LaunchAgentInfo struct {
	Label         string `json:"label"`
	Program       string `json:"program"`
	Path          string `json:"path"`
	RunAtLoad     bool   `json:"runAtLoad"`
	Disabled      bool   `json:"disabled"`
	TargetMissing bool   `json:"targetMissing,omitempty"`
	AppInTrash    bool   `json:"appInTrash,omitempty"`
	Signature     string `json:"signature,omitempty"` // "signed", "adhoc", "unsigned", ""
	TeamID        string `json:"teamId,omitempty"`
	StatusNote    string `json:"statusNote,omitempty"`
}

type MaintenanceItem struct {
	Key        string `json:"key"`
	Title      string `json:"title"`
	Detail     string `json:"detail"`
	Command    string `json:"command"`
	CanRun     bool   `json:"canRun"`
	NeedsAdmin bool   `json:"needsAdmin"`
}

type SystemHealthReport struct {
	ReadOnly      bool              `json:"readOnly"`
	Platform      string            `json:"platform"`
	OSVersion     string            `json:"osVersion"`
	Arch          string            `json:"arch"`
	UptimeSeconds int64             `json:"uptimeSeconds"`
	CollectedAt   int64             `json:"collectedAt"`
	CPU           SystemCPU         `json:"cpu"`
	Memory        SystemMemory      `json:"memory"`
	Volume        Volume            `json:"volume"`
	Disk          DiskHealth        `json:"disk"`
	Battery       SystemBattery     `json:"battery"`
	LaunchAgents  []LaunchAgentInfo `json:"launchAgents"`
	Maintenance   []MaintenanceItem `json:"maintenance"`
}

type MaintenanceResult struct {
	Key     string `json:"key"`
	OK      bool   `json:"ok"`
	Message string `json:"message"`
}

func defaultMaintenanceItems() []MaintenanceItem {
	if runtime.GOOS != "darwin" {
		return []MaintenanceItem{}
	}
	return []MaintenanceItem{
		{
			Key:     "quicklook",
			Title:   "刷新 Quick Look 缩略图缓存",
			Detail:  "重置访达快速预览与缩略图缓存，解决预览空白或图标错乱（用户级操作，无需管理员密码）",
			Command: "qlmanage -r && qlmanage -r cache",
			CanRun:  true,
		},
		{
			Key:        "dns",
			Title:      "刷新系统 DNS 缓存",
			Detail:     "清理本机 DNS 解析缓存，解决网络解析异常或域名切换延迟（需要终端输入管理员密码）",
			Command:    "sudo dscacheutil -flushcache && sudo killall -HUP mDNSResponder",
			CanRun:     false,
			NeedsAdmin: true,
		},
		{
			Key:        "fonts",
			Title:      "重置系统字体缓存",
			Detail:     "清理受损字体缓存并在重启后重建，修复应用字体显示异常（需要终端管理员权限）",
			Command:    "atsutil databases -removeUser && sudo atsutil databases -remove",
			CanRun:     false,
			NeedsAdmin: true,
		},
		{
			Key:        "spotlight",
			Title:      "重建主卷 Spotlight 索引",
			Detail:     "当访达搜索结果缺失或索引体积异常膨胀时，可手动触发重建（需要管理员权限）",
			Command:    "sudo mdutil -E /",
			CanRun:     false,
			NeedsAdmin: true,
		},
	}
}

func (d *Disk) SystemHealth(ctx context.Context) (SystemHealthReport, error) {
	report, err := collectSystemHealth(ctx, d.home)
	if err != nil {
		return SystemHealthReport{}, err
	}
	if vol, err := d.Volume(); err == nil {
		report.Volume = vol
	}
	d.sysHealth.mu.Lock()
	d.sysHealth.visible = map[string]bool{}
	for _, agent := range report.LaunchAgents {
		d.sysHealth.visible[agent.Path] = true
	}
	d.sysHealth.mu.Unlock()
	return report, nil
}

func (d *Disk) RunMaintenance(ctx context.Context, key string) (MaintenanceResult, error) {
	if runtime.GOOS != "darwin" {
		return MaintenanceResult{}, errors.New("系统维护动作仅在 macOS 上可用")
	}
	switch key {
	case "quicklook":
		if err := exec.CommandContext(ctx, "/usr/bin/qlmanage", "-r").Run(); err != nil {
			return MaintenanceResult{Key: key, OK: false, Message: err.Error()}, err
		}
		if err := exec.CommandContext(ctx, "/usr/bin/qlmanage", "-r", "cache").Run(); err != nil {
			return MaintenanceResult{Key: key, OK: false, Message: err.Error()}, err
		}
		return MaintenanceResult{Key: key, OK: true, Message: "已刷新 Quick Look 与缩略图缓存"}, nil
	default:
		return MaintenanceResult{}, errors.New("该项维护需要管理员权限，请复制命令后在终端手动核对执行")
	}
}
