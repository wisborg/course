package routemap

import (
	"image"
	"image/color"
	"math"

	"golang.org/x/image/font"

	"github.com/wisborg/osmbase/mercator"
	"github.com/wisborg/osmbase/render"
)

// pinHeight is how far above its tip a pin's head is centred, in head
// radii: osmbase's, which draws the pins.
const pinHeight = 2.1

// PlaceLabels is d with its markers' labels placed so that none is over
// another or over a marker, on a flat map of v: each label is tried to the
// right of its marker, to its left, at its four corners, above it and
// below it, and goes in the first of those clear of everything placed
// before it, or where it covers least, and clear of avoid, the legend's
// plate, which may be empty. The longest labels are placed first, since
// they have the fewest places to go.
//
// osmbase writes a marker's label to its right, or to its left at the
// picture's edge, and nowhere else; a network's places, close together on a
// map of the world, then write over one another. So a label placed here is
// taken off its marker and written by a marker of its own, of no size,
// where its words come out as placed.
func PlaceLabels(d render.Drawing, v render.View, face font.Face, avoid image.Rectangle) render.Drawing {
	if face == nil {
		return d
	}
	met := face.Metrics()
	asc, desc := float64(met.Ascent.Ceil()), float64(met.Descent.Ceil())
	ms := append([]render.Marker(nil), d.Markers...)
	taken := make([]rect, len(ms))
	for i, m := range ms {
		taken[i] = footprint(m, pixelAt(v, m.At))
	}
	if !avoid.Empty() {
		taken = append(taken, rect{float64(avoid.Min.X), float64(avoid.Min.Y), float64(avoid.Max.X), float64(avoid.Max.Y)})
	}
	var order []int
	for i, m := range ms {
		if m.Label != "" {
			order = append(order, i)
		}
	}
	width := func(i int) int { return font.MeasureString(face, render.Visual(ms[i].Label)).Ceil() }
	widths := map[int]int{}
	for _, i := range order {
		widths[i] = width(i)
	}
	// Longest first; stable, so equal ones keep the drawing's order.
	for a := 1; a < len(order); a++ {
		for b := a; b > 0 && widths[order[b]] > widths[order[b-1]]; b-- {
			order[b], order[b-1] = order[b-1], order[b]
		}
	}
	bounds := rect{0, 0, float64(v.Width), float64(v.Height)}
	var labels []render.Marker
	for _, i := range order {
		m := ms[i]
		c := pixelAt(v, m.At)
		centre, reach := head(m, c)
		w, h := float64(widths[i]), asc+desc
		pad := math.Round(m.Halo)
		best, bestCover := rect{}, math.Inf(1)
		for _, r := range candidates(m, c, centre, reach, w, h) {
			box := r.grow(pad)
			if !bounds.holds(box) {
				continue
			}
			cover := 0.0
			for _, t := range taken {
				cover += box.overlap(t)
			}
			if cover < bestCover {
				best, bestCover = r, cover
			}
			if cover == 0 {
				break
			}
		}
		if math.IsInf(bestCover, 1) {
			continue // nowhere in the picture: osmbase's own placing it is
		}
		taken = append(taken, best.grow(pad))
		// A marker of no size writes its label reach+3 to its right, its
		// middle at the marker's height: its halo is its reach.
		gap := float64(int(m.Halo) + 3)
		at := render.Coord{}
		x, y := math.Round(best.x0)-gap+0.5, math.Round((best.y0+best.y1)/2)+0.5
		at.Lon, at.Lat = coordAt(v, x, y)
		ink := m.Ink
		switch m.Shape {
		case render.ShapeStartPin, render.ShapeStartFinishPin:
			ink = pinGreen
		case render.ShapeFinishPin:
			ink = pinRed
		}
		labels = append(labels, render.Marker{At: at, Ink: ink, Halo: m.Halo, HaloInk: m.HaloInk, Label: m.Label})
		ms[i].Label = ""
	}
	d.Markers = append(ms, labels...)
	return d
}

// pinGreen and pinRed are osmbase's start and finish pins' inks, which it
// writes their labels in.
var (
	pinGreen = color.RGBA{R: 0x1E, G: 0x9E, B: 0x4A, A: 0xff}
	pinRed   = color.RGBA{R: 0xD6, G: 0x28, B: 0x3A, A: 0xff}
)

// rect is a box in the picture's pixels.
type rect struct{ x0, y0, x1, y1 float64 }

func (r rect) grow(by float64) rect { return rect{r.x0 - by, r.y0 - by, r.x1 + by, r.y1 + by} }

func (r rect) holds(o rect) bool {
	return o.x0 >= r.x0 && o.y0 >= r.y0 && o.x1 <= r.x1 && o.y1 <= r.y1
}

func (r rect) overlap(o rect) float64 {
	w := math.Min(r.x1, o.x1) - math.Max(r.x0, o.x0)
	h := math.Min(r.y1, o.y1) - math.Max(r.y0, o.y0)
	if w <= 0 || h <= 0 {
		return 0
	}
	return w * h
}

// head is the middle of m's head or disc, drawn for a place at c, and how
// far its edge reaches from there, its outline included: osmbase's own
// geometry for a marker with no number in it.
func head(m render.Marker, c image.Point) (centre [2]float64, reach float64) {
	x, y := float64(c.X), float64(c.Y)
	if m.Shape == render.ShapeDot {
		return [2]float64{x, y}, m.Radius + m.Halo
	}
	r := m.Radius
	reach = r + math.Max(m.Halo, math.Max(1, r*0.14))
	switch m.Shape {
	case render.ShapeStartPin, render.ShapeFinishPin, render.ShapeStartFinishPin, render.ShapeNumberPin:
		return [2]float64{x, y - pinHeight*r}, reach
	}
	return [2]float64{x, y}, reach
}

// footprint is the box m covers, drawn for a place at c.
func footprint(m render.Marker, c image.Point) rect {
	if m.Radius <= 0 {
		return rect{}
	}
	centre, reach := head(m, c)
	r := rect{centre[0] - reach, centre[1] - reach, centre[0] + reach, centre[1] + reach}
	if centre[1] < float64(c.Y) { // a pin: its point, down to c
		r.y1 = float64(c.Y)
	}
	return r
}

// candidates are where a label w by h may go round m, in the order tried.
func candidates(m render.Marker, c image.Point, centre [2]float64, reach, w, h float64) []rect {
	const gap = 3
	x, y := centre[0], centre[1]
	at := func(x0, yMid float64) rect { return rect{x0, yMid - h/2, x0 + w, yMid + h/2} }
	diag := reach * math.Sqrt2 / 2
	bottom := y + reach // under the disc, or under a pin's point
	if m.Shape != render.ShapeDot && y < float64(c.Y) {
		bottom = float64(c.Y)
	}
	return []rect{
		at(x+reach+gap, y),               // right
		at(x-reach-gap-w, y),             // left
		at(x+diag+gap, y-diag-gap-h/2),   // upper right
		at(x+diag+gap, y+diag+gap+h/2),   // lower right
		at(x-diag-gap-w, y-diag-gap-h/2), // upper left
		at(x-diag-gap-w, y+diag+gap+h/2), // lower left
		at(x-w/2, y-reach-gap-h/2),       // above
		at(x-w/2, bottom+gap+h/2),        // below
	}
}

// pixelAt is where at is in a flat map of v, in whole pixels as osmbase
// draws a marker.
func pixelAt(v render.View, at render.Coord) image.Point {
	p := pixel(v, at)
	return image.Point{X: int(p[0]), Y: int(p[1])}
}

// coordAt is the place at pixel x, y of a flat map of v: pixel's inverse.
func coordAt(v render.View, x, y float64) (lon, lat float64) {
	x0, y0 := mercator.Project(v.Bounds.West, v.Bounds.North)
	x1, y1 := mercator.Project(v.Bounds.East, v.Bounds.South)
	return mercator.Unproject(x0+x/float64(v.Width)*(x1-x0), y0+y/float64(v.Height)*(y1-y0))
}
