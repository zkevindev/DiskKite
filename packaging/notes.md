### DiskKite v1.33.0 · 残留进程与关联数据

- **端口归属**。macOS 无法取得程序路径时，用 lsof 的首条程序映射、启动路径和进程名交叉核实常规应用目录中的程序。
- **残留标记**。区分已移至废纸篓的应用和原文件路径已失效的残留进程。
- **手动退出**。仅允许对身份已核实的本人进程发起退出。确认时列出所有监听端口，执行前复核身份与映射文件记录。
- **保护原因**。展开端口可查看只读原因，包括系统路径、账号和身份信息不足。
- **关联数据**。从残留进程跳转到「疑似卸载残留」核对相关目录。关联的应用数据和个人音乐仅供查看，不计入可释放空间。

### 下载与运行

| 平台 | 文件 | 说明 |
| --- | --- | --- |
| macOS（Apple Silicon） | `DiskKite-1.33.0-macos-arm64.zip` | 解压后将 `DiskKite.app` 拖入「应用程序」，或通过 Homebrew Cask 安装 |
| macOS（Intel） | `DiskKite-1.33.0-macos-amd64.zip` | 解压后将 `DiskKite.app` 拖入「应用程序」 |
| Linux（x86_64 / ARM64） | `DiskKite-1.33.0-linux-*.tar.gz` | 图形界面与只读 CLI |
| Windows（x86_64 / ARM64） | `DiskKite-1.33.0-windows-*.zip` | 图形界面与只读 `DiskKite-cli.exe` |

请使用 `SHA256SUMS.txt` 核对下载包。macOS 15 及以上版本可用，应用采用临时签名，未经过 Apple 公证。Windows 安装包未做发布者签名。

[使用指南](https://github.com/zkevindev/DiskKite/blob/v1.33.0/docs/guide.md) · [English README](https://github.com/zkevindev/DiskKite/blob/main/README.en.md)
