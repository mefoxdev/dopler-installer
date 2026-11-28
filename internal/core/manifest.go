// Dopler — installer builder.
// Copyright (C) 2026 Dopler contributors
// SPDX-License-Identifier: GPL-3.0-or-later WITH Dopler-packaged-program-exception
// See LICENSE and LICENSE-EXCEPTION.md.

// Package core holds the OS-independent part of Dopler: the manifest,
// the platform registry and the packing pipeline.
package core

import (
	"encoding/json"
	"fmt"
	"os"
	"regexp"
)

// FileName is the default manifest file name.
const FileName = "dopler.json"

// Manifest is the contents of dopler.json.
type Manifest struct {
	Name    string `json:"name"`    // short id: letters, digits, '-', '_'
	Title   string `json:"title"`   // human readable name
	Version string `json:"version"` // program version
	License string `json:"license"` // license of the packaged program (informational)
	Dir     string `json:"dir"`     // directory with the files to install
	Exec    string `json:"exec"`    // main executable, relative to Dir
	// Targets lists "os/arch" pairs, e.g. "linux/amd64", "windows/amd64".
	Targets []string `json:"targets"`
}

var nameRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]*$`)

// Load reads and validates a manifest.
func Load(path string) (*Manifest, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var m Manifest
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if err := m.Validate(); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return &m, nil
}

// Validate checks required fields.
func (m *Manifest) Validate() error {
	if !nameRe.MatchString(m.Name) {
		return fmt.Errorf("name %q must match %s", m.Name, nameRe)
	}
	if m.Version == "" {
		return fmt.Errorf("version is required")
	}
	if m.Dir == "" {
		return fmt.Errorf("dir is required")
	}
	if m.Exec == "" {
		return fmt.Errorf("exec is required")
	}
	if len(m.Targets) == 0 {
		return fmt.Errorf("at least one target is required")
	}
	for _, t := range m.Targets {
		if _, _, ok := SplitTarget(t); !ok {
			return fmt.Errorf("bad target %q (want os/arch)", t)
		}
	}
	return nil
}

// SplitTarget splits "os/arch".
func SplitTarget(t string) (goos, goarch string, ok bool) {
	for i := 0; i < len(t); i++ {
		if t[i] == '/' && i > 0 && i < len(t)-1 {
			return t[:i], t[i+1:], true
		}
	}
	return "", "", false
}

// Example returns a starter manifest.
func Example() *Manifest {
	return &Manifest{
		Name: "myapp", Title: "My App", Version: "1.0.0",
		License: "Proprietary", Dir: "dist", Exec: "myapp",
		Targets: []string{"linux/amd64", "windows/amd64", "darwin/arm64"},
	}
}
