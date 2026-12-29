[返回 DiskKite 首页](../README.md) · [命令行参考](cli.md)

# 从源码构建 DiskKite

日常使用可以直接[下载发行包](https://github.com/zkevindev/DiskKite/releases/latest)。以下步骤用于本地开发、测试和打包。

## 开发环境

项目使用 Go 和 [MyGo](https://github.com/egoist/mygo)，界面由 Go 嵌入 HTML、CSS 和 JavaScript。请使用 Go 1.27.3 或更高版本。版本下限见 [go.mod](../go.mod) 和 [MyGo v0.9.2 的 go.mod](https://github.com/egoist/mygo/blob/v0.9.2/go.mod#L3)。

在仓库根目录运行 `go version`，可以看到实际使用的工具链。启用 [Go 自动工具链选择](https://go.dev/doc/toolchain) 时，较旧的 Go 可按需下载兼容版本。首次构建可能需要联网下载依赖。

| 平台 | 图形界面和打包依赖 |
| --- | --- |
| macOS 15 及以上 | 构建应用包时使用系统的 `codesign` 工具 |
| Windows | 图形界面使用 WebView2 |
| Linux | 图形界面使用 GTK 3 和 WebKitGTK 4.1 或 4.0 |

## 测试与编译

```sh
go version
go vet ./...
go test -count=1 ./...
go build .
```

默认构建当前系统的可执行文件。界面脚本无需单独打包。使用 Node.js 可检查嵌入前后的脚本语法。

```sh
node --check web/app.js
node --check web/files.js
node --check web/space.js
node --test web/space.test.cjs web/files.test.cjs web/growth.test.cjs web/ports.test.cjs web/insights.test.cjs
node --check web/growth.js
node --check web/i18n.js
node --check web/ports.js
node --check web/insights.js
cat web/app.js web/files.js web/space.js web/growth.js web/i18n.js web/ports.js web/insights.js | node --check
```

在 macOS 上运行以下命令，生成当前架构的应用包并验证临时签名。

```sh
./build.sh
open build/DiskKite.app
```

## 代码入口

| 位置 | 负责的功能 |
| --- | --- |
| [main.go](../main.go) · [web](../web) | 命令行、MyGo 窗口、界面和本地方法调用 |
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

在 macOS 上运行 [打包脚本](../packaging/release.sh)，可以在 `build/v1.28.0/` 生成三平台、两种架构的压缩包及 SHA-256 校验清单。此命令仅写入本地文件。

```sh
./packaging/release.sh v1.28.0
(cd build/v1.28.0 && shasum -a 256 -c SHA256SUMS.txt)
```

发布新版本时，同步更新 [应用版本](../packaging/Info.plist)、[发布说明](../packaging/notes.md)、[Homebrew Cask](../Casks/diskkite.rb) 和 [首页下载链接](../README.md#下载安装)。推送形如 `v1.28.0` 的标签会触发 [GitHub Actions 工作流](../.github/workflows/build.yml)。三平台测试和命令行检查通过后，工作流打包并创建 GitHub Release。带预发布后缀的版本会标记为预发布。

发布后请核对标签对应的提交、六个压缩包和 `SHA256SUMS.txt`，确认首页各平台链接指向同一版本。

## 原生 UI 预览

在 `feature/native-ui` 分支执行 `go run . --native` 打开 MyGo 原生界面。正常启动仍使用完整界面。macOS 可运行 `./packaging/preview.sh` 生成独立的 `build/DiskKite Preview.app`，双击默认进入原生界面。预览应用采用独立的 Bundle ID，与正式版共享 DiskKite 本机配置，版本号沿用基础版本。

原生界面支持空间体检、三级建议、分类明细、文本搜索、系统状态、端口查看、项目引用目录和临时外观选择。扫描在后台执行，取消或关闭窗口会使旧结果失效。明细只驻留在原生窗口内存中。项目引用目录会保存至本机，下次扫描生效。

清理、恢复和进程操作从「打开完整界面」进入，使用原有核对与确认流程。原生预览不会自动发起这些操作。两个窗口可独立刷新，清理后请重新体检。当前原生预览使用中文和二进制容量单位。
