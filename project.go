// Dopler — installer builder.
// Copyright (C) 2026 Dopler contributors
// SPDX-License-Identifier: GPL-3.0-or-later WITH Dopler-packaged-program-exception
// See LICENSE and LICENSE-EXCEPTION.md.

package dopler

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"sort"
	"strings"

	"github.com/mefoxdev/dopler-installer/internal/core"
)

// installerPkg is the main package built as the installer executable.
const installerPkg = "github.com/mefoxdev/dopler-installer/cmd/installer"

// BuildContext is passed to build hooks.
type BuildContext struct {
	Project *Project
	Target  string // "os/arch"
	GOOS    string
	GOARCH  string
	Dir     string // directory whose contents will be packaged
	Exec    string // main executable, relative to Dir
}

// GoBuild compiles the Go package pkg (relative to the project's BaseDir)
// for this target into ctx.Dir as name (".exe" is added on Windows). Extra
// ldflags are appended to Project.Ldflags; use it from hooks to build
// several programs into one package, or to vary flags per OS.
func (c *BuildContext) GoBuild(pkg, name, ldflags string, goFlags ...string) error {
	p := c.Project
	if err := os.MkdirAll(c.Dir, 0o755); err != nil {
		return err
	}
	if c.GOOS == "windows" && !strings.HasSuffix(name, ".exe") {
		name += ".exe"
	}
	ld := strings.TrimSpace(p.Ldflags + " " + ldflags)
	args := []string{"build", "-trimpath"}
	if ld != "" {
		args = append(args, "-ldflags", ld)
	}
	args = append(args, p.GoFlags...)
	args = append(args, goFlags...)
	args = append(args, "-o", filepath.Join(c.Dir, name), pkg)
	return runGo(p.BaseDir, c.GOOS, c.GOARCH, p.Env, args)
}

// HookFunc runs after a target was compiled and before it is packaged. Use
// it to add files (assets, licenses, config) to ctx.Dir.
type HookFunc func(ctx *BuildContext) error

// Project is a build: a manifest plus how to produce the files to package.
type Project struct {
	// Manifest describes the program. Targets may be empty (then the
	// requested targets, or the host, are used) and individual Target
	// values may be empty when GoPackage is set.
	Manifest *Manifest

	// BaseDir resolves relative paths; default ".".
	BaseDir string
	// OutDir receives the artifacts; default "out".
	OutDir string
	// BuildDir holds per-target staging dirs and stubs; default ".dopler".
	BuildDir string

	// GoPackage, when set (e.g. "./cmd/myapp"), is compiled with the Go
	// toolchain for every target. When empty, Manifest must name existing
	// directories.
	GoPackage string
	// With GoPackage empty, hooks (OnBuild) produce the files, e.g. with
	// BuildContext.GoBuild; set Manifest.Exec to the main executable then.

	// Ldflags and GoFlags are passed to "go build".
	Ldflags string
	GoFlags []string
	// Env is added to the environment of "go build". CGO_ENABLED defaults
	// to 0 so cross-compilation needs no C compiler.
	Env []string

	hooks map[string][]HookFunc
}

// NewProject returns a project for a program called name.
func NewProject(name, version string) *Project {
	return &Project{Manifest: &Manifest{Name: name, Title: name, Version: version}}
}

// OnBuild registers a hook for targets of goos ("linux", "windows",
// "darwin"); an empty goos runs it for every target. Hooks run in the
// order of registration.
func (p *Project) OnBuild(goos string, f HookFunc) {
	if p.hooks == nil {
		p.hooks = map[string][]HookFunc{}
	}
	p.hooks[goos] = append(p.hooks[goos], f)
}

// RunOptions selects what Project.Run does.
type RunOptions struct {
	Targets   []string // "os/arch"; empty = all targets of the manifest (or the host)
	Formats   []string // empty = ["dop"]; see FormatNames
	Installer bool     // also build self-extracting installers
	SkipBuild bool     // do not run "go build" (use what is in the staging dirs)
}

func (p *Project) defaults() {
	if p.BaseDir == "" {
		p.BaseDir = "."
	}
	if p.OutDir == "" {
		p.OutDir = "out"
	}
	if p.BuildDir == "" {
		p.BuildDir = ".dopler"
	}
}

func (p *Project) abs(s string) string {
	if filepath.IsAbs(s) {
		return s
	}
	return filepath.Join(p.BaseDir, s)
}

// Run builds every selected target and returns the artifacts written.
func (p *Project) Run(o RunOptions) ([]string, error) {
	if p.Manifest == nil {
		return nil, errors.New("dopler: Project.Manifest is nil")
	}
	p.defaults()
	m := p.Manifest
	if m.Targets == nil {
		m.Targets = map[string]Target{}
	}
	targets := o.Targets
	if len(m.Targets) == 0 {
		if p.GoPackage == "" {
			return nil, errors.New("dopler: no targets in the manifest")
		}
		if len(targets) == 0 {
			targets = []string{runtime.GOOS + "/" + runtime.GOARCH}
		}
		for _, t := range targets {
			m.Targets[t] = Target{}
		}
	} else if len(targets) == 0 {
		targets = m.TargetNames()
	}
	for _, t := range targets {
		if _, ok := m.Targets[t]; !ok {
			return nil, fmt.Errorf("dopler: target %q is not in the manifest (have %v)", t, m.TargetNames())
		}
	}
	sort.Strings(targets)

	formats := o.Formats
	if len(formats) == 0 {
		formats = []string{"dop"}
	}
	var fmts []core.Format
	for _, n := range formats {
		f, err := core.FormatByName(strings.TrimSpace(n))
		if err != nil {
			return nil, err
		}
		fmts = append(fmts, f)
	}

	// Fill in defaults, compile, run hooks.
	ctxs := map[string]*BuildContext{}
	for _, t := range targets {
		goos, goarch, ok := core.SplitTarget(t)
		if !ok {
			return nil, fmt.Errorf("dopler: bad target %q (want os/arch)", t)
		}
		tg := m.Targets[t]
		autoDir := tg.Dir == "" && m.Dir == ""
		if tg.Dir == "" {
			tg.Dir = m.Dir
		}
		if tg.Dir == "" {
			tg.Dir = filepath.Join(p.BuildDir, goos+"-"+goarch)
		}
		if tg.Exec == "" {
			e := m.Exec
			if e == "" && p.GoPackage != "" {
				e = path.Base(filepath.ToSlash(p.GoPackage))
			}
			if goos == "windows" && e != "" && !strings.HasSuffix(e, ".exe") {
				e += ".exe"
			}
			tg.Exec = e
		}
		m.Targets[t] = tg
		dir := p.abs(tg.Dir)
		ctx := &BuildContext{Project: p, Target: t, GOOS: goos, GOARCH: goarch, Dir: dir, Exec: tg.Exec}
		ctxs[t] = ctx
		if !o.SkipBuild {
			if autoDir { // staging dir owned by Dopler: start clean
				if err := os.RemoveAll(dir); err != nil {
					return nil, err
				}
			}
			if p.GoPackage != "" {
				if err := p.goBuild(ctx); err != nil {
					return nil, err
				}
			}
		}
		for _, key := range []string{"", goos} {
			for _, h := range p.hooks[key] {
				if err := h(ctx); err != nil {
					return nil, fmt.Errorf("dopler: hook for %s: %w", t, err)
				}
			}
		}
	}
	m.Dir, m.Exec = "", "" // per-target values are authoritative now
	// Validate the selected targets only; others may be unconfigured.
	vm := *m
	vm.Targets = map[string]Target{}
	for _, t := range targets {
		vm.Targets[t] = m.Targets[t]
	}
	if err := vm.Validate(); err != nil {
		return nil, fmt.Errorf("dopler: %w", err)
	}

	// Package.
	out := p.abs(p.OutDir)
	var written []string
	for _, t := range targets {
		for _, f := range fmts {
			goos, goarch, _ := core.SplitTarget(t)
			if !f.Supports(goos, goarch) {
				if len(targets) == 1 {
					return written, fmt.Errorf("dopler: format %s does not support %s", f.Name(), t)
				}
				continue
			}
			a, err := core.BuildFormat(m, p.BaseDir, t, out, f)
			if err != nil {
				return written, fmt.Errorf("dopler: %s (%s): %w", t, f.Name(), err)
			}
			written = append(written, a)
		}
		if o.Installer {
			a, err := p.installer(t, out)
			if err != nil {
				return written, err
			}
			written = append(written, a)
		}
	}
	return written, nil
}

func (p *Project) goBuild(ctx *BuildContext) error {
	return ctx.GoBuild(p.GoPackage, ctx.Exec, "")
}

func runGo(dir, goos, goarch string, env []string, args []string) error {
	cmd := exec.Command("go", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOOS="+goos, "GOARCH="+goarch)
	cmd.Env = append(cmd.Env, env...)
	cmd.Stdout, cmd.Stderr = os.Stderr, os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("dopler: go %s (GOOS=%s GOARCH=%s): %w", strings.Join(args, " "), goos, goarch, err)
	}
	return nil
}

// installer builds the self-extracting setup program for target.
func (p *Project) installer(target, out string) (string, error) {
	m := p.Manifest
	pkg := filepath.Join(out, core.PackageName(m, target))
	if _, err := os.Stat(pkg); err != nil {
		if err := core.Pack(m, p.BaseDir, target, pkg); err != nil {
			return "", err
		}
	}
	stub, err := core.FindStub(target, os.Getenv("DOPLER_STUBS"), p.abs(filepath.Join(p.BuildDir, "stubs")))
	if err != nil {
		// Build the installer executable from this very module.
		goos, goarch, _ := core.SplitTarget(target)
		stub = filepath.Join(p.abs(p.BuildDir), "stubs", core.StubName(target))
		if err := os.MkdirAll(filepath.Dir(stub), 0o755); err != nil {
			return "", err
		}
		ld := "-s -w"
		if goos == "windows" {
			ld += " -H=windowsgui"
		}
		if err := runGo(p.BaseDir, goos, goarch, p.Env, []string{"build", "-trimpath", "-ldflags", ld, "-o", stub, installerPkg}); err != nil {
			return "", err
		}
	}
	name := strings.TrimSuffix(core.PackageName(m, target), ".dop") + "-setup"
	if goos, _, _ := core.SplitTarget(target); goos == "windows" {
		name += ".exe"
	}
	dst := filepath.Join(out, name)
	return dst, core.MakeInstaller(stub, pkg, dst)
}

// Main is a ready-made command line for a build script: it parses flags,
// runs the project and prints the artifacts. It exits the process on error.
//
//	-t os/arch,...   targets (default: all in the manifest, or the host)
//	-format a,b      output formats (default dop)
//	-o dir           output directory
//	-installer       also build self-extracting installers
//	-no-build        do not compile, reuse the staging dirs
func Main(p *Project) {
	fs := flag.NewFlagSet(os.Args[0], flag.ExitOnError)
	t := fs.String("t", "", "targets, comma separated (os/arch)")
	formats := fs.String("format", "dop", "output formats, comma separated: "+strings.Join(core.FormatNames(), ", "))
	outDir := fs.String("o", "", "output directory (default out)")
	inst := fs.Bool("installer", false, "also build self-extracting installers")
	noBuild := fs.Bool("no-build", false, "do not compile, reuse staging dirs")
	fs.Parse(os.Args[1:])
	if *outDir != "" {
		p.OutDir = *outDir
	}
	var o RunOptions
	o.Installer, o.SkipBuild = *inst, *noBuild
	for _, s := range strings.Split(*t, ",") {
		if s = strings.TrimSpace(s); s != "" {
			o.Targets = append(o.Targets, s)
		}
	}
	for _, s := range strings.Split(*formats, ",") {
		if s = strings.TrimSpace(s); s != "" {
			o.Formats = append(o.Formats, s)
		}
	}
	paths, err := p.Run(o)
	for _, a := range paths {
		fmt.Println("wrote", a)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
