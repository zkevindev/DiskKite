package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFlatpakResidueSource(t *testing.T) {
	home := insightDir(t)
	t.Setenv("XDG_DATA_HOME", home)
	d := &Disk{home: home}
	sources, _, err := d.residueSources(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	name := "org.example.DiskKiteTestFixture"
	if missing, err := sources[0].missing(name); err != nil || !missing {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(home, "flatpak", "app", name), 0700); err != nil {
		t.Fatal(err)
	}
	if missing, err := sources[0].missing(name); err != nil || missing {
		t.Fatal(err)
	}
}
