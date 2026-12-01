# claude-plugin-cache-prune

> Unofficial, community-made tool. Not affiliated with or endorsed by Anthropic.

npkill-style pruner for `~/.claude/plugins/cache`. Claude Code keeps every plugin version it has ever installed side by side; this tool lists the duplicates and deletes the old ones.

One self-contained binary (~3 MB) for macOS, Linux and Windows. Nothing else to install.

Not the same as Claude Code's built-in `claude plugin prune`, which removes auto-installed dependency plugins and leaves old cached versions in place.

## Install

macOS / Linux:

```bash
curl -fsSL https://raw.githubusercontent.com/J2TEAM/claude-plugin-cache-prune/main/install.sh | sh
```

Windows (PowerShell):

```powershell
irm https://raw.githubusercontent.com/J2TEAM/claude-plugin-cache-prune/main/install.ps1 | iex
```

Both scripts pick the right binary for the CPU, verify its SHA-256 checksum and install it to `~/.local/bin` (macOS/Linux) or `%LOCALAPPDATA%\Programs\claude-plugin-cache-prune` (Windows). If that folder is not on your `PATH`, they ask before adding it: on macOS/Linux to your shell's startup file (zsh: `~/.zshrc`; bash: `~/.bashrc` on Linux, and on macOS the first of `~/.bash_profile`, `~/.bash_login`, `~/.profile` that exists; fish: `config.fish`; others: `~/.profile`), on Windows to your user `PATH`. Set `ADD_TO_PATH=yes` or `ADD_TO_PATH=no` to answer in advance. With no terminal to ask on, `PATH` is left unchanged.

With Go installed: `go install github.com/J2TEAM/claude-plugin-cache-prune@latest`.

You can also download a binary from the [Releases page](https://github.com/J2TEAM/claude-plugin-cache-prune/releases/latest) directly.

## Usage

```bash
claude-plugin-cache-prune              # interactive list
claude-plugin-cache-prune --dry-run    # print what would be deleted
claude-plugin-cache-prune --yes        # delete every suggested version, no prompt
```

### Keys (interactive)

| Key | Action |
| --- | --- |
| `↑` `↓` / `j` `k`, PgUp/PgDn, Home/End | move |
| `space` | select / unselect a version |
| `a` / `n` | select all suggested / select none |
| `enter` / `d` | delete selection (or the version under the cursor), asks `y/N` |
| `q` / `esc` | quit |

Old versions are pre-selected when the list opens.

### Options

| Flag | |
| --- | --- |
| `-l, --dry-run` | list only |
| `-y, --yes` | delete suggested versions without asking |
| `-u, --include-uninstalled` | also suggest the last version of plugins no longer in `installed_plugins.json` |
| `-f, --force` | allow deleting versions held by a running Claude Code session |
| `-d, --dir <path>` | cache dir (default `$CLAUDE_CONFIG_DIR` or `~/.claude`, + `/plugins/cache`) |
| `--json` | print the scan as JSON |
| `-v, --version` | print the version |

## How it decides

The cache layout is `cache/<marketplace>/<plugin>/<version>/`.

| Status | Meaning | Deletable |
| --- | --- | --- |
| installed | path listed in `plugins/installed_plugins.json` | never |
| in use | `.in_use/<pid>` lock from a live Claude Code process | only with `--force` |
| old | any other version of an installed plugin | yes, suggested |
| not installed | newest version of a plugin missing from `installed_plugins.json` | yes, suggested with `-u` |
| temp | leftover `temp_*` clone at the cache root | yes if older than 1 hour |

Versions are ordered by semver (`1.10.0` > `1.2.0`), or by modification time for hash versions. Right before each delete the tool re-reads `installed_plugins.json` and the lock files, and refuses any path outside the cache. If `installed_plugins.json` can't be read, the newest version of every plugin is kept.

Sizes are disk usage in decimal units, as Finder shows them.

## Development

Needs Go (version in `go.mod`).

```bash
go test ./...
go run . --dry-run
./scripts/build.sh          # cross-compile every target into dist/
```

Releasing: push a `v*` tag. `.github/workflows/release.yml` tests, builds and publishes the binaries and `checksums.txt` to a GitHub Release.

To install from a fork, set `CLAUDE_PLUGIN_CACHE_PRUNE_REPO=owner/repo` when running the install scripts.
