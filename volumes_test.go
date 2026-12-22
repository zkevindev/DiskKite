package main

import (
	"testing"
)

func TestVolumesListContainsBuiltin(t *testing.T) {
	d := testDisk(t)
	vols, err := d.Volumes()
	if err != nil || len(vols) < 1 || !vols[0].Builtin || vols[0].Total <= 0 {
		t.Fatal(vols, err)
	}
	if !d.volumeAllowed(vols[0].Path) {
		t.Fatal("builtin volume not allowlisted")
	}
	if _, err := d.AnalyzeVolume(t.Context(), "/nonexistent/diskkite/volume", ""); err == nil {
		t.Fatal("accepted unknown volume path")
	}
}
