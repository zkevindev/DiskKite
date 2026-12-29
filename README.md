<p align="center">
  <img src="docs/images/diskkite.png" width="96" height="96" alt="DiskKite">
</p>

<h1 align="center">DiskKite</h1>

<p align="center"><strong>看清磁盘空间去了哪里，安心决定保留什么。</strong></p>

<p align="center">
  macOS · Windows · Linux &nbsp;|&nbsp; 100% 本机处理 · 无需登录 · 无需 API 密钥
</p>

<p align="center">
  <a href="README.en.md">English</a> ·
  <a href="#下载安装">下载安装</a> ·
  <a href="#核心功能">核心功能</a> ·
  <a href="#界面预览">界面预览</a> ·
  <a href="#安全与清理去向">安全模型</a> ·
  <a href="#命令行">命令行</a> ·
  <a href="docs/guide.md">使用指南</a> ·
  <a href="https://github.com/zkevindev/DiskKite/releases">Releases</a>
</p>

**原生界面开发分支** · 从源码运行 `go run .`，直接打开 MyGo 原生窗口。macOS 用户可用 `./packaging/preview.sh` 构建独立预览应用。预览版与正式版共享本机配置和回收区，确认操作后会实际更改文件或进程。

![DiskKite 原生空间体检，示例数据](docs/images/native.jpg)

原生预览已提供空间体检、目录与大文件分析、项目清理、深度分析、回收区、系统状态和监听端口。[查看构建方式和迁移进度](docs/development.md#原生-ui-预览)。下方产品说明、截图与下载链接对应经典正式版 v1.28.0。

DiskKite 是一款面向日常用户与开发者的跨平台磁盘分析与安全清理工具。打开即通过**空间体检**一次看清本地 AI 模型与 Agent、容器镜像、开发缓存、旧项目产物、重复文件、本机占用端口以及 macOS APFS 隐形空间。

**扫描绝不会自动删除任何文件**——所有清理操作前均展示完整路径与判断依据，并按风险级别分级保护。

![DiskKite 空间体检总览](docs/images/checkup.png)

---

## 下载安装

前往 [GitHub Releases](https://github.com/zkevindev/DiskKite/releases/latest) 获取最新版，或直接下载 **v1.28.0**（独立运行，无需 Go / Xcode / Node.js）：

```sh
# macOS (Homebrew Cask)
brew tap zkevindev/diskkite https://github.com/zkevindev/DiskKite
brew install --cask zkevindev/diskkite/diskkite
```

| 平台 | Intel / AMD 64 位 | ARM 64 位 | 启动说明 |
| --- | --- | --- | --- |
| **macOS 15+** | [Intel Mac][mac-x64] | [Apple 芯片][mac-arm] | 将 `DiskKite.app` 拖入「应用程序」打开 |
| **Windows** | [x64][win-x64] | [ARM64][win-arm] | 运行 `DiskKite.exe`（需 WebView2）；命令行使用 `DiskKite-cli.exe` |
| **Linux** | [x86_64][linux-x64] | [aarch64][linux-arm] | 运行 `./DiskKite`（需 GTK 3 与 WebKitGTK 4.1 / 4.0） |

> macOS 版为临时签名（未经过 Apple 公证），Windows 版未做发布者签名，首次运行可能出现系统提示。可使用对应版本的 [SHA256SUMS.txt][checksums] 核对完整性；应用内更新也内置自动 SHA-256 校验。

---

## 核心功能

### 1. 空间体检、菜单栏与日常守护

- **三级清理建议**。在空间体检中按「推荐清理」「需人工确认」「建议保留」查看占用，进入深度分析查看文件占用状态、版本匹配、压缩包内容或项目引用等依据。保留项不可选，其余由你勾选确认。
- **一键空间体检与快捷方案**：并行汇总 12 类主要空间占用，内置「开发者周常回血」「大户专项排查」「日常轻量整理」方案并支持自定义方案；支持**一键聚合核对**批量移入系统回收站、累计释放**清理账单**以及脱敏 Markdown / JSON 报告导出。
- **多卷空间分析与按应用拆解**：侧栏随时切换内置磁盘与外接卷，支持「列表」「空间图」「文件类型环图」、可点击**路径面包屑**、会话级扫描缓存与一键「保护此目录」；macOS 支持按应用拆解本体、数据、容器与日志，并提供保留设置/聊天数据的安全卸载。
- **系统状态与安全维护**：实时只读查看 CPU 负载、内存压力、电池健康/循环次数与用户级 `LaunchAgents`；提供 Quick Look 缓存刷新与可复制的系统维护命令。
- **菜单栏常驻与定时预警（macOS）**：顶部菜单栏实时显示可用空间与外接卷并快速跳转核心视图（支持关闭主窗口驻留菜单栏）；可选开启 `LaunchAgent` 每日/每周静默快照，在低空间或异常暴涨时发送系统提醒。

### 2. 开发者与本地 AI 专项

在「深度分析 → 全部分析」中按四大分组按需切换，支持结果搜索、排序与表头一键全选：

- **AI 与 Agent**：扫描 Ollama（按引用计数区分共用、独占与孤立权重块）、Hugging Face Hub、LM Studio、ModelScope、PyTorch Hub、Whisper、MLX、vLLM、ComfyUI 与 Docker Model Runner；审计并清理 Codex、Claude Code/Desktop、Cursor Agent、OpenCode、Worktree Desk / T3 Code / Orca、Windsurf、Goose、Continue、Gemini、Antigravity、Kiro、Trae 与 MCP / `npx` 临时缓存——**对话历史、本地工作树与最新版本严格只读锁定**。
- **容器与镜像**：直连本机 Unix 套接字（macOS / Linux）或命名管道（Windows）检测 OrbStack、Docker Desktop、Colima、Rancher Desktop 与 Podman，回收闲置构建缓存、已停止容器与悬空镜像，自动保护运行中容器、被引用镜像与数据卷。
- **开发缓存与历史工具链**：
  - **安全清理**：按 7 / 30 / 90 天清理 Go、npm、pnpm、Bun、pip、uv、Cargo、Gradle（macOS 另含 Xcode 模块缓存、CocoaPods、Homebrew 下载包），移入可恢复的回收区。
  - **工具链**：清理 `nvm`/`fnm`/`Volta`、`pyenv`/`uv`/`Conda`、`rustup`、`rbenv`、Go SDK、`mise`/`asdf` 与 Homebrew 历史版本，自动保护当前激活版本。
- **项目产物、Git 工作树与 IDE / Xcode**：
  - **项目清理**：按 30 / 90 / 180 天筛选搁置项目的 `node_modules`、`.next`、`.nuxt`、`.turbo`、`.vite`、`dist`、`.venv`、`Pods`、`.build`、`.dart_tool`、`target`、`build`、`obj` 等（源码近期改动自动保护）。
  - **Git 工作树**：支持单仓库或整个代码工作区扫描，列出阻塞清理的忽略目录明细，清理失效登记或安全移除已推送的干净工作树（不使用 `--force`，不删分支）。
  - **IDE 与 Xcode**：识别 JetBrains 旧版缓存、Playwright / Puppeteer / Electron 测试浏览器、VS Code / Cursor / Windsurf 孤立工作区、Gradle Wrapper、Android AVD（只读）以及 macOS Xcode `DerivedData` / `Archives` / `DeviceSupport` / 模拟器缓存。

### 3. 端口管理与文件整理

- **端口管理**：按端口（如 `:8080`）、进程名、命令、工作目录、PID 或绑定地址查找本机 TCP 监听与 UDP 绑定，展示脱敏启动命令、可点击定位的项目目录、启动时间与实时运行时长，支持本机 Web 端口一键浏览器打开及二次核对后安全结束进程（系统服务与其他用户进程只读）。
- **重复文件 & CoW 无损去重**：按大小与 SHA-256 精确查重，支持空格键 Quick Look 预览；macOS APFS 与 Linux Btrfs / XFS 卷支持 Copy-on-Write **无损去重**（保留全部文件路径，仅共享底层数据块）。
- **大文件、安装包、压缩包与疑似残留**：多条件筛选陈年大文件、遗留 `.dmg`/`.pkg`/`.iso`/`.xip`（保护已挂载镜像）、同级已解压的 `.zip`/`.tar.gz`/`.7z` 冗余压缩包、虚拟机磁盘只读诊断（`.vmdk`/`.qcow2`/`.vhdx`/`.pvm`/`.utm`）及 30 天未修改的疑似卸载残留。
- **浏览器、通讯与 iCloud**：清理浏览器/通讯软件缓存与崩溃日志（保护聊天数据库），macOS 支持对 iCloud Drive 本地大副本仅释放本地块（保留云端）。
- **空间趋势与跨平台隐形空间**：支持**多快照时间轴对比**与目录/应用/项目增长基准；提供只读**隐形空间诊断**——macOS 覆盖 APFS 可清除空间、Time Machine 本地快照与 iOS 备份，Windows 覆盖 WSL2 / Docker `.vhdx` 虚拟盘膨胀与 `hiberfil.sys`，Linux 覆盖回收站、`/var/log/journal` 与 CoW 快照提示。

### 4. 效率与自定义

- 简体中文 / English 双语界面、浅色 / 深色 / 跟随系统主题、`GiB`（二进制）与 `GB`（访达十进制）单位切换
- 全局命令面板（`⌘K` / `Ctrl+K`）、设置快捷键（`⌘,` / `Ctrl+,`）、空格键 Quick Look 预览、永久保护路径白名单、完全离线开关

---

## 界面预览

<table>
  <tr>
    <td width="50%">
      <img src="docs/images/ai-models.png" alt="AI 模型与本地 Agent">
      <p align="center"><sub>AI 模型与本地 Agent（缓存可核对，会话与工作树只读锁定）</sub></p>
    </td>
    <td width="50%">
      <img src="docs/images/ports.png" alt="端口管理">
      <p align="center"><sub>端口管理（TCP/UDP 检索、运行时长与确认结束进程）</sub></p>
    </td>
  </tr>
  <tr>
    <td width="50%">
      <img src="docs/images/space-map.png" alt="空间图分析">
      <p align="center"><sub>空间分析（空间图、文件类型环图与外接卷切换）</sub></p>
    </td>
    <td width="50%">
      <img src="docs/images/health.png" alt="系统状态与安全维护">
      <p align="center"><sub>系统状态与安全系统维护（CPU / 内存 / 电池 / 启动项）</sub></p>
    </td>
  </tr>
</table>

<details>
<summary>展开查看更多界面截图（深度分析分组菜单、容器镜像、隐形空间、Git 工作树、偏好设置）</summary>
<br>
<table>
  <tr>
    <td width="50%">
      <img src="docs/images/insight-menu.png" alt="深度分析分组菜单">
      <p align="center"><sub>深度分析四组工具菜单</sub></p>
    </td>
    <td width="50%">
      <img src="docs/images/containers.png" alt="容器与镜像">
      <p align="center"><sub>容器构建缓存与悬空镜像</sub></p>
    </td>
  </tr>
  <tr>
    <td width="50%">
      <img src="docs/images/hidden-space.png" alt="macOS 隐形空间诊断">
      <p align="center"><sub>macOS APFS 隐形空间诊断</sub></p>
    </td>
    <td width="50%">
      <img src="docs/images/worktrees.png" alt="Git 工作树">
      <p align="center"><sub>Git 工作树扫描与保护明细</sub></p>
    </td>
  </tr>
</table>
<p align="center">
  <img src="docs/images/settings.png" width="76%" alt="偏好设置">
  <br><sub>偏好设置（双语、主题、菜单栏、永久保护路径与离线模式）</sub>
</p>
</details>

---

## 安全与清理去向

| 清理去向 | 适用入口 | 恢复方式与保护说明 |
| --- | --- | --- |
| **DiskKite 回收区** | 大文件、安全清理、重复文件 | 应用内按批次或单文件一键恢复原位，重启后仍可操作 |
| **系统回收站 / 废纸篓** | AI 与 Agent、IDE 与测试、工具链、浏览器与通讯、安装包、压缩包、项目清理、Xcode、疑似残留、macOS 空间分析与卸载应用 | 清空回收站前可在系统中恢复；受保护目录、会话历史与激活版本始终锁定 |
| **无损释放本地块** | APFS 无损去重（macOS）、iCloud 释放本地副本（macOS） | 不删除文件本身，保留全部路径或云端文件 |
| **直接执行**（不经回收站） | Git 工作树、容器镜像、macOS 工具缓存「直接删除」 | 无法从回收站恢复；Git 保留分支且不用 `--force`，容器自动保护运行中容器与数据卷 |

- **移入回收区或系统回收站后仍占磁盘空间**，确认无误后再清空回收站释放实际容量。
- 可在「设置 → 永久保护路径」中锁定重要目录，防止在各类清理视图中被误选。

---

## 命令行

全部命令行参数**完全只读**，默认输出 JSON，附加 `--pretty` 可输出终端对齐表格，适合脚本巡检与 CI 集成：

```sh
# 一键空间体检（终端表格）
DiskKite --checkup --pretty

# 查看本地 AI 模型与 Agent 占用 / 本机监听端口
DiskKite --ai-models --pretty
DiskKite --ports --pretty

# 可用空间低于 20 GiB 时返回退出码 2（适合定时脚本）
DiskKite --warn-below-gib 20 --pretty
```

> macOS 安装版可执行路径为 `/Applications/DiskKite.app/Contents/MacOS/DiskKite`，Windows 请使用 `DiskKite-cli.exe`。完整参数与输出字段见 [命令行参考](docs/cli.md)。

---

## 隐私与本地数据

- **100% 本机处理**：扫描、哈希比对、端口与容器套接字查询均在本机完成，不收集遥测，不上传任何文件路径、清单或内容。
- **极简可选网络**：仅用于检查 GitHub Releases 新版本（及手动确认后带 SHA-256 校验的安装包下载）；可在「设置 → 隐私与网络」关闭，实现零网络完全离线运行。
- **数据透明可控**：偏好配置、清理历史账单（`ledger.jsonl`）、容量快照与回收区清单均保存在 `~/.diskkite/` 与 `~/.diskkite-recovery/`，可在设置中随时打开或清除。

---

## 文档与开发

- [使用指南](docs/guide.md) — 各功能统计范围、识别依据、恢复方式与常见问题
- [命令行参考](docs/cli.md) — 完整只读 CLI 参数与 JSON 输出说明
- [从源码构建](docs/development.md) — Go / MyGo 开发环境、测试与发行打包
- [反馈与建议](https://github.com/zkevindev/DiskKite/issues) — 欢迎提交 Bug 报告或功能建议（公开截图前请注意遮挡隐私路径）

[mac-arm]: https://github.com/zkevindev/DiskKite/releases/download/v1.28.0/DiskKite-1.28.0-macos-arm64.zip
[mac-x64]: https://github.com/zkevindev/DiskKite/releases/download/v1.28.0/DiskKite-1.28.0-macos-amd64.zip
[win-arm]: https://github.com/zkevindev/DiskKite/releases/download/v1.28.0/DiskKite-1.28.0-windows-arm64.zip
[win-x64]: https://github.com/zkevindev/DiskKite/releases/download/v1.28.0/DiskKite-1.28.0-windows-amd64.zip
[linux-arm]: https://github.com/zkevindev/DiskKite/releases/download/v1.28.0/DiskKite-1.28.0-linux-arm64.tar.gz
[linux-x64]: https://github.com/zkevindev/DiskKite/releases/download/v1.28.0/DiskKite-1.28.0-linux-amd64.tar.gz
[checksums]: https://github.com/zkevindev/DiskKite/releases/download/v1.28.0/SHA256SUMS.txt
