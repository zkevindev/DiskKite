<p align="center">
  <img src="docs/images/diskkite.png" width="96" height="96" alt="DiskKite">
</p>

<h1 align="center">DiskKite</h1>

<p align="center"><strong>See where your disk space went, and decide what is worth keeping.</strong></p>

<p align="center">
  macOS · Windows · Linux &nbsp;|&nbsp; 100% Local · No Login · No API Keys
</p>

<p align="center">
  <a href="README.md">简体中文</a> ·
  <a href="#download--install">Download</a> ·
  <a href="#features">Features</a> ·
  <a href="#screenshots">Screenshots</a> ·
  <a href="#safety-model">Safety Model</a> ·
  <a href="#cli">CLI</a> ·
  <a href="docs/cli.md">CLI Docs</a> ·
  <a href="https://github.com/zkevindev/DiskKite/releases">Releases</a>
</p>

**Native UI development branch** · Run `go run .` to launch the MyGo native window. On macOS, `./packaging/preview.sh` builds a separate preview app. It shares local preferences and recovery storage with the stable app. Confirmed actions affect real files and processes.

![Native DiskKite checkup with sample data](docs/images/native.jpg)

The preview covers disk checkups, file and project scans, duplicate review, Git worktrees, storage trends, recovery, system status and listening ports. It currently uses Chinese labels. Run `go run -tags classic .` for the classic interface. The product description, screenshots and downloads below cover the stable v1.28.0 release.

DiskKite is a cross-platform desktop disk space analyzer and safe cleanup utility built for everyday users and developers. Open **Space Checkup** to see reclaimable space across local AI models & agents, containers, developer caches, stale project artifacts, duplicate files, listening local ports, and macOS APFS hidden space.

**Scanning never deletes files automatically.** Every cleanup shows full paths and clear reasoning before confirmation, with tiered safety boundaries.

![DiskKite Space Checkup overview](docs/images/checkup.png)

---

## Download & Install

Download the latest release from [GitHub Releases](https://github.com/zkevindev/DiskKite/releases/latest) (**v1.28.0**, standalone—no Go, Xcode, or Node.js required), or install on macOS via Homebrew:

```sh
# macOS (Homebrew Cask)
brew tap zkevindev/diskkite https://github.com/zkevindev/DiskKite
brew install --cask zkevindev/diskkite/diskkite
```

| Platform | Intel / AMD 64-bit | ARM 64-bit | How to launch |
| --- | --- | --- | --- |
| **macOS 15+** | [Intel Mac][mac-x64] | [Apple Silicon][mac-arm] | Drag `DiskKite.app` into Applications and open |
| **Windows** | [x64][win-x64] | [ARM64][win-arm] | Run `DiskKite.exe` (WebView2 required); CLI uses `DiskKite-cli.exe` |
| **Linux** | [x86_64][linux-x64] | [aarch64][linux-arm] | Run `./DiskKite` (GTK 3 + WebKitGTK 4.1 or 4.0) |

> macOS builds are ad-hoc signed (not notarized) and Windows binaries are unsigned. Verify downloads with [SHA256SUMS.txt][checksums]; in-app updates also verify SHA-256 checksums automatically.

---

## Features

### 1. Space Checkup, Menu Bar & Daily Guard

- **Cleanup recommendations**. Filter by Recommended, Review or Keep. Inspect the evidence behind each decision, including file usage, version matches, archive contents and project references. Protected items stay locked. You choose what to remove.
- **One-Click Space Checkup & Batch Presets**: Parallel read-only scan across 12 storage categories, built-in & custom cleanup presets with **one-click batch review & Trash cleanup**, lifetime reclaimed **Cleanup Ledger**, and sanitized Markdown / JSON report export.
- **Multi-Volume & Per-App Analysis**: Switch between built-in and external drives from the sidebar; inspect via List, Treemap, and File Type ring views with clickable **path breadcrumbs**, session scan cache, and one-click **Protect Folder**; break down macOS apps by bundle, data, shared containers, and logs with safe uninstall.
- **System Status & Safe Maintenance**: Real-time read-only CPU load, memory pressure, battery health/cycles, and user `LaunchAgents`; safe Quick Look cache refresh plus copyable admin maintenance commands.
- **Menu Bar Companion & Scheduled Guard (macOS)**: Live free-space indicator in the menu bar with external volume stats and quick-jump shortcuts (optional close-to-tray); optional `LaunchAgent` daily/weekly snapshots with low-disk and growth-spike alerts.

### 2. Developer & Local AI Tools

Switch across four organized tool groups under **Deep Analysis → All tools**, with built-in search, sorting, and table-header select-all:

- **AI Models & Local Agents**: Scans Ollama (reference-counted shared, exclusive, and orphan blobs), Hugging Face Hub, LM Studio, ModelScope, PyTorch Hub, Whisper, MLX, vLLM, ComfyUI, and Docker Model Runner; audits caches, logs, updater backups, and old runtimes for Codex, Claude Code/Desktop, Cursor Agent, OpenCode, Worktree Desk / T3 Code / Orca, Windsurf, Goose, Continue, Gemini, Antigravity, Kiro, Trae, and MCP / `npx` temp packages—while **strictly locking chat histories, worktrees, databases, and latest runtimes read-only**.
- **Containers & Images**: Connects directly to local Unix sockets (macOS / Linux) or Windows named pipes for OrbStack, Docker Desktop, Colima, Rancher Desktop, and Podman to reclaim build cache, stopped containers, and dangling images while protecting running containers, referenced images, and volumes.
- **Developer Caches & Toolchains**:
  - **Safe Cleanup**: Filter Go, npm, pnpm, Bun, pip, uv, Cargo, and Gradle caches (plus macOS Xcode module cache, CocoaPods, and Homebrew downloads) by 7 / 30 / 90 days into the recoverable Recovery Zone.
  - **Toolchains**: Clean inactive versions of `nvm`/`fnm`/`Volta`, `pyenv`/`uv`/`Conda`, `rustup`, `rbenv`, Go SDK, `mise`/`asdf`, and Homebrew while protecting active versions.
- **Projects, Git Worktrees & IDE / Xcode**:
  - **Project Cleanup**: Find stale `node_modules`, `.next`, `.nuxt`, `.turbo`, `.vite`, `dist`, `.venv`, `Pods`, `.build`, `.dart_tool`, `target`, `build`, and `obj` directories (30 / 90 / 180 days; active source trees protected).
  - **Git Worktrees**: Scan a single repo or an entire multi-repo workspace, see ignored folders blocking removal, prune stale registrations, and remove clean pushed worktrees (no `--force`, branches preserved).
  - **IDE & Xcode**: Clean old JetBrains caches, Playwright / Puppeteer / Electron browsers, VS Code / Cursor / Windsurf orphaned workspaces, Gradle Wrapper dists, Android AVD (read-only), and macOS Xcode `DerivedData` / `Archives` / `DeviceSupport` / Simulator caches.

### 3. Port Management & Everyday Cleanup

- **Local Port Manager**: Search TCP listeners and UDP bindings by port (e.g. `:8080`), name, command, working directory, PID, or address; inspect redacted command lines, reveal project folders in Finder/Explorer, open local HTTP ports directly in the browser, and review full context before confirming process exit (protected and unverified processes remain read-only).
- **Duplicates & CoW Lossless Dedup**: Exact size + SHA-256 duplicate finder with `Space` Quick Look preview; macOS APFS and Linux Btrfs / XFS volumes support Copy-on-Write **lossless deduplication** (`clonefile` / `FICLONE`)—keeping every path intact while freeing duplicate blocks.
- **Large Files, Installers, Archives & Leftovers**: Filter aged large files, leftover `.dmg`/`.pkg`/`.iso`/`.xip` installers (mounted images protected), redundant `.zip`/`.tar.gz`/`.7z` archives with sibling extracted folders, read-only VM disk inspection (`.vmdk`/`.qcow2`/`.vhdx`/`.pvm`/`.utm`), and suspected 30-day-idle app leftovers.
- **Browsers, Messengers & iCloud**: Clean browser/messenger caches and crash logs (chat databases protected); evict macOS iCloud Drive local copies (`brctl evict`) without deleting cloud files.
- **Space Trends & Cross-Platform Hidden Space**: Compare any two historical directory snapshots via **Multi-Snapshot Timeline**, track folder/app/project baselines, and diagnose hidden space read-only across all three platforms—macOS APFS Purgeable / Time Machine snapshots / iOS backups, Windows WSL2 / Docker `.vhdx` bloat & `hiberfil.sys`, and Linux Trash / `/var/log/journal` / CoW snapshots.

### 4. Ergonomics & Controls

- Bilingual English / Simplified Chinese UI, Light / Dark / System theme, Binary (`GiB`) & Decimal (`GB`) units
- Command Palette (`⌘K` / `Ctrl+K`), Settings (`⌘,` / `Ctrl+,`), Quick Look (`Space`), permanent **Protected Paths** whitelist, offline mode toggle, and SHA-256 verified in-app updates

---

## Screenshots

<table>
  <tr>
    <td width="50%">
      <img src="docs/images/ports-en.png" alt="Local Port Manager">
      <p align="center"><sub>Local Port Manager (TCP/UDP search, uptime & confirmed exit)</sub></p>
    </td>
    <td width="50%">
      <img src="docs/images/ai-models.png" alt="AI Models & Local Agents">
      <p align="center"><sub>AI Models & Local Agents (caches reviewable, sessions locked)</sub></p>
    </td>
  </tr>
  <tr>
    <td width="50%">
      <img src="docs/images/space-map.png" alt="Space Map">
      <p align="center"><sub>Space Analysis (Treemap, File Types & external volumes)</sub></p>
    </td>
    <td width="50%">
      <img src="docs/images/health.png" alt="System Status & Maintenance">
      <p align="center"><sub>System Status & Safe Maintenance (CPU / Memory / Battery / LaunchAgents)</sub></p>
    </td>
  </tr>
</table>

<details>
<summary>More screenshots (Deep Analysis menu, Containers, APFS Hidden Space, Git Worktrees, Settings)</summary>
<br>
<table>
  <tr>
    <td width="50%">
      <img src="docs/images/insight-menu.png" alt="Deep Analysis grouped menu">
      <p align="center"><sub>Grouped Deep Analysis menu</sub></p>
    </td>
    <td width="50%">
      <img src="docs/images/containers.png" alt="Containers & Images">
      <p align="center"><sub>Container build caches & dangling images</sub></p>
    </td>
  </tr>
  <tr>
    <td width="50%">
      <img src="docs/images/hidden-space.png" alt="macOS APFS Hidden Space">
      <p align="center"><sub>macOS APFS Hidden Space diagnostics</sub></p>
    </td>
    <td width="50%">
      <img src="docs/images/worktrees.png" alt="Git Worktrees">
      <p align="center"><sub>Git Worktrees & protection details</sub></p>
    </td>
  </tr>
</table>
<p align="center">
  <img src="docs/images/settings.png" width="76%" alt="Settings">
  <br><sub>Settings (language, theme, menu bar, protected paths & offline toggle)</sub>
</p>
</details>

---

## Safety Model

| Destination | Entry Points | Recovery & Protection |
| --- | --- | --- |
| **DiskKite Recovery Zone** | Large Files, Safe Cleanup, Duplicates | Batch or per-file restore inside the app across restarts |
| **System Trash / Recycle Bin** | AI & Agents, IDE & Browsers, Toolchains, App Caches, Installers, Archives, Projects, Xcode, Leftovers, macOS App Uninstall & Space Analysis | Restore from OS Trash before emptying; protected paths, chat histories & active versions stay locked |
| **Local-Block Release** | APFS Lossless Dedup (macOS), iCloud Local Eviction (macOS) | Keeps all paths or cloud files intact; frees duplicate/local blocks only |
| **Direct Execution** (no Trash) | Git Worktrees, Containers & Images, macOS Tool Caches direct delete | Cannot be restored from Trash; Git preserves branches without `--force`; running containers & volumes are protected |

- Files moved to the Recovery Zone or OS Trash still occupy space until you empty the OS Trash.
- Add critical folders to **Settings → Protected Paths** to lock them across cleanup views.

---

## CLI

All CLI flags are **strictly read-only**, outputting JSON by default or aligned terminal tables with `--pretty`:

```sh
# Parallel Space Checkup summary
DiskKite --checkup --pretty

# Inspect local AI models & agents / listening ports
DiskKite --ai-models --pretty
DiskKite --ports --pretty

# Exit with code 2 if free space on the main volume is below 20 GiB
DiskKite --warn-below-gib 20 --pretty
```

> On macOS, invoke `/Applications/DiskKite.app/Contents/MacOS/DiskKite`; on Windows, use `DiskKite-cli.exe`. See [docs/cli.md](docs/cli.md) for the full command reference.

---

## Privacy & Local Data

- **100% Local**: Scanning, hashing, port inspection, and local container socket queries run entirely on your machine. No telemetry, no file paths or contents leave your device.
- **Minimal Optional Network**: Only used to check GitHub Releases for newer versions (and SHA-256 verified downloads when you click update). Disable in **Settings → Privacy & Network** for 100% offline use.
- **Transparent Local Storage**: Settings, cleanup ledger (`ledger.jsonl`), snapshots, and recovery manifests live in `~/.diskkite/` and `~/.diskkite-recovery/` and can be revealed or cleared anytime.

---

## Docs & Feedback

- [User Guide (Chinese)](docs/guide.md) — Scope, rules, recovery workflows, and FAQ
- [CLI Reference (Chinese)](docs/cli.md) — Read-only flags and JSON report schema
- [Build from Source (Chinese)](docs/development.md) — Go / MyGo setup, tests, and release packaging
- [Issues & Feedback](https://github.com/zkevindev/DiskKite/issues) — Report bugs or suggest features

[mac-arm]: https://github.com/zkevindev/DiskKite/releases/download/v1.28.0/DiskKite-1.28.0-macos-arm64.zip
[mac-x64]: https://github.com/zkevindev/DiskKite/releases/download/v1.28.0/DiskKite-1.28.0-macos-amd64.zip
[win-arm]: https://github.com/zkevindev/DiskKite/releases/download/v1.28.0/DiskKite-1.28.0-windows-arm64.zip
[win-x64]: https://github.com/zkevindev/DiskKite/releases/download/v1.28.0/DiskKite-1.28.0-windows-amd64.zip
[linux-arm]: https://github.com/zkevindev/DiskKite/releases/download/v1.28.0/DiskKite-1.28.0-linux-arm64.tar.gz
[linux-x64]: https://github.com/zkevindev/DiskKite/releases/download/v1.28.0/DiskKite-1.28.0-linux-amd64.tar.gz
[checksums]: https://github.com/zkevindev/DiskKite/releases/download/v1.28.0/SHA256SUMS.txt
