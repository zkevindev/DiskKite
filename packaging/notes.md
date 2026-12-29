### DiskKite v1.28.0

- **按建议筛选**。空间体检分别列出「推荐清理」「需人工确认」「建议保留」的占用。深度分析可按等级筛选并查看依据。聚合核对默认不勾选，保留项不可选。
- **检查占用和版本**。识别正在使用的文件及目录。macOS 根据文件名匹配已安装的应用，标明未知版本，并比较支持的更新缓存与已安装版本。检测不会挂载安装镜像。
- **核实压缩包内容**。在大小和条目数限制内，比对 ZIP、TAR.GZ、TGZ、TAR.BZ2 与同名目录中普通文件的 SHA-256 和份数。发现内容缺失时保护原包。
- **检查项目引用**。读取常见项目目录中的版本声明，保护仍在使用的工具链、当前 Cursor Agent 和部分应用恢复数据。
- **本地分析**。桌面端和只读 CLI 共用分级结果，无需模型、API 密钥或额外的 AI 技能。

### 下载与运行

| 平台 | 文件 | 说明 |
| --- | --- | --- |
| macOS（Apple Silicon） | `DiskKite-1.28.0-macos-arm64.zip` | 解压后将 `DiskKite.app` 拖入「应用程序」，或通过 Homebrew Cask 安装 |
| macOS（Intel） | `DiskKite-1.28.0-macos-amd64.zip` | 解压后将 `DiskKite.app` 拖入「应用程序」 |
| Linux（x86_64 / ARM64） | `DiskKite-1.28.0-linux-*.tar.gz` | 图形界面与只读 CLI |
| Windows（x86_64 / ARM64） | `DiskKite-1.28.0-windows-*.zip` | 图形界面与只读 `DiskKite-cli.exe` |

校验文件：`SHA256SUMS.txt`
