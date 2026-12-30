package main

import (
	"testing"
	"time"
)

func TestCompareSpacePointsAttribution(t *testing.T) {
	now := time.Now().UnixMilli()
	p1 := SpacePoint{
		At:        now - 2*time.Hour.Milliseconds(),
		Total:     500 << 30,
		Available: 120 << 30,
		Source:    "checkup",
		Categories: map[string]int64{
			"xcode":    10 << 30,
			"docker":   8 << 30,
			"aimodels": 20 << 30,
		},
	}
	p2 := SpacePoint{
		At:        now,
		Total:     500 << 30,
		Available: 108 << 30,
		Source:    "checkup",
		Categories: map[string]int64{
			"xcode":    18 << 30,
			"docker":   12 << 30,
			"aimodels": 19 << 30,
		},
	}

	attr := CompareSpacePoints(p1, p2)
	if attr.FreeDelta != -(12 << 30) {
		t.Fatalf("FreeDelta = %d, want -12 GiB", attr.FreeDelta)
	}
	if len(attr.TopGrown) != 2 {
		t.Fatalf("TopGrown = %+v", attr.TopGrown)
	}
	if attr.TopGrown[0].Key != "xcode" || attr.TopGrown[0].Delta != 8<<30 {
		t.Fatalf("unexpected top grower: %+v", attr.TopGrown[0])
	}
	if attr.TopGrown[1].Key != "docker" || attr.TopGrown[1].Delta != 4<<30 {
		t.Fatalf("unexpected second grower: %+v", attr.TopGrown[1])
	}
	if len(attr.TopShrunk) != 1 || attr.TopShrunk[0].Key != "aimodels" || attr.TopShrunk[0].Delta != -(1<<30) {
		t.Fatalf("unexpected shrunk: %+v", attr.TopShrunk)
	}

	latest := LatestDropAttribution([]SpacePoint{p1, p2})
	if latest == nil || latest.FreeDelta != -(12<<30) || len(latest.TopGrown) != 2 {
		t.Fatalf("unexpected LatestDropAttribution: %+v", latest)
	}
}

func TestRecordCheckupSpacePersistsCategories(t *testing.T) {
	d := testDisk(t)
	now := time.Now().UnixMilli()
	r1 := CheckupReport{
		ScannedAt: now - 2*time.Hour.Milliseconds(),
		Volume:    Volume{Total: 200 << 30, Available: 80 << 30},
		Categories: []CheckupCategory{
			{Key: "docker", TotalBytes: 5 << 30},
			{Key: "xcode", TotalBytes: 10 << 30},
		},
	}
	r2 := CheckupReport{
		ScannedAt: now,
		Volume:    Volume{Total: 200 << 30, Available: 72 << 30},
		Categories: []CheckupCategory{
			{Key: "docker", TotalBytes: 11 << 30},
			{Key: "xcode", TotalBytes: 12 << 30},
		},
	}
	if err := d.recordCheckupSpace(r1, true); err != nil {
		t.Fatal(err)
	}
	if err := d.recordCheckupSpace(r2, true); err != nil {
		t.Fatal(err)
	}
	pts, err := d.SpaceHistory()
	if err != nil || len(pts) != 2 {
		t.Fatalf("pts=%+v err=%v", pts, err)
	}
	if pts[1].Source != "checkup" || pts[1].Categories["docker"] != 11<<30 {
		t.Fatalf("missing persisted categories: %+v", pts[1])
	}
	attr := CompareSpacePoints(pts[0], pts[1])
	if len(attr.TopGrown) != 2 || attr.TopGrown[0].Key != "docker" || attr.TopGrown[0].Delta != 6<<30 {
		t.Fatalf("unexpected attribution: %+v", attr)
	}
}
