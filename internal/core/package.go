// Dopler — installer builder.
// Copyright (C) 2026 Dopler contributors
// SPDX-License-Identifier: GPL-3.0-or-later WITH Dopler-packaged-program-exception
// See LICENSE and LICENSE-EXCEPTION.md.

package core

import (
	"archive/zip"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// A .dop package is a zip: "dopler.json" (the manifest, with PackageTarget
// set) and "payload/..." (the files to install). A self-extracting installer
// is an installer executable with a .dop appended; zip readers find the
// archive from the end of the file, so the same code reads both.

const (
	ManifestEntry = "dopler.json"
	PayloadPrefix = "payload/"
)

// PackageName is the file name of the package for a target.
func PackageName(m *Manifest, target string) string {
	return fmt.Sprintf("%s-%s-%s.dop", m.Name, m.Version, strings.ReplaceAll(target, "/", "-"))
}

// Pack builds the package for one target and writes it to out.
func Pack(m *Manifest, baseDir, target, out string) error {
	dir, _, err := m.Resolve(target)
	if err != nil {
		return err
	}
	src := dir
	if !filepath.IsAbs(src) {
		src = filepath.Join(baseDir, dir)
	}
	if st, err := os.Stat(src); err != nil || !st.IsDir() {
		return fmt.Errorf("target %s: %q is not a directory", target, src)
	}
	_, exec, _ := m.Resolve(target)
	if st, err := os.Stat(filepath.Join(src, filepath.FromSlash(exec))); err != nil || st.IsDir() {
		return fmt.Errorf("target %s: executable %q not found in %s", target, exec, src)
	}
	pm := *m
	pm.PackageTarget = target
	pm.Dir, pm.Exec, pm.Targets = "", exec, map[string]Target{target: {Exec: exec}}
	mdata, _ := json.MarshalIndent(&pm, "", "  ")

	tmp := out + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	zw := zip.NewWriter(f)
	err = func() error {
		w, err := zw.Create(ManifestEntry)
		if err != nil {
			return err
		}
		if _, err := w.Write(mdata); err != nil {
			return err
		}
		return filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			if !d.Type().IsRegular() {
				return fmt.Errorf("%s: only regular files can be packaged (no symlinks or devices)", p)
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
			h := &zip.FileHeader{Name: PayloadPrefix + filepath.ToSlash(rel), Method: zip.Deflate}
			h.SetMode(info.Mode().Perm())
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
	if err == nil {
		err = os.Rename(tmp, out)
	}
	if err != nil {
		os.Remove(tmp)
	}
	return err
}

// PackAll builds one package per manifest target into outDir.
func PackAll(m *Manifest, baseDir, outDir string) ([]string, error) {
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return nil, err
	}
	var out []string
	for _, t := range m.TargetNames() {
		p := filepath.Join(outDir, PackageName(m, t))
		if err := Pack(m, baseDir, t, p); err != nil {
			return out, err
		}
		out = append(out, p)
	}
	return out, nil
}

// Package is an opened .dop (or self-extracting installer).
type Package struct {
	Manifest *Manifest
	f        *os.File
	zr       *zip.Reader
}

// OpenPackage opens a .dop file or an executable with a .dop appended.
func OpenPackage(path string) (*Package, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	st, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, err
	}
	zr, err := zip.NewReader(f, st.Size())
	if err != nil {
		f.Close()
		return nil, fmt.Errorf("%s: not a Dopler package: %w", path, err)
	}
	var m Manifest
	for _, e := range zr.File {
		if e.Name != ManifestEntry {
			continue
		}
		rc, err := e.Open()
		if err != nil {
			f.Close()
			return nil, err
		}
		err = json.NewDecoder(io.LimitReader(rc, 1<<20)).Decode(&m)
		rc.Close()
		if err != nil {
			f.Close()
			return nil, fmt.Errorf("%s: bad manifest: %w", path, err)
		}
		if !nameRe.MatchString(m.Name) || m.Version == "" || m.Exec == "" ||
			strings.HasPrefix(m.Exec, "/") || strings.Contains(m.Exec, "..") {
			f.Close()
			return nil, fmt.Errorf("%s: invalid manifest in package", path)
		}
		return &Package{Manifest: &m, f: f, zr: zr}, nil
	}
	f.Close()
	return nil, fmt.Errorf("%s: not a Dopler package (no %s)", path, ManifestEntry)
}

// Close releases the file.
func (p *Package) Close() error { return p.f.Close() }

// Files lists payload entries (regular files).
func (p *Package) Files() []*zip.File {
	var s []*zip.File
	for _, e := range p.zr.File {
		if strings.HasPrefix(e.Name, PayloadPrefix) && !e.FileInfo().IsDir() {
			s = append(s, e)
		}
	}
	return s
}

// safeRel validates a payload entry name and returns the relative OS path.
func safeRel(name string) (string, error) {
	rel := strings.TrimPrefix(name, PayloadPrefix)
	if rel == "" || strings.Contains(rel, "\\") || path.IsAbs(rel) || path.Clean(rel) != rel ||
		rel == ".." || strings.HasPrefix(rel, "../") || strings.Contains(rel, ":") {
		return "", fmt.Errorf("unsafe path in package: %q", name)
	}
	if strings.HasPrefix(rel, ReceiptDir+"/") || rel == ReceiptDir {
		return "", fmt.Errorf("reserved path in package: %q", name)
	}
	return filepath.FromSlash(rel), nil
}
