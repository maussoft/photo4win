//go:build windows

package ui

import (
	"time"

	"github.com/rodrigocfd/windigo/co"
	"github.com/rodrigocfd/windigo/ui"
	"github.com/rodrigocfd/windigo/win"
)

// The tip is the line of text that tells how to leave full screen. It is
// shown over the picture for a few seconds and then fades away.

const (
	tipText  = "Press Escape to exit full screen mode"
	tipHold  = 3 * time.Second        // how long it is there
	tipFade  = 600 * time.Millisecond // how long fading away takes
	tipFrame = 30                     // milliseconds between two steps of that
	timerTip = 1

	tipBack = 0x00333333
	tipFore = 0x00FFFFFF
)

type tip struct {
	alpha  float64 // 1 when it is fully there, 0 when it is not shown
	fading bool
	since  time.Time // when the fading started

	// A bitmap of the size of the tip, twice: at the top what the view has
	// at its place, below that the same with the tip over it.
	dc       win.HDC
	bmp, old win.HBITMAP
	rc       win.RECT // its place in the view
}

func (a *App) showTip() {
	a.tip.alpha, a.tip.fading = 1, false
	a.wnd.Hwnd().SetTimer(timerTip, int(tipHold/time.Millisecond))
}

func (a *App) hideTip() {
	a.wnd.Hwnd().KillTimer(timerTip)
	a.tip.alpha = 0
}

// fadeTip is the timer: first when the tip was there long enough, then for
// each step of the fading.
func (a *App) fadeTip() {
	t := &a.tip
	h := a.wnd.Hwnd()
	if !t.fading {
		t.fading, t.since = true, time.Now()
		h.SetTimer(timerTip, tipFrame)
		return
	}
	t.alpha = 1 - float64(time.Since(t.since))/float64(tipFade)
	if t.alpha <= 0 {
		a.hideTip()
	}
	if t.dc == 0 { // it was never painted
		return
	}
	view := a.viewRect()
	rc := win.RECT{Left: view.Left + t.rc.Left, Top: view.Top + t.rc.Top, Right: view.Left + t.rc.Right, Bottom: view.Top + t.rc.Bottom}
	h.InvalidateRect(&rc, false)
}

// blendTip puts the tip in the view of w by h that was drawn, as far as it
// has not faded, or takes it away again.
func (a *App) blendTip(w, h int32) {
	t := &a.tip
	if t.alpha > 0 && t.dc == 0 {
		a.makeTip(w, h)
	}
	if t.dc == 0 {
		return
	}
	at := win.POINT{X: t.rc.Left, Y: t.rc.Top}
	size := win.SIZE{Cx: t.rc.Right - t.rc.Left, Cy: t.rc.Bottom - t.rc.Top}
	a.memDC.BitBlt(at, size, t.dc, win.POINT{}, co.ROP_SRCCOPY) // the view as it was
	if t.alpha <= 0 {
		a.freeTip()
		return
	}
	alphaBlend(a.memDC, at, size, t.dc, win.POINT{Y: size.Cy}, byte(min(t.alpha, 1)*255))
}

// makeTip measures the tip, keeps what the view of w by h has at its place
// and draws it.
func (a *App) makeTip(w, h int32) {
	t := &a.tip
	lf := messageFont()
	lf.Height = lf.Height * 3 / 2
	font := createFont(&lf)
	defer deleteObject(font)

	oldFont, _, _ := procSelectObject.Call(uintptr(a.memDC), font)
	var text win.RECT
	drawText(uintptr(a.memDC), tipText, &text, dtSingleLine|dtNoPrefix|dtCalcRect)
	procSelectObject.Call(uintptr(a.memDC), oldFont)

	cx := min(w, text.Right+2*int32(ui.DpiX(24)))
	cy := min(h, text.Bottom+2*int32(ui.DpiY(12)))
	if cx <= 0 || cy <= 0 {
		return
	}
	left, top := (w-cx)/2, min(int32(ui.DpiY(48)), h-cy)
	t.rc = win.RECT{Left: left, Top: top, Right: left + cx, Bottom: top + cy}

	dc, err := a.memDC.CreateCompatibleDC()
	if err != nil {
		return
	}
	bmp, err := a.memDC.CreateCompatibleBitmap(int(cx), int(2*cy))
	if err != nil {
		dc.DeleteDC()
		return
	}
	t.dc, t.bmp = dc, bmp
	t.old, _ = dc.SelectObjectBmp(bmp)
	size := win.SIZE{Cx: cx, Cy: cy}
	dc.BitBlt(win.POINT{}, size, a.memDC, win.POINT{X: left, Y: top}, co.ROP_SRCCOPY)
	dc.BitBlt(win.POINT{Y: cy}, size, a.memDC, win.POINT{X: left, Y: top}, co.ROP_SRCCOPY)

	hdc := uintptr(dc)
	noPen, _ := win.GetStockObject(co.STOCK_NULL_PEN)
	oldPen, _, _ := procSelectObject.Call(hdc, uintptr(noPen))
	oldBrush, _, _ := procSelectObject.Call(hdc, solidBrush(tipBack))
	round := int32(ui.DpiX(16))
	dc.RoundRect(win.RECT{Top: cy, Right: cx + 1, Bottom: 2*cy + 1}, win.SIZE{Cx: round, Cy: round})
	oldFont, _, _ = procSelectObject.Call(hdc, font)
	procSetBkMode.Call(hdc, 1) // TRANSPARENT
	procSetTextColor.Call(hdc, tipFore)
	box := win.RECT{Top: cy, Right: cx, Bottom: 2 * cy}
	drawText(hdc, tipText, &box, dtCenter|dtVCenter|dtSingleLine|dtNoPrefix)
	procSelectObject.Call(hdc, oldFont)
	procSelectObject.Call(hdc, oldBrush)
	procSelectObject.Call(hdc, oldPen)
}

func (a *App) freeTip() {
	t := &a.tip
	if t.dc != 0 {
		t.dc.SelectObjectBmp(t.old)
		t.bmp.DeleteObject()
		t.dc.DeleteDC()
		t.dc, t.bmp, t.old = 0, 0, 0
	}
}
