package main

import (
	"path/filepath"
	"testing"
)

func TestTimelineCompareTwoSnapshots(t *testing.T) {
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	d := &Disk{home: home}
	s1 := TimelineSnapshot{
		ID: "snap-1", At: 1000, Label: "周一", Total: 500 << 30, Available: 200 << 30,
		Folders: map[string]int64{
			filepath.Join(home, "Downloads"): 2 << 30,
			filepath.Join(home, "Work"):      10 << 30,
		},
	}
	s2 := TimelineSnapshot{
		ID: "snap-2", At: 2000, Label: "周五", Total: 500 << 30, Available: 185 << 30,
		Folders: map[string]int64{
			filepath.Join(home, "Downloads"): 14 << 30,
			filepath.Join(home, "Work"):      12 << 30,
			filepath.Join(home, "Videos"):    3 << 30,
		},
	}
	if err := writeTimelineFile(home, []TimelineSnapshot{s1, s2}); err != nil {
		t.Fatal(err)
	}
	diff, err := d.CompareTimeline("snap-1", "snap-2")
	if err != nil {
		t.Fatal(err)
	}
	if !diff.ReadOnly || diff.NetDelta != 17<<30 || len(diff.TopGrown) != 3 {
		t.Fatalf("unexpected diff: %+v", diff)
	}
	if diff.TopGrown[0].Name != "Downloads" || diff.TopGrown[0].Delta != 12<<30 {
		t.Fatalf("expected Downloads as top grown, got: %+v", diff.TopGrown[0])
	}
}
