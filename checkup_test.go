package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestSpaceCheckupReadOnlySummary(t *testing.T) {
	d := testDisk(t)
	ctx := t.Context()

	// Seed a Hugging Face model and a Gradle cache file so checkup aggregates real bytes.
	hf := d.home + "/.cache/huggingface/hub/models--demo--tiny"
	projectFiles(t, hf, "model.safetensors")
	devFile(t, d.home+"/.gradle/caches/build-cache-1", strings.Repeat("a", 32), 20)

	report, err := d.SpaceCheckup(ctx)
	if err != nil || !report.ReadOnly || report.ScannedAt <= 0 || len(report.Categories) < 4 {
		t.Fatal(report, err)
	}
	if report.ActionableBytes <= 0 {
		t.Fatal("expected positive actionable bytes", report)
	}
	raw, _ := json.Marshal(report)
	if strings.Contains(string(raw), "model.safetensors") || strings.Contains(string(raw), `"id"`) {
		t.Fatal("checkup leaked file paths or tickets", string(raw))
	}
}

func TestRecentCacheIsSeparateFromReclaimable(t *testing.T) {
	d := testDisk(t)
	dir := d.safeCaches()[0].Path
	sampleCache(t, d)
	devFile(t, dir, "bb/"+strings.Repeat("b", 64)+"-a", 1)
	devFile(t, dir, "bb/unrelated", 1)
	r, err := d.SpaceCheckup(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var actionable, hidden int64
	var recent []RecentCache
	for _, c := range r.Categories {
		if c.InfoOnly {
			hidden += c.TotalBytes
		} else {
			actionable += c.ActionableBytes
		}
		if c.Key == "safe" {
			recent = c.RecentCaches
			if c.Count != 1 || len(recent) != 1 || recent[0].Kind != "go" || recent[0].Bytes <= 0 || c.TotalBytes != c.ActionableBytes+recent[0].Bytes {
				t.Fatalf("recent and old cache mixed: %+v", c)
			}
		}
	}
	if len(recent) != 1 || r.ActionableBytes != actionable || r.HiddenBytes != hidden || !strings.Contains(formatCheckupMarkdown(r, false), "未计入可核对释放") {
		t.Fatal(r)
	}
}

func TestImageTotals(t *testing.T) {
	for _, tc := range []struct {
		data               string
		total, reclaimable int64
	}{
		{`{}`, 80, 50},
		{`{"LayersSize":110}`, 110, 50},
		{`{"ImageUsage":{"TotalSize":110,"Reclaimable":0}}`, 110, 0},
		{`{"ImageUsage":{"TotalSize":100,"Reclaimable":60}}`, 100, 60},
		{`{"ImageUsage":{"TotalSize":-1,"Reclaimable":-1}}`, 80, 50},
		{`{"ImageUsage":{"TotalSize":60,"Reclaimable":500}}`, 60, 60},
	} {
		var df dockerDFResponse
		if err := json.Unmarshal([]byte(tc.data), &df); err != nil {
			t.Fatal(err)
		}
		if total, free := df.imageTotals(80, 50, 90); total != tc.total || free != tc.reclaimable {
			t.Fatal(tc, total, free)
		}
	}
}
