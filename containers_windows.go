//go:build windows

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	kernel32DLL      = windows.NewLazySystemDLL("kernel32.dll")
	procWaitNamedPipe = kernel32DLL.NewProc("WaitNamedPipeW")
)

var windowsDockerPipes = []ContainerEngine{
	{Name: "Docker Desktop", Socket: `\\.\pipe\docker_engine`},
	{Name: "Docker Desktop (Linux)", Socket: `\\.\pipe\dockerDesktopLinuxEngine`},
	{Name: "Podman", Socket: `\\.\pipe\podman-machine-default`},
}

func isAllowedWindowsPipe(pipePath string) bool {
	for _, cand := range windowsDockerPipes {
		if strings.EqualFold(cand.Socket, pipePath) {
			return true
		}
	}
	return false
}

func probeWindowsPipe(pipePath string) bool {
	ptr, err := windows.UTF16PtrFromString(pipePath)
	if err != nil {
		return false
	}
	// 1ms non-blocking probe: returns non-zero if the local named pipe server is active.
	r1, _, _ := procWaitNamedPipe.Call(uintptr(unsafe.Pointer(ptr)), 1)
	return r1 != 0
}

func discoverContainerEngines(_ string) []ContainerEngine {
	engines := []ContainerEngine{}
	for _, cand := range windowsDockerPipes {
		if probeWindowsPipe(cand.Socket) {
			engines = append(engines, cand)
			// Avoid duplicating Docker Desktop when both legacy and Linux pipes alias the same daemon.
			if strings.HasPrefix(cand.Name, "Docker Desktop") {
				break
			}
		}
	}
	return engines
}

type winPipeAddr string

func (winPipeAddr) Network() string  { return "npipe" }
func (a winPipeAddr) String() string { return string(a) }

type winPipeConn struct {
	file *os.File
	addr winPipeAddr
	stop func() bool
}

func (c *winPipeConn) Read(p []byte) (int, error)         { return c.file.Read(p) }
func (c *winPipeConn) Write(p []byte) (int, error)        { return c.file.Write(p) }
func (c *winPipeConn) LocalAddr() net.Addr                { return c.addr }
func (c *winPipeConn) RemoteAddr() net.Addr               { return c.addr }
func (c *winPipeConn) SetDeadline(time.Time) error        { return nil }
func (c *winPipeConn) SetReadDeadline(time.Time) error    { return nil }
func (c *winPipeConn) SetWriteDeadline(time.Time) error   { return nil }
func (c *winPipeConn) Close() error {
	if c.stop != nil {
		c.stop()
	}
	return c.file.Close()
}

func dialWindowsPipe(ctx context.Context, pipePath string) (net.Conn, error) {
	if !isAllowedWindowsPipe(pipePath) {
		return nil, errors.New("仅允许连接本机受信任容器引擎管道")
	}
	ptr, err := windows.UTF16PtrFromString(pipePath)
	if err != nil {
		return nil, err
	}
	h, err := windows.CreateFile(
		ptr,
		windows.GENERIC_READ|windows.GENERIC_WRITE,
		0,
		nil,
		windows.OPEN_EXISTING,
		0,
		0,
	)
	if err != nil {
		return nil, fmt.Errorf("容器引擎管道不可用 (%w)", err)
	}
	f := os.NewFile(uintptr(h), pipePath)
	stop := context.AfterFunc(ctx, func() { _ = f.Close() })
	return &winPipeConn{file: f, addr: winPipeAddr(pipePath), stop: stop}, nil
}

func dockerSocketRequest(ctx context.Context, socket, method, endpoint string, result any) error {
	if !isAllowedWindowsPipe(socket) {
		return errors.New("容器引擎未运行或本地管道不可用")
	}
	transport := &http.Transport{
		DisableKeepAlives: true,
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return dialWindowsPipe(ctx, socket)
		},
	}
	req, err := http.NewRequestWithContext(ctx, method, "http://localhost/"+endpoint, nil)
	if err != nil {
		return err
	}
	resp, err := transport.RoundTrip(req)
	if err != nil {
		return fmt.Errorf("引擎连接失败 (%w)", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("引擎返回 %s", resp.Status)
	}
	if result == nil || resp.StatusCode == http.StatusNoContent {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
		return nil
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 32<<20)).Decode(result)
}
