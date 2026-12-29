//go:build !classic && !darwin

package main

import (
	"context"
	"errors"
)

var errMacAction = errors.New("此操作仅支持 macOS")

func (d *Disk) uninstallRows(context.Context, string) ([]nativeRow, string, error) {
	return nil, "", errMacAction
}
func (d *Disk) manifestRows([]string) ([]nativeRow, error) { return nil, errMacAction }
func (d *Disk) nativeMacAction(context.Context, string, []string) (string, bool, error) {
	return "", false, errMacAction
}
