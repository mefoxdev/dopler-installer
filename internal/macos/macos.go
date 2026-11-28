// Dopler — installer builder.
// Copyright (C) 2026 Dopler contributors
// SPDX-License-Identifier: GPL-3.0-or-later WITH Dopler-packaged-program-exception
// See LICENSE and LICENSE-EXCEPTION.md.

// Package macos holds the macOS-specific part of Dopler: install paths,
// command-line integration and the native (Cocoa) GUI.
package macos

import (
	"os"
	"path/filepath"

	"github.com/mefoxdev/dopler-installer/internal/core"
)

type platform struct{}

func init() { core.Register(platform{}) }

func (platform) OS() string { return "darwin" }

func (platform) DefaultInstallDir(m *core.Manifest) (string, error) {
	h, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(h, "Applications", m.DisplayName()), nil
}

func (platform) BinDir() (string, error) {
	h, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(h, ".local", "bin"), nil
}

// Integrate links the executable into ~/.local/bin. .app bundles and
// Launchpad entries are future work.
func (platform) Integrate(in core.Integration) ([]string, error) {
	h, err := os.UserHomeDir()
	if err != nil {
		return nil, nil
	}
	bin := filepath.Join(h, ".local", "bin")
	link := filepath.Join(bin, in.Manifest.Name)
	if _, lerr := os.Lstat(link); !os.IsNotExist(lerr) {
		return nil, nil // never clobber something else
	}
	if err := os.MkdirAll(bin, 0o755); err != nil {
		return nil, nil
	}
	if err := os.Symlink(in.ExecPath, link); err != nil {
		return nil, nil
	}
	return []string{link}, nil
}

func (platform) Unintegrate(arts []string) error {
	for _, a := range arts {
		if err := os.Remove(a); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return nil
}
