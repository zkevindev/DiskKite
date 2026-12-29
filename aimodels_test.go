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
	ctx := idleContext(t)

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

func TestLocalAIAgentsScanAndSafety(t *testing.T) {
	d := testDisk(t)
	ctx := idleContext(t)

	// Codex cache (eligible) vs worktrees/sessions (read-only protected)
	codexTmp := filepath.Join(d.home, ".codex", ".tmp")
	codexWorktrees := filepath.Join(d.home, ".codex", "worktrees")
	codexSessions := filepath.Join(d.home, ".codex", "sessions")
	artwork := filepath.Join(d.home, ".codex", "visualizations")
	snapshots := filepath.Join(d.home, ".local", "share", "opencode", "snapshot")
	projectFiles(t, artwork, "project/design.png")
	projectFiles(t, snapshots, "backup/objects/data")
	projectFiles(t, codexTmp, "scratch.bin")
	projectFiles(t, codexWorktrees, "wt1/main.go")
	projectFiles(t, codexSessions, "2026/chat.jsonl")

	// Worktree Desk update-backups (eligible) vs userdata (read-only)
	wtBackups := filepath.Join(d.home, ".worktree-desk", "update-backups")
	wtUserdata := filepath.Join(d.home, ".worktree-desk", "userdata")
	projectFiles(t, wtBackups, "v0.9.zip")
	projectFiles(t, wtUserdata, "state.db")

	// Cursor Agent versions: newest locked, older eligible
	cursorOld := filepath.Join(d.home, ".local", "share", "cursor-agent", "versions", "2026.01.01-aaa")
	cursorNew := filepath.Join(d.home, ".local", "share", "cursor-agent", "versions", "2026.02.15-bbb")
	projectFiles(t, cursorOld, "agent.bin")
	projectFiles(t, cursorNew, "agent.bin")

	// Claude Code debug cache (eligible) vs projects (read-only)
	claudeDebug := filepath.Join(d.home, ".claude", "debug")
	claudeProj := filepath.Join(d.home, ".claude", "projects")
	projectFiles(t, claudeDebug, "trace.log")
	projectFiles(t, claudeProj, "session.jsonl")

	r, err := d.AIModels(ctx)
	if err != nil || r.ReadOnly {
		t.Fatal(r, err)
	}
	byPath := map[string]AIModelItem{}
	for _, it := range r.Items {
		byPath[it.Path] = it
	}
	for _, mustTrashable := range []string{codexTmp, wtBackups, cursorOld, claudeDebug} {
		it, ok := byPath[mustTrashable]
		if !ok || !it.Eligible || it.ID == "" || it.Kind != "agent-cache" {
			t.Fatalf("expected trashable agent-cache for %s, got %+v (found=%v)", mustTrashable, it, ok)
		}
	}
	for _, mustReadOnly := range []string{artwork, snapshots, codexWorktrees, codexSessions, wtUserdata, cursorNew, claudeProj} {
		it, ok := byPath[mustReadOnly]
		if !ok || it.Eligible || it.ID != "" || it.Kind != "agent-data" {
			t.Fatalf("expected read-only agent-data for %s, got %+v (found=%v)", mustReadOnly, it, ok)
		}
	}

	// Trash old cursor-agent version and update-backups; verify newest cursor-agent & sessions stay untouched.
	d.aiModels.confirm = func(context.Context, []AIModelItem) (bool, error) { return true, nil }
	d.aiModels.trash = func(p string) error { return os.RemoveAll(p) }
	res, err := d.TrashAIModels(ctx, []string{byPath[cursorOld].ID, byPath[wtBackups].ID})
	if err != nil || res.Cancelled || len(res.Moved) != 2 || len(res.Skipped) != 0 {
		t.Fatal(res, err)
	}
	if _, err := os.Stat(cursorNew); err != nil {
		t.Fatal("newest cursor-agent version removed!", err)
	}
	if _, err := os.Stat(wtUserdata); err != nil {
		t.Fatal("userdata removed!", err)
	}
	if _, err := os.Stat(wtBackups); !os.IsNotExist(err) {
		t.Fatal("expected update-backups trashed", err)
	}
}

func TestAIModelsMLXAndMCPCaches(t *testing.T) {
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	mlxDir := filepath.Join(home, ".cache", "mlx")
	npxDir := filepath.Join(home, ".npm", "_npx")
	dockerModels := filepath.Join(home, ".docker", "models")
	windsurfCascade := filepath.Join(home, ".codeium", "windsurf", "cascade")
	for _, dir := range []string{mlxDir, npxDir, dockerModels, windsurfCascade} {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "blob.bin"), make([]byte, 8192), 0644); err != nil {
			t.Fatal(err)
		}
	}
	d := &Disk{home: home}
	r, err := d.AIModels(idleContext(t))
	if err != nil {
		t.Fatal(err)
	}
	byPath := map[string]AIModelItem{}
	for _, it := range r.Items {
		byPath[it.Path] = it
	}
	if it, ok := byPath[mlxDir]; !ok || !it.Eligible || it.Kind != "model" {
		t.Fatalf("expected trashable MLX cache, got %+v (found=%v)", it, ok)
	}
	if it, ok := byPath[npxDir]; !ok || !it.Eligible || it.Kind != "agent-cache" {
		t.Fatalf("expected trashable MCP/npx cache, got %+v (found=%v)", it, ok)
	}
	if it, ok := byPath[dockerModels]; !ok || it.Eligible || it.ID != "" {
		t.Fatalf("expected read-only Docker Model Runner dir, got %+v (found=%v)", it, ok)
	}
	if it, ok := byPath[windsurfCascade]; !ok || it.Eligible || it.Kind != "agent-data" {
		t.Fatalf("expected read-only Windsurf cascade dir, got %+v (found=%v)", it, ok)
	}
}
