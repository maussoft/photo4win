//go:build windows

package ui

import "fmt"

// The slide show goes to the next picture by itself, each time after the
// seconds that were chosen in View, Slide Show. It is off when the program
// starts.

// slideSeconds are the choices: how long a picture is shown, 0 for Off.
var slideSeconds = [...]int{0, 1, 2, 3, 5, 10, 15, 20, 30, 60}

const (
	// cmdSlideShow is the command of the first choice, the others follow.
	cmdSlideShow uint16 = 0x9100
	timerSlide          = 2
)

// slideItems are the items of the Slide Show menu.
func slideItems() []any {
	var items []any
	for i, s := range slideSeconds {
		text := "&Off"
		switch {
		case s == 1:
			text = "&1 Second"
		case s > 1 && s < 10:
			text = fmt.Sprintf("&%d Seconds", s)
		case s >= 10:
			text = fmt.Sprintf("%d Seconds", s)
		}
		items = append(items, cmdSlideShow+uint16(i), text)
		if i == 0 {
			items = append(items, nil)
		}
	}
	return items
}

func (a *App) setSlideShow(choice int) {
	a.slide = choice
	// A slide show is watched without touching the mouse or the keyboard,
	// which is not to turn the screen off.
	state := uintptr(0x80000000) // ES_CONTINUOUS
	if slideSeconds[choice] > 0 {
		state |= 0x00000002 // ES_DISPLAY_REQUIRED
	}
	procSetThreadExecutionState.Call(state)
	a.timeSlide()
}

// timeSlide starts the time of the picture that is shown. So a picture
// that was asked with a key gets its full time as well.
func (a *App) timeSlide() {
	h := a.wnd.Hwnd()
	if s := slideSeconds[a.slide]; s > 0 {
		h.SetTimer(timerSlide, s*1000)
	} else {
		h.KillTimer(timerSlide)
	}
}

// nextSlide is the timer of the slide show.
func (a *App) nextSlide() {
	// Not behind a dialog or a menu, and not while the picture is held with
	// the mouse.
	if enabled, _, _ := procIsWindowEnabled.Call(uintptr(a.wnd.Hwnd())); enabled == 0 || a.inMenu || a.drag {
		return
	}
	a.sliding = true
	a.step(1)
	a.sliding = false
}
