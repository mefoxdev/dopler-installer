// Dopler — installer builder.
// Copyright (C) 2026 Dopler contributors
// SPDX-License-Identifier: GPL-3.0-or-later WITH Dopler-packaged-program-exception
// See LICENSE and LICENSE-EXCEPTION.md.

package core

import (
	"fmt"
	"runtime"
	"sort"
	"sync"
)

// Integration describes an installed program for OS integration.
type Integration struct {
	Manifest *Manifest
	Dir      string // install directory
	ExecPath string // absolute path of the main executable
	// UninstallCmd is a command line that uninstalls the program.
	UninstallCmd []string
}

// Platform is the OS-specific part of installing a program. Implementations
// live in internal/windows, internal/linux and internal/macos and register
// themselves in init(); commands pull them in with blank imports.
type Platform interface {
	// OS returns the GOOS value this platform handles.
	OS() string
	// DefaultInstallDir is where m is installed when the user picks nothing.
	DefaultInstallDir(m *Manifest) (string, error)
	// BinDir is where single-file programs (bare binaries, AppImages) go.
	BinDir() (string, error)
	// Integrate creates shortcuts / menu entries / registry entries and
	// returns identifiers of everything it created, for Unintegrate.
	Integrate(in Integration) (artifacts []string, err error)
	// Unintegrate removes what Integrate created. Missing items are not errors.
	Unintegrate(artifacts []string) error
}

var (
	mu        sync.RWMutex
	platforms = map[string]Platform{}
)

// Register adds a platform. It panics on duplicates (programmer error).
func Register(p Platform) {
	mu.Lock()
	defer mu.Unlock()
	if _, dup := platforms[p.OS()]; dup {
		panic("core: duplicate platform " + p.OS())
	}
	platforms[p.OS()] = p
}

// PlatformFor returns the platform registered for goos.
func PlatformFor(goos string) (Platform, error) {
	mu.RLock()
	defer mu.RUnlock()
	if p, ok := platforms[goos]; ok {
		return p, nil
	}
	return nil, fmt.Errorf("unsupported OS %q", goos)
}

// Host returns the platform of the running OS.
func Host() (Platform, error) { return PlatformFor(runtime.GOOS) }

// Platforms lists registered OS names.
func Platforms() []string {
	mu.RLock()
	defer mu.RUnlock()
	var s []string
	for k := range platforms {
		s = append(s, k)
	}
	sort.Strings(s)
	return s
}
