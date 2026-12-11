# Pomodoro Desktop App — Agent Instructions

Wails v3.1.0 desktop Pomodoro timer for Linux: Go backend, vanilla JavaScript/Vite
frontend, embedded assets, packaged as a Fedora RPM. The workspace path contains
spaces, so quote file paths in shell and Taskfile commands.

**Detailed playbook:** `.opencode/skills/wails3-linux-desktop/SKILL.md`
(skill ID: `wails3-linux-desktop`). Load that skill for build, packaging, icon,
notification, single-instance, or UI-verification work. It contains the full list of
traps and fixes from the original implementation pass. This file holds the rules that
apply to every change.

## Commands

```sh
export PATH="$HOME/go/bin:$PATH"

# build and run
wails3 build
./bin/pomodoro

# development and hot reload
wails3 dev

# tests and static checks
go test ./...
go vet ./...
gofmt -l *.go internal/

# regenerate bindings after changing exported service methods/models/events
wails3 generate bindings -clean=true

# Fedora package -> bin/pomodoro.rpm
wails3 task linux:create:rpm

# repeatable full verification (add --rpm to rebuild/check the package)
bash .opencode/skills/wails3-linux-desktop/scripts/verify.sh --rpm
```

`frontend/dist` is gitignored but required by `//go:embed all:frontend/dist`. A plain
`go build` fails until the frontend has been built once; prefer `wails3 build`.

System build dependencies are installed: GTK4 and WebKitGTK 6.0 development packages.
`wails3 build` needs no custom `PKG_CONFIG_PATH`; do not use the old `/tmp/wails-deps`
workaround.

## Architecture

| Path | Purpose |
| --- | --- |
| `main.go` | App/window wiring, embedded assets and icon, single instance |
| `timerservice.go` | Wails service: timer loop, snapshots, stats, persistence |
| `notifier.go` | Notification service wrapper that tolerates missing D-Bus |
| `singleinstance*.go` | Single-instance ID, D-Bus guard, focus callback |
| `internal/timer/` | Pure Pomodoro state machine with injected clock |
| `internal/storage/` | Atomic JSON persistence |
| `frontend/index.html` | Markup and settings drawer |
| `frontend/src/main.js` | UI events, shortcuts, sound, theme |
| `frontend/public/style.css` | Dark/light theme and layout |
| `frontend/bindings/` | Generated Wails bindings — do not edit by hand |

The frontend never owns the countdown. Go is authoritative; JS renders snapshots and
calls service methods. The timer is deadline-based and uses `secondsCeil` for display.

## Invariants

- **Scope:** no system tray, no close-to-tray, no always-on-top. `AlwaysOnTop` was
  intentionally removed. Do not add these back without an explicit user request.
- **Timer semantics:** changing settings never shortens or extends an active/paused
  session; new durations apply on the next reset/phase. Skipping focus does not count
  toward stats. A completed focus increments the cycle; a completed/skipped long break
  resets it.
- **Validation:** focus 1–180 min, short break 1–60, long break 1–180, long-break
  interval 1–12, theme `dark` or `light`.
- **Persistence:** `~/.config/Pomodoro/settings.json` and `history.json`, written
  atomically. Mirrors and dated history snapshots live in
  `~/.local/state/Pomodoro/backups`; a missing or corrupt primary is restored from the
  newest valid backup. `POMODORO_CONFIG_DIR` and `POMODORO_BACKUP_DIR` override both
  locations for tests. Missing/corrupt files fall back to defaults and log; never abort
  startup.
- **Notifications:** failures are non-fatal. `notifierHub` must log and continue.
- **Theme:** backend setting plus `localStorage["pomodoro.theme"]`; both must stay
  consistent.
- **Single instance:** one running timer; a second launch focuses the first. Linux uses
  D-Bus and must keep the availability guard in `singleinstance_linux.go`.

## Application identity is coupled

`com.ratulsardar.pomodoro` appears in several places. If the app ID/product name
changes, update all of these together:

- `singleInstanceID` in `singleinstance.go`
- `build/config.yml` → `info.productIdentifier`
- `build/linux/Taskfile.yml` → `APP_ID`
- `build/linux/nfpm/nfpm.yaml` → desktop and icon destination paths
- `build/linux/com.ratulsardar.pomodoro.desktop` filename and `StartupWMClass`
- icon filenames under `build/linux/icons/*/`
- Wails Linux `ApplicationID` (via `main.go`)

A mismatch causes a generic window icon or duplicate app instances.

## Packaging rules and known traps

- **Quote paths in `build/linux/Taskfile.yml`.** The workspace contains
  `Non Git Folder`. Unquoted `{{.ROOT_DIR}}` split at the space and silently wrote the
  RPM to `/home/<user>/Documents/Non/pomodoro.rpm`. Keep `-out`, `-config`, `-icon`,
  `-desktopfile`, `-outputdir`, `-builddir`, and `mkdir -p` arguments quoted.
- **GTK4 has no per-window icon API.** Wails `setIcon` is a no-op on GTK4. The icon
  comes from the installed `.desktop` file and hicolor icon theme
  (`Icon=com.ratulsardar.pomodoro`). Running the raw binary may show a generic icon.
- **Desktop generator flag is `-genericname`**, not `-generic-name`. Remove stale
  desktop files from older app IDs.
- **nfpm:** use a literal maintainer, not `${GIT_COMMITTER_*}`; `GOARCH=amd64` maps to
  RPM `x86_64`; make postinstall/postremove scripts executable.
- **Unsigned local RPM is normal.** `rpm -K` exits nonzero with signatures `NOTFOUND`
  while `rpm -Kv` shows SHA256 digests OK. Verify contents with `rpm -qpl` and extract
  with `rpm2cpio | cpio`.
- **Package file list:** binary in `/usr/bin`, desktop entry, five icon sizes, license.
- **Version bumps:** update `build/config.yml` and `build/linux/nfpm/nfpm.yaml`.
- **Screenshots:** on KDE Wayland use
  `spectacle -b -n -a -o /tmp/opencode/pomodoro.png` and inspect the image.
- **Benign logs:** WebKit's signal-10 override and npm's `minimum-release-age`
  warning are expected.
- **User data is sacred:** never delete or rewrite `~/.config/Pomodoro` or
  `~/.local/state/Pomodoro` during verification. Run every manual test with isolated
  directories:

  ```sh
  TEST_ROOT="$(mktemp -d)"
  POMODORO_CONFIG_DIR="$TEST_ROOT/config" \
  POMODORO_BACKUP_DIR="$TEST_ROOT/backups" \
  ./bin/pomodoro
  ```

  Removing the temporary `$TEST_ROOT` is the only cleanup needed. Remove temporary
  user-local desktop entries/icons and run `kbuildsycoca6 --noincremental` when those
  were part of the test.

## Verification before reporting done

1. `gofmt` clean.
2. Bindings regenerated if the exported API changed.
3. `wails3 build` succeeds (also creates `frontend/dist`).
4. `go test ./...` passes.
5. `go vet ./...` passes.
6. If packaging changed: `wails3 task linux:create:rpm`, validate the desktop file,
   check the RPM file list, and confirm the packaged binary matches `bin/pomodoro`.
7. Launch the app and inspect a screenshot if the UI changed.
8. Remove only the isolated temporary test root and temporary desktop/icon files.

## System install

The agent cannot enter a sudo password. After building, tell the user to run:

```sh
sudo dnf install ./bin/pomodoro.rpm
```

Upgrade with `sudo dnf upgrade ./bin/pomodoro.rpm`; remove with
`sudo dnf remove pomodoro`. Settings remain per-user under `~/.config/Pomodoro`.
