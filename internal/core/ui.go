// Dopler — installer builder.
// Copyright (C) 2026 Dopler contributors
// SPDX-License-Identifier: GPL-3.0-or-later WITH Dopler-packaged-program-exception
// See LICENSE and LICENSE-EXCEPTION.md.

package core

import (
	"errors"
	"sync"
)

// FieldKind is the kind of a form field.
type FieldKind int

const (
	FieldText  FieldKind = iota // single-line text
	FieldFile                   // text + "Browse…" file chooser
	FieldDir                    // text + "Browse…" folder chooser
	FieldCheck                  // check box; value "true" / "false"
)

// Field is one input of a form.
type Field struct {
	ID    string
	Label string
	Kind  FieldKind
	Value string
}

// Action is a button. Pressing it calls the Handler with its ID.
type Action struct {
	ID      string
	Label   string
	Default bool // activated by Enter
}

// UISpec describes a one-window form application. Both Dopler GUIs
// (installer and packer) are expressed with it, and every OS implements it
// with its native toolkit: Win32 on Windows, GTK on Linux, Cocoa on macOS.
type UISpec struct {
	Title    string
	Heading  string
	Text     string
	Fields   []Field
	Actions  []Action
	Progress bool // show a progress bar
	Log      bool // show a read-only log area
}

// UI is handed to the Handler. All methods are safe to call from any
// goroutine; the backend marshals them onto the UI thread.
type UI interface {
	Value(id string) string
	SetValue(id, v string)
	SetEnabled(id string, on bool) // field or action
	SetProgress(frac float64)      // 0..1
	SetStatus(text string)
	Log(line string)
	Message(isError bool, text string)
	Close()
}

// UIHandler runs in a worker goroutine, never on the UI thread, so it may
// block (the window stays responsive). It is called once per button press.
type UIHandler func(ui UI, actionID string)

// UIRunner shows a window and blocks until it is closed.
type UIRunner func(spec UISpec, h UIHandler) error

var (
	uiMu     sync.Mutex
	uiRunner UIRunner
)

// SetUIRunner is called by the OS package of the host from init().
func SetUIRunner(r UIRunner) {
	uiMu.Lock()
	uiRunner = r
	uiMu.Unlock()
}

// RunUI shows the native window of the host OS.
func RunUI(spec UISpec, h UIHandler) error {
	uiMu.Lock()
	r := uiRunner
	uiMu.Unlock()
	if r == nil {
		return errors.New("no native GUI is available for this OS")
	}
	return r(spec, h)
}
