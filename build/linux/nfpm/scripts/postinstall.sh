#!/bin/sh

# Refresh the desktop database so the application appears in menus.
if command -v update-desktop-database >/dev/null 2>&1; then
    echo "Updating desktop database..."
    update-desktop-database -q /usr/share/applications
else
    echo "Warning: update-desktop-database not found; the desktop file may not appear immediately." >&2
fi

# Refresh the icon cache so the launcher and title bar pick up the new icon.
if command -v gtk4-update-icon-cache >/dev/null 2>&1; then
    gtk4-update-icon-cache -f -t /usr/share/icons/hicolor >/dev/null 2>&1 || true
elif command -v gtk-update-icon-cache >/dev/null 2>&1; then
    gtk-update-icon-cache -f -t /usr/share/icons/hicolor >/dev/null 2>&1 || true
fi

# Refresh the MIME database for any registered URL schemes.
if command -v update-mime-database >/dev/null 2>&1; then
    update-mime-database -n /usr/share/mime >/dev/null 2>&1 || true
fi

exit 0
