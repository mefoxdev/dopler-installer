// Dopler — installer builder.
// Copyright (C) 2026 Dopler contributors
// SPDX-License-Identifier: GPL-3.0-or-later WITH Dopler-packaged-program-exception
// See LICENSE and LICENSE-EXCEPTION.md.

package main

import "github.com/mefoxdev/dopler-installer"

// macOS-only step.
func init() {
	project.OnBuild("darwin", func(ctx *dopler.BuildContext) error {
		return nil // e.g. codesign ctx.Dir + "/" + ctx.Exec
	})
}
