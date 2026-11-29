# Helical Browser Desktop — Roadmap

Living list. Current release: **0.12.9**. Order is a suggestion, not a commitment.
Research and design notes: [`docs/PLAN-remote-access-and-accessibility.md`](docs/PLAN-remote-access-and-accessibility.md).

Helical is meant to be **quick, visual and fun**. We serve the person using it, not a feature count.

## Rules every feature must pass

1. **Who is this for, and what goes wrong without it?** If we can't name the person and the problem, it waits.
2. **A setting is a design failure.** Prefer one good default. Add a setting only for a real trade-off (limits, security choices).
3. **Invisible until needed.** No permanent clutter. Connections, for example, appear only once someone has used them.
4. **Everything is built twice.** Browser and native parity is a real cost; a feature must earn it.
5. **Each dependency is a long-term commitment** to keep patched. Fewer is better.
6. **Stay fast and fun.** If it slows the helix or startup, it doesn't ship as-is.

## 0.13 plan (in this order)

| # | Feature | Notes |
|---|---------|-------|
| 1 | **Flatten measurement and limit notice** | Time 1k / 20k / 200k-file trees first, then set a sensible Flatten cap. When a limit is hit, show a plain banner in a fixed place, e.g. *"Showing the first 20,000 items, Flatten stopped here."* Also announced to screen readers. Live "scanned N files…" with Cancel during long scans. Warn before Select-all on very large views. |
| 2 | **Accessibility baseline** (browser build done in 0.12.3; in-app reduce-motion, contrast and scale arrive with item 3) | Accessible list mirror of the canvas helix, keyboard parity for Shift/Ctrl/right-click features, visible focus, real accessible names, honour OS reduced-motion / contrast / zoom. Target WCAG 2.2 AA for the browser build. Mostly automatic, few new options. |
| 3 | **Minimal Settings pop-up** | A modal dialog (not a slide-out) from a gear button in a fixed place. Only what is needed: reduce motion, contrast, UI scale, the limits. |
| 4 | **SFTP: connect, browse, preview, copy in and copy out** | Needs the storage-backend refactor underneath. FTP is parked. Details below. |
| 5 | **Minimal connections entry point** | A small "Connect to server…" control plus a list of open connections, so you can leave a server and come back (see below). Appears only once a connection exists, per rule 3. A fuller Places slide-out stays for later. |
| 6 | ~~Playlist: add its tracks to the Select list~~ | Done in 0.12.8 as **Select tracks**, brought forward at Cameron's request. |
| 7 | ~~Key to return to the home folder~~ | Done in 0.12.7 as Ctrl+Home (Shift+Home keeps extending the selection). |
| 8 | **De-duplicate a folder tree** | Find files with identical content under a folder. Groups by size first, then a checksum, so only same-size files are read. Shows each group with where every copy lives, and never deletes: you choose which copies to keep, they go on the Select list, and Move to Zip or Cut + Paste (Helical's only ways to remove originals) do the rest. Open points: treat hard links to one file as one copy, skip symlinks, reuse the Flatten limits, show progress and allow cancel on big trees, and a byte-by-byte check before anything is called a duplicate. Browser and native both. Asked for by Cameron; start with a design pass after SFTP.
| 9 | **Offer to jump to a path on the clipboard** (idea) | When the app regains focus and the clipboard holds a valid path, offer to go there, including `sftp://` once SFTP exists. Cameron's thought, not yet a commitment. Concerns to settle first: the browser only reads the clipboard after a permission prompt and a user gesture, so "on focus" is not possible there without nagging; reading the clipboard unasked is a privacy cost and against "invisible until needed"; Ebitengine has no clipboard access, so native needs a new dependency (rule 5); and FTP is parked and WebDAV is not planned, so only local and SFTP paths could work. A smaller alternative to weigh: a "Go to…" box (Ctrl+L) where you paste a path, which needs no clipboard permission and also serves typed paths. Decide after SFTP.
| 10 | **WebDAV and FTP** (maybe, down the road) | More remote backends once SFTP has proved the storage layer. Only if someone has a real need. WebDAV covers many NAS boxes and cloud drives; FTP is old and unencrypted, so plain FTP would stay off by default, with FTPS preferred. Each is another protocol to keep patched (rule 5) and to build twice (rule 4). Not schedule **Reminder for Cameron when we get here:** plain FTP sends passwords and files unencrypted, so it stays off by default; turning it on needs a deliberate step and a clear warning, and FTPS is the preferred way in. Also weigh the cost of another protocol to patch and build twice, and FTP's passive/active quirks behind routers. |

### Connection behaviour for 0.13

- **Navigate away and return.** A connection stays open while the app is open. Leave for a local folder (or another server) and come back without logging in again.
  - Sessions are kept per connection, with keep-alives (SSH keep-alive).
  - Credentials stay in memory for the app session, so returning never re-prompts. Nothing is written to disk unless you opt in later.
  - The last folder and its listing are remembered per connection, so Back is instant.
  - If the link drops, reconnect automatically once, then show a plain notice with a Reconnect button.
  - Disconnect is always visible; all connections close when the app exits.
- **SFTP sign-in:** password, key file (+ passphrase) and ssh-agent. Host-key prompt on first connect (fingerprint shown); a changed key is a hard stop. Never skips verification.
- **Copy in and copy out.** Copy out (server to your computer) and copy in (your computer to the server) both work. Rules carry over from local copying: nothing is ever overwritten (a "(copy)" name is used instead), data goes to a temporary name and is renamed only when complete, and the upload size is checked afterwards. A failed or cancelled transfer leaves no half-file behind where possible.
- **Not in 0.13 on a server:** Cut / Move, Move to Zip, delete and rename. Moving removes the original, which is the riskiest thing to get wrong over a network, so it waits until copying has proven itself.
- **Remote always looks remote:** connection name and protocol in the breadcrumb, a persistent marker while on a server.
- **Raspberry Pi note:** `raspberrypi.local`-style names depend on the operating system resolving mDNS; an IP address always works.

## After that, if it proves useful

| Feature | Notes |
|---------|-------|
| **Places slide-out** with saved connections | Fuller version of the 0.13 entry point: saved profiles, "Remember" in the OS keystore (opt-in). |
| **Cut / Move, rename, delete on remote** | Copy in and out ship in 0.13; anything that removes an original comes after, with verification. |
| **Optional sounds** | Short, quiet, off by default, never the only signal. Only after the limit banner exists. |

## Parked — build when someone needs it

- Built-in **SMB** client (and network discovery); first confirm UNC / mounted shares already work.
- **FTP / FTPS** (with anonymous login and a plain-FTP warning), if a need appears. The plan for it is in the plan document.
- **WebDAV**.
- LibreOffice optional **"Rendered"** mode for Office documents (agreed earlier; optional extra, Page | Rendered | Text, only when `soffice` is installed).
- Native-build form widgets for connections and settings (decide with the browser build proven first).
- Connection-aware transfer queue (pause/resume, retry); server-side checksums.

## Done recently

- 0.12.9 — the wheel is speed-sensitive in both builds: slow scrolling is gentle (one notch moves one item), fast scrolling speeds up, and a trackpad glide stays proportional. No setting.
- 0.12.8 — File Details of a playlist has **Select tracks** (its files join the Select list); making a playlist now leaves only the playlist selected, not the music. **Delete** (Shift + Cut, or the Delete key; always asks first, no Trash) and **Rename** on Shift + Copy. Release checks added (`vulncheck.sh`).
- 0.12.7 — keypad + selects and keypad - unselects the item in front; Ctrl+Home goes to the home folder (both builds).
- 0.12.6 — playlists play like a song (next/back, skips what cannot play); Check playlist and Fix (saves a corrected copy: UTF-8, header, slashes, moved files found again, optional removal of missing and repeated tracks). Native build: no longer closes when the computer has no sound device.
- 0.12.5 — one name dialog for New folder, New file, Rename and Playlist (optional `_yyyy-MM-dd` date, live preview of the result, shows where it will be saved, OK/Cancel); New file with a file-type list or your own extension; Rename (F2); New folder and New file are icon-only; "Move mode" button now reads "Move". Playlists are no longer always named after the folder.
- 0.12.4 — fix: Flatten on a folder that is itself a link (for example a Music folder pointing at another disk) showed an empty folder; it now lists what is inside, under the name you opened.
- 0.12.3 — accessibility baseline: the helix is mirrored as a real list for screen readers; keyboard alternatives for Shift, Ctrl and right-click (Space/Insert, Ctrl+arrows, Menu key, Move mode toggle, checksum Copy button); Enter and Space work on focused buttons; visible focus; spoken announcements; layout reflows at 200–400% zoom with a Details button; targets at least 24 px; honours reduced-motion and high-contrast. axe-core reports no violations. Native: the same keyboard alternatives and Move mode; screen readers still need the browser build.
- 0.12.2 — welcome card once a day (7-second timeout, close button) that doubles as the About, opened from a discreet ? at the bottom-left or the ? key.
- 0.12.1 — limit notice (fixed, readable by screen readers), live scan progress with Cancel for Flatten, confirmation before moving 1,000+ items. Measured: a 20,000-file Flatten scans in about 70 ms on a warm local disk and the helix stays at 60 fps (headless browser); the 20,000 cap stays.
- 0.12.0 — filter wildcards, copy folders out of archives, M3U playlists + track list, right-click copy on checksums, feature-tour video.
- 0.11.0 — Cut, to Zip / Move to Zip.
- 0.10.0 — Flatten.

## Release checks

Every release runs, in this order: `go vet` and the tests for both builds, then `./vulncheck.sh` (Go's govulncheck on both programs, for Linux and Windows, and on the finished binaries). `build-installers.sh` runs the vulnerability check itself and stops on a finding; `-k` skips it and must be mentioned in the release notes. A finding is usually fixed by building with a newer Go (the binaries carry the standard library of the Go that built them) or by updating Ebitengine / x/image. Needs network access to vuln.go.dev.
