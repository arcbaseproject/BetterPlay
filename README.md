# BetterPlay

**A Linux game optimizer that shows its work.** Flip a switch, play, and see from your own frame rates whether it helped. If it did not, BetterPlay says so.

![Home page: next steps and a live diagram of the processor, memory, graphics card, drive and network](docs/images/this-pc.png)

> [!WARNING]
> BetterPlay is new. The undo system is covered by tests against a simulated kernel, but it has had little use on real machines. It has only been run on CachyOS with an AMD processor and graphics card.

## What it does

- **Optimize.** Plain on/off switches that work right away, each with its benefit and its downside.
- **Game boosts.** Switch on when a Steam game starts and go back when it closes.
- **Compare.** Plays a game with and without the boost in turn, then tells you whether it made a difference.
- **Live hardware view.** Load per core, clocks, temperatures, memory, graphics, drive and network activity.
- **Advanced.** 48 kernel settings for processor, memory, storage, network, graphics and power, each linked to its documentation.

| Optimize | Games |
| --- | --- |
| ![List of on/off switches grouped by goal](docs/images/optimizations.png) | ![Comparison table for one game](docs/images/games.png) |

<sub>Screenshots use example hardware and example results.</sub>

## Why trust it

- **No promised FPS.** Many tweaks do nothing on a given PC, and some distributions already set the good ones. BetterPlay lists those as already on.
- **Everything can be undone.** Original values are saved before the first change. If one change in a set fails, the whole set is undone.
- **Security stays on.** Nothing here disables CPU mitigations, the firewall or updates.
- **The app does not run as root.** A small helper makes the changes, and accepts only known settings with allowed values. It never takes commands or file paths.
- **No account, ads, telemetry or network requests.**

## Install

You need Go 1.26 or newer, Node.js 22.12 or newer, GTK 3, WebKitGTK 4.1 and polkit. On Arch and CachyOS:

```sh
sudo pacman -S --needed go nodejs npm gcc pkgconf gtk3 webkit2gtk-4.1 polkit
```

Then build and install:

```sh
git clone https://github.com/arcbaseproject/BetterPlay
cd BetterPlay
scripts/build.sh
sudo scripts/install.sh
betterplay
```

To try it without installing, use `./run.sh`. You can look at everything, but changing settings needs the install step.

**Update:** `git pull`, then run the build and install scripts again.

**Uninstall:** `sudo scripts/install.sh remove`. This restores your original settings first. Your preferences and game history stay in `~/.config/betterplay` and `~/.local/share/betterplay`.

## Boost a game

1. In Steam, right-click the game, open **Properties**, and set **Launch Options** to:

   ```
   betterplay-run %command%
   ```

2. On the **Games** page, choose **Always boost**, **Compare** or **Off**.
3. Play as usual.

Measuring frame rates needs [MangoHud](https://github.com/flightlessmango/MangoHud), which shows a small FPS counter while it records.

### How Compare decides

It alternates boosted and normal runs until it has four of each, counting only runs with at least a minute of frames. It then looks at average FPS and at the slowest 1% of frames. A result is "better" only if every boosted run beats every normal run. If a boost does nothing, luck alone produces a clear result, better or worse, about 3% of the time for each of the two numbers.

For a fair test, play the same scene each time with V-Sync and frame limits off.

## How changes are made

```mermaid
flowchart LR
    W[Window<br>runs as you] -- setting and value --> P[pkexec]
    R[betterplay-run<br>runs as you] -- boost --> P
    P --> H[betterplay-helper<br>runs as root]
    H -- 1. save old value --> J[(Journal)]
    H -- 2. write and read back --> K[Kernel<br>/sys and /proc]
```

- The journal is `/var/lib/betterplay/journal.json`. If the helper is killed midway, its next run undoes the unfinished change.
- Changes last until reboot unless you tick **Keep after reboot**, which covers every change. It writes `/etc/tmpfiles.d/betterplay.conf`, which systemd applies at startup.
- Normal changes ask for an administrator password through polkit. If no prompt appears, start a polkit agent for your desktop, or run `betterplay` from a terminal.
- Game boosts do not ask for a password, so any program you run could request one. They can only set five fixed values, and those go back when the requesting program exits.

## Limits

- Linux only.
- Only Steam games are listed. For other launchers, put `betterplay-run` in front of the game command. Those runs are recorded but not shown yet.
- Steam installed through Flatpak is not supported.
- Live graphics readings and graphics settings work with AMD cards only.
- Intel and NVIDIA hardware and other distributions are untested.

[docs/STATUS.md](docs/STATUS.md) lists what is done and what is not.

## Contributing

Bug reports are most useful with your distribution, kernel version, hardware and the text of any error.

| Path | Contents |
| --- | --- |
| `internal/optimization` | List of settings, switches, and the engine that applies and undoes them |
| `internal/gaming` | Steam detection, frame statistics, comparison |
| `internal/hardware`, `internal/monitoring` | Hardware details and live readings |
| `cmd/betterplay-helper` | The root helper |
| `cmd/betterplay-run` | The game launcher |
| `frontend` | The window, in Svelte and TypeScript |

To add a setting, add one entry to `registry()` in `internal/optimization/tweaks.go`. It needs a real effect, an honest downside and a link to primary documentation. Machines without it show it as unavailable automatically.

`scripts/build.sh` checks the frontend, runs the tests and builds everything.

## License

[GPL-3.0-or-later](LICENSE). You may use, change and share BetterPlay. If you distribute a changed version, you must share its source under the same license.

Built with [Wails](https://wails.io), [Svelte](https://svelte.dev), [Tailwind CSS](https://tailwindcss.com), [Lucide](https://lucide.dev) icons and the [Archivo](https://github.com/Omnibus-Type/Archivo) typeface.
