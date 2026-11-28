// Dopler — installer builder.
// Copyright (C) 2026 Dopler contributors
// SPDX-License-Identifier: GPL-3.0-or-later WITH Dopler-packaged-program-exception
// See LICENSE and LICENSE-EXCEPTION.md.

// Package pack builds per-OS installer bundles for a program.
//
// Current output: a zip per target containing the program files under
// payload/ and a generated install script (install.sh / install.bat).
// Native formats (.deb, .msi, .pkg, self-extracting) are future work.
package pack

import (
	"archive/zip"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/mefoxdev/dopler-installer/internal/manifest"
)

// Build creates one installer bundle per manifest target in outDir and
// returns the paths written. baseDir resolves m.Dir.
func Build(m *manifest.Manifest, baseDir, outDir string) ([]string, error) {
	src := filepath.Join(baseDir, m.Dir)
	if st, err := os.Stat(src); err != nil || !st.IsDir() {
		return nil, fmt.Errorf("dir %q is not a directory", src)
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return nil, err
	}
	var out []string
	for _, t := range m.Targets {
		goos, goarch, _ := manifest.SplitTarget(t)
		p := filepath.Join(outDir, fmt.Sprintf("%s-%s-%s-%s-installer.zip", m.Name, m.Version, goos, goarch))
		if err := buildOne(m, src, goos, p); err != nil {
			return out, fmt.Errorf("%s: %w", t, err)
		}
		out = append(out, p)
	}
	return out, nil
}

func buildOne(m *manifest.Manifest, src, goos, dst string) error {
	f, err := os.Create(dst)
	if err != nil {
		return err
	}
	zw := zip.NewWriter(f)
	err = func() error {
		script, name, mode := installScript(m, goos)
		if err := writeBytes(zw, name, []byte(script), mode); err != nil {
			return err
		}
		return filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			rel, _ := filepath.Rel(src, p)
			info, err := d.Info()
			if err != nil {
				return err
			}
			in, err := os.Open(p)
			if err != nil {
				return err
			}
			defer in.Close()
			h := &zip.FileHeader{Name: "payload/" + filepath.ToSlash(rel), Method: zip.Deflate}
			h.SetMode(info.Mode())
			w, err := zw.CreateHeader(h)
			if err != nil {
				return err
			}
			_, err = io.Copy(w, in)
			return err
		})
	}()
	if cerr := zw.Close(); err == nil {
		err = cerr
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return err
}

func writeBytes(zw *zip.Writer, name string, data []byte, mode fs.FileMode) error {
	h := &zip.FileHeader{Name: name, Method: zip.Deflate}
	h.SetMode(mode)
	w, err := zw.CreateHeader(h)
	if err != nil {
		return err
	}
	_, err = w.Write(data)
	return err
}

func installScript(m *manifest.Manifest, goos string) (script, name string, mode fs.FileMode) {
	title := m.Title
	if title == "" {
		title = m.Name
	}
	if goos == "windows" {
		s := fmt.Sprintf("@echo off\r\nrem %s %s — built with Dopler (https://github.com/mefoxdev/dopler-installer)\r\n"+
			"set DEST=%%LOCALAPPDATA%%\\Programs\\%s\r\nmkdir \"%%DEST%%\" 2>nul\r\n"+
			"xcopy /E /I /Y \"%%~dp0payload\" \"%%DEST%%\"\r\necho Installed to %%DEST%%\r\n",
			title, m.Version, m.Name)
		return s, "install.bat", 0o644
	}
	root := "$HOME/.local/share/" + m.Name
	s := fmt.Sprintf(`#!/bin/sh
# %s %s — built with Dopler (https://github.com/mefoxdev/dopler-installer)
set -e
DEST="${DOPLER_PREFIX:-%s}"
HERE="$(cd "$(dirname "$0")" && pwd)"
mkdir -p "$DEST" "$HOME/.local/bin"
cp -R "$HERE/payload/." "$DEST/"
ln -sf "$DEST/%s" "$HOME/.local/bin/%s"
echo "Installed to $DEST"
`, title, m.Version, root, strings.TrimPrefix(m.Exec, "/"), m.Name)
	return s, "install.sh", 0o755
}
