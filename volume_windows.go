package main

import "golang.org/x/sys/windows"

func volumeAt(path string) (Volume, error) {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return Volume{}, err
	}
	var available, total, free uint64
	if err := windows.GetDiskFreeSpaceEx(name, &available, &total, &free); err != nil {
		return Volume{}, err
	}
	return Volume{Total: int64(total), Data: int64(total - min(free, total)), Available: int64(available)}, nil
}
