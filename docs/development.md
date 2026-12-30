[返回 DiskKite 首页](../README.md) · [命令行参考](cli.md)

# 从源码构建 DiskKite

日常使用可以直接[下载发行包](https://github.com/zkevindev/DiskKite/releases/latest)。以下步骤用于本地开发、测试和打包。

## 开发环境

项目使用 Go 和 [MyGo](https://github.com/egoist/mygo)，`main` 默认使用 MyGo 的 `ui.View` 构建窗口。请使用 Go 1.27.3 或更高版本。版本下限见 [go.mod](../go.mod) 和 [MyGo v0.9.2 的 go.mod](https://github.com/egoist/mygo/blob/v0.9.2/go.mod#L3)。

在仓库根目录运行 `go version`，可以看到实际使用的工具链。启用 [Go 自动工具链选择](https://go.dev/doc/toolchain) 时，较旧的 Go 可按需下载兼容版本。首次构建可能需要联网下载依赖。

| 平台 | 图形界面和打包依赖 |
| --- | --- |
| macOS 15 及以上 | 构建应用包时使用系统的 `codesign` 工具 |
| Windows | 经典界面使用 WebView2 |
| Linux | 原生界面使用 GTK 3，经典构建还需要 WebKitGTK 4.1 或 4.0 |

## 测试与编译

```sh
go version
go vet ./...
go vet -tags classic ./...
go test -count=1 ./...
go build .
```

默认构建当前系统的可执行文件。在 macOS 上运行以下命令，生成当前架构的应用包并验证临时签名：

```sh
./build.sh
open build/DiskKite.app
```

<details>
<summary>经典 Web 界面脚本检查（仅 <code>-tags classic</code> 构建需要）</summary>

```sh
node --check web/app.js
node --check web/files.js
node --check web/space.js
node --test web/*.test.cjs
node --check web/growth.js
node --check web/i18n.js
node --check web/ports.js
node --check web/insights.js
cat web/app.js web/files.js web/space.js web/growth.js web/i18n.js web/ports.js web/insights.js | node --check
```

</details>

## 代码入口

| 位置 | 负责的功能 |
| --- | --- |
| [main.go](../main.go) · [native.go](../native.go) · [native_workspace.go](../native_workspace.go) | 命令行、原生窗口、文件拖放、页面状态与异步扫描 |
| [locks.go](../locks.go) · [native_locks.go](../native_locks.go) | 跨平台文件/目录占用句柄排查（macOS `lsof` / Linux `/proc` / Windows Restart Manager） |
| [mcp.go](../mcp.go) | 可选只读本地 MCP Server（stdio JSON-RPC 2.0，复用只读诊断能力） |
| [history.go](../history.go) · [native_history.go](../native_history.go) · [timeline.go](../timeline.go) | 容量历史、体检/守护分类归因、柱图突降回溯与多快照时间轴对比 |
| [syshealth.go](../syshealth.go) · [syshealth_darwin.go](../syshealth_darwin.go) · [native_system.go](../native_system.go) | 系统健康、SSD SMART 指标解析与 macOS `LaunchAgents` 残留状态检测 |
| [advisor.go](../advisor.go) · [advisor_client.go](../advisor_client.go) · [native_advisor.go](../native_advisor.go) | 离线清理规划与可选 AI 深入分析（严格脱敏聚合投影） |
| [app_versions.go](../app_versions.go) · [app_versions_darwin.go](../app_versions_darwin.go) | macOS 应用版本、测试通道、隐藏备份与更新暂存核对 |
| [internal/scan](../internal/scan) | 文件遍历、空间计量、排除规则和重复检测 |
| [internal/rules](../internal/rules) · [internal/apps](../internal/apps) | 缓存规则和应用数据目录匹配 |
| [worktrees.go](../worktrees.go) · [internal/scan/checkout.go](../internal/scan/checkout.go) | 本机 Git 单仓库与工作区工作树识别、忽略目录诊断、失效登记与非强制移除 |
| [aimodels.go](../aimodels.go) · [xcode.go](../xcode.go) · [containers.go](../containers.go) · [hidden.go](../hidden.go) | 本地 AI 模型、macOS Xcode 占用、容器引擎资源清理与 APFS 隐形空间诊断 |
| [checkup.go](../checkup.go) · [volumes.go](../volumes.go) · [update.go](../update.go) · [settings.go](../settings.go) | 一键空间体检、多卷发现、版本检查与本机偏好设置 |
| [idecaches.go](../idecaches.go) · [protected.go](../protected.go) · [export.go](../export.go) · [Casks/diskkite.rb](../Casks/diskkite.rb) | IDE 与测试工具缓存、永久保护路径、脱敏报告导出与 Homebrew Cask |
| [growth.go](../growth.go) · [web/growth.js](../web/growth.js) | 目录、应用与项目产物的本地基准和只读对比 |
| [projects.go](../projects.go) · [internal/scan/projects.go](../internal/scan/projects.go) | 项目依赖与产物识别、修改时间、二次核对与系统回收站操作 |
| [developer.go](../developer.go) | 开发工具缓存位置、未修改时长统计和逐项核对 |
| [duplicates.go](../duplicates.go) · [recovery.go](../recovery.go) | 保留项复核、批量移动与恢复 |
| [uninstall_darwin.go](../uninstall_darwin.go) | macOS 应用包、签名和关联文件核对，确认后移到系统废纸篓 |
| [packaging](../packaging) | 版本信息、应用图标、发布说明与打包脚本 |

## 发行打包

在 macOS 上运行 [打包脚本](../packaging/release.sh)，可以在 `build/<tag>/` 生成三平台、两种架构的压缩包、`SHA256SUMS.txt` 校验清单，以及正式版对应的 **Homebrew Cask**（`diskkite.rb`）、**Windows Scoop**（`diskkite.json`）和 **Winget**（`winget/*.yaml`）发布清单。此命令仅写入本地文件。

```sh
./packaging/release.sh v1.35.0
(cd build/v1.35.0 && shasum -a 256 -c SHA256SUMS.txt)
```

发布新版本时，同步更新 [应用版本](../packaging/Info.plist)、[发布说明](../packaging/notes.md) 和 [Homebrew Cask](../Casks/diskkite.rb)（[README 首页](../README.md#下载与安装) 自动指向 `releases/latest`，无需逐版修改）。推送形如 `v1.35.0` 的标签会触发 [GitHub Actions 工作流](../.github/workflows/build.yml)，三平台测试和命令行检查通过后自动打包并创建 GitHub Release；带预发布后缀的版本会标记为预发布。

发布后请核对标签对应的提交、六个压缩包与 `SHA256SUMS.txt`。

## 原生界面与经典构建

在仓库根目录执行 `go run .` 或 `go run . --native`。默认构建只加载 MyGo 原生窗口，复用 `web/symbols.css` 中的 SVG 图标。执行 `go list -f '{{.EmbedFiles}}' .` 可以核对嵌入资源。要对照经典版的行为，请单独执行 `go run -tags classic .`。

macOS 可运行 `./packaging/preview.sh` 生成 `build/DiskKite Preview.app`。预览应用采用独立的 Bundle ID，与正式版共享配置、空间趋势基准和回收区。扫描不会自动清理。确认移动、恢复、移除工作树或结束进程时，操作会在本机真实执行。

### 原生界面核对清单

- 空间体检可按等级筛选。切换等级、搜索、导航或重新扫描应清空勾选。受保护的内容不可勾选。
- 空间分析可逐级浏览所选目录。大文件和重复副本移入回收区，重复文件每组锁定一份保留文件。清理项目产物使用系统回收站。Git 工作树移除由 Git 直接执行。
- 深度分析包含重复文件、Git 工作树和空间趋势。替换目录、项目或应用基准前需确认。比较期间如原基准发生变化，需重新扫描。
- 监听端口按进程、协议与端口合并绑定地址。展开查看全部地址，提交退出请求前核验进程和端口集合。命令行报告保持只读。
- 在 macOS 的内置位置核对候选文件时，目录勾选不能直接提交删除。对比自选目录和磁盘卷的只读状态，测试永久保护规则、清理方案和按批次恢复。
- 在窄窗口切换中英文、单位和外观，重启后检查设置是否保留。分别在三平台验证文件选择、系统确认对话框和回收站操作。

### 生成文档截图

使用示例数据生成文档截图，不读取用户目录或真实进程。先创建输出目录，再按需运行以下命令：

```sh
mkdir -p build/views
DISKKITE_SHOWCASE_JPEG=docs/images/native.jpg go test -count=1 -run '^TestNativeShowcase$' .
DISKKITE_SHOWCASE_LANG=en DISKKITE_SHOWCASE_JPEG=docs/images/native-en.jpg go test -count=1 -run '^TestNativeShowcase$' .
DISKKITE_NATIVE_PREVIEWS=build/views go test -count=1 -run '^TestNativePagePreviews$' .
for img in map types ports settings; do cp "build/views/$img.png" "docs/images/native-$img.png"; done
DISKKITE_DOC_SCREENSHOTS=docs/images go test -count=1 -run '^TestNativeDocScreenshots$' .
```

> `TestNativeDocScreenshots` 会以统一的 `1060×720` 浅色原生界面重新生成 `docs/images/` 下的文档配图（包含空间分析、大文件、回收区、应用版本、文件占用排查、容量突降回溯、SSD 健康与监听端口）。
