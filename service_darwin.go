package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	"golang.org/x/sys/unix"
)

type Disk struct {
	versions         versionState
	ports            portState
	worktrees        worktreeState
	aiModels         aiModelState
	xcode            xcodeState
	containers       containerState
	hidden           hiddenState
	residuals        residualState
	ideCaches        ideCacheState
	toolchains       toolchainState
	appCaches        appCacheState
	installers       installerState
	archives         archiveState
	sysHealth        sysHealthState
	volumes          volumeState
	presetReview     presetReviewState
	growthPaths      map[string]bool
	growthChoice     folderChoice
	projects         projectState
	duplicateChoice  folderChoice
	files            fileState
	largeChoice      folderChoice
	choice           folderChoice
	home, temp       string
	device           int32
	mu               sync.Mutex
	generation       int
	plans            map[string]*candidate
	confirm          func(context.Context, []Item) (bool, error)
	review           reviewState
	moving           atomic.Bool
	confirmUninstall func(context.Context, []Item) (bool, error)
	verifySigner     func(context.Context, string, string) bool
	confirmTrash     func(context.Context, []trashFile) (bool, error)
	trash            func(string) error
	dedupConfirm     func(context.Context, []cacheTicket) (bool, error)
}

type Receipt struct {
	Cancelled   bool      `json:"cancelled"`
	Before      Volume    `json:"before"`
	After       Volume    `json:"after"`
	Results     []Outcome `json:"results"`
	Warning     string    `json:"warning"`
	CompletedAt int64     `json:"completedAt"`
}

// Only a successful cleanup creates a marker. Its mtime is the sole record.
// Scans never create files or store scanned names or paths.
func cleanupMarker(home string) string {
	return filepath.Join(home, "Library/Application Support/DiskKite/last-cleanup")
}

func lastCleanup(home string) int64 {
	info, err := os.Lstat(cleanupMarker(home))
	if err != nil || !info.Mode().IsRegular() {
		return 0
	}
	return info.ModTime().UnixMilli()
}

func recordCleanup(home string, device int32) error {
	marker := cleanupMarker(home)
	dir := filepath.Dir(marker)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	if _, err := ownedDir(dir, device); err != nil {
		return err
	}
	file, err := os.CreateTemp(dir, ".cleanup-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	if err := file.Close(); err != nil {
		return err
	}
	return os.Rename(file.Name(), marker)
}

func newDisk() (*Disk, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	var st unix.Stat_t
	if err := unix.Stat(dataVolume, &st); err != nil {
		return nil, err
	}
	return &Disk{home: home, temp: "/private/tmp", device: st.Dev, confirm: confirmCleanup,
		confirmUninstall: confirmUninstall, verifySigner: verifySigner,
		confirmTrash: confirmTrash, trash: mygo.Shell.TrashItem}, nil
}

func (d *Disk) Volume() (Volume, error) { return readVolume() }
func (d *Disk) Locations() []Location   { return locations(d.home) }

func (d *Disk) Analyze(ctx context.Context, index int, relative string) (Breakdown, error) {
	version := d.beginReview()
	roots := d.Locations()
	if index < 0 || index >= len(roots) {
		return Breakdown{}, errors.New("无效目录")
	}
	path, err := resolve(roots[index].Path, relative)
	if err != nil {
		return Breakdown{}, err
	}
	result, err := analyze(ctx, Location{Path: path}, d.device)
	if err != nil {
		return Breakdown{}, err
	}
	return d.assess(ctx, version, result)
}

func (d *Disk) resetReview() { d.beginReview() }

func (d *Disk) cachePath(path string) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, plan := range d.plans {
		if plan.Path == path && plan.Kind != "docker" {
			return true
		}
	}
	return false
}

func (d *Disk) Scan(ctx context.Context) (Report, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.generation++
	d.plans = nil
	items, skipped := cacheLocations(ctx, d.home, d.temp, d.device)
	report := Report{Skipped: skipped}
	plans := make(map[string]*candidate)
	engine := make(chan Item, 1)
	go func() { engine <- buildCache(ctx, filepath.Join(d.home, ".orbstack/run/docker.sock")) }()
	add := func(plan *candidate) {
		plan.ID = fmt.Sprintf("%d-%d", d.generation, len(plans))
		plans[plan.ID] = plan
		report.Items = append(report.Items, plan.Item)
	}
	hasTemp := false
	for _, item := range items {
		if ctx.Err() != nil {
			return Report{}, ctx.Err()
		}
		plan, err := inspectCache(ctx, item, d.device)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			plan = &candidate{Item: item}
			plan.Blocked = err.Error()
		}
		if item.Kind == "temp" {
			if plan.Bytes == 0 && plan.Blocked == "" {
				continue
			}
			hasTemp = true
		}
		add(plan)
	}
	if !hasTemp {
		add(&candidate{Item: Item{Kind: "temp", Name: "Go 临时构建缓存", Path: d.temp,
			Impact: "检查临时目录前两层中带 Go 标记的构建缓存。"}})
	}
	add(&candidate{Item: <-engine})
	opened, checkErr := openPaths(ctx)
	apps := processSnapshot(ctx)
	for index := range report.Items {
		item := &report.Items[index]
		if item.Kind == "docker" || item.Bytes == 0 {
			continue
		}
		if checkErr != nil {
			item.Blocked = checkErr.Error()
		} else if apps == nil {
			item.Blocked = "运行状态未核实"
		} else if apps.active(item.Kind) {
			item.Blocked = "退出应用或结束任务后重新扫描"
		} else if inUse(opened, item.Path) {
			item.Blocked = "文件正在使用，关闭相关任务后再扫描"
		}
		plans[item.ID].Blocked = item.Blocked
	}
	if ctx.Err() != nil {
		return Report{}, ctx.Err()
	}
	sort.SliceStable(report.Items, func(i, j int) bool { return report.Items[i].Bytes > report.Items[j].Bytes })
	volume, err := readVolume()
	if err != nil {
		return Report{}, err
	}
	report.Volume = volume
	report.ScannedAt = time.Now().UnixMilli()
	report.LastCleanedAt = lastCleanup(d.home)
	d.plans = plans
	return report, nil
}

func confirmCleanup(ctx context.Context, items []Item) (bool, error) {
	parent := confirmationWindow(ctx)
	if parent == nil {
		return false, errors.New("请通过应用窗口确认清理")
	}
	var lines []string
	var bytes int64
	for _, item := range items {
		lines = append(lines, item.Name+" · "+item.Path)
		bytes += item.Bytes
	}
	answer, err := mygo.Dialog.Message(mygo.MessageOptions{
		Parent: parent, Title: "DiskKite", Type: mygo.MessageWarning,
		Message: fmt.Sprintf("清理选中的 %d 项缓存？", len(items)),
		Detail: strings.Join(lines, "\n") +
			fmt.Sprintf("\n\n预计可清理 %.1f MiB。文件将直接删除，后续使用时可能需要重新构建或下载。", float64(bytes)/(1<<20)),
		Buttons: []string{"取消", "清理缓存"}, DefaultButton: 0, CancelButton: 0, DestructiveButtons: []int{1},
	})
	return answer.Button == 1, err
}

func (d *Disk) Clean(ctx context.Context, ids []string) (Receipt, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	var receipt Receipt
	if len(ids) == 0 {
		return receipt, errors.New("请先选择缓存")
	}
	seen := make(map[string]bool)
	var selected []Item
	for _, id := range ids {
		plan := d.plans[id]
		if plan == nil || seen[id] || plan.Blocked != "" || plan.Bytes <= 0 {
			return receipt, errors.New("选择已失效，请重新扫描")
		}
		selected = append(selected, plan.Item)
		seen[id] = true
	}
	confirmed, err := d.confirm(ctx, selected)
	if err != nil {
		return receipt, err
	}
	if !confirmed {
		return Receipt{Cancelled: true}, nil
	}
	opened, checkErr := openPaths(ctx)
	receipt.Before, err = readVolume()
	if err != nil {
		return receipt, err
	}
	plans := d.plans
	d.plans = nil
	d.review.invalidate()
	apps := processSnapshot(ctx)
	changed := false
	for _, item := range selected {
		plan := plans[item.ID]
		outcome := Outcome{Name: item.Name}
		switch {
		case ctx.Err() != nil:
			outcome.Detail, outcome.Incomplete = "操作已中断", true
		case item.Kind == "docker":
			amount, err := pruneBuildCache(ctx, item.Path)
			if err != nil {
				outcome.Detail, outcome.Incomplete = err.Error(), true
			} else {
				outcome.Detail = fmt.Sprintf("引擎已回收 %.1f MiB", float64(amount)/(1<<20))
				changed = changed || amount > 0
			}
		case checkErr != nil:
			outcome.Detail, outcome.Incomplete = checkErr.Error(), true
		case apps == nil || apps.active(item.Kind):
			outcome.Detail, outcome.Incomplete = "工具运行中或状态未知，已跳过", true
		case inUse(opened, item.Path):
			outcome.Detail, outcome.Incomplete = "检测到正在使用的文件，已跳过", true
		default:
			removed, err := removeCache(ctx, plan, d.device)
			changed = changed || removed > 0
			outcome.Detail = fmt.Sprintf("已清理 %d 个文件", removed)
			if err != nil {
				outcome.Detail += "，" + err.Error()
				outcome.Incomplete = true
			} else if removed < item.Count {
				outcome.Detail += fmt.Sprintf("，跳过 %d 个已变化的文件", item.Count-removed)
				outcome.Incomplete = true
			}
		}
		receipt.Results = append(receipt.Results, outcome)
	}
	receipt.After, err = readVolume()
	if err != nil {
		receipt.Warning = "清理后容量读取失败，请重新扫描"
	}
	if changed && recordCleanup(d.home, d.device) != nil {
		receipt.Warning = strings.TrimSpace(receipt.Warning + " 未能保存上次清理时间")
	}
	if changed {
		var freed int64
		if receipt.After.Available > receipt.Before.Available {
			freed = int64(receipt.After.Available - receipt.Before.Available)
		}
		d.recordLedger("caches", "cache", len(selected), freed, fmt.Sprintf("清理 %d 项工具缓存", len(selected)))
	}
	receipt.CompletedAt = time.Now().UnixMilli()
	return receipt, nil
}
