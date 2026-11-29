package photo

import (
	"bytes"
	"encoding/binary"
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

func TestFit(t *testing.T) {
	for _, tc := range []struct{ w, h, maxW, maxH, wantW, wantH int }{
		{4000, 3000, 800, 600, 800, 600},
		{4000, 3000, 800, 800, 800, 600},
		{3000, 4000, 800, 800, 600, 800},
		{4000, 3000, 1000, 100, 133, 100},
		{640, 480, 800, 600, 640, 480}, // never larger than it is
		{800, 600, 800, 600, 800, 600},
		{10000, 1, 100, 100, 100, 1}, // at least a pixel
		{1, 10000, 100, 100, 1, 100},
		{0, 0, 100, 100, 0, 0},
		{100, 100, 0, 50, 0, 0},
	} {
		if w, h := Fit(tc.w, tc.h, tc.maxW, tc.maxH); w != tc.wantW || h != tc.wantH {
			t.Errorf("Fit(%d, %d, %d, %d) = %d, %d, want %d, %d", tc.w, tc.h, tc.maxW, tc.maxH, w, h, tc.wantW, tc.wantH)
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
