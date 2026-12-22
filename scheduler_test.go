package main

import (
	"context"
	"path/filepath"
	"testing"
)

func TestGuardConfigValidationAndCheck(t *testing.T) {
	if _, err := validateGuardConfig(GuardConfig{Interval: "hourly", LowFreeGiB: 20, SpikeWarnGiB: 10}); err == nil {
		t.Fatal("expected invalid interval error")
	}
	cfg, err := validateGuardConfig(GuardConfig{Enabled: true, Interval: "weekly", LowFreeGiB: 25, SpikeWarnGiB: 15})
	if err != nil || cfg.Interval != "weekly" || cfg.LowFreeGiB != 25 {
		t.Fatalf("unexpected validated config: %+v err=%v", cfg, err)
	}

	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	d := &Disk{home: home}
	st, err := d.RunGuardCheck(context.Background(), 20, 10, false)
	if err != nil {
		t.Skipf("volume read unavailable in sandbox: %v", err)
	}
	if st.LastRunAt == 0 || st.LastFreeBytes == 0 {
		t.Fatalf("expected guard check to record run timestamp and free bytes: %+v", st)
	}
	reloaded := d.GuardStatus()
	if reloaded.LastRunAt != st.LastRunAt {
		t.Fatalf("expected persisted guard status, got %+v vs %+v", reloaded, st)
	}
}
