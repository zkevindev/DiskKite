//go:build darwin

package main

import (
	"context"
	"encoding/json"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"
)

var (
	battPctRe   = regexp.MustCompile(`(\d+)%`)
	vmPageRe    = regexp.MustCompile(`page size of (\d+) bytes`)
	vmStatValRe = regexp.MustCompile(`^([^:]+):\s+(\d+)\.`)
)

func cmdLine(ctx context.Context, name string, args ...string) string {
	raw, err := exec.CommandContext(ctx, name, args...).Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(raw))
}

func parseDarwinLoadAvg(raw string) (float64, float64, float64) {
	raw = strings.Trim(raw, "{} ")
	fields := strings.Fields(raw)
	if len(fields) < 3 {
		return 0, 0, 0
	}
	l1, _ := strconv.ParseFloat(fields[0], 64)
	l5, _ := strconv.ParseFloat(fields[1], 64)
	l15, _ := strconv.ParseFloat(fields[2], 64)
	return l1, l5, l15
}

func parseDarwinUptime(raw string) int64 {
	// { sec = 1797900000, usec = 0 } ...
	idx := strings.Index(raw, "sec = ")
	if idx < 0 {
		return 0
	}
	rest := raw[idx+len("sec = "):]
	comma := strings.IndexAny(rest, ", }")
	if comma > 0 {
		rest = rest[:comma]
	}
	bootSec, err := strconv.ParseInt(strings.TrimSpace(rest), 10, 64)
	if err != nil || bootSec <= 0 {
		return 0
	}
	diff := time.Now().Unix() - bootSec
	if diff < 0 {
		return 0
	}
	return diff
}

func parseDarwinMemory(total uint64, vmRaw string) SystemMemory {
	mem := SystemMemory{TotalBytes: total, Pressure: "normal"}
	pageSize := uint64(4096)
	if m := vmPageRe.FindStringSubmatch(vmRaw); len(m) == 2 {
		if ps, err := strconv.ParseUint(m[1], 10, 64); err == nil && ps > 0 {
			pageSize = ps
		}
	}
	vals := map[string]uint64{}
	for line := range strings.SplitSeq(vmRaw, "\n") {
		if m := vmStatValRe.FindStringSubmatch(strings.TrimSpace(line)); len(m) == 3 {
			if n, err := strconv.ParseUint(m[2], 10, 64); err == nil {
				vals[m[1]] = n
			}
		}
	}
	active := vals["Pages active"] * pageSize
	wired := vals["Pages wired down"] * pageSize
	compressed := vals["Pages occupied by compressor"] * pageSize
	used := active + wired + compressed
	if total > 0 && used > total {
		used = total
	}
	mem.UsedBytes = used
	mem.CompressedBytes = compressed
	if total > used {
		mem.AvailableBytes = total - used
	}
	if total > 0 {
		mem.UsedPct = float64(used) * 100 / float64(total)
		switch {
		case mem.UsedPct >= 88:
			mem.Pressure = "high"
		case mem.UsedPct >= 75:
			mem.Pressure = "elevated"
		}
	}
	return mem
}

func parseDarwinBattery(ctx context.Context) SystemBattery {
	raw := cmdLine(ctx, "/usr/bin/pmset", "-g", "batt")
	if raw == "" || !strings.Contains(raw, "InternalBattery") {
		return SystemBattery{}
	}
	batt := SystemBattery{Present: true, State: "unknown"}
	for line := range strings.SplitSeq(raw, "\n") {
		if !strings.Contains(line, "InternalBattery") {
			continue
		}
		if m := battPctRe.FindStringSubmatch(line); len(m) == 2 {
			batt.Percent, _ = strconv.Atoi(m[1])
		}
		lower := strings.ToLower(line)
		switch {
		case strings.Contains(lower, "discharging"):
			batt.State = "discharging"
		case strings.Contains(lower, "charging"):
			batt.State = "charging"
		case strings.Contains(lower, "charged"):
			batt.State = "charged"
		case strings.Contains(lower, "finishing charge"):
			batt.State = "charging"
		}
		break
	}
	ioregRaw := cmdLine(ctx, "/usr/sbin/ioreg", "-r", "-c", "AppleSmartBattery", "-d", "1")
	if ioregRaw != "" {
		var nominalMax, rawMax, designMax, legacyMax int
		for line := range strings.SplitSeq(ioregRaw, "\n") {
			trim := strings.TrimSpace(line)
			switch {
			case strings.HasPrefix(trim, `"CycleCount" = `):
				batt.Cycles, _ = strconv.Atoi(strings.TrimPrefix(trim, `"CycleCount" = `))
			case strings.HasPrefix(trim, `"NominalChargeCapacity" = `):
				nominalMax, _ = strconv.Atoi(strings.TrimPrefix(trim, `"NominalChargeCapacity" = `))
			case strings.HasPrefix(trim, `"AppleRawMaxCapacity" = `):
				rawMax, _ = strconv.Atoi(strings.TrimPrefix(trim, `"AppleRawMaxCapacity" = `))
			case strings.HasPrefix(trim, `"DesignCapacity" = `):
				designMax, _ = strconv.Atoi(strings.TrimPrefix(trim, `"DesignCapacity" = `))
			case strings.HasPrefix(trim, `"MaxCapacity" = `):
				legacyMax, _ = strconv.Atoi(strings.TrimPrefix(trim, `"MaxCapacity" = `))
			}
		}
		// On Apple Silicon, MaxCapacity is a normalized 0..100 charge scale, not health.
		// Prefer NominalChargeCapacity / DesignCapacity (matching macOS Maximum Capacity),
		// falling back to AppleRawMaxCapacity / DesignCapacity.
		effectiveMax := nominalMax
		if effectiveMax <= 0 {
			effectiveMax = rawMax
		}
		if effectiveMax > 0 && designMax > 0 {
			pct := int(math.Round(float64(effectiveMax) * 100 / float64(designMax)))
			if pct > 100 {
				pct = 100
			}
			if pct > 0 {
				batt.MaxCapacity = pct
			}
		} else if legacyMax > 0 && legacyMax < 100 {
			batt.MaxCapacity = legacyMax
		}
	}
	return batt
}

func scanUserLaunchAgents(ctx context.Context, home string) []LaunchAgentInfo {
	dir := filepath.Join(home, "Library", "LaunchAgents")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return []LaunchAgentInfo{}
	}
	out := make([]LaunchAgentInfo, 0, len(entries))
	for _, e := range entries {
		if ctx.Err() != nil {
			break
		}
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".plist") {
			continue
		}
		p := filepath.Join(dir, e.Name())
		raw, err := exec.CommandContext(ctx, "/usr/bin/plutil", "-convert", "json", "-o", "-", p).Output()
		if err != nil {
			out = append(out, LaunchAgentInfo{Label: strings.TrimSuffix(e.Name(), ".plist"), Path: p})
			continue
		}
		var doc map[string]any
		if json.Unmarshal(raw, &doc) != nil {
			continue
		}
		info := LaunchAgentInfo{Label: strings.TrimSuffix(e.Name(), ".plist"), Path: p}
		if s, ok := doc["Label"].(string); ok && s != "" {
			info.Label = s
		}
		if s, ok := doc["Program"].(string); ok && s != "" {
			info.Program = s
		} else if arr, ok := doc["ProgramArguments"].([]any); ok && len(arr) > 0 {
			if first, ok := arr[0].(string); ok {
				info.Program = first
			}
		}
		if b, ok := doc["RunAtLoad"].(bool); ok {
			info.RunAtLoad = b
		}
		if b, ok := doc["Disabled"].(bool); ok {
			info.Disabled = b
		}
		out = append(out, info)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Label < out[j].Label })
	return out
}

func collectSystemHealth(ctx context.Context, home string) (SystemHealthReport, error) {
	model := cmdLine(ctx, "/usr/sbin/sysctl", "-n", "machdep.cpu.brand_string")
	if model == "" {
		model = "Apple Silicon"
	}
	l1, l5, l15 := parseDarwinLoadAvg(cmdLine(ctx, "/usr/sbin/sysctl", "-n", "vm.loadavg"))
	cores := runtime.NumCPU()
	usedPct := 0.0
	if cores > 0 {
		usedPct = l1 * 100 / float64(cores)
		if usedPct > 100 {
			usedPct = 100
		}
	}
	memTotal, _ := strconv.ParseUint(cmdLine(ctx, "/usr/sbin/sysctl", "-n", "hw.memsize"), 10, 64)
	mem := parseDarwinMemory(memTotal, cmdLine(ctx, "/usr/bin/vm_stat"))
	osName := cmdLine(ctx, "/usr/bin/sw_vers", "-productName")
	osVer := cmdLine(ctx, "/usr/bin/sw_vers", "-productVersion")
	osFull := strings.TrimSpace(osName + " " + osVer)
	if osFull == "" {
		osFull = "macOS"
	}
	uptime := parseDarwinUptime(cmdLine(ctx, "/usr/sbin/sysctl", "-n", "kern.boottime"))
	return SystemHealthReport{
		ReadOnly:      true,
		Platform:      runtime.GOOS,
		OSVersion:     osFull,
		Arch:          runtime.GOARCH,
		UptimeSeconds: uptime,
		CollectedAt:   time.Now().UnixMilli(),
		CPU: SystemCPU{
			Model:   model,
			Cores:   cores,
			Load1:   l1,
			Load5:   l5,
			Load15:  l15,
			UsedPct: usedPct,
		},
		Memory:       mem,
		Battery:      parseDarwinBattery(ctx),
		LaunchAgents: scanUserLaunchAgents(ctx, home),
		Maintenance:  defaultMaintenanceItems(),
	}, ctx.Err()
}
