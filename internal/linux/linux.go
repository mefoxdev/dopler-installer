// Dopler — installer builder.
// Copyright (C) 2026 Dopler contributors
// SPDX-License-Identifier: GPL-3.0-or-later WITH Dopler-packaged-program-exception
// See LICENSE and LICENSE-EXCEPTION.md.

// Package linux holds the Linux-specific part of Dopler: install paths,
// desktop-menu integration and the native (GTK) GUI.
package linux

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/mefoxdev/dopler-installer/internal/core"
)

type platform struct{}

func init() { core.Register(platform{}) }

func (platform) OS() string { return "linux" }

func dataHome() (string, error) {
	if d := os.Getenv("XDG_DATA_HOME"); d != "" && filepath.IsAbs(d) {
		return d, nil
	}
	h, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(h, ".local", "share"), nil
}

func (platform) DefaultInstallDir(m *core.Manifest) (string, error) {
	d, err := dataHome()
	if err != nil {
		return "", err
	}
	return filepath.Join(d, m.Name), nil
}

// desktopQuote quotes a path for the Exec key of a .desktop file: first the
// Exec quoting rule (backslash-escape " ` $ \), then the string-value rule
// (every backslash doubled), as the Desktop Entry spec prescribes.
func desktopQuote(s string) string {
	s = strings.ReplaceAll(s, "%", "%%")
	q := strings.NewReplacer("\\", "\\\\", "\"", "\\\"", "`", "\\`", "$", "\\$").Replace(s)
	return "\"" + strings.ReplaceAll(q, "\\", "\\\\") + "\""
}

func (platform) BinDir() (string, error) {
	h, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(h, ".local", "bin"), nil
}

func (platform) Integrate(in core.Integration) ([]string, error) {
	var arts []string
	d, err := dataHome()
	if err != nil {
		return nil, err
	}
	m := in.Manifest

	// ~/.local/share/applications/<name>.desktop
	appDir := filepath.Join(d, "applications")
	if err := os.MkdirAll(appDir, 0o755); err != nil {
		return arts, err
	}
	desk := filepath.Join(appDir, "dopler-"+m.Name+".desktop")
	content := fmt.Sprintf("[Desktop Entry]\nType=Application\nName=%s\nVersion=1.0\nComment=%s %s\nExec=%s\nPath=%s\nTerminal=false\nCategories=Utility;\n",
		oneLine(m.DisplayName()), oneLine(m.DisplayName()), oneLine(m.Version), desktopQuote(in.ExecPath), oneLine(in.Dir))
	if err := os.WriteFile(desk, []byte(content), 0o644); err != nil {
		return arts, err
	}
	arts = append(arts, desk)

	// ~/.local/bin/<name> -> executable (never clobber something else).
	h, err := os.UserHomeDir()
	if err == nil {
		bin := filepath.Join(h, ".local", "bin")
		link := filepath.Join(bin, m.Name)
		if _, lerr := os.Lstat(link); os.IsNotExist(lerr) {
			if err := os.MkdirAll(bin, 0o755); err == nil {
				if err := os.Symlink(in.ExecPath, link); err == nil {
					arts = append(arts, link)
				}
			}
		}
	}
	return arts, nil
}

func oneLine(s string) string {
	return strings.NewReplacer("\n", " ", "\r", " ").Replace(s)
}

func (platform) Unintegrate(arts []string) error {
	for _, a := range arts {
		if err := os.Remove(a); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return nil
}
