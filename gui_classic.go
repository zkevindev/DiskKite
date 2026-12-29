//go:build classic

package main

import (
	_ "embed"
	"runtime"
	"strings"

	"github.com/egoist/mygo"
)

const guiMode = "web"

var navEvent = mygo.NewEvent[string]("diskkite:navigate")

func navigateFromTray(win *mygo.Window, target string) { navEvent.Emit(win, target) }
func prepareGUI(d *Disk) {
	mygo.Bind(d)
	mygo.App.WhenReady(func() { openWebWindow(d) })
}

//go:embed web/index.html
var page string

//go:embed web/app.js
var script string

//go:embed web/files.js
var filesScript string

//go:embed web/space.js
var spaceScript string

//go:embed web/growth.js
var growthScript string

//go:embed web/ports.js
var portsScript string

//go:embed web/insights.js
var insightsScript string

//go:embed web/i18n.js
var i18nScript string

//go:embed web/presets.js
var presetsScript string

//go:embed web/style.css
var style string

func openWebWindow(disk *Disk) *mygo.Window {
	opts := mygo.WindowOptions{
		Title: "DiskKite", Width: 1060, Height: 720, MinWidth: 840, MinHeight: 580,
		TitleBarStyle:   mygo.TitleBarDefault,
		BackgroundColor: "light-dark(#ffffff, #202327)",
		Page:            mygo.PageOptions{DevTools: mygo.DevToolsDisabled},
	}
	if runtime.GOOS == "darwin" {
		opts.TitleBarStyle = mygo.TitleBarHidden
		opts.TitleBarHeight = 52
	}
	win := mygo.NewWindow(opts)
	win.OnClose(func(e *mygo.CloseEvent) {
		if disk.moving.Load() {
			e.PreventDefault()
			return
		}
		if shouldHideOnClose() {
			e.PreventDefault()
			win.Hide()
		}
	})
	win.Page().OnWillNavigate(func(e *mygo.NavigateEvent) { e.PreventDefault() })
	html := strings.NewReplacer("/*STYLE*/", style+"\n"+symbols, "/*SCRIPT*/", script+"\n"+filesScript+"\n"+spaceScript+"\n"+growthScript+"\n"+i18nScript+"\n"+presetsScript+"\n"+portsScript+"\n"+insightsScript).Replace(page)
	win.Page().LoadHTML(html, "")
	initTray(disk, win)
	return win
}
