// Dopler — installer builder.
// Copyright (C) 2026 Dopler contributors
// SPDX-License-Identifier: GPL-3.0-or-later WITH Dopler-packaged-program-exception
// See LICENSE and LICENSE-EXCEPTION.md.

package core

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// Single-file programs (bare binaries from the "bin" format and AppImages)
// are installed by copying them into the platform's bin directory. A small
// record under the user's config dir lets "uninstall" remove exactly that
// file later.

type binRecord struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
}

// IsExecutableFile reports whether path looks like a native executable, a
// script with a shebang, or an AppImage (an ELF).
func IsExecutableFile(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	var b [4]byte
	n, _ := io.ReadFull(f, b[:])
	h := b[:n]
	switch {
	case n >= 4 && string(h) == "\x7fELF":
		return true
	case n >= 2 && (string(h[:2]) == "MZ" || string(h[:2]) == "#!"):
		return true
	case n >= 4:
		m := [4]byte(h)
		switch m {
		case [4]byte{0xfe, 0xed, 0xfa, 0xce}, [4]byte{0xfe, 0xed, 0xfa, 0xcf},
			[4]byte{0xce, 0xfa, 0xed, 0xfe}, [4]byte{0xcf, 0xfa, 0xed, 0xfe},
			[4]byte{0xca, 0xfe, 0xba, 0xbe}: // Mach-O, fat Mach-O
			return true
		}
	}
	return false
}

func recordPath(dest string) (string, error) {
	cfg, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256([]byte(dest))
	return filepath.Join(cfg, "dopler", "bins", hex.EncodeToString(sum[:8])+".json"), nil
}

func fileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// InstallBinary copies src into dir (empty = platform bin dir) and returns
// the installed path.
func InstallBinary(src, dir string) (string, error) {
	if dir == "" {
		pl, err := Host()
		if err != nil {
			return "", err
		}
		if dir, err = pl.BinDir(); err != nil {
			return "", err
		}
	}
	dir, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	dest := filepath.Join(dir, filepath.Base(src))
	if err := copyFile(src, dest, 0o755); err != nil {
		return "", err
	}
	if err := os.Chmod(dest, 0o755); err != nil {
		return "", err
	}
	sum, err := fileSHA256(dest)
	if err != nil {
		return "", err
	}
	rp, err := recordPath(dest)
	if err != nil {
		return dest, nil // installed, but cannot be uninstalled by Dopler
	}
	if err := os.MkdirAll(filepath.Dir(rp), 0o755); err != nil {
		return dest, nil
	}
	data, _ := json.Marshal(binRecord{Path: dest, SHA256: sum})
	return dest, os.WriteFile(rp, data, 0o644)
}

// UninstallBinary removes a file installed by InstallBinary. It refuses to
// delete a file Dopler did not install or that was changed since.
func UninstallBinary(path string) error {
	path, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	rp, err := recordPath(path)
	if err != nil {
		return err
	}
	data, err := os.ReadFile(rp)
	if err != nil {
		return fmt.Errorf("%s was not installed by Dopler", path)
	}
	var rec binRecord
	if err := json.Unmarshal(data, &rec); err != nil || rec.Path != path {
		return fmt.Errorf("%s: damaged install record", path)
	}
	if sum, err := fileSHA256(path); err == nil && sum != rec.SHA256 {
		return fmt.Errorf("%s was modified after installation; remove it manually", path)
	}
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}
	return os.Remove(rp)
}
