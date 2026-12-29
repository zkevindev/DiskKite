package main

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestMappedAppIdentity(t *testing.T) {
	home := "/Users/dev"
	original := "/Applications/Sample.app/Contents/MacOS/Sample"
	path := home + "/.Trash/Sample.app/Contents/MacOS/Sample"
	data := []byte("p42\x00\nftxt\x00tREG\x00D0x10\x00i51\x00n" + path + "\x00\nftxt\x00tREG\x00D0x10\x00i50\x00n/lib/a.dylib\x00\n")
	if p, d, i := firstMappedText(data, 42); p != path || d != 16 || i != 51 {
		t.Fatal(p, d, i)
	}
	if p, _, _ := firstMappedText([]byte(strings.Replace(string(data), "i51", "i18446744073709551616", 1)), 42); p != "" {
		t.Fatal("accepted overflowing inode")
	}
	if p, _, _ := firstMappedText(data, 43); p != "" {
		t.Fatal("wrong pid")
	}
	for _, bad := range []string{"tDIR", "i0", "n../x", "D0", "n/a\nb"} {
		if p, _, _ := firstMappedText([]byte("p42\x00\nftxt\x00"+bad+"\x00\n"+string(data[5:])), 42); p != "" {
			t.Fatal("accepted malformed first record")
		}
	}
	if !matchMappedApp(home, original, path, "Sample") {
		t.Fatal("missing moved app")
	}
	for _, bad := range []string{"/tmp/Sample.app/Contents/MacOS/Sample", path + ".dylib", strings.Replace(path, "Sample.app", "Other.app", 1), home + "/.Trash/../.Trash/Sample.app/Contents/MacOS/Sample"} {
		if matchMappedApp(home, original, bad, "Sample") {
			t.Fatal(bad)
		}
	}
	if matchMappedApp(home, "/System"+original, path, "Sample") || matchMappedApp(home, original, path, "Different") {
		t.Fatal("unverified owner")
	}
}

// Exercise the actual Darwin APIs against a disposable listener in a fake
// home. No changes to the user's Trash or existing processes.
func TestPortRemovedBundle(t *testing.T) {
	home := insightDir(t)
	t.Setenv("HOME", home)
	app := filepath.Join(home, "Applications", "DKFixture.app")
	trash := filepath.Join(home, ".Trash", "DKFixture.app")
	exe := "Contents/MacOS/DKFixture"
	for _, dir := range []string{filepath.Dir(filepath.Join(app, exe)), filepath.Dir(trash)} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	b, err := os.ReadFile(os.Args[0])
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(app, exe), b, 0700); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, filepath.Join(app, exe), "-test.run=^TestPortFixture$")
	cmd.Env = append(os.Environ(), "DISKKITE_LISTENER_TEST=child")
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if cmd.ProcessState == nil {
			cmd.Process.Kill()
			cmd.Wait()
		}
	}()
	var tcp, udp int
	if _, err = fmt.Fscan(bufio.NewReader(out), &tcp, &udp); err != nil {
		t.Fatal(err)
	}
	if err = os.Rename(app, trash); err != nil {
		t.Fatal(err)
	}
	d := &Disk{home: home}
	pid := cmd.Process.Pid
	scan := func() PortRow {
		t.Helper()
		r, err := d.ListeningPorts(ctx)
		if err != nil {
			t.Fatal(err)
		}
		for _, row := range r.Items {
			if row.PID == pid && row.Port == tcp && row.Protocol == "TCP" {
				return row
			}
		}
		t.Fatal("fixture missing")
		return PortRow{}
	}
	moved := scan()
	if !moved.InTrash || !moved.Residual || moved.AppName != "DKFixture" || moved.ID == "" {
		t.Fatalf("moved %+v", moved)
	}
	if err = os.Remove(filepath.Join(trash, exe)); err != nil {
		t.Fatal(err)
	}
	d.ports.confirm = func(_ context.Context, rows []PortRow) (bool, error) {
		for _, r := range rows {
			if r.PID != pid {
				t.Fatal("unexpected target")
			}
		}
		return true, nil
	}
	gone := scan()
	if gone.PathSource != "lsof" || !gone.Residual || gone.InTrash || gone.ID == "" {
		t.Fatalf("unlinked %+v", gone)
	}
	if ok, err := d.EndListener(ctx, gone.ID); !ok || err != nil {
		t.Fatal(err)
	}
	if cmd.Wait() == nil || ctx.Err() != nil {
		t.Fatal("fixture did not exit on request")
	}
}
