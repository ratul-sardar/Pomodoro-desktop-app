# Pomodoro

A focused Pomodoro timer for the desktop, built with Go and [Wails v3](https://v3.wails.io/).

Warm, keyboard-friendly, and entirely local: no account, no sync, no telemetry.

## Features

- **Full Pomodoro cycle** — focus, short break, and long break modes with configurable
  durations and long-break interval.
- **Auto-cycling** — optionally start breaks and the next focus session automatically.
- **Daily stats** — sessions and focus minutes completed today, a current streak, and a
  seven-day history chart.
- **Native notifications** and a soft completion chime for phase changes.
- **Dark and light themes** with a persisted preference.
- **Keyboard shortcuts** for the controls you use most.
- **Single instance** — launching Pomodoro again brings the running timer to the front.
- **Local persistence** — settings and session history are stored as JSON on your machine.
- **Desktop integration** — generated `.desktop` entry and application icon for Linux
  packages.

## Requirements

- **Go 1.26 or newer**
- **Node.js 20+** and npm
- **Wails v3.1.0 CLI**
- Platform build prerequisites for Wails v3:
  - **Fedora**
    ```sh
    sudo dnf install -y gcc pkg-config gtk4-devel webkitgtk6.0-devel
    ```
  - **Ubuntu / Debian**
    ```sh
    sudo apt install -y build-essential pkg-config libgtk-4-dev libwebkitgtk-6.0-dev
    ```
  - **Arch Linux**
    ```sh
    sudo pacman -S --needed base-devel pkgconf gtk4 webkitgtk-6.0
    ```

Install the matching Wails CLI:

```sh
go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0
```

Make sure `$(go env GOPATH)/bin` is on your `PATH`.

## Development

```sh
cd frontend
npm install
cd ..

wails3 dev
```

`wails3 dev` rebuilds the Go backend and serves the frontend with hot reload.

## Build

```sh
wails3 build
./bin/pomodoro
```

The production binary is written to `bin/pomodoro`.

The frontend is embedded into the binary, so a plain `go build` also works after the
frontend has been built once:

```sh
cd frontend
npm run build
cd ..

go build -tags production -o bin/pomodoro .
```

## Package and install

Build a Fedora RPM:

```sh
wails3 task linux:create:rpm
```

This produces `bin/pomodoro.rpm`. Install it system-wide with:

```sh
sudo dnf install ./bin/pomodoro.rpm
```

The package installs:

- `pomodoro` into `/usr/bin`
- `com.ratulsardar.pomodoro.desktop` into `/usr/share/applications`
- the tomato icon at several hicolor sizes

After installation, Pomodoro appears in the application launcher and can be pinned to
the taskbar. `pomodoro` also works from any terminal. Settings and history remain
per-user under `~/.config/Pomodoro`.

To upgrade after rebuilding:

```sh
sudo dnf upgrade ./bin/pomodoro.rpm
```

To uninstall:

```sh
sudo dnf remove pomodoro
```

`wails3 task package` can also build `.deb`, AppImage, and Arch packages in `bin/`.
The Wails tasks use the bundled `nfpm` packager; `linuxdeploy` is downloaded only for
the AppImage step.

## Using Pomodoro

1. Pick **Focus**, **Short break**, or **Long break**.
2. Press **Space** or the main button to start or pause.
3. When focus ends, the session is counted toward today's stats. Break lengths and the
   next phase follow your settings.

Keyboard shortcuts:

| Key | Action |
| --- | --- |
| `Space` | Start / pause |
| `R` | Reset the current phase |
| `N` | Skip to the next phase |
| `1` | Focus mode |
| `2` | Short break |
| `3` | Long break |
| `Esc` | Close settings |

Open the gear button to change durations, the long-break interval, auto-start behaviour,
the completion chime, desktop notifications, and to restore defaults.
The sun/moon button switches between the dark and light themes.

## Data and privacy

Everything stays on your machine. On Linux:

- `~/.config/Pomodoro/settings.json` — timer preferences
- `~/.config/Pomodoro/history.json` — completed focus sessions
- `~/.local/state/Pomodoro/backups/` — automatic mirrors and 30 days of daily history
  snapshots

On macOS and Windows the config files live in the platform's standard user config
directory (`~/Library/Application Support/Pomodoro` and `%AppData%\Pomodoro`).

If a config file is missing or corrupt, the app restores it from the newest valid
backup instead of losing data. Backups are local-only and are never uploaded.

The theme preference is kept in WebKit's local storage for instant startup. Use
**Reset history** in the Settings drawer to intentionally clear session history and its
backups (settings and the theme are kept); clearing history also falls back to dark if
the local theme copy is gone.

## Project layout

| Path | Purpose |
| --- | --- |
| `main.go` | Wails application wiring, window options, embedded frontend |
| `timerservice.go` | Wails service: timer loop, snapshots, stats, persistence |
| `notifier.go` | Tolerant wrapper around native notifications |
| `singleinstance*.go` | Single-instance launch handling and window focus |
| `internal/timer/` | Dependency-free Pomodoro state machine and settings validation |
| `internal/storage/` | Atomic JSON persistence for settings and history |
| `frontend/` | Vanilla HTML/CSS/JavaScript UI (Vite) |
| `frontend/bindings/` | Generated Wails bindings |
| `build/` | Icons, platform metadata, and packaging configuration |

## Tests

```sh
go test ./internal/...
go vet ./...
```

## Troubleshooting

**`Package gtk4 was not found` or `webkitgtk-6.0 was not found`**

Install the GTK4 and WebKitGTK 6.0 development packages listed under
[Requirements](#requirements), then rebuild.

**The title bar shows a generic Wails icon when running `./bin/pomodoro`**

GTK4 has no per-window icon API. The window icon comes from the installed `.desktop`
file and icon theme, so it appears correctly for an installed package. Running the raw
binary from a terminal may show a fallback icon in some desktop environments.

**No desktop notifications**

Notifications require a working D-Bus notification service. If none is available the app
logs the failure and continues; the timer, chime, and stats still work.

## License

[MIT](LICENSE)
