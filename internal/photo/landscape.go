package photo

import "math"

// Landscape paints the picture of --demo: mountains at sunrise, one row of
// them behind the other, each paler than the one in front of it.
func Landscape(pix []uint32, w, h int) {
	type color struct{ r, g, b float64 }
	mix := func(a, b color, t float64) color {
		t = min(max(t, 0), 1)
		return color{a.r + (b.r-a.r)*t, a.g + (b.g-a.g)*t, a.b + (b.b-a.b)*t}
	}
	top, middle, low := color{58, 92, 150}, color{238, 170, 140}, color{255, 226, 170}
	sun, haze, near := color{255, 246, 214}, color{226, 164, 150}, color{22, 38, 58}
	sunX, sunY := 0.66, 0.47 // of the width and the height

	const rows = 6
	ridge := func(row int, x float64) float64 { // its height at x, from 0 to 1
		n := float64(row)
		base := 0.50 + 0.085*n
		size := 0.085 - 0.006*n
		y := math.Sin(x*(5+n*1.3)+n*2.1) + 0.5*math.Sin(x*(13+n*2.7)+n*4.7) +
			0.22*math.Sin(x*(31+n*5)+n) + 0.1*math.Sin(x*(71+n*9)+n*3) + 0.05*math.Sin(x*(167+n*11))
		return base - size*y*0.7
	}
	ridges := make([][rows]float64, w)
	for x := range ridges {
		for row := range rows {
			ridges[x][row] = ridge(row, float64(x)/float64(w)*1.6)
		}
	}
	shape := float64(w) / float64(h)
	for py := range h {
		y := float64(py) / float64(h)
		sky := mix(top, middle, y/0.42)
		if y > 0.42 {
			sky = mix(middle, low, (y-0.42)/0.16)
		}
		for px := range w {
			x := float64(px) / float64(w)
			c := sky
			d := math.Hypot((x-sunX)*shape, y-sunY)
			c = mix(c, sun, 0.75*math.Exp(-d*d*28))
			c = mix(c, sun, (0.052-d)*float64(h)/2) // the disc, with a smooth edge
			for row := range rows {
				edge := ridges[px][row]
				cover := (y - edge) * float64(h) // smooth over a pixel
				if cover <= 0 {
					continue
				}
				depth := float64(row) / (rows - 1)
				ground := mix(haze, near, math.Pow(depth, 0.75))
				// Mist in the valley, in front of the next row.
				ground = mix(ground, haze, 0.55*(1-depth)*math.Min(1, (y-edge)*7))
				c = mix(c, ground, cover)
			}
			pix[py*w+px] = uint32(c.r+0.5)<<16 | uint32(c.g+0.5)<<8 | uint32(c.b+0.5)
		}
	}
}
