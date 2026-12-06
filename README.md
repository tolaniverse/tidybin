# tidybin

See what's in your bin directories, who put it there, and what it left
behind. Then tidy it away or update it, safely.

```
tidybin   REAL                                                             sudo via touch id
 /usr/local/bin 20  /usr/bin 932  /opt/homebrew/bin 1515

  NAME                      SOURCE   PACKAGE                   VERSION        LOC   SIZE
› container                 manual                                            root  32.0M
  container-apiserver       manual                                            root  30.4M
  docker                    manual                                            root  70.6M
  httpclient                manual                                            root  591B
  kubectl                   manual                                            root  56.3M
↑↓ move · ←→ dir · / filter · enter details · u update · n dry-run · r rescan · q quit
```

## What it does

- **Scans** `/usr/local/bin` and `/usr/bin` (plus `/opt/homebrew/bin`,
  `~/.local/bin`, `~/go/bin`, `~/.cargo/bin` when present, or any `--dir`).
- **Attributes** each binary to its installer: Homebrew (formula or cask),
  macOS `.pkg` receipts, apt/dpkg, rpm, pacman, npm, cargo, `go install`,
  pipx, or *manual*.
- **Finds leftovers**: `~/.config/<name>`, `~/.<name>`, caches, data, state,
  `~/Library/{Application Support,Caches,Logs,Preferences,LaunchAgents}`,
  systemd user units. System-wide ones (`/etc`, `/Library`) are listed, never
  removed. Nothing is selected until you select it.
- **Tidies** by delegating to the owner (`brew uninstall`, `apt-get remove`,
  `npm uninstall -g`, …) so package databases stay true, or by moving the
  file to the trash when there is no owner. A `.pkg` install has its files
  trashed and its receipt forgotten.
- **Updates** through the owner (`brew upgrade`, `go install …@latest`, …).
- **Asks for root only when needed**, and asks the system way: Touch ID on
  macOS (`tidybin setup-touchid` turns it on for sudo), password (or
  fprintd fingerprint) on Linux. tidybin never sees a password.
- **Dry run** (`n`, or `--dry-run`) shows exactly what would run, and runs
  nothing.
- Never deletes: everything goes to the trash, and every step is journaled
  in `~/.local/state/tidybin/history.jsonl` (`tidybin history`).
- Braille spinners while it works: ⣾⣽⣻⢿⡿⣟⣯⣷.

## Proven, not just tested

tidybin's decision core is written in [Bend](https://bend-lang.com) in
`spec/model.bend`, and [`LAWS.bend`](LAWS.bend) states what must never break.
For example:

| Law | Meaning |
|---|---|
| `protected_refused` | anything in macOS SIP territory is never touched |
| `managed_never_raw_deleted` | a package-managed binary is uninstalled by its manager, never `rm`'d |
| `update_never_trashes` | updating never trashes anything |
| `only_selected_home_configs` | tidying trashes exactly the leftovers you selected inside `$HOME` |
| `tidy_removes_binary` | tidying an unprotected binary always removes it |
| `dry_run_inert`, `dry_run_never_sudo` | a dry run does nothing and never prompts |
| `brew_never_sudo` | Homebrew is never run as root |
| `user_space_no_sudo` | user tools in user dirs never trigger Touch ID or a password prompt |
| `root_owned_manual_escalates` | a root-owned manual install does ask, instead of failing halfway |
| `spinner_cycles` | the spinner is an eight-frame cycle |

[`PROOF.bend`](PROOF.bend) proves them (`make verify`). The Go planner is a
port of the model, and `make conformance` checks that it computes exactly what
the proven model computes on all 10,201 inputs in its domain. The pre-commit hook
(`make hooks`) blocks any commit where either fails.

## Install

```sh
go install github.com/tolaniverse/tidybin/cmd/tidybin@latest
```

## Use

```sh
tidybin                     # the TUI
tidybin --dry-run           # start in dry-run mode
tidybin ls [--json]         # list binaries and owners
tidybin plan rg             # what tidying rg would do
tidybin plan --update rg    # what updating rg would do
tidybin setup-touchid       # macOS: let sudo accept Touch ID
tidybin history             # what tidybin has done
```

## Develop

```sh
curl -fsSL https://bend-lang.com/install.sh | sh   # Bend, for the proofs
make hooks      # turn on the commit gate
make check      # prove the laws, vet, test (including conformance)
make verdict    # recheck proofs with Bend's Lean-proven kernel (needs Lean 4)
```

See [AGENTS.md](AGENTS.md) for how features are added.
