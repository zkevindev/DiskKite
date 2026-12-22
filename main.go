package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"flag"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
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
	scan := flag.Bool("scan", false, "只读统计已识别的本机缓存，输出 JSON")
	analyze := flag.String("analyze", "", "只读统计指定目录，输出 JSON")
	flag.Parse()
	if flag.NArg() != 0 || (*scan && *analyze != "") {
		flag.Usage()
		os.Exit(2)
	}
	if *scan || *analyze != "" {
		ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
		defer cancel()
		var report any
		var err error
		if *analyze != "" {
			path, absErr := filepath.Abs(*analyze)
			if absErr != nil {
				log.Fatal(absErr)
			}
			home, _ := os.UserHomeDir()
			report, err = readOnly(ctx, path, home)
		} else {
			disk, initErr := newDisk()
			if initErr != nil {
				log.Fatal(initErr)
			}
			report, err = disk.Scan(ctx)
		}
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
	disk, err := newDisk()
	if err != nil {
		log.Fatal(err)
	}
	mygo.App.SetName("DiskKite")
	mygo.App.OnBeforeQuit(func(e *mygo.QuitEvent) {
		if disk.moving.Load() {
			e.PreventDefault()
		}
	})
	mygo.Bind(disk)
	mygo.App.WhenReady(func() {
		opts := mygo.WindowOptions{
			Title: "DiskKite", Width: 972, Height: 685, MinWidth: 810, MinHeight: 570,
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
