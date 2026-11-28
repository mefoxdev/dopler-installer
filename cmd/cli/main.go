// Dopler — installer builder.
// Copyright (C) 2026 Dopler contributors
// SPDX-License-Identifier: GPL-3.0-or-later WITH Dopler-packaged-program-exception
// See LICENSE and LICENSE-EXCEPTION.md.

// Command cli (built as "dopler") is the command-line client:
//
//	dopler init | pack | install | uninstall | info
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/mefoxdev/dopler-installer/internal/core"
	_ "github.com/mefoxdev/dopler-installer/internal/linux"
	_ "github.com/mefoxdev/dopler-installer/internal/macos"
	_ "github.com/mefoxdev/dopler-installer/internal/windows"
)

const usage = `Dopler — pack programs and install them.

Usage:
  dopler init      [-f dopler.json]                 write a starter manifest
  dopler pack      [-f dopler.json] [-o out] [-t os/arch] [-format list] [-installer]
                                                    formats (comma separated):
                                                    dop (default), appimage, bin
                                                    -installer adds a self-extracting setup
  dopler install   [-d dir] <file>                  install a .dop / setup, or a
                                                    bare binary / AppImage (copied to ~/.local/bin)
  dopler uninstall <dir|file>                       remove an installation
  dopler info      <file.dop|setup>                 show package contents
  dopler version
`

func main() {
	if len(os.Args) < 2 {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	cmds := map[string]func([]string) error{
		"init": cmdInit, "pack": cmdPack, "install": cmdInstall,
		"uninstall": cmdUninstall, "info": cmdInfo,
	}
	switch c := os.Args[1]; c {
	case "version", "-v", "--version":
		fmt.Println("dopler 0.2.0-dev")
	case "-h", "--help", "help":
		fmt.Print(usage)
	default:
		fn, ok := cmds[c]
		if !ok {
			fmt.Fprintf(os.Stderr, "unknown command %q\n\n%s", c, usage)
			os.Exit(2)
		}
		if err := fn(os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, "dopler:", err)
			os.Exit(1)
		}
	}
}

func newFlags(name string) *flag.FlagSet {
	return flag.NewFlagSet(name, flag.ExitOnError)
}

func cmdInit(args []string) error {
	fs := newFlags("init")
	file := fs.String("f", core.FileName, "manifest path")
	fs.Parse(args)
	if _, err := os.Stat(*file); err == nil {
		return fmt.Errorf("%s already exists", *file)
	}
	data, _ := json.MarshalIndent(core.Example(), "", "  ")
	return os.WriteFile(*file, append(data, '\n'), 0o644)
}

func stubDirs() []string {
	dirs := []string{os.Getenv("DOPLER_STUBS")}
	if self, err := os.Executable(); err == nil {
		d := filepath.Dir(self)
		dirs = append(dirs, d, filepath.Join(d, "stubs"))
	}
	return dirs
}

func cmdPack(args []string) error {
	fs := newFlags("pack")
	file := fs.String("f", core.FileName, "manifest path")
	out := fs.String("o", "out", "output directory")
	only := fs.String("t", "", "build only this target (os/arch)")
	formats := fs.String("format", "dop", "output formats, comma separated: "+strings.Join(core.FormatNames(), ", "))
	inst := fs.Bool("installer", false, "also build self-extracting installers")
	fs.Parse(args)
	m, err := core.Load(*file)
	if err != nil {
		return err
	}
	targets := m.TargetNames()
	if *only != "" {
		if _, ok := m.Targets[*only]; !ok {
			return fmt.Errorf("target %q is not in the manifest", *only)
		}
		targets = []string{*only}
	}
	if err := os.MkdirAll(*out, 0o755); err != nil {
		return err
	}
	var fmts []core.Format
	for _, n := range strings.Split(*formats, ",") {
		f, err := core.FormatByName(strings.TrimSpace(n))
		if err != nil {
			return err
		}
		fmts = append(fmts, f)
	}
	base := filepath.Dir(*file)
	built := 0
	for _, t := range targets {
		goos, goarch, _ := core.SplitTarget(t)
		for _, f := range fmts {
			if !f.Supports(goos, goarch) {
				if len(targets) == 1 {
					return fmt.Errorf("format %s does not support %s", f.Name(), t)
				}
				fmt.Printf("skip  %s for %s (not supported)\n", f.Name(), t)
				continue
			}
			p, err := core.BuildFormat(m, base, t, *out, f)
			if err != nil {
				return fmt.Errorf("%s (%s): %w", t, f.Name(), err)
			}
			fmt.Println("wrote", p)
			built++
		}
		if *inst {
			pkg := filepath.Join(*out, core.PackageName(m, t))
			if _, err := os.Stat(pkg); err != nil {
				if err := core.Pack(m, base, t, pkg); err != nil {
					return err
				}
			}
			stub, err := core.FindStub(t, stubDirs()...)
			if err != nil {
				return err
			}
			name := strings.TrimSuffix(core.PackageName(m, t), ".dop") + "-setup"
			if goos == "windows" {
				name += ".exe"
			}
			dst := filepath.Join(*out, name)
			if err := core.MakeInstaller(stub, pkg, dst); err != nil {
				return err
			}
			fmt.Println("wrote", dst)
			built++
		}
	}
	if built == 0 {
		return fmt.Errorf("nothing was built")
	}
	return nil
}

func cmdInstall(args []string) error {
	fs := newFlags("install")
	dir := fs.String("d", "", "install directory (default: per-user location)")
	fs.Parse(args)
	if fs.NArg() != 1 {
		return fmt.Errorf("usage: dopler install [-d dir] <file.dop|setup>")
	}
	p, err := core.OpenPackage(fs.Arg(0))
	if err != nil {
		if core.IsExecutableFile(fs.Arg(0)) { // bare binary or AppImage
			dest, ierr := core.InstallBinary(fs.Arg(0), *dir)
			if ierr != nil {
				return ierr
			}
			fmt.Println("Installed", dest)
			return nil
		}
		return err
	}
	defer p.Close()
	if err := p.CheckHost(runtime.GOOS, runtime.GOARCH); err != nil {
		return err
	}
	last := -1
	rc, err := p.Install(core.InstallOptions{Dir: *dir, Progress: func(done, total int, name string) {
		if pct := done * 100 / total; pct != last && pct%10 == 0 {
			last = pct
			fmt.Printf("  %3d%%\n", pct)
		}
	}})
	if err != nil {
		return err
	}
	fmt.Printf("Installed %s %s to %s\n", p.Manifest.DisplayName(), p.Manifest.Version, rc.Dir)
	return nil
}

func cmdUninstall(args []string) error {
	if len(args) != 1 {
		return fmt.Errorf("usage: dopler uninstall <dir|file>")
	}
	if st, err := os.Stat(args[0]); err == nil && !st.IsDir() {
		if err := core.UninstallBinary(args[0]); err != nil {
			return err
		}
		fmt.Println("Removed", args[0])
		return nil
	}
	rc, err := core.ReadReceipt(args[0])
	if err != nil {
		return err
	}
	if err := core.Uninstall(args[0], nil); err != nil {
		return err
	}
	fmt.Printf("Removed %s %s from %s\n", rc.Name, rc.Version, rc.Dir)
	return nil
}

func cmdInfo(args []string) error {
	if len(args) != 1 {
		return fmt.Errorf("usage: dopler info <file.dop|setup>")
	}
	p, err := core.OpenPackage(args[0])
	if err != nil {
		return err
	}
	defer p.Close()
	m := p.Manifest
	fmt.Printf("%s %s (%s)\nTarget:  %s\nLicense: %s\nExec:    %s\nFiles:   %d\n",
		m.DisplayName(), m.Version, m.Name, m.PackageTarget, m.License, m.Exec, len(p.Files()))
	return nil
}
