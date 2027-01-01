# hs-coach-cli (`hscli`)

> Copyright (c) Greg PFISTER. FSL-1.1-MIT.

`hscli` is a fast, local-first Hearthstone coaching and log-monitoring CLI for **macOS** and **Windows**. It monitors Hearthstone logs and deck state in real time, filters strictly for **current Standard** format and the **latest Hearthstone pack**, builds structured game replays persisted in an embedded **LadyBugDB** database, synchronizes card metadata from `api.hearthstonejson.com`, and renders live events in a **non-fullscreen Bubble Tea** terminal UI.

---

## Architecture

`hs-coach-cli` follows **Go Clean Architecture** (`go-clean-architecture`) with strict inward-only dependencies:

- `internal/domain/`: Core entities (`GameReplay`, `GameEvent`, `Card`, `DeckState`, `ReleaseInfo`, `Format`), sentinel errors, and port interfaces. Zero external dependencies.
- `internal/usecase/`: Application business logic (`VersionUseCase`, `MonitorUseCase`, `UpdateCardsUseCase`, `SelfUpdateUseCase`).
- `internal/adapter/`:
  - `cli/` & `cli/tui/`: Cobra commands and reusable non-fullscreen Bubble Tea model/styles.
  - `storage/ladybug/`: Embedded LadyBugDB storage adapter (`ReplayRepository`, `CardRepository`).
  - `hearthstonejson/`: `api.hearthstonejson.com` HTTP client.
  - `github/`: GitHub Releases API client, `checksums.txt` SHA-256 verifier, and OS-safe binary updater.
  - `logwatcher/`: Hearthstone `Power.log` watcher and parser.
- `internal/infrastructure/`: Build metadata (`buildinfo`) and OS-specific path resolution (`config`).
- `cmd/hscli/`: Composition root.

---

## Build & Verification

Requires **Go 1.27.5+** and **golangci-lint v2.16.0+**.

```bash
make build   # Build ./bin/hscli with version and commit ldflags
make test    # Run all unit tests with -race
make lint    # Run golangci-lint
make clean   # Remove build and coverage artifacts
```

### Native LadyBugDB CGO Driver

By default, `hscli` builds with the pure-Go embedded `.lbdb` storage backend so cross-platform builds (`darwin/arm64`, `darwin/amd64`, `windows/amd64`) and tests work without external C++ shared libraries. When `liblbug` is installed on the host, enable the native `github.com/LadybugDB/go-ladybug` CGO backend with:

```bash
go build -tags ladybug_native ./cmd/hscli
```

---

## CLI Usage

```bash
# Display command help
hscli help

# Display version, commit SHA, runtime binary SHA-256, and copyright
hscli version

# Monitor Hearthstone logs (Standard format & latest pack) with local LadyBugDB persistence
hscli monitor --local-db --verbose

# Synchronize collectible card metadata from api.hearthstonejson.com
hscli update cards

# Self-update hscli from GitHub Releases (verifies SHA-256 against checksums.txt)
hscli self-update
```

---

## License

Licensed under **FSL-1.1-MIT** (Functional Source License, Version 1.1, MIT Future License). See [LICENSE](LICENSE) for full terms.
