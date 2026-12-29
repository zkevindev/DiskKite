package main

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"sync"

	"github.com/egoist/mygo"
	"github.com/zkevindev/DiskKite/internal/scan"
)

type aiModelState struct {
	mu      sync.Mutex
	visible map[string]bool
	tickets map[string]aiModelTicket
	confirm func(context.Context, []AIModelItem) (bool, error)
	trash   func(string) error
}

type aiModelTicket struct {
	item     AIModelItem
	targets  []string
	stamps   map[string]scan.Stamp
	isFolder bool
}

type AIModelItem struct {
	CacheAdvice
	Level          string `json:"level"`
	ID             string `json:"id,omitempty"`
	Kind           string `json:"kind,omitempty"` // "model" | "agent-cache" | "agent-data"
	Provider       string `json:"provider"`
	Name           string `json:"name"`
	Detail         string `json:"detail,omitempty"`
	Path           string `json:"path"`
	Bytes          int64  `json:"bytes"`
	ExclusiveBytes int64  `json:"exclusiveBytes"`
	SharedBlobs    int    `json:"sharedBlobs,omitempty"`
	ModifiedAt     int64  `json:"modifiedAt"`
	Eligible       bool   `json:"eligible"`
	Reason         string `json:"reason"`
}

type AIModelReport struct {
	ReadOnly      bool          `json:"readOnly"`
	Items         []AIModelItem `json:"items"`
	Bytes         int64         `json:"bytes"`
	EligibleBytes int64         `json:"eligibleBytes"`
	Warnings      int           `json:"warnings"`
}

var (
	ollamaDigest   = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
	ollamaBlobName = regexp.MustCompile(`^sha256-[0-9a-f]{64}$`)
	hfCacheDir     = regexp.MustCompile(`^(models|datasets)--[A-Za-z0-9._-]+--[A-Za-z0-9._-]+$`)
	modelWeights   = map[string]bool{".gguf": true, ".safetensors": true, ".bin": true, ".mlx": true, ".npz": true, ".pth": true, ".pt": true}
)

type ollamaManifest struct {
	Config struct {
		Digest string `json:"digest"`
		Size   int64  `json:"size"`
	} `json:"config"`
	Layers []struct {
		Digest string `json:"digest"`
		Size   int64  `json:"size"`
	} `json:"layers"`
}

func scanOllamaModels(ctx context.Context, home string) ([]aiModelTicket, int) {
	root := filepath.Join(home, ".ollama", "models")
	if _, err := os.Lstat(root); os.IsNotExist(err) {
		return nil, 0
	}
	if scan.CheckPath(root) != nil {
		return nil, 1
	}
	manifestsDir := filepath.Join(root, "manifests")
	blobsDir := filepath.Join(root, "blobs")
	warnings := 0

	type parsedManifest struct {
		name       string
		path       string
		modifiedAt int64
		digests    []string
	}
	var manifests []parsedManifest
	refCount := map[string]int{}

	if st, err := os.Lstat(manifestsDir); err == nil && st.IsDir() && scan.CheckPath(manifestsDir) == nil {
		_ = filepath.WalkDir(manifestsDir, func(path string, entry fs.DirEntry, walkErr error) error {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if walkErr != nil {
				warnings++
				return nil
			}
			if entry.IsDir() {
				if entry.Type()&os.ModeSymlink != 0 {
					return filepath.SkipDir
				}
				return nil
			}
			if entry.Type()&os.ModeSymlink != 0 || !entry.Type().IsRegular() || strings.HasPrefix(entry.Name(), ".") {
				return nil
			}
			info, err := entry.Info()
			if err != nil || info.Size() <= 0 || info.Size() > 1<<20 {
				warnings++
				return nil
			}
			f, err := os.Open(path)
			if err != nil {
				warnings++
				return nil
			}
			raw, readErr := io.ReadAll(io.LimitReader(f, 1<<20))
			_ = f.Close()
			if readErr != nil {
				warnings++
				return nil
			}
			var m ollamaManifest
			if json.Unmarshal(raw, &m) != nil {
				warnings++
				return nil
			}
			seen := map[string]bool{}
			var digests []string
			addDigest := func(d string) {
				if !ollamaDigest.MatchString(d) || seen[d] {
					return
				}
				seen[d] = true
				blob := "sha256-" + strings.TrimPrefix(d, "sha256:")
				digests = append(digests, blob)
				refCount[blob]++
			}
			addDigest(m.Config.Digest)
			for _, layer := range m.Layers {
				addDigest(layer.Digest)
			}
			rel, err := filepath.Rel(manifestsDir, path)
			if err != nil {
				warnings++
				return nil
			}
			parts := strings.Split(filepath.ToSlash(rel), "/")
			name := filepath.ToSlash(rel)
			if len(parts) >= 2 {
				tag := parts[len(parts)-1]
				repo := strings.Join(parts[:len(parts)-1], "/")
				repo = strings.TrimPrefix(repo, "registry.ollama.ai/library/")
				repo = strings.TrimPrefix(repo, "registry.ollama.ai/")
				name = repo + ":" + tag
			}
			manifests = append(manifests, parsedManifest{
				name:       name,
				path:       path,
				modifiedAt: info.ModTime().UnixMilli(),
				digests:    digests,
			})
			return nil
		})
	}

	blobMeta := map[string]scan.Stamp{}
	if st, err := os.Lstat(blobsDir); err == nil && st.IsDir() && scan.CheckPath(blobsDir) == nil {
		entries, err := os.ReadDir(blobsDir)
		if err != nil {
			warnings++
		} else {
			for _, entry := range entries {
				if ctx.Err() != nil {
					return nil, warnings
				}
				if !ollamaBlobName.MatchString(entry.Name()) || entry.IsDir() || entry.Type()&os.ModeSymlink != 0 {
					continue
				}
				p := filepath.Join(blobsDir, entry.Name())
				id, err := scan.Identify(p, false)
				if err != nil {
					warnings++
					continue
				}
				blobMeta[entry.Name()] = id
			}
		}
	}

	var out []aiModelTicket
	for _, m := range manifests {
		if ctx.Err() != nil {
			return nil, warnings
		}
		stamp, err := scan.Identify(m.path, false)
		if err != nil {
			warnings++
			continue
		}
		var total, exclusive int64
		shared := 0
		modified := m.modifiedAt
		targets := []string{m.path}
		stamps := map[string]scan.Stamp{m.path: stamp}
		for _, blob := range m.digests {
			meta, ok := blobMeta[blob]
			if !ok {
				continue
			}
			total += meta.Allocated
			modified = max(modified, meta.Modified/1e6)
			if refCount[blob] == 1 {
				exclusive += meta.Allocated
				p := filepath.Join(blobsDir, blob)
				targets = append(targets, p)
				stamps[p] = meta
			} else {
				shared++
			}
		}
		reason := "可移到系统回收站"
		if shared > 0 && exclusive == 0 {
			reason = "权重块均与其他标签共用，仅移除清单"
		} else if shared > 0 {
			reason = fmt.Sprintf("含 %d 个共用权重块，仅移走独占块", shared)
		}
		out = append(out, aiModelTicket{
			item: AIModelItem{
				Kind:           "model",
				Provider:       "Ollama",
				Name:           m.name,
				Path:           m.path,
				Bytes:          total,
				ExclusiveBytes: exclusive,
				SharedBlobs:    shared,
				ModifiedAt:     modified,
				Eligible:       true,
				Reason:         reason,
			},
			targets: targets,
			stamps:  stamps,
		})
	}

	// Detect orphan blobs unreferenced by any valid manifest.
	var orphanTargets []string
	orphanStamps := map[string]scan.Stamp{}
	var orphanBytes, orphanMod int64
	if warnings == 0 {
		for name, meta := range blobMeta {
			if refCount[name] == 0 {
				p := filepath.Join(blobsDir, name)
				orphanTargets = append(orphanTargets, p)
				orphanStamps[p] = meta
				orphanBytes += meta.Allocated
				orphanMod = max(orphanMod, meta.Modified/1e6)
			}
		}
	}
	if len(orphanTargets) > 0 {
		sort.Strings(orphanTargets)
		out = append(out, aiModelTicket{
			item: AIModelItem{
				Kind:           "model",
				Provider:       "Ollama",
				Name:           fmt.Sprintf("未引用模型块 (%d 个)", len(orphanTargets)),
				Path:           blobsDir,
				Bytes:          orphanBytes,
				ExclusiveBytes: orphanBytes,
				ModifiedAt:     orphanMod,
				Eligible:       true,
				Reason:         "无清单引用，可能来自中断下载",
			},
			targets: orphanTargets,
			stamps:  orphanStamps,
		})
	}
	return out, warnings
}

func scanHFModels(ctx context.Context, home string) ([]aiModelTicket, int) {
	root := filepath.Join(home, ".cache", "huggingface", "hub")
	if _, err := os.Lstat(root); os.IsNotExist(err) {
		return nil, 0
	}
	if scan.CheckPath(root) != nil {
		return nil, 1
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, 1
	}
	var out []aiModelTicket
	warnings := 0
	for _, entry := range entries {
		if ctx.Err() != nil {
			return nil, warnings
		}
		if !entry.IsDir() || entry.Type()&os.ModeSymlink != 0 || !hfCacheDir.MatchString(entry.Name()) {
			continue
		}
		dir := filepath.Join(root, entry.Name())
		stamp, err := scan.Identify(dir, true)
		if err != nil {
			warnings++
			continue
		}
		res, err := scan.Tree(ctx, dir, nil)
		if err != nil {
			warnings++
			continue
		}
		warnings += res.Warnings
		kindLabel := "模型"
		rest := strings.TrimPrefix(entry.Name(), "models--")
		if strings.HasPrefix(entry.Name(), "datasets--") {
			kindLabel = "数据集"
			rest = strings.TrimPrefix(entry.Name(), "datasets--")
		}
		name := strings.Replace(rest, "--", "/", 1)
		eligible := res.Warnings == 0 && !hasGitDir(dir)
		reason := "Hugging Face " + kindLabel + "缓存"
		if !eligible {
			reason = "含 Git 目录或无法完整统计"
		}
		out = append(out, aiModelTicket{
			item: AIModelItem{
				Kind:           "model",
				Provider:       "Hugging Face",
				Name:           name,
				Path:           dir,
				Bytes:          res.Bytes,
				ExclusiveBytes: res.Bytes,
				ModifiedAt:     max(res.LatestModifiedAt, res.ModifiedAt),
				Eligible:       eligible,
				Reason:         reason,
			},
			targets:  []string{dir},
			stamps:   map[string]scan.Stamp{dir: stamp},
			isFolder: true,
		})
	}
	return out, warnings
}

func scanLMStudioModels(ctx context.Context, home string) ([]aiModelTicket, int) {
	roots := []string{
		filepath.Join(home, ".lmstudio", "models"),
		filepath.Join(home, ".cache", "lm-studio", "models"),
	}
	var out []aiModelTicket
	warnings := 0
	seen := map[string]bool{}
	for _, root := range roots {
		if _, err := os.Lstat(root); os.IsNotExist(err) {
			continue
		}
		if scan.CheckPath(root) != nil {
			warnings++
			continue
		}
		publishers, err := os.ReadDir(root)
		if err != nil {
			warnings++
			continue
		}
		for _, pub := range publishers {
			if ctx.Err() != nil {
				return nil, warnings
			}
			if !pub.IsDir() || pub.Type()&os.ModeSymlink != 0 || strings.HasPrefix(pub.Name(), ".") {
				continue
			}
			pubDir := filepath.Join(root, pub.Name())
			repos, err := os.ReadDir(pubDir)
			if err != nil {
				warnings++
				continue
			}
			for _, repo := range repos {
				if ctx.Err() != nil {
					return nil, warnings
				}
				if !repo.IsDir() || repo.Type()&os.ModeSymlink != 0 || strings.HasPrefix(repo.Name(), ".") {
					continue
				}
				dir := filepath.Join(pubDir, repo.Name())
				if seen[dir] {
					continue
				}
				seen[dir] = true
				hasWeight := false
				res, err := scan.Tree(ctx, dir, func(rel string, _ int64, _ int64, _ fs.FileMode) {
					if modelWeights[strings.ToLower(filepath.Ext(rel))] {
						hasWeight = true
					}
				})
				if err != nil {
					warnings++
					continue
				}
				if !hasWeight {
					continue
				}
				warnings += res.Warnings
				stamp, err := scan.Identify(dir, true)
				if err != nil {
					warnings++
					continue
				}
				eligible := res.Warnings == 0 && !hasGitDir(dir)
				reason := "LM Studio 本地模型"
				if !eligible {
					reason = "含 Git 目录或无法完整统计"
				}
				out = append(out, aiModelTicket{
					item: AIModelItem{
						Kind:           "model",
						Provider:       "LM Studio",
						Name:           pub.Name() + "/" + repo.Name(),
						Path:           dir,
						Bytes:          res.Bytes,
						ExclusiveBytes: res.Bytes,
						ModifiedAt:     max(res.LatestModifiedAt, res.ModifiedAt),
						Eligible:       eligible,
						Reason:         reason,
					},
					targets:  []string{dir},
					stamps:   map[string]scan.Stamp{dir: stamp},
					isFolder: true,
				})
			}
		}
	}
	return out, warnings
}

func inspectAIDir(ctx context.Context, kind, provider, name, detail, dir string, eligible bool, reason string) (aiModelTicket, bool, int) {
	st, err := os.Lstat(dir)
	if err != nil || !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
		return aiModelTicket{}, false, 0
	}
	if scan.CheckPath(dir) != nil {
		return aiModelTicket{}, false, 1
	}
	stamp, err := scan.Identify(dir, true)
	if err != nil {
		return aiModelTicket{}, false, 1
	}
	res, err := scan.Tree(ctx, dir, nil)
	if err != nil {
		return aiModelTicket{}, false, 1
	}
	if res.Bytes <= 0 {
		return aiModelTicket{}, false, res.Warnings
	}
	if eligible {
		if res.Warnings > 0 {
			eligible = false
			reason = "无法完整统计"
		} else if hasGitDir(dir) {
			eligible = false
			reason = "含 Git 目录"
		}
	}
	t := aiModelTicket{
		item: AIModelItem{
			Kind:           kind,
			Provider:       provider,
			Name:           name,
			Detail:         detail,
			Path:           dir,
			Bytes:          res.Bytes,
			ExclusiveBytes: res.Bytes,
			ModifiedAt:     max(res.LatestModifiedAt, res.ModifiedAt),
			Eligible:       eligible,
			Reason:         reason,
		},
		targets:  []string{dir},
		stamps:   map[string]scan.Stamp{dir: stamp},
		isFolder: true,
	}
	return t, true, res.Warnings
}

func inspectAIFile(ctx context.Context, kind, provider, name, detail, file string, eligible bool, reason string) (aiModelTicket, bool, int) {
	if ctx.Err() != nil {
		return aiModelTicket{}, false, 0
	}
	st, err := os.Lstat(file)
	if err != nil || !st.Mode().IsRegular() || st.Mode()&os.ModeSymlink != 0 {
		return aiModelTicket{}, false, 0
	}
	if scan.CheckPath(file) != nil {
		return aiModelTicket{}, false, 1
	}
	stamp, err := scan.Identify(file, false)
	if err != nil || stamp.Allocated <= 0 {
		return aiModelTicket{}, false, 0
	}
	t := aiModelTicket{
		item: AIModelItem{
			Kind:           kind,
			Provider:       provider,
			Name:           name,
			Detail:         detail,
			Path:           file,
			Bytes:          stamp.Allocated,
			ExclusiveBytes: stamp.Allocated,
			ModifiedAt:     stamp.Modified / 1e6,
			Eligible:       eligible,
			Reason:         reason,
		},
		targets:  []string{file},
		stamps:   map[string]scan.Stamp{file: stamp},
		isFolder: false,
	}
	return t, true, 0
}

func scanExtraModelCaches(ctx context.Context, home string) ([]aiModelTicket, int) {
	_, appSupportBase := ideBaseDirs(home, runtime.GOOS)
	var out []aiModelTicket
	warnings := 0

	// ModelScope Hub subdirectories
	msRoot := filepath.Join(home, ".cache", "modelscope", "hub")
	if entries, err := os.ReadDir(msRoot); err == nil && scan.CheckPath(msRoot) == nil {
		for _, e := range entries {
			if ctx.Err() != nil {
				return out, warnings
			}
			if !e.IsDir() || e.Type()&os.ModeSymlink != 0 || strings.HasPrefix(e.Name(), ".") {
				continue
			}
			t, ok, w := inspectAIDir(ctx, "model", "ModelScope", e.Name(), "魔搭本地模型缓存", filepath.Join(msRoot, e.Name()), true, "可重新下载 · 可移入回收站")
			warnings += w
			if ok {
				out = append(out, t)
			}
		}
	}

	type spec struct {
		provider, name, detail, dir, reason string
		eligible                            bool
	}
	specs := []spec{
		{"Hugging Face", "Xet 分块缓存 (xet)", "~/.cache/huggingface/xet", filepath.Join(home, ".cache", "huggingface", "xet"), "可重新下载 · 可移入回收站", true},
		{"PyTorch", "Torch Hub 模型缓存", "~/.cache/torch/hub", filepath.Join(home, ".cache", "torch", "hub"), "可重新下载 · 可移入回收站", true},
		{"Whisper", "Whisper 语音模型缓存", "~/.cache/whisper", filepath.Join(home, ".cache", "whisper"), "可重新下载 · 可移入回收站", true},
		{"MLX", "MLX 本地模型与编译缓存", "~/.cache/mlx", filepath.Join(home, ".cache", "mlx"), "可重新下载 · 可移入回收站", true},
		{"vLLM", "vLLM 推理编译缓存", "~/.cache/vllm", filepath.Join(home, ".cache", "vllm"), "可重建缓存 · 可移入回收站", true},
		{"FastEmbed", "FastEmbed 向量模型缓存", "~/.cache/fastembed", filepath.Join(home, ".cache", "fastembed"), "可重新下载 · 可移入回收站", true},
		{"Docker Model Runner", "Docker 本地模型目录", "~/.docker/models（由 Docker 管理）", filepath.Join(home, ".docker", "models"), "由 Docker 管理（只读保护）", false},
		{"ComfyUI", "ComfyUI 本地模型目录", "含自建或手动下载模型（只读展示）", filepath.Join(appSupportBase, "ComfyUI", "models"), "本地模型目录（只读保护）", false},
		{"ComfyUI", "ComfyUI 模型目录 (~/ComfyUI)", "~/ComfyUI/models（只读展示）", filepath.Join(home, "ComfyUI", "models"), "本地模型目录（只读保护）", false},
		{"ComfyUI", "ComfyUI 临时生图缓存", "ComfyUI/temp", filepath.Join(appSupportBase, "ComfyUI", "temp"), "临时渲染缓存 · 可移入回收站", true},
		{"ComfyUI", "ComfyUI 临时缓存 (~/ComfyUI)", "~/ComfyUI/temp", filepath.Join(home, "ComfyUI", "temp"), "临时渲染缓存 · 可移入回收站", true},
		{"DiffusionBee", "DiffusionBee 本地生图模型", "~/.diffusionbee/models", filepath.Join(home, ".diffusionbee", "models"), "本地模型目录（只读保护）", false},
		{"Jan", "Jan 本地模型目录", "含本地模型权重（只读展示）", filepath.Join(home, "jan", "models"), "本地模型目录（只读保护）", false},
		{"GPT4All", "GPT4All 本地模型缓存", "含本地模型权重（只读展示）", filepath.Join(home, ".cache", "gpt4all"), "本地模型目录（只读保护）", false},
	}
	for _, sp := range specs {
		if ctx.Err() != nil {
			return out, warnings
		}
		t, ok, w := inspectAIDir(ctx, "model", sp.provider, sp.name, sp.detail, sp.dir, sp.eligible, sp.reason)
		warnings += w
		if ok {
			out = append(out, t)
		}
	}
	return out, warnings
}

func scanLocalAIAgents(ctx context.Context, home string) ([]aiModelTicket, int) {
	cacheBase, appSupportBase := ideBaseDirs(home, runtime.GOOS)
	var out []aiModelTicket
	warnings := 0

	type dirTarget struct {
		kind, provider, name, detail, dir, reason string
		eligible                                  bool
	}
	var targets []dirTarget

	// 1. Codex CLI & Desktop
	codexDir := filepath.Join(home, ".codex")
	targets = append(targets,
		dirTarget{"agent-cache", "Codex", "临时目录 (.tmp)", "~/.codex/.tmp", filepath.Join(codexDir, ".tmp"), "Agent 临时缓存 · 可移入回收站", true},
		dirTarget{"agent-cache", "Codex", "临时文件 (tmp)", "~/.codex/tmp", filepath.Join(codexDir, "tmp"), "Agent 临时缓存 · 可移入回收站", true},
		dirTarget{"agent-cache", "Codex", "本地缓存 (cache)", "~/.codex/cache", filepath.Join(codexDir, "cache"), "可重建缓存 · 可移入回收站", true},
		dirTarget{"agent-cache", "Codex", "Shell 快照 (shell_snapshots)", "~/.codex/shell_snapshots", filepath.Join(codexDir, "shell_snapshots"), "Agent 临时快照 · 可移入回收站", true},
		dirTarget{"agent-cache", "Codex", "运行日志 (log)", "~/.codex/log", filepath.Join(codexDir, "log"), "AI 代理日志缓存 · 可移入回收站", true},
		dirTarget{"agent-data", "Codex", "可视化作品 (visualizations)", "~/.codex/visualizations", filepath.Join(codexDir, "visualizations"), "含用户生成的作品（只读保护）", false},
		dirTarget{"agent-cache", "Codex", "运行时缓存 (codex-runtimes)", "~/.cache/codex-runtimes", filepath.Join(home, ".cache", "codex-runtimes"), "可重新下载 · 可移入回收站", true},
		dirTarget{"agent-cache", "Codex", "桌面端缓存 (Caches/Codex)", "Library/Caches/Codex", filepath.Join(cacheBase, "Codex"), "Agent 应用缓存 · 可移入回收站", true},
		dirTarget{"agent-cache", "Codex", "桌面端缓存 (com.openai.codex)", "Library/Caches/com.openai.codex", filepath.Join(cacheBase, "com.openai.codex"), "Agent 应用缓存 · 可移入回收站", true},
		dirTarget{"agent-data", "Codex", "代码工作树 (worktrees)", "~/.codex/worktrees（含本地分支工作区）", filepath.Join(codexDir, "worktrees"), "含本地工作树（只读保护）", false},
		dirTarget{"agent-data", "Codex", "会话历史 (sessions)", "~/.codex/sessions（含对话记录）", filepath.Join(codexDir, "sessions"), "含对话历史（只读保护）", false},
		dirTarget{"agent-data", "Codex", "归档会话 (archived_sessions)", "~/.codex/archived_sessions（含归档对话）", filepath.Join(codexDir, "archived_sessions"), "含对话历史（只读保护）", false},
		dirTarget{"agent-data", "Codex", "产物会话 (artifact-sessions)", "Codex/artifact-sessions（含任务产物）", filepath.Join(appSupportBase, "Codex", "artifact-sessions"), "含任务产物（只读保护）", false},
	)

	// 2. Claude Code & Claude Desktop
	claudeDir := filepath.Join(home, ".claude")
	targets = append(targets,
		dirTarget{"agent-cache", "Claude Code", "调试日志 (debug)", "~/.claude/debug", filepath.Join(claudeDir, "debug"), "AI 代理日志缓存 · 可移入回收站", true},
		dirTarget{"agent-cache", "Claude Code", "Shell 快照 (shell-snapshots)", "~/.claude/shell-snapshots", filepath.Join(claudeDir, "shell-snapshots"), "AI 代理临时快照 · 可移入回收站", true},
		dirTarget{"agent-cache", "Claude Code", "文件编辑快照 (file-history)", "~/.claude/file-history", filepath.Join(claudeDir, "file-history"), "历史编辑缓存 · 核对后可移入回收站", true},
		dirTarget{"agent-cache", "Claude Code", "临时任务缓存 (todos)", "~/.claude/todos", filepath.Join(claudeDir, "todos"), "过期任务缓存 · 可移入回收站", true},
		dirTarget{"agent-cache", "Claude Code", "特性标记缓存 (statsig)", "~/.claude/statsig", filepath.Join(claudeDir, "statsig"), "可重建缓存 · 可移入回收站", true},
		dirTarget{"agent-cache", "Claude Code", "粘贴与图片缓存 (paste-cache)", "~/.claude/paste-cache", filepath.Join(claudeDir, "paste-cache"), "Agent 临时缓存 · 可移入回收站", true},
		dirTarget{"agent-cache", "Claude Code", "图片缓存 (image-cache)", "~/.claude/image-cache", filepath.Join(claudeDir, "image-cache"), "Agent 临时缓存 · 可移入回收站", true},
		dirTarget{"agent-data", "Claude Code", "会话历史记录 (projects)", "~/.claude/projects（含对话记录）", filepath.Join(claudeDir, "projects"), "含对话历史（只读保护）", false},
		dirTarget{"agent-data", "Claude Desktop", "本地组件 (claude-code)", "Claude/claude-code（本地运行环境）", filepath.Join(appSupportBase, "Claude", "claude-code"), "Agent 运行数据（只读保护）", false},
		dirTarget{"agent-data", "Claude Desktop", "本地沙盒镜像 (claude-code-vm)", "Claude/claude-code-vm（本地 VM）", filepath.Join(appSupportBase, "Claude", "claude-code-vm"), "本地 VM 环境（只读保护）", false},
		dirTarget{"agent-data", "Claude Desktop", "本地 Agent 会话", "Claude/local-agent-mode-sessions", filepath.Join(appSupportBase, "Claude", "local-agent-mode-sessions"), "含对话历史（只读保护）", false},
	)

	// 3. Cursor Agent (versioned CLI + compile cache + extensions)
	cursorVersRoot := filepath.Join(home, ".local", "share", "cursor-agent", "versions")
	if entries, err := os.ReadDir(cursorVersRoot); err == nil && scan.CheckPath(cursorVersRoot) == nil {
		type verEntry struct {
			name string
			path string
			mod  int64
		}
		var vers []verEntry
		for _, e := range entries {
			if !e.IsDir() || e.Type()&os.ModeSymlink != 0 || strings.HasPrefix(e.Name(), ".") {
				continue
			}
			info, infoErr := e.Info()
			var mod int64
			if infoErr == nil {
				mod = info.ModTime().UnixNano()
			}
			vers = append(vers, verEntry{name: e.Name(), path: filepath.Join(cursorVersRoot, e.Name()), mod: mod})
		}
		if len(vers) > 0 {
			sort.Slice(vers, func(i, j int) bool {
				if vers[i].name != vers[j].name {
					return vers[i].name > vers[j].name
				}
				return vers[i].mod > vers[j].mod
			})
			for i, v := range vers {
				if ctx.Err() != nil {
					return out, warnings
				}
				if i == 0 {
					t, ok, w := inspectAIDir(ctx, "agent-data", "Cursor Agent", "最新版本 ("+v.name+")", "~/.local/share/cursor-agent/versions/"+v.name, v.path, false, "当前最新版本（受保护）")
					warnings += w
					if ok {
						out = append(out, t)
					}
				} else {
					t, ok, w := inspectAIDir(ctx, "agent-cache", "Cursor Agent", "旧版运行时 ("+v.name+")", "已有更新版本 "+vers[0].name, v.path, true, "历史版本 · 核对后可移入回收站")
					warnings += w
					if ok {
						out = append(out, t)
					}
				}
			}
		}
	}
	targets = append(targets,
		dirTarget{"agent-cache", "Cursor Agent", "编译缓存 (cursor-compile-cache)", "Library/Caches/cursor-compile-cache", filepath.Join(cacheBase, "cursor-compile-cache"), "可重建缓存 · 可移入回收站", true},
		dirTarget{"agent-data", "Cursor", "已安装扩展 (extensions)", "~/.cursor/extensions", filepath.Join(home, ".cursor", "extensions"), "编辑器与 Agent 扩展（只读保护）", false},
	)

	// 4. OpenCode
	targets = append(targets,
		dirTarget{"agent-cache", "OpenCode", "本地缓存 (cache/opencode)", "~/.cache/opencode", filepath.Join(home, ".cache", "opencode"), "可重建缓存 · 可移入回收站", true},
		dirTarget{"agent-cache", "OpenCode", "运行日志 (log)", "~/.local/share/opencode/log", filepath.Join(home, ".local", "share", "opencode", "log"), "AI 代理日志缓存 · 可移入回收站", true},
		dirTarget{"agent-data", "OpenCode", "恢复快照 (snapshot)", "~/.local/share/opencode/snapshot", filepath.Join(home, ".local", "share", "opencode", "snapshot"), "含历史恢复快照（只读保护）", false},
		dirTarget{"agent-data", "OpenCode", "会话存储 (storage)", "~/.local/share/opencode/storage", filepath.Join(home, ".local", "share", "opencode", "storage"), "含对话历史（只读保护）", false},
	)
	if t, ok, w := inspectAIFile(ctx, "agent-data", "OpenCode", "本地数据库 (opencode.db)", "~/.local/share/opencode/opencode.db", filepath.Join(home, ".local", "share", "opencode", "opencode.db"), false, "含对话数据库（只读保护）"); ok {
		warnings += w
		out = append(out, t)
	} else {
		warnings += w
	}

	// 5. Worktree Desk / T3 Code / Orca (local Agent workspace hosts)
	targets = append(targets,
		dirTarget{"agent-cache", "Worktree Desk", "历史更新备份 (update-backups)", "~/.worktree-desk/update-backups", filepath.Join(home, ".worktree-desk", "update-backups"), "旧版更新备份 · 核对后可移入回收站", true},
		dirTarget{"agent-cache", "T3 Code", "更新下载缓存 (t3code-updater)", "Library/Caches/t3code-updater", filepath.Join(cacheBase, "t3code-updater"), "更新器缓存 · 可移入回收站", true},
		dirTarget{"agent-cache", "Orca", "更新下载缓存 (orca-updater)", "Library/Caches/orca-updater", filepath.Join(cacheBase, "orca-updater"), "更新器缓存 · 可移入回收站", true},
		dirTarget{"agent-cache", "Orca", "应用缓存 (com.stablyai.orca)", "Library/Caches/com.stablyai.orca", filepath.Join(cacheBase, "com.stablyai.orca"), "Agent 应用缓存 · 可移入回收站", true},
		dirTarget{"agent-data", "Worktree Desk", "用户与代理数据 (userdata)", "~/.worktree-desk/userdata（含会话与插件）", filepath.Join(home, ".worktree-desk", "userdata"), "含对话历史与配置（只读保护）", false},
		dirTarget{"agent-data", "Worktree Desk", "工作树目录 (worktrees)", "~/.worktree-desk/worktrees", filepath.Join(home, ".worktree-desk", "worktrees"), "含本地工作树（只读保护）", false},
		dirTarget{"agent-data", "T3 Code", "用户与代理数据 (userdata)", "~/.t3/userdata", filepath.Join(home, ".t3", "userdata"), "含对话历史与配置（只读保护）", false},
		dirTarget{"agent-data", "T3 Code", "工作树目录 (worktrees)", "~/.t3/worktrees", filepath.Join(home, ".t3", "worktrees"), "含本地工作树（只读保护）", false},
		dirTarget{"agent-data", "T3 Code", "桌面端应用数据 (t3code-v2)", "Application Support/t3code-v2", filepath.Join(appSupportBase, "t3code-v2"), "Agent 运行数据（只读保护）", false},
		dirTarget{"agent-data", "Orca", "桌面端应用数据 (orca)", "Application Support/orca", filepath.Join(appSupportBase, "orca"), "Agent 运行数据（只读保护）", false},
	)

	// 6. Gemini / Antigravity / Kiro / Trae / Aider / Cline / Roo Code / Desktop AI Apps
	targets = append(targets,
		dirTarget{"agent-cache", "Gemini", "其他桌面缓存", "不含单列的更新镜像", filepath.Join(cacheBase, "com.google.GeminiMacOS"), "包含用户缓存，仅允许单独核对更新镜像", false},
		dirTarget{"agent-data", "Gemini", "本地代理数据 (~/.gemini)", "~/.gemini（含配置与会话）", filepath.Join(home, ".gemini"), "含对话历史与配置（只读保护）", false},
		dirTarget{"agent-data", "Antigravity", "本地代理数据 (~/.antigravity_cockpit)", "~/.antigravity_cockpit", filepath.Join(home, ".antigravity_cockpit"), "Agent 运行数据（只读保护）", false},
		dirTarget{"agent-data", "Local Agents", "共享代理与技能 (~/.agents)", "~/.agents", filepath.Join(home, ".agents"), "含本地技能与配置（只读保护）", false},
		dirTarget{"agent-data", "Kiro", "Agent 数据 (~/.kiro/crew)", "~/.kiro/crew", filepath.Join(home, ".kiro", "crew"), "Agent 运行数据（只读保护）", false},
		dirTarget{"agent-data", "Trae", "扩展目录 (~/.trae/extensions)", "~/.trae/extensions", filepath.Join(home, ".trae", "extensions"), "编辑器与 Agent 扩展（只读保护）", false},
		dirTarget{"agent-data", "Trae CN", "扩展目录 (~/.trae-cn/extensions)", "~/.trae-cn/extensions", filepath.Join(home, ".trae-cn", "extensions"), "编辑器与 Agent 扩展（只读保护）", false},
		dirTarget{"agent-cache", "MCP / npx", "npx 临时包缓存 (~/.npm/_npx)", "~/.npm/_npx（MCP Server 与 CLI 临时运行包）", filepath.Join(home, ".npm", "_npx"), "可重新拉取 · 可移入回收站", true},
		dirTarget{"agent-cache", "Windsurf", "应用缓存 (com.exafunction.windsurf)", "Library/Caches/com.exafunction.windsurf", filepath.Join(cacheBase, "com.exafunction.windsurf"), "Agent 应用缓存 · 可移入回收站", true},
		dirTarget{"agent-data", "Windsurf", "Cascade 会话记录", "~/.codeium/windsurf/cascade", filepath.Join(home, ".codeium", "windsurf", "cascade"), "含对话历史（只读保护）", false},
		dirTarget{"agent-cache", "Goose", "本地缓存 (~/.cache/goose)", "~/.cache/goose", filepath.Join(home, ".cache", "goose"), "可重建缓存 · 可移入回收站", true},
		dirTarget{"agent-data", "Goose", "会话历史 (~/.local/share/goose/sessions)", "~/.local/share/goose/sessions", filepath.Join(home, ".local", "share", "goose", "sessions"), "含对话历史（只读保护）", false},
		dirTarget{"agent-cache", "Continue", "代码索引缓存 (~/.continue/index)", "~/.continue/index", filepath.Join(home, ".continue", "index"), "可重建索引缓存 · 可移入回收站", true},
		dirTarget{"agent-data", "Continue", "会话历史 (~/.continue/sessions)", "~/.continue/sessions", filepath.Join(home, ".continue", "sessions"), "含对话历史（只读保护）", false},
	)
	for _, aiderName := range []string{".aider.tags.cache.v3", ".aider.tags.cache.v4"} {
		targets = append(targets, dirTarget{
			"agent-cache", "Aider", "代码索引缓存 (" + aiderName + ")", "~/" + aiderName,
			filepath.Join(home, aiderName), "可重建索引缓存 · 可移入回收站", true,
		})
	}

	// Electron caches inside desktop AI / Agent apps
	electronApps := []struct{ provider, folder string }{
		{"Codex", "Codex"},
		{"Claude Desktop", "Claude"},
		{"Antigravity", "Antigravity"},
		{"Antigravity", "Antigravity IDE"},
		{"Kiro", "Kiro"},
		{"Trae", "Trae"},
		{"Trae CN", "Trae CN"},
		{"Cherry Studio", "CherryStudio"},
		{"Chatbox", "xyz.chatboxapp.app"},
	}
	for _, app := range electronApps {
		base := filepath.Join(appSupportBase, app.folder)
		if st, err := os.Lstat(base); err != nil || !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
			continue
		}
		for _, sub := range []struct{ dir, label string }{
			{"Cache", "网页缓存 (Cache)"},
			{"Code Cache", "编译缓存 (Code Cache)"},
			{"GPUCache", "GPU 缓存 (GPUCache)"},
			{"GraphiteDawnCache", "图形渲染缓存 (GraphiteDawnCache)"},
			{"component_crx_cache", "组件缓存 (component_crx_cache)"},
		} {
			targets = append(targets, dirTarget{
				"agent-cache", app.provider, app.provider + " " + sub.label,
				app.folder + "/" + sub.dir, filepath.Join(base, sub.dir),
				"可重建缓存 · 可移入回收站", true,
			})
		}
	}

	// Cline & Roo Code task histories inside VS Code / Cursor / Windsurf (read-only)
	for _, editor := range []string{"Code", "Cursor", "Windsurf"} {
		for _, ext := range []struct{ label, id string }{
			{"Cline", "saoudrizwan.claude-dev"},
			{"Roo Code", "rooveterinaryinc.roo-cline"},
		} {
			p := filepath.Join(appSupportBase, editor, "User", "globalStorage", ext.id, "tasks")
			targets = append(targets, dirTarget{
				"agent-data", ext.label, editor + " 任务历史记录", ext.id + "/tasks（含代理对话与截图）",
				p, "含历史任务（只读保护）", false,
			})
		}
	}

	seen := map[string]bool{}
	for _, tg := range targets {
		if ctx.Err() != nil {
			return out, warnings
		}
		cleanPath := filepath.Clean(tg.dir)
		if seen[cleanPath] {
			continue
		}
		seen[cleanPath] = true
		t, ok, w := inspectAIDir(ctx, tg.kind, tg.provider, tg.name, tg.detail, cleanPath, tg.eligible, tg.reason)
		if ok && tg.provider == "Gemini" && tg.kind == "agent-cache" {
			updates, uw := geminiUpdates(ctx, filepath.Join(cleanPath, "Updates"))
			warnings += uw
			for _, update := range updates {
				t.item.Bytes = max(0, t.item.Bytes-update.item.Bytes)
				t.item.ExclusiveBytes = max(0, t.item.ExclusiveBytes-update.item.ExclusiveBytes)
				out = append(out, update)
			}
			ok = t.item.Bytes > 0
		}
		warnings += w
		if ok {
			out = append(out, t)
		}
	}
	return out, warnings
}

func hasGitDir(dir string) bool {
	_, err := os.Lstat(filepath.Join(dir, ".git"))
	return !os.IsNotExist(err)
}

func scanAIModels(ctx context.Context, home string) (AIModelReport, []aiModelTicket, error) {
	if err := ctx.Err(); err != nil {
		return AIModelReport{}, nil, err
	}
	var tickets []aiModelTicket
	warnings := 0
	scanners := []func(context.Context, string) ([]aiModelTicket, int){
		scanOllamaModels,
		scanHFModels,
		scanLMStudioModels,
		scanExtraModelCaches,
		scanLocalAIAgents,
	}
	for _, fn := range scanners {
		list, w := fn(ctx, home)
		if err := ctx.Err(); err != nil {
			return AIModelReport{}, nil, err
		}
		tickets = append(tickets, list...)
		warnings += w
	}
	state := newInspection(ctx)
	ctx = withBundleIndex(ctx, home)

	for j := range tickets {
		if ctx.Err() != nil {
			return AIModelReport{}, nil, ctx.Err()
		}
		i := &tickets[j].item

		grade := agentGrade(ctx, home, i)
		if i.Eligible {
			i.Impact = agentCost(i)
		}
		i.Level = state.assessCache(i.Provider, i.Path, &i.Eligible, &i.Reason, grade, &i.CacheAdvice)
	}
	if ctx.Err() != nil {
		return AIModelReport{}, nil, ctx.Err()
	}
	sort.SliceStable(tickets, func(i, j int) bool {
		if tickets[i].item.Eligible != tickets[j].item.Eligible {
			return tickets[i].item.Eligible
		}
		if tickets[i].item.ExclusiveBytes != tickets[j].item.ExclusiveBytes {
			return tickets[i].item.ExclusiveBytes > tickets[j].item.ExclusiveBytes
		}
		return tickets[i].item.Bytes > tickets[j].item.Bytes
	})
	report := AIModelReport{ReadOnly: true, Items: make([]AIModelItem, 0, len(tickets)), Warnings: warnings}
	for _, t := range tickets {
		report.Items = append(report.Items, t.item)
		report.Bytes += t.item.ExclusiveBytes
		if t.item.Eligible {
			report.EligibleBytes += t.item.ExclusiveBytes
		}
	}
	return report, tickets, nil
}

func (d *Disk) AIModels(ctx context.Context) (AIModelReport, error) {
	s := &d.aiModels
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tickets = nil
	report, tickets, err := scanAIModels(d.inspectionContext(ctx), d.home)
	if err != nil {
		return AIModelReport{}, err
	}
	s.visible = map[string]bool{}
	s.tickets = map[string]aiModelTicket{}
	protected := d.protectedChecker()
	report.EligibleBytes = 0
	for i, t := range tickets {
		s.visible[t.item.Path] = true
		if t.item.Eligible && protected != nil && protected(t.item.Path) {
			report.Items[i].Eligible = false
			report.Items[i].Level = keep
			report.Items[i].Reason = "已加入永久保护"
			continue
		}
		if t.item.Eligible {
			id := rand.Text()
			t.item.ID = id
			s.tickets[id] = t
			report.Items[i].ID = id
			report.EligibleBytes += t.item.ExclusiveBytes
			report.ReadOnly = false
		}
	}
	return report, nil
}

func confirmAIModels(ctx context.Context, items []AIModelItem) (bool, error) {
	parent := confirmationWindow(ctx)
	if parent == nil {
		return false, errors.New("请通过应用窗口确认")
	}
	var lines []string
	var total int64
	for _, item := range items {
		lines = append(lines, fmt.Sprintf("%s · %s (%s)", item.Provider, item.Name, item.Path))
		total += item.ExclusiveBytes
	}
	answer, err := mygo.Dialog.Message(mygo.MessageOptions{
		Parent:  parent,
		Title:   "DiskKite",
		Type:    mygo.MessageWarning,
		Message: fmt.Sprintf("将 %d 项本地 AI 模型或 Agent 缓存移到系统回收站？", len(items)),
		Detail:  previewDialogLines(lines, 12) + fmt.Sprintf("\n\n预计可释放独占空间 %.1f MiB。移到系统回收站后可恢复，清空回收站后才会释放空间。共用的 Ollama 模型块与只读会话/工作树受保护，请先停止正在运行的模型或 Agent 进程。", float64(total)/(1<<20)),
		Buttons: []string{"取消", "移到系统回收站"}, DefaultButton: 0, CancelButton: 0, DestructiveButtons: []int{1},
	})
	return answer.Button == 1, err
}

func (d *Disk) TrashAIModels(ctx context.Context, ids []string) (ProjectResult, error) {
	s := &d.aiModels
	s.mu.Lock()
	defer s.mu.Unlock()
	var out ProjectResult
	if len(ids) == 0 || len(ids) > 100 {
		return out, errors.New("请勾选 1 至 100 项本地模型或 Agent 缓存")
	}
	seen := map[string]bool{}
	var chosen []aiModelTicket
	var display []AIModelItem
	for _, id := range ids {
		ticket, ok := s.tickets[id]
		if !ok || seen[id] {
			return out, staleFiles
		}
		seen[id] = true
		chosen = append(chosen, ticket)
		display = append(display, ticket.item)
	}
	if !isPresetApproved(ctx) {
		confirm := s.confirm
		if confirm == nil {
			confirm = confirmAIModels
		}
		ok, err := confirm(ctx, display)
		if err != nil {
			return out, err
		}
		if !ok {
			return ProjectResult{Cancelled: true}, nil
		}
	}
	s.tickets = nil
	if !d.moving.CompareAndSwap(false, true) {
		return out, errors.New("另一项操作正在进行")
	}
	defer d.moving.Store(false)
	busy, err := busyFiles(ctx)
	if err != nil {
		return out, err
	}
	trash := s.trash
	if trash == nil {
		trash = mygo.Shell.TrashItem
	}
	out.Moved = []string{}
	out.Skipped = []string{}
	protected := d.protectedChecker()
	apps := processSnapshot(ctx)
	ctx = withBundleIndex(ctx, d.home)
	for _, ticket := range chosen {
		if apps == nil || apps.active(ticket.item.Provider) {
			out.Skipped = append(out.Skipped, ticket.item.Path)
			continue
		}
		if ctx.Err() != nil || (protected != nil && protected(ticket.item.Path)) {
			out.Skipped = append(out.Skipped, ticket.item.Path)
			continue
		}
		grade := agentGrade(ctx, d.home, &ticket.item)
		if !ticket.item.Eligible || (ticket.item.Level == recommended && grade != recommended) || ctx.Err() != nil {
			out.Skipped = append(out.Skipped, ticket.item.Path)
			continue
		}
		valid := true
		for _, target := range ticket.targets {
			if !contains(d.home, target) || scan.CheckPath(target) != nil {
				valid = false
				break
			}
			stamp, err := scan.Identify(target, ticket.isFolder)
			if err != nil || stamp != ticket.stamps[target] {
				valid = false
				break
			}
			if busy != nil {
				if ticket.isFolder {
					inUse := runtime.GOOS == "darwin" && busy(target)
					res, treeErr := scan.Tree(ctx, target, func(rel string, _ int64, _ int64, _ fs.FileMode) {
						if !inUse && busy(filepath.Join(target, filepath.FromSlash(rel))) {
							inUse = true
						}
					})
					if treeErr != nil || res.Warnings != 0 || inUse {
						valid = false
						break
					}
				} else if busy(target) {
					valid = false
					break
				}
			}
		}
		if !valid {
			out.Skipped = append(out.Skipped, ticket.item.Path)
			continue
		}
		allMoved := true
		for _, target := range ticket.targets {
			if trash(target) != nil {
				allMoved = false
			}
		}
		if allMoved {
			out.Moved = append(out.Moved, ticket.item.Name)
			out.Bytes += ticket.item.ExclusiveBytes
		} else {
			out.Skipped = append(out.Skipped, ticket.item.Path)
		}
	}
	if len(out.Moved) > 0 {
		d.recordLedger("aimodels", "trash", len(out.Moved), out.Bytes, fmt.Sprintf("移入系统回收站 %d 项本地 AI 模型与 Agent 缓存", len(out.Moved)))
	}
	return out, nil
}
