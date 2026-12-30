<p align="center">
  <img src="docs/images/diskkite.png" width="96" height="96" alt="DiskKite">
</p>

<h1 align="center">DiskKite</h1>

<p align="center"><strong>See where your disk space went, and decide what is worth keeping.</strong></p>

<p align="center">
  <a href="https://zkevindev.github.io/DiskKite/"><strong>Website (中文)</strong></a> &nbsp;·&nbsp;
  <a href="https://zkevindev.github.io/DiskKite/product/DiskKite.mp4">Watch 40s Demo</a> &nbsp;·&nbsp;
  <a href="https://github.com/zkevindev/DiskKite/releases/latest"><strong>Download Latest</strong></a>
</p>

<p align="center">
  <a href="https://awesomemygo.dev/apps/diskkite"><img src="https://awesomemygo.dev/badge.svg" alt="Listed on Awesome MyGo"></a>
</p>

<p align="center">
  <a href="README.md">简体中文</a> ·
  <a href="#features">Features</a> ·
  <a href="#screenshots">Screenshots</a> ·
  <a href="#safety--privacy">Safety & Privacy</a> ·
  <a href="#download--install">Download</a> ·
  <a href="#cli--read-only-mcp">CLI / MCP</a> ·
  <a href="docs/cli.md">CLI Docs</a> ·
  <a href="https://github.com/zkevindev/DiskKite/releases">Changelog</a>
</p>

![DiskKite native Checkup showing suggested items, items to review and items to keep](docs/images/native-en.jpg)

## Why DiskKite?

- **Built for developers & local AI**: Understands Ollama / HF models, Claude Code / Cursor / Codex caches, Docker, Xcode, Git worktrees and build outputs—while **keeping chat histories and active versions strictly locked**.
- **Zero-surprise safety model**: **Nothing is pre-selected or deleted automatically**. Every item explains rebuild/re-download impact, and a built-in Recovery Zone restores moved files in one click.
- **Fast, lightweight native UI**: Pure Go + [MyGo](https://github.com/egoist/mygo) GPU-rendered desktop app (~**15 MB** binary across macOS, Windows and Linux), with zero Electron overhead.
- **GUI, CLI & read-only MCP**: Every CLI command is strictly read-only, plus an opt-in local MCP server so AI assistants can diagnose storage issues while you confirm cleanup in the app.

---

## Features

| Area | What DiskKite Does |
| --- | --- |
| **Guided Checkup** | Parallel scan graded into **Suggested**, **Review** and **Keep** with rebuild/redownload cost hints, custom presets and Markdown/JSON export |
| **Visual Space Explorer** | Drill down by folder, app or volume with treemap **Space Map** and **File Types** donut; large files & SHA-256 duplicates with **CoW lossless deduplication** (APFS / Linux) |
| **Dev & Local AI Cleanup** | Stale `node_modules` / `.venv` / `target` / `build`, Git worktrees, Docker / OrbStack / Colima / Podman, toolchains, IDE / Playwright caches, local LLMs and agent caches |
| **Everyday & macOS Tools** | Browser/messenger caches, leftover `.dmg`/`.pkg` installers and unpacked archives; macOS adds Xcode, iCloud local eviction, app uninstall and **app version / duplicate bundle comparison** |
| **Drop Attribution & Locks** | Click any bar in Capacity History (amber flags >1 GiB drops) to see which categories grew; **drop any locked file/folder onto the window to find holding processes**; listening ports & macOS trashed-app residual listeners |
| **SSD Health & Startup** | Read-only internal **SSD SMART status, wear %, TBW written and temperature**; flags macOS `LaunchAgents` whose target binary is missing or in Trash |
| **Optional AI Insights** | Offline cleanup plans from your target GiB, or connect Ollama / LM Studio / Chat Completions to discuss recovery costs with a full sanitized payload preview |

---

## Screenshots

Unified light-theme native UI previews with sample data (shown in Chinese). Click any image to enlarge.

<table>
  <tr>
    <td width="50%" align="center">
      <img src="docs/images/native-map.png" alt="Directory sizes" width="100%" /><br />
      <sub><strong>Space map</strong> · Spot large directories at a glance</sub>
    </td>
    <td width="50%" align="center">
      <img src="docs/images/native-advisor.png" alt="Cleanup goals, guidance and trends" width="100%" /><br />
      <sub><strong>AI insights</strong> · Offline plans & optional model Q&amp;A</sub>
    </td>
  </tr>
  <tr>
    <td width="50%" align="center">
      <img src="docs/images/native-history.png" alt="Click capacity bars to trace growing categories" width="100%" /><br />
      <sub><strong>Capacity drop attribution</strong> · Click any bar to see what grew</sub>
    </td>
    <td width="50%" align="center">
      <img src="docs/images/native-locks.png" alt="Drop locked files or folders to find holding processes" width="100%" /><br />
      <sub><strong>File lock inspector</strong> · Drop a path to see holding processes</sub>
    </td>
  </tr>
</table>

<details>
<summary>More screenshots (SSD SMART &amp; LaunchAgents · Listening ports)</summary>

<table>
  <tr>
    <td width="50%" align="center">
      <img src="docs/images/native-health.png" alt="SMART metrics and leftover LaunchAgent badges" width="100%" /><br />
      <sub><strong>SSD SMART &amp; LaunchAgents</strong> · Drive health &amp; leftover badges</sub>
    </td>
    <td width="50%" align="center">
      <img src="docs/images/native-ports.png" alt="Port owners and uptime" width="100%" /><br />
      <sub><strong>Listening ports</strong> · Grouped IPv4/IPv6 &amp; residual services</sub>
    </td>
  </tr>
</table>

</details>

---

## Safety & Privacy

| Destination | Entry Points | Recovery & Protection |
| --- | --- | --- |
| **DiskKite Recovery Zone** | Large Files, Safe Cleanup, Duplicates | Batch or per-file restore inside the app across restarts |
| **System Trash / Recycle Bin** | AI & Agents, IDEs, Toolchains, Browsers & Chat, Installers, Archives, Projects, Xcode, App Versions, Leftovers, macOS Space Analysis & Uninstall | Restore from OS Trash before emptying; protected paths, chat histories & active versions stay locked |
| **Local-Block Release** | CoW deduplication (APFS / Linux), iCloud Local Eviction (macOS) | Keeps all paths or cloud files intact; frees duplicate or local blocks only |
| **Direct Execution** (no Trash) | Git Worktrees, Containers & Images, macOS Tool Caches direct delete | Cannot be restored from Trash; Git preserves branches without `--force`; running containers & volumes are protected |

- **100% local, zero telemetry**: All scanning, hashing, handle lookup and port inspection run locally; GitHub is contacted only when checking or downloading releases.
- **Strict AI & MCP privacy**: Both are off by default. In-app AI sends only aggregate category stats (no paths, filenames or contents), confirms remote calls, and keeps keys/chats in window memory only.
- **Reversible by default**: Files moved to the Recovery Zone or OS Trash still use space until you empty Trash. Lock critical folders in **Preferences → Protection**. Local data lives in `~/.diskkite/` and `~/.diskkite-recovery/`.

---

## Download & Install

Download the latest build for your platform from **[GitHub Releases](https://github.com/zkevindev/DiskKite/releases/latest)** (no Go required; upgrades keep preferences, protected paths and recovery data).

```sh
# macOS (Homebrew Cask)
brew tap zkevindev/diskkite https://github.com/zkevindev/DiskKite
brew install --cask zkevindev/diskkite/diskkite
```

| Platform | Architectures | How to launch |
| --- | --- | --- |
| **macOS 15+** | Apple Silicon (`arm64`) / Intel (`amd64`) | Unzip and drag `DiskKite.app` into Applications |
| **Windows** | `x64` / `ARM64` | Run `DiskKite.exe` for the desktop app or `DiskKite-cli.exe` for the CLI |
| **Linux** | `x86_64` / `aarch64` | Extract and run `./DiskKite` (GTK 3 required) |

> macOS builds are ad-hoc signed (not notarized) and Windows binaries are unsigned. Verify downloads with `SHA256SUMS.txt` on the release page; in-app updates verify SHA-256 automatically. Switch language in **偏好设置 → 外观与扫描 → English**.

<details>
<summary>Build from source (Go 1.27.3+)</summary>

```sh
git clone https://github.com/zkevindev/DiskKite.git
cd DiskKite
go run .
```

See the [build guide](docs/development.md) for platform dependencies and release packaging.

</details>

---

## CLI & Read-Only MCP

All CLI commands are **strictly read-only**, outputting JSON by default or aligned tables with `--pretty`:

```sh
# Space Checkup / local AI models & agents
DiskKite --checkup --pretty
DiskKite --ai-models --pretty

# Listening ports / open file handles / system & SSD SMART health
DiskKite --ports --pretty
DiskKite --locks ~/Library/Caches/Example --pretty
DiskKite --status --pretty

# Exit with code 2 if free space on the main volume is below 20 GiB
DiskKite --warn-below-gib 20 --pretty
```

<details>
<summary>Connect a local AI client (read-only MCP server)</summary>

Add the following to Claude Code, Cursor or Codex (disabled by default; launched on demand in strictly read-only mode):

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

On Windows, set `command` to the path of `DiskKite-cli.exe`.

</details>

> See [docs/cli.md](docs/cli.md) for the full CLI reference, JSON schemas and all 12 MCP tools.

---

## Docs & Feedback

- [User Guide (Chinese)](docs/guide.md) — Scope, grading rules, shortcuts, recovery workflows and FAQ
- [CLI Reference (Chinese)](docs/cli.md) — Read-only CLI flags and MCP setup
- [Build from Source (Chinese)](docs/development.md) — Go / MyGo setup, tests and cross-platform packaging
- [GitHub Releases](https://github.com/zkevindev/DiskKite/releases) — Version changelog and checksums
- [Issues & Feedback](https://github.com/zkevindev/DiskKite/issues) — Bug reports and feature requests

[MIT License](LICENSE)
