package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"golang.org/x/sys/unix"
)

type TrashReceipt struct {
	Cancelled   bool   `json:"cancelled"`
	Moved       int    `json:"moved"`
	Bytes       int64  `json:"bytes"`
	Skipped     int    `json:"skipped"`
	Folder      string `json:"folder"`
	Warning     string `json:"warning"`
	CompletedAt int64  `json:"completedAt"`
}

var errSelection = errors.New("选择已失效，请重新分析后勾选")

// Callers can request a manifest for rows from the latest analysis. File
// locations and identities used by TrashSelected stay under Go's control.
func (d *Disk) PreviewTrash(rows []string) ([]trashFile, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if len(rows) == 0 {
		return nil, errSelection
	}
	var files []trashFile
	// A request belongs to one view. Mixing types and rows could select the same file twice.
	byType := len(d.review.types[rows[0]]) != 0
	seen := map[string]bool{}
	for _, id := range rows {
		if seen[id] {
			return nil, errSelection
		}
		seen[id] = true
		if byType {
			group := d.review.types[id]
			if len(group) == 0 {
				return nil, errSelection
			}
			for _, f := range group {
				files = append(files, *f)
			}
		} else {
			batch := d.review.rows[id]
			if len(batch) == 0 {
				return nil, errSelection
			}
			files = append(files, batch...)
		}
	}
	return files, nil
}

func confirmTrash(ctx context.Context, files []trashFile) (bool, error) {
	parent := confirmationWindow(ctx)
	if parent == nil {
		return false, errors.New("请通过应用窗口确认")
	}
	var paths []string
	var total int64
	for i, f := range files {
		if i < 4 {
			paths = append(paths, f.Path)
		}
		total += f.Bytes
	}
	if len(files) > 4 {
		paths = append(paths, fmt.Sprintf("另有 %d 个已勾选文件", len(files)-4))
	}
	answer, err := mygo.Dialog.Message(mygo.MessageOptions{
		Parent: parent, Title: "DiskKite", Type: mygo.MessageWarning,
		Message: fmt.Sprintf("将 %d 个文件移到废纸篓？", len(files)),
		Detail:  strings.Join(paths, "\n") + fmt.Sprintf("\n\n共 %.2f MiB。仅移动已勾选文件，保留原目录。文件按原路径分组保存，清倒废纸篓后才会释放空间。", float64(total)/(1<<20)),
		Buttons: []string{"取消", "移到废纸篓"}, DefaultButton: 0, CancelButton: 0, DestructiveButtons: []int{1},
	})
	return answer.Button == 1, err
}

// Use a fresh, private folder for each action. Moving a folder from the
// original scan could include newly created files or private siblings.
func (d *Disk) newBatch() (string, error) {
	dir := filepath.Dir(cleanupMarker(d.home))
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	if _, err := ownedDir(dir, d.device); err != nil {
		return "", err
	}
	return os.MkdirTemp(dir, "DiskKite-"+time.Now().Format("2006-01-02-150405")+"-")
}

func openDirFD(path string) (int, error) {
	return unix.Open(path, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_CLOEXEC|unix.O_NOFOLLOW_ANY, 0)
}

func (d *Disk) transfer(f trashFile, batch string, restore bool) error {
	parent, err := d.safeParent(f.Path)
	if err != nil || parent != f.parent {
		return errSelection
	}
	dir, name := filepath.Split(f.Path)
	fd, err := openDirFD(filepath.Clean(dir))
	if err != nil {
		return err
	}
	defer unix.Close(fd)
	var st unix.Stat_t
	if unix.Fstat(fd, &st) != nil || st.Ino != f.parent || st.Dev != d.device {
		return errSelection
	}

	rel, err := filepath.Rel(d.home, f.Path)
	if err != nil || !filepath.IsLocal(rel) {
		return errSelection
	}
	dest := filepath.Join(batch, filepath.Dir(rel))
	if !restore {
		if err := os.MkdirAll(dest, 0700); err != nil {
			return err
		}
	}
	out, err := openDirFD(dest)
	if err != nil {
		return err
	}
	defer unix.Close(out)
	source, target := fd, out
	if restore {
		source, target = out, fd
	}
	if err := unix.Fstatat(source, name, &st, unix.AT_SYMLINK_NOFOLLOW); err != nil {
		return err
	}
	if !safeRegular(&st, d.device) || st.Ino != f.inode || (!restore && st.Ctim != f.changed) {
		return errSelection
	}
	if err := unix.RenameatxNp(source, name, target, name, unix.RENAME_EXCL); err != nil {
		return err
	}
	if unix.Fstatat(target, name, &st, unix.AT_SYMLINK_NOFOLLOW) != nil || st.Ino != f.inode || !safeRegular(&st, d.device) {
		if err := unix.RenameatxNp(target, name, source, name, unix.RENAME_EXCL); err != nil {
			return fmt.Errorf("%w: %v", errRecovery, err)
		}
		return errSelection
	}
	return nil
}

var errRecovery = errors.New("请检查暂存目录")

// Only remove empty folders known to have been created for this operation.
func clearEmptyBatch(home, batch string, files []trashFile) {
	for _, f := range files {
		rel, err := filepath.Rel(home, f.Path)
		if err != nil || !filepath.IsLocal(rel) {
			continue
		}
		for dir := filepath.Join(batch, filepath.Dir(rel)); dir != batch; dir = filepath.Dir(dir) {
			if err := unix.Rmdir(dir); err != nil {
				break
			}
		}
	}
	_ = unix.Rmdir(batch)
}

func (d *Disk) TrashSelected(ctx context.Context, ids []string) (TrashReceipt, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	var receipt TrashReceipt
	if len(ids) == 0 {
		return receipt, errSelection
	}
	byID := map[string]trashFile{}
	for _, batch := range d.review.rows {
		for _, file := range batch {
			byID[file.ID] = file
		}
	}
	files := make([]trashFile, 0, len(ids))
	seen := map[uint64]bool{}
	for _, id := range ids {
		f, ok := byID[id]
		if !ok || seen[f.inode] {
			return receipt, errSelection
		}
		seen[f.inode] = true
		files = append(files, f)
	}
	ok, err := d.confirmTrash(ctx, files)
	if err != nil {
		return receipt, err
	}
	if !ok {
		return TrashReceipt{Cancelled: true}, nil
	}

	d.review.invalidate()
	opened, err := openSet(ctx)
	if err != nil {
		return receipt, err
	}
	if !d.moving.CompareAndSwap(false, true) {
		return receipt, errors.New("另一项操作正在进行")
	}
	defer d.moving.Store(false)
	batch, err := d.newBatch()
	if err != nil {
		return receipt, err
	}
	moved := make([]trashFile, 0, len(files))
	for _, f := range files {
		if err = ctx.Err(); err != nil {
			break
		}
		if f.busy(opened) {
			continue
		}
		moveErr := d.transfer(f, batch, false)
		if errors.Is(moveErr, errRecovery) {
			err = moveErr
			break
		}
		if moveErr != nil {
			continue
		}
		moved = append(moved, f)
		receipt.Bytes += f.Bytes
	}
	receipt.Skipped = len(files) - len(moved)
	if err == nil {
		err = ctx.Err()
	}
	if err == nil && len(moved) > 0 {
		err = d.trash(batch)
	}
	if err != nil {
		restored := !errors.Is(err, errRecovery)
		for _, f := range moved {
			if d.transfer(f, batch, true) != nil {
				restored = false
			}
		}
		if !restored {
			return TrashReceipt{}, fmt.Errorf("操作未完成，部分文件留在 %s，请手动检查。%w", batch, err)
		}
		clearEmptyBatch(d.home, batch, files)
		return TrashReceipt{}, fmt.Errorf("未能移到废纸篓，文件已保留在原位置。%w", err)
	}
	if len(moved) == 0 {
		clearEmptyBatch(d.home, batch, files)
	} else {
		receipt.Moved = len(moved)
		receipt.Folder = filepath.Base(batch)
		if recordCleanup(d.home, d.device) != nil {
			receipt.Warning = "未能保存上次清理时间"
		}
		d.plans = nil
	}
	receipt.CompletedAt = time.Now().UnixMilli()
	return receipt, nil
}
