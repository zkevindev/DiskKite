package main

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"

	"github.com/egoist/mygo"
)

type presetApprovedKey struct{}

func withPresetApproved(ctx context.Context) context.Context {
	return context.WithValue(ctx, presetApprovedKey{}, true)
}

func isPresetApproved(ctx context.Context) bool {
	v, _ := ctx.Value(presetApprovedKey{}).(bool)
	return v
}

// PresetModuleMeta describes a storage analyzer that can participate in cleanup presets.
type PresetModuleMeta struct {
	Key         string `json:"key"`
	Title       string `json:"title"`
	TitleEn     string `json:"titleEn"`
	Destination string `json:"destination"` // "trash", "recovery", or "engine"
	TargetView  string `json:"targetView"`
	TargetMode  string `json:"targetMode,omitempty"`
	DefaultOn   bool   `json:"defaultOn,omitempty"`
	MacOnly     bool   `json:"macOnly,omitempty"`
}

type presetModuleSpec struct {
	meta  PresetModuleMeta
	limit int
	scan  func(context.Context, *Disk) ([]presetScannedItem, int, error)
	trash func(context.Context, *Disk, []string) (ProjectResult, error)
	check func(context.Context, *Disk) (int64, int, error)
}

type presetScannedItem struct {
	level, reason string
	innerID       string
	name          string
	subtitle      string
	path          string
	bytes         int64
	modifiedAt    int64
}

type PresetReviewItem struct {
	Level      string `json:"level"`
	Reason     string `json:"reason"`
	ID         string `json:"id"`
	Module     string `json:"module"`
	Name       string `json:"name"`
	Subtitle   string `json:"subtitle,omitempty"`
	Path       string `json:"path"`
	Bytes      int64  `json:"bytes"`
	ModifiedAt int64  `json:"modifiedAt"`
}

type PresetReviewGroup struct {
	Key     string             `json:"key"`
	Title   string             `json:"title"`
	TitleEn string             `json:"titleEn"`
	Bytes   int64              `json:"bytes"`
	Items   []PresetReviewItem `json:"items"`
}

type PresetExternalModule struct {
	Key             string `json:"key"`
	Title           string `json:"title"`
	TitleEn         string `json:"titleEn"`
	Destination     string `json:"destination"`
	ActionableBytes int64  `json:"actionableBytes"`
	Count           int    `json:"count"`
	TargetView      string `json:"targetView"`
	TargetMode      string `json:"targetMode,omitempty"`
	Note            string `json:"note"`
	NoteEn          string `json:"noteEn"`
}

type PresetReviewReport struct {
	PresetID        string                 `json:"presetId"`
	PresetName      string                 `json:"presetName"`
	PresetNameEn    string                 `json:"presetNameEn,omitempty"`
	TotalBytes      int64                  `json:"totalBytes"`
	TotalCount      int                    `json:"totalCount"`
	Groups          []PresetReviewGroup    `json:"groups"`
	ExternalModules []PresetExternalModule `json:"externalModules"`
	Warnings        int                    `json:"warnings"`
}

type PresetModuleOutcome struct {
	Key     string `json:"key"`
	Title   string `json:"title"`
	TitleEn string `json:"titleEn"`
	Moved   int    `json:"moved"`
	Skipped int    `json:"skipped"`
	Bytes   int64  `json:"bytes"`
}

type PresetCleanResult struct {
	Cancelled bool                  `json:"cancelled"`
	Moved     []string              `json:"moved"`
	Skipped   []string              `json:"skipped"`
	Bytes     int64                 `json:"bytes"`
	Modules   []PresetModuleOutcome `json:"modules"`
}

type presetTicket struct {
	module  string
	innerID string
	item    PresetReviewItem
}

type presetReviewState struct {
	mu           sync.Mutex
	presetName   string
	presetNameEn string
	tickets      map[string]presetTicket
	confirm      func(context.Context, string, []PresetReviewItem) (bool, error)
}

func presetModuleSpecs() []presetModuleSpec {
	return []presetModuleSpec{
		{
			meta: PresetModuleMeta{
				Key: "safe", Title: "开发工具缓存", TitleEn: "Developer Caches",
				Destination: "recovery", TargetView: "safe", DefaultOn: true,
			},
			check: func(ctx context.Context, d *Disk) (int64, int, error) {
				r, err := d.DeveloperCaches(ctx)
				if err != nil {
					return 0, 0, err
				}
				var bytes int64
				count := 0
				for _, g := range r.Groups {
					if e := g.Eligible[7]; e != nil {
						bytes += e.Bytes
						count += e.Count
					}
				}
				return bytes, count, nil
			},
		},
		{
			meta: PresetModuleMeta{
				Key: "idecaches", Title: "IDE 与测试工具", TitleEn: "IDE & Test Tools",
				Destination: "trash", TargetView: "insights", TargetMode: "idecaches", DefaultOn: true,
			},
			limit: 500,
			scan: func(ctx context.Context, d *Disk) ([]presetScannedItem, int, error) {
				r, err := d.IDECaches(ctx)
				if err != nil {
					return nil, 0, err
				}
				var items []presetScannedItem
				for _, it := range r.Items {
					if it.Eligible && it.ID != "" {
						items = append(items, presetScannedItem{
							level: it.Level, reason: cacheDetail(it.CacheAdvice, it.Reason), innerID: it.ID, name: it.Name, subtitle: it.Category,
							path: it.Path, bytes: it.Bytes, modifiedAt: it.ModifiedAt,
						})
					}
				}
				return items, r.Warnings, nil
			},
			trash: func(ctx context.Context, d *Disk, ids []string) (ProjectResult, error) {
				return d.TrashIDECaches(ctx, ids)
			},
		},
		{
			meta: PresetModuleMeta{
				Key: "toolchains", Title: "历史工具链版本", TitleEn: "Runtime Toolchains",
				Destination: "trash", TargetView: "insights", TargetMode: "toolchains",
			},
			limit: 500,
			scan: func(ctx context.Context, d *Disk) ([]presetScannedItem, int, error) {
				r, err := d.Toolchains(ctx)
				if err != nil {
					return nil, 0, err
				}
				var items []presetScannedItem
				for _, it := range r.Items {
					if it.Eligible && it.ID != "" {
						sub := strings.TrimSpace(it.Manager + " · " + it.Runtime)
						items = append(items, presetScannedItem{
							level: it.Level, reason: it.Reason, innerID: it.ID, name: it.Version, subtitle: sub,
							path: it.Path, bytes: it.Bytes, modifiedAt: it.ModifiedAt,
						})
					}
				}
				return items, r.Warnings, nil
			},
			trash: func(ctx context.Context, d *Disk, ids []string) (ProjectResult, error) {
				return d.TrashToolchains(ctx, ids)
			},
		},
		{
			meta: PresetModuleMeta{
				Key: "installers", Title: "遗留安装包", TitleEn: "Leftover Installers",
				Destination: "trash", TargetView: "insights", TargetMode: "installers", DefaultOn: true,
			},
			limit: 200,
			scan: func(ctx context.Context, d *Disk) ([]presetScannedItem, int, error) {
				r, err := d.Installers(ctx)
				if err != nil {
					return nil, 0, err
				}
				var items []presetScannedItem
				for _, it := range r.Items {
					if it.Eligible && it.ID != "" {
						items = append(items, presetScannedItem{
							level: it.Level, reason: it.Reason, innerID: it.ID, name: it.Name, subtitle: it.Source,
							path: it.Path, bytes: it.Bytes, modifiedAt: it.ModifiedAt,
						})
					}
				}
				return items, r.Warnings, nil
			},
			trash: func(ctx context.Context, d *Disk, ids []string) (ProjectResult, error) {
				return d.TrashInstallers(ctx, ids)
			},
		},
		{
			meta: PresetModuleMeta{
				Key: "archives", Title: "已解压压缩包", TitleEn: "Unpacked Archives",
				Destination: "trash", TargetView: "insights", TargetMode: "archives", DefaultOn: true,
			},
			limit: 200,
			scan: func(ctx context.Context, d *Disk) ([]presetScannedItem, int, error) {
				r, err := d.ArchivesAndVMs(ctx)
				if err != nil {
					return nil, 0, err
				}
				var items []presetScannedItem
				for _, it := range r.Items {
					if it.Eligible && it.Kind == "archive" && it.ID != "" {
						items = append(items, presetScannedItem{
							level: it.Level, reason: it.Reason, innerID: it.ID, name: it.Name, subtitle: it.Detail,
							path: it.Path, bytes: it.Bytes, modifiedAt: it.ModifiedAt,
						})
					}
				}
				return items, r.Warnings, nil
			},
			trash: func(ctx context.Context, d *Disk, ids []string) (ProjectResult, error) {
				return d.TrashArchives(ctx, ids)
			},
		},
		{
			meta: PresetModuleMeta{
				Key: "aimodels", Title: "AI 模型与本地 Agent", TitleEn: "AI Models & Agents",
				Destination: "trash", TargetView: "insights", TargetMode: "aimodels",
			},
			limit: 100,
			scan: func(ctx context.Context, d *Disk) ([]presetScannedItem, int, error) {
				r, err := d.AIModels(ctx)
				if err != nil {
					return nil, 0, err
				}
				var items []presetScannedItem
				for _, it := range r.Items {
					if it.Eligible && it.ID != "" {
						bytes := it.ExclusiveBytes
						if bytes <= 0 {
							bytes = it.Bytes
						}
						items = append(items, presetScannedItem{
							level: it.Level, reason: cacheDetail(it.CacheAdvice, it.Reason), innerID: it.ID, name: it.Name, subtitle: it.Provider,
							path: it.Path, bytes: bytes, modifiedAt: it.ModifiedAt,
						})
					}
				}
				return items, r.Warnings, nil
			},
			trash: func(ctx context.Context, d *Disk, ids []string) (ProjectResult, error) {
				return d.TrashAIModels(ctx, ids)
			},
		},
		{
			meta: PresetModuleMeta{
				Key: "docker", Title: "容器与镜像", TitleEn: "Containers & Images",
				Destination: "engine", TargetView: "insights", TargetMode: "docker",
			},
			check: func(ctx context.Context, d *Disk) (int64, int, error) {
				r, _, err := scanContainers(ctx, d.home)
				if err != nil {
					return 0, 0, err
				}
				count := 0
				for _, it := range r.Items {
					if it.Eligible {
						count++
					}
				}
				return r.EligibleBytes, count, nil
			},
		},
		{
			meta: PresetModuleMeta{
				Key: "appcaches", Title: "浏览器与通讯缓存", TitleEn: "Browser & Messengers",
				Destination: "trash", TargetView: "insights", TargetMode: "appcaches",
			},
			limit: 100,
			scan: func(ctx context.Context, d *Disk) ([]presetScannedItem, int, error) {
				r, err := d.AppCaches(ctx)
				if err != nil {
					return nil, 0, err
				}
				var items []presetScannedItem
				for _, it := range r.Items {
					if it.Eligible && it.Action == "trash" && it.ID != "" {
						items = append(items, presetScannedItem{
							level: it.Level, reason: cacheDetail(it.CacheAdvice, it.Reason), innerID: it.ID, name: it.Name, subtitle: it.App,
							path: it.Path, bytes: it.Bytes, modifiedAt: it.ModifiedAt,
						})
					}
				}
				return items, r.Warnings, nil
			},
			trash: func(ctx context.Context, d *Disk, ids []string) (ProjectResult, error) {
				return d.TrashAppCaches(ctx, ids)
			},
		},
		{
			meta: PresetModuleMeta{
				Key: "xcode", Title: "Xcode 开发占用", TitleEn: "Xcode Storage",
				Destination: "trash", TargetView: "insights", TargetMode: "xcode", MacOnly: true,
			},
			limit: 100,
			scan: func(ctx context.Context, d *Disk) ([]presetScannedItem, int, error) {
				if runtime.GOOS != "darwin" {
					return nil, 0, nil
				}
				r, err := d.XcodeStorage(ctx, 30)
				if err != nil {
					return nil, 0, err
				}
				var items []presetScannedItem
				for _, it := range r.Items {
					if it.Eligible && it.ID != "" {
						items = append(items, presetScannedItem{
							level: it.Level, reason: it.Reason, innerID: it.ID, name: it.Name, subtitle: it.Category,
							path: it.Path, bytes: it.Bytes, modifiedAt: it.ModifiedAt,
						})
					}
				}
				return items, r.Warnings, nil
			},
			trash: func(ctx context.Context, d *Disk, ids []string) (ProjectResult, error) {
				return d.TrashXcode(ctx, ids)
			},
		},
		{
			meta: PresetModuleMeta{
				Key: "residuals", Title: "疑似卸载残留", TitleEn: "Suspected Leftovers",
				Destination: "trash", TargetView: "insights", TargetMode: "residuals",
			},
			limit: 100,
			scan: func(ctx context.Context, d *Disk) ([]presetScannedItem, int, error) {
				r, err := d.Residuals(ctx)
				if err != nil {
					return nil, 0, err
				}
				var items []presetScannedItem
				for _, it := range r.Items {
					if it.ID != "" {
						items = append(items, presetScannedItem{
							innerID: it.ID, name: filepath.Base(it.Path), subtitle: it.Kind,
							path: it.Path, bytes: it.Bytes, modifiedAt: it.ModifiedAt,
						})
					}
				}
				return items, r.Warnings, nil
			},
			trash: func(ctx context.Context, d *Disk, ids []string) (ProjectResult, error) {
				return d.TrashResiduals(ctx, ids)
			},
		},
	}
}

func presetSpecByKey(key string) (presetModuleSpec, bool) {
	for _, spec := range presetModuleSpecs() {
		if spec.meta.Key == key {
			return spec, true
		}
	}
	return presetModuleSpec{}, false
}

func validPresetKey(key string) bool {
	_, ok := presetSpecByKey(key)
	return ok
}

func (d *Disk) PresetModules() []PresetModuleMeta {
	var out []PresetModuleMeta
	for _, spec := range presetModuleSpecs() {
		if spec.meta.MacOnly && runtime.GOOS != "darwin" {
			continue
		}
		out = append(out, spec.meta)
	}
	return out
}

func (d *Disk) ReviewPreset(ctx context.Context, presetID string) (PresetReviewReport, error) {
	ctx = d.inspectionContext(ctx)
	if err := ctx.Err(); err != nil {
		return PresetReviewReport{}, err
	}
	var chosen CleanupPreset
	if presetID == "" || presetID == "all" {
		var keys []string
		for _, m := range d.PresetModules() {
			keys = append(keys, m.Key)
		}
		chosen = CleanupPreset{
			ID:     "all",
			Name:   "全部可核对模块",
			NameEn: "All Reviewable Modules",
			Keys:   keys,
		}
	} else {
		all, err := d.Presets()
		if err != nil {
			return PresetReviewReport{}, err
		}
		found := false
		for _, p := range all {
			if p.ID == presetID {
				chosen = p
				found = true
				break
			}
		}
		if !found {
			return PresetReviewReport{}, errors.New("未找到指定的清理方案")
		}
	}

	var specs []presetModuleSpec
	for _, key := range chosen.Keys {
		spec, ok := presetSpecByKey(key)
		if !ok || (spec.meta.MacOnly && runtime.GOOS != "darwin") {
			continue
		}
		specs = append(specs, spec)
	}

	type scanSlot struct {
		spec     presetModuleSpec
		items    []presetScannedItem
		extBytes int64
		extCount int
		warnings int
	}
	slots := make([]scanSlot, len(specs))
	var wg sync.WaitGroup
	for i, spec := range specs {
		slots[i].spec = spec
		wg.Add(1)
		go func(idx int, sp presetModuleSpec) {
			defer wg.Done()
			if sp.meta.Destination == "trash" && sp.scan != nil {
				items, warns, err := sp.scan(ctx, d)
				if err != nil {
					slots[idx].warnings = 1
					return
				}
				slots[idx].items = items
				slots[idx].warnings = warns
			} else if sp.check != nil {
				b, c, err := sp.check(ctx, d)
				if err != nil {
					slots[idx].warnings = 1
					return
				}
				slots[idx].extBytes = b
				slots[idx].extCount = c
			}
		}(i, spec)
	}
	wg.Wait()
	if err := ctx.Err(); err != nil {
		return PresetReviewReport{}, err
	}

	out := PresetReviewReport{
		PresetID:        chosen.ID,
		PresetName:      chosen.Name,
		PresetNameEn:    chosen.NameEn,
		Groups:          []PresetReviewGroup{},
		ExternalModules: []PresetExternalModule{},
	}
	tickets := map[string]presetTicket{}

	for _, slot := range slots {
		out.Warnings += slot.warnings
		m := slot.spec.meta
		if m.Destination == "trash" {
			if len(slot.items) == 0 {
				continue
			}
			sort.Slice(slot.items, func(i, j int) bool {
				if slot.items[i].bytes != slot.items[j].bytes {
					return slot.items[i].bytes > slot.items[j].bytes
				}
				return slot.items[i].path < slot.items[j].path
			})
			grp := PresetReviewGroup{
				Key:     m.Key,
				Title:   m.Title,
				TitleEn: m.TitleEn,
				Items:   make([]PresetReviewItem, 0, len(slot.items)),
			}
			for _, it := range slot.items {
				if slot.spec.limit > 0 && len(grp.Items) >= slot.spec.limit {
					break
				}
				oid := rand.Text()
				if it.level == "" {
					it.level = review
				}
				rev := PresetReviewItem{Level: it.level, Reason: it.reason,
					ID:         oid,
					Module:     m.Key,
					Name:       it.name,
					Subtitle:   it.subtitle,
					Path:       it.path,
					Bytes:      it.bytes,
					ModifiedAt: it.modifiedAt,
				}
				tickets[oid] = presetTicket{module: m.Key, innerID: it.innerID, item: rev}
				grp.Items = append(grp.Items, rev)
				grp.Bytes += it.bytes
			}
			out.TotalBytes += grp.Bytes
			out.TotalCount += len(grp.Items)
			out.Groups = append(out.Groups, grp)
		} else if slot.extBytes > 0 || slot.extCount > 0 {
			note, noteEn := "移入 DiskKite 回收区，请在「安全清理」中单独核对", "Moves to DiskKite Recovery Zone — review separately in Safe Cleanup"
			if m.Destination == "engine" {
				note, noteEn = "由本机容器引擎直接回收（不经过回收站），请在「容器镜像」中核对", "Pruned directly by local container engine (no Trash) — review in Containers"
			}
			out.ExternalModules = append(out.ExternalModules, PresetExternalModule{
				Key:             m.Key,
				Title:           m.Title,
				TitleEn:         m.TitleEn,
				Destination:     m.Destination,
				ActionableBytes: slot.extBytes,
				Count:           slot.extCount,
				TargetView:      m.TargetView,
				TargetMode:      m.TargetMode,
				Note:            note,
				NoteEn:          noteEn,
			})
		}
	}

	sort.Slice(out.Groups, func(i, j int) bool {
		if out.Groups[i].Bytes != out.Groups[j].Bytes {
			return out.Groups[i].Bytes > out.Groups[j].Bytes
		}
		return out.Groups[i].Key < out.Groups[j].Key
	})

	d.presetReview.mu.Lock()
	d.presetReview.presetName = chosen.Name
	d.presetReview.presetNameEn = chosen.NameEn
	d.presetReview.tickets = tickets
	d.presetReview.mu.Unlock()

	return out, nil
}

func confirmPresetClean(ctx context.Context, presetName string, items []PresetReviewItem) (bool, error) {
	parent := confirmationWindow(ctx)
	if parent == nil {
		return false, errors.New("请通过应用窗口确认")
	}
	var lines []string
	var total int64
	byMod := map[string]int{}
	for _, it := range items {
		total += it.Bytes
		byMod[it.Module]++
		lines = append(lines, fmt.Sprintf("%s (%s)", it.Name, it.Path))
	}
	var summaryParts []string
	for _, spec := range presetModuleSpecs() {
		if n := byMod[spec.meta.Key]; n > 0 {
			summaryParts = append(summaryParts, fmt.Sprintf("%s %d 项", spec.meta.Title, n))
		}
	}
	header := fmt.Sprintf("确认按方案「%s」将 %d 项移到系统回收站？", presetName, len(items))
	if presetName == "" {
		header = fmt.Sprintf("确认将所选的 %d 项移到系统回收站？", len(items))
	}
	detail := strings.Join(summaryParts, " · ") + "\n\n" +
		previewDialogLines(lines, 12) +
		fmt.Sprintf("\n\n预计移入 %s。移到系统回收站或废纸篓后，清倒前均可恢复；移入前会对每一项重新核对状态与保护规则。", formatPrettyBytes(total))
	answer, err := mygo.Dialog.Message(mygo.MessageOptions{
		Parent: parent, Title: "DiskKite", Type: mygo.MessageWarning,
		Message: header, Detail: detail,
		Buttons: []string{"取消", "移到系统回收站"}, DefaultButton: 0, CancelButton: 0, DestructiveButtons: []int{1},
	})
	return answer.Button == 1, err
}

func (d *Disk) ExecutePresetClean(ctx context.Context, ids []string) (PresetCleanResult, error) {
	var out PresetCleanResult
	if len(ids) == 0 || len(ids) > 500 {
		return out, errors.New("请勾选 1 至 500 个可清理项")
	}

	s := &d.presetReview
	s.mu.Lock()
	defer s.mu.Unlock()

	seen := map[string]bool{}
	var chosen []presetTicket
	var display []PresetReviewItem
	for _, id := range ids {
		ticket, ok := s.tickets[id]
		if !ok || seen[id] {
			return out, staleFiles
		}
		seen[id] = true
		chosen = append(chosen, ticket)
		display = append(display, ticket.item)
	}

	confirm := s.confirm
	if confirm == nil {
		confirm = confirmPresetClean
	}
	ok, err := confirm(ctx, s.presetName, display)
	if err != nil {
		return out, err
	}
	if !ok {
		return PresetCleanResult{Cancelled: true}, nil
	}
	s.tickets = nil

	grouped := map[string][]string{}
	var order []string
	for _, t := range chosen {
		if _, exists := grouped[t.module]; !exists {
			order = append(order, t.module)
		}
		grouped[t.module] = append(grouped[t.module], t.innerID)
	}

	approvedCtx := withPresetApproved(ctx)
	out.Moved = []string{}
	out.Skipped = []string{}
	out.Modules = []PresetModuleOutcome{}

	for _, modKey := range order {
		spec, ok := presetSpecByKey(modKey)
		if !ok || spec.trash == nil {
			continue
		}
		res, err := spec.trash(approvedCtx, d, grouped[modKey])
		if err != nil {
			// Record remaining items as skipped so partial successes are preserved clearly.
			for _, t := range chosen {
				if t.module == modKey {
					out.Skipped = append(out.Skipped, t.item.Path)
				}
			}
			continue
		}
		out.Moved = append(out.Moved, res.Moved...)
		out.Skipped = append(out.Skipped, res.Skipped...)
		out.Bytes += res.Bytes
		out.Modules = append(out.Modules, PresetModuleOutcome{
			Key:     spec.meta.Key,
			Title:   spec.meta.Title,
			TitleEn: spec.meta.TitleEn,
			Moved:   len(res.Moved),
			Skipped: len(res.Skipped),
			Bytes:   res.Bytes,
		})
	}
	return out, nil
}
