[返回 DiskKite 首页](../README.md) · [使用指南](guide.md)

# 命令行参考

DiskKite 的命令行只读，适合在终端检查目录或把结果交给脚本处理。每次选择一条主命令。报告以 JSON 写入标准输出，部分报告包含本机路径，分享前请检查并脱敏。时间戳使用 Unix 毫秒，0 表示没有记录。

## 运行第一条命令

以下命令列出当前目录及子目录中，实际占用至少 100 MiB 的文件。可将 `.` 换成目标目录，含空格的路径请用引号括起。

**macOS** · 假设已经将应用放入「应用程序」。

```sh
/Applications/DiskKite.app/Contents/MacOS/DiskKite --large . --min-mib 100
```

**Windows** · 在解压目录打开 PowerShell，使用带 `-cli` 后缀的程序。

```powershell
.\DiskKite-cli.exe --large . --min-mib 100
```

**Linux** · 在解压目录运行。

```sh
./DiskKite --large . --min-mib 100
```

## 命令一览

### 空间体检与通用分析

| 主命令 | 返回内容 |
| --- | --- |
| `--checkup` | 一键并行体检，汇总各类可释放空间、回收区与隐形空间，不含文件路径（支持 `--pretty`） |
| `--analyze <目录>` | 指定目录下各项的占用、最近修改时间和递归文件类型汇总 |
| `--apps` | 列出可分析的应用名称和路径 |
| `--app <名称或路径>` | 单个应用及关联位置的占用 |
| `--large <目录>` | 大文件汇总和最大 500 项，默认阈值 100 MiB |
| `--duplicates <目录>` | 重复文件分组、建议保留项和副本逻辑大小，默认阈值 10 MiB |
| `--hidden-space` | 只读诊断 macOS APFS 可清除空间、本地快照、iOS 备份与废纸篓占用 |
| `--residuals` | 当前平台的疑似卸载残留，仅供核实 |
| `--app-versions` | macOS 应用版本、测试通道、重复安装和更新备份（支持 `--pretty`） |
| `--recovery` | 汇总回收区占用、来源、存放满 30 天的文件和异常，不含文件路径 |

### 开发者与本地 AI 生态

| 主命令 | 返回内容 |
| --- | --- |
| `--ai-models` | 列出本机 AI 模型（Ollama/HF/LM Studio/ModelScope）与本地 Agent（Codex/Claude/Cursor/OpenCode 等）占用（支持 `--pretty`） |
| `--ide-caches` | 列出本机 JetBrains、Playwright/Puppeteer/Electron、编辑器与 Gradle/Android 缓存（支持 `--pretty`） |
| `--toolchains` | 列出 nvm/fnm/Volta、pyenv/uv/Conda、rustup、rbenv、Go SDK、mise/asdf 与 Homebrew 旧版本（支持 `--pretty`） |
| `--containers` | 列出本机容器引擎的构建缓存、容器和镜像占用 |
| `--xcode` | 列出 macOS Xcode 衍生数据、归档、设备符号和模拟器缓存 |
| `--projects <目录>` | 查找项目依赖和构建产物，按 30 天未修改评估，包含完整路径 |
| `--worktrees <目录>` | 列出单个仓库或整个工作区的 Git 工作树、忽略目录明细和保留原因 |
| `--developer` | 按开发工具汇总已识别占用和三档未修改时长下的候选文件，不含路径（支持 `--pretty`） |
| `--scan` | 当前平台已识别的缓存及磁盘容量，始终返回 `readOnly: true`，省略清理 ID |

### 日常整理、端口与系统状态

| 主命令 | 返回内容 |
| --- | --- |
| `--app-caches` | 列出浏览器缓存、通讯软件缓存、用户日志/崩溃报告与 iCloud Drive 本地大副本（支持 `--pretty`） |
| `--installers` | 列出下载、桌面与文稿目录中的遗留 `.dmg`/`.pkg`/`.iso`/`.xip` 等安装包（支持 `--pretty`） |
| `--archives` | 列出已存在同名解压目录的冗余压缩包与大型虚拟机磁盘镜像（支持 `--pretty`） |
| `--ports` | 查看本机 TCP 监听与 UDP 绑定、进程、启动时间和运行时长（支持 `--pretty`） |
| `--locks <路径>` | 排查占用指定文件或目录的本机进程句柄（支持 `--pretty`） |
| `--status` | 输出实时系统健康状态（CPU、内存压力、磁盘容量、SSD SMART 健康、电池健康与用户 LaunchAgents 残留状态，支持 `--pretty`） |

### 历史趋势、预警与 MCP

| 主命令 | 返回内容 |
| --- | --- |
| `--history` | 读取已有的容量记录与分类变化归因，不新增记录（支持 `--pretty`） |
| `--growth <范围>` | 对比界面中已记录的 `folders`、`apps` 或 `projects` 基准，不更新基准 |
| `--ledger` | 输出 `~/.diskkite/ledger.jsonl` 中的清理历史账单与累计释放空间 |
| `--guard` | 记录一次轻量空间快照并检查低空间（`--low-gib`）与异常增长（`--spike-gib`）阈值 |
| `--warn-below-gib <N>` | 检查主卷可用空间是否低于 `N` GiB，低于时返回退出码 `2`（可单独使用或搭配体检/状态） |
| `--mcp` | 以只读本地 MCP Server（stdio JSON-RPC 2.0）模式运行，供 Claude Code / Cursor / Codex 等 AI 客户端查询 |
| `--pretty` | 搭配上述命令使用，以终端友好的对齐表格输出代替 JSON |

`--min-mib` 和 `--exclude` 只能搭配 `--large` 或 `--duplicates`。前者取正整数，后者可以重复传入。命令行只应用本次传入的自定义规则，不读取图形界面里保存的排除列表。

## 常用示例

以下示例使用 Linux 可执行文件。其他系统将 `./DiskKite` 换成上面的程序路径即可。

```sh
# 只列出当前目录的一级明细，大小包含各自的子目录
./DiskKite --analyze .

# 查找至少 10 MiB 的重复文件，跳过依赖目录和压缩包
./DiskKite --duplicates . --min-mib 10 --exclude node_modules --exclude "*.zip"

# 查看应用列表，再将 Code 换成本机返回的名称
./DiskKite --apps
./DiskKite --app "Code"

# 读取图形界面手动记录的容量变化
./DiskKite --history
```

遇到同名应用，请使用 `--apps` 返回的完整 `path`。通配符请用引号包住，避免被命令行解释器提前展开。[排除规则示例](guide.md#大文件与排除规则)

## 如何对比占用变化

先在[空间趋势](guide.md#空间趋势)中记录相应范围的基准。命令会重新统计当时选择的范围，且不会写入新的记录。

```sh
./DiskKite --growth folders
./DiskKite --growth apps
./DiskKite --growth projects
```

`at` 是基准时间，`comparedAt` 是本次统计时间。`before` 和 `bytes` 分别表示基准和本次占用。`items` 按有符号的 `delta` 从大到小排列，单位为字节。`state` 的值为 `new`（新增）、`up`（增长）、`down`（减少）、`same`（不变）或 `missing`（原路径未见）。报告含绝对路径。没有对应基准或无法完整读取时，命令以非零状态退出。

## 如何检查 Git 工作树

在本地仓库根目录或包含多个仓库的代码工作区运行 `./DiskKite --worktrees .`。传入工作区时会自动扫描子仓库并汇总存在附加工作树的仓库。`items` 中的 `path`、`branch`、`head`、`detail` 分别为工作树路径、分支（或分离 HEAD）、提交以及导致受保护的忽略/未跟踪目录明细。`prunable` 标记目录已缺失的失效登记。

`eligible` 和 `reason` 表示是否可以进一步核对以及原因。`eligibleBytes` 仅汇总符合初筛条件的占用。命令不会获取远端数据或返回操作凭据。只有图形界面可以[手动确认移除工作树](guide.md#git-工作树)。

## 如何检查本地 AI 模型、Xcode、容器与隐形空间

- `./DiskKite --checkup`：只读并行汇总开发缓存、容器、AI 模型、Xcode、疑似残留、回收区与隐形空间，不含文件路径或操作凭据。
- `./DiskKite --ai-models`：列出本地模型（Ollama 含 `bytes`/`exclusiveBytes` 及未引用块、Hugging Face Hub、LM Studio、ModelScope、PyTorch Hub、Whisper）以及本地 Agent（Codex、Claude Code/Desktop、Cursor Agent、OpenCode、Worktree Desk/T3 Code/Orca、Gemini、Antigravity、Kiro、Trae 等）的可清缓存与只读数据，支持 `--pretty`，不含操作凭据。
- `./DiskKite --ide-caches`：列出 JetBrains 旧版缓存、Playwright / Puppeteer / Electron 测试浏览器、VS Code / Cursor / Windsurf 缓存与孤立工作区、Gradle Wrapper 与 Android 缓存/AVD。
- `./DiskKite --xcode`：在 macOS 上按 30 天未修改阈值评估 `DerivedData`、`Archives`、`DeviceSupport` 和 `CoreSimulator` 缓存。
- `./DiskKite --containers`：检测本机容器引擎套接字（OrbStack、Docker Desktop、Colima、Rancher Desktop、Podman）并只读汇总构建缓存、容器和镜像状态。
- `./DiskKite --hidden-space`：在 macOS 上只读输出 APFS 可清除空间（`purgeableBytes`）、Time Machine 本地快照列表、iOS 备份与废纸篓/回收区占用。

## 如何核对应用副本

在 macOS 上运行 `./DiskKite --app-versions --pretty` 查看分级、来源、版本、大小、路径、原因及保留位置。省略 `--pretty` 输出 JSON。报告的 `scanned` 是已检查数量，`items` 只列相关记录，`warnings` 和 `skipped` 提示覆盖限制。每条记录用 `level`、`reason` 说明建议，`keeper` 指向对照安装。签名团队、代码指纹和最近使用时间可能缺失。

`eligible` 表示可以在原生界面手动核对，`eligibleBytes` 包含需人工确认的副本。命令行只读，始终省略操作 ID，无法移除程序包。

## 如何排查文件占用（`--locks`）

当缓存、目录或外接卷因被进程占用而无法清理时，可运行只读命令排查持有句柄的进程：

```sh
./DiskKite --locks ~/Library/Caches/Example --pretty
```

报告包含 `readOnly: true`、`target`、`isDir`、`count` 与 `holders`（`pid`、`process`、`mode`、`fd`、`filePath`、`executable`、`command`）。命令参数同样经过敏感字段与 URL 凭据脱敏。在桌面端也可以直接将文件或文件夹拖入 DiskKite 窗口触发排查。

## 只读本地 MCP Server（`--mcp`）

DiskKite 默认不启动 MCP 服务。需要让本机 Claude Code、Cursor、Codex 等 AI 客户端直接查询磁盘空间、文件占用或容量突降原因时，可将其配置为 stdio MCP Server（仅只读，绝不返回删除凭据或自动删文件）：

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

Windows 请将 `command` 替换为 `DiskKite-cli.exe` 路径。内置 12 个只读工具：`disk_checkup`、`analyze_path`、`find_large_files`、`find_duplicates`、`inspect_file_locks`、`list_ai_models`、`list_ports`、`list_worktrees`、`hidden_space`、`space_history`、`system_health`、`list_app_versions`。

## 如何查看容量历史与系统状态（`--history`、`--status`）

- `./DiskKite --history --pretty`：读取 `~/.diskkite/space.json` 中已保存的容量记录（不新增记录），输出每次读数的可用空间变化量；当相邻记录包含体检分类或守护目录摘要时，会直接列出增长最多的前两项来源。
- `./DiskKite --status --pretty`：只读输出 CPU、内存压力、主卷容量、电池健康、**主磁盘 SMART 状态**（macOS 免提权解析 `diskutil` NVMe SMART 的健康状态、损耗百分比、累计写入 TBW 与温度；Linux 读取 `sysfs` 设备信息）以及用户级 `LaunchAgents` 数量与疑似残留（目标程序缺失或位于废纸篓）计数。

## 如何查看本机端口

`./DiskKite --ports --pretty` 显示端口、PID、进程名、本地启动时间、运行时长、操作权限以及进程上下文（工作目录与脱敏启动命令）。Windows 请使用 `DiskKite-cli.exe`。

`./DiskKite --ports` 的 JSON 报告包含 `readOnly: true` 和 `items`。每个端点的 `startedAt` 是进程启动的 Unix 毫秒时间戳，`uptimeSeconds` 是扫描时的已运行秒数，`startedAt` 为 0 表示无法读取时间。在 macOS 和 Linux 上，可读取时还会包含 `cwd`（进程工作目录）和 `command`（已自动脱敏敏感参数与 URL 凭据的精简命令）。`protected` 表示图形界面是否限制操作。命令行不返回操作凭据，也无法结束进程。

## 如何解读项目目录

运行 `./DiskKite --projects .` 可以检查当前工作目录。`bytes` 是发现的产物目录占用，`eligibleBytes` 是符合 30 天筛选和识别规则的部分。`warnings` 非零时结果可能不完整。

`items` 中的 `project` 和 `path` 分别是项目和产物的绝对路径。`projectAt` 和 `modifiedAt` 分别表示项目和产物的最近修改时间。`kind` 表示项目类型，`eligible` 和 `reason` 说明能否进一步核对及原因。命令行始终返回 `readOnly: true`，不生成移动凭据。[查看项目清理规则](guide.md#项目清理)

## 如何解读开发工具缓存

运行 `./DiskKite --developer`。macOS 安装版可运行 `/Applications/DiskKite.app/Contents/MacOS/DiskKite --developer`。Windows 使用 `.\DiskKite-cli.exe --developer`。

`groups` 按工具列出 `recognized`（符合规则的占用）、`modifiedAt`（最近修改时间）和 `eligible`。在 `eligible` 中，`"7"`、`"30"`、`"90"` 各自提供 `count` 与 `bytes`，表示至少相应天数未修改的候选项。三个范围互相包含，请勿相加。

范围与「安全清理」一致。`--scan` 对应首页「工具缓存」或「缓存统计」，范围和保留规则不同。两个命令均不会移动文件。

## 如何解读回收区占用

`./DiskKite --recovery` 只读统计，不创建回收区，不返回操作标识。回收区为空时，数量和字节数均为 0。

| 字段 | 含义 |
| --- | --- |
| `allocatedBytes` | 回收区目录可统计的磁盘分配字节数，包括清单和无法核实的文件 |
| `tracked`、`batches` | 可核实文件的数量和占用，以及包含这些文件的批次数 |
| `sources` | 按大文件（`large`）、重复文件（`duplicate`）和工具缓存（`store`）分组，仅列出有文件的来源 |
| `thirtyDays`、`cutoff` | 移入时间不晚于扫描前 30 × 24 小时的可核实文件数量和占用，以及对应的截止时间 |
| `warnings`、`problems` | 警告总数和各类问题的次数。同一位置可能有多项问题，无法读取时总占用可能偏低 |

## 如何解读目录分析

`--analyze` 的 `items` 列出当前层级各项，按已分配空间从大到小排列。文件夹大小包含其子树。`fileTypes` 覆盖全部子目录，每个分类包含 `kind`、文件数 `count`、占用字节数 `bytes` 和 `largest`。后者最多返回 10 个文件的完整路径、大小和修改时间。分类依据是文件扩展名。

`directoryBytes` 单独统计目录本身占用的空间。它与所有分类字节数相加等于报告的 `bytes`。没有普通文件时会省略 `fileTypes`，目录自身占用为零时会省略 `directoryBytes`。分享报告时请留意嵌套路径。

## 如何解读查重结果

- `count` 是全部匹配组数，`groups` 最多返回 200 组。每组中的 `count` 是实际份数，`copies` 最多返回 50 条路径。
- `size` 是单个文件的逻辑字节数。`extraBytes` 按每组只保留一份计算，磁盘实际释放量可能更小。
- `recommended` 标记建议保留的文件。命令行不返回可用于执行移动的凭据。请在图形界面重新扫描、核对并确认。
- `warnings` 大于 0 时存在未能完整核实的项目。请先检查访问权限、文件是否已变化和扫描目录是否可用。

## 如何解读清理建议

开发工具组、IDE、应用和 Agent 缓存可带有 `status` 和 `impact`。状态包含 `ready`（可直接清理）、`quit`（退出后重扫）、`review`（需核对）和 `unknown`（运行状态未知）。`impact` 提示重新下载、编译或日志丢失等影响。保护项可能省略状态，请以 `level`、`eligible` 和 `reason` 为准。开发工具组的 `level` 只适用于候选量，近期更新的部分仍保留。

`--checkup` 的总览和分类提供三个字节数。支持分级的明细通过 `level` 表示建议，`reason` 说明判断依据。只读报告不会授权删除。

| 界面 | 明细值 | 汇总字段 | 含义 |
| --- | --- | --- | --- |
| 推荐清理 | `recommended` | `recommendedBytes` | 找到可核对的清理依据，仍需手动确认 |
| 需人工确认 | `review` | `reviewBytes` | 证据不完整或存在用途差异，请检查路径和用途 |
| 建议保留 | `keep` | `keepBytes` | 已锁定，不参与清理 |

`actionableBytes` 等于前两项之和。保留项可能包含模型、历史记录和恢复数据。体检展示的占用不等于最终释放量。

- 占用检测受当前用户权限和操作系统限制。未能核实占用时不会据此推荐清理。
- macOS 依据文件名与应用目录中的名称匹配，并尽可能比较版本号。不会挂载镜像检查包内内容。名称匹配可能误判，尤其应核对未标明版本的安装包。更新缓存比较仅适用于已识别的布局。
- ZIP、TAR.GZ、TGZ 和 TAR.BZ2 校验最多处理 10,000 个条目和 1 GiB 解压内容，只在本地流式读取。对比同名目录中普通文件的内容和份数，不比较文件名、目录结构、权限和 Finder 元数据。保留原始结构有价值时请留存压缩包。
- 工具链检查覆盖常用代码目录和当前选择的项目目录。会检查部分版本文件，如 `.nvmrc`、`.tool-versions` 和 `go.mod`。扫描有深度与数量限制，其他磁盘、非标准目录及动态版本依赖可能遗漏。

## 空间估算

- `--checkup` 的 `safe` 分类通过 `recentCaches` 单列近 7 天更新的缓存，按大小降序排列。它们已包含在该分类的总占用内，不计入可核对释放或隐形空间。`--developer` 的每组 `recentBytes` 使用同一口径。
- `--containers` 的镜像汇总优先使用各引擎的 `ImageUsage`。单个镜像的 `bytes` 仅统计独占层，共享信息未知时按零估算。引擎可能在多个镜像同时删除后回收共享层，故汇总与勾选项之和可能不同。
- `--ai-models` 将 Codex 可视化作品和 OpenCode 恢复快照归为只读的 `agent-data`，不计入清理候选。

## 项目引用与版本保护

在「设置 → 项目引用目录」里可以加入最多 12 个额外代码目录，支持挂载的外接卷。路径仅存于本机 `~/.diskkite/project-roots.json`，桌面与命令行共用。移除设置只会停止额外扫描，不会删除目录。单个根目录最多检查 120,000 个条目和 5,000 份配置（单份最多 256 KiB），跳过链接目录、依赖、构建目录以及多数隐藏目录。未挂载、超过限制、权限受限或配置异常时可能漏检。项目中的动态变量与构建脚本不会被执行。

- 工具链检查读取 `rustup` 的覆盖配置，并结合 `pyvenv.cfg` 和解释器链接检查 Python 依赖。
- 镜像检查识别 Dockerfile、Compose、CI YAML 中的静态引用，以及常见 Docker 和 Podman 命令中的显式版本。已引用或多标签镜像锁定，按 ID 去重。存在额外保护时可回收估计不超过可选镜像的独占层合计。操作前复查标签和容器引用。
- Cursor 按 CachedData 的提交标识区分当前版本与其他版本。无法确定当前版本时锁定。Playwright 根据本机客户端清单及版本覆盖值保护对应的浏览器和 FFmpeg。
- macOS 单列 Gemini 更新镜像，比较应用标识、安装版本、更新目录版本和挂载状态。其余缓存不能随镜像一起选中。更新目录的版本号不等于对包内容的完整验证。
