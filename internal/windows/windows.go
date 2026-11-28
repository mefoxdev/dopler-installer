// Dopler — installer builder.
// Copyright (C) 2026 Dopler contributors
// SPDX-License-Identifier: GPL-3.0-or-later WITH Dopler-packaged-program-exception
// See LICENSE and LICENSE-EXCEPTION.md.

// Package windows holds the Windows-specific part of Dopler: install paths,
// Add/Remove Programs integration and the native (Win32) GUI.
package windows

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/mefoxdev/dopler-installer/internal/core"
)

type platform struct{}

func init() { core.Register(platform{}) }

func (platform) OS() string { return "windows" }

func (platform) DefaultInstallDir(m *core.Manifest) (string, error) {
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		return "", errors.New("LOCALAPPDATA is not set")
	}
	return filepath.Join(base, "Programs", m.DisplayName()), nil
}

func (platform) BinDir() (string, error) {
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		return "", errors.New("LOCALAPPDATA is not set")
	}
	return filepath.Join(base, "Programs", "bin"), nil
}

// Integrate adds an Add/Remove Programs entry (per-user). Start menu
// shortcuts are future work.
func (platform) Integrate(in core.Integration) ([]string, error) {
	return integrate(in)
}

func (platform) Unintegrate(arts []string) error {
	return unintegrate(arts)
}

// quoteArg quotes one argument for a Windows command line.
func quoteArg(s string) string {
	return `"` + strings.ReplaceAll(s, `"`, `\"`) + `"`
}
