//go:build !darwin

package main

import "errors"

func checkFullDiskAccess(_ string) string { return "na" }

func (d *Disk) OpenPrivacySettings() error {
	return errors.New("仅 macOS 需要配置完全磁盘访问权限")
}
