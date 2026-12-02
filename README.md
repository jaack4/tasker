<img src="assets/icon.svg" width="64" height="64" alt="">

# tasker

A fast, keyboard-first, vim-style CLI & TUI todo tracker written in Go (`Bubble Tea` + `Lip Gloss` + pure-Go SQLite) with workspaces, priorities, statuses, and a day-by-day history view to look back on everything you've gotten done.

## Quick Start

```bash
# Build local binary
go build -o tasker ./cmd/tasker

# Or install to $GOPATH/bin
go install ./cmd/tasker

# Launch the interactive TUI
./tasker
```

Data is stored locally in SQLite (`~/Library/Application Support/tasker/tasker-go.db` on macOS, or `$XDG_CONFIG_HOME/tasker/tasker-go.db` on Linux) so it won't collide with other implementations. Override with `--db <path>` or `TASKER_DB`.

## Features

- **Workspaces (folders):** Organize tasks into `Inbox` and custom color-coded workspaces, with `All` overview and live active counts.
- **Priorities & Statuses:** `P1` Urgent, `P2` High, `P3` Medium, `P4` Low · `Todo`, `In Progress`, `Blocked`, `Done`, `Cancelled`.
- **Day-by-Day History View (`H`):** Interactive calendar strip with completion counts, daily accomplishments list, toggleable full-day activity log, workspace filter, streak counter, and single-key jumps between active days (`p`/`n`) and weeks (`{`/`}`).
- **Append-Only Event Timeline:** Every creation, start, completion, reopen, move, and priority change is recorded, so historical days stay accurate even if you reopen or edit a task later.
- **Instant CLI Subcommands:** Add, start, complete, list, and inspect history directly from your shell (with `--json` support).

## TUI Vim Keybindings

### Navigation
| Key | Action |
| :--- | :--- |
| `j` / `k`, `↓` / `↑` | Move down / up |
| `gg` / `G` | Jump to top / bottom |
| `Ctrl+d` / `Ctrl+u` | Half-page down / up |
| `h` / `l` or `Tab` | Switch between Workspaces sidebar and Tasks pane |
| `i` | Toggle right-hand Details & Timeline pane |
| `/` | Live search |
| `:` | Vim command bar (`:add`, `:ws`, `:date YYYY-MM-DD`, `:today`, `:history`, `:all`, `:active`, `:q`) |
| `?` | Toggle keybinding help |
| `q` / `Ctrl+c` | Quit |

### Tasks & Workspaces
| Key | Action |
| :--- | :--- |
| `a` / `o` | Add new task (or new workspace when sidebar focused) |
| `e` / `Enter` | Edit task & notes |
| `s` | Start task (`In Progress`) |
| `x` / `Space` | Toggle `Done` |
| `b` | Toggle `Blocked` |
| `S` | Open status picker (`t`/`s`/`b`/`d`/`c`) |
| `1`–`4` | Set priority (`P1` Urgent → `P4` Low) |
| `m` | Move task to another workspace |
| `c` | Show / hide completed & cancelled tasks |
| `dd` | Delete task or workspace (with confirmation; deleting a workspace moves tasks safely to `Inbox`) |
| `W` | Create a new workspace from anywhere |
| `r` | Rename workspace (when sidebar focused) |

### History View (`H`)
| Key | Action |
| :--- | :--- |
| `H` | Toggle History view |
| `h` / `l` or `[` / `]` | Previous / next day |
| `{` / `}` | Previous / next week |
| `p` / `n` or `<` / `>` | Jump to previous / next day with activity |
| `t` | Jump to Today |
| `f` / `Tab` | Toggle **Completed only** vs **All day activity** |
| `w` | Cycle workspace filter |

## CLI Subcommands

```bash
# Workspaces
tasker ws add Work
tasker ws list
tasker ws rename Work Engineering
tasker ws rm Engineering

# Tasks
tasker add "Ship v1 release" -w Work -p urgent --notes "Tag release after tests"
tasker ls [-w Work] [-s in_progress] [-p high] [--all] [--json]
tasker show 1
tasker start 1
tasker done 1
tasker status 1 blocked
tasker prio 1 p1
tasker mv 1 Inbox
tasker rm 1

# Day-by-day history
tasker history                    # Today's completions
tasker history yesterday          # Yesterday's completions
tasker history 2026-12-01 --all   # All activity on a specific date
tasker history --days 7 -w Work   # Last 7 days in Work workspace
```
