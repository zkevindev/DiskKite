//go:build darwin

package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"flag"
	"log"
	"os"
	"strings"

	"github.com/egoist/mygo"
)

//go:embed web/index.html
var page string

//go:embed web/app.js
var script string

//go:embed web/style.css
var style string

//go:embed web/symbols.css
var symbols string

func main() {
	scan := flag.Bool("scan", false, "只读查询本机可清理缓存，输出 JSON")
	flag.Parse()
	disk, err := newDisk()
	if err != nil {
		log.Fatal(err)
	}
	if *scan {
		report, err := disk.Scan(context.Background())
		if err != nil {
			log.Fatal(err)
		}
		out := json.NewEncoder(os.Stdout)
		out.SetIndent("", "  ")
		if err := out.Encode(report); err != nil {
			log.Fatal(err)
		}
		return
	}
	mygo.App.SetName("DiskKite")
	mygo.App.OnBeforeQuit(func(e *mygo.QuitEvent) {
		if disk.moving.Load() {
			e.PreventDefault()
		}
	})
	mygo.Bind(disk)
	mygo.App.WhenReady(func() {
		win := mygo.NewWindow(mygo.WindowOptions{
			Title: "DiskKite", Width: 972, Height: 685, MinWidth: 810, MinHeight: 570,
			TitleBarStyle: mygo.TitleBarHidden, TitleBarHeight: 52,
			BackgroundColor: "light-dark(#ffffff, #202327)",
			Page:            mygo.PageOptions{DevTools: mygo.DevToolsDisabled},
		})
		win.OnClose(func(e *mygo.CloseEvent) {
			if disk.moving.Load() {
				e.PreventDefault()
			}
		})
		win.Page().OnWillNavigate(func(e *mygo.NavigateEvent) { e.PreventDefault() })
		html := strings.NewReplacer("/*STYLE*/", style+"\n"+symbols, "/*SCRIPT*/", script).Replace(page)
		win.Page().LoadHTML(html, "")
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
