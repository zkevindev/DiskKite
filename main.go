package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"flag"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/egoist/mygo"
	"github.com/zkevindev/DiskKite/internal/scan"
)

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

//go:embed web/insights.js
var insightsScript string

//go:embed web/i18n.js
var i18nScript string

//go:embed web/style.css
var style string

//go:embed web/symbols.css
var symbols string

func appReport(ctx context.Context, d *Disk, selection string) (Breakdown, error) {
	var chosen string
	for _, app := range d.Applications() {
		if app.Path == selection {
			chosen = app.Path
			break
		}
		if app.Name == selection {
			if chosen != "" {
				return Breakdown{}, errors.New("存在同名应用，请使用 --apps 列出的完整路径")
			}
			chosen = app.Path
		}
	}
	if chosen == "" {
		return Breakdown{}, errors.New("未找到该应用，请通过 --apps 查看名称和路径")
	}
	report, err := d.AnalyzeApp(ctx, chosen)
	if err != nil {
		return Breakdown{}, err
	}
	report.ReadOnly = true
	for i := range report.Items {
		report.Items[i].Advice.ID = ""
	}
	return report, nil
}

func main() {
	cacheScan := flag.Bool("scan", false, "只读统计已识别的本机缓存，输出 JSON")
	checkup := flag.Bool("checkup", false, "只读执行一键空间体检，汇总主要可释放与隐形空间")
	analyze := flag.String("analyze", "", "只读统计指定目录，输出 JSON")
	apps := flag.Bool("apps", false, "列出可分析的应用和数据目录，输出 JSON")
	app := flag.String("app", "", "按 --apps 中的名称或完整路径只读分析应用，输出 JSON")
	large := flag.String("large", "", "递归列出指定目录中占用最大的文件")
	duplicates := flag.String("duplicates", "", "按大小和 SHA-256 对指定目录查重")
	residuals := flag.Bool("residuals", false, "只读列出疑似卸载残留")
	worktrees := flag.String("worktrees", "", "只读列出本机 Git 仓库或工作区的工作树和保留原因")
	aiModels := flag.Bool("ai-models", false, "只读列出本机 Ollama、Hugging Face 和 LM Studio 模型占用")
	ideCaches := flag.Bool("ide-caches", false, "只读列出本机 JetBrains、Playwright、编辑器与 Android/Gradle 缓存")
	xcode := flag.Bool("xcode", false, "只读列出 macOS Xcode 衍生数据、归档、设备符号和模拟器缓存")
	containers := flag.Bool("containers", false, "只读列出本机 Docker/OrbStack/Colima/Podman 镜像、容器和构建缓存")
	hiddenSpace := flag.Bool("hidden-space", false, "只读诊断 macOS APFS 可清除空间、本地快照和 iOS 备份")
	projects := flag.String("projects", "", "只读查找项目依赖和构建产物，默认核对 30 天未修改的目录")
	developer := flag.Bool("developer", false, "只读汇总开发工具缓存及 7、30、90 天未修改的候选项，不含文件路径")
	recovery := flag.Bool("recovery", false, "只读汇总回收区占用、存放时间和异常，不含文件路径")
	growth := flag.String("growth", "", "与已保存基准只读对比，指定 folders、apps 或 projects")
	history := flag.Bool("history", false, "只读列出本地空间记录")
	minimum := flag.Int("min-mib", 100, "最低 MiB（--large 默认 100，--duplicates 默认 10）")
	var excludes []string
	flag.Func("exclude", "排除名称或相对路径（--large、--duplicates，可重复）", func(s string) error { excludes = append(excludes, s); return nil })
	flag.Parse()
	commands := 0
	for _, enabled := range []bool{*cacheScan, *checkup, *worktrees != "", *aiModels, *ideCaches, *xcode, *containers, *hiddenSpace, *growth != "", *residuals, *history, *recovery, *developer, *projects != "", *duplicates != "", *apps, *analyze != "", *app != "", *large != ""} {
		if enabled {
			commands++
		}
	}
	usesMinimum := false
	flag.Visit(func(f *flag.Flag) {
		if f.Name == "min-mib" {
			usesMinimum = true
		}
	})
	if flag.NArg() != 0 || flag.NFlag() > 0 && commands != 1 || (usesMinimum || len(excludes) > 0) && *large == "" && *duplicates == "" {
		flag.Usage()
		os.Exit(2)
	}
	if flag.NFlag() > 0 {
		ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
		defer cancel()
		var report any
		var err error
		if *worktrees != "" {
			path, absErr := filepath.Abs(*worktrees)
			if absErr != nil {
				log.Fatal(absErr)
			}
			report, err = scanWorktrees(ctx, path)
		} else if *projects != "" {
			path, absErr := filepath.Abs(*projects)
			if absErr != nil {
				log.Fatal(absErr)
			}
			report, err = scan.Projects(ctx, path, 30)
		} else if *duplicates != "" {
			path, absErr := filepath.Abs(*duplicates)
			if absErr != nil {
				log.Fatal(absErr)
			}
			if !usesMinimum {
				*minimum = 10
			}
			report, err = scan.Duplicates(ctx, path, *minimum, excludes...)
		} else if *large != "" {
			path, absErr := filepath.Abs(*large)
			if absErr != nil {
				log.Fatal(absErr)
			}
			report, err = largeFiles(ctx, path, *minimum, excludes...)
		} else if *aiModels {
			home, homeErr := os.UserHomeDir()
			if homeErr != nil {
				log.Fatal(homeErr)
			}
			report, _, err = scanAIModels(ctx, home)
		} else if *ideCaches {
			home, homeErr := os.UserHomeDir()
			if homeErr != nil {
				log.Fatal(homeErr)
			}
			report, _, err = scanIDECaches(ctx, home, nil)
		} else if *xcode {
			home, homeErr := os.UserHomeDir()
			if homeErr != nil {
				log.Fatal(homeErr)
			}
			report, _, err = scanXcode(ctx, home, 30)
		} else if *containers {
			home, homeErr := os.UserHomeDir()
			if homeErr != nil {
				log.Fatal(homeErr)
			}
			report, _, err = scanContainers(ctx, home)
		} else if *hiddenSpace {
			home, homeErr := os.UserHomeDir()
			if homeErr != nil {
				log.Fatal(homeErr)
			}
			report, err = scanHiddenSpace(ctx, home)
		} else if *analyze != "" {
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
			switch {
			case *checkup:
				report, err = disk.SpaceCheckup(ctx)
			case *residuals:
				report, err = disk.Residuals(ctx)
			case *developer:
				report, err = disk.DeveloperCaches(ctx)
			case *recovery:
				report, err = disk.readBatches(ctx, nil)
			case *growth != "":
				report, err = disk.CompareGrowth(ctx, *growth)
			case *history:
				report, err = disk.SpaceHistory()
			case *apps:
				report = disk.Applications()
			case *app != "":
				report, err = appReport(ctx, disk, *app)
			default:
				report, err = disk.Scan(ctx)
			}
		}
		if err != nil {
			log.Fatal(err)
		}
		printJSON(report)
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
			}
		})
		win.Page().OnWillNavigate(func(e *mygo.NavigateEvent) { e.PreventDefault() })
		html := strings.NewReplacer("/*STYLE*/", style+"\n"+symbols, "/*SCRIPT*/", script+"\n"+filesScript+"\n"+spaceScript+"\n"+growthScript+"\n"+i18nScript+"\n"+insightsScript).Replace(page)
		win.Page().LoadHTML(html, "")
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

func printJSON(report any) {
	out := json.NewEncoder(os.Stdout)
	out.SetIndent("", "  ")
	if err := out.Encode(report); err != nil {
		log.Fatal(err)
	}
}
