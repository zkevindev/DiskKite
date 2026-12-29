### DiskKite v1.34.0 · macOS 应用版本与重复安装

- 在「深度分析 → 应用版本」识别 Preview、Beta、Nightly 等测试通道。
- 跨安装目录、桌面和下载目录对照应用标识、签名团队、版本和代码指纹。
- 识别隐藏应用、独立旧版备份与应用管理的回退包。
- 区分待更新、旧版和同版本同指纹的暂存包，交由应用管理。
- 按三级建议查看运行占用、最近使用、保留路径和容量。新增只读命令 `--app-versions --pretty`。
- 手动选择并核对后，仅将选中的程序包移至系统废纸篓，保留设置和共享数据。

### 下载与运行

| 平台 | 文件 | 说明 |
| --- | --- | --- |
| macOS（Apple Silicon） | `DiskKite-1.34.0-macos-arm64.zip` | 解压后将 `DiskKite.app` 拖入「应用程序」，或通过 Homebrew Cask 安装 |
| macOS（Intel） | `DiskKite-1.34.0-macos-amd64.zip` | 解压后将 `DiskKite.app` 拖入「应用程序」 |
| Linux（x86_64 / ARM64） | `DiskKite-1.34.0-linux-*.tar.gz` | 图形界面与只读 CLI |
| Windows（x86_64 / ARM64） | `DiskKite-1.34.0-windows-*.zip` | 图形界面与只读 `DiskKite-cli.exe` |

请使用 `SHA256SUMS.txt` 核对下载包。macOS 15 及以上版本可用，应用采用临时签名，未经过 Apple 公证。Windows 安装包未做发布者签名。

[使用指南](https://github.com/zkevindev/DiskKite/blob/v1.34.0/docs/guide.md) · [English README](https://github.com/zkevindev/DiskKite/blob/main/README.en.md)
