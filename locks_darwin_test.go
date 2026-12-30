//go:build darwin

package main

import "testing"

func TestParseLsofLocksDarwin(t *testing.T) {
	raw := []byte("p4242\x00cnode\x00Lalice\x00f14u\x00n/System/Volumes/Data/Users/alice/app/db.sqlite\x00\nf15r\x00n/Users/alice/other/file.txt\x00\n")
	got := parseLsofLocks(raw, "/Users/alice/app", "/Users/alice/app", true)
	if len(got) != 1 {
		t.Fatalf("got %d, want 1: %+v", len(got), got)
	}
	if got[0].PID != 4242 || got[0].Process != "node" || got[0].Mode != "read/write" || got[0].User != "alice" {
		t.Fatalf("unexpected holder: %+v", got[0])
	}
}
