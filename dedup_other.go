//go:build !darwin && !linux

package main

import (
	"context"
	"errors"
)

type DedupResult struct {
	Cancelled bool     `json:"cancelled"`
	Cloned    []string `json:"cloned"`
	Skipped   []string `json:"skipped"`
	Bytes     int64    `json:"bytes"`
	Warning   string   `json:"warning,omitempty"`
}

func (d *Disk) CloneDuplicates(ctx context.Context, picks []CopySelection) (DedupResult, error) {
	return DedupResult{}, errors.New("CoW 无损去重仅在 macOS APFS 与 Linux Btrfs/XFS 卷上受支持")
}
