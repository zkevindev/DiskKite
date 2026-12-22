### 工具链版本、浏览器/通讯/iCloud 缓存、遗留安装包与 AI 编程代理缓存

- **历史工具链版本清理**：在「深度分析 → 工具链」或 `--toolchains` 识别 `nvm`、`fnm`、`Volta`、`pyenv`、`uv`、`Conda`、`rustup`、`rbenv`、Go SDK、`mise`/`asdf` 与 Homebrew 旧版本 Cellar；自动保护当前激活或默认版本，核对后将历史版本移到系统回收站。
- **浏览器、通讯软件、日志与 iCloud 本地副本**：在「深度分析 → 浏览器与通讯」或 `--app-caches` 识别主流浏览器缓存、微信/企业微信/Slack/Discord/Telegram/钉钉/QQ 缓存（严格保护聊天数据库与书签密码）、系统日志/崩溃报告，以及 macOS iCloud Drive 长期未动的本地大文件（支持通过 `brctl evict` 仅释放本地副本、完整保留云端文件）。
- **遗留安装包清理**：在「深度分析 → 安装包」或 `--installers` 扫描下载、桌面与文稿目录中残留的 `.dmg` / `.pkg` / `.iso` / `.xip` 等安装包，自动保护已挂载的磁盘镜像。
- **AI 编程代理缓存**：在「深度分析 → IDE 与代理」新增 Claude Code、Codex、Aider 临时缓存与日志清理，并对对话/任务历史目录做只读保护展示。

### macOS APFS 无损去重与 Quick Look 快速预览

- **APFS 无损去重（Copy-on-Write）**：在「深度分析 → 重复文件」中，macOS APFS 卷现支持「APFS 无损去重」，对校验通过的相同文件使用 `clonefile` 共享底层数据块——保留全部文件路径与内容不变，即刻释放重复磁盘占用。
- **Quick Look 空格预览**：在 macOS 大文件、重复文件、遗留安装包与 iCloud 本地副本列表中，支持悬停按空格键或点击预览图标直接唤起系统 Quick Look。

### 系统状态、安全维护、后台守护与清理账单

- **实时系统状态与安全维护**：侧边栏新增「系统状态」页与 `--status`，只读展示 CPU 负载、内存占用与压力、磁盘可用空间、电池健康度/循环次数与用户级 `LaunchAgents`；提供用户级 Quick Look 缓存刷新与可复制核对的系统维护命令（零后台提权）。
- **后台定时快照与低空间预警（macOS）**：在设置页支持一键管理用户级 LaunchAgent，按天或按周静默记录空间快照，当可用空间低于阈值或单周期暴涨超限时发送系统原生提醒。
- **清理历史账单**：本机 `~/.diskkite/ledger.jsonl` 记录每次经确认执行的清理批次，在「空间体检」展示累计已安全释放总量，支持弹窗回溯或清空（新增 `--ledger`）。
- **全量双语与终端友好 CLI**：补全中英文切换下的后端状态与卡片翻译；新增 `--pretty` 终端表格摘要输出与 `--warn-below-gib <N>` 磁盘低空间退出码检测。

### 下载与运行

| 平台 | 文件 | 说明 |
| --- | --- | --- |
| macOS（Apple Silicon） | `DiskKite-1.22.0-macos-arm64.zip` | 解压后将 `DiskKite.app` 拖入「应用程序」，或通过 Homebrew Cask 安装 |
| macOS（Intel） | `DiskKite-1.22.0-macos-amd64.zip` | 解压后将 `DiskKite.app` 拖入「应用程序」 |
| Linux（x86_64 / ARM64） | `DiskKite-1.22.0-linux-*.tar.gz` | 只读图形界面与 CLI |
| Windows（x86_64 / ARM64） | `DiskKite-1.22.0-windows-*.zip` | 只读图形界面与 `DiskKite-cli.exe` |

校验文件：`SHA256SUMS.txt`
