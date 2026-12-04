// Command makeicon draws build/appicon.png: the elph brand mark, an elephant head with long
// tusks on an amber rounded square, matching the in-app logo.
package main

import (
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
)

const (
	size        = 1024
	viewBoxSize = 64.0
	scale       = size / viewBoxSize
	platePad    = 48.0
	radius      = 180.0
)

func main() {
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	for y := range size {
		for x := range size {
			px := float64(x) + 0.5
			py := float64(y) + 0.5

			plate := coverage(func() float64 { return roundedRectSDF(px, py) })
			if plate <= 0 {
				continue
			}
			bgR, bgG, bgB := background(px, py)

			ink := inkCoverage(px, py)
			c := color.RGBA{
				R: mix(bgR, inkR, ink),
				G: mix(bgG, inkG, ink),
				B: mix(bgB, inkB, ink),
				A: byte(math.Round(255 * plate)),
			}
			img.SetRGBA(x, y, c)
		}
	}

	path := "build/appicon.png"
	f, err := os.Create(path)
	if err != nil {
		fail(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		fail(err)
	}
	fmt.Println("wrote", path)
}

const (
	inkR = 0x17
	inkG = 0x13
	inkB = 0x0c
)

func fail(err error) {
	fmt.Fprintln(os.Stderr, "makeicon:", err)
	os.Exit(1)
}

func inkCoverage(px, py float64) float64 {
	x := px / scale
	y := py / scale

	var ink float64
	for _, part := range parts {
		c := coverage(func() float64 { return part.sdf(x, y) })
		if c <= 0 {
			continue
		}
		ink = math.Max(ink, c*part.opacity)
	}
	return ink
}

type part struct {
	sdf     func(x, y float64) float64
	opacity float64
}

var parts = []part{
	{ellipseSDF(16, 27, 7, 10), 0.45},
	{ellipseSDF(48, 27, 7, 10), 0.45},
	{ellipseSDF(32, 25, 14, 13), 1},
	// Trunk: a rounded stroke, approximated by two capsules meeting at a bend.
	{strokeSDF([][2]float64{{32, 34}, {32, 48}, {35, 54}, {38, 55}}, 4.25), 1},
	// Tusks: tapered spikes, approximated by capsules with a shrinking radius.
	{taperedSDF([][2]float64{{25, 35}, {16, 57}}, 3.6, 1.2), 1},
	{taperedSDF([][2]float64{{39, 35}, {48, 57}}, 3.6, 1.2), 1},
}

func coverage(sdf func() float64) float64 {
	d := sdf()
	if d <= -0.5 {
		return 1
	}
	if d >= 0.5 {
		return 0
	}
	return 0.5 - d
}

func mix(a, b byte, t float64) byte {
	if t < 0 {
		t = 0
	}
	if t > 1 {
		t = 1
	}
	return byte(math.Round(float64(a)*(1-t) + float64(b)*t))
}

func roundedRectSDF(x, y float64) float64 {
	left, top := platePad, platePad
	right, bottom := size-platePad, size-platePad
	cx := (left + right) / 2
	cy := (top + bottom) / 2
	hx := (right - left) / 2
	hy := (bottom - top) / 2

	qx := math.Abs(x-cx) - (hx - radius)
	qy := math.Abs(y-cy) - (hy - radius)
	outside := math.Hypot(math.Max(qx, 0), math.Max(qy, 0))
	inside := math.Min(math.Max(qx, qy), 0)
	return outside + inside - radius
}

func ellipseSDF(cx, cy, rx, ry float64) func(x, y float64) float64 {
	return func(x, y float64) float64 {
		dx := (x - cx) / rx
		dy := (y - cy) / ry
		return (math.Hypot(dx, dy) - 1) * math.Min(rx, ry)
	}
}

func strokeSDF(points [][2]float64, radius float64) func(x, y float64) float64 {
	return func(x, y float64) float64 {
		d := math.Inf(1)
		for i := 0; i+1 < len(points); i++ {
			d = math.Min(d, segmentSDF(x, y, points[i], points[i+1]))
		}
		return d - radius
	}
}

func taperedSDF(points [][2]float64, r0, r1 float64) func(x, y float64) float64 {
	return func(x, y float64) float64 {
		a, b := points[0], points[len(points)-1]
		t := projection(x, y, a, b)
		r := r0 + (r1-r0)*t
		return segmentSDF(x, y, a, b) - r
	}
}

func projection(x, y float64, a, b [2]float64) float64 {
	vx, vy := b[0]-a[0], b[1]-a[1]
	length2 := vx*vx + vy*vy
	if length2 == 0 {
		return 0
	}
	t := ((x-a[0])*vx + (y-a[1])*vy) / length2
	return math.Max(0, math.Min(1, t))
}

func segmentSDF(x, y float64, a, b [2]float64) float64 {
	t := projection(x, y, a, b)
	return math.Hypot(x-(a[0]+(b[0]-a[0])*t), y-(a[1]+(b[1]-a[1])*t))
}

func background(x, y float64) (r, g, b byte) {
	t := (x + y) / (2 * size)
	return mix(0xf7, 0xd9, t), mix(0xb2, 0x7b, t), mix(0x58, 0x2a, t)
}
