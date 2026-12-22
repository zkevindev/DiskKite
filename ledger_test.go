package main

import (
	"path/filepath"
	"testing"
)

func TestCleanupLedgerAppendAndRead(t *testing.T) {
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	d := &Disk{home: home}
	d.recordLedger("installers", "trash", 2, 1024*1024, "移入回收站 2 个安装包")
	d.recordLedger("duplicates", "clone", 3, 2*1024*1024, "APFS 无损去重 3 个副本")

	report, err := d.CleanupLedger()
	if err != nil {
		t.Fatal(err)
	}
	if !report.ReadOnly || report.Runs != 2 || report.TotalCount != 5 || report.TotalBytes != 3*1024*1024 {
		t.Fatalf("unexpected ledger totals: %+v", report)
	}
	if len(report.Entries) != 2 || report.Entries[0].Module != "duplicates" || report.Entries[1].Module != "installers" {
		t.Fatalf("expected newest-first ledger entries: %+v", report.Entries)
	}
}
