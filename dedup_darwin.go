//go:build darwin

package main

import (
	"crypto/rand"
	"errors"
	"os"
	"path/filepath"

	"golang.org/x/sys/unix"
)

// cloneFileCoW atomically replaces targetPath with an APFS Copy-on-Write clone
// of keeperPath while preserving permissions and timestamps.
func cloneFileCoW(keeperPath, targetPath string) error {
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
