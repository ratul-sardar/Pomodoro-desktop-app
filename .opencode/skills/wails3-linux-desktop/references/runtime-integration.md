# Runtime Integration Reference

Linux integration details that are easy to get wrong on Wails v3 + GTK4 + KDE Wayland.

## Single instance

The app allows only one running timer. A second launch focuses the existing window.

Relevant files:

- `singleinstance.go` — shared `UniqueID`, callback, and focus helper
- `singleinstance_linux.go` — D-Bus availability probe
- `singleinstance_other.go` — non-Linux fallback
- `main.go` — `application.Options{SingleInstance: singleInstanceOptions()}`

`UniqueID` is `com.ratulsardar.pomodoro`, matching the Wails Linux application ID and
the desktop entry. The second launch exits with code 0 after notifying the first.

Wails' Linux implementation uses the session D-Bus. A missing or broken bus makes
`application.New` fatal, so `singleinstance_linux.go` probes it first:

```go
conn, err := dbus.ConnectSessionBus()
if err != nil {
    log.Printf("session bus unavailable, single instance disabled: %v", err)
    return nil
}
conn.Close()
return baseSingleInstanceOptions()
```

Do not remove this guard. Do not set `SingleInstance` unconditionally on Linux.

The focus callback:

```go
window.Restore()
window.Show()
window.Focus()
```

Test:

```sh
./bin/pomodoro >/tmp/first.log 2>&1 &
first=$!
sleep 5
./bin/pomodoro >/tmp/second.log 2>&1 &
second=$!
sleep 2
ps -o pid,stat,cmd -p "$first" -p "$second"
```

Expected: only the first process remains; the second log is empty or shows a clean
exit; no duplicate settings/history writers. Stop the first process afterward.

Note: Wails/WebKit itself needs a working session bus. Deliberately pointing
`DBUS_SESSION_BUS_ADDRESS` at a nonexistent socket is not a valid headless test; GTK's
WebKit D-Bus proxy can abort. Test the guard only for logging behavior, not as a
supported runtime mode.

## Desktop icon and titlebar icon

GTK4 has no per-window icon API. Wails' `setIcon` is effectively a no-op on GTK4.

The titlebar/launcher icon is resolved by the desktop environment from:

```ini
Icon=com.ratulsardar.pomodoro
```

which must exist as an icon-theme name:

```text
/usr/share/icons/hicolor/<size>/apps/com.ratulsardar.pomodoro.png
```

Consequences:

- Running `./bin/pomodoro` directly may show a generic Wails badge.
- Installing the RPM makes the tomato icon appear in the launcher/titlebar.
- Installing only the binary cannot fix the icon; the `.desktop` file and icon theme
  entry are required.
- Do not switch `Icon=` to an absolute path in the packaged entry. Use the theme name.

Local test without system installation:

```sh
# desktop entry
mkdir -p ~/.local/share/applications
cp build/linux/com.ratulsardar.pomodoro.desktop ~/.local/share/applications/

# icons
mkdir -p ~/.local/share/icons/hicolor/1024x1024/apps
cp build/appicon.png ~/.local/share/icons/hicolor/1024x1024/apps/com.ratulsardar.pomodoro.png
for size in 48 128 256 512; do
  mkdir -p "$HOME/.local/share/icons/hicolor/${size}x${size}/apps"
  cp "build/linux/icons/${size}x${size}/com.ratulsardar.pomodoro.png" \
    "$HOME/.local/share/icons/hicolor/${size}x${size}/apps/"
done

kbuildsycoca6 --noincremental
```

If the entry points at `Exec=pomodoro`, ensure the binary is reachable on `PATH`
(for example with a temporary symlink or by using an absolute `Exec` in the test
entry). An absolute `Icon=/path/to/appicon.png` is a useful diagnostic: if that
renders but the theme name does not, the icon theme/cache is the problem, not the
window.

Clean up:

```sh
rm -f ~/.local/share/applications/com.ratulsardar.pomodoro.desktop
find ~/.local/share/icons/hicolor -path '*/apps/com.ratulsardar.pomodoro.png' -delete
kbuildsycoca6 --noincremental
```

## Notifications

The notification service is wrapped by `notifierHub`. On Linux it needs the session
D-Bus and a notification daemon. Startup failure is logged and swallowed so the timer
still runs.

To test manually:

```sh
notify-send "Pomodoro" "Notification path is working"
```

Working options include:

```go
notifications.NotificationOptions{
    ID:                 "pomodoro.complete",
    Title:              "Focus complete",
    Body:               "Time for a break.",
    InterruptionLevel:  notifications.InterruptionLevelActive,
    Sound:              &notifications.NotificationSound{Silent: true},
}
```

`ID` and `Title` must be non-empty. The app plays its own WebAudio chime, so the
native notification sound is intentionally silent.

## Screenshots and UI checks

On KDE Wayland, capture the active window:

```sh
spectacle -b -n -a -o /tmp/opencode/pomodoro.png
```

Then inspect `/tmp/opencode/pomodoro.png`. Do not rely on X11-only tools such as
`xdotool` in this session.

The app logs:

```text
Overriding existing handler for signal 10. Set JSC_SIGNAL_FOR_GC if you want WebKit to use a different signal.
```

This is normal on this stack.

Temporary screenshot hooks belong in `frontend/src/main.js` only during verification
and must be removed before finishing.

## Runtime data cleanup

The app writes:

```text
~/.config/Pomodoro/settings.json
~/.config/Pomodoro/history.json
~/.local/state/Pomodoro/backups/   (mirrors + dated history snapshots)
```

Never delete or rewrite these directories — they contain real user data, and the
backups exist so a config wipe cannot erase history. Run manual tests with isolated
directories instead:

```sh
TEST_ROOT="$(mktemp -d)"
POMODORO_CONFIG_DIR="$TEST_ROOT/config" \
POMODORO_BACKUP_DIR="$TEST_ROOT/backups" \
./bin/pomodoro
```

Remove only `$TEST_ROOT` when done. Also remove any temporary user-local desktop/icons
and XDG runtime leftovers created during icon testing. The application ID also creates
`~/.local/share/com.ratulsardar.pomodoro` or cache entries on some setups; clean those
only if they were created by a test run.

## End-to-end timer check

To verify completion, stats, persistence, and notification wiring:

1. Set focus duration to 1 minute (through the settings drawer or `settings.json`).
2. Start focus.
3. Wait for completion.
4. Confirm `history.json` contains today's completed focus and the UI stats change.
5. Confirm a notification/chime is attempted (sound depends on the session).
6. Restore normal durations or remove the test config.

Do not shorten the production defaults just to test.
