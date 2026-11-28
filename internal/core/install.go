// Dopler — installer builder.
// Copyright (C) 2026 Dopler contributors
// SPDX-License-Identifier: GPL-3.0-or-later WITH Dopler-packaged-program-exception
// See LICENSE and LICENSE-EXCEPTION.md.

package core

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
)

// ReceiptDir inside an install directory holds Dopler's bookkeeping.
const ReceiptDir = ".dopler"

// Receipt records what an installation created, for uninstall.
type Receipt struct {
	Name      string   `json:"name"`
	Version   string   `json:"version"`
	Dir       string   `json:"dir"`
	Files     []string `json:"files"`     // relative to Dir, slash-separated
	Artifacts []string `json:"artifacts"` // from Platform.Integrate
	Uninstall []string `json:"uninstall"` // command line
}

// Progress is called after each file: done of total, with the file name.
type Progress func(done, total int, name string)

// InstallOptions tunes Install.
type InstallOptions struct {
	Dir      string // install directory; empty = platform default
	Progress Progress
}

// DefaultInstallDir returns the host platform's default directory.
func (p *Package) DefaultInstallDir() (string, error) {
	pl, err := Host()
	if err != nil {
		return "", err
	}
	return pl.DefaultInstallDir(p.Manifest)
}

// CheckHost verifies that the package was built for this OS and arch.
func (p *Package) CheckHost(goos, goarch string) error {
	want := goos + "/" + goarch
	if t := p.Manifest.PackageTarget; t != "" && t != want {
		return fmt.Errorf("this package is for %s, but this machine is %s", t, want)
	}
	return nil
}

// Install extracts the package, integrates it with the OS and writes the
// receipt. On error it rolls back what it created.
func (p *Package) Install(opts InstallOptions) (_ *Receipt, err error) {
	pl, err := Host()
	if err != nil {
		return nil, err
	}
	dir := opts.Dir
	if dir == "" {
		if dir, err = pl.DefaultInstallDir(p.Manifest); err != nil {
			return nil, err
		}
	}
	if dir, err = filepath.Abs(dir); err != nil {
		return nil, err
	}
	files := p.Files()
	rels := make([]string, len(files))
	for i, e := range files {
		if rels[i], err = safeRel(e.Name); err != nil {
			return nil, err
		}
	}
	rc := &Receipt{Name: p.Manifest.Name, Version: p.Manifest.Version, Dir: dir}
	var created []string
	defer func() {
		if err != nil {
			for i := len(created) - 1; i >= 0; i-- {
				os.Remove(created[i])
			}
			pl.Unintegrate(rc.Artifacts)
		}
	}()
	if err = os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	for i, e := range files {
		dst := filepath.Join(dir, rels[i])
		if err = os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return nil, err
		}
		if err = extract(e.Open, dst, e.Mode().Perm()); err != nil {
			return nil, fmt.Errorf("%s: %w", rels[i], err)
		}
		created = append(created, dst)
		rc.Files = append(rc.Files, filepath.ToSlash(rels[i]))
		if opts.Progress != nil {
			opts.Progress(i+1, len(files), filepath.ToSlash(rels[i]))
		}
	}
	// Keep a copy of this executable as the uninstaller.
	rdir := filepath.Join(dir, ReceiptDir)
	if err = os.MkdirAll(rdir, 0o755); err != nil {
		return nil, err
	}
	self, _ := os.Executable()
	unin := filepath.Join(rdir, "uninstall"+exeSuffix())
	if self != "" {
		if err = copyFile(self, unin, 0o755); err != nil {
			return nil, err
		}
		created = append(created, unin)
		rc.Uninstall = []string{unin, "uninstall", dir}
	}
	execPath := filepath.Join(dir, filepath.FromSlash(p.Manifest.Exec))
	arts, ierr := pl.Integrate(Integration{Manifest: p.Manifest, Dir: dir, ExecPath: execPath, UninstallCmd: rc.Uninstall})
	rc.Artifacts = arts
	if ierr != nil {
		return nil, fmt.Errorf("integrating with the OS: %w", ierr)
	}
	data, _ := json.MarshalIndent(rc, "", "  ")
	rp := filepath.Join(rdir, "receipt.json")
	if err = os.WriteFile(rp, data, 0o644); err != nil {
		return nil, err
	}
	return rc, nil
}

func extract(open func() (io.ReadCloser, error), dst string, mode os.FileMode) error {
	rc, err := open()
	if err != nil {
		return err
	}
	defer rc.Close()
	// Don't write through a pre-existing symlink.
	if st, err := os.Lstat(dst); err == nil && st.Mode()&os.ModeSymlink != 0 {
		if err := os.Remove(dst); err != nil {
			return err
		}
	}
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode|0o600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, rc); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

func copyFile(src, dst string, mode os.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	return extract(func() (io.ReadCloser, error) { return in, nil }, dst, mode)
}

// ReadReceipt loads the receipt of an installation.
func ReadReceipt(dir string) (*Receipt, error) {
	data, err := os.ReadFile(filepath.Join(dir, ReceiptDir, "receipt.json"))
	if err != nil {
		return nil, fmt.Errorf("%s is not a Dopler installation: %w", dir, err)
	}
	var rc Receipt
	if err := json.Unmarshal(data, &rc); err != nil {
		return nil, err
	}
	return &rc, nil
}

// Uninstall removes everything the receipt in dir lists, then the empty
// directories left behind. Files not in the receipt are never touched.
func Uninstall(dir string, progress Progress) error {
	rc, err := ReadReceipt(dir)
	if err != nil {
		return err
	}
	dir, err = filepath.Abs(dir)
	if err != nil {
		return err
	}
	pl, err := Host()
	if err != nil {
		return err
	}
	if err := pl.Unintegrate(rc.Artifacts); err != nil {
		return err
	}
	dirs := map[string]bool{}
	for i, f := range rc.Files {
		rel, err := safeRel(PayloadPrefix + f)
		if err != nil {
			return err
		}
		p := filepath.Join(dir, rel)
		if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
			return err
		}
		for d := filepath.Dir(p); len(d) > len(dir); d = filepath.Dir(d) {
			dirs[d] = true
		}
		if progress != nil {
			progress(i+1, len(rc.Files), f)
		}
	}
	rdir := filepath.Join(dir, ReceiptDir)
	os.Remove(filepath.Join(rdir, "receipt.json"))
	// On Windows the running uninstaller cannot delete itself; that is
	// reported by the caller via the leftover directory.
	os.Remove(filepath.Join(rdir, "uninstall"+exeSuffix()))
	dirs[rdir] = true
	dirs[dir] = true
	list := make([]string, 0, len(dirs))
	for d := range dirs {
		list = append(list, d)
	}
	sort.Slice(list, func(i, j int) bool { return len(list[i]) > len(list[j]) })
	for _, d := range list {
		os.Remove(d) // only succeeds when empty
	}
	return nil
}
