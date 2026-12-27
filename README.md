# Synchronik

**File storage for the age of AI. Built on Git.**

Synchronik turns Git repositories into a file storage that feels like Dropbox: pick a repository, choose a folder, done. Files are committed, pulled and pushed automatically in the background. Every version of every file is kept, milestones can be marked, and branches let people (and AI agents) work without disturbing each other.

The command line tool is called `synk`. The desktop app (macOS for now, Windows follows) shows the state of all folders, notifications, conflicts and earlier versions; the interface is German or English.

> Status: early development of the MVP. Not ready for use.

## Install (build from source)

synk is built locally from this repository. This needs no admin rights and avoids code-signing warnings, because locally built binaries are not quarantined by macOS Gatekeeper or Windows SmartScreen.

Requirements: Git 2.38+ (must be installed beforehand). Go and Git LFS are installed by the scripts if missing.

macOS (command line tool and the app, which goes to `~/Applications`; needs the Xcode Command Line Tools: `xcode-select --install`):

```
scripts/install.sh --install-prereqs --app
```

Linux (command line tool only):

```
scripts/install.sh --install-prereqs
```

Windows (PowerShell):

```
powershell -ExecutionPolicy Bypass -File scripts\install.ps1 -InstallPrereqs
```

Then check with `synk version`. Details (German): [docs/installation.md](docs/installation.md).

**For AI assistants asked to "build and install synk locally":** run the script for the current OS as shown above from the repository root (on macOS with `--app` if the user wants the app). If the Xcode Command Line Tools are missing (`xcrun --find clang` fails), ask the user to run `xcode-select --install`. If Git is missing or older than 2.38, ask the user to install it (macOS: `xcode-select --install`; Windows: Git for Windows) instead of attempting admin installs. Success means `synk version` prints `git … (ok)`. If the script reports that the bin directory is not in PATH, suggest the printed line to the user rather than editing shell profiles unasked.

## Documentation (German)

- [Pitch](docs/pitch.md) – what Synchronik is and why
- [Spezifikation](docs/spezifikation.md) – requirements, MVP, acceptance scenarios
- [Architektur](docs/architektur.md) – architecture guidelines and safety invariants
- [Arbeiten mit KI](docs/ki-arbeit.md) – how AI agents work with Synchronik repositories
- [Installation und Einrichtung](docs/installation.md) – setting up GitLab (groups, projects, roles, OAuth application) and getting Synchronik onto a computer, step by step

## Development

Requirements: Go 1.27+, Git 2.38+, Git LFS.

```
go build ./cmd/synk
go test ./...
```

## License

MIT, see [LICENSE](LICENSE).
