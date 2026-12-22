package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestMacResidueSources(t *testing.T) {
	home := insightDir(t)
	app := filepath.Join(home, "Fake.app")
	contents := filepath.Join(app, "Contents")
	if err := os.MkdirAll(contents, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(contents, "Info.plist"), []byte(`<?xml version="1.0"?><plist version="1.0"><dict><key>CFBundleIdentifier</key><string>org.example.Fake</string></dict></plist>`), 0600); err != nil {
		t.Fatal(err)
	}
	sources, warnings, err := macResidueSources(t.Context(), home, []Location{{"Fake", app}})
	if err != nil || warnings != 0 || len(sources) != 2 {
		t.Fatal(warnings, err)
	}
	for _, name := range []string{"com.apple.Store", "org.example.fake", "org.example.Fake.helper", "app-data", "org.example.Old"} {
		got, err := sources[0].missing(name)
		if err != nil || got != (name == "org.example.Old") {
			t.Fatal(name, got, err)
		}
	}
	if _, _, err := macResidueSources(t.Context(), home, nil); err == nil {
		t.Fatal("empty inventory accepted")
	}
}
