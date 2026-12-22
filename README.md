<p align="center">
  <img src="docs/images/diskkite.png" width="96" height="96" alt="DiskKite 应用图标">
</p>

<h1 align="center">DiskKite</h1>

<p align="center"><strong>看清磁盘空间去了哪里，决定哪些文件值得保留。</strong></p>
<p align="center">macOS · Windows · Linux　|　本机分析 · 无需登录 · 无需 API 密钥</p>
<p align="center">
  <a href="#下载安装">下载安装</a>　·　
  <a href="#第一次使用">第一次使用</a>　·　
  <a href="docs/guide.md">使用指南</a>　·　
  <a href="docs/cli.md">命令行</a>　·　
  <a href="https://github.com/zkevindev/DiskKite/releases">版本记录</a>
</p>

微信占了十几个 GiB，哪些是聊天数据，哪些是旧日志？下载目录里有三份名字相似的视频，它们的内容真的一样吗？

DiskKite 是一款桌面磁盘空间分析与清理工具。你可以从应用或目录开始，逐层查看占用、路径和修改时间，再核对每个清理建议的依据。**扫描不会自动删除文件。**

![DiskKite 在 macOS 上按应用展示微信的程序、数据、共享容器和日志占用](docs/images/app-storage.png)

*macOS 界面，使用示例数据。微信关联的 11.4 GiB 中，只有 64 MiB 旧日志符合本次清理规则。点击「部分可删」可以查看原因。*

## 下载安装

> **升级提醒**　v1.12.0 不兼容旧版回收区。需要找回旧文件时，请先用原版本恢复。新版不会迁移或删除旧文件。

从 [GitHub Releases 下载最新版](https://github.com/zkevindev/DiskKite/releases/latest)。也可以从下表直接下载 **v1.12.0**。安装发行包无需 Go、Xcode 或 Node.js。

| 系统 | Intel / AMD 64 位 | ARM 64 位 | 解压后如何启动 |
| --- | --- | --- | --- |
| macOS 15 及以上 | [Intel Mac][mac-x64] | [Apple 芯片][mac-arm] | 将 `DiskKite.app` 拖入「应用程序」，双击打开 |
| Windows | [x64][win-x64] | [ARM64][win-arm] | 双击 `DiskKite.exe`，图形界面需要 WebView2 |
| Linux | [x86_64][linux-x64] | [aarch64][linux-arm] | 运行 `./DiskKite`，图形界面需要 GTK 3 和 WebKitGTK 4.1 或 4.0 |

macOS 版采用临时签名，未经 Apple 公证。Windows 版未做发布者签名。系统可能提示无法验证开发者。可用同一版本的 [SHA-256 校验清单][checksums] 核对下载文件。

## 第一次使用

从你想解决的问题开始。只想了解占用时，可以停在查看结果这一步。

| 想解决的问题 | 打开哪里 | 可以做什么 |
| --- | --- | --- |
| 哪个文件夹占用最多？ | 空间分析 → 按目录 | 切换到「空间图」，点击色块逐层查看目录与占用排行 |
| 视频和图片各占多少？ | 空间分析 → 文件类型 | 汇总所有子目录，查看每一类占用最大的 10 个文件 |
| 应用本身和数据各占多少？ | 空间分析 → 按应用 | 搜索应用，查看关联目录、大小和最近修改时间 |
| 下载目录里有哪些大文件？ | 大文件 | 组合筛选类型、大小和修改时间，手动核对后移入回收区 |
| 哪些文件内容相同？ | 深度分析 → 重复文件 | 核对相同内容的文件，指定保留项，批量移走副本 |
| 卸载应用后还留下了什么？ | 深度分析 → 疑似残留 | 查看至少 30 天未修改、未匹配到安装记录的目录，仅供核实 |
| 构建缓存能清理多少？ | 安全清理 | 核对默认位置中已满 7 天的 Go 构建缓存和 npm 包内容 |
| 刚才移走的文件怎么找回？ | 回收区 → 查看最近一批 | 检查原路径，整批恢复或挑选部分文件 |
| 清理前后差了多少？ | 深度分析 → 空间趋势 | 前后各点一次「记录当前容量」，对比可用空间变化 |

### 找到占用最大的目录

在「空间分析」选择目录，点击「空间图」。下图中「旅行视频」占了约三分之一，点进蓝色色块就能继续查找。切到「文件类型」，[环形图](docs/images/file-types.png)会汇总所有子目录中的文件。点一下「视频」，就能查看占用最大的 10 个视频及其位置。[查看图表用法和统计范围](docs/guide.md#空间图与文件类型)

![空间图示例，左侧色块按空间占比排列，右侧显示目录与文件的占用排行](docs/images/space-map.png)

### 从图表核对可清理文件（macOS）

打开「空间分析 → 用户日志 → 文件类型」。下图中有 3 个日志文件，其中 2 个符合清理规则，共 4.89 MiB。点击绿色文字可查看依据，勾选后点「核对所选…」可逐个查看文件名、路径和修改时间。只有手动确认的文件才会移到废纸篓。

![文件类型视图示例，勾选日志中的 2 个可清理文件](docs/images/file-types.png)

### 整理长期未修改的大文件

选择「大文件 → 下载目录」，把文件类型设为「视频」，再选「90 天未修改」。逐项勾选后点「核对所选…」，确认完整路径，再决定是否移入回收区。**可移入的文件可能是唯一副本。** 如果只想移走有副本的文件，可以用下方的查重流程。

![大文件界面示例，手动勾选了两个文件，应用包内的文件显示为只读](docs/images/large-files.png)

### 查找下载目录中的重复文件

假设同一段视频下载了三次，有一份还被剪辑项目引用。DiskKite 会先比较文件大小，再用 SHA-256 核对内容。即使三份文件内容相同，**保留哪条路径仍由你决定**。

![重复文件示例，保留城市漫步.mov，另外两份副本已手动勾选，等待核对](docs/images/duplicate-review.png)

*示例数据。图中两份副本由用户手动勾选，尚未移动。*

1. 在「重复文件」中选择下载目录。可先打开「排除规则」，填入 `备份` 或 `*.zip`，跳过不想扫描的内容。
2. 展开一组文件，检查「建议保留」的路径。如果项目引用了另一份，点击它旁边的「改为保留」。
3. 勾选多余副本，点击「核对副本」。看清「保留」和「移入」对应的路径后，在系统对话框中确认。
4. 点击「查看本次移入」核对这一批文件。需要恢复时，在回收区里选择「核对整批…」或手动勾选。

三个系统都支持这套流程。可移动范围限于个人目录下常用的下载、桌面、文档和媒体文件夹。其他位置仍可查重。[查看完整范围与保护规则](docs/guide.md#整理重复文件)

### 回收区还占了多少空间？

点击「回收区 → 占用明细」，查看大文件、重复文件和工具缓存各占多少空间。清单和无法核实的文件也计入总占用。勾选「存放满 30 天」可以集中检查较早移入的文件，DiskKite 不会自动清理。

![回收区占用明细，示例中可管理的文件占 38 MiB，另有一个批次需要检查](docs/images/recovery-details.png)

### 找回刚才移走的文件

在「回收区」点击「查看最近一批」，或按移入时间和来源选择更早的批次。点击「核对整批…」可以一次查看跨页的所有文件。只想找回一个文件时，勾选它再点「核对恢复…」。

![回收区示例，按批次查看五个大文件的原路径、修改时间和占用空间](docs/images/recovery-batch.png)

如果原位置已有同名文件，DiskKite 会在确认前指出冲突，保留两份文件。[查看恢复步骤及冲突处理](docs/guide.md#按批次恢复文件)

## 清理后，文件去了哪里？

| 操作入口 | 文件去向 | 如何恢复 |
| --- | --- | --- |
| 大文件、安全清理、重复文件 | DiskKite 回收区 | 在「回收区」恢复原位，重启后仍可操作 |
| 回收区 → 移到系统回收站 | 系统回收站或废纸篓 | 通过系统管理，DiskKite 不再提供恢复 |
| macOS 空间分析 → 删除所选 | 系统废纸篓中的独立批次目录 | 清倒前可按原路径手动移回 |
| macOS 工具缓存 → 直接删除所选 | **直接删除，跳过两处回收区** | 无法撤销，相关工具可能需要重新构建或下载 |

**移入回收区或系统回收站后，文件仍占磁盘空间。** 确认不再需要后，再通过系统清空回收站。共享磁盘块和其他程序的写入也会影响实际释放量。

Windows 和 Linux 的「空间分析」只读。macOS 仅在内置位置或应用分析中提供符合规则的清理选项。三个系统的「大文件」只允许手动移入[指定个人目录](docs/guide.md#大文件与排除规则)中的普通文件。「疑似残留」以及「空间分析」中的自选目录均只读。

## 隐私与本地数据

扫描、文件比对和清理判断都在本机完成。DiskKite 不上传文件内容或扫描清单，也不调用云端模型。读取云盘占位文件时，系统同步服务可能下载内容，移动同步目录中的文件也可能影响其他设备。

空间趋势仅在手动记录时保存容量和时间，最多 90 条。排除规则和回收区恢复清单也保存在本机。[查看本地文件位置](docs/guide.md#本地数据)

## 文档与反馈

- [使用指南](docs/guide.md) · 各平台的统计范围、清理依据、恢复方式和常见问题
- [命令行参考](docs/cli.md) · 使用只读命令生成 JSON 报告
- [从源码构建](docs/development.md) · Go、MyGo、测试与发行打包
- [反馈问题或建议](https://github.com/zkevindev/DiskKite/issues) · 请附系统、处理器架构、应用版本和复现步骤。公开截图前请遮住用户名、路径和私人文件名。

[mac-arm]: https://github.com/zkevindev/DiskKite/releases/download/v1.12.0/DiskKite-1.12.0-macos-arm64.zip
[mac-x64]: https://github.com/zkevindev/DiskKite/releases/download/v1.12.0/DiskKite-1.12.0-macos-amd64.zip
[win-arm]: https://github.com/zkevindev/DiskKite/releases/download/v1.12.0/DiskKite-1.12.0-windows-arm64.zip
[win-x64]: https://github.com/zkevindev/DiskKite/releases/download/v1.12.0/DiskKite-1.12.0-windows-amd64.zip
[linux-arm]: https://github.com/zkevindev/DiskKite/releases/download/v1.12.0/DiskKite-1.12.0-linux-arm64.tar.gz
[linux-x64]: https://github.com/zkevindev/DiskKite/releases/download/v1.12.0/DiskKite-1.12.0-linux-amd64.tar.gz
[checksums]: https://github.com/zkevindev/DiskKite/releases/download/v1.12.0/SHA256SUMS.txt
