---
name: Wails v3 Linux Desktop App
description: Build, test, debug, and package this Wails v3 Pomodoro desktop app on Linux (GTK4/WebKitGTK 6.0, KDE Wayland, nfpm RPM). Use when changing Go or frontend code, regenerating bindings, fixing build failures, packaging, desktop icons, notifications, or single-instance behavior.
---

# Wails v3 Linux Desktop App

This repository is a Pomodoro timer built with **Wails v3.1.0**, a Go backend, and a
vanilla JavaScript/Vite frontend embedded into the binary. It is packaged as a Fedora
RPM.

The notes below are the result of a full build, runtime, desktop-integration, and
packaging pass. Follow the fixes instead of rediscovering them.

## Start here

Run from the repository root:

```sh
export PATH="$HOME/go/bin:$PATH"

wails3 build
go test ./...
go vet ./...
./bin/pomodoro
```

Build the installable RPM:

```sh
wails3 task linux:create:rpm
```

The result is `bin/pomodoro.rpm`.

Full verification, including an RPM rebuild:

```sh
bash .opencode/skills/wails3-linux-desktop/scripts/verify.sh --rpm
```

## Environment

- Fedora 45, KDE Plasma on Wayland.
- Go 1.27.4 installed; `go.mod` targets Go 1.26.0.
- Wails CLI `v3.1.0` at `~/go/bin/wails3`.
- GTK4 4.24.2 and WebKitGTK 6.0 (2.54.3) development packages are installed.
- `wails3 build` works without any custom `PKG_CONFIG_PATH`. Do **not** resurrect the
  old `/tmp/wails-deps` workaround.
- `frontend/.npmrc` contains `minimum-release-age=10080`; npm prints a warning and
  ignores it. This is harmless.
- WebKit logs `Overriding existing handler for signal 10` on launch. This is harmless.

If a fresh machine is missing headers:

```sh
sudo dnf install -y gcc pkg-config gtk4-devel webkitgtk6.0-devel
```

## Repository map

| Path | Purpose |
| --- | --- |
| `main.go` | Wails application, window, embedded frontend and icon, single instance |
| `timerservice.go` | Wails service: timer loop, snapshots, stats, persistence, notifications |
| `notifier.go` | Failure-tolerant notification service wrapper |
| `singleinstance*.go` | Single-instance launch and focus handling |
| `internal/timer/` | Pure Pomodoro state machine with an injected clock |
| `internal/storage/` | Atomic JSON persistence for settings and history |
| `frontend/index.html` | App markup, settings drawer, dial, stats |
| `frontend/src/main.js` | UI logic, events, shortcuts, sound, theme |
| `frontend/public/style.css` | Theme and layout |
| `frontend/bindings/` | Generated Wails bindings; never edit by hand |
| `build/` | Build config, icons, platform Taskfiles, nfpm metadata |
| `build/linux/Taskfile.yml` | Linux build, desktop-file generation, packaging tasks |
| `build/linux/nfpm/nfpm.yaml` | RPM/DEB/Arch package contents and dependencies |

## Architecture invariants

- **Go is authoritative for time.** The JS frontend only renders snapshots and calls
  service methods. Do not move countdown logic into a JS `setInterval`.
- The timer is **deadline-based**, not decrement-based. `Tick()` compares the deadline
  with the injected clock; `Snapshot()` computes remaining time. Display uses
  `secondsCeil` so the last partial second is shown.
- `internal/timer` is dependency-free and tested with an injected clock. Keep it that
  way. Add deterministic engine tests for behavior changes.
- `UpdateSettings` validates settings and **never shortens or extends a running or
  paused session**. New durations apply on the next reset or phase.
- A completed focus increments the cycle. At `LongBreakInterval`, the next phase is a
  long break. Completing or skipping a long break resets the cycle. Skipping a focus
  session does **not** credit stats.
- Settings validation ranges: focus 1–180 minutes, short break 1–60, long break 1–180,
  long-break interval 1–12. Theme must be `dark` or `light`.
- Persistence lives in `~/.config/Pomodoro/{settings,history}.json` with atomic writes.
  Mirrors and dated history snapshots live in `~/.local/state/Pomodoro/backups`
  (`XDG_STATE_HOME` aware); a missing or corrupt primary is restored from the newest
  valid backup. `POMODORO_CONFIG_DIR` and `POMODORO_BACKUP_DIR` isolate tests. Missing
  or corrupt files fall back to defaults and log the error; they do not abort startup.
- Never delete real user data during verification. Launch manual test runs with an
  isolated `POMODORO_CONFIG_DIR`/`POMODORO_BACKUP_DIR` pair (see section 8).
- `notifierHub` must tolerate a missing D-Bus notification service. Never make
  notification startup fatal.
- Scope is intentionally: **no tray, no close-to-tray, no always-on-top**. The
  `AlwaysOnTop` setting was removed to honor the original scope. Do not add it back
  without an explicit request.
- Theme is stored in the backend settings and mirrored in `localStorage` under
  `pomodoro.theme` for instant startup. Keep both paths working.

## Common tasks

### Change the Wails service API

1. Edit the exported methods/models/events in Go.
2. Regenerate bindings:

   ```sh
   export PATH="$HOME/go/bin:$PATH"
   wails3 generate bindings -clean=true
   ```

3. Update `frontend/src/main.js` imports and call sites.
4. Run `wails3 build`.

The current generated surface is 1 service, 10 methods, 5 models, and 3 events. Treat a
different count as a signal to inspect the diff, not automatically as an error.

`wails3 build` regenerates bindings as part of its task graph, but regenerate manually
after API changes so the frontend and editor see them immediately.

### Frontend-only change

```sh
cd frontend
npm run build
cd ..
wails3 build
```

`frontend/dist` is gitignored but is required by `//go:embed all:frontend/dist`.
A plain `go build` fails until the frontend has been built at least once.

For live reload use:

```sh
wails3 dev
```

### Change the app identity

The application identity is deliberately repeated in several places. Change all of
them together:

- `singleInstanceID` in `singleinstance.go`
- `build/config.yml` → `info.productIdentifier`
- `build/linux/Taskfile.yml` → `APP_ID`
- `build/linux/nfpm/nfpm.yaml` → desktop-file and icon destination names
- `build/linux/<app-id>.desktop` filename and `StartupWMClass`
- icon filenames under `build/linux/icons/*/`
- the package `Maintainer` / `Vendor` metadata if ownership changes

A mismatch gives a generic window icon, duplicate desktop entries, or a second
independent app instance.

### Change the app icon

`build/appicon.png` is the 1024×1024 source. The package also installs 48, 128, 256,
and 512 px versions from `build/linux/icons/`. Regenerate those with ImageMagick and
update `build/linux/nfpm/nfpm.yaml` if the set of sizes changes.

## Known traps and their fixes

### 1. Paths with spaces break the packaging task

The workspace path contains `Non Git Folder`. An unquoted `{{.ROOT_DIR}}` in a Taskfile
command is split by the shell. The observed symptom was not an error: the RPM was
silently written to `/home/<user>/Documents/Non/pomodoro.rpm` instead of `bin/`.

Rules:

- Keep every path-bearing argument in `build/linux/Taskfile.yml` quoted, especially
  `-out "{{.ROOT_DIR}}/bin"`, `-config "./build/linux/nfpm/nfpm.yaml"`, and the
  AppImage `-icon`, `-desktopfile`, `-outputdir`, and `-builddir` flags.
- `wails3 tool package` needs an absolute, quoted output directory.
- After building, verify `bin/pomodoro.rpm` exists and its timestamp changed. Do not
  trust the task exit code alone.

### 2. GTK4 has no per-window icon API

Wails `setIcon` is a no-op on GTK4. The titlebar/launcher icon comes from the installed
`.desktop` file and the hicolor icon theme:

```ini
Icon=com.ratulsardar.pomodoro
```

Running `./bin/pomodoro` directly without an installed entry may show a generic Wails
icon. This is expected. Test the installed behavior with a local desktop entry (see
`references/runtime-integration.md`).

### 3. Desktop-file generator flags and stale files

`wails3 generate .desktop` uses `-genericname`, **not** `-generic-name`. The output
filename is the app ID, for example:

```text
build/linux/com.ratulsardar.pomodoro.desktop
```

Delete stale desktop files from older app IDs (for example `pomodoro.desktop`);
otherwise packaging may install an entry that does not match the app.

### 4. nfpm packaging details

- Use a literal maintainer such as
  `"Ratul Sardar <ratulsardar4747@gmail.com>"`. The template
  `${GIT_COMMITTER_NAME} <${GIT_COMMITTER_EMAIL}>` expands from the caller's
  environment and is not reproducible.
- `${GOARCH}` is mapped by nfpm: `amd64` becomes RPM `x86_64`. Verify with
  `rpm -qp --qf '%{ARCH}\n' bin/pomodoro.rpm`.
- `postinstall.sh` and `postremove.sh` must be executable. They refresh the desktop
  database, icon cache, and MIME database.
- A locally built RPM is unsigned. `rpm -K` exits nonzero with
  `Header OpenPGP ... signature: NOTFOUND`, while `rpm -Kv` shows
  `Header SHA256 digest: OK` and `Payload SHA256 digest: OK`. Do not treat the
  unsigned status as a corrupt package.

### 5. Notifications need D-Bus and must not be fatal

The Wails notification service needs a session bus. `notifierHub` logs startup failure
and marks notifications unavailable. Keep this behavior. A headless or bus-less
environment still cannot run WebKit, but notification failure alone must never stop
the timer.

Notification options need a non-empty `ID` and `Title`. To suppress the notification
sound use `Sound: &notifications.NotificationSound{Silent: true}`. The working
interruption level is `notifications.InterruptionLevelActive`.

### 6. Single instance uses D-Bus on Linux

Wails' Linux single-instance implementation treats a D-Bus connection failure as
fatal. `singleinstance_linux.go` therefore probes `dbus.ConnectSessionBus()` first and
disables single-instance mode if no bus is available. Do not remove this guard.

The second launch exits after notifying the first. The callback restores, shows, and
focuses the `main` window. Verify by launching `./bin/pomodoro` twice and checking that
only one process remains.

### 7. UI screenshots on KDE Wayland

Use Spectacle to capture the active window:

```sh
spectacle -b -n -a -o /tmp/opencode/pomodoro.png
```

Then inspect the image with the Read tool. Avoid X11-only automation; this is a
Wayland session. Clean up screenshot hooks from `frontend/src/main.js` before shipping.

### 8. Runtime data: isolate tests, never delete user data

The app writes `~/.config/Pomodoro/{settings,history}.json` and keeps backups in
`~/.local/state/Pomodoro/backups`. **Never delete either directory** — it belongs to
the user, and backups are intentionally stored outside the config directory so a
config wipe cannot erase history.

Every manual run must use an isolated test root:

```sh
TEST_ROOT="$(mktemp -d)"
POMODORO_CONFIG_DIR="$TEST_ROOT/config" \
POMODORO_BACKUP_DIR="$TEST_ROOT/backups" \
./bin/pomodoro
```

Clean up only `$TEST_ROOT`. To test backup recovery, delete files inside that temp
root and relaunch; history/settings should restore from `$TEST_ROOT/backups`.

For icon/desktop tests without `sudo`, install a temporary entry under
`~/.local/share/applications` and icons under
`~/.local/share/icons/hicolor/<size>/apps`, then refresh with:

```sh
kbuildsycoca6 --noincremental
```

Remove the temporary files and icon cache afterward. Full procedure in
`references/runtime-integration.md`.

## Verification checklist

Before reporting completion:

- [ ] `gofmt` is clean (`gofmt -l *.go internal/`)
- [ ] `wails3 generate bindings -clean=true` was run if the exported API changed
- [ ] `wails3 build` succeeds and `bin/pomodoro` is fresh (also creates `frontend/dist`)
- [ ] `go test ./...` passes
- [ ] `go vet ./...` passes
- [ ] `wails3 task linux:create:rpm` succeeds if packaging changed
- [ ] `desktop-file-validate build/linux/com.ratulsardar.pomodoro.desktop` passes
- [ ] `rpm -qpl bin/pomodoro.rpm` lists exactly the intended 8 files
- [ ] the packaged binary hash matches `bin/pomodoro`
- [ ] the app launches, and a screenshot was checked if the UI changed
- [ ] only the isolated temp test root and temporary desktop/icon test files were removed; real user data was never touched

## References

- `references/packaging-rpm.md` — package contents, commands, validation, version bumps
- `references/runtime-integration.md` — icons, D-Bus, single instance, screenshots
- `scripts/verify.sh` — repeatable build/test/package verification
