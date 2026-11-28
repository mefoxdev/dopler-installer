// Dopler — installer builder.
// Copyright (C) 2026 Dopler contributors
// SPDX-License-Identifier: GPL-3.0-or-later WITH Dopler-packaged-program-exception
// See LICENSE and LICENSE-EXCEPTION.md.

package linux

import (
	"embed"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/diskfs/go-diskfs/backend/file"
	"github.com/diskfs/go-diskfs/filesystem/squashfs"

	"github.com/mefoxdev/dopler-installer/internal/core"
)

// The AppImage runtime (see runtime/README.md) is the ELF prefix of every
// AppImage; the squashfs image of the AppDir is appended to it. The image is
// built here in pure Go, so no appimagetool, mksquashfs or C compiler is
// needed.
//
//go:embed runtime/runtime-x86_64 runtime/runtime-aarch64
var runtimes embed.FS

func init() { core.RegisterFormat(appImage{}) }

type appImage struct{}

func (appImage) Name() string { return "appimage" }

func (appImage) Supports(goos, goarch string) bool {
	return goos == "linux" && (goarch == "amd64" || goarch == "arm64")
}

func runtimeFor(goarch string) (string, error) {
	switch goarch {
	case "amd64":
		return "runtime/runtime-x86_64", nil
	case "arm64":
		return "runtime/runtime-aarch64", nil
	}
	return "", fmt.Errorf("no AppImage runtime for %s", goarch)
}

func archName(goarch string) string {
	if goarch == "arm64" {
		return "aarch64"
	}
	return "x86_64"
}

func (appImage) Build(in core.BuildInput) (string, error) {
	m := in.Manifest
	_, goarch, _ := core.SplitTarget(in.Target)
	rtPath, err := runtimeFor(goarch)
	if err != nil {
		return "", err
	}
	rt, err := runtimes.ReadFile(rtPath)
	if err != nil {
		return "", err
	}
	out := filepath.Join(in.OutDir, fmt.Sprintf("%s-%s-%s.AppImage", m.Name, m.Version, archName(goarch)))
	tmp := out + ".tmp"
	defer os.Remove(tmp)

	// 1. squashfs image of the AppDir, in a temporary file.
	img, err := os.CreateTemp(in.OutDir, ".dopler-squashfs-*")
	if err != nil {
		return "", err
	}
	defer os.Remove(img.Name())
	defer img.Close()
	if err := writeAppDir(img, in); err != nil {
		return "", err
	}

	// 2. runtime + image.
	dst, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return "", err
	}
	if _, err = dst.Write(rt); err == nil {
		if _, err = img.Seek(0, io.SeekStart); err == nil {
			_, err = io.Copy(dst, img)
		}
	}
	if cerr := dst.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Chmod(tmp, 0o755)
	}
	if err == nil {
		err = os.Rename(tmp, out)
	}
	if err != nil {
		return "", err
	}
	return out, nil
}

// writeAppDir writes the AppDir as a squashfs filesystem into img:
//
//	AppRun            shell launcher
//	/<name>.desktop    desktop entry
//	/<name>.png        icon (optional), /.DirIcon -> it
//	/app/...           the program's files
func writeAppDir(img *os.File, in core.BuildInput) error {
	m := in.Manifest
	const size = int64(1) << 40 // upper bound; the file stays sparse
	fsys, err := squashfs.Create(file.New(img, false), size, 0, 0)
	if err != nil {
		return err
	}
	defer fsys.Close()

	put := func(p string, data []byte, mode os.FileMode) error {
		f, err := fsys.OpenFile(p, os.O_CREATE|os.O_RDWR)
		if err != nil {
			return err
		}
		if _, err := f.Write(data); err != nil {
			return err
		}
		return fsys.Chmod(p, mode)
	}

	if err := fsys.Mkdir("app"); err != nil {
		return err
	}
	if err := fsys.Chmod("app", 0o755); err != nil {
		return err
	}
	err = filepath.WalkDir(in.SrcDir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(in.SrcDir, p)
		if rel == "." {
			return nil
		}
		dst := "app/" + filepath.ToSlash(rel)
		switch {
		case d.IsDir():
			if err := fsys.Mkdir(dst); err != nil {
				return err
			}
			return fsys.Chmod(dst, 0o755)
		case d.Type().IsRegular():
			data, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			info, err := d.Info()
			if err != nil {
				return err
			}
			return put(dst, data, info.Mode().Perm())
		case d.Type()&fs.ModeSymlink != 0:
			target, err := os.Readlink(p)
			if err != nil {
				return err
			}
			if filepath.IsAbs(target) || strings.HasPrefix(filepath.Clean(target), "..") {
				return fmt.Errorf("%s: symlink points outside the program directory", p)
			}
			return fsys.Symlink(target, dst)
		}
		return fmt.Errorf("%s: unsupported file type", p)
	})
	if err != nil {
		return err
	}

	appRun := "#!/bin/sh\nHERE=\"$(dirname \"$(readlink -f \"$0\")\")\"\nexec \"$HERE/app/" + shellEscapeInDQ(in.Exec) + "\" \"$@\"\n"
	if err := put("AppRun", []byte(appRun), 0o755); err != nil {
		return err
	}
	desktop := fmt.Sprintf("[Desktop Entry]\nType=Application\nName=%s\nExec=%s\nIcon=%s\nTerminal=%t\nCategories=Utility;\nX-AppImage-Version=%s\n",
		oneLine(m.DisplayName()), oneLine(m.Name), m.Name, m.Terminal, oneLine(m.Version))
	if err := put(m.Name+".desktop", []byte(desktop), 0o644); err != nil {
		return err
	}
	if m.Icon != "" {
		icon := m.Icon
		if !filepath.IsAbs(icon) {
			icon = filepath.Join(in.BaseDir, icon)
		}
		data, err := os.ReadFile(icon)
		if err != nil {
			return fmt.Errorf("icon: %w", err)
		}
		if err := put(m.Name+".png", data, 0o644); err != nil {
			return err
		}
		if err := fsys.Symlink(m.Name+".png", ".DirIcon"); err != nil {
			return err
		}
	}
	return fsys.Finalize(squashfs.FinalizeOptions{Compression: &squashfs.CompressorGzip{}})
}

// shellEscapeInDQ escapes s for use inside a double-quoted shell string.
func shellEscapeInDQ(s string) string {
	return strings.NewReplacer("\\", "\\\\", "\"", "\\\"", "$", "\\$", "`", "\\`").Replace(s)
}
