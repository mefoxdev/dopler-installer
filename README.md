# Dopler

Dopler packs a program into an installable package and installs it. Written
in Go; builds with the **official Go toolchain only** (no cgo, no C compiler).

- **dopler** — CLI: `init`, `pack`, `install`, `uninstall`, `info`
- **dopler-packer** — native GUI packer
- **dopler-installer** — native GUI installer; with a package appended it is a
  self-extracting setup program (`dopler pack -installer`)

> Status: early. Linux GUI (GTK 3) works; Windows (Win32) and macOS (Cocoa)
> GUIs compile but are untested on real machines.

## Output formats (`dopler pack -format ...`)

| Format     | What it is                                                        |
|------------|-------------------------------------------------------------------|
| `dop`      | Dopler package (zip); installed by `dopler install` or a setup exe |
| `appimage` | Linux AppImage built in pure Go (embedded type2 runtime + squashfs) |
| `bin`      | the bare executable, for single-file console utilities            |

`dopler install <file>` also accepts a bare binary or an AppImage: it is
copied to `~/.local/bin` (Windows: `%LOCALAPPDATA%\Programs\bin`) and
`dopler uninstall <file>` removes it. Native OS formats (.deb, .msi, .pkg),
Start-menu shortcuts and `.app` bundles are not planned for now.

## Native GUI without cgo

Each OS talks to its own toolkit directly from Go:

| OS      | Toolkit | How                                             |
|---------|---------|-------------------------------------------------|
| Linux   | GTK 3   | loaded at run time with purego (needs libgtk-3) |
| Windows | Win32   | `golang.org/x/sys/windows`                      |
| macOS   | Cocoa   | purego + Objective-C runtime                    |

## Layout

- `cmd/cli`, `cmd/packer`, `cmd/installer` — the three programs
- `internal/core` — manifest, `.dop` format, install/uninstall, UI contract
- `internal/linux`, `internal/windows`, `internal/macos` — OS specifics:
  install paths, menu/registry integration, native GUI

## Build and use

```bash
scripts/build.sh                 # dist/dopler, dist/dopler-packer, dist/stubs/*
dist/dopler init                 # writes dopler.json
dist/dopler pack -installer      # out/*.dop and out/*-setup
dist/dopler install out/myapp-1.0.0-linux-amd64.dop
dist/dopler uninstall ~/.local/share/myapp
```

A `.dop` is a zip with `dopler.json` and `payload/`. Installations keep a
receipt in `.dopler/`, so uninstall removes only what was installed.

## License

Dopler's code is licensed under the **GNU GPL v3** (`LICENSE`) with an
**additional permission** (`LICENSE-EXCEPTION.md`):

- A program packaged with Dopler keeps **its own license** — including a
  proprietary one. Packaging does not make it GPL.
- Dopler itself stays free: if you modify Dopler, you must provide the
  source of your modified version under the GPL.
