//go:build windows

package ui

import "github.com/maussoft/photo4win/internal/photo"

// With --demo photo4win opens with a picture that is made up, to make a
// screenshot without a photo of the user. The settings of the user are not
// read, and nothing is saved.

func (a *App) showDemo() {
	pic, err := newPicture(2400, 1500)
	if err != nil {
		return
	}
	photo.Landscape(pic.pix, pic.w, pic.h)
	if a.pic != nil {
		a.pic.free()
	}
	// There is no such file, so there is no next picture either.
	a.path, a.pic, a.msg = `C:\Pictures\Mountains at sunrise.jpg`, pic, ""
	a.index, a.count = 6, 24
	a.center()
	a.redraw()
	a.update()
}
