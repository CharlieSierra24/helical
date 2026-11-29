# Security policy

Helical Browser Desktop reads your files and, when you ask it to, copies, moves, renames, zips and deletes them. A security problem here could mean someone's files are read or lost, so reports are welcome and taken seriously.

## Supported versions

Only the **latest release** gets fixes. Please update before reporting, in case it is already fixed.

## Report a problem privately

Please **do not open a public issue** for a security problem.

- On GitHub: open this repository's **Security** tab and choose **Report a vulnerability** (private vulnerability reporting).
- Or email **camerons@live.ca** with "Helical security" in the subject.

Helpful details: the version (`helical -version`), your operating system, the browser or native build, and the steps to reproduce.

This is a personal project maintained in spare time. You will get an acknowledgement as soon as it can be managed, and a fix or a plain explanation after that. There is no bug bounty.

## What the program does and does not do

- The browser build serves its web page on `127.0.0.1` only, with a random token required on every request. It makes no outside web requests.
- Opening a risky file type (programs, scripts) is refused unless you start the program with `-allow-exec`.
- Delete is permanent (there is no Trash) and always asks first. Links are removed, never followed.
- The Windows and macOS installers and programs are **not code-signed**, so Windows SmartScreen and macOS Gatekeeper will warn. Check the download against `SHA256SUMS`, and use `gh attestation verify` (see the release notes) to confirm a file was built by this repository's workflow.

See `README.md` ("Security") for the full list.
