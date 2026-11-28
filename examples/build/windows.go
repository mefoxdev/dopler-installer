// Dopler — installer builder.
// Copyright (C) 2026 Dopler contributors
// SPDX-License-Identifier: GPL-3.0-or-later WITH Dopler-packaged-program-exception
// See LICENSE and LICENSE-EXCEPTION.md.

package main

import "github.com/mefoxdev/dopler-installer"

// Windows-only step: build a GUI program without a console window.
func init() {
	project.OnBuild("windows", func(ctx *dopler.BuildContext) error {
		return nil // e.g. add a .syso manifest, sign ctx.Exec, copy DLLs into ctx.Dir
	})
}
