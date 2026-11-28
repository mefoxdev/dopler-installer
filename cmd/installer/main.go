// Dopler — installer builder.
// Copyright (C) 2026 Dopler contributors
// SPDX-License-Identifier: GPL-3.0-or-later WITH Dopler-packaged-program-exception
// See LICENSE and LICENSE-EXCEPTION.md.

// Command installer (built as "dopler-installer") is the graphical
// installer. Built alone it installs a package given on the command line;
// with a .dop appended to it (see "dopler pack -installer") it is a
// self-extracting setup program. "uninstall <dir>" runs the uninstaller.
package main

import (
	"fmt"
	"os"
	"runtime"

	"github.com/mefoxdev/dopler-installer/internal/core"
	_ "github.com/mefoxdev/dopler-installer/internal/linux"
	_ "github.com/mefoxdev/dopler-installer/internal/macos"
	_ "github.com/mefoxdev/dopler-installer/internal/windows"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "dopler-installer:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 2 && args[0] == "uninstall" {
		return runUninstall(args[1])
	}
	// Package: first argument, else ourselves (appended package).
	src := ""
	if len(args) == 1 {
		src = args[0]
	} else if self, err := os.Executable(); err == nil {
		src = self
	}
	p, err := core.OpenPackage(src)
	if err != nil {
		return fmt.Errorf("nothing to install: %w\nusage: dopler-installer <file.dop> | uninstall <dir>", err)
	}
	defer p.Close()
	return runInstall(p)
}

func runInstall(p *core.Package) error {
	m := p.Manifest
	def, _ := p.DefaultInstallDir()
	text := fmt.Sprintf("Version %s", m.Version)
	if m.Publisher != "" {
		text += " · " + m.Publisher
	}
	if m.License != "" {
		text += "\nLicense of the program: " + m.License
	}
	spec := core.UISpec{
		Title:    "Install " + m.DisplayName(),
		Heading:  m.DisplayName(),
		Text:     text,
		Fields:   []core.Field{{ID: "dir", Label: "Install to:", Kind: core.FieldDir, Value: def}},
		Actions:  []core.Action{{ID: "cancel", Label: "Cancel"}, {ID: "install", Label: "Install", Default: true}},
		Progress: true,
	}
	hostErr := p.CheckHost(runtime.GOOS, runtime.GOARCH)
	return core.RunUI(spec, func(ui core.UI, id string) {
		switch id {
		case "cancel", "close":
			ui.Close()
		case "install":
			if hostErr != nil {
				ui.Message(true, hostErr.Error())
				return
			}
			dir := ui.Value("dir")
			ui.SetEnabled("install", false)
			ui.SetEnabled("cancel", false)
			ui.SetEnabled("dir", false)
			ui.SetStatus("Installing…")
			rc, err := p.Install(core.InstallOptions{Dir: dir, Progress: func(done, total int, name string) {
				ui.SetProgress(float64(done) / float64(total))
				ui.SetStatus(name)
			}})
			if err != nil {
				ui.SetStatus("Failed")
				ui.Message(true, "Installation failed:\n"+err.Error())
				ui.SetEnabled("cancel", true)
				ui.SetEnabled("install", true)
				ui.SetEnabled("dir", true)
				return
			}
			ui.SetProgress(1)
			ui.SetStatus("Installed to " + rc.Dir)
			ui.Message(false, m.DisplayName()+" was installed to\n"+rc.Dir)
			ui.Close()
		}
	})
}

func runUninstall(dir string) error {
	rc, err := core.ReadReceipt(dir)
	if err != nil {
		return err
	}
	spec := core.UISpec{
		Title:    "Uninstall " + rc.Name,
		Heading:  "Uninstall " + rc.Name,
		Text:     fmt.Sprintf("Version %s will be removed from\n%s", rc.Version, rc.Dir),
		Actions:  []core.Action{{ID: "cancel", Label: "Cancel"}, {ID: "remove", Label: "Uninstall", Default: true}},
		Progress: true,
	}
	return core.RunUI(spec, func(ui core.UI, id string) {
		switch id {
		case "cancel":
			ui.Close()
		case "remove":
			ui.SetEnabled("remove", false)
			ui.SetEnabled("cancel", false)
			err := core.Uninstall(dir, func(done, total int, name string) {
				ui.SetProgress(float64(done) / float64(total))
				ui.SetStatus(name)
			})
			if err != nil {
				ui.Message(true, "Uninstall failed:\n"+err.Error())
				ui.SetEnabled("cancel", true)
				ui.SetEnabled("remove", true)
				return
			}
			ui.Message(false, rc.Name+" was removed.")
			ui.Close()
		}
	})
}
