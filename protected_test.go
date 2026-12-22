package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestProtectedPathsEnforcement(t *testing.T) {
	d := testDisk(t)
	keepDir := filepath.Join(d.home, "important-model")
	if err := os.MkdirAll(keepDir, 0700); err != nil {
		t.Fatal(err)
	}
	list, err := d.AddProtectedPath(keepDir)
	if err != nil || len(list) != 1 || list[0] != keepDir {
		t.Fatal(list, err)
	}
	check := d.protectedChecker()
	if check == nil || !check(keepDir) || !check(filepath.Join(keepDir, "weights.gguf")) || check(filepath.Join(d.home, "other")) {
		t.Fatal("unexpected protected check behavior")
	}

	// Verify AI model inside protected dir is locked (no ticket issued).
	hf := filepath.Join(d.home, ".cache", "huggingface", "hub", "models--org--locked")
	projectFiles(t, hf, "model.safetensors")
	if _, err := d.AddProtectedPath(hf); err != nil {
		t.Fatal(err)
	}
	r, err := d.AIModels(t.Context())
	if err != nil || len(r.Items) != 1 || r.Items[0].Eligible || r.Items[0].ID != "" {
		t.Fatal("protected AI model was still eligible", r, err)
	}

	// Removing protection restores eligibility.
	list, err = d.RemoveProtectedPath(hf)
	if err != nil || len(list) != 1 {
		t.Fatal(list, err)
	}
	r, err = d.AIModels(t.Context())
	if err != nil || len(r.Items) != 1 || !r.Items[0].Eligible || r.Items[0].ID == "" {
		t.Fatal("unprotected AI model should be eligible again", r, err)
	}
}
