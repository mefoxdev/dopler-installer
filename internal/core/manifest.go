// Dopler — installer builder.
// Copyright (C) 2026 Dopler contributors
// SPDX-License-Identifier: GPL-3.0-or-later WITH Dopler-packaged-program-exception
// See LICENSE and LICENSE-EXCEPTION.md.

// Package core holds the OS-independent part of Dopler: the manifest, the
// .dop package format, install/uninstall logic, the platform registry and
// the UI contract implemented natively by each OS package.
package core

import (
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"sort"
	"strings"
)

// FileName is the default manifest file name.
const FileName = "dopler.json"

// Target overrides Manifest.Dir / Manifest.Exec for one "os/arch".
type Target struct {
	Dir  string `json:"dir,omitempty"`
	Exec string `json:"exec,omitempty"`
}

// Manifest is the contents of dopler.json (and of dopler.json inside a .dop).
type Manifest struct {
	Name      string `json:"name"`    // short id: letters, digits, '-', '_'
	Title     string `json:"title"`   // human readable name
	Version   string `json:"version"` // program version
	Publisher string `json:"publisher,omitempty"`
	License   string `json:"license"`            // license of the packaged program (informational)
	Icon      string `json:"icon,omitempty"`     // PNG icon for AppImage, relative to the manifest
	Terminal  bool   `json:"terminal,omitempty"` // console program (AppImage runs it in a terminal)
	Dir       string `json:"dir"`                // default directory with the files to install
	Exec      string `json:"exec"`               // default main executable, relative to Dir
	// Targets maps "os/arch" (e.g. "linux/amd64") to per-target overrides.
	Targets map[string]Target `json:"targets"`

	// Target is set inside a built package: the "os/arch" it was built for.
	PackageTarget string `json:"package_target,omitempty"`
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
	if len(m.Targets) == 0 {
		return fmt.Errorf("at least one target is required")
	}
	for _, t := range m.TargetNames() {
		if _, _, ok := SplitTarget(t); !ok {
			return fmt.Errorf("bad target %q (want os/arch)", t)
		}
		dir, exec, err := m.Resolve(t)
		if err != nil {
			return err
		}
		if dir == "" || exec == "" {
			return fmt.Errorf("target %s: dir and exec are required (set them on the target or at top level)", t)
		}
		if strings.HasPrefix(exec, "/") || strings.Contains(exec, "..") {
			return fmt.Errorf("target %s: exec %q must be a relative path inside dir", t, exec)
		}
	}
	return nil
}

// TargetNames returns the targets sorted.
func (m *Manifest) TargetNames() []string {
	s := make([]string, 0, len(m.Targets))
	for k := range m.Targets {
		s = append(s, k)
	}
	sort.Strings(s)
	return s
}

// Resolve returns the source dir and executable for a target.
func (m *Manifest) Resolve(target string) (dir, exec string, err error) {
	t, ok := m.Targets[target]
	if !ok {
		return "", "", fmt.Errorf("target %q is not in the manifest", target)
	}
	dir, exec = m.Dir, m.Exec
	if t.Dir != "" {
		dir = t.Dir
	}
	if t.Exec != "" {
		exec = t.Exec
	}
	return dir, exec, nil
}

// DisplayName returns the human readable name.
func (m *Manifest) DisplayName() string {
	if m.Title != "" {
		return m.Title
	}
	return m.Name
}

// SplitTarget splits "os/arch".
func SplitTarget(t string) (goos, goarch string, ok bool) {
	i := strings.IndexByte(t, '/')
	if i <= 0 || i == len(t)-1 {
		return "", "", false
	}
	return t[:i], t[i+1:], true
}

// Example returns a starter manifest.
func Example() *Manifest {
	return &Manifest{
		Name: "myapp", Title: "My App", Version: "1.0.0", License: "Proprietary",
		Targets: map[string]Target{
			"linux/amd64":   {Dir: "dist/linux-amd64", Exec: "myapp"},
			"windows/amd64": {Dir: "dist/windows-amd64", Exec: "myapp.exe"},
			"darwin/arm64":  {Dir: "dist/darwin-arm64", Exec: "myapp"},
		},
	}
}
