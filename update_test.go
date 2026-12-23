package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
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

func TestDownloadAndVerifyAsset(t *testing.T) {
	payload := []byte("DiskKite-Release-Zip-Payload")
	sum := sha256.Sum256(payload)
	hexSum := hex.EncodeToString(sum[:])

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/sums":
			_, _ = w.Write([]byte(hexSum + "  DiskKite-9.9.9-macos-arm64.zip\n"))
		case "/badsums":
			_, _ = w.Write([]byte("0000000000000000000000000000000000000000000000000000000000000000  DiskKite-9.9.9-macos-arm64.zip\n"))
		case "/asset":
			_, _ = w.Write(payload)
		}
	}))
	defer srv.Close()

	dest := t.TempDir()
	res, err := downloadAndVerifyAsset(t.Context(), UpdateInfo{
		Latest:      "9.9.9",
		AssetName:   "DiskKite-9.9.9-macos-arm64.zip",
		AssetURL:    srv.URL + "/asset",
		ChecksumURL: srv.URL + "/sums",
	}, dest, srv.Client())
	if err != nil || res.SHA256 != hexSum || res.Bytes != int64(len(payload)) {
		t.Fatalf("expected verified download, got res=%+v err=%v", res, err)
	}
	if _, err := os.Stat(res.SavedPath); err != nil {
		t.Fatalf("saved archive missing: %v", err)
	}

	if _, err := downloadAndVerifyAsset(t.Context(), UpdateInfo{
		Latest:      "9.9.9",
		AssetName:   "DiskKite-9.9.9-macos-arm64.zip",
		AssetURL:    srv.URL + "/asset",
		ChecksumURL: srv.URL + "/badsums",
	}, dest, srv.Client()); err == nil {
		t.Fatal("expected SHA-256 mismatch error")
	}
}
