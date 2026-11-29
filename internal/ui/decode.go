//go:build windows

package ui

// Decoding is left to Windows: the Windows Imaging Component (WIC), which
// Explorer uses too. So photo4win shows every kind of picture that Windows
// has a codec for: JPEG, PNG, GIF, BMP, TIFF and ICO out of the box, and
// HEIC, WebP, AVIF and camera raw files with the extensions from the Store.

import (
	"errors"
	"os"
	"slices"
	"strings"
	"unsafe"

	"github.com/mevdschee/photo4win/internal/photo"
	"github.com/rodrigocfd/windigo/co"
	"github.com/rodrigocfd/windigo/win"
	"github.com/rodrigocfd/windigo/x/cowic"
	"github.com/rodrigocfd/windigo/x/winwic"
)

// picture is a decoded picture: a bitmap of 32 bits per pixel, selected in
// a memory DC from which it is drawn.
type picture struct {
	dc   win.HDC
	bmp  win.HBITMAP
	old  win.HBITMAP
	w, h int
	pix  []uint32 // rows from the top down of blue, green, red and an unused byte
}

// maxPixels keeps the size of the bitmap in bytes within 31 bits.
const maxPixels = 1 << 29

var errTooLarge = errors.New("The picture is too large.")

// newPicture makes a bitmap of w by h, with nothing in it yet.
func newPicture(w, h int) (*picture, error) {
	var bmi win.BITMAPINFO
	bmi.BmiHeader.SetBiSize()
	bmi.BmiHeader.Width, bmi.BmiHeader.Height = int32(w), -int32(h) // top down
	bmi.BmiHeader.Planes, bmi.BmiHeader.BitCount, bmi.BmiHeader.Compression = 1, co.BITCOUNT_32, co.BI_RGB
	dc, err := win.HDC(0).CreateCompatibleDC()
	if err != nil {
		return nil, errTooLarge
	}
	bmp, bits, err := dc.CreateDIBSection(&bmi, co.DIB_COLORS_RGB, 0, 0)
	if err != nil || bits == nil {
		dc.DeleteDC()
		return nil, errTooLarge
	}
	old, _ := dc.SelectObjectBmp(bmp)
	return &picture{dc: dc, bmp: bmp, old: old, w: w, h: h, pix: unsafe.Slice((*uint32)(unsafe.Pointer(bits)), w*h)}, nil
}

func (p *picture) free() {
	p.dc.SelectObjectBmp(p.old)
	p.bmp.DeleteObject()
	p.dc.DeleteDC()
	p.pix = nil
}

// oriented returns the picture as the orientation of EXIF says to show it,
// and frees the one it was. Without memory for that it stays as it is.
func (p *picture) oriented(orientation int) *picture {
	w, h := photo.OrientedSize(p.w, p.h, orientation)
	t, err := newPicture(w, h)
	if err != nil {
		return p
	}
	photo.Orient(t.pix, p.pix, p.w, p.h, orientation)
	p.free()
	return t
}

// turned returns the picture a quarter turned, to the right or to the left.
func (p *picture) turned(right bool) *picture {
	if right {
		return p.oriented(6)
	}
	return p.oriented(8)
}

// Slots in the method table of IWICBitmapSource.
const (
	vtRelease    = 2
	vtCopyPixels = 7
)

func wicFactory(rel *win.OleReleaser) (*winwic.IWICImagingFactory, error) {
	var factory *winwic.IWICImagingFactory
	err := win.CoCreateInstance(rel, &cowic.CLSID_WICImagingFactory, nil, co.CLSCTX_INPROC_SERVER, &factory)
	return factory, err
}

// loadPicture decodes a picture file: the first frame of it, upright and on
// a white background. The file is closed again when it returns.
func loadPicture(path string) (*picture, error) {
	rel := win.NewOleReleaser()
	defer rel.Release()
	factory, err := wicFactory(rel)
	if err != nil {
		return nil, err
	}
	decoder, err := factory.CreateDecoderFromFilename(rel, path, nil, co.GENERIC_READ, cowic.WICDEC_METADATACACHE_OnDemand)
	if err != nil {
		return nil, err
	}
	frame, err := decoder.GetFrame(rel, 0)
	if err != nil {
		return nil, err
	}
	sz, err := frame.GetSize()
	if err != nil {
		return nil, err
	}
	w, h := int(sz.Cx), int(sz.Cy)
	if w <= 0 || h <= 0 || w*h > maxPixels {
		return nil, errTooLarge
	}

	// Whatever the file has, the pixels are asked as blue, green, red and
	// alpha, the colours multiplied by the alpha. Not with windigo's
	// IWICFormatConverter: its Initialize passes a pointer where the kind
	// of dithering goes.
	format := cowic.WIC_PIXELFORMAT_32bppPBGRA
	var source uintptr
	if hr, _, _ := procWICConvertBitmapSource.Call(uintptr(unsafe.Pointer(&format)), frame.Ppvt(), uintptr(unsafe.Pointer(&source))); int32(hr) < 0 {
		return nil, co.HRESULT(hr)
	}
	defer comCall(source, vtRelease)

	// The decoding itself happens here, straight into the bitmap.
	pic, err := newPicture(w, h)
	if err != nil {
		return nil, err
	}
	if hr := comCall(source, vtCopyPixels, 0, uintptr(w*4), uintptr(w*h*4), uintptr(unsafe.Pointer(&pic.pix[0]))); int32(hr) < 0 {
		pic.free()
		return nil, co.HRESULT(hr)
	}
	photo.Flatten(pic.pix)

	// WIC leaves a photo the way the camera was held.
	if o := orientation(path); o > 1 {
		pic = pic.oriented(o)
	}
	return pic, nil
}

func orientation(path string) int {
	f, err := os.Open(path)
	if err != nil {
		return 1
	}
	defer f.Close()
	return photo.Orientation(f)
}

// The extensions of the decoders that every Windows has, for when WIC does
// not tell.
var builtinExts = []string{".jpg", ".jpeg", ".jpe", ".jfif", ".png", ".gif", ".bmp", ".dib", ".tif", ".tiff", ".ico"}

// pictureExts asks WIC for the file extensions of all its decoders, also
// the ones that were installed later. These are the files that Previous
// and Next go through.
func pictureExts() (exts []string) {
	defer func() {
		if recover() != nil || len(exts) == 0 {
			exts = builtinExts
		}
	}()
	rel := win.NewOleReleaser()
	defer rel.Release()
	factory, err := wicFactory(rel)
	if err != nil {
		return nil
	}
	enum, err := factory.CreateComponentEnumerator(rel, cowic.WIC_COMPONENTTYPE_Decoder, cowic.WIC_COMPONENTENUM_Default)
	if err != nil {
		return nil
	}
	decoders, _ := enum.Enum(rel)
	for _, decoder := range decoders {
		var info *winwic.IWICBitmapDecoderInfo
		if decoder.QueryInterface(rel, &info) != nil {
			continue
		}
		list, _ := info.GetFileExtensions() // ".jpg,.jpeg,.jpe", in Wine with semicolons
		for _, ext := range strings.FieldsFunc(strings.Join(list, ","), func(r rune) bool { return r == ',' || r == ';' }) {
			ext = strings.ToLower(strings.Trim(ext, " \x00"))
			if strings.HasPrefix(ext, ".") && !slices.Contains(exts, ext) {
				exts = append(exts, ext)
			}
		}
	}
	return exts
}
