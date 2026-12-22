package main

import (
	"context"
	"golang.org/x/sys/windows"
)

func busyFiles(ctx context.Context) (func(string) bool, error) {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return nil, err
	}
	return func(path string) bool {
		sd, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION)
		if err != nil {
			return true
		}
		owner, _, err := sd.Owner()
		if err != nil || !user.User.Sid.Equals(owner) {
			return true
		}
		name, err := windows.UTF16PtrFromString(path)
		if err != nil {
			return true
		}
		h, err := windows.CreateFile(name, windows.GENERIC_READ, 0, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
		if err != nil {
			return true
		}
		windows.CloseHandle(h)
		return false
	}, nil
}

func moveExclusive(from, to string) error {
	a, err := windows.UTF16PtrFromString(from)
	if err != nil {
		return err
	}
	b, err := windows.UTF16PtrFromString(to)
	if err != nil {
		return err
	}
	// Do not request REPLACE_EXISTING or COPY_ALLOWED.
	return windows.MoveFileEx(a, b, 0)
}
