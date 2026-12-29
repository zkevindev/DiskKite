### DiskKite v1.29.0 · 原生界面正式版

macOS、Windows 和 Linux 安装包现在默认使用 MyGo 原生界面。原有偏好设置、保护路径、快照和回收区继续保存在本机，无需手动迁移。扫描不会自动删除文件。

- **空间体检与清理方案**按推荐清理、需人工确认、建议保留分级展示。可预览候选文件，导出 Markdown 或 JSON 报告。
- **空间分析**支持目录、应用与磁盘卷，可切换空间图和文件类型。在 macOS 支持的位置，先核对候选清单，再勾选具体文件。自选目录及 Windows、Linux 的空间分析保持只读。
- **深度分析**集中展示重复文件、Git 工作树和空间趋势，其他专项可从「更多分析」打开。回收区支持按批次和存放时间筛选，恢复前可检查路径冲突。
- **监听端口**合并同一进程的多地址监听，展开可查看启动时间、运行时长和可用的工作目录。结束进程会关闭该进程的全部端口。
- **偏好设置**支持中英文、浅色与深色外观、单位和扫描阈值。按 ⌘K 或 Ctrl+K 可快速跳转。部分诊断和确认提示仍显示中文。

### 下载与运行

| 平台 | 文件 | 说明 |
| --- | --- | --- |
| macOS（Apple Silicon） | `DiskKite-1.29.0-macos-arm64.zip` | 解压后将 `DiskKite.app` 拖入「应用程序」，或通过 Homebrew Cask 安装 |
| macOS（Intel） | `DiskKite-1.29.0-macos-amd64.zip` | 解压后将 `DiskKite.app` 拖入「应用程序」 |
| Linux（x86_64 / ARM64） | `DiskKite-1.29.0-linux-*.tar.gz` | 图形界面与只读 CLI |
| Windows（x86_64 / ARM64） | `DiskKite-1.29.0-windows-*.zip` | 图形界面与只读 `DiskKite-cli.exe` |

请使用 `SHA256SUMS.txt` 核对下载包。macOS 15 及以上版本可用，应用采用临时签名，未经过 Apple 公证。Windows 安装包未做发布者签名。

[使用指南](https://github.com/zkevindev/DiskKite/blob/v1.29.0/docs/guide.md) · [English README](https://github.com/zkevindev/DiskKite/blob/main/README.en.md)
