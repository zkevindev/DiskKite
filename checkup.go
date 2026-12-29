package main

import (
	"context"
	"fmt"
	"runtime"
	"sort"
	"sync"
	"time"
)

type RecentCache struct {
	Kind  string `json:"kind"`
	Name  string `json:"name"`
	Bytes int64  `json:"bytes"`
}

type GradeTotals struct {
	RecommendedBytes int64 `json:"recommendedBytes"`
	ReviewBytes      int64 `json:"reviewBytes"`
	KeepBytes        int64 `json:"keepBytes"`
}
type CheckupCategory struct {
	Warnings    int   `json:"warnings,omitempty"`
	SharedBytes int64 `json:"sharedBytes,omitempty"`
	GradeTotals
	RecentCaches    []RecentCache `json:"recentCaches,omitempty"`
	Key             string        `json:"key"`
	Title           string        `json:"title"`
	Subtitle        string        `json:"subtitle"`
	TargetView      string        `json:"targetView"`
	TargetMode      string        `json:"targetMode,omitempty"`
	TargetSub       string        `json:"targetSub,omitempty"`
	ActionableBytes int64         `json:"actionableBytes"`
	TotalBytes      int64         `json:"totalBytes"`
	Count           int           `json:"count"`
	InfoOnly        bool          `json:"infoOnly,omitempty"`
	ActionLabel     string        `json:"actionLabel"`
}

type CheckupReport struct {
	Issues []ScanIssue `json:"issues,omitempty"`
	GradeTotals
	ReadOnly        bool              `json:"readOnly"`
	ScannedAt       int64             `json:"scannedAt"`
	Volume          Volume            `json:"volume"`
	ActionableBytes int64             `json:"actionableBytes"`
	HiddenBytes     int64             `json:"hiddenBytes"`
	LedgerBytes     int64             `json:"ledgerBytes"`
	LedgerRuns      int               `json:"ledgerRuns"`
	Categories      []CheckupCategory `json:"categories"`
	Warnings        int               `json:"warnings"`
}

// SpaceCheckup runs a read-only parallel summary across all analyzers so users
// can see the highest-impact reclaimable sources in one screen.
func (d *Disk) SpaceCheckup(ctx context.Context) (CheckupReport, error) {
	return d.spaceCheckup(ctx, nil)
}

// A native window can retain item IDs and details from this same scan.
// Each worker writes a distinct field. The IPC and CLI reports stay path-free.
func (d *Disk) spaceCheckup(ctx context.Context, detail *checkupDetails) (CheckupReport, error) {
	if err := ctx.Err(); err != nil {
		return CheckupReport{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	issues := new(scanIssues)
	ctx = context.WithValue(ctx, issueContextKey{}, issues)
	ctx = d.inspectionContext(ctx)

	vol, err := d.Volume()
	if err != nil {
		return CheckupReport{}, err
	}

	type slot struct {
		ok       bool
		cat      CheckupCategory
		warnings int
	}
	slots := make([]slot, 12)
	var wg sync.WaitGroup

	// 0: Developer caches (7-day actionable)
	wg.Add(1)
	go func() {
		defer wg.Done()
		r, err := d.DeveloperCaches(ctx)
		if detail != nil && err == nil {
			detail.developer = r
		}
		if err != nil {
			slots[0].warnings = 1
			return
		}
		var actionable, total, suggested int64
		var recent []RecentCache
		count := 0
		for _, g := range r.Groups {
			recordIssue(ctx, "safe", "protected", "缓存位于 Git 工作目录，已按保护规则跳过。", g.GitSkipped)
			total += g.Recognized.Bytes
			if g.RecentBytes > 0 {
				recent = append(recent, RecentCache{Kind: g.Kind, Name: g.Name, Bytes: g.RecentBytes})
			}
			if e := g.Eligible[7]; e != nil {
				actionable += e.Bytes
				if g.Level == recommended {
					suggested += e.Bytes
				}
				count += e.Count
			}
		}
		sub := "已识别 " + fmt.Sprintf("%d 类工具缓存", len(r.Groups))
		if count > 0 {
			sub = fmt.Sprintf("%d 个 7 天未修改缓存文件可移入回收区", count)
		} else if len(r.Groups) == 0 {
			sub = "默认位置暂未发现开发工具缓存"
		}
		sort.SliceStable(recent, func(i, j int) bool { return recent[i].Bytes > recent[j].Bytes })
		slots[0] = slot{
			ok: true, warnings: r.Warnings,
			cat: CheckupCategory{
				GradeTotals: GradeTotals{RecommendedBytes: suggested}, RecentCaches: recent, Key: "safe", Title: "开发工具缓存", Subtitle: sub,
				TargetView: "safe", ActionableBytes: actionable, TotalBytes: total,
				Count: count, ActionLabel: "去安全清理",
			},
		}
	}()

	// 1: Container engines (Docker / OrbStack / Colima / Podman)
	wg.Add(1)
	go func() {
		defer wg.Done()
		var r ContainerReport
		var err error
		if detail == nil {
			r, _, err = scanContainers(ctx, d.home)
		} else {
			r, err = d.Containers(ctx)
		}
		if detail != nil && err == nil {
			detail.images = r
		}
		if err != nil {
			slots[1].warnings = 1
			return
		}
		ready := 0
		for _, item := range r.Items {
			if item.Eligible {
				ready++
			}
		}
		sub := "未检测到运行中的本机容器引擎"
		if len(r.Engines) > 0 {
			sub = fmt.Sprintf("已连接 %d 个引擎 · %d 项可清理（保留运行中容器与数据卷）", len(r.Engines), ready)
		}
		// The toolchain worker also consumes this shared project snapshot.
		// Count its read warnings only once in the combined report.
		if len(r.Engines) > 0 {
			_, shared := referencePins(ctx, d.home)
			r.Warnings = max(0, r.Warnings-shared)
		}
		slots[1] = slot{
			ok: true, warnings: r.Warnings,
			cat: CheckupCategory{
				Key: "docker", Title: "容器与镜像", Subtitle: sub,
				TargetView: "insights", TargetMode: "docker",
				ActionableBytes: r.CheckupBytes, TotalBytes: r.Bytes, SharedBytes: r.SharedBytes,
				Count: ready, ActionLabel: "去核对容器",
			},
		}
	}()

	// 2: Local AI models & local AI Agents
	wg.Add(1)
	go func() {
		defer wg.Done()
		var r AIModelReport
		var err error
		if detail == nil {
			r, _, err = scanAIModels(ctx, d.home)
		} else {
			r, err = d.AIModels(ctx)
		}
		if detail != nil && err == nil {
			detail.agents = r
		}
		if err != nil {
			slots[2].warnings = 1
			return
		}
		ready := 0
		for _, item := range r.Items {
			if item.Eligible {
				ready++
			}
		}
		sub := "未在默认位置发现本地 AI 模型或 Agent 缓存"
		if len(r.Items) > 0 {
			sub = fmt.Sprintf("共 %d 项（模型与本地 Agent）· 其中 %d 项可核对移到回收站", len(r.Items), ready)
		}
		var suggested int64
		for _, it := range r.Items {
			if it.Level == recommended && it.Eligible {
				suggested += it.ExclusiveBytes
			}
		}
		slots[2] = slot{
			ok: true, warnings: r.Warnings,
			cat: CheckupCategory{GradeTotals: GradeTotals{RecommendedBytes: suggested},
				Key: "aimodels", Title: "AI 模型与本地 Agent", Subtitle: sub,
				TargetView: "insights", TargetMode: "aimodels",
				ActionableBytes: r.EligibleBytes, TotalBytes: r.Bytes,
				Count: ready, ActionLabel: "去核对 AI 与 Agent",
			},
		}
	}()

	// 3: Xcode storage (macOS only)
	if runtime.GOOS == "darwin" {
		wg.Add(1)
		go func() {
			defer wg.Done()
			var r XcodeReport
			var err error
			if detail == nil {
				r, _, err = scanXcode(ctx, d.home, 30)
			} else {
				r, err = d.XcodeStorage(ctx, 30)
			}
			if detail != nil && err == nil {
				detail.xcode = r
			}
			if err != nil {
				slots[3].warnings = 1
				return
			}
			ready := 0
			for _, item := range r.Items {
				if item.Eligible {
					ready++
				}
			}
			sub := "未发现 Xcode 衍生数据、归档或设备符号"
			if len(r.Items) > 0 {
				sub = fmt.Sprintf("共 %d 项 · 其中 %d 项超过 30 天未修改", len(r.Items), ready)
			}
			slots[3] = slot{
				ok: true, warnings: r.Warnings,
				cat: CheckupCategory{
					Key: "xcode", Title: "Xcode 开发占用", Subtitle: sub,
					TargetView: "insights", TargetMode: "xcode",
					ActionableBytes: r.EligibleBytes, TotalBytes: r.Bytes,
					Count: ready, ActionLabel: "去核对 Xcode",
				},
			}
		}()
	}

	// 4: Suspected uninstalled app residuals
	wg.Add(1)
	go func() {
		defer wg.Done()
		var r FileReport
		var err error
		if detail == nil {
			r, err = d.Residuals(ctx)
		} else {
			r, err = d.ReviewResiduals(ctx)
		}
		if detail != nil && err == nil {
			detail.residuals = r
		}
		if err != nil {
			slots[4].warnings = 1
			return
		}
		var actionable int64
		var candidates int
		for _, i := range r.Items {
			if i.Level != keep {
				actionable += i.Bytes
				candidates++
			}
		}
		sub := "未发现超过 30 天未修改的疑似残留目录"
		if r.Count > 0 {
			sub = fmt.Sprintf("旧目录 %d 项可核对 · 关联数据 %d 项仅供查看", candidates, r.Count-candidates)
		}
		slots[4] = slot{
			ok: true, warnings: r.Warnings,
			cat: CheckupCategory{
				Key: "residuals", Title: "疑似卸载残留", Subtitle: sub,
				TargetView: "insights", TargetMode: "residuals",
				ActionableBytes: actionable, TotalBytes: r.Bytes,
				Count: candidates, ActionLabel: "去核对残留",
			},
		}
	}()

	// 5: DiskKite recovery zone (pending empty)
	wg.Add(1)
	go func() {
		defer wg.Done()
		r, err := d.readBatches(ctx, nil)
		if err != nil {
			slots[5].warnings = 1
			return
		}
		sub := "回收区当前为空"
		if r.AllocatedBytes > 0 {
			sub = fmt.Sprintf("暂存 %d 批 · %d 个文件，移至系统回收站并清空后释放空间", r.Batches, r.Tracked.Count)
		}
		slots[5] = slot{
			ok: true, warnings: r.Warnings,
			cat: CheckupCategory{
				Key: "bin", Title: "DiskKite 回收区", Subtitle: sub,
				TargetView: "bin", TotalBytes: r.AllocatedBytes,
				Count: r.Tracked.Count, InfoOnly: true, ActionLabel: "查看回收区",
			},
		}
	}()

	// 6: Hidden space diagnostics (APFS on macOS; WSL2/hiberfil/Temp on Windows; Trash/journal/snapshots on Linux)
	wg.Add(1)
	go func() {
		defer wg.Done()
		r, err := scanHiddenSpace(ctx, d.home)
		if err != nil || !r.Supported {
			if err != nil {
				slots[6].warnings = 1
			}
			return
		}
		total := r.PurgeableBytes + r.BackupsBytes + r.DiagnosticsBytes
		if r.TrashBytes > 0 {
			total += r.TrashBytes
		}
		title := "APFS 隐形空间"
		sub := fmt.Sprintf("APFS 可清除 %s · 本地快照 %d 个 · iOS 备份 %d 份", formatCompactBytes(r.PurgeableBytes), len(r.Snapshots), len(r.Backups))
		count := len(r.Snapshots) + len(r.Backups)
		if runtime.GOOS != "darwin" {
			title = "隐形空间诊断"
			count = len(r.Diagnostics)
			if r.TrashBytes > 0 {
				sub = fmt.Sprintf("回收站 %s · 诊断项 %d 项", formatCompactBytes(r.TrashBytes), len(r.Diagnostics))
			} else {
				sub = fmt.Sprintf("发现 %d 项系统/虚拟磁盘隐形占用", len(r.Diagnostics))
			}
		}
		slots[6] = slot{
			ok: true, warnings: r.Warnings,
			cat: CheckupCategory{
				Key: "hidden", Title: title, Subtitle: sub,
				TargetView: "insights", TargetMode: "history", TargetSub: "hidden",
				TotalBytes: total, Count: count,
				InfoOnly: true, ActionLabel: "查看诊断",
			},
		}
	}()

	// 7: IDE, test browsers & Android caches
	wg.Add(1)
	go func() {
		defer wg.Done()
		var r IDECacheReport
		var err error
		if detail == nil {
			r, _, err = scanIDECaches(ctx, d.home, d.protectedChecker())
		} else {
			r, err = d.IDECaches(ctx)
		}
		if detail != nil && err == nil {
			detail.ide = r
		}
		if err != nil {
			slots[7].warnings = 1
			return
		}
		ready := 0
		var suggested int64
		for _, item := range r.Items {
			if item.Eligible {
				ready++
				if item.Level == recommended {
					suggested += item.Bytes
				}
			}
		}
		sub := "未发现 JetBrains、Playwright、编辑器或 Gradle 缓存"
		if len(r.Items) > 0 {
			sub = fmt.Sprintf("共 %d 项 · 其中 %d 项可核对移到系统回收站", len(r.Items), ready)
		}
		slots[7] = slot{
			ok: true, warnings: r.Warnings,
			cat: CheckupCategory{
				GradeTotals: GradeTotals{RecommendedBytes: suggested}, Key: "idecaches", Title: "IDE 与测试工具缓存", Subtitle: sub,
				TargetView: "insights", TargetMode: "idecaches",
				ActionableBytes: r.EligibleBytes, TotalBytes: r.Bytes,
				Count: ready, ActionLabel: "去核对缓存",
			},
		}
	}()

	// 8: Toolchain & runtime version managers
	wg.Add(1)
	go func() {
		defer wg.Done()
		var r ToolchainReport
		var err error
		if detail == nil {
			r, _, err = scanToolchains(ctx, d.home, d.protectedChecker())
		} else {
			r, err = d.Toolchains(ctx)
		}
		if detail != nil && err == nil {
			detail.tools = r
		}
		if err != nil {
			slots[8].warnings = 1
			return
		}
		ready := 0
		for _, item := range r.Items {
			if item.Eligible {
				ready++
			}
		}
		sub := "未发现可清理的历史 Node / Python / Rust / Go 工具链版本"
		if len(r.Items) > 0 {
			sub = fmt.Sprintf("共 %d 个版本 · 其中 %d 个历史版本可核对移除", len(r.Items), ready)
		}
		slots[8] = slot{
			ok: true, warnings: r.Warnings,
			cat: CheckupCategory{
				Key: "toolchains", Title: "历史工具链版本", Subtitle: sub,
				TargetView: "insights", TargetMode: "toolchains",
				ActionableBytes: r.EligibleBytes, TotalBytes: r.Bytes,
				Count: ready, ActionLabel: "去核对版本",
			},
		}
	}()

	// 9: App, browser, messenger, logs & iCloud local caches
	wg.Add(1)
	go func() {
		defer wg.Done()
		var r AppCacheReport
		var err error
		if detail == nil {
			r, _, err = scanAppCaches(ctx, d.home, d.protectedChecker())
		} else {
			r, err = d.AppCaches(ctx)
		}
		if detail != nil && err == nil {
			detail.apps = r
		}
		if err != nil {
			slots[9].warnings = 1
			return
		}
		ready := 0
		for _, item := range r.Items {
			if item.Eligible {
				ready++
			}
		}
		sub := "未发现显著浏览器、通讯缓存、日志或 iCloud 大副本"
		if len(r.Items) > 0 {
			sub = fmt.Sprintf("共 %d 项 · 其中 %d 项可核对释放", len(r.Items), ready)
		}
		slots[9] = slot{
			ok: true, warnings: r.Warnings,
			cat: CheckupCategory{
				Key: "appcaches", Title: "浏览器、通讯与云盘缓存", Subtitle: sub,
				TargetView: "insights", TargetMode: "appcaches",
				ActionableBytes: r.EligibleBytes, TotalBytes: r.Bytes,
				Count: ready, ActionLabel: "去核对缓存",
			},
		}
	}()

	// 10: Leftover installers (.dmg / .pkg / .iso / .xip)
	wg.Add(1)
	go func() {
		defer wg.Done()
		var r InstallerReport
		var err error
		if detail == nil {
			r, _, err = scanInstallers(ctx, d.home, d.protectedChecker())
		} else {
			r, err = d.Installers(ctx)
		}
		if detail != nil && err == nil {
			detail.packages = r
		}
		if err != nil {
			slots[10].warnings = 1
			return
		}
		ready := 0
		for _, item := range r.Items {
			if item.Eligible {
				ready++
			}
		}
		sub := "下载、桌面与文稿目录暂未发现遗留安装包"
		if len(r.Items) > 0 {
			sub = fmt.Sprintf("发现 %d 个 .dmg/.pkg 等安装包 · 其中 %d 个可移入回收站", len(r.Items), ready)
		}
		var suggested int64
		for _, it := range r.Items {
			if it.Level == recommended && it.Eligible {
				suggested += it.Bytes
			}
		}
		slots[10] = slot{
			ok: true, warnings: r.Warnings,
			cat: CheckupCategory{GradeTotals: GradeTotals{RecommendedBytes: suggested},
				Key: "installers", Title: "遗留安装包", Subtitle: sub,
				TargetView: "insights", TargetMode: "installers",
				ActionableBytes: r.EligibleBytes, TotalBytes: r.Bytes,
				Count: ready, ActionLabel: "去核对安装包",
			},
		}
	}()

	// 11: Unpacked redundant archives & VM disk images
	wg.Add(1)
	go func() {
		defer wg.Done()
		var r ArchiveReport
		var err error
		if detail == nil {
			r, _, err = scanArchivesAndVMs(ctx, d.home, d.protectedChecker())
		} else {
			r, err = d.ArchivesAndVMs(ctx)
		}
		if detail != nil && err == nil {
			detail.archives = r
		}
		if err != nil {
			slots[11].warnings = 1
			return
		}
		ready := 0
		for _, item := range r.Items {
			if item.Eligible {
				ready++
			}
		}
		sub := "未发现已解压的冗余压缩包或大型虚拟磁盘镜像"
		if len(r.Items) > 0 {
			sub = fmt.Sprintf("共 %d 项 · 其中 %d 个已解压压缩包可核对移入回收站", len(r.Items), ready)
		}
		var suggested int64
		for _, it := range r.Items {
			if it.Level == recommended && it.Eligible {
				suggested += it.Bytes
			}
		}
		slots[11] = slot{
			ok: true, warnings: r.Warnings,
			cat: CheckupCategory{GradeTotals: GradeTotals{RecommendedBytes: suggested},
				Key: "archives", Title: "已解压压缩包与镜像", Subtitle: sub,
				TargetView: "insights", TargetMode: "archives",
				ActionableBytes: r.EligibleBytes, TotalBytes: r.Bytes,
				Count: ready, ActionLabel: "去核对压缩包",
			},
		}
	}()

	wg.Wait()
	if err := ctx.Err(); err != nil {
		return CheckupReport{}, err
	}

	ledger, _ := readLedgerFile(d.home)
	report := CheckupReport{
		ReadOnly:    true,
		ScannedAt:   time.Now().UnixMilli(),
		Volume:      vol,
		LedgerBytes: ledger.TotalBytes,
		LedgerRuns:  ledger.Runs,
		Categories:  make([]CheckupCategory, 0, len(slots)),
	}
	keys := [...]string{"safe", "docker", "aimodels", "xcode", "residuals", "bin", "hidden", "idecaches", "toolchains", "appcaches", "installers", "archives"}
	for i, s := range slots {
		report.Warnings += s.warnings
		s.cat.Warnings = s.warnings
		issues.appendTo(&report, keys[i], s.warnings, s.ok)
		if !s.ok {
			continue
		}
		if !s.cat.InfoOnly {
			s.cat.ReviewBytes = max(0, s.cat.ActionableBytes-s.cat.RecommendedBytes)
			s.cat.KeepBytes = max(0, s.cat.TotalBytes-s.cat.ActionableBytes)
			report.RecommendedBytes += s.cat.RecommendedBytes
			report.ReviewBytes += s.cat.ReviewBytes
			report.KeepBytes += s.cat.KeepBytes
		}
		report.Categories = append(report.Categories, s.cat)
		if s.cat.InfoOnly {
			report.HiddenBytes += s.cat.TotalBytes
		} else {
			report.ActionableBytes += s.cat.ActionableBytes
		}
	}
	sort.SliceStable(report.Categories, func(i, j int) bool {
		a, b := report.Categories[i], report.Categories[j]
		if a.InfoOnly != b.InfoOnly {
			return !a.InfoOnly
		}
		if a.ActionableBytes != b.ActionableBytes {
			return a.ActionableBytes > b.ActionableBytes
		}
		return a.TotalBytes > b.TotalBytes
	})
	return report, nil
}
