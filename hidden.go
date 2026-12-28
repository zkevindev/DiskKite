package main

import (
	"context"
	"sync"
)

type hiddenState struct {
	mu      sync.Mutex
	visible map[string]bool
}

type SnapshotEntry struct {
	Name    string `json:"name"`
	Date    string `json:"date"`
	Command string `json:"command"`
}

type BackupEntry struct {
	Name       string `json:"name"`
	Device     string `json:"device"`
	Version    string `json:"version,omitempty"`
	Path       string `json:"path"`
	Bytes      int64  `json:"bytes"`
	ModifiedAt int64  `json:"modifiedAt"`
}

type HiddenItem struct {
	Group   string `json:"group"`
	Name    string `json:"name"`
	Detail  string `json:"detail"`
	Path    string `json:"path,omitempty"`
	Bytes   int64  `json:"bytes"`
	Command string `json:"command,omitempty"`
}

type HiddenSpaceReport struct {
	ReadOnly                bool            `json:"readOnly"`
	Supported               bool            `json:"supported"`
	TotalBytes              int64           `json:"totalBytes"`
	AvailableBytes          int64           `json:"availableBytes"`
	ImportantAvailableBytes int64           `json:"importantAvailableBytes"`
	PurgeableBytes          int64           `json:"purgeableBytes"`
	TrashBytes              int64           `json:"trashBytes"`
	RecoveryBytes           int64           `json:"recoveryBytes"`
	Snapshots               []SnapshotEntry `json:"snapshots"`
	Backups                 []BackupEntry   `json:"backups"`
	BackupsBytes            int64           `json:"backupsBytes"`
	Diagnostics             []HiddenItem    `json:"diagnostics,omitempty"`
	DiagnosticsBytes        int64           `json:"diagnosticsBytes,omitempty"`
	Warnings                int             `json:"warnings"`
}

func (d *Disk) HiddenSpace(ctx context.Context) (HiddenSpaceReport, error) {
	report, err := scanHiddenSpace(ctx, d.home)
	if err != nil {
		return HiddenSpaceReport{}, err
	}
	d.hidden.mu.Lock()
	d.hidden.visible = map[string]bool{}
	for _, b := range report.Backups {
		d.hidden.visible[b.Path] = true
	}
	for _, item := range report.Diagnostics {
		if item.Path != "" {
			d.hidden.visible[item.Path] = true
		}
	}
	d.hidden.mu.Unlock()
	return report, nil
}
