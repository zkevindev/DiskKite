### DiskKite v1.26.0 主要更新

- **端口管理上下文识别与快捷操作**：在 macOS 与 Linux 上新增进程工作目录（点击直达访达/文件管理器）和精简启动命令（自动对 `token`、`password`、`api-key` 与 URL 凭据脱敏）；支持按命令和项目目录搜索；为本机回环/通配 Web TCP 端口提供一键浏览器打开；确认结束进程弹窗与 `--ports --pretty` 同步展示上下文。
- **快捷方案一键聚合核对**：在「空间体检」选中任意内置或自定义清理方案后，可一键并行扫描该方案下全部可移入系统回收站的模块，按模块分组勾选、经一次原生确认弹窗统一安全清理，并写入清理历史账单；回收区与容器引擎等不同去向模块提供独立快捷入口。
- **架构与文档整理**：新增统一的后端清理方案模块注册表，抽离独立的前端方案模块与通用深度分析列表控制器（同步补齐 IDE / Xcode / 工具链 / 安装包等视图的按大小、时间、名称排序）；全面精简并更新双语 README、使用指南与命令行参考。

### 下载与运行

| 平台 | 文件 | 说明 |
| --- | --- | --- |
| macOS（Apple Silicon） | `DiskKite-1.26.0-macos-arm64.zip` | 解压后将 `DiskKite.app` 拖入「应用程序」，或通过 Homebrew Cask 安装 |
| macOS（Intel） | `DiskKite-1.26.0-macos-amd64.zip` | 解压后将 `DiskKite.app` 拖入「应用程序」 |
| Linux（x86_64 / ARM64） | `DiskKite-1.26.0-linux-*.tar.gz` | 图形界面与只读 CLI |
| Windows（x86_64 / ARM64） | `DiskKite-1.26.0-windows-*.zip` | 图形界面与只读 `DiskKite-cli.exe` |

校验文件：`SHA256SUMS.txt`
