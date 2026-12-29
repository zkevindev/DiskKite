package main

import (
	"context"
	"encoding/binary"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/sys/unix"
)

type portClock struct{ boot, hz int64 }

// Field 22 in /proc/PID/stat counts clock ticks since boot, not Unix seconds.
var linuxPortClock = sync.OnceValue(func() portClock {
	var c portClock
	auxv, _ := unix.Auxv()
	for _, pair := range auxv {
		if pair[0] == 17 { // AT_CLKTCK
			c.hz = int64(pair[1])
		}
	}
	raw, _ := os.ReadFile("/proc/stat")
	for line := range strings.SplitSeq(string(raw), "\n") {
		if value, ok := strings.CutPrefix(line, "btime "); ok {
			c.boot, _ = strconv.ParseInt(strings.TrimSpace(value), 10, 64)
			break
		}
	}
	return c
})

func linuxOwner(pid int) portOwner {
	o := portOwner{pid: pid}
	dir := "/proc/" + strconv.Itoa(pid)
	o.path, _ = os.Readlink(dir + "/exe")
	data, err := os.ReadFile(dir + "/stat")
	if err != nil {
		return o
	}
	// The comm field can contain spaces and closing parentheses.
	rest := strings.Fields(string(data[strings.LastIndexByte(string(data), ')')+1:]))
	if len(rest) < 20 {
		return o
	}
	ticks, err := strconv.ParseInt(rest[19], 10, 64)
	clock := linuxPortClock()
	if err != nil || ticks <= 0 || clock.hz <= 0 || clock.boot <= 0 {
		return o
	}
	o.start = (clock.boot+ticks/clock.hz)*int64(time.Second) + ticks%clock.hz*int64(time.Second)/clock.hz
	uid := os.Getuid()
	if strings.HasSuffix(o.path, " (deleted)") {
		o.residual = true
		o.reason = "可执行文件已删除，无法核实路径"
		return o
	}
	if uid == 0 || uid != os.Geteuid() {
		return o
	}
	status, err := os.ReadFile(dir + "/status")
	if err != nil {
		return o
	}
	// Real, effective, saved and filesystem IDs must all match.
	_, ids, ok := strings.Cut(string(status), "\nUid:")
	line, _, _ := strings.Cut(ids, "\n")
	fields := strings.Fields(line)
	if !ok || len(fields) != 4 {
		return o
	}
	for _, id := range fields {
		if id != strconv.Itoa(uid) {
			o.reason = "进程不属于当前用户或身份已切换"
			return o
		}
	}
	o.own = !strings.HasPrefix(o.path, "/usr/lib/systemd/") && !strings.HasPrefix(o.path, "/usr/libexec/")
	if !o.own {
		o.reason = "受保护的系统路径"
	}
	return o
}

func linuxAddress(raw string) (string, int) {
	addr, p, ok := strings.Cut(raw, ":")
	if !ok || len(addr) != 8 && len(addr) != 32 {
		return "", 0
	}
	ip := make(net.IP, len(addr)/2)
	for i := 0; i < len(addr); i += 8 {
		n, err := strconv.ParseUint(addr[i:i+8], 16, 32)
		if err != nil {
			return "", 0
		}
		binary.NativeEndian.PutUint32(ip[i/2:], uint32(n))
	}
	port, _ := strconv.ParseUint(p, 16, 16)
	return ip.String(), int(port)
}

func linuxPortContext(pid int) (string, string) {
	dir := "/proc/" + strconv.Itoa(pid)
	cwd, _ := os.Readlink(dir + "/cwd")
	var cmd string
	if raw, err := os.ReadFile(dir + "/cmdline"); err == nil && len(raw) > 0 {
		var parts []string
		for part := range strings.SplitSeq(string(raw), "\x00") {
			if part != "" {
				parts = append(parts, part)
			}
		}
		cmd = strings.Join(parts, " ")
	}
	return cwd, cmd
}

func localPorts(ctx context.Context) ([]PortRow, error) {
	sockets := map[string]PortRow{}
	for _, table := range []string{"tcp", "tcp6", "udp", "udp6"} {
		raw, err := os.ReadFile("/proc/net/" + table)
		if os.IsNotExist(err) && strings.HasSuffix(table, "6") {
			continue
		}
		if err != nil {
			return nil, errPortRead
		}
		proto := strings.ToUpper(table[:3])
		for line := range strings.SplitSeq(string(raw), "\n") {
			f := strings.Fields(line)
			if len(f) < 10 || proto == "TCP" && f[3] != "0A" || proto == "UDP" && f[3] != "07" {
				continue
			}
			addr, port := linuxAddress(f[1])
			if port != 0 && f[9] != "0" {
				sockets["socket:["+f[9]+"]"] = PortRow{Protocol: proto, Port: port, Address: addr}
			}
		}
	}
	dirs, err := os.ReadDir("/proc")
	if err != nil {
		return nil, errPortRead
	}
	found := map[string]bool{}
	var rows []PortRow
	for _, d := range dirs {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		pid, err := strconv.Atoi(d.Name())
		if err != nil || pid <= 0 {
			continue
		}
		fdPath := filepath.Join("/proc", d.Name(), "fd")
		fds, _ := os.ReadDir(fdPath)
		var owner portOwner
		var cwd, cmd string
		for _, fd := range fds {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			key, _ := os.Readlink(filepath.Join(fdPath, fd.Name()))
			r, ok := sockets[key]
			if !ok {
				continue
			}
			if owner.pid == 0 {
				owner = linuxOwner(pid)
				cwd, cmd = linuxPortContext(pid)
			}
			r.PID, r.owner, r.CWD, r.Command = pid, owner, cwd, cmd
			rows = append(rows, r)
			found[key] = true
		}
	}
	for key, r := range sockets {
		if !found[key] {
			rows = append(rows, r)
		}
	}
	return rows, nil
}

func stopPortOwner(o portOwner) error {
	fd, err := unix.PidfdOpen(o.pid, 0)
	if err != nil {
		return fmt.Errorf("无法锁定进程身份，已取消操作 (%w)", err)
	}
	defer unix.Close(fd)
	if !o.allowed() || linuxOwner(o.pid) != o {
		return errPortChanged
	}
	return unix.PidfdSendSignal(fd, unix.SIGTERM, nil, 0)
}
