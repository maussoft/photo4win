//go:build windows

package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"unsafe"

	"github.com/mevdschee/photo4win/internal/config"
	"github.com/mevdschee/photo4win/internal/photo"
	"github.com/rodrigocfd/windigo/co"
	"github.com/rodrigocfd/windigo/ui"
	"github.com/rodrigocfd/windigo/win"
)

const (
	appName = "photo4win"
	repoURL = "https://github.com/mevdschee/photo4win"
	author  = "Maurits van der Schee"
	iconId  = 1 // RT_GROUP_ICON "#1" in winres/winres.json

	hint = "Drop a picture here, or open one with Ctrl+O."
)

// Menu and accelerator commands.
const (
	cmdOpen uint16 = 0x9000 + iota
	cmdExit
	cmdPrevious
	cmdNext
	cmdStatusBar
	cmdHelp
	cmdUpdate
	cmdAbout
)

// App is the main window with its picture.
type App struct {
	wnd     *ui.Main
	sb      *ui.StatusBar
	menu    win.HMENU
	cfg     *config.Settings
	cfgDir  string
	version string

	path  string   // the file that is shown, empty when there is none
	pic   *picture // nil when there is no file, or when it cannot be shown
	msg   string   // what is shown without a picture
	exts  []string // the extensions of pictures
	index int      // the place of the file among the pictures of its folder
	count int      // the number of pictures in the folder
	wheel int      // mouse wheel movement that is not used yet

	// The view as it is on screen: the background with the picture at the
	// size of the window. Painting copies it; it is drawn again when the
	// picture, the size or the colours change.
	memDC      win.HDC
	memBmp     win.HBITMAP
	oldBmp     win.HBITMAP
	memW, memH int32
	drawn      bool
	sizing     bool // the window is being dragged to another size
	rough      bool // the view was drawn fast and not well, while sizing

	title  string
	status [3]string

	sbHooked bool
}

// Run shows the main window, with the picture of path when that is not
// empty, and returns the exit code.
func Run(version, path string) int {
	a := &App{version: version, msg: hint, index: -1}
	a.cfgDir, _ = config.Dir()
	a.cfg = config.Load(a.cfgDir)
	a.exts = pictureExts()
	initTheme()

	a.menu = buildMenu()
	a.wnd = ui.NewMain(ui.OptsMain().
		Title(appName).
		ClassIconId(iconId).
		ClassBrush(win.HBRUSH(0)).
		Menu(a.menu).
		AccelTable(accelerators()).
		Size(ui.Dpi(960, 640)).
		Center(true).
		CmdShow(a.showCommand()).
		Style(co.WS_OVERLAPPEDWINDOW | co.WS_CLIPCHILDREN))

	a.sb = ui.NewStatusBar(a.wnd, ui.OptsStatusBar().
		FlexPart(1, "").
		FixedPart(ui.DpiX(110), "").
		FixedPart(ui.DpiX(120), "").
		FixedPart(ui.DpiX(60), ""))

	a.events(path)
	return a.wnd.RunAsMain()
}

func buildMenu() win.HMENU {
	bar, _ := win.CreateMenu()
	popup := func(title string, items ...any) {
		m, _ := win.CreatePopupMenu()
		for i := 0; i < len(items); i++ {
			if id, ok := items[i].(uint16); ok {
				i++
				appendMenu(m, mfString, uintptr(id), items[i].(string))
			} else {
				appendMenu(m, mfSeparator, 0, "")
			}
		}
		appendMenu(bar, mfPopup, uintptr(m), title)
	}
	popup("&File",
		cmdOpen, "&Open...\tCtrl+O",
		nil,
		cmdExit, "E&xit")
	popup("&View",
		cmdPrevious, "&Previous\tLeft",
		cmdNext, "&Next\tRight",
		nil,
		cmdStatusBar, "&Status Bar")
	popup("&Help",
		cmdHelp, "View &Help",
		cmdUpdate, "Check for &Updates...",
		nil,
		cmdAbout, "&About "+appName)
	return bar
}

func accelerators() win.HACCEL {
	const ctrl = co.ACCELF_VIRTKEY | co.ACCELF_CONTROL
	h, _ := win.CreateAcceleratorTable(
		win.ACCEL{FVirt: ctrl, Key: co.VK('O'), Cmd: cmdOpen},
		win.ACCEL{FVirt: ctrl, Key: co.VK('W'), Cmd: cmdExit},
		win.ACCEL{FVirt: co.ACCELF_VIRTKEY, Key: co.VK_LEFT, Cmd: cmdPrevious},
		win.ACCEL{FVirt: co.ACCELF_VIRTKEY, Key: co.VK_RIGHT, Cmd: cmdNext},
		win.ACCEL{FVirt: co.ACCELF_VIRTKEY, Key: co.VK_F1, Cmd: cmdHelp},
	)
	return h
}

func (a *App) events(path string) {
	on := a.wnd.On()
	on.WmCreate(func(_ ui.WmCreate) int {
		a.restoreWindow()
		procDragAcceptFiles.Call(uintptr(a.wnd.Hwnd()), 1)
		a.applyTheme()
		if !a.cfg.StatusBar {
			a.sb.Hwnd().ShowWindow(co.SW_HIDE)
		}
		a.update()
		// Open the file once the window is up.
		a.wnd.Hwnd().PostMessage(wmStart, 0, 0)
		return 0
	})
	on.Wm(wmStart, func(_ ui.Wm) uintptr {
		if path != "" {
			a.open(path)
		}
		return 0
	})
	on.WmSize(func(p ui.WmSize) {
		if p.Request() != co.SIZE_REQ_MINIMIZED {
			a.redraw()
			a.update() // the zoom
		}
	})
	on.WmEnterSizeMove(func() { a.sizing = true })
	on.WmExitSizeMove(func() {
		a.sizing = false
		if a.rough {
			a.redraw()
		}
	})
	on.WmEraseBkgnd(func(_ ui.WmEraseBkgnd) int { return 1 })
	on.WmPaint(a.paint)
	on.WmClose(func() {
		a.saveSettings()
		a.wnd.Hwnd().DestroyWindow()
	})
	on.WmDestroy(func() {
		if a.pic != nil {
			a.pic.free()
		}
		if a.memDC != 0 {
			a.memDC.SelectObjectBmp(a.oldBmp)
			a.memBmp.DeleteObject()
			a.memDC.DeleteDC()
		}
	})
	on.Wm(co.WM_QUERYENDSESSION, func(_ ui.Wm) uintptr {
		a.saveSettings()
		return 1
	})
	on.WmInitMenuPopup(func(_ ui.WmInitMenuPopup) {
		enableItems(a.menu, a.path != "", cmdPrevious, cmdNext)
		a.menu.CheckMenuItemByCmd(a.cfg.StatusBar, cmdStatusBar)
	})
	on.WmDropFiles(func(p ui.WmDropFiles) {
		files, err := p.HDrop().DragQueryFile()
		p.HDrop().DragFinish()
		if err != nil || len(files) == 0 {
			return
		}
		procSetForegroundWindow.Call(uintptr(a.wnd.Hwnd()))
		a.open(files[0])
	})
	on.Wm(wmMouseWheel, func(p ui.Wm) uintptr {
		a.wheel += int(int16(p.WParam >> 16))
		for ; a.wheel >= 120; a.wheel -= 120 {
			a.step(-1)
		}
		for ; a.wheel <= -120; a.wheel += 120 {
			a.step(1)
		}
		return 0
	})
	on.WmGetMinMaxInfo(func(p ui.WmGetMinMaxInfo) {
		p.Info().PtMinTrackSize = win.POINT{X: int32(ui.DpiX(200)), Y: int32(ui.DpiY(120))}
	})
	for _, msg := range []co.WM{wmSettingChange, co.WM_SYSCOLORCHANGE, co.WM_THEMECHANGED} {
		on.Wm(msg, func(p ui.Wm) uintptr {
			if loadTheme() || p.Msg != wmSettingChange {
				a.applyTheme()
			}
			return a.wnd.Hwnd().DefWindowProc(p.Msg, p.WParam, p.LParam)
		})
	}
	a.menuBarEvents()

	commands := map[uint16]func(){
		cmdOpen:      a.openDialog,
		cmdExit:      func() { a.wnd.Hwnd().PostMessage(co.WM_CLOSE, 0, 0) },
		cmdPrevious:  func() { a.step(-1) },
		cmdNext:      func() { a.step(1) },
		cmdStatusBar: a.toggleStatusBar,
		cmdHelp:      func() { shellOpen(a.wnd.Hwnd(), repoURL+"#readme") },
		cmdUpdate:    a.checkForUpdates,
		cmdAbout:     func() { showAbout(a) },
	}
	for id, fn := range commands {
		on.WmCommandAccelMenu(id, fn)
	}
}

const wmStart = co.WM(wmUser + 100)

// ---- window ----

// menuLine is the height of the line between the menu bar and the picture
// in dark mode, at the top of the client area. In light mode Windows draws
// the lines under the menu bar.
func (a *App) menuLine() int32 {
	if ownBar {
		return 1
	}
	return 0
}

// viewRect is the part of the window for the picture.
func (a *App) viewRect() win.RECT {
	rc, _ := a.wnd.Hwnd().GetClientRect()
	rc.Top = a.menuLine()
	if a.cfg.StatusBar {
		sr, _ := a.sb.Hwnd().GetWindowRect()
		rc.Bottom -= sr.Bottom - sr.Top
	}
	rc.Bottom = max(rc.Bottom, rc.Top)
	return rc
}

// restoreWindow puts the window, which is still hidden, where it was.
func (a *App) restoreWindow() {
	h := a.wnd.Hwnd()
	wp, err := h.GetWindowPlacement()
	if err == nil && a.cfg.Width >= 200 && a.cfg.Height >= 120 {
		wp.RcNormalPosition = win.RECT{Left: int32(a.cfg.X), Top: int32(a.cfg.Y), Right: int32(a.cfg.X + a.cfg.Width), Bottom: int32(a.cfg.Y + a.cfg.Height)}
		wp.ShowCmd = co.SW_HIDE
		wp.SetLength()
		h.SetWindowPlacement(&wp) // moves it back on screen when needed
	}
}

// showCommand tells how the window appears: as it was closed, unless a
// shortcut asks for minimized or maximized.
func (a *App) showCommand() co.SW {
	show := co.SW_SHOWNORMAL
	if a.cfg.Maximized {
		show = co.SW_SHOWMAXIMIZED
	}
	var si syscall.StartupInfo
	if syscall.GetStartupInfo(&si) == nil && si.Flags&1 != 0 { // STARTF_USESHOWWINDOW
		switch co.SW(si.ShowWindow) {
		case co.SW_SHOWMINIMIZED, co.SW_SHOWMAXIMIZED, co.SW_MINIMIZE, co.SW_SHOWMINNOACTIVE:
			show = co.SW(si.ShowWindow)
		}
	}
	return show
}

func (a *App) saveSettings() {
	h := a.wnd.Hwnd()
	if wp, err := h.GetWindowPlacement(); err == nil {
		rc := wp.RcNormalPosition
		a.cfg.X, a.cfg.Y = int(rc.Left), int(rc.Top)
		a.cfg.Width, a.cfg.Height = int(rc.Right-rc.Left), int(rc.Bottom-rc.Top)
		a.cfg.Maximized = h.IsZoomed()
	}
	a.cfg.Save(a.cfgDir)
}

// update refreshes the title and the status bar, where they changed.
func (a *App) update() {
	title := appName
	if a.path != "" {
		title = filepath.Base(a.path) + " - " + appName
	}
	if title != a.title {
		a.title = title
		a.wnd.Hwnd().SetWindowText(title)
	}
	var place, size, zoom string
	if a.index >= 0 {
		place = fmt.Sprintf(" %d of %d", a.index+1, a.count)
	}
	if a.pic != nil {
		rc := a.viewRect()
		w, _ := photo.Fit(a.pic.w, a.pic.h, int(rc.Right-rc.Left), int(rc.Bottom-rc.Top))
		size = fmt.Sprintf(" %d x %d", a.pic.w, a.pic.h)
		zoom = fmt.Sprintf(" %d%%", (w*100+a.pic.w/2)/a.pic.w)
	}
	a.setStatus(place, size, zoom)
}

func (a *App) setStatus(parts ...string) {
	for i, text := range parts {
		if a.status[i] != text {
			a.status[i] = text
			// Not windigo's SetText: it panics when the status bar says no,
			// which Wine's does for every text.
			a.sb.Hwnd().SendMessage(co.SB_SETTEXT, win.WPARAM(i+1), win.LPARAM(unsafe.Pointer(utf16Ptr(text))))
		}
	}
}

// enableItems enables menu items, or greys them.
func enableItems(m win.HMENU, enable bool, ids ...uint16) {
	flags := uintptr(mfGrayed)
	if enable {
		flags = 0
	}
	for _, id := range ids {
		procEnableMenuItem.Call(uintptr(m), uintptr(id), flags)
	}
}

// ---- the picture ----

// redraw has the view drawn again.
func (a *App) redraw() {
	a.drawn = false
	a.wnd.Hwnd().InvalidateRect(nil, false)
}

func (a *App) paint() {
	var ps win.PAINTSTRUCT
	hdc, err := a.wnd.Hwnd().BeginPaint(&ps)
	if err != nil {
		return
	}
	defer a.wnd.Hwnd().EndPaint(&ps)
	rc := a.viewRect()
	if rc.Top > 0 { // the line between the menu bar and the picture
		line := win.RECT{Right: rc.Right, Bottom: rc.Top}
		fillRect(uintptr(hdc), &line, colors.barLine)
	}
	w, h := rc.Right-rc.Left, rc.Bottom-rc.Top
	if w <= 0 || h <= 0 {
		return
	}
	if a.memDC == 0 {
		a.memDC, _ = hdc.CreateCompatibleDC()
	}
	if a.memBmp == 0 || a.memW != w || a.memH != h {
		if a.memBmp != 0 {
			a.memDC.SelectObjectBmp(a.oldBmp)
			a.memBmp.DeleteObject()
		}
		a.memBmp, _ = hdc.CreateCompatibleBitmap(int(w), int(h))
		a.oldBmp, _ = a.memDC.SelectObjectBmp(a.memBmp)
		a.memW, a.memH, a.drawn = w, h, false
	}
	if !a.drawn {
		a.draw(w, h)
		a.drawn = true
	}
	hdc.BitBlt(win.POINT{X: rc.Left, Y: rc.Top}, win.SIZE{Cx: w, Cy: h}, a.memDC, win.POINT{}, co.ROP_SRCCOPY)
}

// draw draws the view of w by h: the picture in the middle, as large as
// fits, or else a line of text.
func (a *App) draw(w, h int32) {
	view := win.RECT{Right: w, Bottom: h}
	fillRect(uintptr(a.memDC), &view, colors.window)
	a.rough = false
	if a.pic == nil {
		a.drawMessage(view)
		return
	}
	fw, fh := photo.Fit(a.pic.w, a.pic.h, int(w), int(h))
	to := win.POINT{X: (w - int32(fw)) / 2, Y: (h - int32(fh)) / 2}
	// Halftone is the mode that makes a picture smaller well, by taking the
	// average of the pixels. It is too slow to keep up with a window that
	// is dragged to another size, so then pixels are skipped instead.
	mode := co.STRETCH_HALFTONE
	if a.sizing && fw != a.pic.w {
		mode, a.rough = co.STRETCH_COLORONCOLOR, true
	}
	a.memDC.SetStretchBltMode(mode)
	a.memDC.SetBrushOrgEx(win.POINT{}) // as halftone asks
	a.memDC.StretchBlt(to, win.SIZE{Cx: int32(fw), Cy: int32(fh)},
		a.pic.dc, win.POINT{}, win.SIZE{Cx: int32(a.pic.w), Cy: int32(a.pic.h)}, co.ROP_SRCCOPY)
}

// drawMessage draws the text in the middle of the view: grey for the hint,
// in the colour of text for the reason why a file is not shown.
func (a *App) drawMessage(view win.RECT) {
	hdc := uintptr(a.memDC)
	lf := messageFont()
	font := createFont(&lf)
	old, _, _ := procSelectObject.Call(hdc, font)
	color := colors.text
	if a.path == "" {
		color = colors.textDisabled
	}
	procSetBkMode.Call(hdc, 1) // TRANSPARENT
	procSetTextColor.Call(hdc, uintptr(color))
	margin := int32(ui.DpiX(16))
	rc := win.RECT{Left: margin, Right: max(margin, view.Right-margin), Bottom: view.Bottom}
	measure := rc
	height := drawText(hdc, a.msg, &measure, dtCenter|dtWordBreak|dtNoPrefix|dtCalcRect)
	rc.Top = max(0, (view.Bottom-height)/2)
	drawText(hdc, a.msg, &rc, dtCenter|dtWordBreak|dtNoPrefix)
	procSelectObject.Call(hdc, old)
	deleteObject(font)
}

// ---- commands ----

func (a *App) openDialog() {
	if path, ok := openFileDialog(a.wnd.Hwnd(), a.path, a.exts); ok {
		a.open(path)
	}
}

// open shows a picture file.
func (a *App) open(path string) {
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}
	a.show(path, photo.List(filepath.Dir(path), a.exts))
}

// step goes to the next picture in the folder of the one that is shown,
// or to the previous one. The folder is read again each time, so files
// that came or went are no surprise.
func (a *App) step(delta int) {
	if a.path == "" {
		return
	}
	dir, name := filepath.Split(a.path)
	names := photo.List(dir, a.exts)
	if next := photo.Step(names, name, delta); next != "" && next != name {
		a.show(filepath.Join(dir, next), names)
	}
}

// show shows a picture file, or the reason why it cannot be shown. names
// are the pictures in its folder.
func (a *App) show(path string, names []string) {
	restore := waitCursor()
	pic, err := loadPicture(path)
	restore()
	if a.pic != nil {
		a.pic.free()
	}
	a.path, a.pic, a.msg = path, pic, ""
	if err != nil {
		a.msg = "Cannot show " + filepath.Base(path) + ".\n\n" + reason(path, err)
	}
	a.index, a.count = -1, len(names)
	if i, found := photo.Index(names, filepath.Base(path)); found {
		a.index = i
	}
	a.redraw()
	a.update()
}

// reason tells why a file cannot be shown.
func reason(path string, err error) string {
	if _, statErr := os.Stat(path); statErr != nil {
		if pe, ok := statErr.(*os.PathError); ok {
			return pe.Err.Error()
		}
		return statErr.Error()
	}
	if err == errTooLarge {
		return err.Error()
	}
	return "It is not a picture that Windows can decode."
}

func (a *App) toggleStatusBar() {
	a.cfg.StatusBar = !a.cfg.StatusBar
	show := co.SW_HIDE
	if a.cfg.StatusBar {
		show = co.SW_SHOW
	}
	a.sb.Hwnd().ShowWindow(show)
	a.redraw()
	a.update()
}
