### 开发者与本地 AI 空间整理套件

- **现代开发工具缓存**：「安全清理」新增 `pnpm`、`Bun`、`Python uv`、`Rust Cargo` 以及 macOS 的 `CocoaPods` 缓存，沿用 7/30/90 天未修改筛选与回收区可逆恢复。
- **本地 AI 模型清理**：「深度分析 → AI 模型」识别 Ollama（自动区分共用与独占权重块，并发现未引用孤立块）、Hugging Face Hub 与 LM Studio 本地模型，核对后移到系统回收站。
- **Xcode 开发占用（macOS）**：「深度分析 → Xcode」按未修改天数列出 `DerivedData`、`Archives`、`DeviceSupport` 和 `CoreSimulator` 缓存，确认后移到废纸篓。
- **容器与镜像清理**：「深度分析 → 容器镜像」通过本机套接字连接 OrbStack、Docker Desktop、Colima、Rancher Desktop 或 Podman，查看闲置构建缓存、已停止容器和未使用镜像，自动保护运行中容器、被引用镜像与数据卷。
- **Git 工作树批量扫描与诊断**：支持直接选择整个代码工作区自动汇总所有含附加工作树的仓库；展示被忽略/未跟踪的大目录明细；支持单独核对清理目录已缺失的失效工作树登记。
- **macOS 隐形空间诊断**：「深度分析 → 空间趋势 → 隐形空间诊断」只读展示 APFS 可清除空间（Purgeable）、Time Machine 本地快照、iOS/iPadOS 本地备份以及废纸篓和回收区占用。
- 新增只读命令行参数：`--ai-models`、`--xcode`、`--containers`、`--hidden-space`。

### 下载与运行

请按操作系统和 CPU 选择下载包。Apple 芯片使用 `arm64`，Intel 和 AMD 的 64 位处理器使用 `amd64`。解压前可对照 `SHA256SUMS.txt` 核验文件。

- **macOS 15+** 支持应用占用分析、手动复核后移到废纸篓以及直接清理所选工具缓存。应用使用临时签名，未经 Apple 公证。
- **Linux** 支持目录分析、应用分析、安全清理和恢复。图形窗口需要 GTK 3 和 WebKitGTK 4.1 或 4.0。
- **Windows** 支持目录分析、应用分析、安全清理和恢复。`DiskKite.exe` 为图形界面，需要 WebView2。`DiskKite-cli.exe` 用于命令行。程序未做发布者签名。

三个平台均支持 `--scan` 和 `--analyze <目录>`。命令行和「空间分析」中的自选目录保持只读。
