<p align="center">
  <img src="docs/images/diskkite.png" width="96" height="96" alt="DiskKite">
</p>

<h1 align="center">DiskKite</h1>

<p align="center"><strong>看清磁盘空间去了哪里，安心决定保留什么。</strong></p>

<p align="center">
  <a href="https://zkevindev.github.io/DiskKite/"><strong>产品主页</strong></a> &nbsp;·&nbsp;
  <a href="https://zkevindev.github.io/DiskKite/product/DiskKite.mp4">观看 40 秒介绍视频</a> &nbsp;·&nbsp;
  <a href="https://github.com/zkevindev/DiskKite/releases/latest"><strong>下载最新版</strong></a>
</p>

<p align="center">
  <a href="https://awesomemygo.dev/apps/diskkite"><img src="https://awesomemygo.dev/badge.svg" alt="Listed on Awesome MyGo"></a>
</p>

<p align="center">
  <a href="README.en.md">English</a> ·
  <a href="#核心能力">核心能力</a> ·
  <a href="#界面预览">界面预览</a> ·
  <a href="#安全与隐私">安全与隐私</a> ·
  <a href="#下载与安装">下载安装</a> ·
  <a href="#命令行与只读-mcp">命令行 / MCP</a> ·
  <a href="docs/guide.md">使用指南</a> ·
  <a href="https://github.com/zkevindev/DiskKite/releases">更新日志</a>
</p>

![DiskKite 原生空间体检界面](docs/images/native.jpg)

## 为什么选择 DiskKite？

- **懂开发者与本地 AI 生态**：精准识别 Ollama / HF 模型、Claude Code / Cursor / Codex 缓存、Docker、Xcode、Git worktree 与构建产物，**自动锁死对话历史与激活版本**。
- **绝不制造惊喜的安全模型**：**默认不勾选，绝不静默删文件**；清理前标注重建/重下载影响，内置可按批一键还原的回收区。
- **轻量原生体验**：Go + [MyGo](https://github.com/egoist/mygo) 原生 GPU 渲染，三端（macOS / Windows / Linux）安装包仅 **~15 MB**，无 Electron 内存负担。
- **桌面、CLI 与本地 AI 协同**：全部巡检命令严格只读，并可选开启本地只读 MCP Server，让 AI 帮查原因、人在桌面端复核清理。

---

## 核心能力

| 场景 | 能力一览 |
| --- | --- |
| **空间体检与分级** | 一键并行体检，按「推荐清理」「需人工确认」「建议保留」分级；标注重建/重下载成本，支持自定义方案与 Markdown/JSON 导出 |
| **可视化空间分析** | 按目录、应用或磁盘卷下钻，提供**矩形空间图**与**文件类型环图**；支持大文件与 SHA-256 查重（APFS / Linux 支持 **CoW 无损去重**） |
| **开发者与 AI 专项** | 清理 `node_modules` / `.venv` / `target` / `build`、Git 工作树、Docker/OrbStack/Colima/Podman 镜像、工具链、IDE/测试浏览器、本地大模型与 Agent 缓存 |
| **日常与 macOS 专项** | 清理浏览器/通讯缓存、遗留 `.dmg`/`.pkg` 与冗余压缩包；macOS 另支持 Xcode、iCloud 释放本地副本、应用卸载与**应用版本/重复安装对比** |
| **突降回溯与占用排查** | 点击容量记录柱图（橙色标出 >1 GiB 突降）回溯增长分类并直达清理；**拖入文件/文件夹即查占用进程**；合并监听端口并识别 macOS 废纸篓残留服务 |
| **SSD 健康与残留启动项** | 只读查看主磁盘 **SMART 状态、SSD 损耗、累计写入（TBW）与温度**；自动标记目标缺失或应用已进废纸篓的 macOS `LaunchAgents` |
| **AI 深入分析（可选）** | 离线生成清理清单，或按需接入 Ollama / LM Studio / 兼容 API 追问恢复成本；请求前完整预览脱敏摘要 |

---

## 界面预览

以下为统一浅色原生界面示例截图，点击任意图片可查看大图。

<table>
  <tr>
    <td width="50%" align="center">
      <img src="docs/images/native-map.png" alt="按目录比较占用" width="100%" /><br />
      <sub><strong>空间图</strong> · 按目录直观定位大占用</sub>
    </td>
    <td width="50%" align="center">
      <img src="docs/images/native-advisor.png" alt="清理目标、建议与容量趋势" width="100%" /><br />
      <sub><strong>AI 深入分析</strong> · 离线核对清单与可选模型解读</sub>
    </td>
  </tr>
  <tr>
    <td width="50%" align="center">
      <img src="docs/images/native-history.png" alt="点击容量柱图定位增长分类" width="100%" /><br />
      <sub><strong>容量突降回溯</strong> · 点击柱条追查增长来源</sub>
    </td>
    <td width="50%" align="center">
      <img src="docs/images/native-locks.png" alt="拖入文件或目录查出占用进程" width="100%" /><br />
      <sub><strong>文件占用排查</strong> · 拖入路径即查持有句柄进程</sub>
    </td>
  </tr>
</table>

<details>
<summary>展开查看更多界面（SSD 健康与启动项 · 监听端口）</summary>

<table>
  <tr>
    <td width="50%" align="center">
      <img src="docs/images/native-health.png" alt="SMART 指标与疑似残留启动项" width="100%" /><br />
      <sub><strong>SSD 健康与启动项</strong> · SMART 状态与残留启动项徽章</sub>
    </td>
    <td width="50%" align="center">
      <img src="docs/images/native-ports.png" alt="进程、地址及运行时间" width="100%" /><br />
      <sub><strong>监听端口</strong> · 合并 IPv4/IPv6 与残留后台进程</sub>
    </td>
  </tr>
</table>

</details>

---

## 安全与隐私

| 清理去向 | 适用入口 | 恢复方式与保护说明 |
| --- | --- | --- |
| **DiskKite 回收区** | 大文件、安全清理、重复文件 | 应用内按批次或单文件一键还原，重启后仍可操作 |
| **系统回收站 / 废纸篓** | AI 与 Agent、IDE、工具链、浏览器与通讯、安装包、压缩包、项目清理、Xcode、应用版本、疑似残留、macOS 空间分析与卸载 | 清空回收站前可在系统中恢复；受保护目录、会话历史与激活版本始终锁定 |
| **无损释放本地块** | CoW 去重（APFS / Linux）、iCloud 本地副本释放（macOS） | 保留全部路径或云端文件，仅释放重复或本地数据块 |
| **直接执行**（不经回收站） | Git 工作树、容器镜像、macOS 工具缓存「直接删除」 | 无法从回收站恢复；Git 不用 `--force` 且保留分支，自动保护运行中容器与数据卷 |

- **完全本地、零遥测**：扫描、查重、句柄排查与端口检查全部在本机完成；仅主动检查更新或下载安装包时访问 GitHub。
- **隐私边界清晰**：AI 深入分析与 MCP 默认关闭；AI 摘要不含文件名、路径或文件内容，密钥与对话仅留存当前窗口内存。
- **二次防护**：移入回收区/回收站后仍占空间，确认无误再清空；重要目录可在「偏好设置 → 保护与排除」永久锁定。本地数据存于 `~/.diskkite/` 与 `~/.diskkite-recovery/`。

---

## 下载与安装

前往 **[GitHub Releases](https://github.com/zkevindev/DiskKite/releases/latest)** 下载对应平台最新版（无需 Go 环境，升级自动保留偏好、保护路径与回收区数据）。

```sh
# macOS (Homebrew Cask)
brew tap zkevindev/diskkite https://github.com/zkevindev/DiskKite
brew install --cask zkevindev/diskkite/diskkite
```

| 平台 | 架构 | 启动说明 |
| --- | --- | --- |
| **macOS 15+** | Apple 芯片 (`arm64`) / Intel (`amd64`) | 解压后将 `DiskKite.app` 拖入「应用程序」打开 |
| **Windows** | `x64` / `ARM64` | 运行 `DiskKite.exe`；命令行使用 `DiskKite-cli.exe` |
| **Linux** | `x86_64` / `aarch64` | 解压后运行 `./DiskKite`（需 GTK 3） |

> macOS 为临时签名（未公证），Windows 未签名，首次运行可能出现系统提示；可通过发布页 `SHA256SUMS.txt` 核对，应用内更新自动执行 SHA-256 校验。

<details>
<summary>从源码运行（需要 Go 1.27.3+）</summary>

```sh
git clone https://github.com/zkevindev/DiskKite.git
cd DiskKite
go run .
```

平台依赖与发行打包说明见 [开发文档](docs/development.md)。

</details>

---

## 命令行与只读 MCP

全部 CLI 命令**严格只读**，默认输出 JSON，附加 `--pretty` 输出对齐表格：

```sh
# 空间体检 / 本地 AI 模型与 Agent 占用
DiskKite --checkup --pretty
DiskKite --ai-models --pretty

# 监听端口 / 文件占用进程 / 系统与 SSD SMART 状态
DiskKite --ports --pretty
DiskKite --locks ~/Library/Caches/Example --pretty
DiskKite --status --pretty

# 可用空间低于 20 GiB 时返回退出码 2（适合定时脚本）
DiskKite --warn-below-gib 20 --pretty
```

<details>
<summary>接入本地 AI 客户端（只读 MCP Server 配置）</summary>

在 Claude Code、Cursor 或 Codex 中加入以下配置（默认不启用，仅由客户端按需拉起，严格只读）：

```json
{
  "mcpServers": {
    "diskkite": {
      "command": "/Applications/DiskKite.app/Contents/MacOS/DiskKite",
      "args": ["--mcp"]
    }
  }
}
```

Windows 请将 `command` 替换为 `DiskKite-cli.exe` 路径。

</details>

> 完整 CLI 参数、JSON 字段与 12 个 MCP 工具说明见 [命令行参考](docs/cli.md)。

---

## 文档与反馈

- [使用指南](docs/guide.md) — 识别范围、分级依据、快捷键、恢复流程与常见问题
- [命令行参考](docs/cli.md) — 只读 CLI 参数与 MCP 配置
- [开发与构建](docs/development.md) — Go / MyGo 环境、测试与跨平台打包
- [GitHub Releases](https://github.com/zkevindev/DiskKite/releases) — 版本更新日志与校验文件
- [Issues 反馈](https://github.com/zkevindev/DiskKite/issues) — Bug 报告与功能建议（公开截图前请遮挡隐私路径）

[MIT 许可证](LICENSE)
