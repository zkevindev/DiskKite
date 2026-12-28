package main

import (
	"bytes"
	"context"
	"errors"
	"net"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"

	"github.com/ebitengine/purego"
	"golang.org/x/sys/unix"
)

var portPIDPath = sync.OnceValue(func() func(int32, *byte, uint32) int32 {
	var f func(int32, *byte, uint32) int32
	if addr, err := purego.Dlsym(purego.RTLD_DEFAULT, "proc_pidpath"); err == nil {
		purego.RegisterFunc(&f, addr)
	}
	return f
})

func darwinOwner(pid int) portOwner {
	o := portOwner{pid: pid}
	// Some protected processes expose a start time but no executable path.
	info, err := unix.SysctlKinfoProc("kern.proc.pid", pid)
	if err != nil || int(info.Proc.P_pid) != pid {
		return o
	}
	o.start = info.Proc.P_starttime.Nano()
	f := portPIDPath()
	if f == nil {
		return o
	}
	var buf [4096]byte
	if f(int32(pid), &buf[0], uint32(len(buf))) <= 0 {
		return o
	}
	o.path = unix.ByteSliceToString(buf[:])
	uid := uint32(os.Getuid())
	o.own = uid != 0 && info.Eproc.Ucred.Uid == uid && info.Eproc.Pcred.P_ruid == uid
	for _, prefix := range []string{"/System/", "/usr/libexec/", "/usr/sbin/", "/sbin/", "/Library/Apple/"} {
		if strings.HasPrefix(o.path, prefix) {
			o.own = false
		}
	}
	return o
}

func parseLsof(data []byte, proto string) []PortRow {
	var rows []PortRow
	var pid int
	var name, family string
	for raw := range bytes.SplitSeq(data, []byte{0}) {
		field := strings.TrimLeft(string(raw), "\n")
		if len(field) < 2 {
			continue
		}
		value := field[1:]
		switch field[0] {
		case 'p':
			pid, _ = strconv.Atoi(value)
			name = ""
		case 'c':
			name = value
		case 'f':
			family = ""
		case 't':
			family = value
		case 'n':
			if strings.Contains(value, "->") || pid <= 0 {
				continue
			}
			addr, port, err := net.SplitHostPort(value)
			n, e := strconv.Atoi(port)
			if err != nil || e != nil || n <= 0 || n > 65535 {
				continue
			}
			if addr == "*" {
				addr = "0.0.0.0"
				if family == "IPv6" {
					addr = "::"
				}
			}
			rows = append(rows, PortRow{PID: pid, Process: name, Protocol: proto, Address: addr, Port: n})
		}
	}
	return rows
}

func parseLsofCWD(data []byte) map[int]string {
	out := map[int]string{}
	var pid int
	for raw := range bytes.SplitSeq(data, []byte{0}) {
		field := strings.TrimLeft(string(raw), "\n")
		if len(field) < 2 {
			continue
		}
		switch field[0] {
		case 'p':
			pid, _ = strconv.Atoi(field[1:])
		case 'n':
			if pid > 0 && out[pid] == "" {
				out[pid] = field[1:]
			}
		}
	}
	return out
}

func parsePSArgs(data []byte) map[int]string {
	out := map[int]string{}
	for line := range strings.SplitSeq(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		idx := strings.IndexAny(line, " \t")
		if idx <= 0 {
			continue
		}
		pid, err := strconv.Atoi(line[:idx])
		if err != nil || pid <= 0 {
			continue
		}
		args := strings.TrimSpace(line[idx+1:])
		if args != "" {
			out[pid] = args
		}
	}
	return out
}

func darwinPortContext(ctx context.Context, pids []int) (map[int]string, map[int]string) {
	cwds := map[int]string{}
	cmds := map[int]string{}
	if len(pids) == 0 {
		return cwds, cmds
	}
	const chunk = 64
	for start := 0; start < len(pids); start += chunk {
		if ctx.Err() != nil {
			break
		}
		end := min(len(pids), start+chunk)
		parts := make([]string, 0, end-start)
		for _, pid := range pids[start:end] {
			parts = append(parts, strconv.Itoa(pid))
		}
		pidArg := strings.Join(parts, ",")
		if data, err := exec.CommandContext(ctx, "/usr/sbin/lsof", "-a", "-d", "cwd", "-F0pn", "-p", pidArg).Output(); err == nil || len(data) > 0 {
			for pid, dir := range parseLsofCWD(data) {
				cwds[pid] = dir
			}
		}
		if data, err := exec.CommandContext(ctx, "/bin/ps", "-ww", "-o", "pid=,args=", "-p", pidArg).Output(); err == nil || len(data) > 0 {
			for pid, args := range parsePSArgs(data) {
				cmds[pid] = args
			}
		}
	}
	return cwds, cmds
}

func localPorts(ctx context.Context) ([]PortRow, error) {
	var rows []PortRow
	for _, proto := range []string{"TCP", "UDP"} {
		args := []string{"-nP", "-i" + proto, "-F0pcftn"}
		if proto == "TCP" {
			args = append(args, "-sTCP:LISTEN")
		}
		cmd := exec.CommandContext(ctx, "/usr/sbin/lsof", args...)
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		data, err := cmd.Output()
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		var exit *exec.ExitError
		if err != nil && !(errors.As(err, &exit) && exit.ExitCode() == 1 && len(data) == 0 && stderr.Len() == 0) {
			return nil, errPortRead
		}
		rows = append(rows, parseLsof(data, proto)...)
	}
	owners := map[int]portOwner{}
	var pids []int
	for i, r := range rows {
		if _, ok := owners[r.PID]; !ok {
			owners[r.PID] = darwinOwner(r.PID)
			if r.PID > 0 {
				pids = append(pids, r.PID)
			}
		}
		rows[i].owner = owners[r.PID]
	}
	cwds, cmds := darwinPortContext(ctx, pids)
	for i := range rows {
		rows[i].CWD = cwds[rows[i].PID]
		rows[i].Command = cmds[rows[i].PID]
	}
	return rows, nil
}

func stopPortOwner(o portOwner) error {
	if !o.allowed() || darwinOwner(o.pid) != o {
		return errPortChanged
	}
	return unix.Kill(o.pid, unix.SIGTERM)
}
