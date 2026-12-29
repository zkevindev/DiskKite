### DiskKite v1.27.0

- **保护创作文件和恢复快照**。Codex 可视化作品与 OpenCode 历史快照仅供查看，深度分析和快捷方案都不会选中这些文件。
- **展示近期缓存**。空间体检单列近 7 天更新的开发缓存，显示最大来源并可跳转查看。近期占用不计入可核对释放，保留原有时间门槛。
- **修正镜像空间估算**。汇总优先使用容器引擎的统计，勾选单个镜像时只计算独占层，避免重复统计共享数据。
- **统一只读输出**。`--scan` 现在始终返回 `readOnly: true` 并省略清理 ID。

### 下载与运行

| 平台 | 文件 | 说明 |
| --- | --- | --- |
| macOS（Apple Silicon） | `DiskKite-1.27.0-macos-arm64.zip` | 解压后将 `DiskKite.app` 拖入「应用程序」，或通过 Homebrew Cask 安装 |
| macOS（Intel） | `DiskKite-1.27.0-macos-amd64.zip` | 解压后将 `DiskKite.app` 拖入「应用程序」 |
| Linux（x86_64 / ARM64） | `DiskKite-1.27.0-linux-*.tar.gz` | 图形界面与只读 CLI |
| Windows（x86_64 / ARM64） | `DiskKite-1.27.0-windows-*.zip` | 图形界面与只读 `DiskKite-cli.exe` |

校验文件：`SHA256SUMS.txt`
