# Plan: Remote Access, Network Browsing and Accessibility

Status: **research and plan only — no code written.** Written against Helical 0.12.0.
Items marked **(verify)** come from general knowledge or thin search results and must be checked before we commit to them.

---

## 1. What we are adding

1. **Network browsing** — see file shares on other systems and servers.
2. **Connect by SFTP / FTP / FTPS with credentials** — your priority.
3. **A UI home for both** — a new slide-out.
4. **Accessibility** — make the interface usable with a keyboard, a screen reader, low vision, motor and motion sensitivities.

## 2. The key architectural change: a storage backend interface

Today Helical talks to the local disk (`os`), plus **archives as virtual folders** (`splitVirtual`, `archiveList`, `openMember` in `archive.go`). Remote locations are the same idea as archives, one level up: *a place whose contents come from somewhere else*.

Proposal: a small `backend` interface that local disk, archives and each remote protocol all implement.

```
List(path) -> entries      Stat(path)           Open(path) -> reader
Create(path) -> writer     Mkdir(path)          Rename(from, to)
Remove(path)               Close()              Caps() -> what this backend can do
```

`Caps()` matters: not every protocol can do everything (FTP has no rename-over, archives are read-only, SMB can server-side copy within one share). The UI greys out or hides actions a backend can't do, using the same mechanism the ops bar already uses.

**Addressing.** Remote paths become `remote://<connection-id>/<path>`. The connection ID points at a saved profile; **no password ever appears in a path, URL, log or API response.**

**What this touches.** The shared files `fileops.go`, `fileops_move.go`, `flatten.go`, `playlist.go`, previews and checksums currently assume local files. Making them backend-aware is the biggest piece of work and should be its own release, with the existing test suite as the safety net. Browser build is `fileops_http.go`/`main.go`; native build shares the Go files.

**Behaviour rules for remote (extending the existing safety rules):**

| Operation | Rule |
|---|---|
| Browse | Asynchronous with a visible "connecting/loading" state; cancellable (reuse `navCancel`). Timeouts on everything. |
| Copy out (remote → local) | Streams to a `.part` file, renamed on success; never overwrites (`(copy)` naming as now). |
| Paste in (local → remote) | Same: temp name on the server, rename on success where the protocol allows; otherwise verify size after upload. |
| Cut / Move | Copy, then **verify** (size always; checksum where cheap), then delete the original. Any doubt → keep the original. |
| Move to Zip | Zip locally first, verify, upload, verify, then remove originals. Initially local-sources-only. |
| Preview | Download to the existing cache (like `extractInner`) with a size cap; "too large to preview" otherwise. |
| Checksums | Need the whole file, so they download it. Warn for large remote files; offer cancel. |
| Flatten | Disabled or hard-capped on remote (a recursive walk over a network is slow and surprising). |
| Symlinks | Shown, never followed on remote. |
| Playlists (M3U) | Work on remote music only after copy-out; initially local-only. |

## 3. Network browsing (file shares)

Three layers, cheapest first:

**Step 0 — mounted / UNC paths (probably already works, verify).** On Windows `\\server\share` and mapped drives are ordinary paths; on Linux/macOS shares mounted by the desktop (GVfs, KIO, Finder) appear as folders. We should confirm Helical lists, previews and copies from them, and fix anything that assumes a drive letter or a local-fast disk (e.g. long scans, the stats breakdown on slow paths). This delivers real value with almost no new code. **Not yet tested.**

**Step 1 — built-in SMB client (no OS mount needed).**
- `hirochachacha/go-smb2` is a pure-Go SMB2/3 client (BSD-2-Clause) with Go-style I/O, `ListSharenames`, per-share mounting, `os`-compatible errors, and **server-side copy within the same share**. Pure Go means our `CGO_ENABLED=0` Windows builds keep working.
- Caveat: its last tagged release is over three years old; forks (`cloudsoda/go-smb2`, others) continue it with pre-1.0 releases. **(verify)** which one is healthiest and whether **SMB3 encryption** is supported (there is an open question about it upstream; I did not find the answer). Kerberos/domain sign-in appears only in some forks.
- Sign-in: NTLMv2 username/password, guest. Kerberos is "later, if asked".
- Testing without a real server: a young pure-Go SMB server library exists (`go-smb-server`), but real validation needs your Windows/Samba shares.

**Step 2 — discovery ("Network" view listing machines).** Honest status: automatic discovery is the unreliable part of every file manager. Windows uses WS-Discovery/NetBIOS, Linux/macOS use mDNS/Bonjour (`_smb._tcp`, `_sftp-ssh._tcp`, `_ftp._tcp`). **(verify — not researched in detail)**. Plan: ship "Add by address" first; add mDNS discovery as a bonus that fills a "Nearby" list, and say plainly when nothing is found rather than implying nothing exists.

**Out of scope for now:** NFS, AFP, cloud drives (could be future connectors).

## 4. SFTP / FTP / FTPS

### SFTP (first)
- Libraries: `golang.org/x/crypto/ssh` + `github.com/pkg/sftp` **(verify current versions/licences; both are BSD-style and pure Go)**.
- **Host key verification is the security-critical part.** We will *never* use `InsecureIgnoreHostKey`.
  - Use the standard `knownhosts` package. It has known edge-case bugs (e.g. a host with a key of a different type than the one stored is rejected; IPv6 formatting); `skeema/knownhosts` wraps it and fixes several.
  - The library has no built-in "ask the user" flow (a proposal for one exists upstream), so **we build the trust prompt**: first connection shows the key type and SHA-256 fingerprint → *Trust once / Trust and remember / Cancel*. **A changed key is a hard stop** with a plain-language warning, not a one-click override.
  - Use Helical's own known-hosts file by default; optionally read `~/.ssh/known_hosts`.
- Authentication: password; private key file (+ passphrase); **ssh-agent**; keyboard-interactive (for 2FA servers). Key files are referenced by path, never copied into our config.
- Keep-alives and reconnect on drop.

### FTP / FTPS
- `jlaffaye/ftp` (ISC licence) supports **explicit TLS** (`DialWithExplicitTLS`), **implicit TLS** (`DialWithTLS`) and a custom TLS config.
- Plain FTP sends the password in clear text. We allow it (people still have such servers) but the connection form shows a **clear warning** and the connected state shows an "unencrypted" marker. Default choice in the form: FTPS (explicit).
- TLS certificate checking on by default; self-signed certs need an explicit "trust this certificate" step showing the fingerprint (same pattern as SSH host keys).
- FTP quirks to plan for: passive vs active mode, differing directory-listing formats (MLSD is the sane one), no atomic rename-over, character-set issues. Test against at least two server types.

### Credentials: where secrets live
Three tiers, in order of preference:

1. **Ask each time (session only)** — held in memory, wiped on disconnect/exit. **Default**, safest.
2. **OS keystore, opt-in "Remember"** — macOS Keychain, Windows Credential Manager, Linux Secret Service (GNOME Keyring; KDE Wallet — **verify** KWallet's Secret Service support on your Kubuntu setup, since you run KDE).
   - `zalando/go-keyring` is simple (uses the `security` binary on macOS, D-Bus on Linux, Credential Manager on Windows). Newer cgo-free alternatives exist (`lexfrei/keychain`, which also removes the Windows 2,560-byte limit). `99designs/keyring` supports more back-ends (KWallet, pass, encrypted file).
   - Decision needed; leaning to a cgo-free option so cross-compiling stays easy.
3. **Nothing on disk ever in plain text.** Profile files hold host, port, protocol, username, key *path* — no secrets.

Also: passwords are never written to logs, never put in URLs or query strings (POST body only), never returned by any API, and are masked in the UI with an accessible Show/Hide toggle.

**Browser-build specific:** the local server already gates its API with a token. Connection endpoints must require it, must refuse non-localhost requests, and must not be reachable from a web page the user happens to have open (CSRF / DNS-rebinding). Worth a dedicated test.

## 5. Interface: how it fits

You mentioned slide-outs. I agree — it matches the New folder slide-out and keeps your "controls stay put, the mouse never moves" rule.

### Proposed: a "Places" slide-out
Separate from the file-operations slide-out (that one is about *acting on files*; this one is about *where you are*). Same pattern: edge tab, hover/click/keyboard to open, pin to keep.

```
┌─ Places ──────────────────────┐
│  🏠 Home                       │
│  💻 This computer              │
│  🌐 Network  (SMB shares)      │
│  ─────────────────────────────│
│  Saved connections             │
│   🔒 work-server   (SFTP) ●    │   ● = connected
│   🔒 nas           (SMB)       │
│   ⚠  old-ftp       (FTP)       │   ⚠ = unencrypted
│  ─────────────────────────────│
│  ＋ Connect to server…         │
└────────────────────────────────┘
```

**Connect form** (opens inside the slide-out, or as a dialog from it): Protocol (SFTP / FTPS / FTP / SMB) → Host → Port (auto-filled) → Username → Authentication (Password / Key file / Agent) → *Remember in keystore* checkbox → Name → **Connect** / **Test**. Inline, specific errors ("Host not found", "Login refused", "Host key changed — stop").

**Remote must always look remote.** This is a safety feature, not decoration:
- Breadcrumb starts with the connection name and a protocol icon (lock / warning).
- A persistent tint or badge on the helix rim and stats line while on a remote location.
- Action tips say what will happen ("Cut will delete from the server after upload is verified").
- A disconnect button always visible while connected.

**Native (Ebitengine) build.** It has no ready-made form widgets or masked password field. Options for you to choose between:
- (a) Build simple form widgets in Ebitengine (reuse the filter/name text inputs, add masking). Consistent look, more work, weakest accessibility.
- (b) Native build opens the same connect form in the system browser against its local server. Works and is accessible, but jarring.
- (c) Native build: connections from a profile file and command-line only, form later.
- *Leaning (a), done after the browser build proves the flow.*

## 6. Accessibility

### 6.1 Where we stand (from the code)
- The helix is drawn on a **`<canvas>`**. To a screen reader it is a blank rectangle — the main view of the app is currently invisible to assistive technology. This is the single biggest issue.
- Some groundwork exists: roughly 30 `aria-label` uses, a few `role`/`tabindex` uses, and `prefers-reduced-motion` handling for the drawer, tab and busy indicator — **but not for the helix animation itself** (to be confirmed by testing).
- Many controls rely on hover tips (not available to keyboard/touch/screen-reader users), colour (Type/Size/Age), modifier keys (Shift for Move to Zip, Shift/Ctrl multi-select) and right-click (copy checksum).
- The native build is drawn entirely by Ebitengine. I found **no established screen-reader integration for Ebitengine**. AccessKit is the cross-platform route other engines use (Godot, Ren'Py discussions), but it needs the application to build and keep updated an accessibility tree by hand, and I found no ready Ebitengine binding. **(verify)** Realistic stance: **the browser build is the fully accessible one**; the native build gets keyboard, contrast, scaling and reduced-motion support, and documents that screen-reader users should use the browser build until a native route exists.

### 6.2 Target
**WCAG 2.2 Level AA** for the browser build. Note WCAG 2.2 added: focus not obscured (2.4.11), dragging alternatives (2.5.7), and a **24×24 px minimum target size** (2.5.8). Meeting a standard's checklist is necessary but not proof people can use it — we should invite feedback from real assistive-technology users.

### 6.3 The plan, by need

**Screen reader users**
- **Parallel accessible list for the helix.** A visually hidden (or optionally visible) DOM list mirrors the current folder: `role="listbox"` (or grid) with `aria-activedescendant`. The front item reads as e.g. "holiday.jpg, image, 2.4 MB, modified 3 days ago, 5 of 142, selected". Arrow keys move through it in step with the helix.
- **Live announcements** (`aria-live="polite"`): "Opened Photos, 142 items", "Copied 3 items", "Connected to work-server", errors (assertive).
- Every icon-only button gets a real accessible name (tooltips don't count). Dialogs get `role="dialog"`, a label, focus moved in on open and returned on close, Esc to close.
- Slide-outs: the tab is a real button with `aria-expanded`/`aria-controls`; contents are in the tab order only when open.
- Connect form: proper `<label>`s, errors linked with `aria-describedby`, host-key fingerprint readable as text (grouped for speech).

**Keyboard-only users**
- Everything reachable and operable without a mouse, in a logical order, with a **visible focus indicator** that isn't hidden behind overlays.
- Keyboard equivalents for pointer features: **Space = toggle select, Shift+Arrows = range, Ctrl+Arrows then Space = pick-and-choose**; a keyboard way to open the context actions (checksum copy → a "Copy checksum" button/Enter-with-menu, not right-click only).
- Shortcut reference reachable with `?`.

**Motor / one-handed / sticky-keys users**
- **No feature that requires holding a modifier.** Shift-for-Move-to-Zip gets a persistent alternative (a separate "Move to Zip" action or a toggle that stays on until switched off). Same for multi-select.
- Targets at least 24×24 px (aim for 44) — slide-out tabs and checksum chiclets need auditing.
- No drag-only actions; no time-limited interactions; hover tips also appear on focus and can be dismissed (WCAG 1.4.13).

**Low vision**
- Text 4.5:1 contrast, UI components and focus 3:1. Honour the OS **forced-colors / prefers-contrast** settings and ship an in-app **High contrast** theme.
- Browser zoom to 200–400 % must not break the layout; an in-app **UI scale** setting (also for the native build).
- **Colour is never the only signal.** Type/Size/Age colours get a second cue (shape, pattern or text label), and the legend is real text.

**Motion sensitivity / vestibular**
- Respect `prefers-reduced-motion` for the helix spin and transitions, plus an **in-app "Reduce motion"** toggle (the native build has no OS media query).
- A **"Flat list" view** — the same folder as a plain scrolling list. It doubles as the accessible default for some users, a low-power mode, and the fallback when canvas isn't suitable.

**Cognitive / learning**
- Consistent placement (already a project rule), plain-language labels and errors, confirmation + clear wording before anything destructive on a server, no information held only in a transient toast (toasts also go to the live region and stay readable).

**Deaf / hard of hearing**
- Tour video already has captions; the voice-over script is the transcript. Any future sound gets a visual equivalent (the play LED already gives a visual cue; also expose "Playing: title" as text).

### 6.4 Testing
- **Automated:** add `axe-core` to the existing Playwright tests — catches a portion of issues (automated scanners are weakest on the newer 2.2 criteria).
- **Keyboard-only run-through** of every feature, scripted as Playwright tests where possible.
- **Screen readers (manual):** NVDA (free, Windows) and **Orca on your Kubuntu machine**; VoiceOver on macOS if available. I can't run these here — **that testing needs you or a tester**.
- Zoom 200 %/400 %, forced-colors, and reduced-motion checks in Playwright.

## 7. Suggested order (your call)

| Release | Content | Why this order |
|---|---|---|
| **0.13** | Accessibility baseline (browser): accessible list mirror, keyboard parity, focus, aria names, reduced motion, high contrast, no-modifier alternatives. Native: reduced motion, UI scale, contrast theme. | New remote UI is then built accessible from the start rather than retrofitted. |
| **0.14** | Backend interface refactor + **read-only SFTP**: connect, browse, preview, copy out. Host-key prompt. Session-only passwords. | Proves the architecture on your highest-priority protocol with the least risk. |
| **0.15** | **Places slide-out**, saved profiles, OS-keystore "Remember", remote-is-remote indicators. | Makes it a daily-usable feature. |
| **0.16** | Write support: paste in, new folder, rename, Cut/Move with verification; **FTP / FTPS**. | Riskiest operations after the foundation is proven. |
| **0.17** | **SMB** built-in client (plus Step 0 UNC/mount fixes earlier if cheap). | Needs real shares to test. |
| **0.18** | Discovery ("Network"/"Nearby"), optional WebDAV. | Nice-to-have, least reliable. |

## 8. What I can and cannot verify

- **Can (in this sandbox):** unit tests, loopback SFTP and FTP test servers written in Go, Playwright UI/keyboard/axe tests, Xvfb screenshots of the native build.
- **Cannot:** real SMB servers/Windows shares, real-world FTP server quirks, screen readers (NVDA/Orca/VoiceOver), Windows/macOS keystore behaviour, performance over slow/real networks. I'll say clearly in each release what was and wasn't tested.

## 9. Decisions I need from you (when you're ready)

1. OK with accessibility **first** (0.13), then SFTP?
2. Secrets default: **ask each time**, with opt-in "Remember in OS keystore"?
3. First remote release **read-only** (browse + copy out) before any writing?
4. Native build connect form: option (a), (b) or (c) above?
5. Do you have an SFTP server (and a Windows/Samba share) I can have you test against, since I can't reach real ones from here?
6. Should the browser build refuse **plain FTP** by default (opt-in in settings), or just warn?

## 10. Addendum (25 Nov): limits, sounds and a Settings pop-up

### 10.1 Telling the user when a limit is hit
Applies to Flatten first, but also to any folder over the listing cap and, later, remote listings.
- **Always visible:** a banner in a fixed place: "Showing the first 20,000 of more items — Flatten stopped here." Never only a toast.
- **Honest wording:** say the view is partial and *why* (cap, cancelled, unreadable folders skipped, count of each).
- **Assistive tech:** same text sent to the live region; the optional sound (below) is an extra cue only.
- **Offer a way forward:** "Narrow with the filter", or "Raise the limit in Settings" (with a warning about speed).
- **During the walk:** live "scanned N files…" with Cancel, so a long scan never looks frozen.
- **Select all / bulk actions:** state the exact number affected and require confirmation above a threshold.
- **Measure first:** time 1k / 20k / 200k-file trees (walk time, first paint, memory) before fixing the default cap or thresholds.

### 10.2 Optional sounds
Principles: **subtle, short, low volume, off-switchable, never the only signal** (WCAG 1.4.2 expects audio to be controllable; no sound plays unprompted for long).
- **Candidate events:** limit reached, operation finished, error/refused, connection made/lost, host-key warning, paste/zip complete. Not on routine navigation.
- **Settings:** master on/off, volume slider, per-category toggles (e.g. "alerts only" vs "alerts and completions"), and a **Test** button for each.
- **Default:** on at a low volume for alerts and errors only, everything else off. (Your call — alternative is all off until enabled.)
- **Distinct by pattern, not just pitch:** e.g. one soft low tone for "limit", a rising pair for "done", a falling pair for "problem", so they stay distinguishable at low volume and for people with hearing loss in certain ranges.
- **Generated in code** (tiny synthesized tones) rather than shipped audio files: no licensing, no size cost, easy to tune.
- **Music interaction:** Helical can already play music. Sounds must be very short, quiet relative to it, and must not interrupt or pause it. Needs testing.
- **Native build:** Ebitengine has an audio package; whether the current native build's audio path is suitable for UI sounds is **unverified** (native audio has not been tested here).
- **Respect the OS:** no sound when the system is muted; consider an obvious "mute" shortcut.

### 10.3 Settings pop-up
A **modal dialog**, not a slide-out: slide-outs are for acting on files and for places; settings are occasional and need focus and room.
- **Opening:** a gear button in a fixed corner (consistent with your "controls stay put" rule), plus a keyboard shortcut (e.g. `,` or `Ctrl+,`) and a Settings entry in the shortcut help.
- **Accessible by construction:** `role="dialog"`, labelled, focus moves in and returns on close, Esc closes, Tab stays inside while open, every control labelled, changes apply immediately (no hidden Save step) or a clear Apply/Cancel — pick one and keep it.
- **Persisted** in the existing saved-state file (`state.go`), shared by both builds where it applies.
- **Proposed sections:**
  1. **Sound** — master, volume, categories, test.
  2. **Motion** — reduce motion, flat list view.
  3. **Display** — high contrast, UI scale, colour-blind-safe palette option, hover-tip behaviour.
  4. **Limits** — Flatten cap, listing cap, Select-all warning threshold (with plain guidance on the trade-off).
  5. **Safety** — confirm before Cut/Move to Zip; warn on unencrypted FTP.
  6. **Connections** *(later)* — known hosts, forget saved credentials, default protocol, allow plain FTP.
  7. **About** — version, licence, author, link to docs.
  - Reset to defaults.
- **Native build:** needs toggle, slider and list widgets drawn in Ebitengine — real work, and the weakest point for accessibility. Same decision as the connect form (draw our own widgets vs. other routes); the widgets built for one serve both.

### 10.4 Where this fits in the order
Settings pop-up and the accessibility baseline go **together in 0.13**, because reduce-motion, contrast and scale need a home. Sounds and the limit banner can ride along or follow immediately. Flatten measurement can happen any time before, and is cheap.

## 11. Addendum (25 Nov, later): 0.13 scope change

Decision: **0.13 now contains the flatten notice, accessibility baseline, minimal Settings, and SFTP *and* FTP/FTPS (read-only), plus session persistence and anonymous FTP.** This replaces the release table in section 7 for 0.13/0.14; later rows (write support, SMB, discovery) are unchanged and parked per the roadmap rules.

- **Why FTP moved up:** to reach Raspberry Pi devices. Many Pis expose SFTP (SSH) by default; FTP needs an FTP server installed. Both are supported.
- **Scope risk:** this is a large release (a storage-backend refactor plus two protocols plus accessibility). Mitigation: build in the roadmap order, test each stage, and keep write support out of 0.13. If a stage is ready early it can ship as its own version.
- **Persistence design:** one session pool keyed by connection ID; keep-alives; in-memory credentials; per-connection last-folder and listing cache; one automatic reconnect, then a visible notice. Cached listings are marked with their age and refreshed on demand.
- **Anonymous FTP:** user `anonymous`, conventional placeholder password, no secret stored; FTP/FTPS only.
- **Testing here:** loopback SFTP and FTP test servers in Go for list/preview/copy-out/reconnect/anonymous. **Not testable here:** your actual Pis, real server quirks, and mDNS names.

## 12. Addendum (25 Nov, later still): FTP parked, SFTP copy in and out

Decision: **FTP/FTPS is parked** (not cancelled). If a need appears, sections 4 and 11 describe it, including anonymous login. **0.13 is SFTP only, with copy out *and* copy in.** Cut/Move/Move to Zip/delete/rename on a server remain out of 0.13.

- **Why copy in raises the stakes:** it writes to someone else's machine. Rules: never overwrite, temp name then rename, size check after upload, clean up on cancel/failure, clear progress and a Cancel button, and a plain message on any failure.
- **Why Cut stays out:** it deletes originals, and a dropped connection mid-move is the worst case. Wait until copy in/out is trusted.
- **Test coverage here:** loopback SFTP server for upload/download, overwrite avoidance, cancel mid-transfer, dropped connection. Not testable here: your Raspberry Pis' real behaviour (permissions, disk-full, slow SD cards).

## Sources

- SSH known_hosts handling in Go: https://pkg.go.dev/golang.org/x/crypto/ssh/knownhosts , wrapper: https://pkg.go.dev/github.com/skeema/knownhosts , interactive-prompt proposal: https://golang.org/issue/40298
- go-smb2: https://github.com/hirochachacha/go-smb2 , fork: https://pkg.go.dev/github.com/cloudsoda/go-smb2 , release history: https://packages.ecosyste.ms/registries/proxy.golang.org/packages/github.com%2Fhirochachacha%2Fgo-smb2/versions , SMB3 encryption question: https://www.github.com/hirochachacha/go-smb2/issues/62
- jlaffaye/ftp (explicit/implicit TLS options): https://pkg.go.dev/github.com/jlaffaye/ftp
- Keystore libraries: https://pkg.go.dev/github.com/zalando/go-keyring@v0.2.8 , https://pkg.go.dev/github.com/lexfrei/keychain , https://pkg.go.dev/github.com/99designs/keyring
- AccessKit / engine screen-reader integration discussions: https://github.com/renpy/renpy/issues/3306 , https://github.com/godotengine/godot/pull/76829
- WCAG 2.2: https://www.w3.org/WAI/standards-guidelines/wcag/new-in-22/ , https://webaim.org/standards/wcag/wcag22

## 13. Status: accessibility baseline (0.12.3)

Built for the browser: list mirror (listbox with `aria-activedescendant`, a window of about 41 options around the front item), spoken announcements, skip link, landmarks, visible focus, Enter/Space no longer taken from focused buttons, Space/Insert/Ctrl+arrows/Shift+F10/Menu key, Move mode toggle, checksum Copy button, reduced motion, `prefers-contrast` and `forced-colors` styles, 24 px targets, reflow to 320 px with a Details overlay. Native: the keyboard alternatives, Move mode and checksum Copy. Verified with axe-core (no violations) and scripted keyboard walk-throughs. **Not verified:** real screen readers, high-contrast mode on Windows, and whether the colour modes need a second (non-colour) cue on the helix itself. Next in order: the Settings dialog (reduce motion, contrast, UI scale, limits), then SFTP.

## 13. Addendum (30 Nov): versions

Decision: the current build becomes **1.0.0-beta.2** (it was developed as 0.13.0) and 1.0.0 is local files only. Everything in sections 2 to 12 about servers (the storage backend, SFTP, FTPS, connections, passwords, anonymous FTP), plus duplicate detection and reporting, follows in **1.1 and later**, numbered as new features normally are (suggested: 1.1.0 SFTP, 1.2.0 FTPS, 1.3.0 duplicates; see `ROADMAP.md`). 2.0.0 is reserved for a breaking change. This replaces the release table in sections 11 and 12 (which put SFTP in 0.13).
