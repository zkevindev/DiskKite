//go:build windows

package main

import (
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
)

func listVolumes(home string) ([]VolumeInfo, error) {
	mainVol, err := volumeAt(home)
	if err != nil {
		return nil, err
	}
	homeDrive := strings.ToUpper(filepath.VolumeName(home))
	rootPath := homeDrive + `\`
	if homeDrive == "" {
		rootPath = home
	}
	out := []VolumeInfo{{
		ID:        rootPath,
		Name:      "系统卷 (" + homeDrive + ")",
		Path:      rootPath,
		Total:     mainVol.Total,
		Data:      mainVol.Data,
		Available: mainVol.Available,
		Builtin:   true,
	}}
	mask, err := windows.GetLogicalDrives()
	if err != nil {
		return out, nil
	}
	for i := 0; i < 26; i++ {
		if mask&(1<<uint(i)) == 0 {
			continue
		}
		letter := string(rune('A'+i)) + ":"
		if letter == homeDrive {
			continue
		}
		p := letter + `\`
		ptr, err := windows.UTF16PtrFromString(p)
		if err != nil {
			continue
		}
		kind := windows.GetDriveType(ptr)
		if kind != windows.DRIVE_FIXED && kind != windows.DRIVE_REMOVABLE {
			continue
		}
		vol, err := volumeAt(p)
		if err != nil || vol.Total <= 0 {
			continue
		}
		out = append(out, VolumeInfo{
			ID:        p,
			Name:      "磁盘 (" + letter + ")",
			Path:      p,
			Total:     vol.Total,
			Data:      vol.Data,
			Available: vol.Available,
			Builtin:   false,
		})
	}
	return out, nil
}
