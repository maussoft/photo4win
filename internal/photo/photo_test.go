package photo

import (
	"bytes"
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestCompare(t *testing.T) {
	sorted := []string{
		"1.jpg", "02.jpg", "2.jpg", "10.jpg",
		"img9.jpg", "img10.jpg", "img10a.jpg", "img100.jpg",
		"IMG_0002.JPG", "img_0010.jpg", "IMG_0100.JPG",
		"photo (2).jpg", "photo.jpg", "Photo.png",
		"z.jpg", "é.jpg",
	}
	for i, a := range sorted {
		for j, b := range sorted {
			got, want := Compare(a, b), 0
			if i < j {
				want = -1
			} else if i > j {
				want = 1
			}
			if got != want {
				t.Errorf("Compare(%q, %q) = %d, want %d", a, b, got, want)
			}
		}
	}
}

func TestList(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"b10.jpg", "b9.JPG", "a.png", "notes.txt", "c.jpeg", "noext"} {
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	os.Mkdir(filepath.Join(dir, "folder.jpg"), 0o700)
	got := List(dir, []string{".jpg", ".png"})
	if want := []string{"a.png", "b9.JPG", "b10.jpg"}; !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
	if got := List(filepath.Join(dir, "missing"), []string{".jpg"}); len(got) != 0 {
		t.Errorf("missing folder: %q", got)
	}
}

func TestIndexAndStep(t *testing.T) {
	names := []string{"a.jpg", "b9.jpg", "b10.jpg", "c.jpg"}
	for _, tc := range []struct {
		name  string
		index int
		found bool
		prev  string
		next  string
	}{
		{"a.jpg", 0, true, "c.jpg", "b9.jpg"},
		{"B9.JPG", 1, true, "a.jpg", "b10.jpg"},
		{"c.jpg", 3, true, "b10.jpg", "a.jpg"},
		{"b9a.jpg", 2, false, "b9.jpg", "b10.jpg"}, // deleted, or not a picture
		{"0.jpg", 0, false, "c.jpg", "a.jpg"},
		{"z.jpg", 4, false, "c.jpg", "a.jpg"},
	} {
		if i, found := Index(names, tc.name); i != tc.index || found != tc.found {
			t.Errorf("Index(%q) = %d, %v", tc.name, i, found)
		}
		if got := Step(names, tc.name, -1); got != tc.prev {
			t.Errorf("before %q: %q, want %q", tc.name, got, tc.prev)
		}
		if got := Step(names, tc.name, 1); got != tc.next {
			t.Errorf("after %q: %q, want %q", tc.name, got, tc.next)
		}
	}
	if Step(nil, "a.jpg", 1) != "" || Step([]string{"a.jpg"}, "a.jpg", 1) != "a.jpg" {
		t.Error("Step in a list of none or one")
	}
}

// shown is the size at which a picture is shown, and where.
func shown(w, h, maxW, maxH int, zoom float64) (int, int, int, int) {
	_, _, x, sw := Visible(w, maxW, zoom, float64(w)/2)
	_, _, y, sh := Visible(h, maxH, zoom, float64(h)/2)
	return sw, sh, x, y
}

func TestScale(t *testing.T) {
	// Made smaller and not larger, which is how the program starts.
	for _, tc := range []struct{ w, h, maxW, maxH, wantW, wantH int }{
		{4000, 3000, 800, 600, 800, 600},
		{4000, 3000, 800, 800, 800, 600},
		{3000, 4000, 800, 800, 600, 800},
		{4000, 3000, 1000, 100, 133, 100},
		{640, 480, 800, 600, 640, 480}, // never larger than it is
		{800, 600, 800, 600, 800, 600},
		{10000, 1, 100, 100, 100, 1}, // at least a pixel
		{1, 10000, 100, 100, 1, 100},
	} {
		zoom := Scale(tc.w, tc.h, tc.maxW, tc.maxH, true, false)
		w, h, x, y := shown(tc.w, tc.h, tc.maxW, tc.maxH, zoom)
		if w != tc.wantW || h != tc.wantH || x != (tc.maxW-w)/2 || y != (tc.maxH-h)/2 {
			t.Errorf("%d x %d in %d x %d: %d x %d at %d, %d, want %d x %d in the middle",
				tc.w, tc.h, tc.maxW, tc.maxH, w, h, x, y, tc.wantW, tc.wantH)
		}
	}
	for _, tc := range []struct {
		w, h, maxW, maxH int
		shrink, grow     bool
		want             float64
	}{
		{4000, 3000, 800, 600, true, false, 0.2},
		{4000, 3000, 800, 600, false, false, 1}, // as large as it is
		{4000, 3000, 800, 600, false, true, 1},
		{400, 300, 800, 900, true, false, 1},
		{400, 300, 800, 900, true, true, 2},
		{400, 300, 800, 900, false, true, 2},
		{800, 600, 800, 600, true, true, 1},
		{0, 0, 100, 100, true, true, 1},
		{100, 100, 0, 50, true, true, 1},
	} {
		if got := Scale(tc.w, tc.h, tc.maxW, tc.maxH, tc.shrink, tc.grow); got != tc.want {
			t.Errorf("Scale(%d, %d, %d, %d, %v, %v) = %v, want %v", tc.w, tc.h, tc.maxW, tc.maxH, tc.shrink, tc.grow, got, tc.want)
		}
	}
}

func TestZoomStep(t *testing.T) {
	for _, tc := range []struct {
		zoom, steps, lo, hi float64
		stops               []float64
		want                float64
	}{
		{1, 1, 0.2, 16, nil, 1.25},
		{1.25, -1, 0.2, 16, nil, 1},
		{1, 2, 0.2, 16, nil, 1.5625},
		{1, 0.5, 0.2, 16, nil, math.Sqrt(1.25)}, // a touchpad turns less than a step
		{0.9, 1, 0.2, 16, []float64{1}, 1},      // stops at 100%
		{1.1, -1, 0.2, 16, []float64{1}, 1},
		{1, 1, 0.2, 16, []float64{1}, 1.25}, // and goes on from there
		{1, -1, 0.2, 16, []float64{1}, 0.8},
		{0.8, 1, 0.2, 16, []float64{1}, 1},
		{0.5, 10, 0.2, 16, []float64{1, 2}, 1}, // the first stop on the way
		{3, -10, 0.2, 16, []float64{1, 2}, 2},
		{0.21, -1, 0.2, 16, []float64{1, 0.2}, 0.2}, // not below what fits
		{0.2, -1, 0.2, 16, []float64{1, 0.2}, 0.2},
		{15, 1, 0.2, 16, []float64{1}, 16},
		{16, 1, 0.2, 16, []float64{1}, 16},
	} {
		if got := ZoomStep(tc.zoom, tc.steps, tc.lo, tc.hi, tc.stops...); got != tc.want {
			t.Errorf("ZoomStep(%v, %v, %v, %v, %v) = %v, want %v", tc.zoom, tc.steps, tc.lo, tc.hi, tc.stops, got, tc.want)
		}
	}
	// Forward and back again ends where it started.
	z := 0.2133
	for _, steps := range []float64{1, 1, 1, 1, 1, 1, 1, 1, 1, 1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1} {
		z = ZoomStep(z, steps, 0.2133, 16, 1, 0.2133)
	}
	if z != 0.2133 {
		t.Errorf("there and back gives %v", z)
	}
}

func TestOrigin(t *testing.T) {
	for _, tc := range []struct {
		n, view int
		zoom, c float64
		want    float64
	}{
		{100, 300, 1, 0, 100},      // it fits: in the middle, whatever is asked
		{100, 300, 2, 100, 50},     //
		{100, 300, 3, 7, 0},        //
		{1000, 300, 1, 500, -350},  // the middle in the middle
		{1000, 300, 1, 0, 0},       // no room before it
		{1000, 300, 1, 1000, -700}, // nor after it
		{1000, 300, 0.5, 500, -100},
		{100, 300, 4, 50, -50},
	} {
		if got := Origin(tc.n, tc.view, tc.zoom, tc.c); got != tc.want {
			t.Errorf("Origin(%d, %d, %v, %v) = %v, want %v", tc.n, tc.view, tc.zoom, tc.c, got, tc.want)
		}
	}
	for _, tc := range []struct {
		n, view int
		zoom, c float64
		want    float64
	}{
		{1000, 300, 1, 500, 500},
		{1000, 300, 1, 0, 150},
		{1000, 300, 1, 2000, 850},
		{1000, 300, 2, 100, 100},
		{100, 300, 1, 0, 50},
	} {
		if got := Middle(tc.n, tc.view, tc.zoom, tc.c); got != tc.want {
			t.Errorf("Middle(%d, %d, %v, %v) = %v, want %v", tc.n, tc.view, tc.zoom, tc.c, got, tc.want)
		}
	}
}

func TestRezoom(t *testing.T) {
	// What is under the mouse stays there.
	for _, tc := range []struct {
		n, view     int
		zoom, c, at float64
		to          float64
	}{
		{1000, 300, 1, 500, 100, 2},
		{1000, 300, 2, 400, 250, 1},
		{1000, 300, 0.5, 500, 20, 0.625},
		{200, 300, 1, 100, 120, 4}, // from a picture that fits
	} {
		p := (tc.at - Origin(tc.n, tc.view, tc.zoom, tc.c)) / tc.zoom
		c := Rezoom(tc.n, tc.view, tc.zoom, tc.c, tc.at, tc.to)
		if got := Origin(tc.n, tc.view, tc.to, c) + p*tc.to; math.Abs(got-tc.at) > 1e-9 {
			t.Errorf("%+v: the point at %v went to %v", tc, tc.at, got)
		}
	}
	// Unless the picture would leave room: zooming out at its edge.
	if c := Rezoom(1000, 300, 1, 850, 290, 0.5); c != 700 {
		t.Errorf("at the edge: middle %v, want 700", c)
	}
}

func TestVisible(t *testing.T) {
	for _, tc := range []struct {
		n, view               int
		zoom, c               float64
		from, count, at, size int
	}{
		{100, 300, 1, 50, 0, 100, 100, 100},
		{100, 300, 2, 0, 0, 100, 50, 200},
		{101, 300, 1, 0, 0, 101, 99, 101},
		{1000, 300, 1, 500, 350, 300, 0, 300},
		{1000, 300, 1, 0, 0, 300, 0, 300},
		{1000, 300, 1, 5000, 700, 300, 0, 300},
		{1000, 300, 2, 500, 425, 150, 0, 300},
		{1000, 300, 0.5, 500, 200, 600, 0, 300},
		{1000, 300, 4, 100.125, 62, 76, -3, 305}, // pixels at the edges in part
		{10, 300, 16, 0, 0, 10, 70, 160},
		{100, 300, 16, 50, 40, 20, -10, 320},
	} {
		from, count, at, size := Visible(tc.n, tc.view, tc.zoom, tc.c)
		if from != tc.from || count != tc.count || at != tc.at || size != tc.size {
			t.Errorf("Visible(%d, %d, %v, %v) = %d, %d, %d, %d, want %d, %d, %d, %d",
				tc.n, tc.view, tc.zoom, tc.c, from, count, at, size, tc.from, tc.count, tc.at, tc.size)
		}
	}
	// Whatever is asked, the part is of the picture and it fills the view.
	for _, n := range []int{1, 7, 300, 301, 4000} {
		for _, zoom := range []float64{0.07, 0.3, 1, 1.25, 3.3, 16} {
			for _, c := range []float64{-5, 0, 0.4, float64(n) / 3, float64(n), float64(n) + 9} {
				from, count, at, size := Visible(n, 300, zoom, c)
				if from < 0 || count < 1 || from+count > n {
					t.Fatalf("Visible(%d, 300, %v, %v): pixels %d to %d", n, zoom, c, from, from+count)
				}
				if fits := length(n, zoom) <= 300; !fits && (at > 0 || at+size < 300) {
					t.Fatalf("Visible(%d, 300, %v, %v): shown from %d to %d", n, zoom, c, at, at+size)
				}
			}
		}
	}
}

func TestFlatten(t *testing.T) {
	pix := []uint32{
		0xFF102030, // opaque: as it is
		0x00000000, // transparent: white
		0x80402010, // half: half white added
		0x01000001,
	}
	Flatten(pix)
	want := []uint32{0xFF102030, 0xFFFFFFFF, 0xFFBF9F8F, 0xFFFEFEFF}
	if !slices.Equal(pix, want) {
		t.Errorf("got %08X, want %08X", pix, want)
	}
}

func TestOrient(t *testing.T) {
	// 0 1 2
	// 3 4 5
	src := []uint32{0, 1, 2, 3, 4, 5}
	for orientation, want := range map[int][]uint32{
		0: {0, 1, 2, 3, 4, 5}, // unknown: as it is
		1: {0, 1, 2, 3, 4, 5},
		2: {2, 1, 0, 5, 4, 3},
		3: {5, 4, 3, 2, 1, 0},
		4: {3, 4, 5, 0, 1, 2},
		5: {0, 3, 1, 4, 2, 5},
		6: {3, 0, 4, 1, 5, 2},
		7: {5, 2, 4, 1, 3, 0},
		8: {2, 5, 1, 4, 0, 3},
	} {
		w, h := OrientedSize(3, 2, orientation)
		if turned := orientation >= 5; turned != (w == 2 && h == 3) || w*h != 6 {
			t.Errorf("OrientedSize(3, 2, %d) = %d, %d", orientation, w, h)
		}
		dst := make([]uint32, 6)
		Orient(dst, src, 3, 2, orientation)
		if !slices.Equal(dst, want) {
			t.Errorf("orientation %d: got %v, want %v", orientation, dst, want)
		}
	}
}

// exif makes an APP1 segment with one entry for the orientation.
func exif(order binary.ByteOrder, long bool, orientation int) []byte {
	var t bytes.Buffer
	if order == binary.LittleEndian {
		t.WriteString("II")
	} else {
		t.WriteString("MM")
	}
	binary.Write(&t, order, uint16(42))
	binary.Write(&t, order, uint32(8)) // the list follows
	binary.Write(&t, order, uint16(2)) // two entries
	binary.Write(&t, order, [4]uint16{0x010F, 2, 0, 1})
	t.WriteString("x\x00\x00\x00") // the make of the camera
	if long {
		binary.Write(&t, order, [2]uint16{0x0112, 4})
		binary.Write(&t, order, [2]uint32{1, uint32(orientation)})
	} else {
		binary.Write(&t, order, [2]uint16{0x0112, 3})
		binary.Write(&t, order, uint32(1))
		binary.Write(&t, order, [2]uint16{uint16(orientation), 0})
	}
	return segment(0xE1, append([]byte("Exif\x00\x00"), t.Bytes()...))
}

func segment(marker byte, data []byte) []byte {
	return append([]byte{0xFF, marker, byte((len(data) + 2) >> 8), byte(len(data) + 2)}, data...)
}

func TestOrientation(t *testing.T) {
	soi := []byte{0xFF, 0xD8}
	jfif := segment(0xE0, []byte("JFIF\x00\x01\x02\x00\x00\x01\x00\x01\x00\x00"))
	xmp := segment(0xE1, []byte("http://ns.adobe.com/xap/1.0/\x00<x/>"))
	sos := segment(0xDA, []byte{1, 2, 3})
	join := func(parts ...[]byte) []byte { return bytes.Join(parts, nil) }
	for name, tc := range map[string]struct {
		data []byte
		want int
	}{
		"little endian":    {join(soi, exif(binary.LittleEndian, false, 6), sos), 6},
		"big endian":       {join(soi, exif(binary.BigEndian, false, 8), sos), 8},
		"long":             {join(soi, exif(binary.BigEndian, true, 3), sos), 3},
		"after JFIF, XMP":  {join(soi, jfif, xmp, exif(binary.LittleEndian, false, 5), sos), 5},
		"fill bytes":       {join(soi, []byte{0xFF, 0xFF}, exif(binary.LittleEndian, false, 2), sos), 2},
		"no EXIF":          {join(soi, jfif, sos, exif(binary.LittleEndian, false, 6)), 1},
		"out of range":     {join(soi, exif(binary.LittleEndian, false, 9), sos), 1},
		"cut off":          {join(soi, exif(binary.LittleEndian, false, 6))[:20], 1},
		"list out of data": {join(soi, segment(0xE1, []byte("Exif\x00\x00II*\x00\xFF\xFF\xFF\xFF")), sos), 1},
		"not a JPEG":       {[]byte("\x89PNG\r\n\x1a\n"), 1},
		"empty":            {nil, 1},
	} {
		if got := Orientation(bytes.NewReader(tc.data)); got != tc.want {
			t.Errorf("%s: got %d, want %d", name, got, tc.want)
		}
	}
}
