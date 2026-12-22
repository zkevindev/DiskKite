package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestPrintPrettyFormatsCheckupAndLedger(t *testing.T) {
	var buf bytes.Buffer
	ok := printPretty(&buf, CheckupReport{
		ReadOnly:        true,
		Volume:          Volume{Total: 500 << 30, Available: 120 << 30},
		ActionableBytes: 8 << 30,
		Categories: []CheckupCategory{
			{Key: "installers", Title: "遗留安装包", Subtitle: "3 个安装包", ActionableBytes: 2 << 30, TotalBytes: 2 << 30, Count: 3},
		},
	})
	if !ok || !strings.Contains(buf.String(), "DiskKite Space Checkup") || !strings.Contains(buf.String(), "遗留安装包") {
		t.Fatalf("unexpected pretty checkup output: %q", buf.String())
	}

	buf.Reset()
	ok = printPretty(&buf, LedgerReport{
		ReadOnly: true, TotalBytes: 4 << 30, TotalCount: 5, Runs: 2,
		Entries: []LedgerEntry{{Timestamp: 1797977912829, Module: "installers", Action: "trash", Count: 2, Bytes: 2 << 30, Summary: "ok"}},
	})
	if !ok || !strings.Contains(buf.String(), "DiskKite Cleanup Ledger") || !strings.Contains(buf.String(), "installers") {
		t.Fatalf("unexpected pretty ledger output: %q", buf.String())
	}
}
