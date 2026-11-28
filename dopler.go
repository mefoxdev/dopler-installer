// Dopler — installer builder.
// Copyright (C) 2026 Dopler contributors
// SPDX-License-Identifier: GPL-3.0-or-later WITH Dopler-packaged-program-exception
// See LICENSE and LICENSE-EXCEPTION.md.

// Package dopler is Dopler as a Go library: build, package and install
// programs from a Go build script in any Go project.
//
// A build script, e.g. cmd/build/main.go:
//
//	package main
//
//	import "github.com/mefoxdev/dopler-installer"
//
//	func main() {
//		p := dopler.NewProject("myapp", "1.0.0")
//		p.GoPackage = "./cmd/myapp"
//		p.Manifest.License = "Proprietary"
//		p.Manifest.Targets = map[string]dopler.Target{
//			"linux/amd64": {}, "windows/amd64": {}, "darwin/arm64": {},
//		}
//		dopler.Main(p) // flags: -t -format -o -installer -no-build
//	}
//
// Run it with "go run ./cmd/build -format appimage,dop". Per-OS steps go
// into hooks registered with Project.OnBuild, which makes cmd/build/linux.go,
// windows.go and darwin.go natural places for them.
//
// The package pulls in the Linux, Windows and macOS packages, so every
// format and platform is available. It needs only the Go toolchain.
package dopler

import (
	"github.com/mefoxdev/dopler-installer/internal/core"
	_ "github.com/mefoxdev/dopler-installer/internal/linux"
	_ "github.com/mefoxdev/dopler-installer/internal/macos"
	_ "github.com/mefoxdev/dopler-installer/internal/windows"
)

// Re-exported types. They are aliases, so values flow freely between this
// package and the types' methods.
type (
	// Manifest describes a program (the contents of dopler.json).
	Manifest = core.Manifest
	// Target overrides the source dir / executable for one "os/arch".
	Target = core.Target
	// Package is an opened .dop package or self-extracting installer.
	Package = core.Package
	// Receipt records what an installation created.
	Receipt = core.Receipt
	// InstallOptions tunes Package.Install.
	InstallOptions = core.InstallOptions
	// Progress reports installation progress.
	Progress = core.Progress
	// Format is an output format of packing (dop, appimage, bin).
	Format = core.Format
	// BuildInput is what a Format receives.
	BuildInput = core.BuildInput
)

// ManifestFile is the default manifest file name.
const ManifestFile = core.FileName

// LoadManifest reads and validates a dopler.json.
func LoadManifest(path string) (*Manifest, error) { return core.Load(path) }

// OpenPackage opens a .dop file or a self-extracting installer.
func OpenPackage(path string) (*Package, error) { return core.OpenPackage(path) }

// Uninstall removes an installation made by Package.Install.
func Uninstall(dir string, progress Progress) error { return core.Uninstall(dir, progress) }

// InstallBinary copies a bare binary or AppImage into dir (empty = the
// platform's bin directory).
func InstallBinary(src, dir string) (string, error) { return core.InstallBinary(src, dir) }

// UninstallBinary removes a file installed by InstallBinary.
func UninstallBinary(path string) error { return core.UninstallBinary(path) }

// FormatNames lists the available output formats.
func FormatNames() []string { return core.FormatNames() }

// PackageName is the file name of the .dop for a target.
func PackageName(m *Manifest, target string) string { return core.PackageName(m, target) }

// RunUI shows a native window described by spec (see core.UISpec).
type (
	UISpec    = core.UISpec
	UIField   = core.Field
	UIAction  = core.Action
	UI        = core.UI
	UIHandler = core.UIHandler
)

// RunUI shows the native window of the host OS and blocks until it closes.
func RunUI(spec UISpec, h UIHandler) error { return core.RunUI(spec, h) }
