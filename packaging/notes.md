### DiskKite v1.32.0 · 清理前看清影响

- **开发工具缓存。** 分开显示近期使用、可重新下载或构建的缓存和需要核对的共享包存储。
- **个人压缩包。** 即使解压文件内容一致，疑似含个人资料的归档仍需手动核对。
- **macOS 安装包。** 从安装包文件名提取名称或 Bundle ID 和版本，匹配本机应用的名称、显示名与版本。不挂载安装包。匹配不唯一或版本未知时保留人工确认。
- **应用运行状态。** 识别常见应用和构建工具，提示退出后重扫。确认清理后再次检查，避免移动正在使用的缓存。
- **恢复成本。** 在明细中提示重新下载、重新构建以及移除日志的影响。

### 下载与运行

| 平台 | 文件 | 说明 |
| --- | --- | --- |
| macOS（Apple Silicon） | `DiskKite-1.32.0-macos-arm64.zip` | 解压后将 `DiskKite.app` 拖入「应用程序」，或通过 Homebrew Cask 安装 |
| macOS（Intel） | `DiskKite-1.32.0-macos-amd64.zip` | 解压后将 `DiskKite.app` 拖入「应用程序」 |
| Linux（x86_64 / ARM64） | `DiskKite-1.32.0-linux-*.tar.gz` | 图形界面与只读 CLI |
| Windows（x86_64 / ARM64） | `DiskKite-1.32.0-windows-*.zip` | 图形界面与只读 `DiskKite-cli.exe` |

请使用 `SHA256SUMS.txt` 核对下载包。macOS 15 及以上版本可用，应用采用临时签名，未经过 Apple 公证。Windows 安装包未做发布者签名。

[使用指南](https://github.com/zkevindev/DiskKite/blob/v1.32.0/docs/guide.md) · [English README](https://github.com/zkevindev/DiskKite/blob/main/README.en.md)
