#!/bin/sh
# Installs @NAME@ for your account, or for everyone with --system (needs root). Remove it again with --uninstall.
#   ./install.sh              install for you (in ~/.local, no root needed)
#   sudo ./install.sh --system   install for all users (in /usr/local)
#   ./install.sh --uninstall  remove (add --system for a system-wide install)
set -eu

NAME="@NAME@"
ID="@ID@"
BIN="@BIN@"
EXEC_ARGS="@ARGS@"
WMCLASS="@WMCLASS@"

here=$(cd "$(dirname "$0")" && pwd)
mode=user
action=install
for a in "$@"; do
  case "$a" in
    --system) mode=system ;;
    --uninstall) action=uninstall ;;
    -h|--help) sed -n '2,6p' "$0"; exit 0 ;;
    *) echo "unknown option: $a (try --help)" >&2; exit 2 ;;
  esac
done

if [ "$mode" = system ]; then
  [ "$(id -u)" = 0 ] || { echo "--system needs root: run it with sudo." >&2; exit 1; }
  prefix=/usr/local
  data=/usr/local/share
else
  : "${HOME:?HOME is not set}"
  prefix="$HOME/.local"
  data="${XDG_DATA_HOME:-$HOME/.local/share}"
fi
bindir="$prefix/bin"
apps="$data/applications"
icons="$data/icons/hicolor"

refresh() {
  command -v update-desktop-database >/dev/null 2>&1 && update-desktop-database "$apps" >/dev/null 2>&1 || true
  command -v gtk-update-icon-cache >/dev/null 2>&1 && gtk-update-icon-cache -q -t -f "$icons" >/dev/null 2>&1 || true
  if [ "$mode" = user ]; then # KDE Plasma keeps its own cache of launchers and icons
    for k in kbuildsycoca6 kbuildsycoca5; do
      if command -v "$k" >/dev/null 2>&1; then "$k" >/dev/null 2>&1 || true; break; fi
    done
  fi
}

if [ "$action" = uninstall ]; then
  rm -f "$bindir/$BIN" "$apps/$ID.desktop"
  for n in 48 64 128 256; do rm -f "$icons/${n}x${n}/apps/$ID.png"; done
  refresh
  echo "$NAME was removed. Your settings (in your config folder) were kept."
  exit 0
fi

[ -f "$here/$BIN" ] || { echo "cannot find $BIN next to this script" >&2; exit 1; }
mkdir -p "$bindir" "$apps"
install -m 755 "$here/$BIN" "$bindir/$BIN"
for n in 48 64 128 256; do
  mkdir -p "$icons/${n}x${n}/apps"
  install -m 644 "$here/icons/$n.png" "$icons/${n}x${n}/apps/$ID.png"
done
{
  echo "[Desktop Entry]"
  echo "Type=Application"
  echo "Name=$NAME"
  echo "Comment=Browse folders as a 3D helix"
  echo "Exec=\"$bindir/$BIN\"${EXEC_ARGS:+ $EXEC_ARGS}"
  echo "Icon=$ID"
  echo "Terminal=false"
  echo "Categories=Utility;FileTools;System;"
  [ -n "$WMCLASS" ] && echo "StartupWMClass=$WMCLASS"
} > "$apps/$ID.desktop"
chmod 644 "$apps/$ID.desktop"
refresh
echo "$NAME is installed:"
echo "  program   $bindir/$BIN"
echo "  launcher  $apps/$ID.desktop (look for it in your applications menu)"
case ":$PATH:" in *":$bindir:"*) ;; *) echo "Note: $bindir is not in your PATH; use the menu entry or run $bindir/$BIN" ;; esac
