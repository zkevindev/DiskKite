package main

import (
	"context"
	"encoding/binary"
	"net"
	"os"
	"strconv"
	"strings"
	"unsafe"

	"github.com/egoist/mygo"
	"golang.org/x/sys/windows"
)

func windowsOwner(pid int, h windows.Handle) portOwner {
	o := portOwner{pid: pid}
	var created, exit, kernel, user windows.Filetime
	if windows.GetProcessTimes(h, &created, &exit, &kernel, &user) != nil {
		return o
	}
	o.start = created.Nanoseconds()
	buf := make([]uint16, 32768)
	n := uint32(len(buf))
	if windows.QueryFullProcessImageName(h, 0, &buf[0], &n) != nil {
		return o
	}
	o.path = windows.UTF16ToString(buf[:n])
	var session, self uint32
	if windows.ProcessIdToSessionId(uint32(pid), &session) != nil || session == 0 || windows.ProcessIdToSessionId(uint32(os.Getpid()), &self) != nil || session != self {
		o.reason = "无法核实当前登录会话"
		return o
	}
	var token windows.Token
	if windows.OpenProcessToken(h, windows.TOKEN_QUERY, &token) != nil {
		return o
	}
	defer token.Close()
	me, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return o
	}
	who, err := token.GetTokenUser()
	if err != nil || !who.User.Sid.Equals(me.User.Sid) || token.IsElevated() {
		o.reason = "其他用户、权限提升或令牌无法核实"
		return o
	}
	system, err := windows.GetWindowsDirectory()
	if err != nil || strings.HasPrefix(strings.ToLower(o.path), strings.ToLower(system)+"\\") {
		o.reason = "系统目录或无法核实系统路径"
		return o
	}
	o.own = true
	return o
}

// The owner-PID tables include one DWORD count, then fixed-width rows.
// Ports are in network byte order even on little-endian hosts.
func windowsPortTable(proto string, v6 bool) ([]PortRow, error) {
	dll := windows.NewLazySystemDLL("iphlpapi.dll")
	proc := dll.NewProc("GetExtended" + proto + "Table")
	family := uintptr(windows.AF_INET)
	class, size := uintptr(3), 24 // TCP_TABLE_OWNER_PID_LISTENER
	if proto == "Udp" {
		class, size = 1, 12
	}
	if v6 {
		family = windows.AF_INET6
		if proto == "Tcp" {
			size = 56
		} else {
			size = 28
		}
	}
	var n uint32
	buf := make([]byte, 16384)
	for attempt := 0; attempt < 4; attempt++ {
		n = uint32(len(buf))
		code, _, _ := proc.Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&n)), 0, family, class, 0)
		if code == uintptr(windows.ERROR_INSUFFICIENT_BUFFER) && n > 0 && n < 64<<20 {
			buf = make([]byte, n)
			continue
		}
		if code != 0 || n < 4 || int(n) > len(buf) {
			return nil, errPortRead
		}
		num := int(binary.LittleEndian.Uint32(buf))
		if num > (int(n)-4)/size {
			return nil, errPortRead
		}
		var rows []PortRow
		for i := 0; i < num; i++ {
			b := buf[4+size*i : 4+size*(i+1)]
			pid := int(binary.LittleEndian.Uint32(b[size-4:]))
			if !v6 && proto == "Tcp" {
				b = b[4:]
			}
			addr := net.IP(b[:4]).String()
			off := 4
			if v6 {
				addr = net.IP(b[:16]).String()
				if zone := binary.LittleEndian.Uint32(b[16:]); zone > 0 {
					addr += "%" + strconv.Itoa(int(zone))
				}
				off = 20
			}
			if port := binary.BigEndian.Uint16(b[off:]); port != 0 {
				rows = append(rows, PortRow{Protocol: strings.ToUpper(proto), PID: pid, Address: addr, Port: int(port)})
			}
		}
		return rows, nil
	}
	return nil, errPortRead
}

func localPorts(ctx context.Context) ([]PortRow, error) {
	var rows []PortRow
	owners := map[int]portOwner{}
	for _, proto := range []string{"Tcp", "Udp"} {
		for _, v6 := range []bool{false, true} {
			items, err := windowsPortTable(proto, v6)
			if err != nil {
				return nil, err
			}
			for _, item := range items {
				if ctx.Err() != nil {
					return nil, ctx.Err()
				}
				if _, seen := owners[item.PID]; !seen {
					h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(item.PID))
					if err == nil {
						owners[item.PID] = windowsOwner(item.PID, h)
						windows.CloseHandle(h)
					} else {
						owners[item.PID] = portOwner{pid: item.PID}
					}
				}
				item.owner = owners[item.PID]
				rows = append(rows, item)
			}
		}
	}
	return rows, nil
}

func stopPortOwner(o portOwner) error {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION|windows.PROCESS_TERMINATE, false, uint32(o.pid))
	if err != nil {
		return err
	}
	defer windows.CloseHandle(h)
	if !o.allowed() || windowsOwner(o.pid, h) != o {
		return errPortChanged
	}
	return windows.TerminateProcess(h, 1)
}

// MyGo's legacy Windows fallback can map the native Cancel button to
// index 1. Require an explicit IDOK and default to the native Cancel button.
func showPortConfirmation(opts mygo.MessageOptions) (bool, error) {
	text, err := windows.UTF16PtrFromString(opts.Message + "\r\n\r\n" + opts.Detail)
	if err != nil {
		return false, err
	}
	title, err := windows.UTF16PtrFromString(opts.Title)
	if err != nil {
		return false, err
	}
	const idOK = 1
	result, err := windows.MessageBox(windows.HWND(opts.Parent.NativeHandle()), text, title,
		windows.MB_OKCANCEL|windows.MB_DEFBUTTON2|windows.MB_ICONWARNING)
	return result == idOK, err
}
