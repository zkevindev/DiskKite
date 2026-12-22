//go:build !darwin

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
	return DedupResult{}, errors.New("APFS 无损去重仅在 macOS APFS 卷上受支持")
}
