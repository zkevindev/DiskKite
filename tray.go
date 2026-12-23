package main

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"runtime"
	"sync"
	"time"

	"github.com/egoist/mygo"
)

var (
	navEvent = mygo.NewEvent[string]("diskkite:navigate")

	trayMu      sync.Mutex
	appTray     *mygo.Tray
	mainWin     *mygo.Window
	trayStop    chan struct{}
	trayEnabled bool
	closeToTray bool
	appQuitting bool
)

// makeTrayIconPNG renders a crisp 32x32 monochrome template PNG kite/diamond icon
// for macOS menu bar & system trays without external asset dependencies.
func makeTrayIconPNG() []byte {
	const size = 32
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	black := color.NRGBA{0, 0, 0, 255}
	set := func(x, y int) {
		if x >= 0 && x < size && y >= 0 && y < size {
			img.SetNRGBA(x, y, black)
		}
	}
	// Draw kite diamond outline (2px stroke) + subtle center ring
	cx, cy := 16, 15
	for y := 3; y <= 27; y++ {
		for x := 3; x <= 29; x++ {
			dx := x - cx
			if dx < 0 {
				dx = -dx
			}
			dy := y - cy
			if dy < 0 {
				dy = -dy
			}
			dist := dx + dy
			if dist >= 10 && dist <= 12 {
				set(x, y)
			}
			if dx*dx+dy*dy <= 9 {
				set(x, y)
			}
		}
	}
	// Short kite tail
	for i := 0; i < 4; i++ {
		set(cx+i/2, 26+i)
		set(cx+i/2+1, 26+i)
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

func formatTrayFree(avail int64, unit string) string {
	if avail <= 0 {
		return "DiskKite"
	}
	if unit == "decimal" {
		gb := float64(avail) / 1e9
		if gb >= 1000 {
			return fmt.Sprintf("%.2f TB", gb/1000)
		}
		return fmt.Sprintf("%.0f GB", gb)
	}
	gib := float64(avail) / float64(1<<30)
	if gib >= 1024 {
		return fmt.Sprintf("%.2f TiB", gib/1024)
	}
	return fmt.Sprintf("%.0f GiB", gib)
}

func buildTrayMenu(d *Disk, s Settings) (*mygo.Menu, string) {
	en := s.Language == "en"
	title := ""
	diskLabel := "内置磁盘"
	if en {
		diskLabel = "Built-in Disk"
	}
	diskBadge := "—"
	if vol, err := d.Volume(); err == nil && vol.Total > 0 {
		title = formatTrayFree(vol.Available, s.Unit)
		diskBadge = formatTrayFree(vol.Available, s.Unit) + " / " + formatTrayFree(vol.Total, s.Unit)
	}

	items := []*mygo.MenuItem{
		{Label: diskLabel, Badge: diskBadge, Disabled: true},
	}

	// Add external volumes if present
	if vols, err := d.Volumes(); err == nil {
		for _, v := range vols {
			if v.Builtin || v.Total <= 0 {
				continue
			}
			items = append(items, &mygo.MenuItem{
				Label:    v.Name,
				Badge:    formatTrayFree(v.Available, s.Unit),
				Disabled: true,
			})
		}
	}

	// Lightweight health telemetry line
	if h, err := collectSystemHealth(context.Background(), d.home); err == nil {
		memPct := int(h.Memory.UsedPct + 0.5)
		detail := fmt.Sprintf("RAM %d%%", memPct)
		if h.Battery.Present {
			if h.Battery.MaxCapacity > 0 {
				detail += fmt.Sprintf(" · Batt %d%% (%d%%)", h.Battery.Percent, h.Battery.MaxCapacity)
			} else {
				detail += fmt.Sprintf(" · Batt %d%%", h.Battery.Percent)
			}
		}
		label := "系统状态"
		if en {
			label = "System"
		}
		items = append(items, &mygo.MenuItem{Label: label, Badge: detail, Disabled: true})
	}

	openView := func(target string) func(*mygo.MenuItem, *mygo.Window) {
		return func(*mygo.MenuItem, *mygo.Window) {
			trayMu.Lock()
			win := mainWin
			trayMu.Unlock()
			if win != nil {
				win.Show()
				win.Focus()
				navEvent.Emit(win, target)
			}
		}
	}

	lbl := func(zh, enStr string) string {
		if en {
			return enStr
		}
		return zh
	}

	items = append(items,
		mygo.Separator(),
		&mygo.MenuItem{Label: lbl("打开空间体检", "Open Space Checkup"), Click: openView("checkup")},
		&mygo.MenuItem{Label: lbl("系统状态与维护", "System Status & Maintenance"), Click: openView("health")},
		&mygo.MenuItem{Label: lbl("空间分析", "Space Analysis"), Click: openView("analysis")},
		&mygo.MenuItem{Label: lbl("回收区", "Recovery Zone"), Click: openView("bin")},
		mygo.Separator(),
		&mygo.MenuItem{Label: lbl("立即刷新状态", "Refresh Status Now"), Click: func(*mygo.MenuItem, *mygo.Window) {
			go refreshTray(d)
		}},
		&mygo.MenuItem{Label: lbl("退出 DiskKite", "Quit DiskKite"), Click: func(*mygo.MenuItem, *mygo.Window) {
			trayMu.Lock()
			appQuitting = true
			trayMu.Unlock()
			mygo.App.Quit()
		}},
	)
	return mygo.NewMenu(items), title
}

func refreshTray(d *Disk) {
	s, err := d.Settings()
	if err != nil {
		s = defaultSettings()
	}
	menu, title := buildTrayMenu(d, s)
	trayMu.Lock()
	t := appTray
	trayMu.Unlock()
	if t == nil {
		return
	}
	if runtime.GOOS == "darwin" {
		t.SetTitle(title)
	}
	t.SetMenu(menu)
}

func initTray(d *Disk, win *mygo.Window) {
	trayMu.Lock()
	mainWin = win
	trayMu.Unlock()
	s, err := d.Settings()
	if err != nil {
		s = defaultSettings()
	}
	applyTraySettings(d, s)
}

func applyTraySettings(d *Disk, s Settings) {
	trayMu.Lock()
	win := mainWin
	closeToTray = s.CloseToTray && s.ShowMenuBar
	trayEnabled = s.ShowMenuBar
	if win == nil {
		trayMu.Unlock()
		return
	}
	if !s.ShowMenuBar {
		if trayStop != nil {
			close(trayStop)
			trayStop = nil
		}
		if appTray != nil {
			appTray.Destroy()
			appTray = nil
		}
		trayMu.Unlock()
		return
	}
	existing := appTray
	trayMu.Unlock()

	if existing != nil {
		go refreshTray(d)
		return
	}

	menu, title := buildTrayMenu(d, s)
	opts := mygo.TrayOptions{
		ID:              "diskkite-status",
		Icon:            makeTrayIconPNG(),
		IconIsTemplate:  true,
		MonospacedTitle: true,
		ToolTip:         "DiskKite",
		Menu:            menu,
	}
	if runtime.GOOS == "darwin" {
		opts.Title = title
	}
	t, err := mygo.NewTray(opts)
	if err != nil {
		return
	}
	stop := make(chan struct{})
	trayMu.Lock()
	appTray = t
	trayStop = stop
	trayMu.Unlock()

	go func() {
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
				refreshTray(d)
			}
		}
	}()
}

func shouldHideOnClose() bool {
	trayMu.Lock()
	defer trayMu.Unlock()
	return !appQuitting && trayEnabled && closeToTray && appTray != nil
}
