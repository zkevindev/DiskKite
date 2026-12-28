<p align="center">
  <img src="docs/images/diskkite.png" width="96" height="96" alt="DiskKite 应用图标">
</p>

<h1 align="center">DiskKite</h1>

<p align="center"><strong>看清磁盘空间去了哪里，决定哪些文件值得保留。</strong></p>
<p align="center">macOS · Windows · Linux　|　本机分析 · 无需登录 · 无需 API 密钥</p>
<p align="center">
  <a href="README.en.md">English</a>　·　
  <a href="#下载安装">下载安装</a>　·　
  <a href="#快速上手">快速上手</a>　·　
  <a href="#核心功能一览">核心功能</a>　·　
  <a href="#清理后文件去了哪里">清理去向</a>　·　
  <a href="docs/guide.md">使用指南</a>　·　
  <a href="docs/cli.md">命令行</a>　·　
  <a href="https://github.com/zkevindev/DiskKite/releases">版本记录</a>
</p>

磁盘空间突然告急，却不知道被什么吃掉了？本地拉过的 Ollama / Hugging Face 大模型、OrbStack / Docker 悬空镜像、遗忘的 Git 工作树、旧项目 `node_modules`、微信历史日志、重复下载的视频，或是删完文件仍不释放的 macOS APFS 隐形空间——DiskKite 帮你一次看清。

DiskKite 是一款面向日常用户与开发者的跨平台桌面磁盘空间分析与安全清理工具。打开即通过**一键空间体检**汇总主要可释放来源，也能按目录、应用或外接卷逐层排查，所有清理前都会展示完整路径与判断依据。**扫描绝不会自动删除任何文件。**

![DiskKite 空间体检总览，左侧支持分组导航与多卷切换，右侧并行汇总 AI 模型、容器镜像、Xcode、开发缓存、疑似残留与 APFS 隐形空间](docs/images/checkup.png)

*macOS 界面（示例数据）。点击任意体检卡片即可直达对应核对页，左侧磁盘卡片支持在内置磁盘与外接卷之间切换。*

## 下载安装

从 [GitHub Releases 下载最新版](https://github.com/zkevindev/DiskKite/releases/latest)，或直接下载 **v1.25.1**。安装发行包无需 Go、Xcode 或 Node.js。

macOS 也支持通过 Homebrew Cask 安装与升级：

```sh
brew tap zkevindev/diskkite https://github.com/zkevindev/DiskKite
brew install --cask zkevindev/diskkite/diskkite
```

| 系统 | Intel / AMD 64 位 | ARM 64 位 | 解压后如何启动 |
| --- | --- | --- | --- |
| macOS 15 及以上 | [Intel Mac][mac-x64] | [Apple 芯片][mac-arm] | 将 `DiskKite.app` 拖入「应用程序」，双击打开 |
| Windows | [x64][win-x64] | [ARM64][win-arm] | 双击 `DiskKite.exe`（图形界面需要 WebView2）；命令行使用 `DiskKite-cli.exe` |
| Linux | [x86_64][linux-x64] | [aarch64][linux-arm] | 运行 `./DiskKite`（图形界面需要 GTK 3 和 WebKitGTK 4.1 或 4.0） |

- macOS 版采用临时签名，未经 Apple 公证；Windows 版未做发布者签名，系统可能提示无法验证开发者。可用同一版本的 [SHA-256 校验清单][checksums] 核对下载文件。
- **旧版升级提示**：从 v1.12.0 起不再读取更早版本的回收区清单。若需恢复旧版回收区内的文件，请先用原版本恢复，新版不会迁移或删除旧文件。

## 快速上手

从你想解决的问题开始。只想了解占用时，随时可以停在只读查看这一步。

### 总览与空间定位

| 想解决的问题 | 打开哪里 | 可以做什么 |
| --- | --- | --- |
| 快速看清全盘最值得先清理哪里？ | 空间体检 | 一键并行汇总开发缓存、容器镜像、AI 模型、工具链、浏览器/通讯缓存、安装包、Xcode、残留与隐形空间，展示累计释放账单 |
| 开发服务提示端口被占用？ | 端口管理 | 输入 `:8080` 查找监听进程，核对启动时间、运行时长和关联端口后，可手动结束进程 |
| 查看实时 CPU、内存、电池与用户启动项？ | 系统状态 | 只读监控 CPU 负载、内存压力、电池健康/循环与用户级 LaunchAgents；提供安全系统维护与可复制维护命令 |
| 哪个目录或外接硬盘占用最多？ | 空间分析 / 侧栏磁盘卷切换 | 支持切换内置盘与外接卷，用「空间图」和「文件类型」逐层定位大占用目录 |
| 微信、浏览器等应用本身和数据各占多少？ | 空间分析 → 按应用 | 搜索应用，查看程序、数据、共享容器与日志占用，区分聊天数据与旧日志 |
| 删了文件为什么可用空间没涨？ | 深度分析 → 空间趋势 → 隐形空间诊断 | 在 macOS 上只读排查 APFS 可清除空间、Time Machine 本地快照、iOS 备份与废纸篓 |
| 最近哪些目录、应用或项目变大了？ | 深度分析 → 空间趋势 | 记录本地基准或容量快照，按增长/减少筛选并对比清理前后变化 |

### 开发者与本地 AI 专项

打开「深度分析 → 全部分析」可在四组工具间切换。顶部只保留同组标签，再次点击当前标签会保留筛选和勾选结果。[查看分组与快捷操作](docs/guide.md#切换深度分析工具)

![深度分析的全部分析菜单，展示四组工具和当前选中的 AI 与 Agent](docs/images/insight-menu.png)

| 想解决的问题 | 打开哪里 | 可以做什么 |
| --- | --- | --- |
| 本地大模型与 AI Agent 占了多少空间？ | 深度分析 → AI 与 Agent | 识别 Ollama / Hugging Face / LM Studio / ModelScope 本地模型，以及 Codex / Claude Code / Cursor Agent / OpenCode / Worktree Desk / T3 Code / Orca / Gemini 等本地 Agent 缓存与只读会话/工作树数据 |
| Docker / OrbStack 镜像和构建层占了多少？ | 深度分析 → 容器镜像 | 连接本机容器引擎套接字，清理闲置构建层、已停止容器与未使用镜像，保护运行中容器与数据卷 |
| JetBrains、Playwright 或编辑器旧缓存？ | 深度分析 → IDE 与测试 | 识别 JetBrains 旧版缓存、Playwright/Puppeteer、VS Code/Cursor/Windsurf 孤立工作区、Gradle Wrapper 与 Android |
| 历史 Node / Python / Rust / Go 版本占了多少？ | 深度分析 → 工具链 | 扫描 nvm/fnm/Volta、pyenv/uv/Conda、rustup、rbenv、Go SDK、mise/asdf 与 Homebrew 旧版本，自动保护当前激活版本 |
| 浏览器、微信/Slack、日志或 iCloud 本地大文件？ | 深度分析 → 浏览器与通讯 | 分类清理浏览器与通讯软件缓存、崩溃日志，并支持 macOS iCloud 本地大副本仅释放本地块（保留云端） |
| 下载目录里有哪些用完忘删的 .dmg / .pkg？ | 深度分析 → 安装包 | 扫描下载、桌面与文稿中的遗留安装包，自动保护已挂载镜像，支持空格键 Quick Look 预览 |
| 哪些压缩包早已解压，或虚拟机镜像占了多大？ | 深度分析 → 压缩包与镜像 | 识别同级已有解压目录的 `.zip`/`.tar.gz`/`.7z` 冗余压缩包，并只读诊断 `.vmdk`/`.qcow2`/`.vhdx`/`.pvm`/`.utm` 虚拟磁盘 |
| Xcode 衍生数据、归档和设备符号占了多少？ | 深度分析 → Xcode（macOS） | 按全部 / 30 / 90 天筛选 DerivedData、Archives、DeviceSupport 和模拟器缓存，移到废纸篓 |
| 哪些 Git 工作树还占着空间？ | 深度分析 → Git 工作树 | 支持单仓库或整个代码工作区扫描，展示忽略目录明细，移除干净工作树或失效登记 |
| 旧项目的依赖和构建产物占了多少？ | 深度分析 → 项目清理 | 筛选 `node_modules`、`.next`、`.turbo`、`.venv`/`venv`、`Pods`、`.build`、`target`、`build` 等现代产物 |
| 各类包管理器和构建缓存能清多少？ | 安全清理 | 按 7 / 30 / 90 天筛选 Go、npm、pnpm、Bun、pip、uv、Cargo、Gradle、CocoaPods、Homebrew 等缓存 |

### 日常文件清理与恢复

| 想解决的问题 | 打开哪里 | 可以做什么 |
| --- | --- | --- |
| 怎样卸载应用并保留设置？ | 空间分析 → 按应用 → 卸载应用 | 在 macOS 上勾选应用本体，按需另选缓存、日志或偏好设置，保留聊天与应用支持数据 |
| 卸载应用后还留下了什么？ | 深度分析 → 疑似残留 | 列出 30 天未修改且未匹配安装记录的缓存/日志目录，核实后可移到系统回收站 |
| 下载目录里有哪些陈年大文件？ | 大文件 | 组合筛选类型、大小和修改时间，手动核对后移入 DiskKite 回收区 |
| 哪些文件内容完全重复？ | 深度分析 → 重复文件 | 按大小与 SHA-256 精确查重；macOS APFS 卷支持「APFS 无损去重」（保留全部路径，仅共享底层数据块），支持 Quick Look 预览 |
| 刚才移走的文件怎么找回？ | 回收区 → 查看最近一批 | 查看回收区占用明细，按批次整批恢复或挑选单个文件恢复原位 |

## 核心功能一览

### 查找占用端口的进程

启动开发服务器时遇到 `EADDRINUSE`，打开 **端口管理**，输入 `:8080` 找到占用者。通过进程名、PID、绑定地址、已运行时长和启动时间，判断它是否是之前留下的服务。

点击「结束进程…」可核对可执行文件路径和该进程的所有可见端口。确认会影响整个进程，请先保存工作。macOS 和 Linux 发送退出请求，Windows 强制结束。系统服务、其他用户及无法核实身份的进程只读。[查看使用说明](docs/guide.md#端口管理)

![端口管理示例，展示 TCP 监听、UDP 绑定、已运行时长和启动时间](docs/images/ports.png)

### 整理本地 AI 模型与本地 Agent

打开「深度分析 → AI 与 Agent」，自动扫描本地模型目录（Ollama、Hugging Face Hub、LM Studio、ModelScope、PyTorch Hub、Whisper 等）以及主流本地 AI Agent 与工作区宿主（Codex、Claude Code / Claude Desktop、Cursor Agent、OpenCode、Worktree Desk / T3 Code / Orca、Gemini、Antigravity、Kiro、Trae、Cherry Studio、Chatbox、Aider、Cline / Roo Code）。

- **模型权重**：对于 Ollama，按引用计数区分共用与独占权重块及未引用孤立块，移走单个标签不会破坏其他标签。
- **本地 Agent 安全分层**：临时目录、日志、编译缓存、历史更新备份（如 `update-backups`）与旧版 Agent 运行时可核对移入系统回收站；而对话历史（`sessions`/`projects`/`opencode.db`）、本地工作树（`worktrees`）、扩展和最新版本均保持只读锁定展示，方便看清占用而不误删。

![本地 AI 模型与 Agent 界面示例，展示分类筛选、Ollama 模型、Cursor 与 Codex 缓存和受保护的会话历史](docs/images/ai-models.png)

确认后移入系统回收站（清空前可恢复）。[查看详情](docs/guide.md#本地-ai-模型xcode-与容器镜像)

### 清理容器镜像、停止容器与构建缓存

打开「深度分析 → 容器镜像」，DiskKite 直接通过本机 Unix 套接字检测运行中的 OrbStack、Docker Desktop、Colima、Rancher Desktop 或 Podman，无需读取远端上下文或 shell 环境变量。

![容器与镜像界面示例，闲置构建缓存与悬空镜像可勾选清理，运行中容器与被引用镜像自动锁定保护](docs/images/containers.png)

运行中的容器、被容器引用的镜像以及所有数据卷均受保护；确认后会再次核对实时状态再由本机引擎安全回收（不经过回收站）。[查看详情](docs/guide.md#本地-ai-模型xcode-与容器镜像)

### 排查 macOS 隐形空间（删完文件为什么空间没涨？）

打开「深度分析 → 空间趋势」，将右上角范围切换为「隐形空间诊断」。一屏汇总 **APFS 可清除空间（Purgeable）**、**系统废纸篓**、**DiskKite 回收区**、**Time Machine 本地快照**（附一键复制的 `tmutil` 命令）以及 **iOS / iPadOS 设备本地备份**。

![macOS 隐形空间诊断示例，展示 APFS 可清除空间、废纸篓、回收区、Time Machine 本地快照与 iPhone 本地备份](docs/images/hidden-space.png)

此视图完全只读，不修改系统快照或设备备份。[查看详情](docs/guide.md#空间趋势)

### 整理本地 Git 工作树（单仓库 & 代码工作区）

打开「深度分析 → Git 工作树」，可以选择单个已克隆的仓库根目录，也可以直接选择包含多个仓库的**代码工作区**（自动汇总所有含附加工作树的仓库）。完全本地运行，无需登录 GitHub。当工作树因包含被忽略或未跟踪文件而受保护时，会同时列出占用最大的前几项明细（如 `node_modules`）；对目录已缺失的失效登记也可单独核对清理。

![Git 工作树示例，主工作树、已锁定、有改动、有忽略文件或未确认推送的工作树受到保护](docs/images/worktrees.png)

**Git 会直接移除工作目录，不经过回收站。** 请先关闭开发工具，核对路径、分支和提交。DiskKite 不使用 `--force`，不会删除分支或修改远端仓库。[查看保护规则与限制](docs/guide.md#git-工作树)

### 清理开发工具缓存与搁置项目产物

- **安全清理**：按 7 / 30 / 90 天未修改筛选开发工具缓存。三平台支持 **Go、npm、pnpm、Bun、Python（pip / uv）、Rust Cargo、Gradle**；macOS 另支持 **Xcode 模块缓存、CocoaPods 与 Homebrew 下载包**。移入 DiskKite 回收区后随时可恢复。[查看识别规则](docs/guide.md#安全清理与恢复)

![安全清理示例，按 7 天未修改筛选后按工具展示已识别和可移入占用](docs/images/developer-caches.png)

- **项目清理**（「深度分析 → 项目清理」）：按 30 / 90 / 180 天筛选搁置项目的 `node_modules`、`.next`、`.nuxt`、`.turbo`、`.vite`、`dist`、`.venv`/`venv`、`.pytest_cache`、`.ruff_cache`、CocoaPods `Pods`、SwiftPM `.build`、Flutter `.dart_tool`/`build`、Cargo/Maven `target`、Gradle/CMake `build` 与 .NET `obj`。只要源码近期修改过，哪怕依赖很久没变也会自动受保护。确认后整目录移入系统回收站。[查看判断依据](docs/guide.md#项目清理)

![项目清理示例，展示 Node.js、Next.js、Cargo、Python 等项目产物筛选](docs/images/projects.png)

- **IDE 与测试工具缓存**（「深度分析 → IDE 与测试」）：识别 JetBrains 升级后残留的旧版本缓存、Playwright / Puppeteer / Electron 测试浏览器、VS Code / Cursor / Windsurf 缓存与原项目已删除的孤立工作区、Gradle Wrapper 历史包及 Android AVD 镜像占用（AVD 保持只读）。

![IDE 与测试工具缓存示例，展示 JetBrains 旧版缓存、Playwright 浏览器、孤立工作区与只读 Android 模拟器镜像](docs/images/ide-caches.png)

### 空间图、文件类型与应用存储分析

在「空间分析」中可按目录、外接卷或应用逐层查看占用，随时切换「列表」「空间图」和「文件类型」环形图。在 macOS 上，系统只对符合规则的旧日志、浏览器缓存与安装包给出可清理标记，绝不会仅因体积大就建议删除聊天记录或数据库。

![空间图示例，左侧色块按空间占比排列，右侧显示目录与文件的占用排行](docs/images/space-map.png)

![DiskKite 在 macOS 上按应用展示微信的程序、数据、共享容器和日志占用](docs/images/app-storage.png)

- **图表核对与安全卸载（macOS）**：可直接在[文件类型环图](docs/images/file-types.png)中勾选旧日志核对移入废纸篓；卸载第三方应用时（[示例图](docs/images/uninstall.png)）可自由决定是否保留偏好设置，应用支持目录和聊天容器始终保留。[查看空间图与卸载说明](docs/guide.md#空间图与文件类型)

### 大文件、重复文件、空间趋势与回收区

- **大文件与精确查重**：按大小、类型、修改时间与自定义排除规则筛选[个人目录大文件](docs/images/large-files.png)，或用 SHA-256 核对[重复文件](docs/images/duplicate-review.png)并自主决定保留哪一份路径。
- **空间趋势**：手动记录目录、应用或项目产物基准，几天后一键对比[占用增减变化](docs/images/growth.png)。
- **回收区与整批恢复**：随时查看[回收区占用明细](docs/images/recovery-details.png)或[按批次恢复原位](docs/images/recovery-batch.png)，遇到原路径同名冲突会自动提示并保留两份文件。

### 偏好设置、永久保护白名单、快捷键与双语

点击侧栏右下角齿轮图标（或按 `⌘,` / `Ctrl+,`）打开「设置」，支持：
- **中英文双语切换**（简体中文 / English）、**浅色 / 深色 / 跟随系统主题**、**二进制（`GiB`）或访达十进制（`GB`）单位**、启动默认页与默认筛选天数；
- **永久保护路径白名单**：将重要目录加锁，在项目清理、AI 模型、IDE 缓存、Xcode 与疑似残留中自动禁止勾选；
- **完全离线开关与 macOS 权限状态**：可关闭启动更新检查实现零网络运行，查看完全磁盘访问权限状态并管理本地数据；
- **全局命令面板（`⌘K` / `Ctrl+K`）与报告导出**：随时搜索直达任意页面或外接卷，在「空间体检」一键导出脱敏 Markdown / JSON 报告。

![DiskKite 设置页面示例，包含语言、主题外观、空间单位、默认阈值、永久保护路径与离线隐私开关](docs/images/settings.png)

## 清理后，文件去了哪里？

| 操作入口 | 文件去向 | 如何恢复 |
| --- | --- | --- |
| 大文件、安全清理、重复文件 | DiskKite 回收区 | 在「回收区」恢复原位，重启后仍可操作 |
| 深度分析 → AI 与 Agent、IDE 与测试、Xcode、疑似残留 | 系统回收站或废纸篓 | 清倒前可在系统回收站恢复；Ollama 共用权重块、本地 Agent 会话历史/工作树、永久保护路径与 Android AVD 始终锁定 |
| 深度分析 → 项目清理 | 系统回收站或废纸篓中的完整目录 | 在系统中恢复到对应项目下 |
| 回收区 → 移到系统回收站 | 系统回收站或废纸篓 | 通过系统管理，DiskKite 不再提供恢复 |
| macOS 按应用 → 卸载应用 | 系统废纸篓中的独立项目 | 清倒前可在访达中按原路径移回 |
| macOS 空间分析 → 删除所选 | 系统废纸篓中的独立批次目录 | 清倒前可在访达中按原路径手动移回 |
| 深度分析 → Git 工作树 | **Git 直接移除本地工作树** | 保留分支，可从仍存在的提交重新检出，不能从回收站恢复 |
| 深度分析 → 容器镜像 | **本机容器引擎直接移除** | 无法从回收站恢复；运行中容器、被引用镜像和数据卷自动受保护 |
| macOS 工具缓存 → 直接删除所选 | **直接删除，跳过两处回收区** | 无法撤销，相关工具可能需要重新构建或下载 |

**移入回收区或系统回收站后，文件仍占磁盘空间。** 确认不再需要后再通过系统清空回收站。共享磁盘块、APFS 本地快照和其他程序的写入也会影响实际释放量。

Windows 和 Linux 的「空间分析」以及三平台的自选目录、外接卷分析和全部命令行参数均保持只读。macOS 仅在内置位置或应用分析中提供符合规则的清理选项；三个系统的「大文件」和「重复文件」只允许手动移入[指定个人目录](docs/guide.md#大文件与排除规则)中的普通文件。

## 隐私、网络与本地数据

- **完全本机分析**：扫描、哈希比对、容器套接字查询和清理判断全部在本机完成，不上传任何路径、文件内容、清单或使用统计，也不调用云端模型。
- **唯一的网络访问**：应用默认会在启动时向 GitHub Releases API 查询最新版本号以提示更新；可在「设置 → 隐私与网络」中随时关闭，实现完全离线零网络运行。不会在后台自动下载或安装程序。
- **本地数据透明**：偏好设置（`settings.json`）、磁盘容量历史（最多 90 条）、空间趋势基准、排除规则和回收区恢复清单均保存在个人目录的 `.diskkite/` 与 `.diskkite-recovery/` 下，可在「设置」中随时查看或清除。[查看本地文件位置](docs/guide.md#本地数据)
- **云同步提醒**：读取云盘占位文件时，系统同步服务可能触发下载；移动同步目录中的文件也可能同步到其他设备。

## 文档与反馈

- [使用指南](docs/guide.md) · 各平台的统计范围、清理依据、恢复方式和常见问题
- [命令行参考](docs/cli.md) · 使用 `--checkup`、`--ai-models`、`--containers`、`--worktrees`、`--hidden-space` 等只读命令生成 JSON 报告
- [从源码构建](docs/development.md) · Go、MyGo、测试与发行打包
- [反馈问题或建议](https://github.com/zkevindev/DiskKite/issues) · 请附系统、处理器架构、应用版本和复现步骤。公开截图前请遮住用户名、路径和私人文件名。

[mac-arm]: https://github.com/zkevindev/DiskKite/releases/download/v1.25.1/DiskKite-1.25.1-macos-arm64.zip
[mac-x64]: https://github.com/zkevindev/DiskKite/releases/download/v1.25.1/DiskKite-1.25.1-macos-amd64.zip
[win-arm]: https://github.com/zkevindev/DiskKite/releases/download/v1.25.1/DiskKite-1.25.1-windows-arm64.zip
[win-x64]: https://github.com/zkevindev/DiskKite/releases/download/v1.25.1/DiskKite-1.25.1-windows-amd64.zip
[linux-arm]: https://github.com/zkevindev/DiskKite/releases/download/v1.25.1/DiskKite-1.25.1-linux-arm64.tar.gz
[linux-x64]: https://github.com/zkevindev/DiskKite/releases/download/v1.25.1/DiskKite-1.25.1-linux-amd64.tar.gz
[checksums]: https://github.com/zkevindev/DiskKite/releases/download/v1.25.1/SHA256SUMS.txt
