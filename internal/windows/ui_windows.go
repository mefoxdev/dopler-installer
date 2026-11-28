// Dopler — installer builder.
// Copyright (C) 2026 Dopler contributors
// SPDX-License-Identifier: GPL-3.0-or-later WITH Dopler-packaged-program-exception
// See LICENSE and LICENSE-EXCEPTION.md.

//go:build windows

package windows

// Native GUI for Windows: raw Win32 (user32, comctl32, comdlg32, shell32)
// through golang.org/x/sys/windows. There is no cgo and no C compiler.
//
// Visual styles: the window uses the classic controls unless the executable
// carries a Common Controls v6 manifest (a resource, which needs an external
// tool such as rsrc/goversioninfo and is out of scope here). InitCommonControlsEx
// is called so that the progress bar class is registered either way, and the
// code works identically with or without the manifest.

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/mefoxdev/dopler-installer/internal/core"
)

func init() {
	// Win32 windows belong to the thread that created them; the message loop
	// must run on that same thread.
	runtime.LockOSThread()
	core.SetUIRunner(runWin32)
}

var (
	user32   = windows.NewLazySystemDLL("user32.dll")
	kernel32 = windows.NewLazySystemDLL("kernel32.dll")
	gdi32    = windows.NewLazySystemDLL("gdi32.dll")
	comctl32 = windows.NewLazySystemDLL("comctl32.dll")
	comdlg32 = windows.NewLazySystemDLL("comdlg32.dll")
	shell32  = windows.NewLazySystemDLL("shell32.dll")
	ole32    = windows.NewLazySystemDLL("ole32.dll")

	pRegisterClassExW        = user32.NewProc("RegisterClassExW")
	pCreateWindowExW         = user32.NewProc("CreateWindowExW")
	pDefWindowProcW          = user32.NewProc("DefWindowProcW")
	pDestroyWindow           = user32.NewProc("DestroyWindow")
	pShowWindow              = user32.NewProc("ShowWindow")
	pUpdateWindow            = user32.NewProc("UpdateWindow")
	pSetWindowPos            = user32.NewProc("SetWindowPos")
	pAdjustWindowRectEx      = user32.NewProc("AdjustWindowRectEx")
	pGetMessageW             = user32.NewProc("GetMessageW")
	pTranslateMessage        = user32.NewProc("TranslateMessage")
	pDispatchMessageW        = user32.NewProc("DispatchMessageW")
	pIsDialogMessageW        = user32.NewProc("IsDialogMessageW")
	pPostMessageW            = user32.NewProc("PostMessageW")
	pSendMessageW            = user32.NewProc("SendMessageW")
	pPostQuitMessage         = user32.NewProc("PostQuitMessage")
	pLoadCursorW             = user32.NewProc("LoadCursorW")
	pLoadIconW               = user32.NewProc("LoadIconW")
	pGetSystemMetrics        = user32.NewProc("GetSystemMetrics")
	pSetWindowTextW          = user32.NewProc("SetWindowTextW")
	pGetWindowTextW          = user32.NewProc("GetWindowTextW")
	pGetWindowTextLengthW    = user32.NewProc("GetWindowTextLengthW")
	pEnableWindow            = user32.NewProc("EnableWindow")
	pSetFocus                = user32.NewProc("SetFocus")
	pGetFocus                = user32.NewProc("GetFocus")
	pMessageBoxW             = user32.NewProc("MessageBoxW")
	pGetDC                   = user32.NewProc("GetDC")
	pReleaseDC               = user32.NewProc("ReleaseDC")
	pDrawTextW               = user32.NewProc("DrawTextW")
	pSystemParametersInfoW   = user32.NewProc("SystemParametersInfoW")
	pSetProcessDPIAware      = user32.NewProc("SetProcessDPIAware")
	pSetProcessDpiAwarenessC = user32.NewProc("SetProcessDpiAwarenessContext")

	pGetModuleHandleW   = kernel32.NewProc("GetModuleHandleW")
	pGetCurrentThreadId = kernel32.NewProc("GetCurrentThreadId")

	pCreateFontIndirectW = gdi32.NewProc("CreateFontIndirectW")
	pCreateFontW         = gdi32.NewProc("CreateFontW")
	pDeleteObject        = gdi32.NewProc("DeleteObject")
	pSelectObject        = gdi32.NewProc("SelectObject")
	pGetDeviceCaps       = gdi32.NewProc("GetDeviceCaps")
	pGetStockObject      = gdi32.NewProc("GetStockObject")

	pInitCommonControlsEx = comctl32.NewProc("InitCommonControlsEx")
	pGetOpenFileNameW     = comdlg32.NewProc("GetOpenFileNameW")
	pSHBrowseForFolderW   = shell32.NewProc("SHBrowseForFolderW")
	pSHGetPathFromIDListW = shell32.NewProc("SHGetPathFromIDListW")
	pCoTaskMemFree        = ole32.NewProc("CoTaskMemFree")
)

// Win32 constants.
const (
	wsOverlapped  = 0x00000000
	wsCaption     = 0x00C00000
	wsSysMenu     = 0x00080000
	wsMinimizeBox = 0x00020000
	wsChild       = 0x40000000
	wsVisible     = 0x10000000
	wsTabStop     = 0x00010000
	wsVScroll     = 0x00200000

	wsExClientEdge = 0x00000200

	esAutoHScroll = 0x0080
	esAutoVScroll = 0x0040
	esMultiline   = 0x0004
	esReadOnly    = 0x0800

	bsPushButton    = 0x0
	bsDefPushButton = 0x1
	bsAutoCheckBox  = 0x3

	ssNoPrefix = 0x80
	ssCenterIm = 0x200

	pbsSmooth = 0x01

	wmDestroy   = 0x0002
	wmActivate  = 0x0006
	wmSetFocus  = 0x0007
	wmClose     = 0x0010
	wmSetFont   = 0x0030
	wmCommand   = 0x0111
	wmUser      = 0x0400
	wmApp       = 0x8000
	dmGetDefID  = wmUser + 0
	dcHasDefID  = 0x534B
	waInactive  = 0
	bnClicked   = 0
	bmGetCheck  = 0x00F0
	bmSetCheck  = 0x00F1
	bstChecked  = 1
	emSetSel    = 0x00B1
	emReplace   = 0x00C2
	emScrollCrt = 0x00B7
	emSetLimit  = 0x00C5
	pbmSetPos   = wmUser + 2
	pbmSetRange = wmUser + 6 // PBM_SETRANGE32

	swShow       = 5
	swpNoZOrder  = 0x0004
	swpNoActive  = 0x0010
	smCxScreen   = 0
	smCyScreen   = 1
	logPixelsX   = 88
	color3dFace  = 15
	idcArrow     = 32512
	idiApp       = 32512
	defaultGUI   = 17
	spiGetNCM    = 0x0029
	csHRedraw    = 0x0002
	csVRedraw    = 0x0001
	errClassDup  = 1410
	mbOK         = 0x0
	mbIconError  = 0x10
	mbIconInfo   = 0x40
	dtWordBreak  = 0x0010
	dtSingleLine = 0x0020
	dtCalcRect   = 0x0400
	dtNoPrefix   = 0x0800

	iccProgress = 0x00000020
	iccStandard = 0x00004000

	ofnHideReadOnly   = 0x00000004
	ofnNoChangeDir    = 0x00000008
	ofnPathMustExist  = 0x00000800
	ofnFileMustExist  = 0x00001000
	ofnExplorer       = 0x00080000
	bifReturnFSDirs   = 0x00000001
	bifEditBox        = 0x00000010
	bifNewDialogStyle = 0x00000040
	bffmInitialized   = 1
	bffmSetSelectionW = wmUser + 103

	coinitApartment = 0x2
)

type point struct{ x, y int32 }
type rect struct{ left, top, right, bottom int32 }

type msg struct {
	hwnd    uintptr
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	pt      point
}

type wndClassEx struct {
	size       uint32
	style      uint32
	wndProc    uintptr
	clsExtra   int32
	wndExtra   int32
	instance   uintptr
	icon       uintptr
	cursor     uintptr
	background uintptr
	menuName   *uint16
	className  *uint16
	iconSm     uintptr
}

type logFont struct {
	height, width, escapement, orientation, weight int32
	italic, underline, strikeOut                   byte
	charSet, outPrecision, clipPrecision           byte
	quality, pitchAndFamily                        byte
	faceName                                       [32]uint16
}

type nonClientMetrics struct {
	size            uint32
	borderWidth     int32
	scrollWidth     int32
	scrollHeight    int32
	captionWidth    int32
	captionHeight   int32
	captionFont     logFont
	smCaptionWidth  int32
	smCaptionHeight int32
	smCaptionFont   logFont
	menuWidth       int32
	menuHeight      int32
	menuFont        logFont
	statusFont      logFont
	messageFont     logFont
	paddedBorder    int32
}

// Compile-time layout checks (both directions: sizes must be equal).
var (
	_ [92 - unsafe.Sizeof(logFont{})]byte
	_ [unsafe.Sizeof(logFont{}) - 92]byte
	_ [504 - unsafe.Sizeof(nonClientMetrics{})]byte
	_ [unsafe.Sizeof(nonClientMetrics{}) - 504]byte
)

type initCommonControlsEx struct{ size, icc uint32 }

type openFileName struct {
	structSize    uint32
	owner         uintptr
	instance      uintptr
	filter        *uint16
	customFilter  *uint16
	maxCustFilter uint32
	filterIndex   uint32
	file          *uint16
	maxFile       uint32
	fileTitle     *uint16
	maxFileTitle  uint32
	initialDir    *uint16
	title         *uint16
	flags         uint32
	fileOffset    uint16
	fileExtension uint16
	defExt        *uint16
	custData      uintptr
	hook          uintptr
	templateName  *uint16
	reserved      unsafe.Pointer
	reserved2     uint32
	flagsEx       uint32
}

type browseInfo struct {
	owner       uintptr
	root        uintptr
	displayName *uint16
	title       *uint16
	flags       uint32
	fn          uintptr
	lParam      uintptr
	image       int32
}

// ---- small helpers ----

func call(p *windows.LazyProc, a ...uintptr) uintptr {
	r, _, _ := p.Call(a...)
	return r
}

func ptr[T any](p *T) uintptr { return uintptr(unsafe.Pointer(p)) }

func b2u(b bool) uintptr {
	if b {
		return 1
	}
	return 0
}

// w16 converts to a NUL-terminated UTF-16 string. Embedded NULs are dropped
// (they would truncate the text) and invalid UTF-8 becomes U+FFFD.
func w16(s string) *uint16 {
	if strings.IndexByte(s, 0) >= 0 {
		s = strings.ReplaceAll(s, "\x00", "")
	}
	u := utf16.Encode([]rune(s))
	u = append(u, 0)
	return &u[0]
}

// accel doubles '&' so that it is shown literally on buttons and check boxes.
func accel(s string) string { return strings.ReplaceAll(s, "&", "&&") }

// crlf converts line breaks to what EDIT controls expect.
func crlf(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	return strings.ReplaceAll(s, "\n", "\r\n")
}

func getText(h uintptr) string {
	n := int(call(pGetWindowTextLengthW, h))
	if n <= 0 {
		return ""
	}
	buf := make([]uint16, n+1)
	got := int(call(pGetWindowTextW, h, ptr(&buf[0]), uintptr(n+1)))
	if got > n {
		got = n
	}
	return string(utf16.Decode(buf[:got]))
}

func setText(h uintptr, s string) {
	p := w16(s)
	call(pSetWindowTextW, h, uintptr(unsafe.Pointer(p)))
	runtime.KeepAlive(p)
}

func send(h uintptr, m uint32, w, l uintptr) uintptr {
	return call(pSendMessageW, h, uintptr(m), w, l)
}

// ---- window singleton state (UI thread only, except where noted) ----

var (
	cbOnce     sync.Once
	wndProcCB  uintptr
	browseCB   uintptr
	curUI      *winUI
	browseInit *uint16 // initial folder for the folder chooser
)

func initCallbacks() {
	cbOnce.Do(func() {
		wndProcCB = windows.NewCallback(wndProc)
		browseCB = windows.NewCallback(func(hwnd, m, lparam, data uintptr) uintptr {
			if m == bffmInitialized && browseInit != nil {
				send(hwnd, bffmSetSelectionW, 1, uintptr(unsafe.Pointer(browseInit)))
			}
			return 0
		})
	})
}

func wndProc(hwnd, m, wparam, lparam uintptr) uintptr {
	u := curUI
	if u == nil {
		return call(pDefWindowProcW, hwnd, m, wparam, lparam)
	}
	switch uint32(m) {
	case wmCommand:
		if (wparam>>16)&0xFFFF == bnClicked {
			if fn := u.clicks[uint16(wparam&0xFFFF)]; fn != nil {
				fn()
			}
		}
		return 0
	case wmApp:
		u.drain()
		return 0
	case dmGetDefID:
		if u.defID != 0 {
			return uintptr(dcHasDefID)<<16 | uintptr(u.defID)
		}
		return 0
	case wmActivate:
		if wparam&0xFFFF == waInactive {
			if f := call(pGetFocus); f != 0 {
				u.lastFocus = f
			}
		} else if u.lastFocus != 0 {
			call(pSetFocus, u.lastFocus)
		}
		return 0
	case wmSetFocus:
		if u.lastFocus != 0 {
			call(pSetFocus, u.lastFocus)
		}
		return 0
	case wmClose:
		u.mu.Lock()
		busy := u.busy
		u.mu.Unlock()
		if busy {
			return 0 // refuse to close mid-operation
		}
		call(pDestroyWindow, hwnd)
		return 0
	case wmDestroy:
		call(pPostQuitMessage, 0)
		return 0
	}
	return call(pDefWindowProcW, hwnd, m, wparam, lparam)
}

// ---- the UI ----

type winField struct {
	kind   core.FieldKind
	h      uintptr   // edit or check box
	extras []uintptr // Browse button
}

type winUI struct {
	spec    core.UISpec
	handler core.UIHandler

	hwnd     uintptr
	progress uintptr
	status   uintptr
	logEdit  uintptr
	tid      uint32

	fields  map[string]*winField
	actions map[string]uintptr
	clicks  map[uint16]func()
	defID   uint16

	lastFocus uintptr
	fonts     []uintptr // owned GDI fonts
	dpi       int32

	qmu   sync.Mutex
	queue []func()

	mu   sync.Mutex
	busy bool
	done chan struct{} // closed when the message loop ends
}

func (u *winUI) sc(v int32) int32 { return (v*u.dpi + 48) / 96 }

// drain runs one queued function at a time (a function may open a modal
// dialog, which pumps messages and re-enters drain).
func (u *winUI) drain() {
	for {
		u.qmu.Lock()
		if len(u.queue) == 0 {
			u.qmu.Unlock()
			return
		}
		f := u.queue[0]
		u.queue[0] = nil
		u.queue = u.queue[1:]
		u.qmu.Unlock()
		f()
	}
}

// post schedules f on the UI thread; false if the window is gone.
func (u *winUI) post(f func()) bool {
	select {
	case <-u.done:
		return false
	default:
	}
	u.qmu.Lock()
	u.queue = append(u.queue, f)
	u.qmu.Unlock()
	return call(pPostMessageW, u.hwnd, wmApp, 0, 0) != 0
}

// onUI runs f on the UI thread and waits for it.
func (u *winUI) onUI(f func()) {
	if uint32(call(pGetCurrentThreadId)) == u.tid {
		f()
		return
	}
	ch := make(chan struct{})
	if !u.post(func() { f(); close(ch) }) {
		return
	}
	select {
	case <-ch:
	case <-u.done:
	}
}

func runWin32(spec core.UISpec, h core.UIHandler) error {
	runtime.LockOSThread()
	initCallbacks()

	// DPI awareness: system-aware (crisp text, no per-monitor re-layout).
	// Errors are ignored: a manifest may already have set it.
	if pSetProcessDpiAwarenessC.Find() == nil {
		// DPI_AWARENESS_CONTEXT_SYSTEM_AWARE is (HANDLE)-2.
		if call(pSetProcessDpiAwarenessC, ^uintptr(1)) == 0 && pSetProcessDPIAware.Find() == nil {
			call(pSetProcessDPIAware)
		}
	} else if pSetProcessDPIAware.Find() == nil {
		call(pSetProcessDPIAware)
	}

	if err := windows.CoInitializeEx(0, coinitApartment); err == nil {
		defer windows.CoUninitialize()
	}
	icc := initCommonControlsEx{size: uint32(unsafe.Sizeof(initCommonControlsEx{})), icc: iccProgress | iccStandard}
	call(pInitCommonControlsEx, ptr(&icc))

	u := &winUI{
		spec: spec, handler: h,
		fields:  map[string]*winField{},
		actions: map[string]uintptr{},
		clicks:  map[uint16]func(){},
		done:    make(chan struct{}),
		tid:     uint32(call(pGetCurrentThreadId)),
	}
	defer func() {
		for _, f := range u.fonts {
			call(pDeleteObject, f)
		}
	}()

	hdc := call(pGetDC, 0)
	u.dpi = int32(call(pGetDeviceCaps, hdc, logPixelsX))
	call(pReleaseDC, 0, hdc)
	if u.dpi < 96 {
		u.dpi = 96
	}

	inst := call(pGetModuleHandleW, 0)
	cls := w16("DoplerUIWindow")
	wc := wndClassEx{
		size:       uint32(unsafe.Sizeof(wndClassEx{})),
		style:      csHRedraw | csVRedraw,
		wndProc:    wndProcCB,
		instance:   inst,
		icon:       call(pLoadIconW, 0, idiApp),
		cursor:     call(pLoadCursorW, 0, idcArrow),
		background: color3dFace + 1,
		className:  cls,
		iconSm:     call(pLoadIconW, 0, idiApp),
	}
	r, _, err := pRegisterClassExW.Call(ptr(&wc))
	if r == 0 && err != windows.Errno(errClassDup) {
		return errors.New("cannot register the window class: " + err.Error())
	}

	curUI = u
	defer func() { curUI = nil }()
	const style = wsOverlapped | wsCaption | wsSysMenu | wsMinimizeBox
	title := w16(spec.Title)
	hwnd, _, err := pCreateWindowExW.Call(0, uintptr(unsafe.Pointer(cls)), uintptr(unsafe.Pointer(title)),
		style, 0, 0, 100, 100, 0, 0, inst, 0)
	if hwnd == 0 {
		return errors.New("cannot create the window: " + err.Error())
	}
	u.hwnd = hwnd
	clientW, clientH := u.build()

	rc := rect{0, 0, clientW, clientH}
	call(pAdjustWindowRectEx, ptr(&rc), style, 0, 0)
	ow, oh := rc.right-rc.left, rc.bottom-rc.top
	sw := int32(call(pGetSystemMetrics, smCxScreen))
	sh := int32(call(pGetSystemMetrics, smCyScreen))
	x, y := (sw-ow)/2, (sh-oh)/2
	if x < 0 {
		x = 0
	}
	if y < 0 {
		y = 0
	}
	call(pSetWindowPos, hwnd, 0, uintptr(x), uintptr(y), uintptr(ow), uintptr(oh), swpNoZOrder|swpNoActive)
	call(pShowWindow, hwnd, swShow)
	call(pUpdateWindow, hwnd)
	if u.lastFocus != 0 {
		call(pSetFocus, u.lastFocus)
	}

	var m msg
	for {
		r := int32(call(pGetMessageW, ptr(&m), 0, 0, 0))
		if r <= 0 { // 0 = WM_QUIT, -1 = error
			break
		}
		if call(pIsDialogMessageW, hwnd, ptr(&m)) != 0 {
			continue
		}
		call(pTranslateMessage, ptr(&m))
		call(pDispatchMessageW, ptr(&m))
	}
	close(u.done)
	runtime.KeepAlive(cls)
	runtime.KeepAlive(title)
	return nil
}

func (u *winUI) newFontFromMetrics() (normal uintptr, lf logFont) {
	var ncm nonClientMetrics
	ncm.size = uint32(unsafe.Sizeof(ncm))
	if call(pSystemParametersInfoW, spiGetNCM, uintptr(ncm.size), ptr(&ncm), 0) != 0 {
		lf = ncm.messageFont
		normal = call(pCreateFontIndirectW, ptr(&lf))
	}
	if normal == 0 {
		// Fallback: Segoe UI 9pt.
		lf = logFont{height: -((9*u.dpi + 36) / 72), weight: 400, charSet: 1}
		copy(lf.faceName[:], utf16.Encode([]rune("Segoe UI")))
		normal = call(pCreateFontIndirectW, ptr(&lf))
	}
	if normal == 0 {
		normal = call(pGetStockObject, defaultGUI)
	} else {
		u.fonts = append(u.fonts, normal)
	}
	return
}

// measure returns the size of text drawn with font; width 0 = single line.
func measure(font uintptr, text string, width int32) (int32, int32) {
	hdc := call(pGetDC, 0)
	old := call(pSelectObject, hdc, font)
	if text == "" {
		text = "Ag"
	}
	rc := rect{0, 0, width, 0}
	flags := uintptr(dtCalcRect | dtNoPrefix)
	if width > 0 {
		flags |= dtWordBreak
	} else {
		flags |= dtSingleLine
	}
	p := w16(text)
	call(pDrawTextW, hdc, uintptr(unsafe.Pointer(p)), ^uintptr(0), ptr(&rc), flags)
	runtime.KeepAlive(p)
	call(pSelectObject, hdc, old)
	call(pReleaseDC, 0, hdc)
	return rc.right - rc.left, rc.bottom - rc.top
}

func (u *winUI) child(ex uint32, class, text string, style uint32, x, y, w, h int32, id uint16, font uintptr) uintptr {
	c, t := w16(class), w16(text)
	hw, _, _ := pCreateWindowExW.Call(uintptr(ex), uintptr(unsafe.Pointer(c)), uintptr(unsafe.Pointer(t)),
		uintptr(style|wsChild|wsVisible), uintptr(x), uintptr(y), uintptr(w), uintptr(h),
		u.hwnd, uintptr(id), call(pGetModuleHandleW, 0), 0)
	runtime.KeepAlive(c)
	runtime.KeepAlive(t)
	if hw != 0 && font != 0 {
		send(hw, wmSetFont, font, 1)
	}
	return hw
}

// build creates all controls and returns the client size in pixels.
func (u *winUI) build() (int32, int32) {
	s := u.spec
	font, lf := u.newFontFromMetrics()

	// Heading font: bold and larger.
	head := font
	hl := lf
	hl.height = hl.height * 14 / 10
	hl.weight = 700
	if f := call(pCreateFontIndirectW, ptr(&hl)); f != 0 {
		u.fonts = append(u.fonts, f)
		head = f
	}
	// Monospace font for the log.
	mono := font
	if u.spec.Log {
		face := w16("Consolas")
		f := call(pCreateFontW, uintptr(uint32(-((9*u.dpi + 36) / 72))), 0, 0, 0, 400, 0, 0, 0,
			1 /*DEFAULT_CHARSET*/, 0, 0, 5 /*CLEARTYPE*/, 0x31 /*FIXED|FF_MODERN*/, uintptr(unsafe.Pointer(face)))
		runtime.KeepAlive(face)
		if f != 0 {
			u.fonts = append(u.fonts, f)
			mono = f
		}
	}

	const pad, gap = 16, 8
	sc := u.sc
	clientW := sc(560)
	contentW := clientW - 2*sc(pad)
	x0 := sc(pad)
	y := sc(pad)

	if s.Heading != "" {
		_, h := measure(head, s.Heading, contentW)
		u.child(0, "STATIC", s.Heading, ssNoPrefix, x0, y, contentW, h, 0, head)
		y += h + sc(10)
	}
	if s.Text != "" {
		_, h := measure(font, s.Text, contentW)
		u.child(0, "STATIC", s.Text, ssNoPrefix, x0, y, contentW, h, 0, font)
		y += h + sc(10)
	}

	if len(s.Fields) > 0 {
		var labelW int32
		for _, f := range s.Fields {
			if f.Kind != core.FieldCheck {
				if w, _ := measure(font, f.Label, 0); w > labelW {
					labelW = w
				}
			}
		}
		if labelW > sc(220) {
			labelW = sc(220)
		}
		editX := x0
		if labelW > 0 {
			editX = x0 + labelW + sc(gap)
		}
		rowH := sc(23)
		browseW := sc(90)
		for i, f := range s.Fields {
			i := i
			gf := &winField{kind: f.Kind}
			u.fields[f.ID] = gf
			switch f.Kind {
			case core.FieldCheck:
				gf.h = u.child(0, "BUTTON", accel(f.Label), bsAutoCheckBox|wsTabStop,
					editX, y, x0+contentW-editX, rowH, uint16(2000+i), font)
				if f.Value == "true" {
					send(gf.h, bmSetCheck, bstChecked, 0)
				}
			default:
				if labelW > 0 {
					u.child(0, "STATIC", f.Label, ssNoPrefix|ssCenterIm, x0, y, labelW, rowH, 0, font)
				}
				ew := x0 + contentW - editX
				browse := f.Kind == core.FieldFile || f.Kind == core.FieldDir
				if browse {
					ew -= browseW + sc(gap)
				}
				gf.h = u.child(wsExClientEdge, "EDIT", f.Value, esAutoHScroll|wsTabStop,
					editX, y, ew, rowH, uint16(2000+i), font)
				if browse {
					bid := uint16(1000 + i)
					b := u.child(0, "BUTTON", "Browse…", bsPushButton|wsTabStop,
						editX+ew+sc(gap), y, browseW, rowH, bid, font)
					gf.extras = []uintptr{b}
					edit, label, kind := gf.h, f.Label, f.Kind
					u.clicks[bid] = func() { u.browse(edit, label, kind) }
				}
			}
			y += rowH + sc(gap)
		}
		y += sc(2) // (last row spacing + 10 total)
	}

	if s.Progress {
		h := sc(18)
		u.progress = u.child(0, "msctls_progress32", "", pbsSmooth, x0, y, contentW, h, 0, 0)
		send(u.progress, pbmSetRange, 0, 1000)
		y += h + sc(10)
	}

	_, lineH := measure(font, "", 0)
	statusH := 2 * lineH
	u.status = u.child(0, "STATIC", "", ssNoPrefix, x0, y, contentW, statusH, 0, font)
	y += statusH + sc(10)

	if s.Log {
		h := sc(140)
		u.logEdit = u.child(wsExClientEdge, "EDIT", "", esMultiline|esReadOnly|esAutoVScroll|wsVScroll,
			x0, y, contentW, h, 0, mono)
		send(u.logEdit, emSetLimit, 0x7FFFFFFE, 0)
		y += h + sc(10)
	}

	// Buttons, right-aligned; the first in the slice ends up leftmost.
	btnH := sc(27)
	widths := make([]int32, len(s.Actions))
	total := int32(0)
	for i, a := range s.Actions {
		w, _ := measure(font, a.Label, 0)
		w += 2 * sc(16)
		if w < sc(80) {
			w = sc(80)
		}
		widths[i] = w
		total += w
		if i > 0 {
			total += sc(gap)
		}
	}
	bx := x0 + contentW - total
	var defBtn uintptr
	for i, a := range s.Actions {
		id := uint16(100 + i)
		st := uint32(bsPushButton)
		if a.Default && u.defID == 0 {
			st = bsDefPushButton
			u.defID = id
		}
		b := u.child(0, "BUTTON", accel(a.Label), st|wsTabStop, bx, y, widths[i], btnH, id, font)
		bx += widths[i] + sc(gap)
		u.actions[a.ID] = b
		aid := a.ID
		u.clicks[id] = func() { u.press(aid) }
		if st == bsDefPushButton {
			defBtn = b
		}
	}
	y += btnH + sc(pad)
	if len(s.Actions) == 0 {
		y += 0
	}

	// Initial focus: first field, else the default button.
	for _, f := range s.Fields {
		if gf := u.fields[f.ID]; gf != nil && gf.h != 0 {
			u.lastFocus = gf.h
			break
		}
	}
	if u.lastFocus == 0 {
		u.lastFocus = defBtn
	}
	return clientW, y
}

func (u *winUI) press(id string) {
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

// ---- choosers (UI thread) ----

func (u *winUI) browse(edit uintptr, label string, kind core.FieldKind) {
	cur := strings.TrimSpace(getText(edit))
	var res string
	if kind == core.FieldDir {
		res = u.chooseDir(label, cur)
	} else {
		res = u.chooseFile(label, cur)
	}
	if res != "" {
		setText(edit, res)
	}
}

func (u *winUI) chooseFile(title, cur string) string {
	const maxPath = 32768
	buf := make([]uint16, maxPath)
	var dir *uint16
	if cur != "" {
		c := utf16.Encode([]rune(strings.ReplaceAll(cur, "\x00", "")))
		if len(c) >= maxPath {
			c = c[:maxPath-1]
		}
		copy(buf, c)
		if st, err := os.Stat(cur); err == nil && st.IsDir() {
			buf[0] = 0
			dir = w16(cur)
		} else if d := filepath.Dir(cur); d != "" && d != "." {
			dir = w16(d)
		}
	}
	// "All files\0*.*\0\0"
	filter := append(utf16.Encode([]rune("All files")), 0)
	filter = append(filter, utf16.Encode([]rune("*.*"))...)
	filter = append(filter, 0, 0)
	t := w16(title)
	ofn := openFileName{
		owner:       u.hwnd,
		filter:      &filter[0],
		filterIndex: 1,
		file:        &buf[0],
		maxFile:     maxPath,
		initialDir:  dir,
		title:       t,
		flags:       ofnExplorer | ofnFileMustExist | ofnPathMustExist | ofnHideReadOnly | ofnNoChangeDir,
	}
	ofn.structSize = uint32(unsafe.Sizeof(ofn))
	ok := call(pGetOpenFileNameW, ptr(&ofn))
	runtime.KeepAlive(filter)
	runtime.KeepAlive(buf)
	runtime.KeepAlive(t)
	runtime.KeepAlive(dir)
	if ok == 0 {
		return ""
	}
	return windows.UTF16ToString(buf)
}

func (u *winUI) chooseDir(title, cur string) string {
	display := make([]uint16, windows.MAX_PATH)
	t := w16(title)
	browseInit = nil
	if cur != "" {
		browseInit = w16(cur)
	}
	bi := browseInfo{
		owner:       u.hwnd,
		displayName: &display[0],
		title:       t,
		flags:       bifReturnFSDirs | bifEditBox | bifNewDialogStyle,
		fn:          browseCB,
	}
	pidl := call(pSHBrowseForFolderW, ptr(&bi))
	runtime.KeepAlive(display)
	runtime.KeepAlive(t)
	runtime.KeepAlive(browseInit)
	browseInit = nil
	if pidl == 0 {
		return ""
	}
	defer call(pCoTaskMemFree, pidl)
	path := make([]uint16, windows.MAX_PATH)
	if call(pSHGetPathFromIDListW, pidl, ptr(&path[0])) == 0 {
		return ""
	}
	return windows.UTF16ToString(path)
}

// ---- core.UI ----

func (u *winUI) Value(id string) (v string) {
	u.onUI(func() {
		f := u.fields[id]
		if f == nil {
			return
		}
		if f.kind == core.FieldCheck {
			if send(f.h, bmGetCheck, 0, 0) == bstChecked {
				v = "true"
			} else {
				v = "false"
			}
		} else {
			v = getText(f.h)
		}
	})
	return
}

func (u *winUI) SetValue(id, v string) {
	u.onUI(func() {
		f := u.fields[id]
		if f == nil {
			return
		}
		if f.kind == core.FieldCheck {
			send(f.h, bmSetCheck, b2u(v == "true"), 0)
		} else {
			setText(f.h, v)
		}
	})
}

func (u *winUI) SetEnabled(id string, on bool) {
	u.onUI(func() {
		if b, ok := u.actions[id]; ok {
			call(pEnableWindow, b, b2u(on))
		}
		if f := u.fields[id]; f != nil {
			call(pEnableWindow, f.h, b2u(on))
			for _, w := range f.extras {
				call(pEnableWindow, w, b2u(on))
			}
		}
	})
}

func (u *winUI) SetProgress(frac float64) {
	if u.progress == 0 {
		return
	}
	if !(frac > 0) { // also NaN
		frac = 0
	}
	if frac > 1 {
		frac = 1
	}
	u.onUI(func() { send(u.progress, pbmSetPos, uintptr(frac*1000+0.5), 0) })
}

func (u *winUI) SetStatus(text string) {
	u.onUI(func() { setText(u.status, text) })
}

func (u *winUI) Log(line string) {
	if u.logEdit == 0 {
		return
	}
	u.onUI(func() {
		p := w16(crlf(line) + "\r\n")
		send(u.logEdit, emSetSel, ^uintptr(0), ^uintptr(0)) // caret to the end
		send(u.logEdit, emReplace, 0, uintptr(unsafe.Pointer(p)))
		send(u.logEdit, emScrollCrt, 0, 0)
		runtime.KeepAlive(p)
	})
}

func (u *winUI) Message(isError bool, text string) {
	u.onUI(func() {
		flags := uintptr(mbOK | mbIconInfo)
		if isError {
			flags = mbOK | mbIconError
		}
		t, c := w16(text), w16(u.spec.Title)
		call(pMessageBoxW, u.hwnd, uintptr(unsafe.Pointer(t)), uintptr(unsafe.Pointer(c)), flags)
		runtime.KeepAlive(t)
		runtime.KeepAlive(c)
	})
}

func (u *winUI) Close() {
	u.post(func() { call(pDestroyWindow, u.hwnd) })
}
