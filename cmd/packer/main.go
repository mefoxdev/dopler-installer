// Dopler — installer builder.
// Copyright (C) 2026 Dopler contributors
// SPDX-License-Identifier: GPL-3.0-or-later WITH Dopler-packaged-program-exception
// See LICENSE and LICENSE-EXCEPTION.md.

// Command packer (built as "dopler-packer") is the graphical packager: pick
// a manifest and an output folder, get .dop packages and installers.
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/mefoxdev/dopler-installer/internal/core"
	_ "github.com/mefoxdev/dopler-installer/internal/linux"
	_ "github.com/mefoxdev/dopler-installer/internal/macos"
	_ "github.com/mefoxdev/dopler-installer/internal/windows"
)

func main() {
	spec := core.UISpec{
		Title:   "Dopler Packer",
		Heading: "Dopler Packer",
		Text:    "Pack a program into installable packages for every target of its manifest.",
		Fields: []core.Field{
			{ID: "manifest", Label: "Manifest:", Kind: core.FieldFile, Value: core.FileName},
			{ID: "out", Label: "Output folder:", Kind: core.FieldDir, Value: "out"},
			{ID: "installer", Label: "Also build self-extracting installers", Kind: core.FieldCheck, Value: "true"},
		},
		Actions: []core.Action{{ID: "close", Label: "Close"}, {ID: "pack", Label: "Pack", Default: true}},
		Log:     true,
	}
	err := core.RunUI(spec, func(ui core.UI, id string) {
		switch id {
		case "close":
			ui.Close()
		case "pack":
			ui.SetEnabled("pack", false)
			defer ui.SetEnabled("pack", true)
			if err := pack(ui); err != nil {
				ui.SetStatus("Failed")
				ui.Log("error: " + err.Error())
				ui.Message(true, err.Error())
				return
			}
			ui.SetStatus("Done")
		}
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "dopler-packer:", err)
		os.Exit(1)
	}
}

func stubDirs() []string {
	dirs := []string{os.Getenv("DOPLER_STUBS")}
	if self, err := os.Executable(); err == nil {
		d := filepath.Dir(self)
		dirs = append(dirs, d, filepath.Join(d, "stubs"))
	}
	return dirs
}

func pack(ui core.UI) error {
	file, out := ui.Value("manifest"), ui.Value("out")
	m, err := core.Load(file)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		return err
	}
	withInst := ui.Value("installer") == "true"
	targets := m.TargetNames()
	for i, t := range targets {
		ui.SetStatus("Packing " + t)
		pkg := filepath.Join(out, core.PackageName(m, t))
		if err := core.Pack(m, filepath.Dir(file), t, pkg); err != nil {
			return err
		}
		ui.Log("wrote " + pkg)
		if withInst {
			stub, err := core.FindStub(t, stubDirs()...)
			if err != nil {
				return err
			}
			name := strings.TrimSuffix(core.PackageName(m, t), ".dop") + "-setup"
			if goos, _, _ := core.SplitTarget(t); goos == "windows" {
				name += ".exe"
			}
			dst := filepath.Join(out, name)
			if err := core.MakeInstaller(stub, pkg, dst); err != nil {
				return err
			}
			ui.Log("wrote " + dst)
		}
		ui.SetProgress(float64(i+1) / float64(len(targets)))
	}
	return nil
}
