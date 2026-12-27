//go:build windows

package ui

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"github.com/maussoft/photo4win/internal/config"
	"github.com/maussoft/photo4win/internal/diag"
	"github.com/maussoft/photo4win/internal/photo"
	"github.com/rodrigocfd/windigo/co"
	"github.com/rodrigocfd/windigo/ui"
	"github.com/rodrigocfd/windigo/win"
)

const (
	appName = "photo4win"
	repoURL = "https://github.com/maussoft/photo4win"
	author  = "Maussoft B.V."
	iconId  = 1 // RT_GROUP_ICON "#1" in winres/winres.json

	hint = "Drop a picture or a folder here, or open a picture with Ctrl+O."
)

// Menu and accelerator commands.
const (
	cmdOpen uint16 = 0x9000 + iota
	cmdExit
	cmdPrevious
	cmdNext
	cmdZoomIn
	cmdZoomOut
	cmdZoomReset
	cmdDownscale
	cmdUpscale
	cmdRotateLeft
	cmdRotateRight
	cmdFullScreen
	cmdWindow // Esc: back from full screen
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
	view    win.HMENU // the View menu, which a right click shows as well
	slides  win.HMENU // View, Slide Show
	cfg     *config.Settings
	cfgDir  string
	demo    bool // a made-up picture, and no settings are kept
	version string

	path  string   // the file that is shown, empty when there is none
	pic   *picture // nil when there is no file, or when it cannot be shown
	msg   string   // what is shown without a picture
	exts  []string // the extensions of pictures
	index int      // the place of the file among the pictures of its folder
	count int      // the number of pictures in the folder
	wheel int      // mouse wheel movement that is not used yet

	tilt   int       // the same of the wheel to the left and the right
	tilted time.Time // when that last turned the picture

	// How the picture is placed in the view.
	shrink bool      // View, Downscale to Fit: made smaller when it does not fit
	grow   bool      // View, Upscale to Fit: made larger when it leaves room
	zoom   float64   // the zoom that was asked with Ctrl and the wheel, or 0
	cx, cy float64   // the point of the picture in the middle of the view
	drag   bool      // the mouse is moving the picture
	dragAt win.POINT // where the mouse was

	slide   int  // View, Slide Show: which of slideSeconds
	sliding bool // the slide show is going to the next picture
	inMenu  bool // a menu is open, for which the slide show waits

	full  bool                // the window is the whole screen
	place win.WINDOWPLACEMENT // where it was before that
	tip   tip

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

// Options are the arguments of the program.
type Options struct {
	Path string // the picture or the folder to open, or empty
	Demo bool   // open with a picture that is made up, and keep no settings
}

// Run shows the main window, with the picture of the options when there is
// one, and returns the exit code.
func Run(version string, opts Options) int {
	a := &App{version: version, demo: opts.Demo, msg: hint, index: -1, shrink: true}
	if a.demo {
		a.cfg = config.Default()
	} else {
		a.cfgDir, _ = config.Dir()
		a.cfg = config.Load(a.cfgDir)
	}
	a.exts = pictureExts()
	initTheme()

	a.menu, a.view, a.slides = buildMenu()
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

	a.events(opts.Path)
	return a.wnd.RunAsMain()
}

// buildMenu makes the menu bar, and returns the View menu and its Slide
// Show menu with it.
func buildMenu() (bar, view, slides win.HMENU) {
	bar, _ = win.CreateMenu()
	popup := func(title string, items ...any) win.HMENU {
		m, _ := win.CreatePopupMenu()
		for i := 0; i < len(items); i++ {
			switch v := items[i].(type) {
			case uint16:
				i++
				appendMenu(m, mfString, uintptr(v), items[i].(string))
			case win.HMENU:
				i++
				appendMenu(m, mfPopup, uintptr(v), items[i].(string))
			default:
				appendMenu(m, mfSeparator, 0, "")
			}
		}
		if title != "" {
			appendMenu(bar, mfPopup, uintptr(m), title)
		}
		return m
	}
	popup("&File",
		cmdOpen, "&Open...\tCtrl+O",
		nil,
		cmdExit, "E&xit")
	zoom := popup("",
		cmdZoomIn, "Zoom &In\tCtrl+Plus",
		cmdZoomOut, "Zoom &Out\tCtrl+Minus",
		cmdZoomReset, "&Restore Default Zoom\tCtrl+0")
	slides = popup("", slideItems()...)
	view = popup("&View",
		cmdPrevious, "&Previous\tLeft",
		cmdNext, "&Next\tRight",
		nil,
		zoom, "&Zoom",
		cmdDownscale, "&Downscale to Fit",
		cmdUpscale, "&Upscale to Fit",
		nil,
		cmdRotateLeft, "Rotate &Left\tCtrl+Left",
		cmdRotateRight, "Rotate &Right\tCtrl+Right",
		nil,
		cmdFullScreen, "&Full Screen\tF11",
		slides, "Sl&ide Show",
		nil,
		cmdStatusBar, "&Status Bar")
	popup("&Help",
		cmdHelp, "View &Help",
		cmdUpdate, "Check for &Updates...",
		nil,
		cmdAbout, "&About "+appName)
	return bar, view, slides
}

func accelerators() win.HACCEL {
	const ctrl = co.ACCELF_VIRTKEY | co.ACCELF_CONTROL
	h, _ := win.CreateAcceleratorTable(
		win.ACCEL{FVirt: ctrl, Key: co.VK('O'), Cmd: cmdOpen},
		win.ACCEL{FVirt: ctrl, Key: co.VK('W'), Cmd: cmdExit},
		win.ACCEL{FVirt: co.ACCELF_VIRTKEY, Key: co.VK_LEFT, Cmd: cmdPrevious},
		win.ACCEL{FVirt: co.ACCELF_VIRTKEY, Key: co.VK_RIGHT, Cmd: cmdNext},
		win.ACCEL{FVirt: ctrl, Key: co.VK_OEM_PLUS, Cmd: cmdZoomIn},
		win.ACCEL{FVirt: ctrl | co.ACCELF_SHIFT, Key: co.VK_OEM_PLUS, Cmd: cmdZoomIn},
		win.ACCEL{FVirt: ctrl, Key: co.VK_ADD, Cmd: cmdZoomIn},
		win.ACCEL{FVirt: ctrl, Key: co.VK_OEM_MINUS, Cmd: cmdZoomOut},
		win.ACCEL{FVirt: ctrl, Key: co.VK_SUBTRACT, Cmd: cmdZoomOut},
		win.ACCEL{FVirt: ctrl, Key: co.VK('0'), Cmd: cmdZoomReset},
		win.ACCEL{FVirt: ctrl, Key: co.VK_NUMPAD0, Cmd: cmdZoomReset},
		win.ACCEL{FVirt: ctrl, Key: co.VK_LEFT, Cmd: cmdRotateLeft},
		win.ACCEL{FVirt: ctrl, Key: co.VK_RIGHT, Cmd: cmdRotateRight},
		win.ACCEL{FVirt: co.ACCELF_VIRTKEY, Key: co.VK_F11, Cmd: cmdFullScreen},
		win.ACCEL{FVirt: co.ACCELF_VIRTKEY, Key: co.VK_ESCAPE, Cmd: cmdWindow},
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
		if a.demo {
			a.showDemo()
		} else if path != "" {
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
		a.freeTip()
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
		enableItems(a.menu, a.pic != nil, cmdZoomIn, cmdZoomOut, cmdRotateLeft, cmdRotateRight)
		enableItems(a.menu, a.zoom != 0, cmdZoomReset)
		a.menu.CheckMenuItemByCmd(a.shrink, cmdDownscale)
		a.menu.CheckMenuItemByCmd(a.grow, cmdUpscale)
		a.menu.CheckMenuItemByCmd(a.full, cmdFullScreen)
		procCheckMenuRadioItem.Call(uintptr(a.slides), uintptr(cmdSlideShow),
			uintptr(cmdSlideShow)+uintptr(len(slideSeconds)-1), uintptr(cmdSlideShow)+uintptr(a.slide), 0) // MF_BYCOMMAND
		a.menu.CheckMenuItemByCmd(a.cfg.StatusBar, cmdStatusBar)
		enableItems(a.menu, !a.full, cmdStatusBar)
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
		turned := int(int16(p.WParam >> 16))
		if p.WParam&mkControl != 0 {
			at := pointOf(p.LParam) // on the screen
			a.wnd.Hwnd().ScreenToClientPt(&at)
			a.zoomBy(float64(turned)/120, &at)
			return 0
		}
		a.wheel += turned
		for ; a.wheel >= 120; a.wheel -= 120 {
			a.step(-1)
		}
		for ; a.wheel <= -120; a.wheel += 120 {
			a.step(1)
		}
		return 0
	})
	// Tilting the wheel turns the picture. A wheel that is held to a side
	// keeps saying so, which is not to make the picture spin.
	on.Wm(wmMouseHWheel, func(p ui.Wm) uintptr {
		a.tilt += int(int16(p.WParam >> 16))
		if a.tilt <= -120 || a.tilt >= 120 {
			if right := a.tilt > 0; time.Since(a.tilted) > tiltPause {
				a.rotate(right)
				a.tilted = time.Now()
			}
			a.tilt = 0
		}
		return 0
	})
	// A right click in the view shows the View menu, which is the only way
	// to it with the mouse in full screen.
	on.Wm(co.WM_CONTEXTMENU, func(p ui.Wm) uintptr {
		h := a.wnd.Hwnd()
		rc := a.viewRect()
		at := pointOf(p.LParam)       // on the screen
		if at.X == -1 && at.Y == -1 { // asked with the keyboard
			at = win.POINT{X: (rc.Left + rc.Right) / 2, Y: (rc.Top + rc.Bottom) / 2}
			h.ClientToScreenPt(&at)
		} else if in := at; h.ScreenToClientPt(&in) != nil || !inRect(rc, in) {
			return h.DefWindowProc(p.Msg, p.WParam, p.LParam)
		}
		a.view.TrackPopupMenu(co.TPM_RIGHTBUTTON, int(at.X), int(at.Y), h)
		return 0
	})
	// Dragging moves a picture that is larger than the view.
	on.WmLButtonDown(func(p ui.WmMouse) {
		if a.pic != nil {
			a.drag, a.dragAt = true, pointOf(p.Raw.LParam)
			a.wnd.Hwnd().SetCapture()
		}
	})
	on.WmMouseMove(func(p ui.WmMouse) {
		if a.drag {
			at := pointOf(p.Raw.LParam)
			a.move(at.X-a.dragAt.X, at.Y-a.dragAt.Y)
			a.dragAt = at
		}
	})
	on.WmLButtonUp(func(_ ui.WmMouse) {
		if a.drag {
			win.ReleaseCapture() // which ends it, below
		}
	})
	on.WmCaptureChanged(func(_ ui.WmCaptureChanged) {
		a.drag = false
		if a.rough {
			a.redraw()
		}
	})
	on.WmTimer(timerTip, a.fadeTip)
	on.WmTimer(timerSlide, a.nextSlide)
	on.Wm(co.WM_ENTERMENULOOP, func(_ ui.Wm) uintptr {
		a.inMenu = true
		return 0
	})
	on.Wm(co.WM_EXITMENULOOP, func(_ ui.Wm) uintptr {
		a.inMenu = false
		a.timeSlide()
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
		cmdZoomIn:    func() { a.zoomBy(1, nil) },
		cmdZoomOut:   func() { a.zoomBy(-1, nil) },
		cmdZoomReset: a.resetZoom,
		cmdDownscale: func() {
			a.shrink = !a.shrink
			a.resetZoom()
		},
		cmdUpscale: func() {
			a.grow = !a.grow
			a.resetZoom()
		},
		cmdRotateLeft:  func() { a.rotate(false) },
		cmdRotateRight: func() { a.rotate(true) },
		cmdFullScreen:  func() { a.setFullScreen(!a.full) },
		cmdWindow:      func() { a.setFullScreen(false) },
		cmdStatusBar:   a.toggleStatusBar,
		cmdHelp:        func() { shellOpen(a.wnd.Hwnd(), repoURL+"#readme") },
		cmdUpdate:      a.checkForUpdates,
		cmdAbout:       func() { showAbout(a) },
	}
	for id, fn := range commands {
		on.WmCommandAccelMenu(id, fn)
	}
	for i := range slideSeconds {
		on.WmCommandAccelMenu(cmdSlideShow+uint16(i), func() { a.setSlideShow(i) })
	}
}

const wmStart = co.WM(wmUser + 100)

// tiltPause is the least time between two turns by tilting the wheel.
const tiltPause = 300 * time.Millisecond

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
	if a.full {
		return rc
	}
	rc.Top = a.menuLine()
	if a.cfg.StatusBar {
		sr, _ := a.sb.Hwnd().GetWindowRect()
		rc.Bottom -= sr.Bottom - sr.Top
	}
	rc.Bottom = max(rc.Bottom, rc.Top)
	return rc
}

// viewSize is the size of that part.
func (a *App) viewSize() (int, int) {
	rc := a.viewRect()
	return int(rc.Right - rc.Left), int(rc.Bottom - rc.Top)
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
	if a.demo {
		return
	}
	h := a.wnd.Hwnd()
	wp, err := h.GetWindowPlacement()
	maximized := h.IsZoomed()
	if a.full { // as it was before
		wp, err, maximized = a.place, nil, a.place.ShowCmd == co.SW_SHOWMAXIMIZED
	}
	if err == nil {
		rc := wp.RcNormalPosition
		a.cfg.X, a.cfg.Y = int(rc.Left), int(rc.Top)
		a.cfg.Width, a.cfg.Height = int(rc.Right-rc.Left), int(rc.Bottom-rc.Top)
		a.cfg.Maximized = maximized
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
		size = fmt.Sprintf(" %d x %d", a.pic.w, a.pic.h)
		zoom = fmt.Sprintf(" %d%%", int(math.Round(a.scale(a.viewSize())*100)))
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
		a.freeTip() // what it kept of the view is no more
	}
	a.blendTip(w, h)
	hdc.BitBlt(win.POINT{X: rc.Left, Y: rc.Top}, win.SIZE{Cx: w, Cy: h}, a.memDC, win.POINT{}, co.ROP_SRCCOPY)
}

// The view is black behind the picture, in the light mode as well, with its
// lines of text light.
const (
	viewBack = 0x00000000
	viewText = 0x00FFFFFF
	viewHint = 0x00808080
)

// scale returns the zoom at which the picture is shown in a view of w by h:
// the one that was asked, or else the one of View, Downscale and Upscale.
func (a *App) scale(w, h int) float64 {
	if a.zoom != 0 {
		return a.zoom
	}
	return photo.Scale(a.pic.w, a.pic.h, w, h, a.shrink, a.grow)
}

// draw draws the view of w by h: the picture, or else a line of text. Of a
// picture that is larger than the view only the part that is seen is drawn.
func (a *App) draw(w, h int32) {
	view := win.RECT{Right: w, Bottom: h}
	fillRect(uintptr(a.memDC), &view, viewBack)
	a.rough = false
	if a.pic == nil {
		a.drawMessage(view)
		return
	}
	zoom := a.scale(int(w), int(h))
	sx, sw, dx, dw := photo.Visible(a.pic.w, int(w), zoom, a.cx)
	sy, sh, dy, dh := photo.Visible(a.pic.h, int(h), zoom, a.cy)
	// Halftone is the mode that makes a picture smaller well, by taking the
	// average of the pixels. It is too slow to keep up with a window that
	// is dragged to another size or a picture that is moved, so then pixels
	// are skipped instead.
	mode := co.STRETCH_HALFTONE
	if (a.sizing || a.drag) && (dw != sw || dh != sh) {
		mode, a.rough = co.STRETCH_COLORONCOLOR, true
	}
	a.memDC.SetStretchBltMode(mode)
	a.memDC.SetBrushOrgEx(win.POINT{}) // as halftone asks
	a.memDC.StretchBlt(win.POINT{X: int32(dx), Y: int32(dy)}, win.SIZE{Cx: int32(dw), Cy: int32(dh)},
		a.pic.dc, win.POINT{X: int32(sx), Y: int32(sy)}, win.SIZE{Cx: int32(sw), Cy: int32(sh)}, co.ROP_SRCCOPY)
}

// drawMessage draws the text in the middle of the view: grey for the hint,
// in the colour of text for the reason why nothing else is shown.
func (a *App) drawMessage(view win.RECT) {
	hdc := uintptr(a.memDC)
	lf := messageFont()
	font := createFont(&lf)
	old, _, _ := procSelectObject.Call(hdc, font)
	color := uint32(viewText)
	if a.msg == hint {
		color = viewHint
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

// open shows a picture file, or the first picture of a folder.
func (a *App) open(path string) {
	// A quote is left behind by a folder that was named with a backslash
	// at its end on the command line.
	path = strings.Trim(path, `"`)
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}
	if info, err := os.Stat(path); err == nil && info.IsDir() {
		names := photo.List(path, a.exts)
		if len(names) == 0 {
			a.clear("No pictures were found in " + path + ".")
			return
		}
		a.show(filepath.Join(path, names[0]), names)
		return
	}
	a.show(path, photo.List(filepath.Dir(path), a.exts))
}

// clear shows a line of text and no picture.
func (a *App) clear(msg string) {
	if a.pic != nil {
		a.pic.free()
	}
	a.path, a.pic, a.msg = "", nil, msg
	a.index, a.count = -1, 0
	a.center()
	a.redraw()
	a.update()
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
	restore := func() {}
	if !a.sliding { // no hourglass at every picture of a slide show
		restore = waitCursor()
	}
	logged := diag.File("open", path)
	pic, err := loadPicture(path)
	logged(err)
	restore()
	if a.pic != nil {
		a.pic.free()
	}
	a.path, a.pic, a.msg = path, pic, ""
	a.center()
	if err != nil {
		a.msg = "Cannot show " + filepath.Base(path) + ".\n\n" + reason(path, err)
	}
	a.index, a.count = -1, len(names)
	if i, found := photo.Index(names, filepath.Base(path)); found {
		a.index = i
	}
	a.redraw()
	a.update()
	a.timeSlide()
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

// center puts the picture back in the middle, at the zoom it starts with.
func (a *App) center() {
	a.zoom = 0
	if a.pic != nil {
		a.cx, a.cy = float64(a.pic.w)/2, float64(a.pic.h)/2
	}
}

func (a *App) resetZoom() {
	a.center()
	a.redraw()
	a.update()
}

// rotate turns the picture a quarter as it is shown. The file stays as it
// is, so the next time it is shown it is as before.
func (a *App) rotate(right bool) {
	if a.pic == nil {
		return
	}
	restore := waitCursor()
	a.pic = a.pic.turned(right)
	restore()
	a.resetZoom()
}

// zoomBy makes the picture larger (steps above zero) or smaller, around a
// point of the window: where the mouse is, or else the middle of the view.
// It does not get smaller than what fits or what it starts with. At that
// last zoom the picture follows the size of the window again.
func (a *App) zoomBy(steps float64, at *win.POINT) {
	w, h := a.viewSize()
	if a.pic == nil || w <= 0 || h <= 0 {
		return
	}
	x, y := float64(w)/2, float64(h)/2
	if at != nil {
		rc := a.viewRect()
		x, y = float64(at.X-rc.Left), float64(at.Y-rc.Top)
	}
	start := photo.Scale(a.pic.w, a.pic.h, w, h, a.shrink, a.grow)
	fits := photo.Scale(a.pic.w, a.pic.h, w, h, true, false)
	from := a.scale(w, h)
	to := photo.ZoomStep(from, steps, min(fits, from), max(photo.MaxZoom, start), 1, start)
	if to == from {
		return
	}
	a.cx = photo.Rezoom(a.pic.w, w, from, a.cx, x, to)
	a.cy = photo.Rezoom(a.pic.h, h, from, a.cy, y, to)
	if a.zoom = to; to == start {
		a.zoom = 0
	}
	a.redraw()
	a.update()
}

// move moves the picture in the view by so many pixels, as far as it goes.
func (a *App) move(dx, dy int32) {
	w, h := a.viewSize()
	if a.pic == nil || w <= 0 || h <= 0 {
		return
	}
	zoom := a.scale(w, h)
	cx := photo.Middle(a.pic.w, w, zoom, photo.Middle(a.pic.w, w, zoom, a.cx)-float64(dx)/zoom)
	cy := photo.Middle(a.pic.h, h, zoom, photo.Middle(a.pic.h, h, zoom, a.cy)-float64(dy)/zoom)
	if cx != a.cx || cy != a.cy {
		a.cx, a.cy = cx, cy
		a.redraw()
	}
}

// setFullScreen shows the picture on the whole screen, on black and with
// nothing around it, or puts the window back as it was.
func (a *App) setFullScreen(full bool) {
	if full == a.full {
		return
	}
	h := a.wnd.Hwnd()
	style, _ := h.GetWindowLongPtr(co.GWLP_STYLE)
	if full {
		wp, err := h.GetWindowPlacement()
		mi, errMon := h.MonitorFromWindow(co.MONITOR_DEFAULTTONEAREST).GetMonitorInfo()
		if err != nil || errMon != nil {
			return
		}
		a.full, a.place = true, wp
		h.SetMenu(0)
		a.sb.Hwnd().ShowWindow(co.SW_HIDE)
		// Not maximized either: that comes back with the placement.
		h.SetWindowLongPtr(co.GWLP_STYLE, style&^uintptr(co.WS_OVERLAPPEDWINDOW|co.WS_MAXIMIZE))
		rc := mi.RcMonitor
		h.SetWindowPos(0, win.POINT{X: rc.Left, Y: rc.Top}, win.SIZE{Cx: rc.Right - rc.Left, Cy: rc.Bottom - rc.Top},
			co.SWP_NOOWNERZORDER|co.SWP_FRAMECHANGED)
		a.showTip()
	} else {
		a.full = false
		a.hideTip()
		h.SetWindowLongPtr(co.GWLP_STYLE, style|uintptr(co.WS_OVERLAPPEDWINDOW))
		h.SetMenu(a.menu)
		if a.cfg.StatusBar {
			a.sb.Hwnd().ShowWindow(co.SW_SHOW)
		}
		a.place.SetLength()
		h.SetWindowPlacement(&a.place)
		h.SetWindowPos(0, win.POINT{}, win.SIZE{},
			co.SWP_NOMOVE|co.SWP_NOSIZE|co.SWP_NOZORDER|co.SWP_NOOWNERZORDER|co.SWP_FRAMECHANGED)
	}
	a.redraw()
	a.update()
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
