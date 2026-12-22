//go:build darwin

package main

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	"github.com/zkevindev/DiskKite/internal/scan"
	"golang.org/x/sys/unix"
)

type DedupResult struct {
	Cancelled bool     `json:"cancelled"`
	Cloned    []string `json:"cloned"`
	Skipped   []string `json:"skipped"`
	Bytes     int64    `json:"bytes"`
	Warning   string   `json:"warning,omitempty"`
}

func confirmCloneDuplicates(ctx context.Context, files []cacheTicket) (bool, error) {
	parent := mygo.CallerWindow(ctx)
	if parent == nil {
		return false, errors.New("请通过应用窗口确认")
	}
	var lines []string
	var total int64
	for i, f := range files {
		if i < 8 {
			lines = append(lines, f.row.Path)
		}
		total += f.row.Bytes
	}
	if len(files) > 8 {
		lines = append(lines, fmt.Sprintf("… 以及另外 %d 个重复副本", len(files)-8))
	}
	answer, err := mygo.Dialog.Message(mygo.MessageOptions{
		Parent: parent, Title: "DiskKite", Type: mygo.MessageInfo,
		Message: fmt.Sprintf("对 %d 个重复文件执行 APFS 无损去重？", len(files)),
		Detail: strings.Join(lines, "\n") +
			fmt.Sprintf("\n\n预计释放 %.1f MiB 磁盘块。所有文件路径和内容都会完整保留，仅通过 APFS Copy-on-Write 共享底层数据块；之后任意一方修改时系统会自动独立写入。", float64(total)/(1<<20)),
		Buttons: []string{"取消", "无损去重"}, DefaultButton: 0, CancelButton: 0,
	})
	return answer.Button == 1, err
}

// cloneFileAPFS atomically replaces targetPath with an APFS Copy-on-Write clone
// of keeperPath while preserving permissions and timestamps.
func cloneFileAPFS(keeperPath, targetPath string) error {
	var stKeep, stTarget unix.Stat_t
	if err := unix.Lstat(keeperPath, &stKeep); err != nil {
		return err
	}
	if err := unix.Lstat(targetPath, &stTarget); err != nil {
		return err
	}
	if stKeep.Dev != stTarget.Dev {
		return errors.New("跨卷文件不支持 APFS 无损克隆")
	}
	if stKeep.Ino == stTarget.Ino {
		return errors.New("同一文件无需重复合并")
	}
	targetInfo, err := os.Lstat(targetPath)
	if err != nil || !targetInfo.Mode().IsRegular() {
		return errors.New("目标不是普通文件")
	}
	dir := filepath.Dir(targetPath)
	tmp := filepath.Join(dir, ".diskkite-clone-"+rand.Text())
	if err := unix.Clonefile(keeperPath, tmp, unix.CLONE_NOFOLLOW); err != nil {
		return err
	}
	cleanupTmp := true
	defer func() {
		if cleanupTmp {
			_ = os.Remove(tmp)
		}
	}()
	_ = os.Chmod(tmp, targetInfo.Mode().Perm())
	_ = os.Chtimes(tmp, targetInfo.ModTime(), targetInfo.ModTime())
	if err := os.Rename(tmp, targetPath); err != nil {
		return err
	}
	cleanupTmp = false
	return nil
}

// CloneDuplicates performs APFS Copy-on-Write lossless deduplication on verified
// duplicate copy selections: every path remains on disk, while duplicate data
// blocks are immediately freed.
func (d *Disk) CloneDuplicates(ctx context.Context, picks []CopySelection) (DedupResult, error) {
	s := &d.files
	s.mu.Lock()
	defer s.mu.Unlock()
	var out DedupResult
	if len(picks) == 0 || len(picks) > maxFiles {
		return out, staleFiles
	}
	seen := map[string]bool{}
	chosen := map[int]string{}
	var files []cacheTicket
	var keepers []copyTicket
	for _, pick := range picks {
		a, ok := s.copies[pick.ID]
		b, found := s.copies[pick.Keep]
		if !ok || !found || seen[pick.ID] || pick.ID == pick.Keep || a.group != b.group || a.digest != b.digest || a.file.record.File.Inode == b.file.record.File.Inode {
			return out, staleFiles
		}
		if prev, ok := chosen[a.group]; ok && prev != pick.Keep {
			return out, staleFiles
		}
		seen[pick.ID] = true
		chosen[a.group] = pick.Keep
		files = append(files, a.file)
		keepers = append(keepers, b)
	}
	confirm := d.dedupConfirm
	if confirm == nil {
		confirm = confirmCloneDuplicates
	}
	ok, err := confirm(ctx, files)
	if err != nil {
		return out, err
	}
	if !ok {
		return DedupResult{Cancelled: true}, nil
	}
	s.copies = nil
	if !d.moving.CompareAndSwap(false, true) {
		return out, errors.New("另一项操作正在进行")
	}
	defer d.moving.Store(false)

	busy, err := busyFiles(ctx)
	if err != nil {
		return out, err
	}
	protected := d.protectedChecker()
	out.Cloned = []string{}
	out.Skipped = []string{}
	for i, src := range files {
		keeper := keepers[i]
		if ctx.Err() != nil || (protected != nil && protected(src.row.Path)) {
			out.Skipped = append(out.Skipped, src.row.Path)
			continue
		}
		if !d.verifyPair(ctx, src, keeper, busy) {
			out.Skipped = append(out.Skipped, src.row.Path)
			continue
		}
		if scan.CheckPath(src.row.Path) != nil || scan.CheckPath(keeper.file.row.Path) != nil {
			out.Skipped = append(out.Skipped, src.row.Path)
			continue
		}
		if err := cloneFileAPFS(keeper.file.row.Path, src.row.Path); err != nil {
			if out.Warning == "" {
				out.Warning = err.Error()
			}
			out.Skipped = append(out.Skipped, src.row.Path)
			continue
		}
		out.Cloned = append(out.Cloned, src.row.Path)
		out.Bytes += src.row.Bytes
	}
	if len(out.Cloned) > 0 {
		d.recordLedger("duplicates", "clone", len(out.Cloned), out.Bytes, fmt.Sprintf("APFS 无损去重 %d 个重复副本", len(out.Cloned)))
	}
	return out, nil
}
