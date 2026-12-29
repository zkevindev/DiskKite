<p align="center">
  <img src="docs/images/diskkite.png" width="96" height="96" alt="DiskKite">
</p>

<h1 align="center">DiskKite</h1>

<p align="center">
  <a href="https://zkevindev.github.io/DiskKite/"><strong>产品主页</strong></a> &nbsp;·&nbsp;
  <a href="https://zkevindev.github.io/DiskKite/product/DiskKite.mp4">观看 40 秒介绍视频</a>
</p>

<p align="center">
  <a href="https://awesomemygo.dev/apps/diskkite"><img src="https://awesomemygo.dev/badge.svg" alt="Listed on Awesome MyGo"></a>
</p>

<p align="center"><strong>看清磁盘空间去了哪里，安心决定保留什么。</strong></p>

<p align="center">
  macOS · Windows · Linux &nbsp;|&nbsp; 本机扫描 · 无需登录 · AI 解读可选
</p>

<p align="center">
  <a href="README.en.md">English</a> ·
  <a href="#下载安装">下载安装</a> ·
  <a href="#核心功能">核心功能</a> ·
  <a href="#界面预览">界面预览</a> ·
  <a href="#安全与清理去向">安全模型</a> ·
  <a href="#命令行">命令行</a> ·
  <a href="docs/guide.md">使用指南</a> ·
  <a href="https://github.com/zkevindev/DiskKite/releases">Releases</a>
</p>

DiskKite 帮你查清磁盘空间花在了哪里。你可以先做一次**空间体检**，也可以从某个目录、应用或磁盘卷开始，一直查到具体文件。扫描和判断都在本机完成，**默认不勾选，扫描不会自动删除文件**。

![DiskKite 原生空间体检，按推荐清理、需人工确认和建议保留汇总示例数据](docs/images/native.jpg)

## 下载安装

**[下载 DiskKite v1.34.0 正式版](https://github.com/zkevindev/DiskKite/releases/tag/v1.34.0)** · macOS、Windows 和 Linux 均使用 [MyGo](https://github.com/egoist/mygo) 原生界面，安装后无需 Go。升级会保留本机的偏好设置、保护路径和回收区数据。

按下表选择适合你的安装包，macOS 也可以使用 Homebrew。

```sh
# macOS (Homebrew Cask)
brew tap zkevindev/diskkite https://github.com/zkevindev/DiskKite
brew install --cask zkevindev/diskkite/diskkite
```

| 平台 | Intel / AMD 64 位 | ARM 64 位 | 启动说明 |
| --- | --- | --- | --- |
| **macOS 15+** | [Intel Mac][mac-x64] | [Apple 芯片][mac-arm] | 将 `DiskKite.app` 拖入「应用程序」打开 |
| **Windows** | [x64][win-x64] | [ARM64][win-arm] | 运行 `DiskKite.exe`；命令行使用 `DiskKite-cli.exe` |
| **Linux** | [x86_64][linux-x64] | [aarch64][linux-arm] | 运行 `./DiskKite`（需 GTK 3） |

> macOS 版为临时签名（未经过 Apple 公证），Windows 版未做发布者签名，首次运行可能出现系统提示。可使用对应版本的 [SHA256SUMS.txt][checksums] 核对完整性；应用内更新也内置自动 SHA-256 校验。

### 从源码运行

请使用 Go 1.27.3 或更高版本。默认启动原生界面。平台依赖、macOS 独立预览应用和可选的 `classic` 构建方式见[开发文档](docs/development.md)。

```sh
git clone https://github.com/zkevindev/DiskKite.git
cd DiskKite
go run .
```

---

## 核心功能

### 哪些内容占了空间？

- **空间体检**按「推荐清理」「需人工确认」「建议保留」分级。打开明细查看路径和判断依据，按需导出 Markdown 或 JSON 报告。常用的扫描项目可以保存为清理方案。
- **[AI 深入分析](docs/guide.md#ai-深入分析)**（原生版）直接使用这次体检的结果。输入希望释放的容量，选择是否避开开发工具，就能离线得到核对清单。连接模型后可以追问某类缓存的用途、恢复成本及保留建议。点击「查看明细」回到原分类，逐项确认。
- **空间分析**按目录、应用或磁盘卷查看占用。先用空间图找到大目录，再按文件类型查看最大的文件。在 macOS 支持清理的位置，先点「核对候选文件」，再逐个勾选要移入废纸篓的文件。自选目录及 Windows、Linux 的空间分析只读。
- **记录与快照**保留清理账单、容量记录和目录快照。对比两次快照找出新增内容，或在「深度分析 → 空间趋势」为项目、应用建立基准。

### 哪些可以动，哪些要保留？

- 在「大文件」和「深度分析 → 重复文件」中按大小筛选，内容相同的副本可指定保留哪一份。移入回收区后，能按批次或存放满 30 天筛选，恢复前可以检查路径冲突。
- 开发项目可以分别检查构建产物、Git 工作树、容器镜像、工具链和 IDE 缓存。本地 AI 模型、Agent 缓存与受保护的会话数据分开列出。
- 日常整理可查看浏览器、通讯软件、安装包和压缩包。macOS 还支持核对应用卸载、Xcode 占用和 iCloud 已同步副本，可按天或按周记录容量并提醒，定时检查不会自动清理。

### 哪个进程占用了端口？

「监听端口」按进程、协议和端口合并 IPv4、IPv6 地址。输入端口、PID、地址、命令或工作目录，展开查看启动时间、运行时长和进程详情。**结束进程会同时关闭它的所有监听端口**，受保护进程仅供查看。

窗口缩小时，侧栏环图会保留可用百分比和容量。将指针移到紧凑卡片上可查看磁盘明细。点击底部的显示器、太阳或月亮图标可直接切换跟随系统、浅色或深色。

按 **⌘K** 快速跳转、**⌘,** 打开偏好设置、**⌘R** 重新扫描。Windows 和 Linux 使用 Ctrl。macOS 可将鼠标停在支持预览的文件上，按空格键快速查看。

### v1.34.0 正式版 · macOS 应用版本

「深度分析 → 应用版本」可以找出下载目录里的旧副本、单独安装的测试版、隐藏备份和更新暂存。点开应用可对照版本、安装路径、签名团队和最近使用时间。勾选后，确认框会同时列出移走和保留的程序包。偏好设置和共享数据留在原处。

[查看分级和操作说明](docs/guide.md#应用版本与重复安装macos) · 只读命令 `DiskKite --app-versions --pretty`

### v1.33.0 · 残留进程与关联数据

把应用移到废纸篓后，后台服务可能还在监听端口。在 macOS 的「监听端口」里搜索「残留进程」，展开即可核对程序路径和保护原因。身份核实后可以手动请求退出。点「查看关联数据」可检查同名应用数据和个人音乐，这些目录仅供查看，不计入可释放空间。

### v1.32.0 · 清理前看清影响

在「空间体检」中打开分类明细，先看哪些缓存能重建、哪些需要重新下载。正在使用的缓存会提示退出后重扫。即使解压文件内容一致，疑似个人资料的压缩包仍需人工确认。macOS 安装包还会核对已安装应用的显示名、Bundle ID 和版本。详见[判断依据](docs/guide.md#如何判断缓存和安装包能否清理)。

### v1.31.0 原生版更新

- **看懂扫描警告。** 在空间体检或 AI 分析中打开「扫描警告」，区分权限不足、项目扫描上限和读取异常。Git 目录保护单独列出。一个分类缺少数据时，其他完整分类仍能比较增长。
- **自动保存容量趋势。** 原生体检完成后在本机保留最近 90 条容量记录，可在「偏好设置 → 外观与扫描」关闭。容器共享及未归属镜像层单列在「建议保留」中。
- **先测试模型连接。** 使用固定短消息验证所选模型。开启「避开开发工具和模型」后，发送预览和实际请求都会去掉这些分类的统计和变化量。清空对话会同时清空草稿和提示。

## 界面预览

以下为原生界面，使用示例数据。点击图片可查看大图。

| 空间图 | 文件类型 |
| --- | --- |
| ![按目录比较占用](docs/images/native-map.png) | ![文件类型环图及大小明细](docs/images/native-types.png) |
| **监听端口** | **偏好设置** |
| ![进程、地址及运行时间](docs/images/native-ports.png) | ![外观、单位和扫描阈值](docs/images/native-settings.png) |

## 安全与清理去向

| 清理去向 | 适用入口 | 恢复方式与保护说明 |
| --- | --- | --- |
| **DiskKite 回收区** | 大文件、安全清理、重复文件 | 应用内按批次或单文件一键恢复原位，重启后仍可操作 |
| **系统回收站 / 废纸篓** | AI 与 Agent、IDE 与测试、工具链、浏览器与通讯、安装包、压缩包、项目清理、Xcode、疑似残留、macOS 空间分析与卸载应用 | 清空回收站前可在系统中恢复；受保护目录、会话历史与激活版本始终锁定 |
| **无损释放本地块** | 写时复制去重（macOS APFS、支持克隆的 Linux 文件系统）、iCloud 释放本地副本（macOS） | 不删除文件本身，保留全部路径或云端文件 |
| **直接执行**（不经回收站） | Git 工作树、容器镜像、macOS 工具缓存「直接删除」 | 无法从回收站恢复；Git 保留分支且不用 `--force`，容器自动保护运行中容器与数据卷 |

- **移入回收区或系统回收站后仍占磁盘空间**，确认无误后再清空回收站释放实际容量。
- 可在「偏好设置 → 保护与排除」中锁定重要目录，防止在各类清理视图中被误选。

---

## 命令行

以下巡检命令**只读**，默认输出 JSON，附加 `--pretty` 可输出终端对齐表格。

```sh
# 一键空间体检（终端表格）
DiskKite --checkup --pretty

# 查看本地 AI 模型与 Agent 占用 / 本机监听端口
DiskKite --ai-models --pretty
DiskKite --ports --pretty

# 可用空间低于 20 GiB 时返回退出码 2（适合定时脚本）
DiskKite --warn-below-gib 20 --pretty
```

> macOS 安装版可执行路径为 `/Applications/DiskKite.app/Contents/MacOS/DiskKite`，Windows 请使用 `DiskKite-cli.exe`。完整参数与输出字段见 [命令行参考](docs/cli.md)。

---

## 隐私与本地数据

扫描、文件比对与端口检查都在本机完成，无遥测。可在「偏好设置 → 数据与更新」关闭启动时检查更新。主动查看发布页、检查更新和下载安装包需要访问 GitHub。

模型默认关闭。可在「空间体检 → AI 深入分析 → 模型设置」选择 Ollama、LM Studio 或兼容 Chat Completions 的服务。请求分析前可预览分类统计、容量历史、目标、问题和最近三轮对话。扫描摘要不含文件名、路径或文件内容。输入的问题会按原文发送，请勿粘贴敏感信息。远程请求逐次确认，服务可能收费。密钥和对话仅保存在当前窗口内存中。

配置、清理账单、快照和回收区数据存放在 `~/.diskkite/` 和 `~/.diskkite-recovery/`。报告可能包含私人路径，对外分享前请先核对内容。

## 文档与开发

- [使用指南](docs/guide.md) — 各功能统计范围、识别依据、恢复方式与常见问题
- [命令行参考](docs/cli.md) — 完整只读 CLI 参数与 JSON 输出说明
- [从源码构建](docs/development.md) — Go / MyGo 开发环境、测试与发行打包
- [反馈与建议](https://github.com/zkevindev/DiskKite/issues) — 欢迎提交 Bug 报告或功能建议（公开截图前请注意遮挡隐私路径）

## 许可证

[MIT 许可证](LICENSE)

[mac-arm]: https://github.com/zkevindev/DiskKite/releases/download/v1.34.0/DiskKite-1.34.0-macos-arm64.zip
[mac-x64]: https://github.com/zkevindev/DiskKite/releases/download/v1.34.0/DiskKite-1.34.0-macos-amd64.zip
[win-arm]: https://github.com/zkevindev/DiskKite/releases/download/v1.34.0/DiskKite-1.34.0-windows-arm64.zip
[win-x64]: https://github.com/zkevindev/DiskKite/releases/download/v1.34.0/DiskKite-1.34.0-windows-amd64.zip
[linux-arm]: https://github.com/zkevindev/DiskKite/releases/download/v1.34.0/DiskKite-1.34.0-linux-arm64.tar.gz
[linux-x64]: https://github.com/zkevindev/DiskKite/releases/download/v1.34.0/DiskKite-1.34.0-linux-amd64.tar.gz
[checksums]: https://github.com/zkevindev/DiskKite/releases/download/v1.34.0/SHA256SUMS.txt
