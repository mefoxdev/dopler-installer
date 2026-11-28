// Dopler — installer builder.
// Copyright (C) 2026 Dopler contributors
// SPDX-License-Identifier: GPL-3.0-or-later WITH Dopler-packaged-program-exception
// See LICENSE and LICENSE-EXCEPTION.md.

//go:build darwin

package macos

// Native GUI for macOS: Cocoa (AppKit), driven from pure Go with purego and
// its Objective-C runtime bindings. There is no cgo and no C compiler or
// Xcode is needed to build — only the official Go toolchain. AppKit is part
// of macOS, so nothing has to be installed on the machine that runs the GUI.
//
// Threading: every AppKit call is made on the main thread. init() locks the
// main goroutine to the main OS thread; the UI runs there. Methods of core.UI
// are called from worker goroutines and marshal their work to the main thread
// with dispatch_async_f on the main queue, then wait for it to finish.

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"

	"github.com/mefoxdev/dopler-installer/internal/core"
)

func init() {
	// AppKit must run on the main thread. Go runs init on the main thread;
	// locking keeps the main goroutine there.
	runtime.LockOSThread()
	core.SetUIRunner(runCocoa)
}

// Geometry types, laid out like CGPoint / CGSize / CGRect (64-bit).
type nsPoint struct{ X, Y float64 }
type nsSize struct{ W, H float64 }
type nsRect struct {
	Origin nsPoint
	Size   nsSize
}

func rect(x, y, w, h float64) nsRect { return nsRect{nsPoint{x, y}, nsSize{w, h}} }

var (
	cocoaOnce sync.Once
	cocoaErr  error

	dispatchAsyncF func(queue, ctx, fn uintptr)
	mainQueue      uintptr
	drainCB        uintptr

	selMu    sync.Mutex
	selCache = map[string]objc.SEL{}

	// the single window of the process
	cur *macUI

	targetOnce  sync.Once
	targetErr   error
	targetClass objc.Class
)

// sel returns the (cached) selector for name.
func sel(name string) objc.SEL {
	selMu.Lock()
	defer selMu.Unlock()
	s, ok := selCache[name]
	if !ok {
		s = objc.RegisterName(name)
		selCache[name] = s
	}
	return s
}

// send sends a message and returns the object result.
func send(id objc.ID, name string, args ...any) objc.ID {
	return id.Send(sel(name), args...)
}

func cls(name string) objc.ID { return objc.ID(objc.GetClass(name)) }

func sendInt(id objc.ID, name string, args ...any) int {
	return objc.Send[int](id, sel(name), args...)
}

// sendStr sends a message that returns a C string (char *) and copies it.
func sendStr(id objc.ID, name string, args ...any) string {
	return objc.Send[string](id, sel(name), args...)
}

// nsstr makes an autoreleased NSString. Invalid UTF-8 and NULs are removed
// because the string travels as a C string.
func nsstr(s string) objc.ID {
	if !utf8.ValidString(s) {
		s = strings.ToValidUTF8(s, "?")
	}
	if strings.IndexByte(s, 0) >= 0 {
		s = strings.ReplaceAll(s, "\x00", "")
	}
	return send(cls("NSString"), "stringWithUTF8String:", s)
}

// goStr reads an NSString.
func goStr(ns objc.ID) string {
	if ns == 0 {
		return ""
	}
	return sendStr(ns, "UTF8String")
}

func loadCocoa() error {
	cocoaOnce.Do(func() {
		defer func() {
			if r := recover(); r != nil {
				cocoaErr = fmt.Errorf("incompatible Cocoa: %v", r)
			}
		}()
		if _, err := purego.Dlopen("/System/Library/Frameworks/AppKit.framework/AppKit", purego.RTLD_NOW|purego.RTLD_GLOBAL); err != nil {
			cocoaErr = fmt.Errorf("AppKit is required for the graphical interface but was not found: %w", err)
			return
		}
		lib, err := purego.Dlopen("/usr/lib/libSystem.B.dylib", purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if err != nil {
			cocoaErr = err
			return
		}
		purego.RegisterLibFunc(&dispatchAsyncF, lib, "dispatch_async_f")
		// _dispatch_main_q is a data symbol; its address is the main queue.
		if mainQueue, err = purego.Dlsym(lib, "_dispatch_main_q"); err != nil {
			cocoaErr = err
			return
		}
		if cls("NSApplication") == 0 || cls("NSWindow") == 0 {
			cocoaErr = fmt.Errorf("AppKit classes are not available")
			return
		}
		// Callbacks are never freed and their number is limited, so there is
		// exactly one for the dispatch queue, dispatching through a slice.
		drainCB = purego.NewCallback(func(_ uintptr) {
			pool := send(send(cls("NSAutoreleasePool"), "alloc"), "init")
			postMu.Lock()
			q := postQueue
			postQueue = nil
			postMu.Unlock()
			for _, f := range q {
				f()
			}
			send(pool, "drain")
		})
	})
	return cocoaErr
}

var (
	postMu    sync.Mutex
	postQueue []func()
)

// post schedules f on the main thread.
func post(f func()) {
	postMu.Lock()
	postQueue = append(postQueue, f)
	postMu.Unlock()
	dispatchAsyncF(mainQueue, 0, drainCB)
}

// registerTarget creates the Objective-C class that receives button clicks,
// menu commands and window delegate messages.
func registerTarget() error {
	targetOnce.Do(func() {
		click := func(self objc.ID, _ objc.SEL, sender objc.ID) {
			if u := cur; u != nil {
				if fn := u.clicks[sender]; fn != nil {
					fn()
				}
			}
		}
		quit := func(self objc.ID, _ objc.SEL, sender objc.ID) {
			if u := cur; u != nil && u.win != 0 {
				send(u.win, "performClose:", objc.ID(0)) // honours windowShouldClose:
			}
		}
		shouldClose := func(self objc.ID, _ objc.SEL, sender objc.ID) bool {
			if u := cur; u != nil {
				return !u.isBusy() // refuse to close mid-operation
			}
			return true
		}
		willClose := func(self objc.ID, _ objc.SEL, note objc.ID) {
			stopApp()
		}
		targetClass, targetErr = objc.RegisterClass("DoplerUITarget", objc.GetClass("NSObject"), nil, nil, []objc.MethodDef{
			{Cmd: sel("click:"), Fn: click},
			{Cmd: sel("quit:"), Fn: quit},
			{Cmd: sel("windowShouldClose:"), Fn: shouldClose},
			{Cmd: sel("windowWillClose:"), Fn: willClose},
		})
	})
	return targetErr
}

// stopApp ends [NSApp run]. stop: only takes effect once an event has been
// processed, so a dummy application-defined event is posted after it.
func stopApp() {
	app := send(cls("NSApplication"), "sharedApplication")
	send(app, "stop:", objc.ID(0))
	ev := send(cls("NSEvent"), "otherEventWithType:location:modifierFlags:timestamp:windowNumber:context:subtype:data1:data2:",
		uint(15), nsPoint{}, uint(0), float64(0), 0, objc.ID(0), 0, 0, 0)
	send(app, "postEvent:atStart:", ev, true)
}

type macField struct {
	kind   core.FieldKind
	widget objc.ID   // text field or check box
	extra  []objc.ID // browse button
}

type macUI struct {
	win, target, progress, status, logView objc.ID
	monoFont                               objc.ID
	fields                                 map[string]*macField
	actions                                map[string]objc.ID
	clicks                                 map[objc.ID]func()
	handler                                core.UIHandler
	spec                                   core.UISpec

	mu   sync.Mutex
	busy bool
	done chan struct{} // closed when the run loop ends
}

func (u *macUI) isBusy() bool {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.busy
}

// onUI runs f on the main thread and waits for it.
func (u *macUI) onUI(f func()) {
	ch := make(chan struct{})
	post(func() { f(); close(ch) })
	select {
	case <-ch:
	case <-u.done:
	}
}

func runCocoa(spec core.UISpec, h core.UIHandler) error {
	if err := loadCocoa(); err != nil {
		return err
	}
	if err := registerTarget(); err != nil {
		return err
	}
	u := &macUI{
		fields:  map[string]*macField{},
		actions: map[string]objc.ID{},
		clicks:  map[objc.ID]func(){},
		handler: h,
		spec:    spec,
		done:    make(chan struct{}),
	}
	cur = u

	pool := send(send(cls("NSAutoreleasePool"), "alloc"), "init")
	app := send(cls("NSApplication"), "sharedApplication")
	send(app, "setActivationPolicy:", 0) // NSApplicationActivationPolicyRegular
	u.target = send(send(targetClass2(), "alloc"), "init")
	u.buildMenu(app)
	u.build()
	send(u.win, "center")
	send(u.win, "makeKeyAndOrderFront:", objc.ID(0))
	send(app, "activateIgnoringOtherApps:", true)
	send(pool, "drain")

	send(app, "run")
	close(u.done)
	return nil
}

func targetClass2() objc.ID { return objc.ID(targetClass) }

func (u *macUI) buildMenu(app objc.ID) {
	newMenu := func(title string) objc.ID {
		return send(send(cls("NSMenu"), "alloc"), "initWithTitle:", nsstr(title))
	}
	newItem := func(title, action, key string) objc.ID {
		var a objc.SEL
		if action != "" {
			a = sel(action)
		}
		return send(send(cls("NSMenuItem"), "alloc"), "initWithTitle:action:keyEquivalent:", nsstr(title), a, nsstr(key))
	}
	bar := newMenu("")

	appItem := newItem("", "", "")
	send(bar, "addItem:", appItem)
	appMenu := newMenu("")
	q := newItem("Quit "+u.spec.Title, "quit:", "q") // Command is the default modifier
	send(q, "setTarget:", u.target)
	send(appMenu, "addItem:", q)
	send(appItem, "setSubmenu:", appMenu)

	editItem := newItem("Edit", "", "")
	send(bar, "addItem:", editItem)
	editMenu := newMenu("Edit")
	for _, e := range [][3]string{
		{"Cut", "cut:", "x"},
		{"Copy", "copy:", "c"},
		{"Paste", "paste:", "v"},
		{"Select All", "selectAll:", "a"},
	} {
		// no target: the action goes down the responder chain to the field editor
		send(editMenu, "addItem:", newItem(e[0], e[1], e[2]))
	}
	send(editItem, "setSubmenu:", editMenu)
	send(app, "setMainMenu:", bar)
}

// ---- layout ----

const (
	winW   = 560.0
	margin = 20.0
	innerW = winW - 2*margin
	gap    = 12.0
)

type placed struct {
	v          objc.ID
	x, top     float64
	w, h       float64
	scrollView bool
}

// estLines estimates how many lines text takes at about cpl characters per line.
func estLines(s string, cpl int) int {
	n := 0
	for _, p := range strings.Split(s, "\n") {
		l := utf8.RuneCountInString(p)
		n += max(1, (l+cpl-1)/cpl)
	}
	return n
}

func (u *macUI) newLabel(text string, wrap bool) objc.ID {
	l := send(send(cls("NSTextField"), "alloc"), "initWithFrame:", rect(0, 0, 100, 17))
	send(l, "setBezeled:", false)
	send(l, "setDrawsBackground:", false)
	send(l, "setEditable:", false)
	send(l, "setSelectable:", false)
	if wrap {
		send(l, "setLineBreakMode:", 0) // NSLineBreakByWordWrapping
		send(send(l, "cell"), "setWraps:", true)
	} else {
		send(l, "setLineBreakMode:", 4) // NSLineBreakByTruncatingTail
	}
	send(l, "setStringValue:", nsstr(text))
	return l
}

func (u *macUI) newButton(title string) objc.ID {
	b := send(send(cls("NSButton"), "alloc"), "initWithFrame:", rect(0, 0, 80, 24))
	send(b, "setButtonType:", 7) // NSButtonTypeMomentaryPushIn
	send(b, "setBezelStyle:", 1) // NSBezelStyleRounded
	send(b, "setTitle:", nsstr(title))
	send(b, "setTarget:", u.target)
	send(b, "setAction:", sel("click:"))
	return b
}

func (u *macUI) build() {
	s := u.spec
	var items []placed
	top := margin
	add := func(v objc.ID, x, t, w, h float64) {
		items = append(items, placed{v: v, x: x, top: t, w: w, h: h})
	}

	if s.Heading != "" {
		l := u.newLabel(s.Heading, true)
		send(l, "setFont:", send(cls("NSFont"), "boldSystemFontOfSize:", 20.0))
		h := float64(estLines(s.Heading, 42))*26 + 2
		add(l, margin, top, innerW, h)
		top += h + gap
	}
	if s.Text != "" {
		l := u.newLabel(s.Text, true)
		h := float64(estLines(s.Text, 72))*16 + 4
		add(l, margin, top, innerW, h)
		top += h + gap
	}

	if len(s.Fields) > 0 {
		labW := 60.0
		for _, f := range s.Fields {
			if f.Kind != core.FieldCheck {
				labW = math.Max(labW, math.Min(200, float64(utf8.RuneCountInString(f.Label))*7+6))
			}
		}
		inX := margin + labW + 10
		const rowH, rowGap, browseW = 24.0, 10.0, 90.0
		for _, f := range s.Fields {
			mf := &macField{kind: f.Kind}
			u.fields[f.ID] = mf
			if f.Kind == core.FieldCheck {
				c := send(send(cls("NSButton"), "alloc"), "initWithFrame:", rect(0, 0, 100, 18))
				send(c, "setButtonType:", 3) // NSButtonTypeSwitch
				send(c, "setTitle:", nsstr(f.Label))
				if f.Value == "true" {
					send(c, "setState:", 1)
				}
				mf.widget = c
				add(c, inX, top, margin+innerW-inX, rowH)
			} else {
				l := u.newLabel(f.Label, false)
				add(l, margin, top+3, labW, 17)
				tf := send(send(cls("NSTextField"), "alloc"), "initWithFrame:", rect(0, 0, 100, 22))
				send(tf, "setStringValue:", nsstr(f.Value))
				cell := send(tf, "cell")
				send(cell, "setUsesSingleLineMode:", true)
				send(cell, "setScrollable:", true)
				mf.widget = tf
				w := margin + innerW - inX
				if f.Kind == core.FieldFile || f.Kind == core.FieldDir {
					w -= browseW + 8
					b := u.newButton("Browse…")
					mf.extra = []objc.ID{b}
					add(b, margin+innerW-browseW, top-1, browseW, rowH+2)
					f := f
					u.clicks[b] = func() { u.browse(tf, f) }
				}
				add(tf, inX, top, w, 22)
			}
			top += rowH + rowGap
		}
		top += gap - rowGap
	}

	if s.Progress {
		p := send(send(cls("NSProgressIndicator"), "alloc"), "initWithFrame:", rect(0, 0, 100, 20))
		send(p, "setStyle:", 0) // NSProgressIndicatorStyleBar
		send(p, "setIndeterminate:", false)
		send(p, "setMinValue:", 0.0)
		send(p, "setMaxValue:", 1.0)
		send(p, "setDoubleValue:", 0.0)
		u.progress = p
		add(p, margin, top, innerW, 20)
		top += 20 + gap
	}

	u.status = u.newLabel("", true)
	add(u.status, margin, top, innerW, 34)
	top += 34 + gap

	if s.Log {
		const logH = 160.0
		sv := send(send(cls("NSScrollView"), "alloc"), "initWithFrame:", rect(0, 0, 100, 100))
		send(sv, "setHasVerticalScroller:", true)
		send(sv, "setBorderType:", 2) // NSBezelBorder
		tv := send(send(cls("NSTextView"), "alloc"), "initWithFrame:", rect(0, 0, innerW-4, logH))
		u.monoFont = send(cls("NSFont"), "userFixedPitchFontOfSize:", 11.0)
		send(tv, "setEditable:", false)
		send(tv, "setSelectable:", true)
		send(tv, "setRichText:", false)
		send(tv, "setFont:", u.monoFont)
		send(tv, "setMinSize:", nsSize{0, logH})
		send(tv, "setMaxSize:", nsSize{1e7, 1e7})
		send(tv, "setVerticallyResizable:", true)
		send(tv, "setHorizontallyResizable:", false)
		send(tv, "setAutoresizingMask:", uint(2)) // NSViewWidthSizable
		tc := send(tv, "textContainer")
		send(tc, "setContainerSize:", nsSize{innerW - 4, 1e7})
		send(tc, "setWidthTracksTextView:", true)
		send(sv, "setDocumentView:", tv)
		u.logView = tv
		items = append(items, placed{v: sv, x: margin, top: top, w: innerW, h: logH})
		top += logH + gap
	}

	// right-aligned button row
	const btnH = 32.0
	x := margin + innerW
	var defBtn objc.ID
	for i := len(s.Actions) - 1; i >= 0; i-- {
		a := s.Actions[i]
		b := u.newButton(a.Label)
		u.actions[a.ID] = b
		id := a.ID
		u.clicks[b] = func() { u.press(id) }
		w := math.Max(80, float64(utf8.RuneCountInString(a.Label))*8+28)
		x -= w
		add(b, x, top, w, btnH)
		x -= 10
		if a.Default {
			defBtn = b
		}
	}
	top += btnH + margin
	H := top

	u.win = send(send(cls("NSWindow"), "alloc"), "initWithContentRect:styleMask:backing:defer:",
		rect(0, 0, winW, H), uint(1|2|4), uint(2), false) // titled|closable|miniaturizable, buffered
	send(u.win, "setReleasedWhenClosed:", false)
	send(u.win, "setTitle:", nsstr(s.Title))
	send(u.win, "setDelegate:", u.target)
	content := send(u.win, "contentView")
	for _, it := range items {
		// AppKit's origin is bottom-left; layout above is measured from the top.
		send(it.v, "setFrame:", rect(it.x, H-it.top-it.h, it.w, it.h))
		send(content, "addSubview:", it.v)
	}
	if defBtn != 0 {
		send(defBtn, "setKeyEquivalent:", nsstr("\r"))
	}
	for _, f := range s.Fields {
		if mf := u.fields[f.ID]; mf != nil && mf.kind != core.FieldCheck {
			send(u.win, "makeFirstResponder:", mf.widget)
			break
		}
	}
}

func (u *macUI) browse(field objc.ID, f core.Field) {
	p := send(cls("NSOpenPanel"), "openPanel")
	dir := f.Kind == core.FieldDir
	send(p, "setCanChooseFiles:", !dir)
	send(p, "setCanChooseDirectories:", dir)
	send(p, "setAllowsMultipleSelection:", false)
	send(p, "setCanCreateDirectories:", dir)
	send(p, "setMessage:", nsstr(f.Label))
	send(p, "setPrompt:", nsstr("Select"))
	if cur := u.fieldText(field); cur != "" {
		start := cur
		if !dir {
			start = filepath.Dir(cur)
		}
		if st, err := os.Stat(start); err == nil && st.IsDir() {
			send(p, "setDirectoryURL:", send(cls("NSURL"), "fileURLWithPath:", nsstr(start)))
		}
	}
	if sendInt(p, "runModal") == 1 { // NSModalResponseOK
		if url := send(p, "URL"); url != 0 {
			send(field, "setStringValue:", send(url, "path"))
		}
	}
}

// fieldText reads a text field, including text still being edited.
func (u *macUI) fieldText(tf objc.ID) string {
	if ed := send(tf, "currentEditor"); ed != 0 {
		return goStr(send(ed, "string"))
	}
	return goStr(send(tf, "stringValue"))
}

func (u *macUI) press(id string) {
	u.mu.Lock()
	if u.busy {
		u.mu.Unlock()
		return
	}
	u.busy = true
	u.mu.Unlock()
	go func() {
		defer func() {
			u.mu.Lock()
			u.busy = false
			u.mu.Unlock()
		}()
		u.handler(u, id)
	}()
}

// ---- core.UI ----

func (u *macUI) Value(id string) (v string) {
	u.onUI(func() {
		f := u.fields[id]
		if f == nil {
			return
		}
		if f.kind == core.FieldCheck {
			v = fmt.Sprint(sendInt(f.widget, "state") == 1)
		} else {
			v = u.fieldText(f.widget)
		}
	})
	return
}

func (u *macUI) SetValue(id, v string) {
	u.onUI(func() {
		f := u.fields[id]
		if f == nil {
			return
		}
		if f.kind == core.FieldCheck {
			st := 0
			if v == "true" {
				st = 1
			}
			send(f.widget, "setState:", st)
		} else {
			send(f.widget, "setStringValue:", nsstr(v))
		}
	})
}

func (u *macUI) SetEnabled(id string, on bool) {
	u.onUI(func() {
		if b, ok := u.actions[id]; ok {
			send(b, "setEnabled:", on)
		}
		if f := u.fields[id]; f != nil {
			send(f.widget, "setEnabled:", on)
			for _, w := range f.extra {
				send(w, "setEnabled:", on)
			}
		}
	})
}

func (u *macUI) SetProgress(frac float64) {
	if u.progress == 0 {
		return
	}
	if frac < 0 || math.IsNaN(frac) {
		frac = 0
	} else if frac > 1 {
		frac = 1
	}
	u.onUI(func() { send(u.progress, "setDoubleValue:", frac) })
}

func (u *macUI) SetStatus(text string) {
	u.onUI(func() { send(u.status, "setStringValue:", nsstr(text)) })
}

func (u *macUI) Log(line string) {
	if u.logView == 0 {
		return
	}
	u.onUI(func() {
		ms := send(send(u.logView, "textStorage"), "mutableString")
		send(ms, "appendString:", nsstr(line+"\n"))
		send(u.logView, "setFont:", u.monoFont) // appended text takes the default font otherwise
		send(u.logView, "scrollToEndOfDocument:", objc.ID(0))
	})
}

func (u *macUI) Message(isError bool, text string) {
	u.onUI(func() {
		a := send(send(cls("NSAlert"), "alloc"), "init")
		title := u.spec.Title
		style := 1 // NSAlertStyleInformational
		if isError {
			title += " — error"
			style = 2 // NSAlertStyleCritical
		}
		send(a, "setAlertStyle:", uint(style))
		send(a, "setMessageText:", nsstr(title))
		send(a, "setInformativeText:", nsstr(text))
		send(a, "addButtonWithTitle:", nsstr("OK"))
		send(a, "runModal")
		send(a, "release")
	})
}

func (u *macUI) Close() {
	// close does not ask the delegate, so it works even while a handler runs.
	post(func() { send(u.win, "close") })
}
