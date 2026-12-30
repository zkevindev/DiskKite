//go:build !darwin

package main

import (
	"context"
	"os"
	"runtime"
	"strconv"
	"strings"
	"time"
)

func collectSystemHealth(ctx context.Context, _ string) (SystemHealthReport, error) {
	report := SystemHealthReport{
		ReadOnly:     true,
		Platform:     runtime.GOOS,
		OSVersion:    runtime.GOOS,
		Arch:         runtime.GOARCH,
		CollectedAt:  time.Now().UnixMilli(),
		CPU:          SystemCPU{Model: runtime.GOARCH, Cores: runtime.NumCPU()},
		Memory:       SystemMemory{Pressure: "normal"},
		Disk:         collectOtherDiskHealth(ctx),
		LaunchAgents: []LaunchAgentInfo{},
		Maintenance:  defaultMaintenanceItems(),
	}
	if runtime.GOOS == "linux" {
		if raw, err := os.ReadFile("/proc/loadavg"); err == nil {
			fields := strings.Fields(string(raw))
			if len(fields) >= 3 {
				report.CPU.Load1, _ = strconv.ParseFloat(fields[0], 64)
				report.CPU.Load5, _ = strconv.ParseFloat(fields[1], 64)
				report.CPU.Load15, _ = strconv.ParseFloat(fields[2], 64)
				if report.CPU.Cores > 0 {
					report.CPU.UsedPct = min(100, report.CPU.Load1*100/float64(report.CPU.Cores))
				}
			}
		}
		if raw, err := os.ReadFile("/proc/uptime"); err == nil {
			fields := strings.Fields(string(raw))
			if len(fields) >= 1 {
				f, _ := strconv.ParseFloat(fields[0], 64)
				report.UptimeSeconds = int64(f)
			}
		}
		if raw, err := os.ReadFile("/proc/meminfo"); err == nil {
			var totalKB, availKB uint64
			for line := range strings.SplitSeq(string(raw), "\n") {
				fields := strings.Fields(line)
				if len(fields) < 2 {
					continue
				}
				v, _ := strconv.ParseUint(fields[1], 10, 64)
				switch fields[0] {
				case "MemTotal:":
					totalKB = v
				case "MemAvailable:":
					availKB = v
				}
			}
			if totalKB > 0 {
				report.Memory.TotalBytes = totalKB * 1024
				report.Memory.AvailableBytes = availKB * 1024
				if totalKB > availKB {
					report.Memory.UsedBytes = (totalKB - availKB) * 1024
				}
				report.Memory.UsedPct = float64(report.Memory.UsedBytes) * 100 / float64(report.Memory.TotalBytes)
				switch {
				case report.Memory.UsedPct >= 88:
					report.Memory.Pressure = "high"
				case report.Memory.UsedPct >= 75:
					report.Memory.Pressure = "elevated"
				}
			}
		}
	}
	return report, ctx.Err()
}

func collectOtherDiskHealth(_ context.Context) DiskHealth {
	h := DiskHealth{WearPercent: -1}
	if runtime.GOOS != "linux" {
		return h
	}
	entries, err := os.ReadDir("/sys/block")
	if err != nil {
		return h
	}
	for _, e := range entries {
		name := e.Name()
		if strings.HasPrefix(name, "loop") || strings.HasPrefix(name, "ram") || strings.HasPrefix(name, "dm-") {
			continue
		}
		modelRaw, err := os.ReadFile("/sys/block/" + name + "/device/model")
		if err != nil {
			continue
		}
		model := strings.TrimSpace(string(modelRaw))
		if model == "" {
			continue
		}
		h.Available = true
		h.Device = name
		h.Model = model
		h.Source = "sysfs"
		if rot, err := os.ReadFile("/sys/block/" + name + "/queue/rotational"); err == nil && strings.TrimSpace(string(rot)) == "0" {
			h.SolidState = true
		}
		if strings.HasPrefix(name, "nvme") {
			h.Protocol = "NVMe"
		}
		break
	}
	return h
}
