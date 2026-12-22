//go:build darwin

package main

import (
	"errors"
	"os"
	"os/exec"
	"sync"

	"github.com/zkevindev/DiskKite/internal/scan"
)

var (
	qlMu   sync.Mutex
	qlProc *os.Process
)

func (d *Disk) QuickLook(path string) error {
	if !d.isAllowedPath(path) {
		return errors.New("仅支持预览当前扫描结果中的本机文件")
	}
	if scan.CheckPath(path) != nil {
		return errors.New("文件路径无法安全预览")
	}
	st, err := os.Lstat(path)
	if err != nil || st.Mode()&os.ModeSymlink != 0 {
		return errors.New("文件不存在或为符号链接")
	}
	qlMu.Lock()
	defer qlMu.Unlock()
	if qlProc != nil {
		_ = qlProc.Kill()
		qlProc = nil
	}
	cmd := exec.Command("/usr/bin/qlmanage", "-p", path)
	if err := cmd.Start(); err != nil {
		return err
	}
	proc := cmd.Process
	qlProc = proc
	go func() {
		_ = cmd.Wait()
		qlMu.Lock()
		if qlProc == proc {
			qlProc = nil
		}
		qlMu.Unlock()
	}()
	return nil
}
