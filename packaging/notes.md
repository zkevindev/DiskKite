### 端口管理

- 在侧栏查看本机 TCP 监听与 UDP 绑定。按进程名、地址、端口或 PID 筛选，查看每秒更新的运行时长和本地启动时间。
- 点击「结束进程…」核对进程路径、PID、时间和全部可见端口。确认后再次检查进程身份及端口，操作后自动刷新。受保护的进程保持只读。
- macOS 和 Linux 发送 SIGTERM，Windows 强制结束整个进程。所有关联任务和连接都可能中断，请先保存工作。
- 新增只读命令 `--ports` 和 `--ports --pretty`。

### 下载与运行

| 平台 | 文件 | 说明 |
| --- | --- | --- |
| macOS（Apple Silicon） | `DiskKite-1.25.0-macos-arm64.zip` | 解压后将 `DiskKite.app` 拖入「应用程序」，或通过 Homebrew Cask 安装 |
| macOS（Intel） | `DiskKite-1.25.0-macos-amd64.zip` | 解压后将 `DiskKite.app` 拖入「应用程序」 |
| Linux（x86_64 / ARM64） | `DiskKite-1.25.0-linux-*.tar.gz` | 图形界面与只读 CLI |
| Windows（x86_64 / ARM64） | `DiskKite-1.25.0-windows-*.zip` | 图形界面与只读 `DiskKite-cli.exe` |

校验文件：`SHA256SUMS.txt`
