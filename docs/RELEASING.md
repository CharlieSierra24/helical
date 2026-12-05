# Releasing Helical: step by step

How to publish any version of Helical Browser Desktop, with its binaries, on GitHub. `docs/PUBLISHING.md` covers the one-time setup of the repository. This is the routine you repeat for every release.

There are two routes:

- **Route A, automatic (preferred):** push a version tag. GitHub builds everything with the newest Go, runs the vulnerability check, and publishes the release with the files attached.
- **Route B, manual (fallback):** you build the zips yourself and attach them to a release by hand. Use it if the workflow is broken or while it is still unproven.

**Honest status:** the workflows have never run on GitHub, so treat the first run as a test (step 6). The Windows and macOS programs have never been run on real machines either. Say so in the release notes until that changes.

Repository used below: `cameronstevenstech-bc/helical`.

---

## 1. Decide the version

| Kind | Tag | Published as |
|---|---|---|
| Test build | `v1.0.0-rc.2`, `v1.1.0-beta.1` | **Pre-release** (any tag with a dash) |
| Stable | `v1.0.0` | Normal release, "Latest" |

Rules:

- Tags start with `v`; the version inside the program has no `v`.
- Anything with a dash is a pre-release automatically.
- The Debian package turns the dash into `~` (`1.0.0~rc.2`) so it sorts before `1.0.0`. The scripts do this for you.
- Never reuse or move a tag that has been published. Make a new version instead.

## 2. Pre-flight checklist

Do all of this on `main`, in this order.

1. Both builds have the change (browser and native must match feature for feature).
2. Tests pass: `./build.sh -v X.Y.Z` runs vet and the tests for the browser build; from `native/`, `./build.sh -v X.Y.Z` does the same for the native build (it needs a display, so use `xvfb-run` on a headless machine).
3. Vulnerability check passes: `./vulncheck.sh`. It needs network access and a current Go. A finding stops the release; fix it with a newer Go or a dependency update, do not skip it.
4. Update the text:
   - `CHANGELOG.md`: a new entry at the top.
   - `ROADMAP.md`: move finished items to "Done recently".
   - `README.md` and `native/README.md` if behaviour changed.
   - `THIRD-PARTY-NOTICES.md` if a dependency changed.
   - `docs/release-notes/X.Y.Z.md`: copy the previous file and edit. It is self-contained; it becomes the release page text. Include what is new, what is tested, what is **not** tested, the unsigned-warning help and the verification steps.
5. Search the repository for the old version number (`grep -rn "1.0.0-rc.1" .`) and update leftovers, including `.github/` and `docs/PUBLISHING.md` examples.
6. Commit and push to `main`. Wait for the `ci` workflow (Actions tab) to turn green.

## 3. Check `native/go.sum` is committed

It must exist (one-time: `cd native && go mod tidy`, then commit `go.sum`). Without it the native build and Dependabot misbehave.

## 4. Route A: publish with a tag (automatic)

### 4a. Dry run first (publishes nothing)

1. Actions tab, **release** workflow, **Run workflow**.
2. Enter the version without the `v` (for example `1.0.0-rc.2`) and run.
3. When it finishes, open the run and download the **release** artifact. It holds exactly what would be published. Confirm the file list in step 7.

Do the dry run for every release until you have seen two real releases come out clean.

### 4b. Publish

```bash
git checkout main
git pull
git tag -a v1.0.0-rc.2 -m "Helical Browser Desktop 1.0.0-rc.2"
git push origin v1.0.0-rc.2
```

What happens next, with no further action from you:

1. `browser` builds the browser version for every platform and runs its tests.
2. `native-linux` (amd64, arm64) and `native-macos` build the native version.
3. `package` makes the installers, runs `vulncheck.sh` (a finding stops everything), zips the files, writes `SHA256SUMS.txt` and attaches a build-provenance proof.
4. `publish` creates the GitHub release using `docs/release-notes/<version>.md` as its text, marks it a pre-release if the tag has a dash, and attaches the files.

Watch it in the **Actions** tab. Do not create the same release by hand in the web page while it runs, or the publish step fails because the release already exists.

## 5. Route B: publish by hand (fallback)

Use this when you need to release without the workflow.

1. Build the browser version: `./build.sh -v X.Y.Z`.
2. Build the native version: `cd native && ./build.sh -v X.Y.Z`.
3. Build installers: `./build-installers.sh -v X.Y.Z -k`.
4. Zip the results into the standard names (same as the workflow uses):

   ```bash
   V=X.Y.Z
   mkdir release
   (cd dist && zip -q -j ../release/helical-binaries-$V.zip *)
   (cd native/dist && zip -q -j ../../release/helical-native-binaries-$V.zip *)
   for os in windows linux macos; do (cd installers/$os && zip -q -j ../../release/helical-installers-$os-$V.zip *); done
   (cd release && sha256sum helical-*.zip > SHA256SUMS.txt)
   ```

5. **Verify the zips contain the version you intend** (unzip one and run `helical -version` or `helical-native -version`). A build that silently aborted can leave stale binaries from an older version; this check catches it.
6. Tag and push:

   ```bash
   git tag -a vX.Y.Z -m "Helical Browser Desktop X.Y.Z"
   git push origin vX.Y.Z
   ```

   (If the `release` workflow is active it will also start; either disable it for this tag or let it be the source of truth and use Route A instead.)
7. On GitHub: **Releases, Draft a new release**.
   - **Choose a tag:** the tag you pushed.
   - **Title:** `Helical Browser Desktop X.Y.Z`.
   - **Description:** paste `docs/release-notes/X.Y.Z.md`.
   - **Attach binaries:** drag in everything in `release/`. Each file can be up to 2 GiB.
   - If the tag has a dash, tick **Set as a pre-release**. Leave **Set as the latest release** off for test builds.
   - **Publish release.**

   Or with the GitHub CLI:

   ```bash
   gh release create vX.Y.Z release/* \
     --title "Helical Browser Desktop X.Y.Z" \
     --notes-file docs/release-notes/X.Y.Z.md \
     --prerelease          # drop this flag for a stable release
   ```

Route B has no build-provenance proof, and its Go version is whatever is on your machine.

## 6. First time only: prove the pipeline

1. Run the dry run (4a) with a throwaway version such as `0.0.1-test`.
2. Fix anything that fails. Copy the last 30 lines of the failing step's log when asking for help.
3. Check that all five jobs are green, then publish the real tag.

## 7. After it publishes: check the release page

Open **Releases** and confirm:

- The title, tag and text are right, and a test build shows **Pre-release**.
- These files are attached:
  - `helical-installers-windows-X.Y.Z.zip`
  - `helical-installers-linux-X.Y.Z.zip`
  - `helical-installers-macos-X.Y.Z.zip`
  - `helical-binaries-X.Y.Z.zip` (browser build)
  - `helical-native-binaries-X.Y.Z.zip` (native build)
  - `SHA256SUMS.txt`
- Download one zip, run `sha256sum -c SHA256SUMS.txt --ignore-missing` (macOS: `shasum -a 256 -c ...`), and run the program's `-version`.
- Provenance (Route A only): `gh attestation verify <file> --repo cameronstevenstech-bc/helical`.
- The source-code zip that GitHub adds automatically is expected; it is not the same as your source zip.

## 8. If something went wrong

| Problem | Fix |
|---|---|
| Workflow failed before publishing | Nothing was released. Fix, delete the tag (below), tag again. |
| Wrong file or wrong text on a published release | **Edit** the release in the web page; you can replace attached files and the description. |
| Whole release is bad | Mark it a pre-release, or delete it, then issue a fixed new version. Do not move the tag. |
| Publish step says the release already exists | You created it by hand. Delete that release (keep the tag) and re-run the failed job, or finish with Route B. |
| Vulnerability finding stops the build | Update Go or the dependency and release again. Do not bypass the check. |

Deleting a tag that never produced a release:

```bash
git tag -d vX.Y.Z
git push origin :refs/tags/vX.Y.Z
```

## 9. After the release

1. Bump nothing in the code; the version comes from the tag.
2. Tell users what is and is not tested (the release notes already say it).
3. Watch **Issues** for the first reports; keep the roadmap rules in mind when deciding what is accepted.
4. For the first stable `v1.0.0`: make sure `vulncheck.sh` has passed on a networked machine, and update the release notes to drop the "release candidate" wording.

## Quick reference

```text
edit text + notes  ->  commit + push  ->  ci green  ->  dry run (optional after the first two)
->  git tag -a vX.Y.Z -m "..."  ->  git push origin vX.Y.Z  ->  check the Releases page
```
