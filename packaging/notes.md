请按操作系统和 CPU 选择下载包。Apple 芯片使用 `arm64`，Intel 和 AMD 的 64 位处理器使用 `amd64`。解压前可对照 `SHA256SUMS.txt` 核验文件。

- **macOS 15+** 支持应用占用分析、手动复核后移到废纸篓以及直接清理所选工具缓存。应用使用临时签名，未经 Apple 公证。
- **Linux** 提供只读空间分析和缓存统计。图形窗口需要 GTK 3 和 WebKitGTK 4.1 或 4.0。
- **Windows** 提供只读空间分析和缓存统计。`DiskKite.exe` 为图形界面，需要 WebView2。`DiskKite-cli.exe` 用于命令行。程序未做发布者签名。

三个平台均支持 `--scan` 和 `--analyze <目录>`。自选目录始终只读。
