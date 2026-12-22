package scan

import (
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

func link(info fs.FileInfo) bool {
	data := info.Sys().(*syscall.Win32FileAttributeData)
	return data.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0
}

// FILE_STANDARD_INFO reports the allocation size, including sparse file behavior.
type standardInfo struct {
	AllocationSize, EndOfFile int64
	NumberOfLinks             uint32
	DeletePending, Directory  byte
}

func measure(root, rel string, _ fs.FileInfo) (metadata, error) {
	path := filepath.Join(root, filepath.FromSlash(rel))
	if len(path) >= 248 {
		if len(filepath.VolumeName(path)) == 2 {
			path = `\\?\` + path
		}
	}
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return metadata{}, err
	}
	h, err := windows.CreateFile(name, windows.FILE_READ_ATTRIBUTES,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS|windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return metadata{}, err
	}
	defer windows.CloseHandle(h)
	var id windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(h, &id); err != nil {
		return metadata{}, err
	}
	if id.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
		return metadata{}, fs.ErrInvalid
	}
	var stat standardInfo
	err = windows.GetFileInformationByHandleEx(h, windows.FileStandardInfo, (*byte)(unsafe.Pointer(&stat)), uint32(unsafe.Sizeof(stat)))
	if err != nil {
		return metadata{}, err
	}
	// NTFS directory listings may cache stale timestamps. Use the same handle
	// as the file ID and allocation query, including for directories.
	return metadata{
		identity:   identity{uint64(id.VolumeSerialNumber), uint64(id.FileIndexHigh)<<32 | uint64(id.FileIndexLow)},
		allocated:  stat.AllocationSize,
		modifiedAt: id.LastWriteTime.Nanoseconds() / 1e6,
		linked:     id.NumberOfLinks > 1,
	}, nil
}

func owned(info fs.FileInfo) bool {
	return info.Sys().(*syscall.Win32FileAttributeData).FileAttributes&windows.FILE_ATTRIBUTE_SYSTEM == 0
}

func openCandidate(root *os.Root, path string) (*os.File, error) { return root.Open(path) }

func fileIdentity(file *os.File, _ fs.FileInfo) (identity, error) {
	var id windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(windows.Handle(file.Fd()), &id); err != nil {
		return identity{}, err
	}
	return identity{uint64(id.VolumeSerialNumber), uint64(id.FileIndexHigh)<<32 | uint64(id.FileIndexLow)}, nil
}
