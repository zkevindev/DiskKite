### IDE 与测试浏览器缓存、现代项目产物、永久保护白名单、双语与 Homebrew Cask

- **IDE 与测试工具缓存**（「深度分析 → IDE 与测试」& `--ide-caches`）：自动扫描 JetBrains 旧版本缓存、Playwright / Puppeteer / Electron 测试浏览器缓存、VS Code / Cursor / Windsurf 缓存与原项目已删除的孤立 `workspaceStorage`、Gradle Wrapper 历史发行版及 Android 缓存/AVD 镜像占用，并已接入「空间体检」总览。
- **项目清理扩展现代框架产物**：新增支持 `.next`、`.nuxt`、`.turbo`、`.vite`、`dist`、`venv`、`.pytest_cache`、`.ruff_cache`、`.mypy_cache`、CocoaPods `Pods`、SwiftPM `.build`、Flutter `.dart_tool`/`build` 与 .NET `obj`。
- **永久保护路径白名单**：在「设置 → 永久保护路径」中锁定重要目录，在项目清理、AI 模型、IDE 缓存、Xcode 与疑似残留中自动防误选。
- **报告导出与快捷键**：在「空间体检」支持一键导出脱敏 Markdown / JSON 摘要报告；新增全局命令面板（`⌘K` / `Ctrl+K`）与 `⌘,`（设置）、`⌘R`（重新扫描）、`Esc`（停止扫描）。
- **中英文双语与 Homebrew Cask**：在「设置 → 界面语言」支持简体中文 / English 实时切换，新增英文说明文档 `README.en.md` 与 macOS `Casks/diskkite.rb` Homebrew Cask 安装支持，并全面翻新文档截图。

### 下载与运行

请按操作系统和 CPU 选择下载包。Apple 芯片使用 `arm64`，Intel 和 AMD 的 64 位处理器使用 `amd64`。解压前可对照 `SHA256SUMS.txt` 核验文件。

- **macOS 15+** 支持应用占用分析、手动复核后移到废纸篓以及直接清理所选工具缓存。应用使用临时签名，未经 Apple 公证。
- **Linux** 支持目录分析、应用分析、安全清理和恢复。图形窗口需要 GTK 3 和 WebKitGTK 4.1 或 4.0。
- **Windows** 支持目录分析、应用分析、安全清理和恢复。`DiskKite.exe` 为图形界面，需要 WebView2。`DiskKite-cli.exe` 用于命令行。程序未做发布者签名。

三个平台均支持 `--scan` 和 `--analyze <目录>`。命令行和「空间分析」中的自选目录保持只读。
