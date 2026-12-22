//go:build darwin

package main

import (
	"os"
	"path/filepath"

	"github.com/egoist/mygo"
)

func checkFullDiskAccess(home string) string {
	trash := filepath.Join(home, ".Trash")
	if _, err := os.ReadDir(trash); err != nil {
		if os.IsPermission(err) {
			return "limited"
		}
		if os.IsNotExist(err) {
			return "granted"
		}
		return "limited"
	}
	return "granted"
}

func (d *Disk) OpenPrivacySettings() error {
	return mygo.Shell.OpenExternal("x-apple.systempreferences:com.apple.preference.security?Privacy_AllFiles")
}
