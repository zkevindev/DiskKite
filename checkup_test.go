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
