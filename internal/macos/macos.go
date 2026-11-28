// Dopler — installer builder.
// Copyright (C) 2026 Dopler contributors
// SPDX-License-Identifier: GPL-3.0-or-later WITH Dopler-packaged-program-exception
// See LICENSE and LICENSE-EXCEPTION.md.

// Package macos holds macOS-specific installer generation.
package macos

import (
	"fmt"
	"io/fs"
	"strings"

	"github.com/mefoxdev/dopler-installer/internal/core"
)

type platform struct{}

func init() { core.Register(platform{}) }

func (platform) OS() string { return "darwin" }

func (platform) InstallScript(m *core.Manifest) (string, string, fs.FileMode) {
	root := "$HOME/Applications/" + m.Name
	s := fmt.Sprintf(`#!/bin/sh
# %s %s — built with Dopler (https://github.com/mefoxdev/dopler-installer)
set -e
DEST="${DOPLER_PREFIX:-%s}"
HERE="$(cd "$(dirname "$0")" && pwd)"
mkdir -p "$DEST" "$HOME/.local/bin"
cp -R "$HERE/payload/." "$DEST/"
ln -sf "$DEST/%s" "$HOME/.local/bin/%s"
echo "Installed to $DEST"
`, m.DisplayName(), m.Version, root, strings.TrimPrefix(m.Exec, "/"), m.Name)
	return s, "install.sh", 0o755
}
