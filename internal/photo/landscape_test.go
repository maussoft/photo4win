package photo

import "testing"

func TestLandscape(t *testing.T) {
	const w, h = 240, 150
	pix := make([]uint32, w*h)
	Landscape(pix, w, h)
	light := func(x, y int) uint32 { p := pix[y*w+x]; return p>>16&255 + p>>8&255 + p&255 }
	if sky, ground := light(w/2, h/3), light(w/2, h-1); sky <= ground {
		t.Errorf("the sky (%d) is not lighter than the ground (%d)", sky, ground)
	}
	if sun, sky := light(w*66/100, h*47/100), light(2, 2); sun <= sky {
		t.Errorf("the sun (%d) is not lighter than the sky (%d)", sun, sky)
	}
}
