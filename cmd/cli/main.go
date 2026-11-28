// Dopler — installer builder.
// Copyright (C) 2026 Dopler contributors
// SPDX-License-Identifier: GPL-3.0-or-later WITH Dopler-packaged-program-exception
// See LICENSE and LICENSE-EXCEPTION.md.

// Command cli (built as "dopler") packs a program and builds installers for target OSes.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/mefoxdev/dopler-installer/internal/core"
	_ "github.com/mefoxdev/dopler-installer/internal/linux"
	_ "github.com/mefoxdev/dopler-installer/internal/macos"
	_ "github.com/mefoxdev/dopler-installer/internal/windows"
)

const usage = `Dopler — build installers for your program.

Usage:
  dopler init [-f dopler.json]          write a starter manifest
  dopler pack [-f dopler.json] [-o out] build installers for all targets
  dopler version
`

func main() {
	if len(os.Args) < 2 {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "init":
		err = cmdInit(os.Args[2:])
	case "pack":
		err = cmdPack(os.Args[2:])
	case "version":
		fmt.Println("dopler 0.1.0-dev")
	case "-h", "--help", "help":
		fmt.Print(usage)
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n\n%s", os.Args[1], usage)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "dopler:", err)
		os.Exit(1)
	}
}

func cmdInit(args []string) error {
	fs := flag.NewFlagSet("init", flag.ExitOnError)
	file := fs.String("f", core.FileName, "manifest path")
	fs.Parse(args)
	if _, err := os.Stat(*file); err == nil {
		return fmt.Errorf("%s already exists", *file)
	}
	data, _ := json.MarshalIndent(core.Example(), "", "  ")
	return os.WriteFile(*file, append(data, '\n'), 0o644)
}

func cmdPack(args []string) error {
	fs := flag.NewFlagSet("pack", flag.ExitOnError)
	file := fs.String("f", core.FileName, "manifest path")
	out := fs.String("o", "out", "output directory")
	fs.Parse(args)
	m, err := core.Load(*file)
	if err != nil {
		return err
	}
	paths, err := core.Build(m, filepath.Dir(*file), *out)
	for _, p := range paths {
		fmt.Println("wrote", p)
	}
	return err
}
