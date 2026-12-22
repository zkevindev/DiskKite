package main

import "golang.org/x/sys/unix"

func volumeAt(path string) (Volume, error) {
	var st unix.Statfs_t
	if err := unix.Statfs(path, &st); err != nil {
		return Volume{}, err
	}
	size := int64(st.Frsize)
	if size <= 0 {
		size = int64(st.Bsize)
	}
	return Volume{Total: int64(st.Blocks) * size, Data: int64(st.Blocks-st.Bfree) * size, Available: int64(st.Bavail) * size}, nil
}
