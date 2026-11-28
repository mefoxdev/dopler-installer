// Dopler — installer builder.
// Copyright (C) 2026 Dopler contributors
// SPDX-License-Identifier: GPL-3.0-or-later WITH Dopler-packaged-program-exception
// See LICENSE and LICENSE-EXCEPTION.md.

//go:build !windows

package windows

import "github.com/mefoxdev/dopler-installer/internal/core"

func integrate(core.Integration) ([]string, error) { return nil, nil }
func unintegrate([]string) error                   { return nil }
