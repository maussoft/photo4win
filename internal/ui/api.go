//go:build windows

// Package ui is the photo4win window: a menu, a picture that is drawn with
// GDI and a status bar.
package ui

import (
	"syscall"
	"unsafe"

	"github.com/rodrigocfd/windigo/co"
	"github.com/rodrigocfd/windigo/win"
	"golang.org/x/sys/windows"
)

// Win32 functions that windigo does not wrap, or not in the form needed.
var (
	kernel32 = windows.NewLazySystemDLL("kernel32.dll")
	user32   = windows.NewLazySystemDLL("user32.dll")
	gdi32    = windows.NewLazySystemDLL("gdi32.dll")
	shell32  = windows.NewLazySystemDLL("shell32.dll")
	comctl32 = windows.NewLazySystemDLL("comctl32.dll")
	uxtheme  = windows.NewLazySystemDLL("uxtheme.dll")
	dwmapi   = windows.NewLazySystemDLL("dwmapi.dll")
	ntdll    = windows.NewLazySystemDLL("ntdll.dll")
	wincodec = windows.NewLazySystemDLL("windowscodecs.dll")

	procSetThreadExecutionState = kernel32.NewProc("SetThreadExecutionState")

	procAppendMenuW           = user32.NewProc("AppendMenuW")
	procEnableMenuItem        = user32.NewProc("EnableMenuItem")
	procCheckMenuRadioItem    = user32.NewProc("CheckMenuRadioItem")
	procIsWindowEnabled       = user32.NewProc("IsWindowEnabled")
	procSetMenuInfo           = user32.NewProc("SetMenuInfo")
	procSystemParametersInfoW = user32.NewProc("SystemParametersInfoW")
	procGetSysColor           = user32.NewProc("GetSysColor")
	procLoadImageW            = user32.NewProc("LoadImageW")
	procDrawIconEx            = user32.NewProc("DrawIconEx")
	procDestroyIcon           = user32.NewProc("DestroyIcon")
	procGetMenuBarInfo        = user32.NewProc("GetMenuBarInfo")
	procGetMenuItemInfoW      = user32.NewProc("GetMenuItemInfoW")
	procDrawTextW             = user32.NewProc("DrawTextW")
	procFillRect              = user32.NewProc("FillRect")
	procSetForegroundWindow   = user32.NewProc("SetForegroundWindow")
	procSetCursor             = user32.NewProc("SetCursor")
	procLoadCursorW           = user32.NewProc("LoadCursorW")
	procRedrawWindow          = user32.NewProc("RedrawWindow")

	procGetTextExtentPoint32W = gdi32.NewProc("GetTextExtentPoint32W")
	procCreateFontIndirectW   = gdi32.NewProc("CreateFontIndirectW")
	procSelectObject          = gdi32.NewProc("SelectObject")
	procDeleteObject          = gdi32.NewProc("DeleteObject")
	procSetTextColor          = gdi32.NewProc("SetTextColor")
	procSetBkColor            = gdi32.NewProc("SetBkColor")
	procSetBkMode             = gdi32.NewProc("SetBkMode")
	procCreateSolidBrush      = gdi32.NewProc("CreateSolidBrush")
	procGdiAlphaBlend         = gdi32.NewProc("GdiAlphaBlend")

	procShellExecuteW   = shell32.NewProc("ShellExecuteW")
	procDragAcceptFiles = shell32.NewProc("DragAcceptFiles")

	procSetWindowSubclass = comctl32.NewProc("SetWindowSubclass")
	procDefSubclassProc   = comctl32.NewProc("DefSubclassProc")

	procSetWindowTheme   = uxtheme.NewProc("SetWindowTheme")
	procDwmSetWindowAttr = dwmapi.NewProc("DwmSetWindowAttribute")
	procWineGetVersion   = ntdll.NewProc("wine_get_version")

	procWICConvertBitmapSource = wincodec.NewProc("WICConvertBitmapSource")
)

func isWine() bool { return procWineGetVersion.Find() == nil }

// logFont is LOGFONTW.
type logFont struct {
	Height, Width, Escapement, Orientation, Weight int32
	Italic, Underline, StrikeOut, CharSet          byte
	OutPrecision, ClipPrecision, Quality, Pitch    byte
	FaceName                                       [32]uint16
}

type size struct{ cx, cy int32 }

const (
	mfString    = 0x0000
	mfGrayed    = 0x0001
	mfPopup     = 0x0010
	mfSeparator = 0x0800

	dtCenter     = 0x0001
	dtVCenter    = 0x0004
	dtWordBreak  = 0x0010
	dtSingleLine = 0x0020
	dtCalcRect   = 0x0400
	dtNoPrefix   = 0x0800

	wmMouseWheel       = 0x020A
	wmMouseHWheel      = 0x020E
	mkControl          = 0x0008
	wmSettingChange    = 0x001A
	wmUser             = 0x0400
	spiNonClientMetric = 0x0029
	spiGetHighContrast = 0x0042
)

func utf16Ptr(s string) *uint16 {
	p, _ := syscall.UTF16PtrFromString(s)
	return p
}

func boolArg(b bool) uintptr {
	if b {
		return 1
	}
	return 0
}

// comCall calls method index of a COM object.
func comCall(obj uintptr, index int, args ...uintptr) uintptr {
	// obj points to a pointer to the method table (the casts keep go vet quiet).
	table := **(***[64]uintptr)(unsafe.Pointer(&obj))
	r, _, _ := syscall.SyscallN(table[index], append([]uintptr{obj}, args...)...)
	return r
}

// pointOf returns the place of the mouse that comes with a message. Not
// windigo's MakePoint, which has no places left of or above zero.
func pointOf(lp win.LPARAM) win.POINT {
	return win.POINT{X: int32(int16(lp)), Y: int32(int16(lp >> 16))}
}

// alphaBlend draws a part of a DC over a part of the same size of another
// one, as far as alpha says: 255 covers what was there.
func alphaBlend(dst win.HDC, at win.POINT, size win.SIZE, src win.HDC, from win.POINT, alpha byte) {
	procGdiAlphaBlend.Call(uintptr(dst), uintptr(at.X), uintptr(at.Y), uintptr(size.Cx), uintptr(size.Cy),
		uintptr(src), uintptr(from.X), uintptr(from.Y), uintptr(size.Cx), uintptr(size.Cy),
		uintptr(alpha)<<16) // BLENDFUNCTION: AC_SRC_OVER, with the alpha in its third byte
}

func sysColor(index co.COLOR) uint32 {
	c, _, _ := procGetSysColor.Call(uintptr(index))
	return uint32(c)
}

// brushes caches one solid brush per colour; there are only a few.
var brushes = map[uint32]uintptr{}

func solidBrush(c uint32) uintptr {
	b, ok := brushes[c]
	if !ok {
		b, _, _ = procCreateSolidBrush.Call(uintptr(c))
		brushes[c] = b
	}
	return b
}

func fillRect(hdc uintptr, rc *win.RECT, color uint32) {
	procFillRect.Call(hdc, uintptr(unsafe.Pointer(rc)), solidBrush(color))
}

// drawText draws text in a rectangle and returns the height of the text.
func drawText(hdc uintptr, s string, rc *win.RECT, flags uintptr) int32 {
	u, _ := syscall.UTF16FromString(s)
	h, _, _ := procDrawTextW.Call(hdc, uintptr(unsafe.Pointer(&u[0])), ^uintptr(0), uintptr(unsafe.Pointer(rc)), flags)
	return int32(h)
}

func appendMenu(h win.HMENU, flags uintptr, id uintptr, text string) {
	var p *uint16
	if text != "" {
		p = utf16Ptr(text)
	}
	procAppendMenuW.Call(uintptr(h), flags, id, uintptr(unsafe.Pointer(p)))
}

func loadCursor(id uintptr) uintptr {
	h, _, _ := procLoadCursorW.Call(0, id)
	return h
}

const (
	idcArrow = 32512
	idcWait  = 32514
	idcHand  = 32649
)

// waitCursor shows the hourglass until the returned function is called.
func waitCursor() func() {
	old, _, _ := procSetCursor.Call(loadCursor(idcWait))
	return func() { procSetCursor.Call(old) }
}

// shellOpen opens a file or URL with its default application.
func shellOpen(owner win.HWND, target string) {
	procShellExecuteW.Call(uintptr(owner), uintptr(unsafe.Pointer(utf16Ptr("open"))),
		uintptr(unsafe.Pointer(utf16Ptr(target))), 0, 0, 1) // SW_SHOWNORMAL
}

// nonClientMetrics is NONCLIENTMETRICSW.
type nonClientMetrics struct {
	size                                   uint32
	borderWidth, scrollWidth, scrollHeight int32
	captionWidth, captionHeight            int32
	captionFont                            logFont
	smCaptionWidth, smCaptionHeight        int32
	smCaptionFont                          logFont
	menuWidth, menuHeight                  int32
	menuFont, statusFont, messageFont      logFont
	paddedBorderWidth                      int32
}

// messageFont returns the font of message boxes.
func messageFont() logFont {
	var ncm nonClientMetrics
	ncm.size = uint32(unsafe.Sizeof(ncm))
	procSystemParametersInfoW.Call(spiNonClientMetric, uintptr(ncm.size), uintptr(unsafe.Pointer(&ncm)), 0)
	return ncm.messageFont
}

func createFont(lf *logFont) uintptr {
	h, _, _ := procCreateFontIndirectW.Call(uintptr(unsafe.Pointer(lf)))
	return h
}

func deleteObject(h uintptr) {
	if h != 0 {
		procDeleteObject.Call(h)
	}
}

func textWidth(hdc uintptr, s string) int32 {
	u, _ := syscall.UTF16FromString(s)
	var sz size
	procGetTextExtentPoint32W.Call(hdc, uintptr(unsafe.Pointer(&u[0])), uintptr(len(u)-1), uintptr(unsafe.Pointer(&sz)))
	return sz.cx
}
