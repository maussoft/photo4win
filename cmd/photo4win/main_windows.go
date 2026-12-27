// Command photo4win is the most basic photo viewer for Windows.
package main

import (
	"fmt"
	"os"
	"runtime"
	"runtime/debug"
	"strings"

	"github.com/maussoft/photo4win/internal/diag"
	"github.com/maussoft/photo4win/internal/ui"
	"github.com/maussoft/photo4win/internal/update"
	"github.com/rodrigocfd/windigo/co"
	wui "github.com/rodrigocfd/windigo/ui"
	"github.com/rodrigocfd/windigo/win"
)

// version is set at build time by release.sh (-ldflags -X main.version=...).
var version = "dev"

func main() {
	runtime.LockOSThread() // the Win32 GUI is single-threaded
	diag.Start("photo4win", version, update.Verify)

	defer func() {
		if r := recover(); r != nil {
			diag.Crash(r, debug.Stack())
			wui.MsgError(nil, "photo4win", "photo4win crashed", fmt.Sprintf("%v\n\n%s", r, debug.Stack()))
			os.Exit(2)
		}
	}()

	// COM is needed for the file dialog and for decoding the pictures.
	win.CoInitializeEx(co.COINIT_APARTMENTTHREADED | co.COINIT_DISABLE_OLE1DDE)
	defer win.CoUninitialize()

	// "photo4win my photo.jpg" works without quotes.
	opts := ui.Options{Path: strings.Join(os.Args[1:], " ")}
	switch strings.ToLower(opts.Path) {
	case "--demo", "/demo":
		opts = ui.Options{Demo: true}
	}
	diag.Exit(ui.Run(version, opts))
}
