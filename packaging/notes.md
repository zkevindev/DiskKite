### 全页面批量全选与英文界面零中文残留补齐

- **「空间分析」表头全选 + 「重复文件」一键全选全部组副本**：在空间分析列表模式新增表头「全选」复选框（自动与名称筛选及「仅看可删」联动）；在重复文件页顶部新增「全选全部组副本」，一键勾选全部组（含未展开分组）的推荐副本，配合 APFS 无损去重或回收区大幅减少点击。
- **英文模式全量本地化补全**：全面补齐侧边栏磁盘卡片（`Built-in Disk` / `GiB free` / `Data Volume` / `System & Other` / `Available`）、下拉 `<option>`、天数分段按钮（`7d` / `30d` / `90d` / `180d`）、设置动态说明、系统维护卡片与各页面表头/动态状态的英文翻译，并支持无损切换回简体中文。

### 下载与运行

| 平台 | 文件 | 说明 |
| --- | --- | --- |
| macOS（Apple Silicon） | `DiskKite-1.23.3-macos-arm64.zip` | 解压后将 `DiskKite.app` 拖入「应用程序」，或通过 Homebrew Cask 安装 |
| macOS（Intel） | `DiskKite-1.23.3-macos-amd64.zip` | 解压后将 `DiskKite.app` 拖入「应用程序」 |
| Linux（x86_64 / ARM64） | `DiskKite-1.23.3-linux-*.tar.gz` | 只读图形界面与 CLI |
| Windows（x86_64 / ARM64） | `DiskKite-1.23.3-windows-*.zip` | 只读图形界面与 `DiskKite-cli.exe` |

校验文件：`SHA256SUMS.txt`
