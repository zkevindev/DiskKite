//go:build linux

package main

import (
	"os"
	"path/filepath"
	"sort"
	"strings"

	"golang.org/x/sys/unix"
)

func listVolumes(home string) ([]VolumeInfo, error) {
	mainVol, err := volumeAt(home)
	if err != nil {
		return nil, err
	}
	var homeStat unix.Stat_t
	_ = unix.Stat(home, &homeStat)

	out := []VolumeInfo{{
		ID:        home,
		Name:      "个人目录所在卷",
		Path:      home,
		Total:     mainVol.Total,
		Data:      mainVol.Data,
		Available: mainVol.Available,
		Builtin:   true,
	}}
	seenDev := map[uint64]bool{homeStat.Dev: true}

	raw, err := os.ReadFile("/proc/mounts")
	if err != nil {
		return out, nil
	}
	var externals []VolumeInfo
	for line := range strings.SplitSeq(string(raw), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 3 {
			continue
		}
		mount := strings.ReplaceAll(fields[1], `\040`, " ")
		if !strings.HasPrefix(mount, "/media/") && !strings.HasPrefix(mount, "/run/media/") && !strings.HasPrefix(mount, "/mnt/") {
			continue
		}
		var st unix.Stat_t
		if unix.Lstat(mount, &st) != nil || st.Mode&unix.S_IFMT != unix.S_IFDIR || seenDev[st.Dev] {
			continue
		}
		vol, err := volumeAt(mount)
		if err != nil || vol.Total <= 0 {
			continue
		}
		seenDev[st.Dev] = true
		externals = append(externals, VolumeInfo{
			ID:        mount,
			Name:      filepath.Base(mount),
			Path:      mount,
			Total:     vol.Total,
			Data:      vol.Data,
			Available: vol.Available,
			Builtin:   false,
		})
	}
	sort.Slice(externals, func(i, j int) bool { return externals[i].Name < externals[j].Name })
	return append(out, externals...), nil
}
