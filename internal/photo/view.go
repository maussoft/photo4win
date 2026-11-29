package photo

import "math"

// How a picture is placed in the view. Across and down go the same way, so
// most of this is about one direction: a picture of n pixels in a view of
// so many pixels, at a zoom (1 is as large as it is), with the point c of
// the picture wanted in the middle of the view.

// MaxZoom is how far zooming in goes.
const MaxZoom = 16

// Scale returns the zoom at which a picture of w by h is shown in a view of
// maxW by maxH when nothing else is asked: the zoom at which it just fits,
// as far as making it smaller (shrink) and making it larger (grow) are
// wanted, and else as large as it is.
func Scale(w, h, maxW, maxH int, shrink, grow bool) float64 {
	if w <= 0 || h <= 0 || maxW <= 0 || maxH <= 0 {
		return 1
	}
	fit := min(float64(maxW)/float64(w), float64(maxH)/float64(h))
	if fit < 1 && shrink || fit > 1 && grow {
		return fit
	}
	return 1
}

// ZoomStep returns the zoom after turning the wheel so many steps, forward
// (above zero) to make the picture larger: a quarter per step, between lo
// and hi. A stop is not passed over: the wheel has to be turned once more
// to go on from there.
func ZoomStep(zoom, steps, lo, hi float64, stops ...float64) float64 {
	const near = 1e-9
	z := zoom * math.Pow(1.25, steps)
	for _, s := range stops {
		passed := zoom < s*(1-near) && z > s || zoom > s*(1+near) && z < s
		if passed || math.Abs(z-s) <= s*near {
			z = s
		}
	}
	return max(lo, min(z, hi))
}

// length is the size of n pixels at a zoom: rounded, and at least a pixel.
func length(n int, zoom float64) int {
	return max(1, int(math.Round(float64(n)*zoom)))
}

// Origin returns where the first pixel of the picture is in the view. A
// picture that fits is in the middle. A larger one has point c in the
// middle, as far as that leaves no room next to the picture.
func Origin(n, view int, zoom, c float64) float64 {
	if size := length(n, zoom); size <= view {
		return float64((view - size) / 2)
	}
	return min(0, max(float64(view)-float64(n)*zoom, float64(view)/2-c*zoom))
}

// Middle returns the point of the picture that is in the middle of the
// view: c, or what is nearest to it (see Origin).
func Middle(n, view int, zoom, c float64) float64 {
	return (float64(view)/2 - Origin(n, view, zoom, c)) / zoom
}

// Rezoom returns the point for the middle of the view at the zoom to, that
// keeps in its place what is at pixel at of the view: under the mouse.
func Rezoom(n, view int, zoom, c, at, to float64) float64 {
	p := (at - Origin(n, view, zoom, c)) / zoom
	return Middle(n, view, to, p+(float64(view)/2-at)/to)
}

// Visible returns the part of the picture that is seen, count pixels from
// pixel from, and where it goes in the view: size pixels from pixel at.
// That is a bit more than the view when the pixels at the edges are seen
// in part.
func Visible(n, view int, zoom, c float64) (from, count, at, size int) {
	if size = length(n, zoom); size <= view {
		return 0, n, (view - size) / 2, size
	}
	o := Origin(n, view, zoom, c)
	from = max(0, min(n-1, int(-o/zoom)))
	to := max(from+1, min(n, int(math.Ceil((float64(view)-o)/zoom))))
	at = int(math.Round(o + float64(from)*zoom))
	return from, to - from, at, max(1, int(math.Round(o+float64(to)*zoom))-at)
}
