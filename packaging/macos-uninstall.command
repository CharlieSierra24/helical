#!/bin/bash
# Double-click to remove Helical Browser Desktop (your remembered settings are kept).
APP="Helical Browser Desktop.app"
for dest in "${HELICAL_APPS_DIR:-/Applications}" "$HOME/Applications"; do
  case "$dest/$APP" in
    */Helical\ Browser\ Desktop.app) if [ -d "$dest/$APP" ]; then rm -rf "$dest/$APP" && echo "Removed $dest/$APP"; fi ;;
  esac
done
echo "Done."
