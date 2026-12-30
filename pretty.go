package main

import (
	"fmt"
	"io"
	"strings"
	"text/tabwriter"
	"time"
)

func formatPrettyBytes(b int64) string {
	if b < 0 {
		return "-" + formatPrettyBytes(-b)
	}
	const unit = 1024.0
	f := float64(b)
	switch {
	case f >= unit*unit*unit:
		return fmt.Sprintf("%.2f GiB", f/(unit*unit*unit))
	case f >= unit*unit:
		return fmt.Sprintf("%.1f MiB", f/(unit*unit))
	case f >= unit:
		return fmt.Sprintf("%.1f KiB", f/unit)
	default:
		return fmt.Sprintf("%d B", b)
	}
}

func formatPrettyUptime(sec int64) string {
	if sec <= 0 {
		return "-"
	}
	d := sec / 86400
	h := (sec % 86400) / 3600
	m := (sec % 3600) / 60
	if d > 0 {
		return fmt.Sprintf("%dd %dh %dm", d, h, m)
	}
	return fmt.Sprintf("%dh %dm", h, m)
}

func printPretty(w io.Writer, report any) bool {
	tw := tabwriter.NewWriter(w, 0, 2, 2, ' ', 0)
	defer tw.Flush()

	switch r := report.(type) {
	case []SpacePoint:
		fmt.Fprintf(tw, "DiskKite Capacity History (%d records)\n", len(r))
		if len(r) == 0 {
			return true
		}
		fmt.Fprintln(tw, "TIME\tFREE\tTOTAL\tDELTA\tSOURCE\tTOP GROWN")
		for i := len(r) - 1; i >= 0; i-- {
			pt := r[i]
			deltaStr := "-"
			topGrown := "-"
			if i > 0 {
				attr := CompareSpacePoints(r[i-1], pt)
				if attr.FreeDelta > 0 {
					deltaStr = "+" + formatPrettyBytes(attr.FreeDelta)
				} else if attr.FreeDelta < 0 {
					deltaStr = formatPrettyBytes(attr.FreeDelta)
				} else {
					deltaStr = "0 B"
				}
				if len(attr.TopGrown) > 0 {
					parts := make([]string, 0, min(2, len(attr.TopGrown)))
					for _, g := range attr.TopGrown[:min(2, len(attr.TopGrown))] {
						parts = append(parts, fmt.Sprintf("%s +%s", g.Label, formatPrettyBytes(g.Delta)))
					}
					topGrown = strings.Join(parts, ", ")
				}
			}
			src := pt.Source
			if src == "" {
				src = "-"
			}
			fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\n", time.UnixMilli(pt.At).Format("2006-01-02 15:04"), formatPrettyBytes(pt.Available), formatPrettyBytes(pt.Total), deltaStr, src, topGrown)
		}
		return true
	case FileLockReport:
		kind := "file"
		if r.IsDir {
			kind = "dir"
		}
		fmt.Fprintf(tw, "DiskKite File Locks (%s · %s · %d holders)\n", kind, r.Target, r.Count)
		if r.Note != "" && r.Count == 0 {
			fmt.Fprintln(tw, r.Note)
		}
		for _, w := range r.Warnings {
			fmt.Fprintf(tw, "Warning: %s\n", w)
		}
		if r.Count > 0 {
			fmt.Fprintln(tw, "PID\tPROCESS\tMODE\tFD\tFILE\tCOMMAND")
			for _, h := range r.Holders {
				cmd := h.Command
				if cmd == "" {
					cmd = h.Executable
				}
				if cmd == "" {
					cmd = "-"
				}
				runes := []rune(cmd)
				if len(runes) > 72 {
					cmd = string(runes[:71]) + "…"
				}
				fmt.Fprintf(tw, "%d\t%s\t%s\t%s\t%s\t%s\n", h.PID, h.Process, h.Mode, h.FD, h.FilePath, cmd)
			}
		}
		return true
	case AppVersionReport:
		fmt.Fprintf(tw, "Applications checked %d · Findings %d · Warnings %d\n", r.Scanned, len(r.Items), r.Warnings)
		fmt.Fprintln(tw, "GRADE\tSOURCE\tNAME\tVERSION\tSIZE\tPATH\tREASON\tKEEP")
		for _, v := range r.Items {
			fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\n", v.Level, v.Source, v.Name, v.Version, formatPrettyBytes(v.Bytes), v.Path, v.Reason, v.Keeper)
		}
		return true
	case PortReport:
		fmt.Fprintln(tw, "LOCAL ENDPOINT\tPID\tPROCESS\tSTARTED (LOCAL)\tUPTIME\tACCESS\tCONTEXT")
		now := time.Now().UnixMilli()
		for _, row := range r.Items {
			started, elapsed := row.timing(now)
			access := "Review in app"
			if row.Protected {
				access = "Read only · " + row.ProtectionReason
			}
			if row.Residual {
				access += " · residual"
			}
			if row.InTrash {
				access += " · Trash"
			}
			if row.PathSource == "lsof" {
				access += " · lsof"
			}
			ctxInfo := row.Command
			if row.CWD != "" && row.CWD != "/" {
				if ctxInfo != "" {
					ctxInfo = row.CWD + " · " + ctxInfo
				} else {
					ctxInfo = row.CWD
				}
			}
			if ctxInfo == "" {
				ctxInfo = "-"
			}
			runes := []rune(ctxInfo)
			if len(runes) > 84 {
				ctxInfo = string(runes[:83]) + "…"
			}
			fmt.Fprintf(tw, "%s\t%d\t%s\t%s\t%s\t%s\t%s\n", row.endpoint(), row.PID, row.Process, started, elapsed, access, ctxInfo)
		}
		return true
	case CheckupReport:
		fmt.Fprintf(tw, "DiskKite Space Checkup (read-only)\n")
		fmt.Fprintf(tw, "Volume Free:\t%s / %s\n", formatPrettyBytes(int64(r.Volume.Available)), formatPrettyBytes(int64(r.Volume.Total)))
		fmt.Fprintf(tw, "Reclaimable:\t%s\tHidden/Pending:\t%s\n", formatPrettyBytes(r.ActionableBytes), formatPrettyBytes(r.HiddenBytes))
		fmt.Fprintf(tw, "Recommended:\t%s\tReview:\t%s\tKeep:\t%s\n", formatPrettyBytes(r.RecommendedBytes), formatPrettyBytes(r.ReviewBytes), formatPrettyBytes(r.KeepBytes))
		if r.LedgerRuns > 0 {
			fmt.Fprintf(tw, "Lifetime Freed:\t%s (%d runs)\n", formatPrettyBytes(r.LedgerBytes), r.LedgerRuns)
		}
		fmt.Fprintln(tw)
		fmt.Fprintln(tw, "CATEGORY\tRECLAIMABLE\tTOTAL\tITEMS\tDETAIL")
		for _, c := range r.Categories {
			rec := formatPrettyBytes(c.ActionableBytes)
			if c.InfoOnly {
				rec = "(info)"
			}
			fmt.Fprintf(tw, "%s\t%s\t%s\t%d\t%s\n", c.Title, rec, formatPrettyBytes(c.TotalBytes), c.Count, c.Subtitle)
			for _, recent := range c.RecentCaches {
				fmt.Fprintf(tw, "  %s\t(excluded)\t%s\t-\tModified within 7 days\n", recent.Name, formatPrettyBytes(recent.Bytes))
			}
		}
		return true

	case SystemHealthReport:
		fmt.Fprintf(tw, "DiskKite System Status (%s / %s)\n", r.OSVersion, r.Arch)
		fmt.Fprintf(tw, "CPU:\t%s (%d cores)\tLoad: %.2f %.2f %.2f (%.0f%%)\n", r.CPU.Model, r.CPU.Cores, r.CPU.Load1, r.CPU.Load5, r.CPU.Load15, r.CPU.UsedPct)
		fmt.Fprintf(tw, "Memory:\t%s / %s (%.1f%%, %s)\n", formatPrettyBytes(int64(r.Memory.UsedBytes)), formatPrettyBytes(int64(r.Memory.TotalBytes)), r.Memory.UsedPct, r.Memory.Pressure)
		if r.Volume.Total > 0 {
			fmt.Fprintf(tw, "Disk Free:\t%s / %s\n", formatPrettyBytes(int64(r.Volume.Available)), formatPrettyBytes(int64(r.Volume.Total)))
		}
		if r.Disk.Available {
			wear := ""
			if r.Disk.WearPercent >= 0 {
				wear = fmt.Sprintf(", wear %d%%", r.Disk.WearPercent)
			}
			tbw := ""
			if r.Disk.DataWrittenTB > 0 {
				tbw = fmt.Sprintf(", %.1f TB written", r.Disk.DataWrittenTB)
			}
			temp := ""
			if r.Disk.TemperatureC > 0 {
				temp = fmt.Sprintf(", %d°C", r.Disk.TemperatureC)
			}
			fmt.Fprintf(tw, "Disk SMART:\t%s (%s%s%s%s)\n", r.Disk.Model, r.Disk.SmartStatus, wear, tbw, temp)
		}
		if r.Battery.Present {
			fmt.Fprintf(tw, "Battery:\t%d%% (%s, health %d%%, %d cycles)\n", r.Battery.Percent, r.Battery.State, r.Battery.MaxCapacity, r.Battery.Cycles)
		}
		orphans := 0
		for _, a := range r.LaunchAgents {
			if a.TargetMissing || a.AppInTrash {
				orphans++
			}
		}
		if orphans > 0 {
			fmt.Fprintf(tw, "Uptime:\t%s\tUser LaunchAgents: %d (%d missing/trash)\n", formatPrettyUptime(r.UptimeSeconds), len(r.LaunchAgents), orphans)
		} else {
			fmt.Fprintf(tw, "Uptime:\t%s\tUser LaunchAgents: %d\n", formatPrettyUptime(r.UptimeSeconds), len(r.LaunchAgents))
		}
		return true

	case ToolchainReport:
		fmt.Fprintf(tw, "DiskKite Toolchains (%d items, reclaimable %s / total %s)\n\n", len(r.Items), formatPrettyBytes(r.EligibleBytes), formatPrettyBytes(r.Bytes))
		fmt.Fprintln(tw, "MANAGER\tRUNTIME\tVERSION\tSIZE\tSTATUS\tPATH")
		for _, item := range r.Items {
			state := "protected"
			if item.Eligible {
				state = "eligible"
			}
			fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\n", item.Manager, item.Runtime, item.Version, formatPrettyBytes(item.Bytes), state, item.Path)
		}
		return true

	case DeveloperReport:
		fmt.Fprintln(tw, "TOOL\t7 DAYS\t30 DAYS\t90 DAYS\tLEVEL\tSTATUS\tIMPACT")
		for _, g := range r.Groups {
			size := func(days int) string {
				if v := g.Eligible[days]; v != nil {
					return formatPrettyBytes(v.Bytes)
				}
				return "-"
			}
			fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\t%s\n", g.Name, size(7), size(30), size(90), g.Level, g.Status, g.Impact)
		}
		return true
	case AppCacheReport:
		fmt.Fprintf(tw, "DiskKite App, Browser, Logs & iCloud Caches (%d items, reclaimable %s / total %s)\n\n", len(r.Items), formatPrettyBytes(r.EligibleBytes), formatPrettyBytes(r.Bytes))
		fmt.Fprintln(tw, "GROUP\tAPP\tNAME\tSIZE\tACTION\tPATH\tDETAIL")
		for _, item := range r.Items {
			fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\t%s\n", item.Group, item.App, item.Name, formatPrettyBytes(item.Bytes), item.Action, item.Path, cacheDetail(item.CacheAdvice, item.Reason))
		}
		return true

	case InstallerReport:
		fmt.Fprintf(tw, "DiskKite Leftover Installers (%d items, reclaimable %s / total %s)\n\n", len(r.Items), formatPrettyBytes(r.EligibleBytes), formatPrettyBytes(r.Bytes))
		fmt.Fprintln(tw, "SOURCE\tNAME\tSIZE\tSTATUS\tPATH\tDETAIL")
		for _, item := range r.Items {
			state := "protected"
			if item.Eligible {
				state = "eligible"
			}
			fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\n", item.Source, item.Name, formatPrettyBytes(item.Bytes), state, item.Path, item.Reason)
		}
		return true

	case ArchiveReport:
		fmt.Fprintf(tw, "DiskKite Unpacked Archives & VM Disks (%d items, reclaimable %s / total %s)\n\n", len(r.Items), formatPrettyBytes(r.EligibleBytes), formatPrettyBytes(r.Bytes))
		fmt.Fprintln(tw, "KIND\tNAME\tSIZE\tSTATUS\tPATH\tDETAIL")
		for _, item := range r.Items {
			state := "readonly"
			if item.Eligible {
				state = "eligible"
			}
			fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\n", item.Kind, item.Name, formatPrettyBytes(item.Bytes), state, item.Path, item.Reason)
		}
		return true

	case AIModelReport:
		fmt.Fprintf(tw, "DiskKite Local AI Models & Agents (%d items, reclaimable %s / total %s)\n\n", len(r.Items), formatPrettyBytes(r.EligibleBytes), formatPrettyBytes(r.Bytes))
		fmt.Fprintln(tw, "KIND\tPROVIDER\tNAME\tSIZE\tSTATUS\tPATH\tDETAIL")
		for _, item := range r.Items {
			kind := item.Kind
			if kind == "" {
				kind = "model"
			}
			state := "readonly"
			if item.Eligible {
				state = "eligible"
			}
			fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\t%s\n", kind, item.Provider, item.Name, formatPrettyBytes(item.ExclusiveBytes), state, item.Path, cacheDetail(item.CacheAdvice, item.Reason))
		}
		return true

	case IDECacheReport:
		fmt.Fprintf(tw, "DiskKite IDE & Test Tool Caches (%d items, reclaimable %s / total %s)\n\n", len(r.Items), formatPrettyBytes(r.EligibleBytes), formatPrettyBytes(r.Bytes))
		fmt.Fprintln(tw, "CATEGORY\tNAME\tSIZE\tSTATUS\tPATH\tDETAIL")
		for _, item := range r.Items {
			state := "readonly"
			if item.Eligible {
				state = "eligible"
			}
			fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\n", item.Category, item.Name, formatPrettyBytes(item.Bytes), state, item.Path, cacheDetail(item.CacheAdvice, item.Reason))
		}
		return true

	case LedgerReport:
		fmt.Fprintf(tw, "DiskKite Cleanup Ledger (total freed %s across %d runs / %d items)\n\n", formatPrettyBytes(r.TotalBytes), r.Runs, r.TotalCount)
		fmt.Fprintln(tw, "TIME\tMODULE\tACTION\tITEMS\tFREED\tSUMMARY")
		for _, e := range r.Entries {
			ts := time.UnixMilli(e.Timestamp).Format("2006-01-02 15:04")
			fmt.Fprintf(tw, "%s\t%s\t%s\t%d\t%s\t%s\n", ts, e.Module, e.Action, e.Count, formatPrettyBytes(e.Bytes), e.Summary)
		}
		return true

	case GuardStatus:
		fmt.Fprintf(tw, "DiskKite Guard Check\n")
		fmt.Fprintf(tw, "Free:\t%s\tThreshold: %d GiB\n", formatPrettyBytes(int64(r.LastFreeBytes)), r.Config.LowFreeGiB)
		if r.LastAlert != "" {
			fmt.Fprintf(tw, "Alert:\t%s\n", r.LastAlert)
		} else {
			fmt.Fprintf(tw, "Alert:\tOK (within thresholds)\n")
		}
		return true

	default:
		_ = strings.Builder{}
		return false
	}
}
