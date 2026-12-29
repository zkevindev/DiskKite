### DiskKite v1.31.0 · 扫描详情、容量记录与模型连接测试

- **查看扫描详情。** 区分正常保护、权限限制、扫描上限和读取异常。受 Git 保护的缓存不计为警告，其他完整分类仍可比较前后两次体检的增长。
- **自动记录容量。** 原生体检默认在本机保存最多 90 条读数。相隔不足一小时且变化小于 1 GiB 时跳过。可在偏好设置中关闭，命令行体检仍只读。
- **核对容器占用。** 共享及未归属镜像层在建议保留中单列，不计入清理目标。
- **测试模型连接。** 使用固定短消息验证模型响应，不带体检结果或对话。远程请求逐次确认，可能收费。
- **加强请求过滤。** 避开开发工具和模型时，同步过滤发送数据与增长量。扩大路径、密钥拦截范围，清空对话时一并重置输入和状态。

### 下载与运行

| 平台 | 文件 | 说明 |
| --- | --- | --- |
| macOS（Apple Silicon） | `DiskKite-1.31.0-macos-arm64.zip` | 解压后将 `DiskKite.app` 拖入「应用程序」，或通过 Homebrew Cask 安装 |
| macOS（Intel） | `DiskKite-1.31.0-macos-amd64.zip` | 解压后将 `DiskKite.app` 拖入「应用程序」 |
| Linux（x86_64 / ARM64） | `DiskKite-1.31.0-linux-*.tar.gz` | 图形界面与只读 CLI |
| Windows（x86_64 / ARM64） | `DiskKite-1.31.0-windows-*.zip` | 图形界面与只读 `DiskKite-cli.exe` |

请使用 `SHA256SUMS.txt` 核对下载包。macOS 15 及以上版本可用，应用采用临时签名，未经过 Apple 公证。Windows 安装包未做发布者签名。

[使用指南](https://github.com/zkevindev/DiskKite/blob/v1.31.0/docs/guide.md) · [English README](https://github.com/zkevindev/DiskKite/blob/main/README.en.md)
