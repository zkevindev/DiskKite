package main

import (
	"container/heap"
	"context"
	"io/fs"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/zkevindev/DiskKite/internal/scan"
)

type FileType struct {
	Kind    string  `json:"kind"`
	Count   int     `json:"count"`
	Bytes   int64   `json:"bytes"`
	Largest largest `json:"largest"`
	Advice  *Advice `json:"advice,omitempty"`
}

const typeLimit = 10

var fileKinds = func() map[string]string {
	kinds := make(map[string]string)
	for kind, extensions := range map[string]string{
		"video":     "mp4 mov m4v mkv avi webm wmv flv mpg mpeg m2ts mts 3gp",
		"images":    "jpg jpeg png webp gif bmp svg heic heif avif tiff tif ico raw cr2 nef dng psd",
		"audio":     "mp3 m4a flac wav aac aiff ogg opus wma alac",
		"documents": "pdf doc docx odt xls xlsx ods ppt pptx txt md rtf csv epub pages numbers key",
		"archives":  "zip rar 7z tar gz tgz bz2 xz zst lz4 cab jar war",
		"apps":      "dmg pkg ipa apk msi exe appimage deb rpm iso dll dylib so",
		"code":      "go mod sum js jsx mjs cjs ts tsx html css scss vue py ipynb rb php java kt swift c cc cpp h hpp cs rs sh bash zsh ps1 lua dart sql json xml yaml yml toml ini",
		"databases": "db db3 sqlite sqlite3 mdb accdb parquet",
		"models":    "gguf safetensors onnx pt pth ckpt tflite mlmodel",
		"logs":      "log trace xlog clog",
	} {
		for _, ext := range strings.Fields(extensions) {
			kinds[ext] = kind
		}
	}
	return kinds
}()

func fileKind(rel string) string {
	base := path.Base(rel)
	ext := path.Ext(base)
	if ext == "" || ext == "." || ext == base {
		return "noExtension"
	}
	if k := fileKinds[strings.ToLower(ext[1:])]; k != "" {
		return k
	}
	return "other"
}

// Count each regular file during the existing walk. Keep only the largest
// few paths per kind, and account for directory blocks separately.
func measureDirectory(ctx context.Context, session *scan.Session, root string, visit scan.Visit) (Breakdown, error) {
	groups := map[string]*FileType{}
	tree, err := session.Tree(ctx, root, func(rel string, size, modified int64, mode fs.FileMode) {
		if visit != nil {
			visit(rel, size, modified, mode)
		}
		key := fileKind(rel)
		g := groups[key]
		if g == nil {
			g = &FileType{Kind: key}
			groups[key] = g
		}
		g.Count++
		g.Bytes += size
		if len(g.Largest) == typeLimit && size <= g.Largest[0].Bytes {
			return
		}
		row := FileRow{Path: filepath.Join(root, filepath.FromSlash(rel)), Bytes: size, ModifiedAt: modified}
		if len(g.Largest) < typeLimit {
			heap.Push(&g.Largest, row)
		} else {
			g.Largest[0] = row
			heap.Fix(&g.Largest, 0)
		}
	})
	if err != nil {
		return Breakdown{}, err
	}
	result := rows(root, tree)
	result.DirectoryBytes = tree.Bytes
	for _, g := range groups {
		result.DirectoryBytes -= g.Bytes
		sort.Sort(sort.Reverse(g.Largest))
		result.FileTypes = append(result.FileTypes, *g)
	}
	sort.Slice(result.FileTypes, func(i, j int) bool {
		a, b := result.FileTypes[i], result.FileTypes[j]
		if a.Bytes == b.Bytes {
			return a.Kind < b.Kind
		}
		return a.Bytes > b.Bytes
	})
	return result, nil
}
