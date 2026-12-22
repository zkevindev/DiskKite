//go:build !darwin

package main

import "errors"

func (d *Disk) QuickLook(path string) error {
	return errors.New("Quick Look 快速预览仅在 macOS 上可用")
}
