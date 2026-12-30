#!/usr/bin/env bash
# The packages of the web workspace (web/node_modules): the one place that installs them, called by web.sh and renders.sh of this
# directory, by make web-ci and by the jobs of the pipeline that need the packages (.github/scripts/journeys-install.sh among them).
#
#   web-packages.sh        installs when web/node_modules is missing or older than web/package-lock.json
#   web-packages.sh --ci   installs in any case (make web-ci)
#
# A link is refused: npm ci empties the folder it installs into, and through a link it emptied the main checkout's under every worktree
# that used it (2026-12-26). A git worktree whose packages are missing or old takes the main checkout's by clone, never by link, when
# both have the same lock file and the main checkout's packages are not older than it; nothing is fetched then.
# UI_NO_INSTALL=1 forbids the install, not the clone: the script stops and says what is missing, and --ci accepts packages that are
# up to date.
# docs/developer/web-ui.md#the-packages-of-the-workspace
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd -P)"
# shellcheck source=deploy/ui-dev/instance.sh
. "$root/deploy/ui-dev/instance.sh"
packages="$root/web/node_modules"

case "${1:-}" in
  "") again=0 ;;
  --ci) again=1 ;;
  *) echo "usage: web-packages.sh [--ci]" >&2; exit 2 ;;
esac
case "${UI_NO_INSTALL:-}" in "" | 0) forbidden=0 ;; *) forbidden=1 again=0 ;; esac

if [ -L "$packages" ]; then
  echo "web-packages: web/node_modules is a symbolic link to $(readlink "$packages"), and an install would empty the folder it leads to:" \
    "nothing was installed or deleted. Remove the link (rm $packages) and run this again: a worktree clones the main checkout's packages" \
    "where the lock files are equal, and make web-ci installs them anywhere" >&2
  exit 1
fi
web="$(cd "$root/web" && pwd -P)"
if [ "$web" != "$root/web" ]; then
  echo "web-packages: web/ of this checkout leads to $web, and an install would empty the packages there: nothing was installed or" \
    "deleted. Make $root/web a folder of the checkout again" >&2
  exit 1
fi

# installed <checkout> succeeds when the checkout's packages are there and not older than its lock file. npm writes
# node_modules/.package-lock.json at the end of an install, so a folder without it is no finished one.
installed() {
  [ -f "$1/web/node_modules/.package-lock.json" ] && ! [ "$1/web/package-lock.json" -nt "$1/web/node_modules/.package-lock.json" ]
}

# clone_refused <main checkout> prints why its packages cannot be this checkout's, and nothing when they can.
clone_refused() {
  if ! cmp -s "$1/web/package-lock.json" "$root/web/package-lock.json"; then
    echo "the main checkout's web/package-lock.json is another one"
  elif [ "$again" = 1 ] && ! cmp -s "$1/web/package.json" "$root/web/package.json"; then
    # make web-ci also finds a package.json that disagrees with the lock file, which only npm ci sees.
    echo "the main checkout's web/package.json is another one"
  elif [ -L "$1/web/node_modules" ] || ! installed "$1"; then
    echo "the main checkout's web/node_modules is missing, a link or older than its lock file"
  fi
}

# clone <from> <to> copies the folder: a clone where the file system has them (APFS, Btrfs, XFS), else a plain copy.
clone() {
  if [ "$(uname -s)" = Darwin ]; then
    /bin/cp -cR "$1" "$2"
  else
    case "$(cp --help 2>&1 || true)" in
      *--reflink*) cp -a --reflink=auto "$1" "$2" ;;
      *) cp -R "$1" "$2" ;;
    esac
  fi
}

if installed "$root"; then
  [ "$again" = 1 ] || exit 0
  why="make web-ci installs in any case"
else
  why="web/node_modules is missing or older than web/package-lock.json"
  if ui_is_worktree "$root"; then
    main="$(ui_main "$root")"
    refused="$(clone_refused "$main")"
    if [ -z "$refused" ]; then
      mkdir -p "$root/.out"
      tmp="$(mktemp -d "$root/.out/web-packages.XXXXXX")"
      trap 'rm -rf "$tmp"' EXIT
      # Asked again after the copy: an install that began in the main checkout meanwhile removes its packages first.
      if clone "$main/web/node_modules" "$tmp/node_modules" && [ -z "$(clone_refused "$main")" ]; then
        rm -rf "$packages"
        mv "$tmp/node_modules" "$packages"
        touch "$packages/.package-lock.json"
        echo "web-packages: cloned web/node_modules from the main checkout, $main/web/node_modules; nothing was fetched" >&2
        exit 0
      fi
      rm -rf "$tmp"
      refused="the copy of the main checkout's web/node_modules failed"
    fi
    why="$why, and $refused"
  fi
fi

if [ "$forbidden" = 1 ]; then
  echo "web-packages: $why; UI_NO_INSTALL forbids the install, so nothing was installed. Run make web-ci without it" >&2
  exit 1
fi
echo "web-packages: $why; npm ci" >&2
cd "$root/web"
# npm ci skips an optional package whose download breaks off, says nothing and exits 0; installed-packages.mjs finds what is missing, so
# such an install is tried again like one that failed (Q-ARCH-639). npm's marker goes with the last failure: installed() would take the
# incomplete folder for a finished install.
if ! "$root/.github/scripts/fetch.sh" "npm ci of the web workspace" 300 3 bash -c 'npm ci && node scripts/installed-packages.mjs'; then
  rm -f node_modules/.package-lock.json
  exit 1
fi
