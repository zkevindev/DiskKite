package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSettingsPersistenceValidationAndReset(t *testing.T) {
	d := testDisk(t)

	// Reading defaults must not create ~/.diskkite.
	s, err := d.Settings()
	if err != nil || s != defaultSettings() {
		t.Fatal(s, err)
	}
	if _, err := os.Lstat(filepath.Join(d.home, ".diskkite")); !os.IsNotExist(err) {
		t.Fatal("reading default settings created .diskkite", err)
	}

	// Reject invalid values.
	bad := defaultSettings()
	bad.Theme = "neon"
	if _, err := d.SaveSettings(bad); err == nil {
		t.Fatal("accepted invalid theme")
	}
	bad = defaultSettings()
	bad.Unit = "octal"
	if _, err := d.SaveSettings(bad); err == nil {
		t.Fatal("accepted invalid unit")
	}
	bad = defaultSettings()
	bad.DeveloperDays = 15
	if _, err := d.SaveSettings(bad); err == nil {
		t.Fatal("accepted invalid developerDays")
	}

	// Save valid custom settings and reload.
	want := Settings{
		Language:         "en",
		Theme:            "dark",
		Unit:             "decimal",
		StartView:        "analysis",
		AutoCheckUpdates: false,
		DeveloperDays:    30,
		ProjectDays:      90,
		LargeMinMiB:      500,
	}
	got, err := d.SaveSettings(want)
	if err != nil || got != want {
		t.Fatal(got, err)
	}
	reloaded, err := d.Settings()
	if err != nil || reloaded != want {
		t.Fatal(reloaded, err)
	}

	// LocalData reports sizes and counts accurately.
	if _, err := spaceHistory(d.home, &SpacePoint{At: 1, Total: 100, Available: 50}); err != nil {
		t.Fatal(err)
	}
	status, err := d.LocalData(t.Context())
	if err != nil || status.HistoryCount != 1 || status.ConfigBytes <= 0 || status.Version != appVersion {
		t.Fatal(status, err)
	}
	if err := removeSpaceHistory(d.home); err != nil {
		t.Fatal(err)
	}
	pts, err := d.SpaceHistory()
	if err != nil || len(pts) != 0 {
		t.Fatal(pts, err)
	}

	// Reset restores defaults.
	reset, err := d.ResetSettings()
	if err != nil || reset != defaultSettings() {
		t.Fatal(reset, err)
	}

	// Reject untrusted doc kind.
	if err := d.OpenDocs("evil"); err == nil {
		t.Fatal("accepted invalid doc kind")
	}
}

func TestSettingsRefusesSymlink(t *testing.T) {
	home, other := insightDir(t), insightDir(t)
	if err := os.Symlink(other, filepath.Join(home, ".diskkite")); err != nil {
		t.Skip(err)
	}
	d := &Disk{home: home}
	if _, err := d.SaveSettings(defaultSettings()); err == nil {
		t.Fatal("wrote settings through symlink")
	}
}
