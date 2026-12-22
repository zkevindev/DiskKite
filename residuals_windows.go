package main

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"unsafe"

	"golang.org/x/sys/windows"
)

func (d *Disk) residueSources(context.Context) ([]residueSource, int, error) {
	local, err := os.UserCacheDir()
	if err != nil {
		return nil, 0, err
	}
	query := windows.NewLazySystemDLL("kernel32.dll").NewProc("GetPackagesByPackageFamily")
	if err := query.Find(); err != nil {
		return nil, 0, err
	}
	valid := regexp.MustCompile(`^[a-zA-Z0-9.-]+_[a-zA-Z0-9]{13}$`)
	missing := func(name string) (bool, error) {
		if !valid.MatchString(name) {
			return false, nil
		}
		family, err := windows.UTF16PtrFromString(name)
		if err != nil {
			return false, err
		}
		// Only query the buffer sizes. Installed packages need a non-empty buffer.
		var count, chars uint32
		code, _, _ := query.Call(uintptr(unsafe.Pointer(family)), uintptr(unsafe.Pointer(&count)), 0, uintptr(unsafe.Pointer(&chars)), 0)
		if code == uintptr(windows.ERROR_INSUFFICIENT_BUFFER) {
			return false, nil
		}
		if code != 0 {
			return false, windows.Errno(code)
		}
		return count == 0, nil
	}
	return []residueSource{{filepath.Join(local, "Packages"), "应用包数据", missing}}, 0, nil
}
