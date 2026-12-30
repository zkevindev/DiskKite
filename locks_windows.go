//go:build windows

package main

import (
	"context"
	"io/fs"
	"path/filepath"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	modRstrtmgr             = windows.NewLazySystemDLL("rstrtmgr.dll")
	procRmStartSession      = modRstrtmgr.NewProc("RmStartSession")
	procRmRegisterResources = modRstrtmgr.NewProc("RmRegisterResources")
	procRmGetList           = modRstrtmgr.NewProc("RmGetList")
	procRmEndSession        = modRstrtmgr.NewProc("RmEndSession")
)

const (
	rmSessionKeyLen = 32
	rmAppNameMax    = 255
	rmSvcNameMax    = 63
	errMoreData     = 234
)

type rmUniqueProcess struct {
	ProcessID        uint32
	ProcessStartTime windows.Filetime
}

type rmProcessInfo struct {
	Process         rmUniqueProcess
	AppName         [rmAppNameMax + 1]uint16
	ServiceShort    [rmSvcNameMax + 1]uint16
	ApplicationType uint32
	AppStatus       uint32
	TSSessionID     uint32
	Restartable     int32
}

func collectWindowsTargets(target string, isDir bool) ([]string, bool) {
	if !isDir {
		return []string{target}, false
	}
	var files []string
	truncated := false
	_ = filepath.WalkDir(target, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			return nil
		}
		files = append(files, p)
		if len(files) >= 128 {
			truncated = true
			return fs.SkipAll
		}
		return nil
	})
	return files, truncated
}

func queryRestartManager(files []string) ([]FileLockHolder, error) {
	if len(files) == 0 {
		return nil, nil
	}
	var session uint32
	var sessionKey [rmSessionKeyLen + 1]uint16
	r1, _, _ := procRmStartSession.Call(
		uintptr(unsafe.Pointer(&session)),
		0,
		uintptr(unsafe.Pointer(&sessionKey[0])),
	)
	if r1 != 0 {
		return nil, syscall.Errno(r1)
	}
	defer procRmEndSession.Call(uintptr(session))

	ptrs := make([]*uint16, 0, len(files))
	for _, f := range files {
		if u, err := windows.UTF16PtrFromString(f); err == nil {
			ptrs = append(ptrs, u)
		}
	}
	if len(ptrs) == 0 {
		return nil, nil
	}
	r1, _, _ = procRmRegisterResources.Call(
		uintptr(session),
		uintptr(len(ptrs)),
		uintptr(unsafe.Pointer(&ptrs[0])),
		0, 0,
		0, 0,
	)
	if r1 != 0 {
		return nil, syscall.Errno(r1)
	}

	var needed, count, reboot uint32
	r1, _, _ = procRmGetList.Call(
		uintptr(session),
		uintptr(unsafe.Pointer(&needed)),
		uintptr(unsafe.Pointer(&count)),
		0,
		uintptr(unsafe.Pointer(&reboot)),
	)
	if r1 == 0 || needed == 0 {
		return nil, nil
	}
	if r1 != errMoreData {
		return nil, syscall.Errno(r1)
	}

	buf := make([]rmProcessInfo, needed)
	count = needed
	r1, _, _ = procRmGetList.Call(
		uintptr(session),
		uintptr(unsafe.Pointer(&needed)),
		uintptr(unsafe.Pointer(&count)),
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(unsafe.Pointer(&reboot)),
	)
	if r1 != 0 {
		return nil, syscall.Errno(r1)
	}

	targetPath := files[0]
	holders := make([]FileLockHolder, 0, count)
	for i := uint32(0); i < count; i++ {
		info := buf[i]
		name := windows.UTF16ToString(info.AppName[:])
		if name == "" {
			name = windows.UTF16ToString(info.ServiceShort[:])
		}
		holders = append(holders, FileLockHolder{
			PID:      int(info.Process.ProcessID),
			Process:  name,
			Mode:     "lock",
			FilePath: targetPath,
		})
	}
	return holders, nil
}

func findFileLocks(ctx context.Context, target, resolved string, isDir bool) ([]FileLockHolder, string, []string, error) {
	if ctx.Err() != nil {
		return nil, "", nil, ctx.Err()
	}
	files, truncated := collectWindowsTargets(resolved, isDir)
	var warnings []string
	if truncated {
		warnings = append(warnings, "Windows 目录占用检查仅采样前 128 个文件")
	}
	if len(files) == 0 {
		return []FileLockHolder{}, "目录内没有可检查的普通文件", warnings, nil
	}
	holders, err := queryRestartManager(files)
	if err != nil {
		return []FileLockHolder{}, "无法通过 Windows Restart Manager 获取占用进程", warnings, nil
	}
	return holders, "", warnings, nil
}
