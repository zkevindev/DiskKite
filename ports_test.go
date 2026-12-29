package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestPortCommandSanitizationAndURLs(t *testing.T) {
	got := sanitizePortCommand("/opt/homebrew/bin/node server.js --port 3000 --token=secret123 --api-key mykey https://alice:pass123@db.local:5432/app", "")
	want := "node server.js --port 3000 --token=*** --api-key *** https://***@db.local:5432/app"
	if got != want {
		t.Fatalf("sanitizePortCommand:\ngot:  %q\nwant: %q", got, want)
	}
	appGot := sanitizePortCommand("/Applications/Worktree Desk.app/Contents/MacOS/Worktree Desk --port 3773", "/Applications/Worktree Desk.app/Contents/MacOS/Worktree Desk")
	if appGot != "Worktree Desk --port 3773" {
		t.Fatalf("expected app bundle prefix shortened, got %q", appGot)
	}
	if sanitizePortCWD("relative/path") != "" || sanitizePortCWD("/tmp/bad\npath") != "" {
		t.Fatal("accepted invalid cwd")
	}
	if localPortURL("TCP", "127.0.0.1", 5173) != "http://localhost:5173" {
		t.Fatal("expected localhost URL for TCP 5173")
	}
	if localPortURL("TCP", "::1", 3000) != "http://[::1]:3000" {
		t.Fatal("expected IPv6 loopback URL")
	}
	if localPortURL("UDP", "127.0.0.1", 5173) != "" || localPortURL("TCP", "127.0.0.1", 5432) != "" || localPortURL("TCP", "10.0.0.5", 8080) != "" {
		t.Fatal("unexpected openable URL for UDP, DB port, or non-local address")
	}
	d := &Disk{}
	if err := d.OpenLocalPort(8080, "127.0.0.1"); err == nil {
		t.Fatal("expected error when opening unscanned port")
	}
}

func TestPortTiming(t *testing.T) {
	when := time.Date(2026, 5, 3, 9, 2, 1, 0, time.Local).UnixMilli()
	r := PortRow{StartedAt: when}
	started, uptime := r.timing(when + 90061999)
	if started != "2026-05-03 09:02:01" || uptime != "1d 01:01:01" || r.uptime(when-5000) != 0 {
		t.Fatal(started, uptime)
	}
	if start, duration := (PortRow{}).timing(when); start != "—" || duration != "—" {
		t.Fatal(start, duration)
	}
}

func TestPortTicketBoundToProcessAndAllEndpoints(t *testing.T) {
	d := &Disk{}
	owner := portOwner{pid: 777001, start: 123, path: filepath.Join(t.TempDir(), "node"), own: true}
	row := PortRow{Protocol: "TCP", Port: 8080, Address: "127.0.0.1", PID: owner.pid, owner: owner}
	udp := row
	udp.Protocol = "UDP"
	udp.Port = 5002
	original := []PortRow{row, udp, row}
	rows := original
	ctx := t.Context()
	d.ports.scan = func(context.Context) ([]PortRow, error) { return append([]PortRow{}, rows...), nil }
	d.ports.stop = func(portOwner) error { t.Fatal("unverified termination"); return nil }
	d.ports.confirm = func(_ context.Context, all []PortRow) (bool, error) {
		if len(all) != 2 {
			t.Fatal("incomplete review", all)
		}
		return true, nil
	}
	report, err := d.ports.report(ctx, false)
	raw, _ := json.Marshal(report)
	var pretty bytes.Buffer
	if err != nil || !report.ReadOnly || bytes.Contains(raw, []byte(`"id"`)) || !printPretty(&pretty, report) || !strings.Contains(pretty.String(), "127.0.0.1:8080") {
		t.Fatal(report, err)
	}
	scan := func() string {
		t.Helper()
		r, e := d.ListeningPorts(ctx)
		if e != nil || len(r.Items) != 2 || r.Items[0].ID == "" || r.Items[1].ID != r.Items[0].ID {
			t.Fatal(r, e)
		}
		return r.Items[0].ID
	}
	stale, id := scan(), scan()
	for _, key := range []string{"", "777001", stale} {
		if ok, e := d.EndListener(ctx, key); ok || e == nil {
			t.Fatal("accepted invalid ticket")
		}
	}
	for _, mutate := range []func(*PortRow){
		func(r *PortRow) { r.owner.inode++ }, func(r *PortRow) { r.owner.device++ }, func(r *PortRow) { r.owner.start++ }, func(r *PortRow) { r.owner.own = false }, func(r *PortRow) { r.owner.path += "changed" }, func(r *PortRow) { r.Port++ }, func(r *PortRow) { r.Address = "::1" },
	} {
		rows = original
		id = scan()
		changed := row
		mutate(&changed)
		rows = []PortRow{changed, udp}
		if ok, e := d.EndListener(ctx, id); ok || e == nil {
			t.Fatal("accepted changed listener")
		}
	}
	rows = original
	id = scan()
	rows = []PortRow{row}
	if _, err := d.EndListener(ctx, id); err == nil {
		t.Fatal("listener set changed")
	}
	for _, pid := range []int{0, 1, os.Getpid(), os.Getppid()} {
		blocked := row
		blocked.PID = pid
		blocked.owner.pid = pid
		rows = []PortRow{blocked}
		r, _ := d.ListeningPorts(ctx)
		if !r.ReadOnly || r.Items[0].ID != "" || !r.Items[0].Protected {
			t.Fatal(r)
		}
	}
}

func TestPortFixture(t *testing.T) {
	if os.Getenv("DISKKITE_LISTENER_TEST") != "child" {
		return
	}
	tcp, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer tcp.Close()
	udp, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer udp.Close()
	fmt.Println(tcp.Addr().(*net.TCPAddr).Port, udp.LocalAddr().(*net.UDPAddr).Port)
	time.Sleep(25 * time.Second)
}

// Only signal the disposable helper launched by this test, never an existing listener.
func TestPortLocalProcess(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 18*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestPortFixture$")
	cmd.Env = append(os.Environ(), "DISKKITE_LISTENER_TEST=child")
	stdout, err := cmd.StdoutPipe()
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
	if _, err = fmt.Fscan(bufio.NewReader(stdout), &tcp, &udp); err != nil {
		t.Fatal(err)
	}
	d := &Disk{}
	r, err := d.ListeningPorts(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var id string
	foundTCP, foundUDP := false, false
	for _, item := range r.Items {
		if item.PID != cmd.Process.Pid {
			continue
		}
		if item.StartedAt < time.Now().Add(-time.Minute).UnixMilli() || item.StartedAt > time.Now().Add(time.Second).UnixMilli() || item.UptimeSeconds > 60 {
			t.Fatal("wrong helper start time", item.StartedAt, item.UptimeSeconds)
		}
		if item.Protocol == "TCP" && item.Port == tcp {
			foundTCP = true
			id = item.ID
			if item.CWD == "" || !strings.Contains(item.Command, "TestPortFixture") {
				t.Logf("note: helper context cwd=%q cmd=%q", item.CWD, item.Command)
			}
		}
		if item.Protocol == "UDP" && item.Port == udp {
			foundUDP = true
		}
	}
	if !foundTCP || !foundUDP {
		t.Fatalf("helper endpoints missing: TCP %v UDP %v", foundTCP, foundUDP)
	}
	if id == "" {
		t.Skip("test process protected by platform policy")
	}
	allow := false
	d.ports.confirm = func(_ context.Context, items []PortRow) (bool, error) {
		if len(items) < 2 {
			t.Fatal("incomplete process preview")
		}
		for _, item := range items {
			if item.PID != cmd.Process.Pid {
				t.Fatal("unexpected process")
			}
		}
		return allow, nil
	}
	if ok, err := d.EndListener(ctx, id); err != nil || ok {
		t.Fatal("cancel failed", err)
	}
	allow = true
	if ok, err := d.EndListener(ctx, id); err != nil || !ok {
		t.Fatal("termination failed", err)
	}
	if err = cmd.Wait(); err == nil || ctx.Err() != nil {
		t.Fatal("helper did not exit on request", err)
	}
	if ok, err := d.EndListener(ctx, id); ok || err == nil {
		t.Fatal("replayed ticket")
	}
	for _, p := range []int{tcp, udp} {
		address := fmt.Sprintf("127.0.0.1:%d", p)
		if p == tcp {
			l, err := net.Listen("tcp4", address)
			if err != nil {
				t.Fatal(err)
			}
			l.Close()
		}
		if p == udp {
			l, err := net.ListenPacket("udp4", address)
			if err != nil {
				t.Fatal(err)
			}
			l.Close()
		}
	}
}
