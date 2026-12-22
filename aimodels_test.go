package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeOllamaBlob(t *testing.T, root, content string) (string, string) {
	t.Helper()
	sum := sha256.Sum256([]byte(content))
	hexSum := hex.EncodeToString(sum[:])
	p := filepath.Join(root, "blobs", "sha256-"+hexSum)
	if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	return "sha256:" + hexSum, p
}

func writeOllamaManifest(t *testing.T, root, rel, cfg string, layers ...string) string {
	t.Helper()
	p := filepath.Join(root, "manifests", filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
		t.Fatal(err)
	}
	var m ollamaManifest
	m.Config.Digest = cfg
	for _, l := range layers {
		m.Layers = append(m.Layers, struct {
			Digest string `json:"digest"`
			Size   int64  `json:"size"`
		}{Digest: l})
	}
	raw, _ := json.Marshal(m)
	if err := os.WriteFile(p, raw, 0600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestAIModelsScanAndSafeTrash(t *testing.T) {
	d := testDisk(t)
	ctx := t.Context()

	// 1. Ollama: two tags sharing one blob, one exclusive blob each, plus one orphan blob.
	ollama := filepath.Join(d.home, ".ollama", "models")
	sharedDig, sharedPath := writeOllamaBlob(t, ollama, strings.Repeat("shared", 4096))
	ex1Dig, ex1Path := writeOllamaBlob(t, ollama, strings.Repeat("alpha", 4096))
	ex2Dig, ex2Path := writeOllamaBlob(t, ollama, strings.Repeat("beta", 4096))
	_, orphanPath := writeOllamaBlob(t, ollama, strings.Repeat("orphan", 4096))
	m1Path := writeOllamaManifest(t, ollama, "registry.ollama.ai/library/llama3/latest", sharedDig, ex1Dig)
	writeOllamaManifest(t, ollama, "registry.ollama.ai/library/llama3/8b", sharedDig, ex2Dig)

	// 2. Hugging Face Hub model cache.
	hf := filepath.Join(d.home, ".cache", "huggingface", "hub", "models--Qwen--Qwen2.5-7B")
	projectFiles(t, hf, "snapshots/abc/model.safetensors")

	// 3. LM Studio model directory.
	lm := filepath.Join(d.home, ".lmstudio", "models", "lmstudio-community", "Meta-Llama-3-8B")
	projectFiles(t, lm, "Meta-Llama-3-8B-Q4_K_M.gguf")

	// Read-only CLI scan must not issue tickets.
	ro, _, err := scanAIModels(ctx, d.home)
	if err != nil || !ro.ReadOnly || len(ro.Items) != 5 {
		t.Fatal(ro, err)
	}
	for _, item := range ro.Items {
		if item.ID != "" {
			t.Fatal("read-only scan issued ticket", item)
		}
	}

	// GUI scan issues tickets.
	r, err := d.AIModels(ctx)
	if err != nil || r.ReadOnly || len(r.Items) != 5 {
		t.Fatal(r, err)
	}
	var llamaID, orphanID, hfID, lmID string
	for _, item := range r.Items {
		switch {
		case item.Provider == "Ollama" && item.Name == "llama3:latest":
			llamaID = item.ID
			if item.SharedBlobs != 1 || item.ExclusiveBytes <= 0 || item.ExclusiveBytes >= item.Bytes {
				t.Fatal("unexpected ollama shared/exclusive bytes", item)
			}
		case item.Provider == "Ollama" && strings.Contains(item.Name, "未引用"):
			orphanID = item.ID
		case item.Provider == "Hugging Face" && item.Name == "Qwen/Qwen2.5-7B":
			hfID = item.ID
		case item.Provider == "LM Studio" && item.Name == "lmstudio-community/Meta-Llama-3-8B":
			lmID = item.ID
		}
	}
	if llamaID == "" || orphanID == "" || hfID == "" || lmID == "" {
		t.Fatal("missing expected models", r.Items)
	}

	// Stale/invalid ticket rejection.
	if _, err := d.TrashAIModels(ctx, []string{"invalid"}); err == nil {
		t.Fatal("accepted invalid ticket")
	}

	// Confirm and trash llama3:latest + orphan + HF + LM Studio; verify shared blob and llama3:8b blob remain untouched!
	var trashed []string
	d.aiModels.confirm = func(context.Context, []AIModelItem) (bool, error) { return true, nil }
	d.aiModels.trash = func(p string) error {
		trashed = append(trashed, p)
		return os.RemoveAll(p)
	}
	res, err := d.TrashAIModels(ctx, []string{llamaID, orphanID, hfID, lmID})
	if err != nil || res.Cancelled || len(res.Moved) != 4 || len(res.Skipped) != 0 {
		t.Fatal(res, err)
	}
	if _, err := os.Stat(sharedPath); err != nil {
		t.Fatal("shared blob was deleted!", err)
	}
	if _, err := os.Stat(ex2Path); err != nil {
		t.Fatal("other model exclusive blob was deleted!", err)
	}
	for _, gone := range []string{m1Path, ex1Path, orphanPath, hf, lm} {
		if _, err := os.Stat(gone); !os.IsNotExist(err) {
			t.Fatal("expected trashed path to be removed", gone, err)
		}
	}
	if _, err := d.TrashAIModels(ctx, []string{llamaID}); err == nil {
		t.Fatal("reused consumed ticket")
	}
}
