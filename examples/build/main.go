// Dopler — installer builder.
// Copyright (C) 2026 Dopler contributors
// SPDX-License-Identifier: GPL-3.0-or-later WITH Dopler-packaged-program-exception
// See LICENSE and LICENSE-EXCEPTION.md.

// Example build script. In your own project put it at cmd/build/main.go and
// run it from the project root:
//
//	go run ./cmd/build -format appimage,dop -installer
//
// "go run ./cmd/build/main.go" works as well (only this file is compiled);
// per-OS files such as linux.go add their hooks in init() and are picked up
// by "go run ./cmd/build".
package main

import "github.com/mefoxdev/dopler-installer"

var project = dopler.NewProject("hello", "1.0.0")

func main() {
	project.GoPackage = "./cmd/hello"
	project.Manifest.Title = "Hello"
	project.Manifest.License = "Proprietary" // the packaged program keeps its own license
	project.Manifest.Terminal = true
	project.Manifest.Targets = map[string]dopler.Target{
		"linux/amd64":   {},
		"linux/arm64":   {},
		"windows/amd64": {},
		"darwin/arm64":  {},
	}
	dopler.Main(project)
}
