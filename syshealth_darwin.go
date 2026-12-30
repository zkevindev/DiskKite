//go:build darwin

package main

import (
	"bytes"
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

func diskutilJSON(ctx context.Context, target string) []byte {
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	plistRaw, err := exec.CommandContext(ctx, "/usr/sbin/diskutil", "info", "-plist", target).Output()
	if err != nil || len(plistRaw) == 0 {
		return nil
	}
	cmd := exec.CommandContext(ctx, "/usr/bin/plutil", "-convert", "json", "-o", "-", "-")
	cmd.Stdin = bytes.NewReader(plistRaw)
	jsonRaw, err := cmd.Output()
	if err != nil {
		return nil
	}
	return jsonRaw
}

type darwinDiskUtilInfo struct {
	DeviceIdentifier   string           `json:"DeviceIdentifier"`
	ParentWholeDisk    string           `json:"ParentWholeDisk"`
	MediaName          string           `json:"MediaName"`
	BusProtocol        string           `json:"BusProtocol"`
	SolidState         bool             `json:"SolidState"`
	SMARTStatus        string           `json:"SMARTStatus"`
	APFSPhysicalStores []map[string]any `json:"APFSPhysicalStores"`
	SMARTKeys          map[string]any   `json:"SMARTDeviceSpecificKeysMayVaryNotGuaranteed"`
}

func smartInt(m map[string]any, key string) (int64, bool) {
	v, ok := m[key]
	if !ok || v == nil {
		return 0, false
	}
	switch n := v.(type) {
	case float64:
		return int64(n), true
	case int64:
		return n, true
	case int:
		return int64(n), true
	}
	return 0, false
}

func parentWholeDiskID(storeID string) string {
	storeID = strings.TrimSpace(storeID)
	if !strings.HasPrefix(storeID, "disk") {
		return ""
	}
	rest := storeID[len("disk"):]
	if idx := strings.IndexByte(rest, 's'); idx > 0 {
		return "disk" + rest[:idx]
	}
	return storeID
}

func parseDarwinDiskUtilJSON(rootRaw, physRaw []byte) DiskHealth {
	h := DiskHealth{WearPercent: -1}
	var root, phys darwinDiskUtilInfo
	hasRoot := len(rootRaw) > 0 && json.Unmarshal(rootRaw, &root) == nil
	hasPhys := len(physRaw) > 0 && json.Unmarshal(physRaw, &phys) == nil
	if !hasRoot && !hasPhys {
		return h
	}
	pickStr := func(a, b string) string {
		if strings.TrimSpace(a) != "" {
			return strings.TrimSpace(a)
		}
		return strings.TrimSpace(b)
	}
	h.Device = pickStr(phys.DeviceIdentifier, root.ParentWholeDisk)
	if h.Device == "" {
		h.Device = root.DeviceIdentifier
	}
	h.Model = pickStr(phys.MediaName, root.MediaName)
	h.Protocol = pickStr(phys.BusProtocol, root.BusProtocol)
	h.SolidState = phys.SolidState || root.SolidState
	h.SmartStatus = pickStr(phys.SMARTStatus, root.SMARTStatus)

	smart := phys.SMARTKeys
	if len(smart) == 0 {
		smart = root.SMARTKeys
	}
	if len(smart) > 0 {
		if v, ok := smartInt(smart, "PERCENTAGE_USED"); ok && v >= 0 && v <= 100 {
			h.WearPercent = int(v)
		}
		if v, ok := smartInt(smart, "AVAILABLE_SPARE"); ok && v > 0 && v <= 100 {
			h.AvailableSpare = int(v)
		}
		if v, ok := smartInt(smart, "DATA_UNITS_WRITTEN_0"); ok && v > 0 {
			// NVMe SMART reports data units in units of 1000 * 512 bytes (512,000 bytes).
			tb := float64(v) * 512000 / 1e12
			h.DataWrittenTB = math.Round(tb*100) / 100
		}
		if v, ok := smartInt(smart, "DATA_UNITS_READ_0"); ok && v > 0 {
			tb := float64(v) * 512000 / 1e12
			h.DataReadTB = math.Round(tb*100) / 100
		}
		if v, ok := smartInt(smart, "POWER_ON_HOURS_0"); ok && v > 0 {
			h.PowerOnHours = v
		}
		if v, ok := smartInt(smart, "TEMPERATURE"); ok && v > 0 {
			if v > 200 {
				h.TemperatureC = int(v - 273)
			} else if v <= 150 {
				h.TemperatureC = int(v)
			}
		}
		if v, ok := smartInt(smart, "MEDIA_ERRORS_0"); ok && v >= 0 {
			h.MediaErrors = v
		}
	}
	if h.Model != "" || h.SmartStatus != "" || h.WearPercent >= 0 {
		h.Available = true
		h.Source = "diskutil"
	}
	return h
}

func parseDarwinDiskHealth(ctx context.Context) DiskHealth {
	rootRaw := diskutilJSON(ctx, "/")
	if len(rootRaw) == 0 {
		return DiskHealth{WearPercent: -1}
	}
	var root darwinDiskUtilInfo
	var physRaw []byte
	if json.Unmarshal(rootRaw, &root) == nil {
		var physID string
		for _, store := range root.APFSPhysicalStores {
			if s, ok := store["APFSPhysicalStore"].(string); ok && s != "" {
				physID = parentWholeDiskID(s)
				break
			}
		}
		if physID == "" && root.ParentWholeDisk != "" {
			physID = root.ParentWholeDisk
		}
		if physID != "" {
			physRaw = diskutilJSON(ctx, physID)
		}
	}
	return parseDarwinDiskUtilJSON(rootRaw, physRaw)
}

func inspectLaunchAgentTarget(ctx context.Context, home string, info *LaunchAgentInfo, checkSig bool) {
	prog := strings.TrimSpace(info.Program)
	if prog == "" {
		return
	}
	if strings.HasPrefix(prog, "~/") && home != "" {
		prog = filepath.Join(home, prog[2:])
	}
	if !filepath.IsAbs(prog) {
		return
	}
	clean := filepath.Clean(prog)
	if strings.Contains(clean, "/.Trash/") || strings.HasSuffix(clean, "/.Trash") {
		info.AppInTrash = true
		info.StatusNote = "应用已移至废纸篓，疑似残留启动项"
		return
	}
	if _, err := os.Lstat(clean); err != nil {
		if os.IsNotExist(err) {
			info.TargetMissing = true
			info.StatusNote = "目标程序已缺失，疑似卸载残留"
		}
		return
	}
	if !checkSig {
		return
	}
	for _, sysPrefix := range []string{"/bin/", "/usr/bin/", "/sbin/", "/usr/sbin/", "/System/"} {
		if strings.HasPrefix(clean, sysPrefix) {
			return
		}
	}
	target := clean
	if idx := strings.Index(clean, ".app/Contents/"); idx > 0 {
		target = clean[:idx+len(".app")]
	}
	sigCtx, cancel := context.WithTimeout(ctx, 900*time.Millisecond)
	defer cancel()
	team, _, adhoc := versionIdentity(sigCtx, target)
	switch {
	case team != "":
		info.Signature = "signed"
		info.TeamID = team
	case adhoc:
		info.Signature = "adhoc"
	default:
		info.Signature = "unsigned"
	}
}

func scanUserLaunchAgents(ctx context.Context, home string) []LaunchAgentInfo {
	dir := filepath.Join(home, "Library", "LaunchAgents")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return []LaunchAgentInfo{}
	}
	out := make([]LaunchAgentInfo, 0, len(entries))
	sigBudget := 25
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
		inspectLaunchAgentTarget(ctx, home, &info, sigBudget > 0)
		if info.Signature != "" {
			sigBudget--
		}
		out = append(out, info)
	}
	sort.SliceStable(out, func(i, j int) bool {
		aWarn := out[i].TargetMissing || out[i].AppInTrash
		bWarn := out[j].TargetMissing || out[j].AppInTrash
		if aWarn != bWarn {
			return aWarn
		}
		return out[i].Label < out[j].Label
	})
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
		Disk:         parseDarwinDiskHealth(ctx),
		Battery:      parseDarwinBattery(ctx),
		LaunchAgents: scanUserLaunchAgents(ctx, home),
		Maintenance:  defaultMaintenanceItems(),
	}, ctx.Err()
}
