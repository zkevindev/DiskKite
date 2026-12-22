package main

import (
	"context"
	"fmt"
	"runtime"
	"sort"
	"sync"
	"time"
)

type CheckupCategory struct {
	Key             string `json:"key"`
	Title           string `json:"title"`
	Subtitle        string `json:"subtitle"`
	TargetView      string `json:"targetView"`
	TargetMode      string `json:"targetMode,omitempty"`
	TargetSub       string `json:"targetSub,omitempty"`
	ActionableBytes int64  `json:"actionableBytes"`
	TotalBytes      int64  `json:"totalBytes"`
	Count           int    `json:"count"`
	InfoOnly        bool   `json:"infoOnly,omitempty"`
	ActionLabel     string `json:"actionLabel"`
}

type CheckupReport struct {
	ReadOnly        bool              `json:"readOnly"`
	ScannedAt       int64             `json:"scannedAt"`
	Volume          Volume            `json:"volume"`
	ActionableBytes int64             `json:"actionableBytes"`
	HiddenBytes     int64             `json:"hiddenBytes"`
	Categories      []CheckupCategory `json:"categories"`
	Warnings        int               `json:"warnings"`
}

// SpaceCheckup runs a read-only parallel summary across all analyzers so users
// can see the highest-impact reclaimable sources in one screen.
func (d *Disk) SpaceCheckup(ctx context.Context) (CheckupReport, error) {
	if err := ctx.Err(); err != nil {
		return CheckupReport{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()

	vol, err := d.Volume()
	if err != nil {
		return CheckupReport{}, err
	}

	type slot struct {
		ok       bool
		cat      CheckupCategory
		warnings int
	}
	slots := make([]slot, 8)
	var wg sync.WaitGroup

	// 0: Developer caches (7-day actionable)
	wg.Add(1)
	go func() {
		defer wg.Done()
		r, err := d.DeveloperCaches(ctx)
		if err != nil {
			slots[0].warnings = 1
			return
		}
		var actionable, total int64
		count := 0
		for _, g := range r.Groups {
			total += g.Recognized.Bytes
			if e := g.Eligible[7]; e != nil {
				actionable += e.Bytes
				count += e.Count
			}
		}
		sub := "已识别 " + fmt.Sprintf("%d 类工具缓存", len(r.Groups))
		if count > 0 {
			sub = fmt.Sprintf("%d 个 7 天未修改缓存文件可移入回收区", count)
		} else if len(r.Groups) == 0 {
			sub = "默认位置暂未发现开发工具缓存"
		}
		slots[0] = slot{
			ok: true, warnings: r.Warnings,
			cat: CheckupCategory{
				Key: "safe", Title: "开发工具缓存", Subtitle: sub,
				TargetView: "safe", ActionableBytes: actionable, TotalBytes: total,
				Count: count, ActionLabel: "去安全清理",
			},
		}
	}()

	// 1: Container engines (Docker / OrbStack / Colima / Podman)
	wg.Add(1)
	go func() {
		defer wg.Done()
		r, _, err := scanContainers(ctx, d.home)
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
		slots[1] = slot{
			ok: true, warnings: r.Warnings,
			cat: CheckupCategory{
				Key: "docker", Title: "容器与镜像", Subtitle: sub,
				TargetView: "insights", TargetMode: "docker",
				ActionableBytes: r.EligibleBytes, TotalBytes: r.Bytes,
				Count: ready, ActionLabel: "去核对容器",
			},
		}
	}()

	// 2: Local AI models (Ollama / Hugging Face / LM Studio)
	wg.Add(1)
	go func() {
		defer wg.Done()
		r, _, err := scanAIModels(ctx, d.home)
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
		sub := "未在默认位置发现本地 AI 模型"
		if len(r.Items) > 0 {
			sub = fmt.Sprintf("共 %d 个模型或权重目录 · 移到回收站可恢复", len(r.Items))
		}
		slots[2] = slot{
			ok: true, warnings: r.Warnings,
			cat: CheckupCategory{
				Key: "aimodels", Title: "本地 AI 模型", Subtitle: sub,
				TargetView: "insights", TargetMode: "aimodels",
				ActionableBytes: r.EligibleBytes, TotalBytes: r.Bytes,
				Count: ready, ActionLabel: "去核对模型",
			},
		}
	}()

	// 3: Xcode storage (macOS only)
	if runtime.GOOS == "darwin" {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r, _, err := scanXcode(ctx, d.home, 30)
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
		r, err := d.Residuals(ctx)
		if err != nil {
			slots[4].warnings = 1
			return
		}
		sub := "未发现超过 30 天未修改的疑似残留目录"
		if r.Count > 0 {
			sub = fmt.Sprintf("%d 个未匹配已安装应用的旧目录 · 核实后可移到回收站", r.Count)
		}
		slots[4] = slot{
			ok: true, warnings: r.Warnings,
			cat: CheckupCategory{
				Key: "residuals", Title: "疑似卸载残留", Subtitle: sub,
				TargetView: "insights", TargetMode: "residuals",
				ActionableBytes: r.Bytes, TotalBytes: r.Bytes,
				Count: r.Count, ActionLabel: "去核对残留",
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

	// 6: macOS APFS hidden space diagnostics
	if runtime.GOOS == "darwin" {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r, err := scanHiddenSpace(ctx, d.home)
			if err != nil {
				slots[6].warnings = 1
				return
			}
			total := r.PurgeableBytes + r.BackupsBytes
			if r.TrashBytes > 0 {
				total += r.TrashBytes
			}
			sub := fmt.Sprintf("APFS 可清除 %s · 本地快照 %d 个 · iOS 备份 %d 份", formatCompactBytes(r.PurgeableBytes), len(r.Snapshots), len(r.Backups))
			slots[6] = slot{
				ok: true, warnings: r.Warnings,
				cat: CheckupCategory{
					Key: "hidden", Title: "APFS 隐形空间", Subtitle: sub,
					TargetView: "insights", TargetMode: "history", TargetSub: "hidden",
					TotalBytes: total, Count: len(r.Snapshots) + len(r.Backups),
					InfoOnly: true, ActionLabel: "查看诊断",
				},
			}
		}()
	}

	// 7: IDE, test browsers & Android caches
	wg.Add(1)
	go func() {
		defer wg.Done()
		r, _, err := scanIDECaches(ctx, d.home, d.protectedChecker())
		if err != nil {
			slots[7].warnings = 1
			return
		}
		ready := 0
		for _, item := range r.Items {
			if item.Eligible {
				ready++
			}
		}
		sub := "未发现 JetBrains、Playwright、编辑器或 Gradle Wrapper 缓存"
		if len(r.Items) > 0 {
			sub = fmt.Sprintf("共 %d 项 · 其中 %d 项可核对移到系统回收站", len(r.Items), ready)
		}
		slots[7] = slot{
			ok: true, warnings: r.Warnings,
			cat: CheckupCategory{
				Key: "idecaches", Title: "IDE 与测试工具缓存", Subtitle: sub,
				TargetView: "insights", TargetMode: "idecaches",
				ActionableBytes: r.EligibleBytes, TotalBytes: r.Bytes,
				Count: ready, ActionLabel: "去核对缓存",
			},
		}
	}()

	wg.Wait()
	if err := ctx.Err(); err != nil {
		return CheckupReport{}, err
	}

	report := CheckupReport{
		ReadOnly:   true,
		ScannedAt:  time.Now().UnixMilli(),
		Volume:     vol,
		Categories: make([]CheckupCategory, 0, len(slots)),
	}
	for _, s := range slots {
		report.Warnings += s.warnings
		if !s.ok {
			continue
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
