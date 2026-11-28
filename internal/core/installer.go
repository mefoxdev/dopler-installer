// Dopler — installer builder.
// Copyright (C) 2026 Dopler contributors
// SPDX-License-Identifier: GPL-3.0-or-later WITH Dopler-packaged-program-exception
// See LICENSE and LICENSE-EXCEPTION.md.

package core

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
)

func exeSuffix() string {
	if runtime.GOOS == "windows" {
		return ".exe"
	}
	return ""
}

// StubName is the file name of the installer executable for a target.
func StubName(target string) string {
	goos, goarch, _ := SplitTarget(target)
	n := "dopler-installer-" + goos + "-" + goarch
	if goos == "windows" {
		n += ".exe"
	}
	return n
}

// FindStub looks for the installer executable for target in dirs.
func FindStub(target string, dirs ...string) (string, error) {
	for _, d := range dirs {
		if d == "" {
			continue
		}
		p := filepath.Join(d, StubName(target))
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p, nil
		}
	}
	return "", fmt.Errorf("installer executable %s not found (build it with scripts/build.sh, or set DOPLER_STUBS)", StubName(target))
}

// MakeInstaller writes a self-extracting installer: stub followed by pkg.
func MakeInstaller(stubPath, pkgPath, out string) error {
	tmp := out + ".tmp"
	dst, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}
	err = func() error {
		for _, p := range []string{stubPath, pkgPath} {
			in, err := os.Open(p)
			if err != nil {
				return err
			}
			_, err = dst.ReadFrom(in)
			in.Close()
			if err != nil {
				return err
			}
		}
		return nil
	}()
	if cerr := dst.Close(); err == nil {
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
