package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unicode"

	"github.com/egoist/mygo"
	"golang.org/x/sys/unix"
)

type UninstallReview struct {
	Name     string `json:"name"`
	BundleID string `json:"bundleID"`
	Items    []Item `json:"items"`
	Note     string `json:"note"`
}

type uninstallPlan struct {
	UninstallReview
	stamps map[string]string
}

type UninstallResult struct {
	Cancelled bool     `json:"cancelled"`
	Moved     []string `json:"moved"`
	Skipped   []string `json:"skipped"`
	Bytes     int64    `json:"bytes"`
}

// Only the app itself may be removed on the strength of its location.
// A self-declared identifier alone is insufficient to claim user data.
func verifySigner(ctx context.Context, app, id string) bool {
	requirement := "identifier \"" + id + "\" and anchor apple generic"
	return exec.CommandContext(ctx, "/usr/bin/codesign", "--verify", "--strict", "-R="+requirement, app).Run() == nil
}

func (d *Disk) uninstallIdentity(ctx context.Context, app string) (string, []Location, error) {
	if err := ctx.Err(); err != nil {
		return "", nil, err
	}
	apps := d.Applications()
	for _, loc := range apps {
		if loc.Path != app {
			continue
		}
		id := appIdentifier(ctx, app)
		lower := strings.ToLower(id)
		if id == "" || lower == "com.apple" || strings.HasPrefix(lower, "com.apple.") || lower == "io.github.zkevindev.diskkite" ||
			strings.EqualFold(loc.Name, "DiskKite") || strings.IndexFunc(loc.Name, unicode.IsControl) >= 0 {
			return "", nil, errors.New("系统应用、DiskKite 自身或无法核实标识的应用不支持卸载。")
		}
		// A .app suffix and a property list alone do not establish an application.
		name := bundleValue(ctx, app, "CFBundleExecutable")
		path := filepath.Join(app, "Contents", "MacOS", name)
		if name == "" || filepath.Base(name) != name || localDirectory(filepath.Dir(path), d.device) != nil {
			return "", nil, errSelection
		}
		if st, err := os.Lstat(path); err != nil || !st.Mode().IsRegular() || st.Mode().Perm()&0111 == 0 {
			return "", nil, errors.New("应用包缺少可执行文件，请在访达中核对。")
		}
		return id, apps, nil
	}
	return "", nil, errSelection
}

func (d *Disk) relatedFilesNote(ctx context.Context, app, id string, apps []Location) string {
	if !d.verifySigner(ctx, app, id) {
		return "无法验证应用签名和标识，仅允许移走应用本体。"
	}
	for _, other := range apps {
		if ctx.Err() != nil {
			return "核对已取消"
		}
		if other.Path != app && strings.EqualFold(appIdentifier(ctx, other.Path), id) {
			return "另一个已安装的应用使用相同标识，保留全部关联文件。"
		}
	}
	return ""
}

func uninstallTargets(home, app, id string) []Item {
	lib := filepath.Join(home, "Library")
	return []Item{
		{Kind: "binary", Name: "应用本体", Path: app},
		{Kind: "cache", Name: "应用缓存", Path: filepath.Join(lib, "Caches", id)},
		{Kind: "log", Name: "应用日志", Path: filepath.Join(lib, "Logs", id)},
		{Kind: "preferences", Name: "偏好设置", Path: filepath.Join(lib, "Preferences", id+".plist"), Impact: "移走后可能重置设置"},
	}
}

// Compare the full tree's names and metadata, including nested modifications
// that don't affect the top-level directory timestamp. Never follow links.
func (d *Disk) uninstallStamp(ctx context.Context, item Item) (string, int64, error) {
	parent := filepath.Dir(item.Path)
	if localDirectory(parent, d.device) != nil || unix.Access(parent, unix.W_OK|unix.X_OK) != nil {
		return "", 0, errSelection
	}
	var dir unix.Stat_t
	if unix.Lstat(parent, &dir) != nil || dir.Mode&0002 != 0 || (dir.Uid != uint32(os.Getuid()) && !(parent == "/Applications" && dir.Uid == 0)) {
		return "", 0, errSelection
	}
	h := sha256.New()
	fmt.Fprintln(h, dir.Ino)
	var total int64
	visit := func(path string, info fs.FileInfo) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		st := info.Sys().(*syscall.Stat_t)
		binary := item.Kind == "binary" || item.Kind == "version"
		if item.Kind == "version" && strings.EqualFold(info.Name(), ".git") {
			return errSelection
		}
		if st.Dev != d.device || (st.Uid != uint32(os.Getuid()) && !(binary && st.Uid == 0)) {
			return errSelection
		}
		if path == "." && (info.IsDir() != (item.Kind != "preferences") || info.Mode()&os.ModeSymlink != 0) {
			return errSelection
		}
		switch {
		case info.Mode()&os.ModeSymlink != 0:
			// Frameworks commonly include internal links. Their targets are not visited.
			if !binary {
				return errSelection
			}
		case info.IsDir():
			if info.Mode().Perm()&0002 != 0 || (!binary && info.Name() == ".git") {
				return errSelection
			}
		case info.Mode().IsRegular():
			if !binary && (st.Nlink != 1 || info.Mode().Perm()&0111 != 0) {
				return errSelection
			}
		default:
			return errSelection
		}
		fmt.Fprintf(h, "%q %d %d %d %d %v\n", path, st.Ino, st.Mode, st.Size, st.Blocks, st.Ctimespec)
		total += st.Blocks * 512
		return nil
	}
	info, err := os.Lstat(item.Path)
	if err != nil {
		return "", 0, err
	}
	if err = visit(".", info); err != nil {
		return "", 0, err
	}
	if info.IsDir() {
		root, err := os.OpenRoot(item.Path)
		if err != nil {
			return "", 0, err
		}
		defer root.Close()
		err = fs.WalkDir(root.FS(), ".", func(path string, e fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			entry, err := e.Info()
			if err != nil {
				return err
			}
			if path == "." {
				if !os.SameFile(info, entry) {
					return errSelection
				}
				return nil
			}
			return visit(path, entry)
		})
		if err != nil {
			return "", 0, err
		}
	}
	return string(h.Sum(nil)), total, nil
}

func (d *Disk) PreviewUninstall(ctx context.Context, app string) (UninstallReview, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.review.uninstall = nil
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	id, apps, err := d.uninstallIdentity(ctx, app)
	if err != nil {
		return UninstallReview{}, err
	}
	opened, err := openPaths(ctx)
	if err != nil {
		return UninstallReview{}, err
	}
	if inUse(opened, app) {
		return UninstallReview{}, errors.New("应用正在使用，请完全退出后重试。")
	}
	p := &uninstallPlan{stamps: map[string]string{}}
	p.Name = strings.TrimSuffix(filepath.Base(app), ".app")
	p.BundleID = id
	p.Note = d.relatedFilesNote(ctx, app, id, apps)
	for i, item := range uninstallTargets(d.home, app, id) {
		if i > 0 && p.Note != "" {
			break
		}
		if _, err := os.Lstat(item.Path); i > 0 && os.IsNotExist(err) {
			continue
		}
		stamp, bytes, err := d.uninstallStamp(ctx, item)
		switch {
		case ctx.Err() != nil:
			return UninstallReview{}, ctx.Err()
		case err != nil && i == 0:
			return UninstallReview{}, errors.New("无法核实应用包或没有移动权限，请在访达中检查。")
		case err != nil:
			item.Blocked = "无法核实权限、类型或链接，已保留"
		case inUse(opened, item.Path):
			item.Blocked = "正在使用，已保留"
		default:
			item.Bytes = bytes
			item.ID = rand.Text()
			p.stamps[item.ID] = stamp
		}
		p.Items = append(p.Items, item)
	}
	d.review.uninstall = p
	return p.UninstallReview, nil
}

func confirmUninstall(ctx context.Context, items []Item) (bool, error) {
	parent := confirmationWindow(ctx)
	if parent == nil {
		return false, errors.New("请通过应用窗口确认卸载")
	}
	var lines []string
	for _, item := range items {
		lines = append(lines, item.Path)
	}
	answer, err := mygo.Dialog.Message(mygo.MessageOptions{
		Parent: parent, Title: "DiskKite", Type: mygo.MessageWarning,
		Message: "卸载「" + filepath.Base(items[0].Path) + "」？",
		Detail:  strings.Join(lines, "\n") + "\n\n仅将以上项目移到系统废纸篓。移走偏好设置可能重置应用配置。请在清倒前核对。",
		Buttons: []string{"取消", "移到废纸篓"}, DefaultButton: 0, CancelButton: 0, DestructiveButtons: []int{1},
	})
	return answer.Button == 1, err
}

// The app must be explicitly selected and moved first. Never remove its
// related files if macOS refuses to trash the bundle.
func (d *Disk) Uninstall(ctx context.Context, ids []string) (UninstallResult, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	var result UninstallResult
	p := d.review.uninstall
	if p == nil || len(ids) == 0 || len(ids) > len(p.Items) {
		return result, errSelection
	}
	chosen := map[string]bool{}
	for _, id := range ids {
		if p.stamps[id] == "" || chosen[id] {
			return result, errSelection
		}
		chosen[id] = true
	}
	if !chosen[p.Items[0].ID] {
		return result, errSelection
	}
	var items []Item
	for _, item := range p.Items {
		if chosen[item.ID] {
			items = append(items, item)
		}
	}
	ok, err := d.confirmUninstall(ctx, items)
	if err != nil {
		return result, err
	}
	if !ok {
		return UninstallResult{Cancelled: true}, nil
	}
	d.review.invalidate()
	if !d.moving.CompareAndSwap(false, true) {
		return result, errors.New("另一项操作正在进行")
	}
	defer d.moving.Store(false)
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	app := items[0].Path
	id, apps, err := d.uninstallIdentity(ctx, app)
	if err != nil || id != p.BundleID || (len(items) > 1 && d.relatedFilesNote(ctx, app, id, apps) != "") {
		return result, errSelection
	}
	matches := func(item Item) bool {
		stamp, _, err := d.uninstallStamp(ctx, item)
		return err == nil && stamp == p.stamps[item.ID]
	}
	// Check the app last so the related trees cannot delay the bundle check.
	for _, item := range items[1:] {
		if !matches(item) {
			return result, errSelection
		}
	}
	opened, err := openPaths(ctx)
	if err != nil {
		return result, err
	}
	for _, item := range items {
		if inUse(opened, item.Path) {
			return result, errors.New("应用或所选文件正在使用，已停止卸载。")
		}
	}
	if !matches(items[0]) {
		return result, errSelection
	}
	if err = ctx.Err(); err != nil {
		return result, err
	}
	if err = d.trash(app); err != nil {
		return result, fmt.Errorf("应用未能移到废纸篓，关联文件已保留。%w", err)
	}
	d.plans = nil
	result.Moved = []string{app}
	result.Bytes = items[0].Bytes
	result.Skipped = []string{}
	for _, item := range items[1:] {
		if !matches(item) || ctx.Err() != nil || d.trash(item.Path) != nil {
			result.Skipped = append(result.Skipped, item.Path)
			continue
		}
		result.Moved = append(result.Moved, item.Path)
		result.Bytes += item.Bytes
	}
	return result, nil
}
