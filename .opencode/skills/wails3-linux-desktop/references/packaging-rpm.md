# RPM Packaging Reference

This app ships as a Fedora RPM built with the Wails `nfpm` integration.

## Build and install

```sh
export PATH="$HOME/go/bin:$PATH"
cd "/home/ratul_sardar/Documents/Non Git Folder/golang-programs/Pomodoro-desktop-app"

wails3 task linux:create:rpm
sudo dnf install ./bin/pomodoro.rpm
```

`wails3 task linux:create:rpm` runs the frontend build, Go build, desktop-file
generation, and nfpm packaging. The output is `bin/pomodoro.rpm`.

The build environment does not permit non-interactive `sudo`. Check with
`sudo -n true` and hand the final install command to the user instead of trying to
collect a password.

## Package contents

| Installed path | Purpose |
| --- | --- |
| `/usr/bin/pomodoro` | Application binary |
| `/usr/share/applications/com.ratulsardar.pomodoro.desktop` | Launcher entry |
| `/usr/share/icons/hicolor/48x48/apps/com.ratulsardar.pomodoro.png` | Small icon |
| `/usr/share/icons/hicolor/128x128/apps/com.ratulsardar.pomodoro.png` | Menu icon |
| `/usr/share/icons/hicolor/256x256/apps/com.ratulsardar.pomodoro.png` | HiDPI menu icon |
| `/usr/share/icons/hicolor/512x512/apps/com.ratulsardar.pomodoro.png` | Large icon |
| `/usr/share/icons/hicolor/1024x1024/apps/com.ratulsardar.pomodoro.png` | Source-size icon |
| `/usr/share/licenses/pomodoro/LICENSE` | MIT license |

The generated desktop entry:

```ini
[Desktop Entry]
Type=Application
Name=Pomodoro
Exec=pomodoro
Icon=com.ratulsardar.pomodoro
Categories=Utility;
Comment=A focused Pomodoro timer for the desktop
Terminal=false
Keywords=pomodoro;timer;focus;productivity;
Version=1.0
GenericName=Pomodoro Timer
StartupNotify=false
StartupWMClass=com.ratulsardar.pomodoro
```

`Icon=` is an icon-theme name, not a filesystem path. The installed PNG filenames must
match it exactly. `StartupWMClass` must match the Wails application ID used by the
window; otherwise KDE cannot associate the window with the desktop entry.

## nfpm configuration

`build/linux/nfpm/nfpm.yaml` controls package metadata and contents. Important parts:

- `name: pomodoro`
- `arch: ${GOARCH}` — nfpm converts Go `amd64` to RPM `x86_64`
- `version`/`release` — bump both when publishing a new build
- `maintainer` — use a literal name/email for reproducibility
- `depends` — Debian defaults plus an `rpm` override for `gtk4` and `webkitgtk6.0`
- `contents` — binary, desktop file, icons, and license
- `scripts.postinstall` / `scripts.postremove` — desktop and icon cache refresh

Do not use `${GIT_COMMITTER_NAME}` / `${GIT_COMMITTER_EMAIL}` in `maintainer`.
Those are environment-dependent and produce different metadata in different shells.

## Taskfile path quoting

The repository lives under a directory containing spaces
(`/home/.../Documents/Non Git Folder/...`). Every path passed to `wails3` must remain
quoted in `build/linux/Taskfile.yml`:

```yaml
- wails3 tool package -name "{{.APP_NAME}}" -format rpm -config "./build/linux/nfpm/nfpm.yaml" -out "{{.ROOT_DIR}}/bin"
- wails3 generate appimage -binary "{{.APP_NAME}}" -icon "{{.ICON}}" -desktopfile "{{.DESKTOP_FILE}}" -outputdir "{{.OUTPUT_DIR}}" -builddir "{{.ROOT_DIR}}/build/linux/appimage/build"
- mkdir -p "{{.ROOT_DIR}}/build/linux/appimage"
```

Unquoted `{{.ROOT_DIR}}` split at the space. The packaging command still exited `0`,
but wrote the RPM to `/home/<user>/Documents/Non/pomodoro.rpm`. Always verify the
artifact path and timestamp after changing a command line.

## Validation commands

```sh
# metadata and architecture
rpm -qpi bin/pomodoro.rpm
rpm -qp --qf 'arch=%{ARCH} version=%{VERSION}-%{RELEASE}\n' bin/pomodoro.rpm

# installed file list
rpm -qpl bin/pomodoro.rpm

# dependencies and scriptlets
rpm -qp --requires bin/pomodoro.rpm
rpm -qp --scripts bin/pomodoro.rpm

# signature status (unsigned local build: signatures NOTFOUND, digests OK)
rpm -Kv bin/pomodoro.rpm

# desktop entry
desktop-file-validate build/linux/com.ratulsardar.pomodoro.desktop

# inspect package contents without installing
rm -rf /tmp/pomodoro-rpm
mkdir -p /tmp/pomodoro-rpm
cd /tmp/pomodoro-rpm
rpm2cpio /path/to/bin/pomodoro.rpm | cpio -idm --quiet
find . -type f -printf '%p %s\n' | sort
```

The packaged binary should be byte-identical to `bin/pomodoro`:

```sh
sha256sum bin/pomodoro /tmp/pomodoro-rpm/usr/bin/pomodoro
```

## Version bumps

Update both:

- `build/config.yml` → `info.version`
- `build/linux/nfpm/nfpm.yaml` → `version` (and `release` if needed)

Then rebuild. Upgrade an installed copy with:

```sh
sudo dnf upgrade ./bin/pomodoro.rpm
```

Uninstall with:

```sh
sudo dnf remove pomodoro
```

## Other package formats

`wails3 task package` additionally drives `.deb`, AppImage, and Arch packaging. The
AppImage step needs `linuxdeploy`, which the Wails task downloads. For the current
Fedora target, `wails3 task linux:create:rpm` is the fast, relevant path.

## Local integration test without installing

If `sudo` is unavailable, test the desktop entry and icon in the user's home:

1. Copy the desktop entry to `~/.local/share/applications/`.
2. Copy icons to `~/.local/share/icons/hicolor/<size>/apps/`.
3. Run `kbuildsycoca6 --noincremental`.
4. Launch the app and check the KDE titlebar/launcher icon.
5. Remove the temporary files and refresh the cache again.

A temporary entry with `Icon=/absolute/path/to/appicon.png` proves icon rendering; the
packaged entry uses the theme name `com.ratulsardar.pomodoro` instead.
