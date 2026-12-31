package scan

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestDuplicates(t *testing.T) {
	dir := fixture(t)
	data := make([]byte, 1<<20)
	for _, name := range []string{"a", "dir/b", "c", "different"} {
		if name == "different" {
			data[len(data)-1] = 1
		}
		if err := os.WriteFile(filepath.Join(dir, name), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Link(filepath.Join(dir, "a"), filepath.Join(dir, "alias")); err != nil {
		t.Fatal(err)
	}
	_ = os.Symlink(filepath.Join(dir, "a"), filepath.Join(dir, "link"))
	got, err := Duplicates(t.Context(), dir, 1)
	if err != nil || !got.ReadOnly || got.Count != 1 || got.ExtraBytes != 2<<20 || got.Warnings != 0 {
		t.Fatal(got, err)
	}
	g := got.Groups[0]
	if g.Count != 3 || len(g.Copies) != 3 || g.Size != 1<<20 {
		t.Fatal(g)
	}
	for i, name := range []string{"a", "c", "dir/b"} {
		if g.Copies[i].Path != filepath.Join(dir, name) || g.Copies[i].ModifiedAt <= 0 {
			t.Fatal(g)
		}
	}
	if r, err := Duplicates(t.Context(), dir, 2); err != nil || r.Count != 0 || r.Groups == nil {
		t.Fatal(r, err)
	}
	if _, err := Duplicates(t.Context(), dir, 0); err == nil {
		t.Fatal("invalid threshold")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := Duplicates(ctx, dir, 1); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestDigestRejectsReplacement(t *testing.T) {
	dir := fixture(t)
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	name := filepath.Join("dir", "nested")
	path := filepath.Join(dir, name)
	info, err := root.Lstat(name)
	if err != nil {
		t.Fatal(err)
	}
	m, err := measure(dir, filepath.ToSlash(name), info)
	if err != nil {
		t.Fatal(err)
	}
	c := candidate{name: name, id: m.identity, size: info.Size(), modified: info.ModTime()}
	if err := os.Rename(path, path+".old"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, make([]byte, info.Size()), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, c.modified, c.modified); err != nil {
		t.Fatal(err)
	}
	if _, ok := c.digest(t.Context(), root, make([]byte, 1024)); ok {
		t.Fatal("replacement was hashed")
	}
}

func TestPreferredCopy(t *testing.T) {
	cases := []struct {
		copies []Copy
		want   int
	}{
		{[]Copy{{Path: "a (1).pdf", ModifiedAt: 9}, {Path: "a.pdf", ModifiedAt: 1}}, 1},
		{[]Copy{{Path: "x", ModifiedAt: 1}, {Path: "folder/y", ModifiedAt: 2}}, 1},
		{[]Copy{{Path: "older/x", ModifiedAt: 2}, {Path: "x", ModifiedAt: 2}}, 1},
	}
	for _, tc := range cases {
		if got := Preferred(tc.copies); got != tc.want {
			t.Fatal(got, tc)
		}
	}
}

func TestDuplicatesPreHashAndSmallFiles(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	// Create 32 KiB files (> preHashThreshold): two identical, one differing only in the middle,
	// one differing at head, one differing at tail.
	base := make([]byte, 32<<10)
	for i := range base {
		base[i] = byte(i % 251)
	}
	diffMid := append([]byte(nil), base...)
	diffMid[len(diffMid)/2] ^= 0xff
	diffHead := append([]byte(nil), base...)
	diffHead[10] ^= 0xff
	diffTail := append([]byte(nil), base...)
	diffTail[len(diffTail)-10] ^= 0xff

	for name, content := range map[string][]byte{
		"a.jpg":      base,
		"a copy.jpg": base,
		"mid.jpg":    diffMid,
		"head.jpg":   diffHead,
		"tail.jpg":   diffTail,
		"small1.txt": make([]byte, 120<<10),
		"small2.txt": make([]byte, 120<<10),
	} {
		if err := os.WriteFile(filepath.Join(dir, name), content, 0600); err != nil {
			t.Fatal(err)
		}
	}
	got, err := DuplicatesMinBytes(t.Context(), []string{dir}, 16<<10)
	if err != nil {
		t.Fatal(err)
	}
	if got.Count != 2 || got.Warnings != 0 {
		t.Fatalf("expected 2 groups (small + base), got %+v", got)
	}
	// Largest extra bytes group first: 120 KiB, then 32 KiB.
	if got.Groups[0].Size != 120<<10 || got.Groups[0].Count != 2 {
		t.Fatalf("unexpected group 0: %+v", got.Groups[0])
	}
	if got.Groups[1].Size != 32<<10 || got.Groups[1].Count != 2 {
		t.Fatalf("unexpected group 1 (pre-hash false positive or miss): %+v", got.Groups[1])
	}
}

func TestDuplicatesMultiRootAndOverlap(t *testing.T) {
	parent, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	dirA := filepath.Join(parent, "a")
	dirB := filepath.Join(parent, "b")
	subA := filepath.Join(dirA, "nested")
	if err := os.MkdirAll(subA, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dirB, 0700); err != nil {
		t.Fatal(err)
	}
	payload := make([]byte, 200<<10)
	payload[0] = 42
	if err := os.WriteFile(filepath.Join(subA, "doc.pdf"), payload, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dirB, "doc (1).pdf"), payload, 0600); err != nil {
		t.Fatal(err)
	}
	// Hardlink across roots must not be counted as an extra copy.
	if err := os.Link(filepath.Join(subA, "doc.pdf"), filepath.Join(dirB, "hardlink.pdf")); err != nil {
		t.Fatal(err)
	}
	// Passing dirA, overlapping subA, and dirB should deduplicate overlapping root and find 1 group of 2 copies.
	got, err := DuplicatesMinBytes(t.Context(), []string{dirA, subA, dirB}, 100<<10)
	if err != nil {
		t.Fatal(err)
	}
	if got.Count != 1 || got.Groups[0].Count != 2 || got.ExtraBytes != 200<<10 {
		t.Fatalf("unexpected multi-root result: %+v", got)
	}
}
