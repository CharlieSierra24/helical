# Publishing Helical on GitHub (free, open source)

A step-by-step guide to putting Helical Browser Desktop on GitHub so anyone can download it for free, and so each release is built, checked and published the same way every time. Everything here is free for a public repository.

**What you end up with**

- A public repository with the source, licence, documentation and issue forms.
- A **Releases** page with the installers for Windows, macOS and Linux, plus checksums.
- A workflow that builds every release on GitHub's machines with the newest Go, runs the vulnerability check, and publishes it when you push a version tag.
- Security alerts and weekly dependency updates, switched on.

**What you need first:** a GitHub account (you have one), Git (or GitHub Desktop), and Go on your own computer for the one-time `go.sum` step below. A few steps are only needed once.

---

## 0. Decisions already made (change them if you disagree)

| Decision | Default here | Why |
|---|---|---|
| Licence | **MIT**, "Copyright (c) 2026 Cameron Stevens" | It is the licence already on your earlier repository. It lets anyone use, change and share the program for free, with no warranty. |
| Repository name | **`helical`** (`github.com/cameronstevenstech-bc/helical`) | Short, matches the program. If you pick another name, edit the one link in `.github/ISSUE_TEMPLATE/config.yml` and the two `--repo` lines in the release notes. |
| Old repository `TheHelicalBrowser` | Leave it alone for now | It holds the early web prototype. See step 9. |
| Code signing | **None** | Certificates cost money. The release instead publishes checksums and a build-provenance proof (step 7). Windows and macOS will still warn on first run. |

## 1. Create the repository

1. Sign in, click **+** then **New repository**.
2. **Repository name:** `helical`. **Public.**
3. **Description:** *A file browser that shows folders as a 3D helix. Free, offline, for Windows, macOS and Linux.*
4. Leave **Add a README**, **.gitignore** and **licence** all **off**. The source already has them, and an empty repository makes the first push simple.
5. Create it. After it exists, open **Settings → General** and, under the repository name, add the **topics**: `go`, `file-manager`, `file-browser`, `ebitengine`, `accessibility`, `desktop-app`, `helix`.

## 2. Put the files in

Use the source zip from this delivery (`helical-source.zip`). It already holds everything below. Unzip it into a folder first.

### Option A (recommended): Git

```bash
cd helical-source            # the unzipped folder
git init -b main
git add .
git commit -m "Helical Browser Desktop 1.0.0-rc.1"
git remote add origin https://github.com/cameronstevenstech-bc/helical.git
git push -u origin main
```

GitHub Desktop does the same thing: **File → Add local repository**, then commit and **Publish repository**.

### Option B: the web page ("Add file → Upload files")

It works, with limits you should know about:

- Browser uploads are limited to **25 MiB per file** and **100 files at a time**; larger files need the command line, up to 100 MiB each. The source has about 150 files, so you will upload in two or more batches. ([GitHub: adding a file to a repository](https://docs.github.com/en/repositories/working-with-files/managing-files/adding-a-file-to-a-repository))
- Uploaded files lose their "executable" mark. The workflows already run `chmod +x` on the scripts, so this is handled.
- Hidden folders (the ones starting with a dot) are easy to miss when dragging. After uploading, check that **`.github/workflows/ci.yml`** and **`release.yml`** are really there. If not, use **Add file → Create new file**, type `.github/workflows/ci.yml` as the name (the slashes create the folders), and paste the contents.

Never put the programs or installers in the repository (`dist/`, `installers/`, `*.exe`). `.gitignore` already blocks them. They go on the **Releases** page, which is built for large files.

## 3. One-time step: create `native/go.sum`

The native build's dependency list (`go.sum`) was not in the source, because it could not be created without network access. Make it once on your own computer and commit it. This also lets Dependabot and the build cache work properly.

```bash
cd native
go mod tidy
cd ..
git add native/go.sum native/go.mod
git commit -m "Add go.sum for the native build"
git push
```

## 4. Turn on the free security features

In the repository, open **Settings**:

1. **Code security** (or **Advanced Security**): turn on **Dependency graph**, **Dependabot alerts** and **Dependabot security updates**. The weekly update checks are already set up by `.github/dependabot.yml`; they only ever open pull requests.
2. Turn on **Private vulnerability reporting**. This is what the **Security → Report a vulnerability** link in `SECURITY.md` uses, so people can tell you about a problem without making it public.
3. Turn on **Secret scanning** and **Push protection** if they are offered; they stop you from committing passwords or keys by accident. ([GitHub security features](https://docs.github.com/en/code-security/getting-started/github-security-features))
4. **Actions → General → Workflow permissions:** leave it on **Read repository contents** (the workflows ask for more only where they need it).
5. Optional, but good once the first release works: **Settings → Rules → Rulesets → New branch ruleset** for `main`, requiring the `ci` checks to pass before a pull request can be merged.

## 5. Check the workflows (a dry run, nothing published)

I could not run GitHub Actions from where I built this, so **the workflows are untested**. Treat the first run as a test.

1. Open the **Actions** tab. If asked, enable workflows.
2. The `ci` workflow runs by itself on your first push. Open it. All three jobs (`test`, `vulncheck`, `native-macos`) should go green.
3. Then choose **release** in the left list, **Run workflow**, enter `1.0.0-rc.1`, run. This builds everything, runs the vulnerability check and builds the installers, and keeps the result as a downloadable file under **Artifacts** (named `release`). It publishes nothing.

If something fails, open the failed step, copy the last 30 or so lines of the log and send them to me; the cause is usually small (a runner label, a missing tool, a Go version).

A **vulnerability finding** is the workflow doing its job. The fix is almost always a newer Go (the workflow already uses the latest) or a dependency update. Do not skip the check to get a release out.

## 6. Publish 1.0.0-rc.1

Only after step 5 is green:

```bash
git tag -a v1.0.0-rc.1 -m "Helical Browser Desktop 1.0.0-rc.1"
git push origin v1.0.0-rc.1
```

The `release` workflow builds everything again, then creates the release **itself**, using `docs/release-notes/1.0.0-rc.1.md` as the text and attaching:

- `helical-installers-windows-1.0.0-rc.1.zip`, `-linux-`, `-macos-`
- `helical-binaries-1.0.0-rc.1.zip` (browser build) and `helical-native-binaries-1.0.0-rc.1.zip` (native build)
- `SHA256SUMS.txt`

**Do not create the release by hand in the web page for the same tag**, or the workflow's own step will fail because it already exists. (If you would rather not use the workflow, the manual route is **Releases → Draft a new release**, choose a new tag, paste the release notes, drag in the zips, and **Publish**. You lose the newest-Go build, the automatic vulnerability check and the provenance proof.)

A tag with a dash, such as `v1.0.0-rc.1` or `v1.0.0-rc.1`, is published as a **pre-release** automatically (GitHub labels it Pre-release and keeps it off the "Latest" badge). The plain `v1.0.0` tag is the first stable release. Use dashed tags for every test build.

## 7. What users can check, and how to tell them

The release notes already carry these steps. In plain terms:

- **Checksums:** `sha256sum -c SHA256SUMS.txt --ignore-missing` (macOS: `shasum -a 256 -c ...`). This proves the file was not damaged on the way.
- **Provenance:** `gh attestation verify <file> --repo cameronstevenstech-bc/helical`. This proves the file was built by this repository's workflow, from the tagged source. Build-provenance attestations are free for public repositories. ([GitHub: artifact attestations](https://docs.github.com/actions/security-guides/using-artifact-attestations-to-establish-provenance-for-builds))
- **Unsigned warnings:** Windows SmartScreen ("Windows protected your PC": *More info → Run anyway*) and macOS Gatekeeper will warn because the programs are not signed. `packaging/INSTALLING.md` walks through both. Say this plainly on the release page; it is already in the notes.

Neither check replaces a code-signing certificate. They tell people the file is the one you built, which is the honest thing to offer for a free project.

## 8. Every release after this one

1. Finish the change in **both** builds and run the tests.
2. Update `ROADMAP.md` ("Done recently"), `CHANGELOG.md`, the READMEs if behaviour changed, and `THIRD-PARTY-NOTICES.md` if a dependency changed.
3. Add `docs/release-notes/<version>.md` (copy the last one and edit).
4. Commit, push, wait for `ci` to go green.
5. `git tag -a vX.Y.Z -m "..."` and `git push origin vX.Y.Z`.

The version number comes from the tag; nothing in the code needs editing.

## 9. The old repository (`TheHelicalBrowser`)

It holds the early web prototype (`index.html`, `three.min.js`, ...) and one tag. Your options, easiest first:

- **Leave it.** Nothing breaks. Add a line to its README pointing to the new repository.
- **Archive it** (**Settings → Danger Zone → Archive this repository**). It stays readable and is marked as no longer developed. Reversible.
- **Reuse its name** for the new project by renaming the old one first. This changes its web address; existing links redirect, but it is more fiddly than starting fresh.

## 10. Housekeeping worth knowing

- **Everything in a public repository is public**, including the history. Do not commit passwords, keys, or private file names. Push protection helps, but it is a net, not a guarantee.
- **Be sure you may publish it.** You wrote this on your own time, but check that any employment or contract terms you have do not say otherwise.
- **Issues and pull requests** are where people will contact you. You decide what to accept; `CONTRIBUTING.md` says what fits. You can turn off **Issues** or **Discussions** in **Settings → General** if you want fewer messages.
- **The "built with AI" statement** is in `README.md` and `CONTRIBUTING.md`. It is accurate and worth keeping.

## What is in the repository now

| Path | What it is |
|---|---|
| `LICENSE`, `THIRD-PARTY-NOTICES.md` | MIT licence; the licences of the libraries the native build includes |
| `README.md`, `native/README.md`, `ROADMAP.md`, `CHANGELOG.md` | User manual, native build notes, plans, history |
| `CONTRIBUTING.md`, `SECURITY.md` | How to help; how to report a security problem |
| `.github/workflows/ci.yml`, `release.yml` | Test on every push; build, check and publish a release on a tag |
| `.github/ISSUE_TEMPLATE/`, `PULL_REQUEST_TEMPLATE.md`, `dependabot.yml` | Bug and idea forms, pull-request checklist, weekly dependency checks |
| `docs/release-notes/1.0.0-rc.1.md` | The text of this release (one file per version) |
| `build.sh`, `native/build.sh`, `build-installers.sh`, `vulncheck.sh` | The same scripts used locally and by the workflows |

## Known gaps

- The workflows are **untested** (step 5 is the test).
- The Windows and macOS programs have **never been run** by the author; the release notes say so.
- Nothing is **code-signed**.
- The native build's **ARM Linux** and **macOS native** programs are built by the workflow but are not part of any installer yet.
- `go.sum` for the native build has to be created by you (step 3).
