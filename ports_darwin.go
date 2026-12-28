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
	for i, r := range rows {
		if _, ok := owners[r.PID]; !ok {
			owners[r.PID] = darwinOwner(r.PID)
		}
		rows[i].owner = owners[r.PID]
	}
	return rows, nil
}

func stopPortOwner(o portOwner) error {
	if !o.allowed() || darwinOwner(o.pid) != o {
		return errPortChanged
	}
	return unix.Kill(o.pid, unix.SIGTERM)
}
