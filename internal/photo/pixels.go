package photo

// Fit returns the size at which a picture of w by h is shown in a view of
// maxW by maxH: as large as fits, in its own proportions, and never larger
// than it is.
func Fit(w, h, maxW, maxH int) (int, int) {
	if w <= 0 || h <= 0 || maxW <= 0 || maxH <= 0 {
		return 0, 0
	}
	if w <= maxW && h <= maxH {
		return w, h
	}
	if w*maxH > h*maxW { // the width is what does not fit
		return maxW, max(1, (h*maxW+w/2)/w)
	}
	return max(1, (w*maxH+h/2)/h), maxH
}

// Flatten puts pixels on a white background. A pixel is blue, green, red
// and alpha from the low byte up, with the colours already multiplied by
// the alpha.
func Flatten(pix []uint32) {
	for i, p := range pix {
		if a := p >> 24; a != 0xFF {
			pix[i] = p&0x00FFFFFF + (0xFF-a)*0x010101 | 0xFF000000
		}
	}
}

// OrientedSize returns the size of a picture of w by h after Orient.
func OrientedSize(w, h, orientation int) (int, int) {
	if orientation >= 5 && orientation <= 8 {
		return h, w
	}
	return w, h
}

// Orient copies the pixels of a picture of w by h to dst, turned and
// mirrored the way its EXIF orientation (1 to 8) says it must be shown.
// dst has the size that OrientedSize gives.
func Orient(dst, src []uint32, w, h, orientation int) {
	// The pixel of src that comes first in dst, and the steps in src to the
	// next pixel and to the next row of dst.
	first, dx, dy := 0, 1, w
	switch orientation {
	case 2: // mirrored left to right
		first, dx, dy = w-1, -1, w
	case 3: // upside down
		first, dx, dy = w*h-1, -1, -w
	case 4: // mirrored top to bottom
		first, dx, dy = (h-1)*w, 1, -w
	case 5: // mirrored over the diagonal from top left
		first, dx, dy = 0, w, 1
	case 6: // needs a quarter turn clockwise
		first, dx, dy = (h-1)*w, -w, 1
	case 7: // mirrored over the diagonal from top right
		first, dx, dy = w*h-1, -w, -1
	case 8: // needs a quarter turn counterclockwise
		first, dx, dy = w-1, w, -1
	}
	dw, dh := OrientedSize(w, h, orientation)
	for y := range dh {
		s := first + y*dy
		row := dst[y*dw : (y+1)*dw]
		for x := range row {
			row[x] = src[s]
			s += dx
		}
	}
}
