#!/usr/bin/env bash
#
# Repeatable verification for the Pomodoro Wails app.
#
# Usage:
#   bash .opencode/skills/wails3-linux-desktop/scripts/verify.sh
#   bash .opencode/skills/wails3-linux-desktop/scripts/verify.sh --rpm
#
# --rpm also rebuilds and validates bin/pomodoro.rpm.

set -euo pipefail

ROOT="$(git -C "$(dirname "${BASH_SOURCE[0]}")" rev-parse --show-toplevel)"
cd "$ROOT"

export PATH="$(go env GOPATH)/bin:$PATH"

if ! command -v wails3 >/dev/null 2>&1; then
    echo "error: wails3 is not on PATH (expected at $(go env GOPATH)/bin/wails3)" >&2
    exit 1
fi

if ! command -v gofmt >/dev/null 2>&1; then
    echo "error: gofmt is not on PATH" >&2
    exit 1
fi

echo "==> gofmt"
unformatted="$(gofmt -l main.go notifier.go timerservice.go singleinstance*.go internal/)"
if [[ -n "$unformatted" ]]; then
    echo "error: these files need gofmt:" >&2
    echo "$unformatted" >&2
    exit 1
fi

echo "==> wails3 build (also creates frontend/dist for go:embed)"
wails3 build

echo "==> go test ./internal/..."
go test ./internal/...

echo "==> go vet ./..."
go vet ./...

if [[ "${1:-}" == "--rpm" ]]; then
    echo "==> wails3 task linux:create:rpm"
    wails3 task linux:create:rpm

    RPM="$ROOT/bin/pomodoro.rpm"
    if [[ ! -f "$RPM" ]]; then
        echo "error: $RPM was not created" >&2
        exit 1
    fi

    echo "==> desktop-file-validate"
    if command -v desktop-file-validate >/dev/null 2>&1; then
        desktop-file-validate "$ROOT/build/linux/com.ratulsardar.pomodoro.desktop"
    else
        echo "desktop-file-validate not installed; skipping"
    fi

    echo "==> rpm -qpl"
    rpm -qpl "$RPM"

    echo "==> packaged binary matches bin/pomodoro"
    TMP="$(mktemp -d)"
    trap 'rm -rf "$TMP"' EXIT
    (
        cd "$TMP"
        rpm2cpio "$RPM" | cpio -idm --quiet
    )
    cmp "$ROOT/bin/pomodoro" "$TMP/usr/bin/pomodoro"
    echo "hashes match"

    echo "==> rpm signature status"
    # Locally built packages are unsigned. Digests should still be OK.
    rpm -Kv "$RPM" || true
fi

echo "verification passed"
