//go:build !classic

package main

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
)

func (d *Disk) uninstallRows(ctx context.Context, path string) ([]nativeRow, string, error) {
	r, err := d.PreviewUninstall(ctx, path)
	return toolRows(r.Items), r.Note, err
}
func (d *Disk) manifestRows(ids []string) ([]nativeRow, error) {
	list, err := d.PreviewTrash(ids)
	if err != nil {
		return nil, err
	}
	var rows []nativeRow
	for _, f := range list {
		rows = append(rows, nativeRow{id: f.ID, title: filepath.Base(f.Path), detail: when(f.ModifiedAt), path: f.Path, size: f.Bytes, modified: f.ModifiedAt})
	}
	return rows, nil
}
func (d *Disk) nativeMacAction(ctx context.Context, action string, ids []string) (string, bool, error) {
	switch action {
	case "versions":
		r, err := d.removeVersions(ctx, ids)
		return fmt.Sprintf(nt("移入回收站 %d 项，跳过 %d 项"), len(r.Moved), len(r.Skipped)), r.Cancelled, err
	case "tools":
		r, err := d.Clean(ctx, ids)
		notes := []string{r.Warning}
		for _, result := range r.Results {
			notes = append(notes, result.Name+" "+result.Detail)
		}
		return strings.Join(notes, "  "), r.Cancelled, err
	case "uninstall":
		r, err := d.Uninstall(ctx, ids)
		return fmt.Sprintf(nt("移入回收站 %d 项，跳过 %d 项"), len(r.Moved), len(r.Skipped)), r.Cancelled, err
	case "manifest":
		r, err := d.TrashSelected(ctx, ids)
		return fmt.Sprintf(nt("移入回收站 %d 项，跳过 %d 项 %s"), r.Moved, r.Skipped, r.Warning), r.Cancelled, err
	}
	return "", false, staleFiles
}
