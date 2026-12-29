package main

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode"

	"golang.org/x/sys/unix"
)

// A txt list also contains mapped data and libraries. Never look for an
// attractive .app path further down the list if the first record fails.
func firstMappedText(data []byte, pid int) (path string, dev, ino uint64) {
	records := bytes.SplitN(data, []byte("\x00\n"), 3)
	if len(records) != 3 || string(records[0]) != "p"+strconv.Itoa(pid) {
		return "", 0, 0
	}
	fields := bytes.Split(records[1], []byte{0})
	if len(fields) != 5 || string(fields[0]) != "ftxt" || string(fields[1]) != "tREG" {
		return "", 0, 0
	}
	for _, field := range fields[2:] {
		if len(field) < 2 {
			return "", 0, 0
		}
		var err error
		switch field[0] {
		case 'n':
			path = string(field[1:])
		case 'D':
			dev, err = strconv.ParseUint(string(field[1:]), 0, 64)
		case 'i':
			ino, err = strconv.ParseUint(string(field[1:]), 10, 64)
		}
		if err != nil {
			return "", 0, 0
		}
	}
	if dev == 0 || ino == 0 || !cleanExecPath(path) {
		return "", 0, 0
	}
	return
}

func cleanExecPath(path string) bool {
	return filepath.IsAbs(path) && filepath.Clean(path) == path && strings.IndexFunc(path, unicode.IsControl) < 0
}

// Only a main executable directly inside an application bundle qualifies.
// Match a single app below a known root, never a nested helper or framework.
func mainBundle(path string) (root, name string) {
	if !cleanExecPath(path) {
		return "", ""
	}
	dir := filepath.Dir(path)
	app := filepath.Dir(filepath.Dir(dir))
	base := filepath.Base(app)
	if !strings.HasSuffix(base, ".app") || strings.HasPrefix(base, ".") || dir != filepath.Join(app, "Contents", "MacOS") {
		return "", ""
	}
	return filepath.Dir(app), strings.TrimSuffix(base, ".app")
}

func classifyMacOwner(o *portOwner, home string) {
	for _, prefix := range []string{"/System/", "/usr/libexec/", "/usr/sbin/", "/sbin/", "/Library/Apple/"} {
		if strings.HasPrefix(o.path, prefix) {
			o.reason = "受保护的系统路径"
			return
		}
	}
	root, app := mainBundle(o.path)
	if app == "" || !filepath.IsAbs(home) {
		return
	}
	trash := root == filepath.Join(home, ".Trash")
	if !trash && o.source != "lsof" {
		return
	}
	var st unix.Stat_t
	err := unix.Lstat(o.path, &st)
	o.inTrash = trash && err == nil
	o.residual = trash || os.IsNotExist(err)
	if o.source == "lsof" && err == nil && (uint64(st.Dev) != o.device || st.Ino != o.inode || st.Mode&unix.S_IFMT != unix.S_IFREG) {
		o.reason = "映射文件与磁盘文件不一致"
		o.inTrash = false
	}
	if o.residual {
		o.app = app
	}
}

// ps comm is the launch executable, not argv. A moved bundle may keep its
// original location there even after Trash has been emptied.
func matchMappedApp(home, original, path, comm string) bool {
	root, app := mainBundle(original)
	current, name := mainBundle(path)
	if !filepath.IsAbs(home) || app == "" || app != name || filepath.Base(original) != filepath.Base(path) || filepath.Base(path) != comm {
		return false
	}
	if root != "/Applications" && root != filepath.Join(home, "Applications") {
		return false
	}
	return path == original || current == filepath.Join(home, ".Trash")
}

func recoverMappedApp(ctx context.Context, o *portOwner, home, comm string) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	pid := strconv.Itoa(o.pid)
	data, err := exec.CommandContext(ctx, "/usr/sbin/lsof", "-nP", "-a", "-p", pid, "-d", "txt", "-F0pftDin").Output()
	if err != nil {
		return
	}
	path, dev, ino := firstMappedText(data, o.pid)
	if path == "" {
		return
	}
	raw, err := exec.CommandContext(ctx, "/bin/ps", "-ww", "-p", pid, "-o", "comm=").Output()
	if err != nil {
		return
	}
	original := strings.TrimSuffix(string(raw), "\n")
	if !matchMappedApp(home, original, path, comm) {
		o.reason = "映射文件与启动路径或进程名无法相互验证"
		return
	}
	o.path, o.device, o.inode, o.original, o.source = path, dev, ino, original, "lsof"
}

func darwinOwner(ctx context.Context, pid int) portOwner {
	o := portOwner{pid: pid}
	info, err := unix.SysctlKinfoProc("kern.proc.pid", pid)
	if err != nil || int(info.Proc.P_pid) != pid {
		return o
	}
	o.start = info.Proc.P_starttime.Nano()
	uid := uint32(os.Getuid())
	o.own = uid != 0 && os.Getuid() == os.Geteuid() && info.Eproc.Ucred.Uid == uid && info.Eproc.Pcred.P_ruid == uid && info.Eproc.Pcred.P_svuid == uid
	if !o.own {
		o.reason = "进程不属于当前用户或身份已切换"
	}
	home, _ := os.UserHomeDir()
	var buf [4096]byte
	if f := portPIDPath(); f != nil && f(int32(pid), &buf[0], uint32(len(buf))) > 0 {
		o.path = unix.ByteSliceToString(buf[:])
		o.source = "proc_pidpath"
	} else if o.own && o.start > 0 && pid > 1 {
		recoverMappedApp(ctx, &o, home, unix.ByteSliceToString(info.Proc.P_comm[:]))
		if o.path != "" {
			// Reject PID reuse or a credential change during the external probes.
			now, e := unix.SysctlKinfoProc("kern.proc.pid", pid)
			if e != nil || now.Proc.P_pid != info.Proc.P_pid || now.Proc.P_starttime != info.Proc.P_starttime || now.Proc.P_comm != info.Proc.P_comm ||
				now.Eproc.Ucred.Uid != uid || now.Eproc.Pcred.P_ruid != uid || now.Eproc.Pcred.P_svuid != uid {
				return portOwner{pid: pid, reason: "核实时进程身份已变化"}
			}
		}
	}
	classifyMacOwner(&o, home)
	return o
}
