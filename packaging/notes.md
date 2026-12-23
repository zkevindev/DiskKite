### 「AI 与 Agent」全面升级：本地 AI 模型 + 本地 Agent 空间治理

- **覆盖主流本地 AI Agent 与工作区宿主**：在原有 Ollama、Hugging Face Hub、LM Studio 基础上，新增 ModelScope、PyTorch Hub、Whisper、Hugging Face Xet、ComfyUI/Jan/GPT4All 模型目录，以及 **Codex**（`.tmp`/`cache`/`log`/`visualizations`/`codex-runtimes`/桌面端缓存）、**Claude Code & Claude Desktop**（`debug`/`shell-snapshots`/`file-history`/`todos`/`statsig`/桌面端缓存）、**Cursor Agent**（自动锁定最新版本，旧版运行时可核对移入回收站 + 编译缓存）、**OpenCode**（缓存/日志/历史快照）、**Worktree Desk / T3 Code / Orca**（`update-backups` 旧更新备份、更新器缓存）、**Gemini / Antigravity / Kiro / Trae / Cherry Studio / Chatbox / Aider / Cline / Roo Code** 的全面识别。
- **严格区分「可清缓存」与「只读保护数据」**：对话记录（`sessions` / `archived_sessions` / `projects` / `opencode.db`）、本地代码工作树（`worktrees`）、用户配置与扩展目录均以锁定只读方式透明展示体积，绝不误删；仅对可重建缓存、临时目录、旧版更新备份与旧版本运行时开放核对后移入系统回收站。
- **分类筛选与 CLI 表格支持**：在「深度分析 → AI 与 Agent」新增分类下拉筛选（全部 / 本地模型 / Agent 可清缓存 / Agent 只读数据），单次批量上限提升至 100 项，并移除与「IDE 与测试」的重复统计；新增 `--ai-models --pretty` 终端表格视图。

### 下载与运行

| 平台 | 文件 | 说明 |
| --- | --- | --- |
| macOS（Apple Silicon） | `DiskKite-1.24.0-macos-arm64.zip` | 解压后将 `DiskKite.app` 拖入「应用程序」，或通过 Homebrew Cask 安装 |
| macOS（Intel） | `DiskKite-1.24.0-macos-amd64.zip` | 解压后将 `DiskKite.app` 拖入「应用程序」 |
| Linux（x86_64 / ARM64） | `DiskKite-1.24.0-linux-*.tar.gz` | 只读图形界面与 CLI |
| Windows（x86_64 / ARM64） | `DiskKite-1.24.0-windows-*.zip` | 只读图形界面与 `DiskKite-cli.exe` |

校验文件：`SHA256SUMS.txt`
