//go:build darwin

package main

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/zkevindev/DiskKite/internal/rules"
	"github.com/zkevindev/DiskKite/internal/scan"
)

var xcodeWorkspaceKey = regexp.MustCompile(`<key>WorkspacePath</key>\s*<string>([^<]+)</string>`)

func readXcodeWorkspace(dir string) string {
	plist := filepath.Join(dir, "info.plist")
	if scan.CheckPath(plist) != nil {
		return ""
	}
	st, err := os.Lstat(plist)
	if err != nil || !st.Mode().IsRegular() || st.Size() > 65536 {
		return ""
	}
	f, err := os.Open(plist)
	if err != nil {
		return ""
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, 65536))
	if err != nil {
		return ""
	}
	m := xcodeWorkspaceKey.FindSubmatch(raw)
	if len(m) < 2 {
		return ""
	}
	return strings.TrimSpace(string(m[1]))
}

func scanXcode(ctx context.Context, home string, days int) (XcodeReport, []xcodeTicket, error) {
	if err := ctx.Err(); err != nil {
		return XcodeReport{}, nil, err
	}
	now := time.Now()
	var tickets []xcodeTicket
	warnings := 0

	inspectDir := func(category, name, detail, dir string) {
		if ctx.Err() != nil {
			return
		}
		if scan.CheckPath(dir) != nil {
			warnings++
			return
		}
		stamp, err := scan.Identify(dir, true)
		if err != nil {
			warnings++
			return
		}
		res, err := scan.Tree(ctx, dir, nil)
		if err != nil {
			warnings++
			return
		}
		warnings += res.Warnings
		modified := max(res.LatestModifiedAt, res.ModifiedAt)
		eligible := true
		reason := "可核对"
		switch {
		case res.Warnings != 0:
			eligible = false
			reason = "无法完整统计"
		case hasGitDir(dir):
			eligible = false
			reason = "含 Git 目录"
		case days > 0 && !rules.Expired(modified, now, days):
			eligible = false
			reason = "未满设定天数"
		}
		tickets = append(tickets, xcodeTicket{
			item: XcodeItem{
				Category:   category,
				Name:       name,
				Detail:     detail,
				Path:       dir,
				Bytes:      res.Bytes,
				ModifiedAt: modified,
				Eligible:   eligible,
				Reason:     reason,
			},
			stamp: stamp,
		})
	}

	// 1. DerivedData (skip ModuleCache.noindex which is managed in Safe Cleanup)
	derived := filepath.Join(home, "Library", "Developer", "Xcode", "DerivedData")
	if entries, err := os.ReadDir(derived); err == nil && scan.CheckPath(derived) == nil {
		for _, entry := range entries {
			if ctx.Err() != nil {
				return XcodeReport{}, nil, ctx.Err()
			}
			if !entry.IsDir() || entry.Type()&os.ModeSymlink != 0 || strings.HasPrefix(entry.Name(), ".") || entry.Name() == "ModuleCache.noindex" {
				continue
			}
			dir := filepath.Join(derived, entry.Name())
			ws := readXcodeWorkspace(dir)
			name := entry.Name()
			if dash := strings.LastIndex(name, "-"); dash > 0 && len(name)-dash-1 >= 10 {
				name = name[:dash]
			}
			inspectDir("DerivedData", name, ws, dir)
		}
	}

	// 2. Archives (<date>/<App>.xcarchive)
	archives := filepath.Join(home, "Library", "Developer", "Xcode", "Archives")
	if dateDirs, err := os.ReadDir(archives); err == nil && scan.CheckPath(archives) == nil {
		for _, dateEntry := range dateDirs {
			if ctx.Err() != nil {
				return XcodeReport{}, nil, ctx.Err()
			}
			if !dateEntry.IsDir() || dateEntry.Type()&os.ModeSymlink != 0 || strings.HasPrefix(dateEntry.Name(), ".") {
				continue
			}
			dayPath := filepath.Join(archives, dateEntry.Name())
			items, err := os.ReadDir(dayPath)
			if err != nil {
				warnings++
				continue
			}
			for _, arch := range items {
				if ctx.Err() != nil {
					return XcodeReport{}, nil, ctx.Err()
				}
				if !arch.IsDir() || arch.Type()&os.ModeSymlink != 0 || !strings.HasSuffix(arch.Name(), ".xcarchive") {
					continue
				}
				inspectDir("归档 Archives", strings.TrimSuffix(arch.Name(), ".xcarchive"), dateEntry.Name(), filepath.Join(dayPath, arch.Name()))
			}
		}
	}

	// 3. DeviceSupport (iOS / watchOS / tvOS / visionOS)
	for _, platform := range []string{"iOS DeviceSupport", "watchOS DeviceSupport", "tvOS DeviceSupport", "visionOS DeviceSupport"} {
		base := filepath.Join(home, "Library", "Developer", "Xcode", platform)
		entries, err := os.ReadDir(base)
		if err != nil || scan.CheckPath(base) != nil {
			continue
		}
		for _, entry := range entries {
			if ctx.Err() != nil {
				return XcodeReport{}, nil, ctx.Err()
			}
			if !entry.IsDir() || entry.Type()&os.ModeSymlink != 0 || strings.HasPrefix(entry.Name(), ".") {
				continue
			}
			inspectDir("设备符号", entry.Name(), platform, filepath.Join(base, entry.Name()))
		}
	}

	// 4. CoreSimulator Caches
	simCache := filepath.Join(home, "Library", "Developer", "CoreSimulator", "Caches")
	if entries, err := os.ReadDir(simCache); err == nil && scan.CheckPath(simCache) == nil {
		for _, entry := range entries {
			if ctx.Err() != nil {
				return XcodeReport{}, nil, ctx.Err()
			}
			if !entry.IsDir() || entry.Type()&os.ModeSymlink != 0 || strings.HasPrefix(entry.Name(), ".") {
				continue
			}
			inspectDir("模拟器缓存", entry.Name(), "CoreSimulator 缓存", filepath.Join(simCache, entry.Name()))
		}
	}

	if err := ctx.Err(); err != nil {
		return XcodeReport{}, nil, err
	}
	state := newInspection(ctx)
	for j := range tickets {
		i := &tickets[j].item
		i.Level = state.assess(i.Path, &i.Eligible, &i.Reason, review)
	}
	sort.SliceStable(tickets, func(i, j int) bool {
		if tickets[i].item.Eligible != tickets[j].item.Eligible {
			return tickets[i].item.Eligible
		}
		return tickets[i].item.Bytes > tickets[j].item.Bytes
	})
	report := XcodeReport{ReadOnly: true, Days: days, Items: make([]XcodeItem, 0, len(tickets)), Warnings: warnings}
	for _, t := range tickets {
		report.Items = append(report.Items, t.item)
		report.Bytes += t.item.Bytes
		if t.item.Eligible {
			report.EligibleBytes += t.item.Bytes
		}
	}
	return report, tickets, nil
}
