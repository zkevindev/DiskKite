package main

import "testing"

func TestPackageResidueSource(t *testing.T) {
	d := &Disk{home: insightDir(t)}
	sources, _, err := d.residueSources(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if missing, err := sources[0].missing("plain-folder"); err != nil || missing {
		t.Fatal(err)
	}
	if missing, err := sources[0].missing("DiskKite.TestFixture_8wekyb3d8bbwe"); err != nil || !missing {
		t.Fatal(missing, err)
	}
}
