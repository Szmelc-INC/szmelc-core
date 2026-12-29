# Szmelc Core

`szmelc`: the base of all Szmelc software. One small program that finds, installs, updates and switches everything made by Szmelc.INC, on any system, with the tools that system already has.

[![license: MIT](https://img.shields.io/badge/license-MIT-c0c0c0.svg)](LICENSE)
[![release](https://img.shields.io/github/v/release/Szmelc-INC/szmelc-core?color=105c5c)](https://github.com/Szmelc-INC/szmelc-core/releases)
![platforms](https://img.shields.io/badge/runs_on-linux_|_macos_|_freebsd_|_windows-105c5c)

## Try it

```sh
eval "$(curl -fsSL https://szmelc-inc.github.io/szmelc-core/get)"
```

This installs nothing. It puts one checked binary in a private directory under `/tmp` and adds the alias `szmelc` to this terminal session. After a reboot it is gone. No curl? Use `wget -qO-` instead of `curl -fsSL`. On Windows (PowerShell): `irm https://szmelc-inc.github.io/szmelc-core/get.ps1 | iex`; there `szmelc install --user` also adds its folder to your user PATH, so new windows and tabs know the command. Lists show only software that runs on your system, plus whatever is already installed.

To keep it:

```sh
szmelc install --user   # ~/.local/bin, no root
szmelc install          # /usr/local/bin, for everyone
```

On Arch with [SAUR](https://szmelc-inc.github.io/SAUR/): `pacman -S szmelc`.

## Use it

| command | what it does |
|---|---|
| `szmelc` | opens the TUI (below); every action there runs one of these commands |
| `szmelc list [text]` | all Szmelc software |
| `szmelc scan` | what is installed: `Local: [0.1.1] / Remote: [17.04.0]` |
| `szmelc info NAME` | one app in detail |
| `szmelc detect` | system, package managers with their repositories, tools |
| `szmelc install NAME...` | installs an app, or a system package when the name is not Szmelc |
| `szmelc update`, `uninstall` | without a name, `update` covers everything and `uninstall` removes szmelc itself |
| `szmelc wizard` | first-run setup in the TUI: what this system is, what needs repair, apps to install, options; the last page lists the commands before it runs them |
| `szmelc fix [NAME...]` | checks and repairs dependencies, PATH, commands, launchers and shell extras; `--json` only reports |
| `szmelc reinstall NAME...` | installs apps again from scratch, keeping their settings |
| `szmelc on`, `off`, `toggle NAME` | switches an app without uninstalling it; `shell` is the aliases and PATH |
| `szmelc launcher [list]`, `launcher create\|remove [NAME...]`, `launcher fix` | menu and desktop launchers of installed apps (below); `create --desktop` adds desktop shortcuts |
| `szmelc repo add saur` | adds the signed pacman repository |
| `szmelc fetch [hardware\|firmware\|software\|all]` | system dashboard: a fetch with the logo and colours of your OS (`dash-theme`), or one section in detail |
| `szmelc tui [szmelc\|tools\|monitors\|os]` | the TUI (also plain `szmelc` on a terminal), opened in one view |
| `szmelc monitor new NAME` / `list` | a starter F11 monitor layout in `~/.config/szmelc-core/monitors/NAME.json` (never overwrites), or the list of them |
| `szmelc tools [NAME]`, `tools repos`, `tools list` | package managers by kind, their repositories (multilib, chaotic-aur, SAUR, AUR via a helper, apt, dnf, flatpak…), system tools with versions |
| `szmelc daemons [UNIT]`, `daemons start\|stop\|restart\|enable\|disable\|logs UNIT` | services and timers of Szmelc software (systemd system and `--user`; OpenRC, runit, launchd as far as they tell); `--all` for every unit |
| `szmelc ps [PID]`, `ps kill [--force] PID...` | which Szmelc software runs where: CPU, memory, age, app; `--all`, `--sort cpu\|mem\|pid\|name\|age` |
| `szmelc agent [verb]` | the agent world: WrAPI web AIs, Interlace, agentic tools, the code harness (below) |
| `szmelc mcp` | MCP servers for agent harnesses: list, add, remove (below) |
| `szmelc config`, `shell`, `completion` | settings, shell extras (sh, fish, PowerShell), completions |

Every command that changes something first prints the exact commands and asks. `--dry-run` only prints, `--yes` does not ask, `--json` is for scripts.

## Agents

`szmelc agent` is the one door into the Szmelc agent world: every verb finds the program that owns it and runs it as-is, so each tool keeps its own flags, files and help. The manager's own flags (`--json`, `--dry-run`, …) go in front of the verb; behind it, every token belongs to the tool.

| verb | what runs |
|---|---|
| `szmelc agent` | what is installed and how to reach each part (`--json` for scripts) |
| `szmelc agent chat`, `ask`, `say`, `digest` | talk to the web AIs: [WrAPI](https://github.com/Szmelc-INC/WrAPI) chat, one-shot `ask`, conversation `say`, big-file `digest` |
| `szmelc agent chain …`, `fn …`, `prompt …` | WrAPI operation chains, `@fn` functions, the prompt library |
| `szmelc agent run […]` | hand a task to a web AI worker: `wrapi agent …` (`run`, `start`, `ps`, `log`, `stop`, `resume`) |
| `szmelc agent models`, `doctor` | the web AIs and their state; a live check of WRAPI |
| `szmelc agent sessions`, `history …`, `new`, `clear`, `rm ID` | WrAPI conversations |
| `szmelc agent interlace …` | point an AI at anything — a project, a file, a program — and ask about it: [Interlace](https://github.com/Szmelc-INC/Interlace) |
| `szmelc agent tools …`, `budget …` | the agent toolbox and the usage budget: [Agentic-101](https://github.com/Szmelc-INC/Agentic-101) |
| `szmelc agent router …` | the stack's one model endpoint: [szmelc-router](https://github.com/Szmelc-INC/szmelc-router) (`serve`, `env`, `chat --model wrapi/auto`, …), WrAPI's web AIs inside it as `wrapi/<driver>` |
| `szmelc agent code […]` | the [szmelc code](https://github.com/Szmelc-INC/szmelc-code) harness on szmelc-router (`--preset router` when `$SZMELC_ROUTER_URL`, default `http://127.0.0.1:8788`, answers; else WrAPI directly, `--preset wrapi`; a `--preset` of your own wins, `SZMELC_CODE_BIN` points at the launcher) |

`szmelc mcp` is the MCP server registry the harnesses read: `~/.agents/mcp.json`, the Agent Skills standard location, so one registration is live in the next session of every harness that looks there (`mcp list`, `mcp add NAME -- CMD ARGS…`, `mcp remove NAME`). WrAPI connects itself with `wrapi harness add szmelc-code`: that registers the `wrapi mcp` tools (ask, say, chains, batch, agent, drivers) and installs its `delegate` and `chains` skills, so the harness chats on WrAPI models and delegates the rest of the work to the same web AIs.

## The TUI

`szmelc` on a terminal opens a TUI with four views, each with its own tabs: **F9 Szmelc** (the default: *Apps* to install, update, switch and remove, *Daemons* to start, stop, restart, enable and read logs, *Processes*, a task manager with sort, tree view and kill), **F10 Tools** (package managers, repositories, tools), **F11 Monitors** ([ULTIMATE TUI](https://github.com/Szmelc-INC/Ultimate-Tui) layouts: *Overview* with the dashboard, htop, the journal's warnings and a shell, *Processes* and *Logs* full screen, plus one tab per `~/.config/szmelc-core/monitors/*.json`; `monitor.json` replaces the Overview; pane types `szmelc-dashboard`, `szmelc-hardware`, `szmelc-firmware`, `szmelc-software` put the dashboard tabs into any layout; a monitor opens on the tab bar, where `tab` and `1`-`9` pick monitors; `enter`, an arrow or a click goes into the panes, `enter` again locks one, and each `esc` climbs back one level; inside them only F9-F12, ctrl+left/right and alt+1-9 (the other monitors) stay with Szmelc) and **F12 OS** (the real logo of your system in its official colours: *Dashboard* with live meters, *Hardware*, *Firmware*, *Software*). OS logos come from [fastfetch](https://github.com/fastfetch-cli/fastfetch), MIT, see `internal/sysinfo/LICENSE.fastfetch`. **F2 twice** opens expert mode: frame stats, key echo, the message log, a state dump for bug reports, terminal info, an OS preview (the OS view as any known system) and a live colour-profile switch, and a few harmless jokes (try the Konami code); `:reload monitors` reads the F11 layouts again.

| key | everywhere |
|---|---|
| `F9` `F10` `F11` `F12` | views: Szmelc, Tools, Monitors, OS dashboard |
| `F2` `F2` | expert mode: debug helpers and extras (session only) |
| `F1`, `?` | help for the tab you are looking at |
| `F2`, `,` | settings and control panel: theme, OS theme, glyphs, colour, truecolor, background, mouse, root command, action buttons, status |
| `:`, `ctrl+p` | command palette; anything else typed there runs as a `szmelc` command line |
| `tab` `shift+tab`, `1`-`9` | every tab set is a carousel: next, previous (wrapping), tab N; on F10 they pick the lists Managers, Repositories, Tools |
| `esc` | one level up: closes a filter, a window, releases a pane; enough presses return to the tab bar, where `tab` and `1`-`9` pick tabs again |
| `[` `]` | previous, next view |
| `F5`, `r` | refresh the tab |
| `q` | quit |

The mouse works everywhere: sections, tabs, the keys in the bottom line, F2 buttons, list rows (click again for details) and the wheel. Every action that changes something leaves the TUI, runs the matching command, shows it and asks first, exactly like the CLI.

## How it decides

- **Where from.** On Arch with SAUR set up, the signed package. Everywhere else the app is built from its Git repository into `~/.local/share/szmelc-core` and linked into `~/.local/bin`. Missing build tools come from the system's package manager, as part of the plan you confirm.
- **Dependencies.** Before installing, Core lists every program the apps miss (build tools and what they use at run time, e.g. `node` and `pnpm` for sernicord) and how it gets each: the system's own package manager first (pacman, apt, dnf, brew, ...; winget, then scoop, then choco on Windows), then the program's own installer through curl or wget. One ENTER installs them all as root or Administrator (Windows relaunches Core elevated through UAC), then each one is checked with PATH refreshed. A build tool with no way to get it stops the plan before anything changes.
- **What is installed.** Installed packages, builds made by Core, and programs in PATH. Files are read, never run: Go binaries are recognised by their module path, scripts by mentioning Szmelc. A program that only shares the name is ignored.
- **What is newer.** Versions are ordered exactly like pacman's `vercmp` does. When only a commit is known and it is not the newest one, Core says "different commit" instead of guessing.
- **Windows.** Go apps and C apps come ready from their releases. Scripts get an `.exe` shim in the bin directory (a copy of szmelc that starts them): shell scripts run in Git for Windows' bash, PowerShell scripts with `-ExecutionPolicy Bypass`. `szmelc on shell` writes the extras into both PowerShell profiles and offers to allow local scripts for your user (`RemoteSigned`) when PowerShell would refuse to load a profile.
- **Launchers.** Every installed program gets a launcher with its name (the catalog's title or the repository's spelling, like CR0N0S, CommanDOS or BashArmor; apps with several programs say which: `Agentic-101 · ctp`), an icon (the app's own from its repository, if it has one; otherwise one in the Szmelc style: the szmelc.com "S" for Core, the app's initials for the rest), its description and your home as working directory. Windows: shortcuts in the Start Menu folder **Szmelc**, named `Termo (Szmelc)` so that searching "Szmelc" finds them, written through the shell's own `IShellLinkW` (Unicode-safe, unlike `WScript.Shell`). Linux: desktop entries in `~/.local/share/applications` with the keyword Szmelc, icons in the hicolor theme, and a **Szmelc** submenu for desktops that follow the XDG menu spec (KDE, Xfce, MATE, Cinnamon, LXQt; GNOME finds them by searching). macOS: small apps in `~/Applications/Szmelc`. A launcher of a command-line tool opens a terminal that stays open after the program ends, so a tool that only prints its usage does not flash and vanish; the terminal of a program with an interface of its own (Termo, PipeFire, Interlace, …) closes with it. Core's own launcher, **Szmelc Core**, opens the TUI. The Arch and Nix packages ship it system-wide too (`szmelc-core.desktop` and its icon); a desktop shortcut stays opt-in: `szmelc launcher create szmelc --desktop`. `install`, `uninstall`, `on` and `off` add and remove launchers by themselves. `launcher fix` adds the missing ones, renews broken ones and drops those of apps that are gone; launchers you removed by hand stay away until `launcher create`. What exists is kept in `~/.local/share/szmelc-core/launchers.json`.
- **What it will not do.** Replace a command it did not install, even one called `szmelc`.

Two static files hold all the data: [`catalog.json`](https://szmelc-inc.github.io/szmelc-core/catalog.json) here (what exists and how to build it) and SAUR's `packages.json` (newest versions). They are cached for an hour, and a built-in copy works offline.

## Settings

`~/.config/szmelc-core/config.json`, `szmelc config OPTION VALUE`, or live in the TUI under F2. `elevate` picks the command used to become root (`sudo`, `doas`, `run0`, `pkexec`; by default the first one found), `color` is `auto`, `always` or `never`, `theme` is `szmelc`, `mono`, `blood`, `amber`, `matrix` or `ice`, `glyphs` is `unicode`, `ascii` or `nerd` (icons for Nerd Fonts), `mouse` is `on` or `off` (off lets the terminal select text), `start-view` is `szmelc`, `tools`, `monitors`, `os` or `last` (the view the TUI opens with; `szmelc tui VIEW` overrides it once), `truecolor` is `auto`, `on` (24-bit colour) or `off` (256 colours), `background` is `on` (the TUI paints the theme background) or `off` (the terminal's own), `dash-theme` is `os` (the system's official colour, the default) or a theme for the OS dashboard, `launchers` is `menu` (install adds menu launchers, the default), `desktop` (desktop shortcuts too) or `off`, and `accent`, `text`, `danger`, `silver`, `mark`, `muted`, `line`, `panel` and `bg` override single colours of the theme. On Arch, `szmelc update` runs `pacman -Syy saur/NAME...`: it refreshes the databases and installs only the Szmelc packages, without upgrading the rest of the system.

## Work on it

`make check` is the gate: formatting, vet, tests, and completions. To add an app, add a record to `internal/catalog/catalog.json` and run `make docs`. Optional fields for launchers: `title` (the name in menus, when the automatic one is wrong), `icon` (path of a 256×256 PNG in the app's repository) and `tui` (list of its programs that open a full-screen or interactive interface when started without arguments, so their terminal is not kept open) and `args` (program → the arguments its launcher starts it with, e.g. `{"cr0": ["ui"]}` for a program that prints its usage without them; plain words only; its terminal closes with it too). Build types: `go`, `cc`, `make` (Core copies the named output), `copy` (one script), `tree` (the whole clone stays, `out` names the scripts in it that become commands; an update replaces the whole folder, so such an app keeps its own data elsewhere); for a Go app, `scripts/osmatrix` then builds it for every system and fills in `os` (set `"pin_os": true` to keep a hand-written one). To support another package manager, add a row to the table in `internal/platform/managers.go`. To release, change `version` in `flake.nix` in a pull request, then run `saur bump` and `scripts/release --publish` on main. The version comes from the tag ([the rules](https://github.com/Szmelc-INC/SAUR#names-and-versions)).

Windows, macOS and FreeBSD builds compile and pass `go vet`, but only Linux has been tested on real systems (Arch, Debian, Ubuntu, Fedora, openSUSE, Alpine).
