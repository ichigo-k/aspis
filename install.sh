#!/bin/sh
# Install asp (client) and/or aspd (server) from GitHub Releases.
#   curl -fsSL https://github.com/ichigo-k/aspis-releases/releases/latest/download/install.sh | sh
#   ... | sh -s -- --server     (aspd only)
#   ... | sh -s -- --both
# Never runs sudo. Installs to ~/.local/bin, or /usr/local/bin if you can write there.
set -eu

REPO="ichigo-k/aspis-releases"
WANT="asp"
for a in "$@"; do
  case "$a" in
    --server) WANT="aspd" ;;
    --both) WANT="asp aspd" ;;
    --client) WANT="asp" ;;
    -h|--help) echo "usage: install.sh [--client | --server | --both]"; exit 0 ;;
    *) echo "unknown option: $a" >&2; exit 2 ;;
  esac
done

die() { echo "install: $*" >&2; exit 1; }
need() { command -v "$1" >/dev/null 2>&1 || die "need '$1' but it is not installed"; }
need curl; need tar; need uname

case "$(uname -s)" in
  Linux) OS=linux ;;
  Darwin) OS=darwin ;;
  *) die "unsupported system $(uname -s). On Windows use install.ps1" ;;
esac
case "$(uname -m)" in
  x86_64|amd64) ARCH=amd64 ;;
  arm64|aarch64) ARCH=arm64 ;;
  *) die "unsupported CPU $(uname -m)" ;;
esac

if command -v sha256sum >/dev/null 2>&1; then
  sha() { sha256sum "$1" | cut -d' ' -f1; }
elif command -v shasum >/dev/null 2>&1; then
  sha() { shasum -a 256 "$1" | cut -d' ' -f1; }
else
  die "need sha256sum or shasum to check the download"
fi

# Newest tag: the /releases/latest page redirects to /releases/tag/<tag>.
TAG="${ASPIS_VERSION:-}"
if [ -z "$TAG" ]; then
  TAG="$(curl -fsSLI -o /dev/null -w '%{url_effective}' "https://github.com/$REPO/releases/latest" | sed 's|.*/||')"
fi
case "$TAG" in v[0-9]*) ;; *) die "could not find the latest release (is the repo public and released?)" ;; esac
VER="${TAG#v}"

if [ -n "${ASPIS_INSTALL_DIR:-}" ]; then
  DIR="$ASPIS_INSTALL_DIR"
elif [ -w /usr/local/bin ]; then
  DIR=/usr/local/bin
else
  DIR="$HOME/.local/bin"
fi
mkdir -p "$DIR" || die "cannot create $DIR"

TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT INT TERM
BASE="${ASPIS_DOWNLOAD_BASE:-https://github.com/$REPO/releases/download}/$TAG"
curl -fsSL -o "$TMP/checksums.txt" "$BASE/checksums.txt" || die "cannot download checksums.txt"

for tool in $WANT; do
  FILE="${tool}_${VER}_${OS}_${ARCH}.tar.gz"
  echo "Downloading $FILE"
  curl -fsSL -o "$TMP/$FILE" "$BASE/$FILE" || die "cannot download $FILE"
  EXPECT="$(awk -v f="$FILE" '$2 == f { print $1 }' "$TMP/checksums.txt")"
  [ -n "$EXPECT" ] || die "$FILE is not in checksums.txt"
  [ "$(sha "$TMP/$FILE")" = "$EXPECT" ] || die "checksum mismatch for $FILE, nothing installed"
  tar -xzf "$TMP/$FILE" -C "$TMP" "$tool" || die "cannot unpack $FILE"
  if command -v install >/dev/null 2>&1; then
    install -m 0755 "$TMP/$tool" "$DIR/$tool" || die "cannot write $DIR/$tool"
  else
    cp "$TMP/$tool" "$DIR/$tool" || die "cannot write $DIR/$tool"
    chmod 0755 "$DIR/$tool"
  fi
  echo "Installed $tool $VER to $DIR/$tool"
done

case ":$PATH:" in
  *":$DIR:"*) ;;
  *) echo "Note: $DIR is not in your PATH. Add this line to your shell profile:"
     echo "  export PATH=\"$DIR:\$PATH\"" ;;
esac
