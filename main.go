package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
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

// The desktop scan also prepares cleanup tickets. They are never CLI output.
func cliCacheReport(ctx context.Context, disk *Disk) (Report, error) {
	r, err := disk.Scan(ctx)
	if err != nil {
		return Report{}, err
	}
	r.ReadOnly = true
	for i := range r.Items {
		r.Items[i].ID = ""
	}
	return r, nil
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
	ports := flag.Bool("ports", false, "只读列出本机 TCP 监听和 UDP 绑定端口")
	worktrees := flag.String("worktrees", "", "只读列出本机 Git 仓库或工作区的工作树和保留原因")
	aiModels := flag.Bool("ai-models", false, "只读列出本机 AI 模型（Ollama/HF/LM Studio/ModelScope）与本地 Agent（Codex/Claude/Cursor/OpenCode/Worktree Desk 等）占用")
	ideCaches := flag.Bool("ide-caches", false, "只读列出本机 JetBrains、Playwright、编辑器与 Android/Gradle 缓存")
	toolchains := flag.Bool("toolchains", false, "只读列出本机 nvm/fnm/pyenv/uv/rustup/Go/Homebrew 历史工具链版本")
	appCaches := flag.Bool("app-caches", false, "只读列出浏览器、通讯软件缓存、用户日志与 iCloud 本地大副本")
	installers := flag.Bool("installers", false, "只读列出下载、桌面与文稿目录中的遗留安装包（.dmg/.pkg/.iso 等）")
	archives := flag.Bool("archives", false, "只读列出已解压的冗余压缩包与大型虚拟机磁盘镜像")
	statusFlag := flag.Bool("status", false, "只读输出实时系统健康状态（CPU、内存、磁盘、电池与用户启动项）")
	ledgerFlag := flag.Bool("ledger", false, "只读输出本机清理历史账单与累计释放空间")
	guardFlag := flag.Bool("guard", false, "记录一次轻量空间快照并检查低空间/异常增长阈值（供 LaunchAgent 调用）")
	lowGiB := flag.Int("low-gib", 20, "搭配 --guard 使用的低空间预警阈值（GiB）")
	spikeGiB := flag.Int("spike-gib", 10, "搭配 --guard 使用的增长暴涨提醒阈值（GiB）")
	warnBelowGiB := flag.Float64("warn-below-gib", 0, "检查主卷可用空间是否低于指定 GiB，低于时返回退出码 2")
	pretty := flag.Bool("pretty", false, "以终端友好的表格摘要格式输出结果（默认 JSON）")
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
	native := flag.Bool("native", nativeDefault == "1", "打开原生界面预览")
	flag.Parse()
	commands := 0
	for _, enabled := range []bool{*cacheScan, *ports, *checkup, *worktrees != "", *aiModels, *ideCaches, *toolchains, *appCaches, *installers, *archives, *statusFlag, *ledgerFlag, *guardFlag, *xcode, *containers, *hiddenSpace, *growth != "", *residuals, *history, *recovery, *developer, *projects != "", *duplicates != "", *apps, *analyze != "", *app != "", *large != ""} {
		if enabled {
			commands++
		}
	}
	usesMinimum := false
	usesGuardOpts := false
	flag.Visit(func(f *flag.Flag) {
		if f.Name == "min-mib" {
			usesMinimum = true
		}
		if f.Name == "low-gib" || f.Name == "spike-gib" {
			usesGuardOpts = true
		}
	})
	nativeFlag := false
	flag.Visit(func(f *flag.Flag) {
		if f.Name == "native" {
			nativeFlag = true
		}
	})
	nativeOnly := flag.NFlag() == 1 && nativeFlag
	standaloneWarn := *warnBelowGiB > 0 && commands == 0
	if (nativeFlag && !nativeOnly) || flag.NArg() != 0 || (flag.NFlag() > 0 && !nativeOnly && !standaloneWarn && commands != 1) || (usesMinimum || len(excludes) > 0) && *large == "" && *duplicates == "" || (usesGuardOpts && !*guardFlag) {
		flag.Usage()
		os.Exit(2)
	}
	if flag.NFlag() > 0 && !nativeOnly {
		ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
		defer cancel()
		if standaloneWarn {
			disk, initErr := newDisk()
			if initErr != nil {
				log.Fatal(initErr)
			}
			vol, err := disk.Volume()
			if err != nil {
				log.Fatal(err)
			}
			freeGiB := float64(vol.Available) / float64(1<<30)
			if *pretty {
				fmt.Printf("Volume Free: %.2f GiB (threshold: %.2f GiB)\n", freeGiB, *warnBelowGiB)
			} else {
				printJSON(map[string]any{
					"readOnly":     true,
					"available":    vol.Available,
					"total":        vol.Total,
					"freeGiB":      freeGiB,
					"thresholdGiB": *warnBelowGiB,
					"below":        freeGiB < *warnBelowGiB,
				})
			}
			if freeGiB < *warnBelowGiB {
				os.Exit(2)
			}
			return
		}
		var report any
		var err error
		if *ports {
			report, err = new(portState).report(ctx, false)
		} else if *worktrees != "" {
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
			report, _, err = scanAIModels((&Disk{home: home}).inspectionContext(ctx), home)
		} else if *ideCaches {
			home, homeErr := os.UserHomeDir()
			if homeErr != nil {
				log.Fatal(homeErr)
			}
			report, _, err = scanIDECaches((&Disk{home: home}).inspectionContext(ctx), home, nil)
		} else if *toolchains {
			home, homeErr := os.UserHomeDir()
			if homeErr != nil {
				log.Fatal(homeErr)
			}
			report, _, err = scanToolchains((&Disk{home: home}).inspectionContext(ctx), home, nil)
		} else if *appCaches {
			home, homeErr := os.UserHomeDir()
			if homeErr != nil {
				log.Fatal(homeErr)
			}
			report, _, err = scanAppCaches((&Disk{home: home}).inspectionContext(ctx), home, nil)
		} else if *installers {
			home, homeErr := os.UserHomeDir()
			if homeErr != nil {
				log.Fatal(homeErr)
			}
			report, _, err = scanInstallers((&Disk{home: home}).inspectionContext(ctx), home, nil)
		} else if *archives {
			home, homeErr := os.UserHomeDir()
			if homeErr != nil {
				log.Fatal(homeErr)
			}
			report, _, err = scanArchivesAndVMs((&Disk{home: home}).inspectionContext(ctx), home, nil)
		} else if *xcode {
			home, homeErr := os.UserHomeDir()
			if homeErr != nil {
				log.Fatal(homeErr)
			}
			report, _, err = scanXcode((&Disk{home: home}).inspectionContext(ctx), home, 30)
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
			case *statusFlag:
				report, err = disk.SystemHealth(ctx)
			case *ledgerFlag:
				report, err = disk.CleanupLedger()
			case *guardFlag:
				report, err = disk.RunGuardCheck(ctx, *lowGiB, *spikeGiB, true)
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
				report, err = cliCacheReport(ctx, disk)
			}
		}
		if err != nil {
			log.Fatal(err)
		}
		if !*pretty || !printPretty(os.Stdout, report) {
			printJSON(report)
		}
		if *warnBelowGiB > 0 {
			if disk, initErr := newDisk(); initErr == nil {
				if vol, vErr := disk.Volume(); vErr == nil {
					if float64(vol.Available)/float64(1<<30) < *warnBelowGiB {
						os.Exit(2)
					}
				}
			}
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
			return
		}
		trayMu.Lock()
		appQuitting = true
		trayMu.Unlock()
	})
	mygo.Bind(disk)
	mygo.App.WhenReady(func() {
		if *native {
			startNative(disk)
		} else {
			openWebWindow(disk)
		}
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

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

func printJSON(report any) {
	out := json.NewEncoder(os.Stdout)
	out.SetIndent("", "  ")
	if err := out.Encode(report); err != nil {
		log.Fatal(err)
	}
}
