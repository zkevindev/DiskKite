package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestLockPathMatches(t *testing.T) {
	if !lockPathMatches("/Users/demo/a.txt", "/Users/demo/a.txt", "/Users/demo/a.txt", false) {
		t.Fatal("exact file should match")
	}
	if lockPathMatches("/Users/demo/a.txt.bak", "/Users/demo/a.txt", "/Users/demo/a.txt", false) {
		t.Fatal("prefix sibling file must not match")
	}
	if !lockPathMatches("/System/Volumes/Data/Users/demo/proj/sub/f.log", "/Users/demo/proj", "/Users/demo/proj", true) {
		t.Fatal("nested file inside dir should match after stripping Data volume prefix")
	}
	if lockPathMatches("/Users/demo/proj2/f.log", "/Users/demo/proj", "/Users/demo/proj", true) {
		t.Fatal("sibling dir with same prefix must not match")
	}
}

func TestCleanLockHoldersDeduplicatesAndSkipsSelf(t *testing.T) {
	self := os.Getpid()
	raw := []FileLockHolder{
		{PID: self, Process: "DiskKite", FD: "3r", FilePath: "/tmp/a"},
		{PID: 200, Process: "node", FD: "12u", FilePath: "/tmp/a"},
		{PID: 200, Process: "node", FD: "12u", FilePath: "/tmp/a"},
		{PID: 100, Process: "", Executable: "/usr/bin/python3", FD: "4r", FilePath: "/tmp/a"},
	}
	out, truncated := cleanLockHolders(raw)
	if truncated {
		t.Fatal("should not truncate")
	}
	if len(out) != 2 {
		t.Fatalf("got %d holders, want 2: %+v", len(out), out)
	}
	if out[0].PID != 100 || out[0].Process != "python3" {
		t.Fatalf("unexpected first holder: %+v", out[0])
	}
	if out[1].PID != 200 || out[1].Process != "node" {
		t.Fatalf("unexpected second holder: %+v", out[1])
	}
}

func TestInspectFileLocksValidationAndLiveFile(t *testing.T) {
	d := testDisk(t)
	if _, err := d.InspectFileLocks(context.Background(), ""); err == nil {
		t.Fatal("empty target should fail")
	}
	if _, err := d.InspectFileLocks(context.Background(), filepath.Join(t.TempDir(), "missing.txt")); err == nil {
		t.Fatal("missing target should fail")
	}

	tmp := filepath.Join(t.TempDir(), "sample.bin")
	if err := os.WriteFile(tmp, []byte("hello"), 0600); err != nil {
		t.Fatal(err)
	}
	rep, err := d.InspectFileLocks(context.Background(), tmp)
	if err != nil {
		t.Fatal(err)
	}
	if !rep.ReadOnly || rep.IsDir || rep.SizeBytes != 5 {
		t.Fatalf("unexpected report: %+v", rep)
	}
}
