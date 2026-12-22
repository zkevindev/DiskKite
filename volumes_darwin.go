//go:build darwin

package main

import (
	"os"
	"path/filepath"
	"sort"
	"strings"

	"golang.org/x/sys/unix"
)

func listVolumes(_ string) ([]VolumeInfo, error) {
	builtin, err := readVolume()
	if err != nil {
		return nil, err
	}
	var rootStat unix.Stat_t
	_ = unix.Stat(dataVolume, &rootStat)

	out := []VolumeInfo{{
		ID:        dataVolume,
		Name:      "内置磁盘",
		Path:      dataVolume,
		Total:     builtin.Total,
		Data:      builtin.Data,
		Available: builtin.Available,
		Builtin:   true,
	}}
	seenDev := map[int32]bool{rootStat.Dev: true}

	entries, err := os.ReadDir("/Volumes")
	if err != nil {
		return out, nil
	}
	var externals []VolumeInfo
	for _, entry := range entries {
		name := entry.Name()
		if strings.HasPrefix(name, ".") || entry.Type()&os.ModeSymlink != 0 {
			continue
		}
		p := filepath.Join("/Volumes", name)
		var st unix.Stat_t
		if unix.Lstat(p, &st) != nil || st.Mode&unix.S_IFMT != unix.S_IFDIR || seenDev[st.Dev] {
			continue
		}
		var fs unix.Statfs_t
		if unix.Statfs(p, &fs) != nil || fs.Blocks == 0 {
			continue
		}
		bsize := int64(fs.Bsize)
		if bsize <= 0 {
			continue
		}
		total := int64(fs.Blocks) * bsize
		avail := int64(fs.Bavail) * bsize
		used := max(int64(0), int64(fs.Blocks-fs.Bfree)*bsize)
		if total <= 0 {
			continue
		}
		seenDev[st.Dev] = true
		externals = append(externals, VolumeInfo{
			ID:        p,
			Name:      name,
			Path:      p,
			Total:     total,
			Data:      used,
			Available: avail,
			Builtin:   false,
		})
	}
	sort.Slice(externals, func(i, j int) bool { return externals[i].Name < externals[j].Name })
	return append(out, externals...), nil
}
