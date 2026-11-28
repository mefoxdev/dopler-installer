// Dopler — installer builder.
// Copyright (C) 2026 Dopler contributors
// SPDX-License-Identifier: GPL-3.0-or-later WITH Dopler-packaged-program-exception
// See LICENSE and LICENSE-EXCEPTION.md.

package main

import (
	"os"
	"path/filepath"

	"github.com/mefoxdev/dopler-installer"
)

// Linux-only step: ship a README next to the binary.
func init() {
	project.OnBuild("linux", func(ctx *dopler.BuildContext) error {
		return os.WriteFile(filepath.Join(ctx.Dir, "README.txt"), []byte("hello for "+ctx.Target+"\n"), 0o644)
	})
}
