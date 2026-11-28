// Dopler — installer builder.
// Copyright (C) 2026 Dopler contributors
// SPDX-License-Identifier: GPL-3.0-or-later WITH Dopler-packaged-program-exception
// See LICENSE and LICENSE-EXCEPTION.md.

//go:build linux

package linux

// Native GUI for Linux: GTK 3, loaded at run time with purego. There is no
// cgo and no C compiler or GTK headers are needed to build — only the
// official Go toolchain. GTK 3 itself must be installed on the machine that
// runs the GUI (it is on practically every desktop distribution).

import (
	"errors"
	"fmt"
	"runtime"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"

	"github.com/mefoxdev/dopler-installer/internal/core"
)

func init() {
	// GTK must run on the thread that initialised it.
	runtime.LockOSThread()
	core.SetUIRunner(runGTK)
}

var (
	gtkInitCheck                                                       func(argc, argv uintptr) bool
	gtkMain, gtkMainQuit                                               func()
	gtkWindowNew                                                       func(typ int32) uintptr
	gtkWindowSetTitle                                                  func(w uintptr, t string)
	gtkWindowSetDefaultSize                                            func(w uintptr, width, height int32)
	gtkWindowSetPosition                                               func(w uintptr, pos int32)
	gtkWindowSetTransientFor                                           func(w, parent uintptr)
	gtkWindowSetModal                                                  func(w uintptr, m bool)
	gtkWidgetShowAll, gtkWidgetDestroy, gtkWidgetGrabDefault           func(w uintptr)
	gtkWidgetSetSensitive                                              func(w uintptr, s bool)
	gtkWidgetSetCanDefault, gtkWidgetSetHexpand, gtkWidgetSetVexpand   func(w uintptr, b bool)
	gtkWidgetSetHalign, gtkWidgetSetMarginTop, gtkWidgetSetMarginStart func(w uintptr, v int32)
	gtkWidgetHide                                                      func(w uintptr)
	gtkContainerAdd                                                    func(c, w uintptr)
	gtkContainerSetBorderWidth                                         func(c uintptr, n uint32)
	gtkBoxNew                                                          func(orient, spacing int32) uintptr
	gtkBoxPackStart                                                    func(box, child uintptr, expand, fill bool, pad uint32)
	gtkLabelNew                                                        func(s string) uintptr
	gtkLabelSetMarkup, gtkLabelSetText                                 func(l uintptr, s string)
	gtkLabelSetLineWrap, gtkLabelSetSelectable                         func(l uintptr, b bool)
	gtkGridNew                                                         func() uintptr
	gtkGridAttach                                                      func(g, child uintptr, l, t, w, h int32)
	gtkGridSetRowSpacing, gtkGridSetColumnSpacing                      func(g uintptr, n uint32)
	gtkEntryNew                                                        func() uintptr
	gtkEntryGetText                                                    func(e uintptr) string
	gtkEntrySetText                                                    func(e uintptr, s string)
	gtkEntrySetActivatesDefault                                        func(e uintptr, b bool)
	gtkButtonNewWithLabel                                              func(s string) uintptr
	gtkCheckButtonNewWithLabel                                         func(s string) uintptr
	gtkToggleButtonGetActive                                           func(b uintptr) bool
	gtkToggleButtonSetActive                                           func(b uintptr, v bool)
	gtkProgressBarNew                                                  func() uintptr
	gtkProgressBarSetFraction                                          func(p uintptr, f float64)
	gtkProgressBarSetShowText                                          func(p uintptr, b bool)
	gtkScrolledWindowNew                                               func(a, b uintptr) uintptr
	gtkScrolledWindowSetMinContentHeight                               func(s uintptr, h int32)
	gtkTextViewNew                                                     func() uintptr
	gtkTextViewSetEditable, gtkTextViewSetMonospace                    func(v uintptr, b bool)
	gtkTextViewGetBuffer                                               func(v uintptr) uintptr
	gtkTextViewScrollMarkOnscreen                                      func(v, mark uintptr)
	gtkTextBufferInsertAtCursor                                        func(b uintptr, s string, n int32)
	gtkTextBufferGetInsert                                             func(b uintptr) uintptr
	gtkFileChooserNativeNew                                            func(title string, parent uintptr, action int32, accept, cancel string) uintptr
	gtkNativeDialogRun                                                 func(d uintptr) int32
	gtkFileChooserGetFilename                                          func(c uintptr) uintptr
	gtkFileChooserSetFilename                                          func(c uintptr, s string) bool
	gtkFileChooserSetCurrentFolder                                     func(c uintptr, s string) bool
	gtkDialogNew                                                       func() uintptr
	gtkDialogAddButton                                                 func(d uintptr, text string, id int32) uintptr
	gtkDialogRun                                                       func(d uintptr) int32
	gtkDialogGetContentArea                                            func(d uintptr) uintptr
	gSignalConnectData                                                 func(inst uintptr, sig string, cb, data, destroy uintptr, flags int32) uint64
	gIdleAdd                                                           func(cb, data uintptr) uint32
	gObjectUnref                                                       func(o uintptr)
	gFree                                                              func(p uintptr)
)

var gtkLoaded error
var gtkOnce sync.Once

func loadGTK() error {
	gtkOnce.Do(func() {
		open := func(names ...string) (uintptr, error) {
			var last error
			for _, n := range names {
				h, err := purego.Dlopen(n, purego.RTLD_NOW|purego.RTLD_GLOBAL)
				if err == nil {
					return h, nil
				}
				last = err
			}
			return 0, last
		}
		gtk, err := open("libgtk-3.so.0")
		if err != nil {
			gtkLoaded = fmt.Errorf("GTK 3 is required for the graphical interface but was not found: %w", err)
			return
		}
		glib, err := open("libglib-2.0.so.0")
		if err != nil {
			gtkLoaded = err
			return
		}
		gobj, err := open("libgobject-2.0.so.0")
		if err != nil {
			gtkLoaded = err
			return
		}
		defer func() {
			if r := recover(); r != nil {
				gtkLoaded = fmt.Errorf("incompatible GTK: %v", r)
			}
		}()
		reg := func(fn any, lib uintptr, name string) { purego.RegisterLibFunc(fn, lib, name) }
		reg(&gtkInitCheck, gtk, "gtk_init_check")
		reg(&gtkMain, gtk, "gtk_main")
		reg(&gtkMainQuit, gtk, "gtk_main_quit")
		reg(&gtkWindowNew, gtk, "gtk_window_new")
		reg(&gtkWindowSetTitle, gtk, "gtk_window_set_title")
		reg(&gtkWindowSetDefaultSize, gtk, "gtk_window_set_default_size")
		reg(&gtkWindowSetPosition, gtk, "gtk_window_set_position")
		reg(&gtkWindowSetTransientFor, gtk, "gtk_window_set_transient_for")
		reg(&gtkWindowSetModal, gtk, "gtk_window_set_modal")
		reg(&gtkWidgetShowAll, gtk, "gtk_widget_show_all")
		reg(&gtkWidgetHide, gtk, "gtk_widget_hide")
		reg(&gtkWidgetDestroy, gtk, "gtk_widget_destroy")
		reg(&gtkWidgetGrabDefault, gtk, "gtk_widget_grab_default")
		reg(&gtkWidgetSetSensitive, gtk, "gtk_widget_set_sensitive")
		reg(&gtkWidgetSetCanDefault, gtk, "gtk_widget_set_can_default")
		reg(&gtkWidgetSetHexpand, gtk, "gtk_widget_set_hexpand")
		reg(&gtkWidgetSetVexpand, gtk, "gtk_widget_set_vexpand")
		reg(&gtkWidgetSetHalign, gtk, "gtk_widget_set_halign")
		reg(&gtkWidgetSetMarginTop, gtk, "gtk_widget_set_margin_top")
		reg(&gtkWidgetSetMarginStart, gtk, "gtk_widget_set_margin_start")
		reg(&gtkContainerAdd, gtk, "gtk_container_add")
		reg(&gtkContainerSetBorderWidth, gtk, "gtk_container_set_border_width")
		reg(&gtkBoxNew, gtk, "gtk_box_new")
		reg(&gtkBoxPackStart, gtk, "gtk_box_pack_start")
		reg(&gtkLabelNew, gtk, "gtk_label_new")
		reg(&gtkLabelSetMarkup, gtk, "gtk_label_set_markup")
		reg(&gtkLabelSetText, gtk, "gtk_label_set_text")
		reg(&gtkLabelSetLineWrap, gtk, "gtk_label_set_line_wrap")
		reg(&gtkLabelSetSelectable, gtk, "gtk_label_set_selectable")
		reg(&gtkGridNew, gtk, "gtk_grid_new")
		reg(&gtkGridAttach, gtk, "gtk_grid_attach")
		reg(&gtkGridSetRowSpacing, gtk, "gtk_grid_set_row_spacing")
		reg(&gtkGridSetColumnSpacing, gtk, "gtk_grid_set_column_spacing")
		reg(&gtkEntryNew, gtk, "gtk_entry_new")
		reg(&gtkEntryGetText, gtk, "gtk_entry_get_text")
		reg(&gtkEntrySetText, gtk, "gtk_entry_set_text")
		reg(&gtkEntrySetActivatesDefault, gtk, "gtk_entry_set_activates_default")
		reg(&gtkButtonNewWithLabel, gtk, "gtk_button_new_with_label")
		reg(&gtkCheckButtonNewWithLabel, gtk, "gtk_check_button_new_with_label")
		reg(&gtkToggleButtonGetActive, gtk, "gtk_toggle_button_get_active")
		reg(&gtkToggleButtonSetActive, gtk, "gtk_toggle_button_set_active")
		reg(&gtkProgressBarNew, gtk, "gtk_progress_bar_new")
		reg(&gtkProgressBarSetFraction, gtk, "gtk_progress_bar_set_fraction")
		reg(&gtkProgressBarSetShowText, gtk, "gtk_progress_bar_set_show_text")
		reg(&gtkScrolledWindowNew, gtk, "gtk_scrolled_window_new")
		reg(&gtkScrolledWindowSetMinContentHeight, gtk, "gtk_scrolled_window_set_min_content_height")
		reg(&gtkTextViewNew, gtk, "gtk_text_view_new")
		reg(&gtkTextViewSetEditable, gtk, "gtk_text_view_set_editable")
		reg(&gtkTextViewSetMonospace, gtk, "gtk_text_view_set_monospace")
		reg(&gtkTextViewGetBuffer, gtk, "gtk_text_view_get_buffer")
		reg(&gtkTextViewScrollMarkOnscreen, gtk, "gtk_text_view_scroll_mark_onscreen")
		reg(&gtkTextBufferInsertAtCursor, gtk, "gtk_text_buffer_insert_at_cursor")
		reg(&gtkTextBufferGetInsert, gtk, "gtk_text_buffer_get_insert")
		reg(&gtkFileChooserNativeNew, gtk, "gtk_file_chooser_native_new")
		reg(&gtkNativeDialogRun, gtk, "gtk_native_dialog_run")
		reg(&gtkFileChooserGetFilename, gtk, "gtk_file_chooser_get_filename")
		reg(&gtkFileChooserSetFilename, gtk, "gtk_file_chooser_set_filename")
		reg(&gtkFileChooserSetCurrentFolder, gtk, "gtk_file_chooser_set_current_folder")
		reg(&gtkDialogNew, gtk, "gtk_dialog_new")
		reg(&gtkDialogAddButton, gtk, "gtk_dialog_add_button")
		reg(&gtkDialogRun, gtk, "gtk_dialog_run")
		reg(&gtkDialogGetContentArea, gtk, "gtk_dialog_get_content_area")
		reg(&gSignalConnectData, gobj, "g_signal_connect_data")
		reg(&gObjectUnref, gobj, "g_object_unref")
		reg(&gIdleAdd, glib, "g_idle_add")
		reg(&gFree, glib, "g_free")
	})
	return gtkLoaded
}

// goString copies a NUL-terminated C string.
func goString(p uintptr) string {
	if p == 0 {
		return ""
	}
	base := *(*unsafe.Pointer)(unsafe.Pointer(&p))
	n := 0
	for *(*byte)(unsafe.Add(base, n)) != 0 {
		n++
	}
	return string(unsafe.Slice((*byte)(base), n))
}

// callbacks must live forever: purego allows a limited number of them, so
// they are created once and dispatch through maps.
var (
	cbMu       sync.Mutex
	clickFns   = map[uintptr]func(){}
	clickCB    uintptr
	deleteCB   uintptr
	deleteFn   func() bool
	destroyCB  uintptr
	idleCB     uintptr
	idleMu     sync.Mutex
	idleQueue  []func()
	cbInitOnce sync.Once
)

func initCallbacks() {
	cbInitOnce.Do(func() {
		clickCB = purego.NewCallback(func(w, _ uintptr) uintptr {
			cbMu.Lock()
			fn := clickFns[w]
			cbMu.Unlock()
			if fn != nil {
				fn()
			}
			return 0
		})
		deleteCB = purego.NewCallback(func(_, _, _ uintptr) uintptr {
			if deleteFn != nil && deleteFn() { // true = keep window
				return 1
			}
			return 0
		})
		destroyCB = purego.NewCallback(func(_, _ uintptr) uintptr {
			gtkMainQuit()
			return 0
		})
		idleCB = purego.NewCallback(func(_ uintptr) uintptr {
			idleMu.Lock()
			q := idleQueue
			idleQueue = nil
			idleMu.Unlock()
			for _, f := range q {
				f()
			}
			return 0 // remove source
		})
	})
}

func onClick(w uintptr, fn func()) {
	cbMu.Lock()
	clickFns[w] = fn
	cbMu.Unlock()
	gSignalConnectData(w, "clicked", clickCB, 0, 0, 0)
}

// post schedules f on the GTK main thread.
func post(f func()) {
	idleMu.Lock()
	idleQueue = append(idleQueue, f)
	idleMu.Unlock()
	gIdleAdd(idleCB, 0)
}

type gtkUI struct {
	win, progress, status, logView, logBuf uintptr
	fields                                 map[string]*gtkField
	actions                                map[string]uintptr
	handler                                core.UIHandler
	spec                                   core.UISpec

	mu      sync.Mutex
	busy    bool
	closing bool
	done    chan struct{} // closed when the main loop ends
}

type gtkField struct {
	kind   core.FieldKind
	widget uintptr // entry or check button
	row    []uintptr
}

// onUI runs f on the UI thread and waits for it.
func (u *gtkUI) onUI(f func()) {
	ch := make(chan struct{})
	post(func() { f(); close(ch) })
	select {
	case <-ch:
	case <-u.done:
	}
}

func runGTK(spec core.UISpec, h core.UIHandler) error {
	if err := loadGTK(); err != nil {
		return err
	}
	if !gtkInitCheck(0, 0) {
		return errors.New("cannot open the display (is a graphical session running?)")
	}
	initCallbacks()
	u := &gtkUI{fields: map[string]*gtkField{}, actions: map[string]uintptr{}, handler: h, spec: spec, done: make(chan struct{})}
	u.build()
	deleteFn = func() bool {
		u.mu.Lock()
		defer u.mu.Unlock()
		return u.busy // refuse to close mid-operation
	}
	gSignalConnectData(u.win, "delete-event", deleteCB, 0, 0, 0)
	gSignalConnectData(u.win, "destroy", destroyCB, 0, 0, 0)
	gtkWidgetShowAll(u.win)
	gtkMain()
	close(u.done)
	return nil
}

func (u *gtkUI) build() {
	s := u.spec
	u.win = gtkWindowNew(0)
	gtkWindowSetTitle(u.win, s.Title)
	gtkWindowSetDefaultSize(u.win, 560, 0)
	gtkWindowSetPosition(u.win, 1) // GTK_WIN_POS_CENTER
	gtkContainerSetBorderWidth(u.win, 16)
	vbox := gtkBoxNew(1, 10)
	gtkContainerAdd(u.win, vbox)

	if s.Heading != "" {
		l := gtkLabelNew("")
		gtkLabelSetMarkup(l, "<span size='x-large' weight='bold'>"+markupEscape(s.Heading)+"</span>")
		gtkWidgetSetHalign(l, 1)
		gtkBoxPackStart(vbox, l, false, false, 0)
	}
	if s.Text != "" {
		l := gtkLabelNew(s.Text)
		gtkLabelSetLineWrap(l, true)
		gtkWidgetSetHalign(l, 1)
		gtkBoxPackStart(vbox, l, false, false, 0)
	}
	if len(s.Fields) > 0 {
		grid := gtkGridNew()
		gtkGridSetRowSpacing(grid, 8)
		gtkGridSetColumnSpacing(grid, 8)
		for i, f := range s.Fields {
			u.addField(grid, int32(i), f)
		}
		gtkBoxPackStart(vbox, grid, false, false, 0)
	}
	if s.Progress {
		u.progress = gtkProgressBarNew()
		gtkBoxPackStart(vbox, u.progress, false, false, 0)
	}
	u.status = gtkLabelNew("")
	gtkWidgetSetHalign(u.status, 1)
	gtkLabelSetLineWrap(u.status, true)
	gtkBoxPackStart(vbox, u.status, false, false, 0)
	if s.Log {
		sw := gtkScrolledWindowNew(0, 0)
		gtkScrolledWindowSetMinContentHeight(sw, 140)
		u.logView = gtkTextViewNew()
		gtkTextViewSetEditable(u.logView, false)
		gtkTextViewSetMonospace(u.logView, true)
		u.logBuf = gtkTextViewGetBuffer(u.logView)
		gtkContainerAdd(sw, u.logView)
		gtkWidgetSetVexpand(sw, true)
		gtkBoxPackStart(vbox, sw, true, true, 0)
	}
	bar := gtkBoxNew(0, 8)
	gtkWidgetSetHalign(bar, 2) // END
	for _, a := range s.Actions {
		a := a
		b := gtkButtonNewWithLabel(a.Label)
		u.actions[a.ID] = b
		onClick(b, func() { u.press(a.ID) })
		gtkBoxPackStart(bar, b, false, false, 0)
		if a.Default {
			gtkWidgetSetCanDefault(b, true)
			defer gtkWidgetGrabDefault(b)
		}
	}
	gtkBoxPackStart(vbox, bar, false, false, 0)
}

func (u *gtkUI) addField(grid uintptr, row int32, f core.Field) {
	gf := &gtkField{kind: f.Kind}
	u.fields[f.ID] = gf
	if f.Kind == core.FieldCheck {
		c := gtkCheckButtonNewWithLabel(f.Label)
		gtkToggleButtonSetActive(c, f.Value == "true")
		gtkGridAttach(grid, c, 1, row, 2, 1)
		gf.widget = c
		return
	}
	l := gtkLabelNew(f.Label)
	gtkWidgetSetHalign(l, 1)
	gtkGridAttach(grid, l, 0, row, 1, 1)
	e := gtkEntryNew()
	gtkEntrySetText(e, f.Value)
	gtkEntrySetActivatesDefault(e, true)
	gtkWidgetSetHexpand(e, true)
	gtkGridAttach(grid, e, 1, row, 1, 1)
	gf.widget = e
	if f.Kind == core.FieldFile || f.Kind == core.FieldDir {
		b := gtkButtonNewWithLabel("Browse…")
		gtkGridAttach(grid, b, 2, row, 1, 1)
		gf.row = []uintptr{b}
		action := int32(0) // OPEN
		if f.Kind == core.FieldDir {
			action = 2 // SELECT_FOLDER
		}
		onClick(b, func() { u.browse(e, f.Label, action) })
	}
}

func (u *gtkUI) browse(entry uintptr, title string, action int32) {
	d := gtkFileChooserNativeNew(title, u.win, action, "Select", "Cancel")
	if cur := gtkEntryGetText(entry); cur != "" {
		if action == 2 {
			gtkFileChooserSetCurrentFolder(d, cur)
		} else {
			gtkFileChooserSetFilename(d, cur)
		}
	}
	if gtkNativeDialogRun(d) == -3 { // GTK_RESPONSE_ACCEPT
		if p := gtkFileChooserGetFilename(d); p != 0 {
			gtkEntrySetText(entry, goString(p))
			gFree(p)
		}
	}
	gObjectUnref(d)
}

func (u *gtkUI) press(id string) {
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

func markupEscape(s string) string {
	var b []byte
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '<':
			b = append(b, "&lt;"...)
		case '>':
			b = append(b, "&gt;"...)
		case '&':
			b = append(b, "&amp;"...)
		default:
			b = append(b, s[i])
		}
	}
	return string(b)
}

// ---- core.UI ----

func (u *gtkUI) Value(id string) (v string) {
	u.onUI(func() {
		f := u.fields[id]
		if f == nil {
			return
		}
		if f.kind == core.FieldCheck {
			v = fmt.Sprint(gtkToggleButtonGetActive(f.widget))
		} else {
			v = gtkEntryGetText(f.widget)
		}
	})
	return
}

func (u *gtkUI) SetValue(id, v string) {
	u.onUI(func() {
		f := u.fields[id]
		if f == nil {
			return
		}
		if f.kind == core.FieldCheck {
			gtkToggleButtonSetActive(f.widget, v == "true")
		} else {
			gtkEntrySetText(f.widget, v)
		}
	})
}

func (u *gtkUI) SetEnabled(id string, on bool) {
	u.onUI(func() {
		if b, ok := u.actions[id]; ok {
			gtkWidgetSetSensitive(b, on)
		}
		if f := u.fields[id]; f != nil {
			gtkWidgetSetSensitive(f.widget, on)
			for _, w := range f.row {
				gtkWidgetSetSensitive(w, on)
			}
		}
	})
}

func (u *gtkUI) SetProgress(frac float64) {
	if u.progress == 0 {
		return
	}
	u.onUI(func() { gtkProgressBarSetFraction(u.progress, frac) })
}

func (u *gtkUI) SetStatus(text string) {
	u.onUI(func() { gtkLabelSetText(u.status, text) })
}

func (u *gtkUI) Log(line string) {
	if u.logView == 0 {
		return
	}
	u.onUI(func() {
		gtkTextBufferInsertAtCursor(u.logBuf, line+"\n", -1)
		gtkTextViewScrollMarkOnscreen(u.logView, gtkTextBufferGetInsert(u.logBuf))
	})
}

func (u *gtkUI) Message(isError bool, text string) {
	u.onUI(func() {
		d := gtkDialogNew()
		title := u.spec.Title
		if isError {
			title += " — error"
		}
		gtkWindowSetTitle(d, title)
		gtkWindowSetTransientFor(d, u.win)
		gtkWindowSetModal(d, true)
		area := gtkDialogGetContentArea(d)
		l := gtkLabelNew(text)
		gtkLabelSetLineWrap(l, true)
		gtkLabelSetSelectable(l, true)
		gtkWidgetSetMarginStart(l, 16)
		gtkWidgetSetMarginTop(l, 16)
		gtkBoxPackStart(area, l, true, true, 12)
		gtkDialogAddButton(d, "OK", 0)
		gtkWidgetShowAll(d)
		gtkDialogRun(d)
		gtkWidgetDestroy(d)
	})
}

func (u *gtkUI) Close() {
	post(func() { gtkMainQuit() })
}
