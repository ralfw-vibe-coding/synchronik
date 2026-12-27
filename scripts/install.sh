#!/bin/sh
# Builds synk from this repository and installs it for the current user (macOS, Linux).
# No admin rights needed. See docs/installation.md.
#
#   scripts/install.sh                     build and install synk
#   scripts/install.sh --install-prereqs   additionally install missing Go and Git LFS
#   scripts/install.sh --app               also build the desktop app (macOS) and put it
#                                          into ~/Applications (needs the Xcode Command
#                                          Line Tools: xcode-select --install)
#
# Environment:
#   SYNK_PREFIX   install prefix (default: $HOME/.local) -> binaries go to $SYNK_PREFIX/bin
set -eu

PREFIX="${SYNK_PREFIX:-$HOME/.local}"
BIN="$PREFIX/bin"
INSTALL_PREREQS=0
APP=0
MIN_GIT="2.38"
MIN_GO="1.27"

say()  { printf '%s\n' "$*"; }
fail() { printf 'error: %s\n' "$*" >&2; exit 1; }

for arg in "$@"; do
  case "$arg" in
    --install-prereqs) INSTALL_PREREQS=1 ;;
    --app) APP=1 ;;
    -h|--help) sed -n '2,12p' "$0" | sed 's/^# \{0,1\}//'; exit 0 ;;
    *) fail "unknown option: $arg" ;;
  esac
done

REPO="$(cd "$(dirname "$0")/.." && pwd)"
[ -f "$REPO/go.mod" ] || fail "run this script from the synk repository (go.mod not found)"

case "$(uname -s)" in
  Darwin) OS=darwin ;;
  Linux)  OS=linux ;;
  *) fail "unsupported OS $(uname -s); on Windows use scripts/install.ps1" ;;
esac
case "$(uname -m)" in
  arm64|aarch64) ARCH=arm64 ;;
  x86_64|amd64)  ARCH=amd64 ;;
  *) fail "unsupported CPU architecture $(uname -m)" ;;
esac

[ "$APP" = 0 ] || [ "$OS" = darwin ] || fail "--app: the desktop app can be built on macOS only so far"
if [ "$APP" = 1 ]; then
  xcrun --find clang >/dev/null 2>&1 || fail "the app needs the Xcode Command Line Tools: run 'xcode-select --install', then this script again"
fi

ORIG_PATH="$PATH"
mkdir -p "$BIN"
PATH="$BIN:$PREFIX/go/bin:$PATH"
export PATH

# version_ge A B: true if version A >= version B (major.minor compared numerically)
version_ge() {
  a_major=${1%%.*}; a_rest=${1#*.}; a_minor=${a_rest%%.*}
  b_major=${2%%.*}; b_rest=${2#*.}; b_minor=${b_rest%%.*}
  [ "$a_major" -gt "$b_major" ] || { [ "$a_major" -eq "$b_major" ] && [ "$a_minor" -ge "$b_minor" ]; }
}

sha256_of() {
  if command -v shasum >/dev/null 2>&1; then shasum -a 256 "$1" | cut -d' ' -f1
  else sha256sum "$1" | cut -d' ' -f1; fi
}

download_dir() { mktemp -d "${TMPDIR:-/tmp}/synk-install.XXXXXX"; }

install_go() {
  say "Installing Go into $PREFIX/go ..."
  [ ! -e "$PREFIX/go" ] || fail "$PREFIX/go already exists but no usable Go was found; remove it or fix PATH"
  v="$(curl -fsSL 'https://go.dev/VERSION?m=text' | head -1)"
  file="$v.$OS-$ARCH.tar.gz"
  d="$(download_dir)"
  curl -fsSL -o "$d/$file" "https://dl.google.com/go/$file"
  want="$(curl -fsSL "https://dl.google.com/go/$file.sha256")"
  got="$(sha256_of "$d/$file")"
  [ "$want" = "$got" ] || { rm -rf "$d"; fail "checksum mismatch for $file"; }
  tar -C "$PREFIX" -xzf "$d/$file"
  rm -rf "$d"
  ln -sf "$PREFIX/go/bin/go" "$BIN/go"
  ln -sf "$PREFIX/go/bin/gofmt" "$BIN/gofmt"
}

install_git_lfs() {
  say "Installing Git LFS into $BIN ..."
  tag="$(curl -fsSI https://github.com/git-lfs/git-lfs/releases/latest | tr -d '\r' | sed -n 's#^[Ll]ocation: .*/tag/##p')"
  [ -n "$tag" ] || fail "cannot determine latest Git LFS release"
  if [ "$OS" = darwin ]; then file="git-lfs-$OS-$ARCH-$tag.zip"; else file="git-lfs-$OS-$ARCH-$tag.tar.gz"; fi
  base="https://github.com/git-lfs/git-lfs/releases/download/$tag"
  d="$(download_dir)"
  curl -fsSL -o "$d/$file" "$base/$file"
  curl -fsSL -o "$d/sha256sums.asc" "$base/sha256sums.asc"
  want="$(grep "[ *]$file\$" "$d/sha256sums.asc" | cut -d' ' -f1)"
  got="$(sha256_of "$d/$file")"
  [ -n "$want" ] && [ "$want" = "$got" ] || { rm -rf "$d"; fail "checksum mismatch for $file"; }
  mkdir "$d/x"
  if [ "$OS" = darwin ]; then unzip -q "$d/$file" -d "$d/x"; else tar -C "$d/x" -xzf "$d/$file"; fi
  lfs="$(find "$d/x" -type f -name git-lfs | head -1)"
  install -m 755 "$lfs" "$BIN/git-lfs"
  rm -rf "$d"
}

# --- Git (cannot be installed by this script) ---------------------------------
command -v git >/dev/null 2>&1 || fail "git not found. macOS: run 'xcode-select --install'. Linux: install git with your package manager."
git_v="$(git version | sed -n 's/^git version \([0-9]*\.[0-9]*\).*/\1/p')"
version_ge "$git_v" "$MIN_GIT" || fail "git $git_v is too old, $MIN_GIT or newer is required"
say "git $git_v: ok"

# --- Git LFS --------------------------------------------------------------------
if ! git lfs version >/dev/null 2>&1; then
  [ "$INSTALL_PREREQS" = 1 ] || fail "Git LFS not found. Re-run with --install-prereqs or see docs/installation.md"
  install_git_lfs
fi
git lfs version >/dev/null 2>&1 || fail "Git LFS still not usable"
if [ -z "$(git config --global --get filter.lfs.process || true)" ]; then
  git lfs install >/dev/null
fi
say "$(git lfs version | cut -d' ' -f1): ok"

# --- Go -------------------------------------------------------------------------
go_ok=0
if command -v go >/dev/null 2>&1; then
  go_v="$(go env GOVERSION | sed 's/^go//')"
  version_ge "$go_v" "$MIN_GO" && go_ok=1
fi
if [ "$go_ok" = 0 ]; then
  [ "$INSTALL_PREREQS" = 1 ] || fail "Go $MIN_GO or newer not found. Re-run with --install-prereqs or see docs/installation.md"
  install_go
  go_v="$(go env GOVERSION | sed 's/^go//')"
fi
say "go $go_v: ok"

# --- Build and install synk -------------------------------------------------------
cd "$REPO"
version="$(git describe --tags --always --dirty 2>/dev/null || echo dev)"
say "Building synk $version ..."
CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=$version" -o "$BIN/synk" ./cmd/synk
"$BIN/synk" version

say ""
say "synk installed to $BIN/synk"
case ":$ORIG_PATH:" in
  *":$BIN:"*) ;;
  *)
  say "Note: $BIN is not in your PATH. Add this line to your shell profile (e.g. ~/.zshrc):"
  say "  export PATH=\"$BIN:\$PATH\""
  ;;
esac

# --- The desktop app (macOS) ------------------------------------------------------------
if [ "$APP" = 1 ]; then
  say ""
  say "Building the app ..."
  "$REPO/gui/build_mac.sh"
  dest="$HOME/Applications"
  mkdir -p "$dest"
  running=0
  if pgrep -f "$dest/Synchronik.app/Contents/MacOS/synchronik" >/dev/null 2>&1; then
    running=1
    say "Quitting the running Synchronik ..."
    osascript -e 'tell application id "org.synchronik.app" to quit' >/dev/null 2>&1 || true
    sleep 2
  fi
  rm -rf "$dest/Synchronik.app"
  ditto "$REPO/gui/build/Synchronik.app" "$dest/Synchronik.app"
  say "Synchronik.app installed to $dest"
  if [ "$running" = 1 ]; then open "$dest/Synchronik.app"; else say "Start it with: open \"$dest/Synchronik.app\" (or from Finder, Applications)"; fi
fi
