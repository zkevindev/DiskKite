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
	ID             string `json:"id,omitempty"`
	Provider       string `json:"provider"`
	Name           string `json:"name"`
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
			reason = fmt.Sprintf("权重块均与其他标签共用，仅移除清单")
		} else if shared > 0 {
			reason = fmt.Sprintf("含 %d 个共用权重块，仅移走独占块", shared)
		}
		out = append(out, aiModelTicket{
			item: AIModelItem{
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
	for _, fn := range []func(context.Context, string) ([]aiModelTicket, int){scanOllamaModels, scanHFModels, scanLMStudioModels} {
		list, w := fn(ctx, home)
		if err := ctx.Err(); err != nil {
			return AIModelReport{}, nil, err
		}
		tickets = append(tickets, list...)
		warnings += w
	}
	sort.SliceStable(tickets, func(i, j int) bool {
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
	report, tickets, err := scanAIModels(ctx, d.home)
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
	parent := mygo.CallerWindow(ctx)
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
		Message: fmt.Sprintf("将 %d 个本地 AI 模型移到系统回收站？", len(items)),
		Detail:  previewDialogLines(lines, 12) + fmt.Sprintf("\n\n预计可释放独占空间 %.1f MiB。移到系统回收站后可恢复，清空回收站后才会释放空间。共用的 Ollama 模型块会自动保留，请先停止正在加载模型的进程。", float64(total)/(1<<20)),
		Buttons: []string{"取消", "移到系统回收站"}, DefaultButton: 0, CancelButton: 0, DestructiveButtons: []int{1},
	})
	return answer.Button == 1, err
}

func (d *Disk) TrashAIModels(ctx context.Context, ids []string) (ProjectResult, error) {
	s := &d.aiModels
	s.mu.Lock()
	defer s.mu.Unlock()
	var out ProjectResult
	if len(ids) == 0 || len(ids) > 50 {
		return out, errors.New("请勾选 1 至 50 个本地模型")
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
	for _, ticket := range chosen {
		if ctx.Err() != nil || (protected != nil && protected(ticket.item.Path)) {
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
		d.recordLedger("aimodels", "trash", len(out.Moved), out.Bytes, fmt.Sprintf("移入系统回收站 %d 个本地 AI 模型", len(out.Moved)))
	}
	return out, nil
}
