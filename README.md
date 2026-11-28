# Dopler

Dopler packs a program and builds installers for the target operating
systems. Written in Go.

> Status: early skeleton. Currently produces a zip bundle per target with a
> generated install script (`install.sh` / `install.bat`). Native formats
> (.deb, .msi, .pkg, self-extracting installers) are planned.

## Layout

- `cmd/cli` — command-line client (`dopler`)
- `cmd/gui` — graphical client (`dopler-gui`): local web UI in your browser, no cgo
- `internal/core` — manifest, packing pipeline, platform registry
- `internal/windows`, `internal/linux`, `internal/macos` — OS-specific installer generation

## Usage

```bash
go build -o dopler ./cmd/cli
go build -o dopler-gui ./cmd/gui
./dopler init            # writes dopler.json
./dopler pack -o out     # builds installers for every target
```

## License

Dopler is licensed under the **GNU GPL v3** (`LICENSE`) with an
**additional permission** (`LICENSE-EXCEPTION.md`):

- A program packaged with Dopler keeps **its own license** — including a
  proprietary one. Packaging does not make it GPL.
- Dopler itself stays free: if you modify Dopler, you must provide the
  source of your modified version under the GPL.
