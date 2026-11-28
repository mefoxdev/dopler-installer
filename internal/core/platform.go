// Dopler — installer builder.
// Copyright (C) 2026 Dopler contributors
// SPDX-License-Identifier: GPL-3.0-or-later WITH Dopler-packaged-program-exception
// See LICENSE and LICENSE-EXCEPTION.md.

package core

import (
	"fmt"
	"io/fs"
	"sort"
	"sync"
)

// Platform is the OS-specific part of building an installer. Implementations
// live in internal/windows, internal/linux and internal/macos and register
// themselves in init(); commands pull them in with blank imports.
type Platform interface {
	// OS returns the GOOS value this platform handles.
	OS() string
	// InstallScript returns the installer entry script: its content,
	// file name inside the bundle and file mode.
	InstallScript(m *Manifest) (content, name string, mode fs.FileMode)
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
	return nil, fmt.Errorf("unsupported target OS %q", goos)
}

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

// Title returns the display name of the program.
func (m *Manifest) DisplayName() string {
	if m.Title != "" {
		return m.Title
	}
	return m.Name
}
