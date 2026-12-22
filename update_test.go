package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestUpdateSemverAndFetch(t *testing.T) {
	if !newerVersion("1.18.0", "v1.19.0") || !newerVersion("1.19.0", "2.0.0") {
		t.Fatal("expected newer")
	}
	if newerVersion("1.19.0", "v1.19.0") || newerVersion("1.19.0", "v1.18.9") || newerVersion("1.19.0", "bad") {
		t.Fatal("unexpected newer")
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"tag_name":   "v9.9.9",
			"html_url":   "https://github.com/zkevindev/DiskKite/releases/tag/v9.9.9",
			"prerelease": false,
			"draft":      false,
		})
	}))
	defer srv.Close()

	info, err := fetchLatestRelease(t.Context(), srv.URL)
	if err != nil || !info.HasUpdate || info.Latest != "9.9.9" || info.URL != "https://github.com/zkevindev/DiskKite/releases/tag/v9.9.9" {
		t.Fatal(info, err)
	}

	d := testDisk(t)
	if err := d.OpenReleasePage("https://evil.example/phish"); err == nil {
		t.Fatal("accepted untrusted release URL")
	}
}
