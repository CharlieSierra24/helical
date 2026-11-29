# Changelog

All notable changes, newest first. The same list is kept in `ROADMAP.md` under "Done recently". Versions before 0.10.0 were prototypes and are not listed.

## 0.12.9

The wheel is speed-sensitive in both builds: slow scrolling is gentle (one notch moves one item), fast scrolling speeds up, and a trackpad glide stays proportional. No setting.

## 0.12.8

File Details of a playlist has **Select tracks** (its files join the Select list); making a playlist now leaves only the playlist selected, not the music. **Delete** (Shift + Cut, or the Delete key; always asks first, no Trash) and **Rename** on Shift + Copy. Release checks added (`vulncheck.sh`).

## 0.12.7

Keypad + selects and keypad - unselects the item in front; Ctrl+Home goes to the home folder (both builds).

## 0.12.6

Playlists play like a song (next/back, skips what cannot play); Check playlist and Fix (saves a corrected copy: UTF-8, header, slashes, moved files found again, optional removal of missing and repeated tracks). Native build: no longer closes when the computer has no sound device.

## 0.12.5

One name dialog for New folder, New file, Rename and Playlist (optional `_yyyy-MM-dd` date, live preview of the result, shows where it will be saved, OK/Cancel); New file with a file-type list or your own extension; Rename (F2); New folder and New file are icon-only; "Move mode" button now reads "Move". Playlists are no longer always named after the folder.

## 0.12.4

Fix: Flatten on a folder that is itself a link (for example a Music folder pointing at another disk) showed an empty folder; it now lists what is inside, under the name you opened.

## 0.12.3

Accessibility baseline: the helix is mirrored as a real list for screen readers; keyboard alternatives for Shift, Ctrl and right-click (Space/Insert, Ctrl+arrows, Menu key, Move mode toggle, checksum Copy button); Enter and Space work on focused buttons; visible focus; spoken announcements; layout reflows at 200–400% zoom with a Details button; targets at least 24 px; honours reduced-motion and high-contrast. axe-core reports no violations. Native: the same keyboard alternatives and Move mode; screen readers still need the browser build.

## 0.12.2

Welcome card once a day (7-second timeout, close button) that doubles as the About, opened from a discreet ? at the bottom-left or the ? key.

## 0.12.1

Limit notice (fixed, readable by screen readers), live scan progress with Cancel for Flatten, confirmation before moving 1,000+ items. Measured: a 20,000-file Flatten scans in about 70 ms on a warm local disk and the helix stays at 60 fps (headless browser); the 20,000 cap stays.

## 0.12.0

Filter wildcards, copy folders out of archives, M3U playlists + track list, right-click copy on checksums, feature-tour video.

## 0.11.0

Cut, to Zip / Move to Zip.

## 0.10.0

Flatten.
