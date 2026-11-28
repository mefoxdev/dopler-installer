// Dopler — installer builder.
// Copyright (C) 2026 Dopler contributors
// SPDX-License-Identifier: GPL-3.0-or-later WITH Dopler-packaged-program-exception
// See LICENSE and LICENSE-EXCEPTION.md.

//go:build windows

package windows

import (
	"strings"

	"golang.org/x/sys/windows/registry"

	"github.com/mefoxdev/dopler-installer/internal/core"
)

const uninstallKey = `Software\Microsoft\Windows\CurrentVersion\Uninstall\`
const regPrefix = "HKCU:"

func integrate(in core.Integration) ([]string, error) {
	m := in.Manifest
	name := "Dopler_" + m.Name
	k, _, err := registry.CreateKey(registry.CURRENT_USER, uninstallKey+name, registry.SET_VALUE)
	if err != nil {
		return nil, err
	}
	defer k.Close()
	var args []string
	for _, a := range in.UninstallCmd {
		args = append(args, quoteArg(a))
	}
	set := func(n, v string) { k.SetStringValue(n, v) }
	set("DisplayName", m.DisplayName())
	set("DisplayVersion", m.Version)
	set("Publisher", m.Publisher)
	set("InstallLocation", in.Dir)
	set("DisplayIcon", in.ExecPath)
	set("UninstallString", strings.Join(args, " "))
	k.SetDWordValue("NoModify", 1)
	k.SetDWordValue("NoRepair", 1)
	return []string{regPrefix + uninstallKey + name}, nil
}

func unintegrate(arts []string) error {
	for _, a := range arts {
		path, ok := strings.CutPrefix(a, regPrefix)
		if !ok || !strings.HasPrefix(path, uninstallKey+"Dopler_") {
			continue
		}
		if err := registry.DeleteKey(registry.CURRENT_USER, path); err != nil && err != registry.ErrNotExist {
			return err
		}
	}
	return nil
}
