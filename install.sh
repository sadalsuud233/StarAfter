#!/bin/sh
# Use a release bundle, a local Go checkout, or a tagged GitHub release.
set -eu
root=$(CDPATH='' cd -P "$(dirname "$0")" && pwd)
case "$(uname -s)" in
  Linux) os=linux ;;
  Darwin) os=darwin ;;
  *) echo 'Use install.ps1 on Windows.' >&2; exit 1 ;;
esac
case "$(uname -m)" in
  x86_64|amd64) arch=amd64 ;;
  arm64|aarch64) arch=arm64 ;;
  *) echo 'Supported architectures: amd64 and arm64' >&2; exit 1 ;;
esac
asset="starafter-$os-$arch"
bin="$root/dist/$asset"
sums="$root/dist/SHA256SUMS"
repo=${STARAFTER_REPO:-}
version=${STARAFTER_VERSION:-v0.1.3}
work=$(mktemp -d "${TMPDIR:-/tmp}/starafter.XXXXXXXX")
trap 'rm -f "$work/$asset" "$work/SHA256SUMS"; rmdir "$work"' EXIT
trap 'exit 1' HUP INT TERM
if [ "${STARAFTER_FROM_SOURCE:-}" = 1 ] || { [ -z "$repo" ] && [ ! -f "$bin" ] && [ -f "$root/go.mod" ] && command -v go >/dev/null 2>&1; }; then
    bin="$work/$asset"
    (cd "$root" && go build -trimpath -o "$bin" ./cmd/starafter)
else
    if [ -n "$repo" ] || [ ! -f "$bin" ]; then
        # A source ZIP has no Git origin. Forks can set STARAFTER_REPO explicitly.
        repo=${repo:-sadalsuud233/StarAfter}
        case "$repo" in
          ''|*[!a-zA-Z0-9_./-]*|*/*/*|*/.|*/..|/*|*/) echo 'Set STARAFTER_REPO=OWNER/StarAfter or install Go.' >&2; exit 1 ;;
          */*) ;;
          *) exit 1 ;;
        esac
        case "$version" in ''|*[!a-zA-Z0-9.-]*|.|..) exit 1 ;; esac
        base="https://github.com/$repo/releases/download/$version"
        bin="$work/$asset"
        sums="$work/SHA256SUMS"
        curl --proto '=https' --proto-redir '=https' -fsSL "$base/SHA256SUMS-$os" -o "$sums"
        curl --proto '=https' --proto-redir '=https' -fsSL "$base/$asset" -o "$bin"
    fi
    expected=$(awk -v name="$asset" '{sub(/\r$/, "")} $2 == name {print $1}' "$sums")
    if command -v sha256sum >/dev/null 2>&1; then
        actual=$(sha256sum "$bin" | awk '{print $1}')
    else
        actual=$(shasum -a 256 "$bin" | awk '{print $1}')
    fi
    if [ -z "$expected" ] || [ "$expected" != "$actual" ]; then
        echo "SHA256 mismatch for $asset" >&2
        exit 1
    fi
    chmod u+x "$bin"
fi
"$bin" install "$@"
