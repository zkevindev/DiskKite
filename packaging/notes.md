### DiskKite v1.30.0 · AI 深入分析与目标清理方案

- **从现有体检结果出发。** 在「空间体检」或分类明细点击「AI 深入分析」。输入希望释放的容量，选择是否避开开发工具、是否纳入需人工确认项，即可离线生成核对清单。无需重新扫描。
- **按需解读和追问。** 在「模型设置」连接 Ollama、LM Studio 或兼容 Chat Completions 的服务。可以询问某类缓存的用途、恢复成本和保留建议。模型无法勾选文件、改变清理等级或执行清理。
- **查看容量变化。** 比较近期可用空间，查看同一窗口前后两次完整体检中增长最多的分类。容量大幅下降时，可进一步对比目录快照。
- **自行控制发送内容。** 默认关闭模型。分析前可预览分类统计、容量历史、目标、问题及最近三轮对话。扫描摘要不含文件名、路径或文件内容。问题按原文发送，请勿输入隐私信息。远程请求逐次确认，服务可能收费。DiskKite 不将 API 密钥和对话写入设置。

升级时退出旧版并替换应用即可，保留原有偏好、保护路径与回收区数据。

### 下载与运行

| 平台 | 文件 | 说明 |
| --- | --- | --- |
| macOS（Apple Silicon） | `DiskKite-1.30.0-macos-arm64.zip` | 解压后将 `DiskKite.app` 拖入「应用程序」，或通过 Homebrew Cask 安装 |
| macOS（Intel） | `DiskKite-1.30.0-macos-amd64.zip` | 解压后将 `DiskKite.app` 拖入「应用程序」 |
| Linux（x86_64 / ARM64） | `DiskKite-1.30.0-linux-*.tar.gz` | 图形界面与只读 CLI |
| Windows（x86_64 / ARM64） | `DiskKite-1.30.0-windows-*.zip` | 图形界面与只读 `DiskKite-cli.exe` |

请使用 `SHA256SUMS.txt` 核对下载包。macOS 15 及以上版本可用，应用采用临时签名，未经过 Apple 公证。Windows 安装包未做发布者签名。

[使用指南](https://github.com/zkevindev/DiskKite/blob/v1.30.0/docs/guide.md) · [English README](https://github.com/zkevindev/DiskKite/blob/main/README.en.md)
