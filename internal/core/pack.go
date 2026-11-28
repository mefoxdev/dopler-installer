// Dopler — installer builder.
// Copyright (C) 2026 Dopler contributors
// SPDX-License-Identifier: GPL-3.0-or-later WITH Dopler-packaged-program-exception
// See LICENSE and LICENSE-EXCEPTION.md.

// Build pipeline.
//
// Current output: a zip per target containing the program files under
// payload/ and a generated install script (install.sh / install.bat).
// Native formats (.deb, .msi, .pkg, self-extracting) are future work.
package core

import (
	"archive/zip"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
)

// Build creates one installer bundle per manifest target in outDir and
// returns the paths written. baseDir resolves m.Dir.
func Build(m *Manifest, baseDir, outDir string) ([]string, error) {
	src := filepath.Join(baseDir, m.Dir)
	if st, err := os.Stat(src); err != nil || !st.IsDir() {
		return nil, fmt.Errorf("dir %q is not a directory", src)
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return nil, err
	}
	var out []string
	for _, t := range m.Targets {
		goos, goarch, _ := SplitTarget(t)
		p := filepath.Join(outDir, fmt.Sprintf("%s-%s-%s-%s-installer.zip", m.Name, m.Version, goos, goarch))
		if err := buildOne(m, src, goos, p); err != nil {
			return out, fmt.Errorf("%s: %w", t, err)
		}
		out = append(out, p)
	}
	return out, nil
}

func buildOne(m *Manifest, src, goos, dst string) error {
	f, err := os.Create(dst)
	if err != nil {
		return err
	}
	zw := zip.NewWriter(f)
	err = func() error {
		pl, err := PlatformFor(goos)
		if err != nil {
			return err
		}
		script, name, mode := pl.InstallScript(m)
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
