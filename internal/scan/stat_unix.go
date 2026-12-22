//go:build darwin || linux

package scan

import (
	"io/fs"
	"syscall"
)

func link(info fs.FileInfo) bool { return info.Mode()&fs.ModeSymlink != 0 }

func measure(_, _ string, info fs.FileInfo) (metadata, error) {
	st := info.Sys().(*syscall.Stat_t)
	return metadata{
		identity:   identity{uint64(st.Dev), st.Ino},
		allocated:  st.Blocks * 512,
		modifiedAt: info.ModTime().UnixMilli(),
		linked:     st.Nlink > 1,
	}, nil
}
