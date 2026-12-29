### DiskKite v1.29.1 · 侧栏磁盘环图与外观切换

- **小窗口也能看清可用空间。** 侧栏始终保留三色磁盘环图。窗口较矮时，环图中显示可用百分比，右侧显示可用容量和总容量。最小窗口下，将指针移到卡片上即可查看数据卷、系统及其他、可用空间三项明细。
- **直接选择外观。** 点击侧栏底部的显示器、太阳或月亮图标，即可选择跟随系统、浅色或深色。下次启动时保留选择。
- 本次更新保留原有清理规则和本地数据。升级时退出旧版后替换应用即可。

### 下载与运行

| 平台 | 文件 | 说明 |
| --- | --- | --- |
| macOS（Apple Silicon） | `DiskKite-1.29.1-macos-arm64.zip` | 解压后将 `DiskKite.app` 拖入「应用程序」，或通过 Homebrew Cask 安装 |
| macOS（Intel） | `DiskKite-1.29.1-macos-amd64.zip` | 解压后将 `DiskKite.app` 拖入「应用程序」 |
| Linux（x86_64 / ARM64） | `DiskKite-1.29.1-linux-*.tar.gz` | 图形界面与只读 CLI |
| Windows（x86_64 / ARM64） | `DiskKite-1.29.1-windows-*.zip` | 图形界面与只读 `DiskKite-cli.exe` |

请使用 `SHA256SUMS.txt` 核对下载包。macOS 15 及以上版本可用，应用采用临时签名，未经过 Apple 公证。Windows 安装包未做发布者签名。

[使用指南](https://github.com/zkevindev/DiskKite/blob/v1.29.1/docs/guide.md) · [English README](https://github.com/zkevindev/DiskKite/blob/main/README.en.md)
