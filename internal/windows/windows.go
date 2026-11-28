// Dopler — installer builder.
// Copyright (C) 2026 Dopler contributors
// SPDX-License-Identifier: GPL-3.0-or-later WITH Dopler-packaged-program-exception
// See LICENSE and LICENSE-EXCEPTION.md.

// Package windows holds Windows-specific installer generation.
package windows

import (
	"fmt"
	"io/fs"

	"github.com/mefoxdev/dopler-installer/internal/core"
)

type platform struct{}

func init() { core.Register(platform{}) }

func (platform) OS() string { return "windows" }

func (platform) InstallScript(m *core.Manifest) (string, string, fs.FileMode) {
	s := fmt.Sprintf("@echo off\r\nrem %s %s — built with Dopler (https://github.com/mefoxdev/dopler-installer)\r\n"+
		"set DEST=%%LOCALAPPDATA%%\\Programs\\%s\r\nmkdir \"%%DEST%%\" 2>nul\r\n"+
		"xcopy /E /I /Y \"%%~dp0payload\" \"%%DEST%%\"\r\necho Installed to %%DEST%%\r\n",
		m.DisplayName(), m.Version, m.Name)
	return s, "install.bat", 0o644
}
