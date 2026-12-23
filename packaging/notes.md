### 全页面批量全选体验补全

- **「空间分析」列表模式新增表头全选**：在 macOS 空间分析列表中，当存在智能分析识别的可清理目录或文件时，表头自动出现与行复选框对齐的「全选」勾选框（支持半选态指示），并与名称筛选及「仅看可删」联动。
- **「深度分析 → 重复文件」新增一键勾选全部组推荐副本**：支持一键勾选所有重复组中除推荐保留项以外的全部副本（含尚未展开的分组，单批上限 500 份，可再次点击取消全选），配合「APFS 无损去重」或「移到回收区」大幅减少逐组展开操作。

### 下载与运行

| 平台 | 文件 | 说明 |
| --- | --- | --- |
| macOS（Apple Silicon） | `DiskKite-1.23.2-macos-arm64.zip` | 解压后将 `DiskKite.app` 拖入「应用程序」，或通过 Homebrew Cask 安装 |
| macOS（Intel） | `DiskKite-1.23.2-macos-amd64.zip` | 解压后将 `DiskKite.app` 拖入「应用程序」 |
| Linux（x86_64 / ARM64） | `DiskKite-1.23.2-linux-*.tar.gz` | 只读图形界面与 CLI |
| Windows（x86_64 / ARM64） | `DiskKite-1.23.2-windows-*.zip` | 只读图形界面与 `DiskKite-cli.exe` |

校验文件：`SHA256SUMS.txt`
