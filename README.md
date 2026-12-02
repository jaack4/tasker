<div align="center">

<img src="assets/icon.svg" width="72" height="72" alt="tasker icon">

# tasker

**A fast, keyboard-first, vim-style CLI & TUI todo tracker with day-by-day history.**

[![CI](https://github.com/jaack4/tasker/actions/workflows/ci.yml/badge.svg)](https://github.com/jaack4/tasker/actions/workflows/ci.yml)
[![Go Reference](https://img.shields.io/badge/Go-1.27+-00ADD8?logo=go&logoColor=white)](https://go.dev/)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

</div>

---

`tasker` lives in your terminal and stays out of your way. Organize tasks into color-coded workspaces, prioritize and track what you're actively working on with vim keybindings, and flip back day-by-day through a timeline of everything you've gotten done.

```text
 tasker   Tasks   History [H]                  4 active · ▶ 1 wip · ✓ 3 today · ★ 5d streak
───────────────────────────────────────────────────────────────────────────────────────────
╭─ WORKSPACES ───────╮╭─ Work 3 ──────────────────────────╮╭─ DETAILS ────────────────────╮
│ ◈ All            4 ││ ▸ ▶ P1 Ship v1 release     1h 20m ││ Ship v1 release              │
│ ▸ ● Work         3 ││   ○ P2 Write benchmarks ≡   2h ago││                              │
│   ● Personal     1 ││   ⊘ P3 Fix CI flake         1d ago││ Status     ▶ In Progress     │
│   ● Inbox        0 ││                                   ││ Priority   P1 Urgent         │
│                    ││                                   ││ Workspace  ● Work            │
│ W new workspace    ││                                   ││ Started    Dec 1, 18:40      │
╰────────────────────╯╰───────────────────────────────────╯╰──────────────────────────────╯
 a add · s start · x done · 1-4 prio · S status · m move · c completed · H history · ? help
```

## Features

- **Vim-first interactive TUI** — Modal navigation (`j/k`, `h/l`, `gg/G`, `dd`, `/`, `:`, `?`) built with [Bubble Tea](https://github.com/charmbracelet/bubbletea) and [Lip Gloss](https://github.com/charmbracelet/lipgloss), with 8 built-in adaptive light/dark themes (`T` to live-preview & switch).
- **Day-by-day history (`H`)** — Browse past days with a horizontal calendar ribbon, jump straight between active days (`p`/`n`), filter by workspace (`w`), and toggle between completed wins and full daily activity (`f`).
- **Color-coded workspaces** — Group tasks into flat workspaces (`Inbox` + custom folders with selectable accent colors). Deleting a workspace safely moves its tasks to `Inbox` so history is never lost.
- **Statuses, priorities & durations** — `Todo`, `In Progress`, `Blocked`, `Done`, and `Cancelled`; `P1`–`P4` priorities; multi-line notes; and inline elapsed/completion durations.
- **Quick CLI subcommands** — Add, list, inspect, start, complete, and query daily history straight from your shell, with `--json` output for scripting.
- **Zero-dependency SQLite storage** — Pure-Go SQLite (`modernc.org/sqlite`) with WAL mode and an append-only `task_events` audit log. No C compiler or external server required.

## Installation

### With `go install`

```bash
go install github.com/jaack4/tasker/cmd/tasker@latest
```

### Build from source

```bash
git clone https://github.com/jaack4/tasker.git
cd tasker
make build      # outputs ./tasker
make install    # installs to ~/.local/bin (override with BINDIR=/path)
```

## Usage

Run `tasker` with no arguments to launch the interactive TUI:

```bash
tasker
```

### Quick CLI Commands

```bash
# Capture & update tasks
tasker add "Ship v1 release" -w Work --create-ws -p urgent --start
tasker add "Buy coffee beans" -w Personal --create-ws -p low
tasker ls
tasker ls -w Work -p urgent --json
tasker show 1
tasker start 2
tasker done 1
tasker status 2 blocked
tasker prio 2 high
tasker mv 2 Inbox
tasker edit 2 --title "Write benchmarks" --notes "cover the hot path"
tasker rm 2                      # Permanently deletes the task and its history

# Look back at what you got done
tasker history                   # Today's completed tasks
tasker history yesterday         # Yesterday's completed tasks
tasker history 3d -a             # 3 days ago, including started & created activity
tasker history 2026-11-30 -d 7   # 7-day digest
tasker history today --json      # JSON output

# Manage workspaces
tasker ws list
tasker ws add SideProject
tasker ws rename SideProject Labs
tasker ws rm Labs                # Safely moves tasks back to Inbox
```

## TUI Keybindings

### Navigation & Views

| Keys | Action |
| :--- | :--- |
| `j` / `k` | Move selection down / up |
| `gg` / `G` | Jump to top / bottom |
| `Ctrl+d` / `Ctrl+u` | Scroll half-page down / up |
| `h` / `l` or `Tab` | Switch focus between Workspaces sidebar and Tasks list |
| `H` | Toggle **Tasks** ↔ **History (Day-by-Day)** view |
| `i` | Toggle right-hand Details & Timeline pane |
| `/` | Live search across titles, notes, and workspaces (`Esc` to clear) |
| `:` | Open command bar (`:add`, `:ws`, `:date YYYY-MM-DD\|3d`, `:theme`, `:today`, `:history`, `:q`) |
| `T` | Open interactive theme picker with live preview |
| `B` | Hide / show the Workspaces sidebar (remembered; `h` / `Tab` still peeks it open). Also `:sidebar [show\|hide]` |
| `P` | Toggle **pro mode**: hides every on-screen key hint for a minimal UI (remembered; `?` still shows the cheat sheet). Also `:pro [on\|off]` |
| `L` | Toggle `[Workspace]` badge between left and right side (in `All` / History views) |
| `?` | Toggle keyboard cheat sheet |
| `q` | Quit |

### Tasks & Workspaces

| Keys | Action |
| :--- | :--- |
| `a` / `o` | Add new task (or new workspace when sidebar is focused) |
| `e` / `Enter` | Edit task title, priority, status, workspace, and multi-line notes |
| `s` | Start task (`In Progress`) or pause back to `Todo` |
| `x` / `Space` | Toggle `Done` |
| `b` | Toggle `Blocked` |
| `S` | Open status picker (`t` Todo, `s` In Progress, `b` Blocked, `d` Done, `c` Cancelled) |
| `1` / `2` / `3` / `4` | Set priority (`P1` Urgent, `P2` High, `P3` Medium, `P4` Low) |
| `m` | Move task to another workspace |
| `dd` | Delete selected task or workspace (with confirmation) |
| `c` | Show / hide completed & cancelled tasks |
| `W` | Create a new workspace from anywhere |
| `r` | Rename / recolor workspace (in sidebar) |

### History View (`H`)

| Keys | Action |
| :--- | :--- |
| `h` / `l` or `[` / `]` | Previous / next day |
| `{` / `}` | Jump backward / forward 7 days |
| `p` / `n` or `<` / `>` | Jump to previous / next day with recorded tasks |
| `t` | Jump to Today |
| `f` / `Tab` | Toggle **Completed only** ↔ **All day activity** |
| `w` | Cycle workspace filter |
| `e` / `Enter` | Edit the selected task |
| `dd` | Delete the selected task, removing it from history (with confirmation) |
| `x` / `s` / `1`-`4` | Toggle done / start / set priority on the selected task |

## Themes

`tasker` defaults to a calm **Neutral** palette (quiet monochrome chrome with semantic color accents for statuses, priorities, and workspaces) and ships with 8 built-in adaptive themes:

`neutral` · `amber` · `copper` · `sage` · `glacier` · `rose-pine` · `catppuccin` · `mono`

- Press `T` inside the TUI (or run `:theme`) to live-preview and save a theme.
- Or override via CLI / environment: `tasker --theme amber` or `TASKER_THEME=sage`.

## Configuration & Data Storage

`tasker` stores everything locally in a single SQLite file:

- **macOS:** `~/Library/Application Support/tasker/tasker.db`
- **Linux:** `~/.config/tasker/tasker.db` (via `os.UserConfigDir()`)
- **Override:** set `TASKER_DB=/path/to/tasker.db` or pass `--db /path/to/tasker.db`

## Development

```bash
make test   # Run all unit, store, CLI, and TUI tests
make vet    # Run go vet
make build  # Build local ./tasker binary
```

## License

[MIT](LICENSE)
