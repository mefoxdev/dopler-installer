// Dopler — installer builder.
// Copyright (C) 2026 Dopler contributors
// SPDX-License-Identifier: GPL-3.0-or-later WITH Dopler-packaged-program-exception
// See LICENSE and LICENSE-EXCEPTION.md.

package core

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
)

// BuildInput is everything a Format needs to produce one artifact.
type BuildInput struct {
	Manifest *Manifest
	BaseDir  string // directory of the manifest file
	SrcDir   string // absolute directory with the files to package
	Exec     string // main executable, relative to SrcDir (slash-separated)
	Target   string // "os/arch"
	OutDir   string
}

// Format is an output format of "dopler pack": a .dop package, an AppImage,
// a bare binary. OS packages register their own formats.
type Format interface {
	Name() string
	// Supports reports whether the format can be built for the target.
	Supports(goos, goarch string) bool
	// Build writes the artifact into in.OutDir and returns its path.
	Build(in BuildInput) (string, error)
}

var (
	fmu     sync.RWMutex
	formats = map[string]Format{}
)

// RegisterFormat adds a format (panics on duplicates).
func RegisterFormat(f Format) {
	fmu.Lock()
	defer fmu.Unlock()
	if _, dup := formats[f.Name()]; dup {
		panic("core: duplicate format " + f.Name())
	}
	formats[f.Name()] = f
}

// FormatByName returns a registered format.
func FormatByName(name string) (Format, error) {
	fmu.RLock()
	defer fmu.RUnlock()
	if f, ok := formats[name]; ok {
		return f, nil
	}
	return nil, fmt.Errorf("unknown format %q (have: %v)", name, FormatNames())
}

// FormatNames lists registered formats.
func FormatNames() []string {
	fmu.RLock()
	defer fmu.RUnlock()
	var s []string
	for k := range formats {
		s = append(s, k)
	}
	sort.Strings(s)
	return s
}

// BuildFormat resolves the target's source dir and runs the format.
func BuildFormat(m *Manifest, baseDir, target, outDir string, f Format) (string, error) {
	goos, goarch, _ := SplitTarget(target)
	if !f.Supports(goos, goarch) {
		return "", fmt.Errorf("format %s does not support %s", f.Name(), target)
	}
	dir, exec, err := m.Resolve(target)
	if err != nil {
		return "", err
	}
	src := dir
	if !filepath.IsAbs(src) {
		src = filepath.Join(baseDir, dir)
	}
	if src, err = filepath.Abs(src); err != nil {
		return "", err
	}
	if st, err := os.Stat(filepath.Join(src, filepath.FromSlash(exec))); err != nil || st.IsDir() {
		return "", fmt.Errorf("target %s: executable %q not found in %s", target, exec, src)
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return "", err
	}
	return f.Build(BuildInput{Manifest: m, BaseDir: baseDir, SrcDir: src, Exec: exec, Target: target, OutDir: outDir})
}

func init() {
	RegisterFormat(dopFormat{})
	RegisterFormat(binFormat{})
}

// ---- dop ----

type dopFormat struct{}

func (dopFormat) Name() string              { return "dop" }
func (dopFormat) Supports(_, _ string) bool { return true }
func (dopFormat) Build(in BuildInput) (string, error) {
	out := filepath.Join(in.OutDir, PackageName(in.Manifest, in.Target))
	return out, Pack(in.Manifest, in.BaseDir, in.Target, out)
}

// ---- bin ----

// binFormat is the bare executable: for console utilities that are one file.
type binFormat struct{}

func (binFormat) Name() string              { return "bin" }
func (binFormat) Supports(_, _ string) bool { return true }
func (binFormat) Build(in BuildInput) (string, error) {
	// A bare binary is only meaningful when the program is a single file.
	var n int
	err := filepath.WalkDir(in.SrcDir, func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			n++
		}
		return err
	})
	if err != nil {
		return "", err
	}
	if n != 1 {
		return "", fmt.Errorf("format bin needs a program that is a single executable, but %s has %d files (use appimage or dop)", in.SrcDir, n)
	}
	goos, goarch, _ := SplitTarget(in.Target)
	name := fmt.Sprintf("%s-%s-%s-%s", in.Manifest.Name, in.Manifest.Version, goos, goarch)
	if goos == "windows" {
		name += ".exe"
	}
	out := filepath.Join(in.OutDir, name)
	if err := copyFile(filepath.Join(in.SrcDir, filepath.FromSlash(in.Exec)), out, 0o755); err != nil {
		return "", err
	}
	return out, os.Chmod(out, 0o755)
}
