//go:build darwin

package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestAPFSCloneFilePreservesContentAndPath(t *testing.T) {
	dir := t.TempDir()
	keeper := filepath.Join(dir, "keep.bin")
	dup := filepath.Join(dir, "dup.bin")
	payload := bytes.Repeat([]byte("DiskKite-APFS-CoW-Dedup-"), 2048)
	if err := os.WriteFile(keeper, payload, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dup, payload, 0600); err != nil {
		t.Fatal(err)
	}
	if err := cloneFileAPFS(keeper, dup); err != nil {
		t.Skipf("APFS clonefile not supported in temp dir: %v", err)
	}
	got, err := os.ReadFile(dup)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, payload) {
		t.Fatalf("cloned file content mismatch")
	}
	// Verify Copy-on-Write isolation: modifying dup does not alter keeper.
	if err := os.WriteFile(dup, []byte("modified"), 0600); err != nil {
		t.Fatal(err)
	}
	gotKeep, err := os.ReadFile(keeper)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(gotKeep, payload) {
		t.Fatalf("keeper was modified after writing to clone")
	}
	_ = context.Background()
}
