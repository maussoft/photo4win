//go:build windows

package ui

// These tests decode real files, so they need Windows or Wine:
//
//	GOOS=windows go test -exec wine ./internal/ui

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"

	"github.com/rodrigocfd/windigo/co"
	"github.com/rodrigocfd/windigo/win"
)

// com makes COM work in a test, which runs on a thread of its own.
func com(t *testing.T) {
	runtime.LockOSThread()
	win.CoInitializeEx(co.COINIT_APARTMENTTHREADED | co.COINIT_DISABLE_OLE1DDE)
	t.Cleanup(func() {
		win.CoUninitialize()
		runtime.UnlockOSThread()
	})
}

var procGetPixel = gdi32.NewProc("GetPixel")

// rgb returns the colour of a pixel of a picture.
func rgb(p *picture, x, y int) color.RGBA {
	c, _, _ := procGetPixel.Call(uintptr(p.dc), uintptr(x), uintptr(y))
	return color.RGBA{R: uint8(c), G: uint8(c >> 8), B: uint8(c >> 16), A: 0xFF}
}

func near(a, b color.RGBA) bool {
	d := func(x, y uint8) int { return max(int(x), int(y)) - min(int(x), int(y)) }
	return d(a.R, b.R) < 12 && d(a.G, b.G) < 12 && d(a.B, b.B) < 12
}

func write(t *testing.T, name string, data []byte) string {
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLoadPNG(t *testing.T) {
	com(t)
	img := image.NewNRGBA(image.Rect(0, 0, 3, 2))
	img.SetNRGBA(0, 0, color.NRGBA{R: 255, A: 255})
	img.SetNRGBA(1, 0, color.NRGBA{G: 255, A: 255})
	img.SetNRGBA(2, 0, color.NRGBA{B: 255, A: 255})
	img.SetNRGBA(0, 1, color.NRGBA{})               // transparent
	img.SetNRGBA(1, 1, color.NRGBA{R: 255, A: 128}) // half red
	img.SetNRGBA(2, 1, color.NRGBA{A: 255})
	var buf bytes.Buffer
	png.Encode(&buf, img)
	path := write(t, "test.png", buf.Bytes())

	pic, err := loadPicture(path)
	if err != nil {
		t.Fatal(err)
	}
	if pic.w != 3 || pic.h != 2 {
		t.Fatalf("size %d x %d", pic.w, pic.h)
	}
	want := []color.RGBA{
		{255, 0, 0, 255}, {0, 255, 0, 255}, {0, 0, 255, 255},
		{255, 255, 255, 255}, {255, 127, 127, 255}, {0, 0, 0, 255},
	}
	for i, w := range want {
		if got := rgb(pic, i%3, i/3); !near(got, w) {
			t.Errorf("pixel %d: got %v, want %v", i, got, w)
		}
	}
	pic.free()
	if err := os.Remove(path); err != nil {
		t.Errorf("the file is still open: %v", err)
	}
}

// TestLoadJPEG shows a photo that was taken with the camera on its side:
// the file has red left and blue right, and says that left is the top.
func TestLoadJPEG(t *testing.T) {
	com(t)
	red, blue := color.RGBA{200, 30, 30, 255}, color.RGBA{30, 30, 200, 255}
	img := image.NewRGBA(image.Rect(0, 0, 64, 32))
	for y := range 32 {
		for x := range 64 {
			if x < 32 {
				img.SetRGBA(x, y, red)
			} else {
				img.SetRGBA(x, y, blue)
			}
		}
	}
	var buf bytes.Buffer
	jpeg.Encode(&buf, img, &jpeg.Options{Quality: 95})
	plain := buf.Bytes()
	exif := []byte("\xFF\xE1\x00\x22Exif\x00\x00II*\x00\x08\x00\x00\x00\x01\x00\x12\x01\x03\x00\x01\x00\x00\x00\x06\x00\x00\x00\x00\x00\x00\x00")
	turned := slices.Concat(plain[:2], exif, plain[2:])

	for name, tc := range map[string]struct {
		data         []byte
		w, h         int
		redX, redY   int
		blueX, blueY int
	}{
		"plain":  {plain, 64, 32, 8, 16, 56, 16},
		"turned": {turned, 32, 64, 16, 8, 16, 56},
	} {
		pic, err := loadPicture(write(t, name+".jpg", tc.data))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if pic.w != tc.w || pic.h != tc.h {
			t.Errorf("%s: size %d x %d", name, pic.w, pic.h)
		}
		if got := rgb(pic, tc.redX, tc.redY); !near(got, red) {
			t.Errorf("%s: got %v where red is", name, got)
		}
		if got := rgb(pic, tc.blueX, tc.blueY); !near(got, blue) {
			t.Errorf("%s: got %v where blue is", name, got)
		}
		pic.free()
	}
}

func TestTurned(t *testing.T) {
	com(t)
	img := image.NewNRGBA(image.Rect(0, 0, 3, 2))
	colours := []color.RGBA{
		{255, 0, 0, 255}, {0, 255, 0, 255}, {0, 0, 255, 255},
		{255, 255, 0, 255}, {0, 255, 255, 255}, {255, 0, 255, 255},
	}
	for i, c := range colours {
		img.Set(i%3, i/3, c)
	}
	var buf bytes.Buffer
	png.Encode(&buf, img)
	path := write(t, "turn.png", buf.Bytes())
	pic, err := loadPicture(path)
	if err != nil {
		t.Fatal(err)
	}
	// 0 1 2    3 0    2 5
	// 3 4 5    4 1    1 4
	//          5 2    0 3
	check := func(name string, w, h int, want ...int) {
		t.Helper()
		if pic.w != w || pic.h != h {
			t.Fatalf("%s: size %d x %d, want %d x %d", name, pic.w, pic.h, w, h)
		}
		for i, c := range want {
			if got := rgb(pic, i%w, i/w); got != colours[c] {
				t.Errorf("%s: pixel %d is %v, want %v", name, i, got, colours[c])
			}
		}
	}
	pic = pic.turned(true)
	check("right", 2, 3, 3, 0, 4, 1, 5, 2)
	pic = pic.turned(false)
	check("and back", 3, 2, 0, 1, 2, 3, 4, 5)
	pic = pic.turned(false)
	check("left", 2, 3, 2, 5, 1, 4, 0, 3)
	pic = pic.turned(false)
	pic = pic.turned(false)
	check("left three times", 2, 3, 3, 0, 4, 1, 5, 2)
	pic.free()

	// The file is as it was.
	if data, err := os.ReadFile(path); err != nil || !bytes.Equal(data, buf.Bytes()) {
		t.Errorf("the file changed: %v", err)
	}
}

func TestLoadNoPicture(t *testing.T) {
	com(t)
	if _, err := loadPicture(write(t, "notes.jpg", []byte("not a picture"))); err == nil {
		t.Error("a text file was decoded")
	}
	if _, err := loadPicture(filepath.Join(t.TempDir(), "missing.jpg")); err == nil {
		t.Error("a missing file was decoded")
	}
}

func TestPictureExts(t *testing.T) {
	com(t)
	exts := pictureExts()
	t.Log(exts)
	if rel := win.NewOleReleaser(); true {
		defer rel.Release()
		if _, err := wicFactory(rel); err != nil {
			t.Fatal(err) // or the list is the one for when WIC does not tell
		}
	}
	for _, ext := range []string{".jpg", ".jpeg", ".png", ".gif", ".bmp"} {
		if !slices.Contains(exts, ext) {
			t.Errorf("%s is missing in %q", ext, exts)
		}
	}
}
