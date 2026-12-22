package main

import (
	"context"
	"testing"
)

func TestSystemHealthCollectsBasicMetrics(t *testing.T) {
	home := t.TempDir()
	d := &Disk{home: home}
	report, err := d.SystemHealth(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !report.ReadOnly || report.CPU.Cores <= 0 || report.CollectedAt == 0 {
		t.Fatalf("unexpected system health report: %+v", report)
	}
	if report.LaunchAgents == nil || report.Maintenance == nil {
		t.Fatalf("slices must be non-nil JSON arrays: %+v", report)
	}
}
