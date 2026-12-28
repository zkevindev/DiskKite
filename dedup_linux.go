//go:build linux

package main

import (
	"crypto/rand"
	"errors"
	"os"
	"path/filepath"

	"golang.org/x/sys/unix"
)

// cloneFileCoW atomically replaces targetPath with a reflink Copy-on-Write clone
// of keeperPath on Linux filesystems that support FICLONE (Btrfs, XFS reflink, bcachefs).
func cloneFileCoW(keeperPath, targetPath string) error {
	var stKeep, stTarget unix.Stat_t
	if err := unix.Lstat(keeperPath, &stKeep); err != nil {
		return err
	}
	if err := unix.Lstat(targetPath, &stTarget); err != nil {
		return err
	}
	if stKeep.Dev != stTarget.Dev {
		return errors.New("跨卷文件不支持 CoW 无损克隆")
	}
	if stKeep.Ino == stTarget.Ino {
		return errors.New("同一文件无需重复合并")
	}
	targetInfo, err := os.Lstat(targetPath)
	if err != nil || !targetInfo.Mode().IsRegular() {
		return errors.New("目标不是普通文件")
	}

	srcFD, err := unix.Open(keeperPath, unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return err
	}
	defer unix.Close(srcFD)

	dir := filepath.Dir(targetPath)
	tmp := filepath.Join(dir, ".diskkite-clone-"+rand.Text())
	dstFile, err := os.OpenFile(tmp, os.O_RDWR|os.O_CREATE|os.O_EXCL, targetInfo.Mode().Perm())
	if err != nil {
		return err
	}
	cleanupTmp := true
	defer func() {
		if cleanupTmp {
			_ = os.Remove(tmp)
		}
	}()

	cloneErr := unix.IoctlFileClone(int(dstFile.Fd()), srcFD)
	closeErr := dstFile.Close()
	if cloneErr != nil {
		if errors.Is(cloneErr, unix.EOPNOTSUPP) || errors.Is(cloneErr, unix.EXDEV) || errors.Is(cloneErr, unix.EINVAL) {
			return errors.New("当前文件系统不支持 CoW 无损克隆（需要 Btrfs 或启用 reflink 的 XFS）")
		}
		return cloneErr
	}
	if closeErr != nil {
		return closeErr
	}
	_ = os.Chmod(tmp, targetInfo.Mode().Perm())
	_ = os.Chtimes(tmp, targetInfo.ModTime(), targetInfo.ModTime())
	if err := os.Rename(tmp, targetPath); err != nil {
		return err
	}
	cleanupTmp = false
	return nil
}
