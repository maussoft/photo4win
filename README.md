# photo4win

The most basic photo viewer for Windows: it shows a picture as large as fits
in the window and goes to the next one with the arrow keys. It zooms,
rotates, shows a picture on the whole screen and plays a slide show, and that
is about all. There is no library, no editing, no account and no AI, and
nothing is sent anywhere.
Written in Go with [Windigo](https://github.com/rodrigocfd/windigo), as a
sibling of [note4win](https://github.com/maussoft/note4win).

The pictures are decoded by Windows itself (the Windows Imaging Component),
so photo4win shows every kind of picture that Windows has a codec for: JPEG,
PNG, GIF, BMP, TIFF and ICO out of the box, and HEIC, WebP, AVIF and camera
raw files when their extensions from the Microsoft Store are installed.

![photo4win](screenshot1.png)

## Features

- Open a picture with File, Open, by dropping it on the window or with
  `photo4win file`.
- A folder can be dropped on the window too, or named as `photo4win folder`.
  Its first picture is shown. The folders inside it are not looked in, and a
  folder without pictures gives a line of text that says so.
- View, Previous and Next (Left and Right, or the mouse wheel) go through
  the pictures in the folder of the one that is shown, in the order of
  Explorer: `img9.jpg` comes before `img10.jpg`. After the last picture comes
  the first one again. The folder is read again at each step, so pictures
  that were added or deleted in the meantime are no problem.
- The picture is shown in the middle of the window, on black, made smaller
  when it does not fit and never made larger than it is. View, Downscale to
  Fit and Upscale to Fit change that: without the first a large picture is
  shown as large as it is, with the second a small picture fills the window.
  These two are not remembered, every start is as described first.
- Ctrl with the mouse wheel zooms in and out at the mouse, a quarter per
  step up to 1600% and with a stop at 100%. Ctrl+Plus and Ctrl+Minus do the
  same at the middle of the window and Ctrl+0 goes back. A picture that is
  larger than the window is moved by dragging it. The next picture starts
  without zoom again.
- View, Rotate Left and Rotate Right (Ctrl+Left and Ctrl+Right, or tilting
  the mouse wheel) turn the picture a quarter as it is shown. The file is
  not changed, so the next time the picture is as before.
- View, Full Screen (F11) shows the picture on the whole screen.
  Esc or F11 again goes back, as a line of text says that fades away after a
  few seconds. Everything else keeps working there.
- View, Slide Show goes to the next picture by itself, after 1, 2, 3, 5, 10,
  15, 20, 30 or 60 seconds, and after the last picture of the folder to the
  first one. It is off when the program starts. A picture that you go to
  yourself gets its full time too, and it waits while a menu or a dialog is
  open. It works in the window and in full screen alike and goes on until it
  is set to Off. The screen stays on meanwhile.
- A right click on the picture shows the View menu, also in full screen.
- A photo is shown upright, the way the camera was held (the EXIF
  orientation of a JPEG).
- Title bar with the file name. Status bar with the place of the picture in
  its folder, its size in pixels and the zoom.
- A file that cannot be shown gives a line of text instead of a message
  box, so Previous and Next keep working.
- The title bar, the menus and the status bar follow the light and dark app
  mode of Windows. Behind the picture it is black in both.
- Checks for a newer release on request (Help, Check for Updates) and installs
  it, or opens the download page in a portable copy. Nothing is checked
  automatically.

Left out on purpose: saving a turned picture, deleting, printing and
thumbnails.

A transparent picture is shown on white. Of an animated GIF and of a TIFF
with more than one page only the first picture is shown. Colour profiles are
not applied.

## Keyboard and mouse

| Key                   | Action                           |
| --------------------- | -------------------------------- |
| Ctrl+O                | Open                             |
| Left, Right           | Previous, next picture           |
| Ctrl+Plus, Ctrl+Minus | Zoom in, zoom out                |
| Ctrl+0                | Back to the zoom it started with |
| Ctrl+Left, Ctrl+Right | Rotate left, rotate right        |
| F11                   | Full screen, and back            |
| Esc                   | Back from full screen            |
| Ctrl+W                | Close the window                 |
| F1                    | Help                             |

| Mouse                | Action                           |
| -------------------- | -------------------------------- |
| Wheel                | Previous, next picture           |
| Ctrl and the wheel   | Zoom in and out at the mouse     |
| Wheel tilted         | Rotate left, rotate right        |
| Dragging             | Move a picture that does not fit |
| Right click          | The View menu                    |

## Install

Download `photo4win-<version>-amd64.msi` from the
[releases](https://github.com/maussoft/photo4win/releases) and run it. It
installs `photo4win.exe` in `%LOCALAPPDATA%\Programs\photo4win` and adds a
"photo4win" shortcut to the Start menu. It installs for the current user only,
so it does not need admin rights. Newer versions replace older ones. The
installer is signed by Maussoft B.V., see "Code signing" below.

After the install photo4win is in the "Open with" list of Explorer for
pictures and `photo4win` works in the Run box. It does not take over any kind
of file: choose "Open with", "Choose another app" and "Always" if you want
that.

To use it without installing, download `photo4win-<version>-amd64.exe`
instead and run it from anywhere. It is the same program the installer
installs. For Windows on ARM there is `photo4win-<version>-arm64.exe`, a
native build that is only available as a portable exe; the installer works
there too, but runs the amd64 build emulated. The settings still go to
`%APPDATA%\photo4win`, and Check for Updates opens the download page instead
of installing.

Each release has a `SHA256SUMS` file. To check a download, compare its hash
with the one listed there, for example in PowerShell:

    Get-FileHash photo4win-<version>-amd64.exe

### Code signing

The installer and the exes are signed with a Certum code signing certificate
issued to Maussoft B.V. To check, right-click the file in Explorer, choose
Properties and open the "Digital Signatures" tab. SmartScreen may still warn
about a new release until enough people have downloaded it ("More info", "Run
anyway"). Do not run a file that is not signed by Maussoft B.V. The source and
the build script are in this repository, so you can also build the exe
yourself.

It runs on 64-bit Windows 10 and 11.

## Data

Settings (status bar and window position) are in
`%APPDATA%\photo4win\settings.json`. Zoom, rotation, the slide show and the
two choices about fitting are not kept. The only network access is the update
check you start yourself.

photo4win keeps no log. When you record a problem in bugs4win, photo4win sends to
it what you do and what it does, with pictures of its windows, until you stop the
recording. What you type in password boxes is left out.

## Build (on Linux)

Install the tools once:

    sudo apt install jq wixl msitools wine
    go install github.com/tc-hib/go-winres@latest

The icon, manifest (visual styles, DPI awareness) and version info are compiled
from `winres/` into `cmd/photo4win/rsrc_windows_<arch>.syso`, which is not
committed. `run.sh` and `release.sh` generate it.

    go test ./...
    GOOS=windows go test -exec wine ./internal/ui
    ./run.sh [file]

The second line runs the tests that decode real files, which need Windows or
Wine. `run.sh` builds `photo4win.exe` and runs it with Wine. Wine has its own
`%APPDATA%`, so the settings there are kept apart from a real install.
`./run.sh --demo` opens it with a picture that is made up, for screenshots: the
settings are the defaults, and nothing is read or saved.
`PHOTO4WIN_THEME=dark ./run.sh` shows the dark colours. Wine draws the menu
bar itself, always white, and has no dark menus.

`./screenshot.sh` makes the picture in this readme, with `--demo`
in Wine and the title bar of Windows 11 drawn around it.

The icon is `winres/icon.svg`. After changing it, run `go run ./tools/genicon`
(needs Inkscape) to render the PNG files next to it.

## Release

    ./release.sh          # 0.1.0 -> 0.1.1 (build, the default)
    ./release.sh minor    # 0.1.1 -> 0.2.0
    ./release.sh major    # 0.2.0 -> 1.0.0
    ./release.sh msi      # only build the MSI of the current version

`release.sh` needs a clean working tree. It raises the version in
`winres/winres.json` (`file_version`, as `major.minor.build.revision`; the
revision goes up on every release), runs the tests, builds
`dist/photo4win-<version>-amd64.msi`, the portable
`dist/photo4win-<version>-amd64.exe` and `dist/photo4win-<version>-arm64.exe`
and `dist/SHA256SUMS`, commits and pushes the version bump and creates the
GitHub release with those four files. wixl cannot build an arm64 MSI, so arm64
is only a portable exe. Besides the build tools above it needs the GitHub CLI
(`gh`). The installer is defined in `installer/photo4win.wxs`. `release.sh`
signs the exes and the MSI with
[ssctl](https://github.com/mevdschee/simplysign-go) and the Certum certificate
in SimplySign; run `ssctl login` first and log in with a token from the
SimplySign mobile app. SimplySign Desktop is not needed.

## Layout

- `internal/photo`: what is known about pictures apart from showing them. The
  pictures of a folder and their order, the zoom and the place of a picture
  in the window, the EXIF orientation and turning the pixels. No user
  interface, tested on any platform.
- `internal/ui`: the window. `app.go` is the menu, the commands and the
  drawing, `decode.go` the decoding with the Windows Imaging Component,
  `tip.go` the line of text in full screen, `slide.go` the slide show,
  `theme.go` light and dark, `about.go` the About window and the update.
- `internal/config`, `internal/update`: settings and the update check.
