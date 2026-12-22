package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestFileKind(t *testing.T) {
	for name, want := range map[string]string{
		"some.folder/README": "noExtension", ".env": "noExtension", "a.": "noExtension", "a.tar.GZ": "archives",
		"mm_20260101.xlog": "logs", "app.CLOG": "logs",
		"main.go": "code", "片段.MOV": "video", "folder/图像.JpEg": "images", "assets/weights.gguf": "models",
		"data.sqlite3": "databases", "a.SOMETHING": "other", "file.pdf": "documents", "file.mp3": "audio",
	} {
		if got := fileKind(name); got != want {
			t.Errorf("%s: %s instead of %s", name, got, want)
		}
	}
}

func TestRecursiveTypes(t *testing.T) {
	d := testDisk(t)
	root := d.home
	d.choice.path = root
	nested := filepath.Join(root, "dir")
	if err := os.Mkdir(nested, 0700); err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 13; i++ {
		file := filepath.Join(nested, fmt.Sprintf("file-%02d.PNG", i))
		if err := os.WriteFile(file, bytes.Repeat([]byte{byte(i)}, i*16384), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Link(filepath.Join(nested, "file-01.PNG"), filepath.Join(root, "z.pdf")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "hello.md"), []byte("hello"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "empty"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	_ = os.Symlink(nested, filepath.Join(root, "alias"))
	r, err := d.AnalyzeChosen(t.Context(), "")
	if err != nil || !r.ReadOnly || len(r.FileTypes) != 3 {
		t.Fatal(r, err)
	}
	sum := r.DirectoryBytes
	total := 0
	for _, kind := range r.FileTypes {
		if kind.Advice != nil {
			t.Fatal("read-only type received cleanup advice", kind)
		}
		sum += kind.Bytes
		total += kind.Count
		for i, f := range kind.Largest {
			if f.ID != "" || !contains(root, f.Path) || i > 0 && kind.Largest[i-1].Bytes < f.Bytes {
				t.Fatal(f)
			}
		}
	}
	if sum != r.Bytes || total != 15 || r.DirectoryBytes < 0 {
		t.Fatal(sum, total, r)
	}
	imgs := r.FileTypes[0]
	if imgs.Kind != "images" || imgs.Count != 13 || len(imgs.Largest) != 10 || filepath.Base(imgs.Largest[0].Path) != "file-13.PNG" {
		t.Fatal(imgs)
	}
	sub, err := d.AnalyzeChosen(t.Context(), "dir")
	if err != nil || len(sub.FileTypes) != 1 || sub.FileTypes[0].Bytes != imgs.Bytes {
		t.Fatal(sub, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := d.AnalyzeChosen(ctx, ""); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}
