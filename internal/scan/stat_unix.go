//go:build darwin || linux

package scan

import (
	"io/fs"
	"os"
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

func owned(info fs.FileInfo) bool {
	st := info.Sys().(*syscall.Stat_t)
	return st.Uid == uint32(os.Getuid()) && info.Mode().Perm()&0002 == 0
}

func openCandidate(root *os.Root, path string) (*os.File, error) {
	return root.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK|syscall.O_NOFOLLOW, 0)
}

func fileIdentity(_ *os.File, info fs.FileInfo) (identity, error) {
	m, err := measure("", "", info)
	return m.identity, err
}
