// Package routemap decides what of a course is drawn over a map, and how:
// which points make the line, where it is dashed for want of data, where the
// start, the finish and the distance markers go. osmbase's render.Draw puts
// the result on the picture; nothing here draws a pixel.
package routemap

import (
	"fmt"
	"image/color"
	"math"
	"sort"
	"time"

	"github.com/wisborg/osmbase/mercator"
	"github.com/wisborg/osmbase/render"

	"github.com/wisborg/course"
)

// Inks are the colours a course is drawn in. Halo is the band round every
// line and marker, and is usually the map's own background, so the course
// reads over the map's texture rather than merging into it.
type Inks struct {
	Route, Gap, Start, Finish, Marker, Halo color.RGBA
}

// InksFor are the inks for a palette: its overlay's, which osmbase checks for
// contrast against that palette.
func InksFor(p render.Palette, o render.Overlay) Inks {
	return Inks{Route: o.Foreground, Gap: o.Dim, Start: o.Accent, Finish: o.Highlight, Marker: o.Dim, Halo: p.Background}
}

// sizes are how big the markers are drawn and the halo round them: 1 is
// sized for a picture about a thousand pixels across. A line's size is its
// Look's. line is the width lines were drawn at before they had a Look, and
// sizes the departure padding still measured against.
func sizes(scale float64) (line, halo, dot, small float64) {
	return 4 * scale, 2 * scale, 6 * scale, 3.5 * scale
}

// Marks are how a course's markers are drawn. The zero value is the dots
// they always were, each with its word or number beside it.
type Marks struct {
	// Pins draws the start and the finish as balloon pins, green with a
	// "play" triangle and red with a checkered head, in place of dots and
	// the words "Start" and "Finish": the pin says which end it is. A
	// course that ends where it started has one pin for both.
	Pins bool
	// Places draws several activities' ends as a small white disc ringed
	// in near black for each place, the same for a start and a finish, in
	// place of pins or dots: for a network of flights, where most places
	// are both and a pin for each would be larger than the country it
	// stands in. A single course's ends are dots with it.
	Places bool
	// Distance is what a distance marker is drawn as: render.ShapeDot, the
	// zero value, for a dot with its number beside it, or
	// render.ShapeNumberDisc, ShapeNumberPin or ShapeNumberRing for the
	// number inside the marker.
	Distance render.MarkerShape
}

// endPin and numberSize are a pin's head and a numbered marker's least
// radius, in dots: big enough for the symbol in a head to read, at a map's
// own scale.
const (
	endPin     = 1.8
	numberSize = 1.15
)

// Drawing is the course as lines and markers over a picture of v, its line
// drawn in look, its distance markers placed as sp says and its markers drawn
// as mk says. A gap in the recording is drawn as wide and as opaque, but
// always dashed and in the gap's ink, so it is never taken for where the
// course went.
func Drawing(c *course.Course, v render.View, inks Inks, look Look, sp Spacing, mk Marks, scale float64) render.Drawing {
	return SectionDrawing(c, 0, len(c.Points)-1, v, inks, look, sp, mk, scale)
}

// SectionDrawing is Drawing of the course's points from to to alone -- the
// stretch a detailed map is of -- drawn as part of the whole course rather
// than as a course of its own: its distance markers are counted from the
// course's start, and only an end of the course the section reaches has its
// pin. Unless sp says how far apart, the markers are as far apart as suits
// the section's length, as they would be on a map of a course that long: a
// map of two kilometres of a marathon has a marker each kilometre, at 13 and
// 14, where the marathon's map has one every four. The section's own ends
// are where the line stops; Context draws the rest of the course beside it.
//
// The start and the finish are still the drawing's last two markers, an
// end the section does not reach placed with no size and no label, so a
// caller can count on that.
func SectionDrawing(c *course.Course, from, to int, v render.View, inks Inks, look Look, sp Spacing, mk Marks, scale float64) render.Drawing {
	if scale <= 0 {
		scale = 1
	}
	_, halo, dot, small := sizes(scale)
	var d render.Drawing
	if len(c.Points) == 0 {
		return d
	}
	from, to = max(from, 0), min(to, len(c.Points)-1)
	if to < from {
		return d
	}
	for _, run := range runs(c.Points[from:to+1], gapThreshold(c), v) {
		if run.gap {
			l := look.line(run.points, inks.Gap, inks.Halo, scale)
			l.Dash = []float32{float32(3 * l.Width), float32(2 * l.Width)}
			d.Lines = append(d.Lines, l)
			continue
		}
		d.Lines = append(d.Lines, look.line(run.points, inks.Route, inks.Halo, scale))
	}

	first, last := c.Points[0], c.Points[len(c.Points)-1]
	hasStart, hasFinish := from == 0, to == len(c.Points)-1
	ends := []render.Coord{{Lat: first.Lat, Lon: first.Lon}, {Lat: last.Lat, Lon: last.Lon}}
	under := func(at render.Coord, end int, drawn bool) bool {
		return drawn && pixelDistance(v, at, ends[end]) < 1.5*endPin*dot
	}
	lo, hi := c.Points[from].Distance-first.Distance, c.Points[to].Distance-first.Distance
	if sp.Every == 0 {
		unit := sp.Unit
		if !(unit > 0) {
			unit = 1000
		}
		if sp.Every = MarkerInterval((hi-lo)/unit*1000) / 1000 * unit; sp.Every == 0 {
			sp.Every = -1 // too short for one
		}
	}
	for _, m := range DistanceMarkersEvery(c, sp) {
		if m.Along < lo || m.Along > hi {
			continue
		}
		// A pin is far bigger than a dot, and a distance marker a few
		// hundred metres from an end -- the last kilometre before a finish
		// three hundred metres on -- was drawn under it, its number hidden
		// by the pin's head. It is left out: the pin marks that place.
		if mk.Pins && (under(m.At, 0, hasStart) || under(m.At, 1, hasFinish)) {
			continue
		}
		d.Markers = append(d.Markers, distanceMarker(m, mk, inks, small, halo, dot))
	}
	start := render.Marker{At: ends[0], Ink: inks.Start, Radius: dot, Halo: halo, HaloInk: inks.Halo, Label: "Start"}
	finish := render.Marker{At: ends[1], Ink: inks.Finish, Radius: dot, Halo: halo, HaloInk: inks.Halo, Label: "Finish"}
	together := hasStart && hasFinish && pixelDistance(v, start.At, finish.At) < 3*dot
	if mk.Pins {
		// The pin says which end it is, so the words go. A loop's two
		// pins, one over the other, would hide one end; it gets one pin
		// for both, and the finish none. The finish is still placed,
		// with no size, so a caller can count on the last two markers
		// being the finish and the start.
		start.Shape, finish.Shape = render.ShapeStartPin, render.ShapeFinishPin
		start.Radius, finish.Radius = endPin*dot, endPin*dot
		start.Halo, finish.Halo = halo*0.75, halo*0.75
		start.Label, finish.Label = "", ""
		if together {
			start.Shape, finish.Radius = render.ShapeStartFinishPin, 0
		}
	} else if together {
		// A loop ends where it started, and two labels on one dot are
		// one label written over the other. The finish dot goes down
		// first and without a label, so the start's dot is on top and
		// carries both.
		finish.Label, start.Label = "", "Start and finish"
	}
	// An end the section does not reach is not on its map: a pin there
	// would say the course started or finished where the section only
	// joins the rest of it.
	if !hasStart {
		start = unseen(start)
	}
	if !hasFinish {
		finish = unseen(finish)
	}
	d.Markers = append(d.Markers, finish, start)
	return d
}

// unseen is m placed and not drawn: no size, no halo, no words.
func unseen(m render.Marker) render.Marker {
	m.Radius, m.Halo, m.Label, m.Text = 0, 0, "", ""
	return m
}

// Context is the course outside its points from to to, for a map of that
// section: Faint, so where the course comes back through the section's map
// -- or leaves it and joins it -- is seen without being taken for the
// section. Its lines go under the section's.
func Context(c *course.Course, from, to int, v render.View, inks Inks, look Look, scale float64) []render.Line {
	if len(c.Points) == 0 {
		return nil
	}
	from, to = max(from, 0), min(to, len(c.Points)-1)
	return append(Faint(c, 0, from, v, inks, look, scale), Faint(c, to, len(c.Points)-1, v, inks, look, scale)...)
}

// Faint is the course's points from to to drawn thin and in the gap's ink,
// as translucent as look and without a halo: the rest of a course round a
// section, or the shadow on the ground of a flight drawn in the air.
func Faint(c *course.Course, from, to int, v render.View, inks Inks, look Look, scale float64) []render.Line {
	if scale <= 0 {
		scale = 1
	}
	from, to = max(from, 0), min(to, len(c.Points)-1)
	if to-from < 1 {
		return nil
	}
	thin := look
	thin.Width, thin.Halo = look.Width*0.5, 0
	var out []render.Line
	for _, run := range runs(c.Points[from:to+1], gapThreshold(c), v) {
		l := thin.line(run.points, inks.Gap, inks.Halo, scale)
		if run.gap {
			l.Dash = []float32{float32(3 * l.Width), float32(2 * l.Width)}
		}
		out = append(out, l)
	}
	return out
}

// distanceMarker is the marker drawn for m, as mk says: a dot with the
// number beside it, or a marker with the number inside.
func distanceMarker(m Marker, mk Marks, inks Inks, small, halo, dot float64) render.Marker {
	out := render.Marker{At: m.At, Ink: inks.Marker, Radius: small, Halo: halo, HaloInk: inks.Halo, Label: m.Label}
	if mk.Distance == render.ShapeDot {
		return out
	}
	out.Shape, out.Text, out.Label = mk.Distance, m.Label, ""
	out.Radius, out.Halo = numberSize*dot, halo*0.6
	return out
}

// run is a stretch of the line drawn one way: recorded, or a gap across
// which nothing was.
type run struct {
	points []render.Coord
	gap    bool
}

// minPixel is how far apart, in pixels, the points kept for the line are. A
// marathon is sixteen thousand fixes; at the scale of a picture most of them
// are the same pixel, and a line through them is the same line.
const minPixel = 1.0

// runs are a course's points as its line in stretches: a recording is broken
// where it has a gap, and the gap is its own stretch, dashed. gapAfter is the
// whole course's gapThreshold, so a section is broken where its course is.
//
// A gap is two fixes further apart in time than the recording's own rhythm
// -- five times its usual interval, and at least a minute -- and in space
// than a few hundred metres. A tunnel, a watch that lost the satellites, a
// flight over an ocean no receiver hears: the straight line between the two
// fixes is not where the course went, only that it got from one to the
// other, and drawing it solid would say more than the file does. A plan has
// no clock and no gaps.
func runs(points []course.Point, gapAfter time.Duration, v render.View) []run {
	var out []run
	cur := run{}
	var lastPx [2]float64
	flush := func() {
		if len(cur.points) >= 2 {
			out = append(out, cur)
		}
	}
	for i, p := range points {
		at := render.Coord{Lat: p.Lat, Lon: p.Lon}
		px := pixel(v, at)
		if i > 0 && gapAfter > 0 {
			prev := points[i-1]
			if p.Elapsed-prev.Elapsed > gapAfter && course.Metres(prev.Lat, prev.Lon, p.Lat, p.Lon) > 300 {
				prevAt := render.Coord{Lat: prev.Lat, Lon: prev.Lon}
				if n := len(cur.points); n == 0 || cur.points[n-1] != prevAt {
					cur.points = append(cur.points, prevAt)
				}
				flush()
				out = append(out, run{points: []render.Coord{prevAt, at}, gap: true})
				cur = run{points: []render.Coord{at}}
				lastPx = px
				continue
			}
		}
		last := i == len(points)-1
		if len(cur.points) == 0 || last || math.Hypot(px[0]-lastPx[0], px[1]-lastPx[1]) >= minPixel {
			cur.points = append(cur.points, at)
			lastPx = px
		}
	}
	flush()
	return out
}

// gapThreshold is the pause between two fixes that is a gap in the
// recording, or 0 for a course with no clock.
func gapThreshold(c *course.Course) time.Duration {
	if !c.Timed || len(c.Points) < 3 {
		return 0
	}
	steps := make([]time.Duration, 0, len(c.Points)-1)
	for i := 1; i < len(c.Points); i++ {
		steps = append(steps, c.Points[i].Elapsed-c.Points[i-1].Elapsed)
	}
	sort.Slice(steps, func(a, b int) bool { return steps[a] < steps[b] })
	return max(5*steps[len(steps)/2], time.Minute)
}

func pixel(v render.View, at render.Coord) [2]float64 {
	x0, y0 := mercator.Project(v.Bounds.West, v.Bounds.North)
	x1, y1 := mercator.Project(v.Bounds.East, v.Bounds.South)
	x, y := mercator.Project(at.Lon, at.Lat)
	return [2]float64{(x - x0) / (x1 - x0) * float64(v.Width), (y - y0) / (y1 - y0) * float64(v.Height)}
}

func pixelDistance(v render.View, a, b render.Coord) float64 {
	pa, pb := pixel(v, a), pixel(v, b)
	return math.Hypot(pa[0]-pb[0], pa[1]-pb[1])
}

// Marker is a distance marker: where it goes, what it says, and how far
// from the course's start it is, in metres.
type Marker struct {
	At    render.Coord
	Label string
	Along float64
}

// MarkerInterval is how far apart distance markers go on a course of total
// metres, or 0 for none.
//
// The table the Python original settled on, which reads well on a map a
// thousand pixels across: none on a course too short for one, every
// kilometre to a half marathon's worth less a little, then wider so a
// marathon is ten markers rather than forty.
func MarkerInterval(total float64) float64 {
	km := total / 1000
	switch {
	case km < 1.2:
		return 0
	case km < 15:
		return 1000
	case km < 21:
		return 2000
	case km < 25:
		return 3000
	case km < 41:
		return 4000
	case km < 50:
		return 5000
	}
	return 10000
}

// DistanceMarkers are the markers along a course whose every point has a
// recorded distance, at MarkerInterval apart, each placed between the two
// fixes either side of its distance in proportion. A course without recorded
// distance has none: they would be computed from the line, and the file did
// not say how far anybody went.
func DistanceMarkers(c *course.Course) []Marker { return DistanceMarkersEvery(c, Spacing{}) }

// Spacing is where distance markers go and what they say.
type Spacing struct {
	// Every is how far apart they are, in metres: 0 for MarkerInterval's,
	// applied to the course's length in Unit, and less than 0 for none.
	Every float64
	// Unit is how many metres the distance unit is -- 1000 for kilometres,
	// 1609.344 for miles -- and what a marker counts in; 0 is kilometres.
	Unit float64
}

// DistanceMarkersEvery is DistanceMarkers as sp says: so far apart, and
// numbered in its unit.
func DistanceMarkersEvery(c *course.Course, sp Spacing) []Marker {
	if len(c.Points) < 2 || sp.Every < 0 {
		return nil
	}
	for _, p := range c.Points {
		if !p.HasDistance {
			return nil
		}
	}
	unit := sp.Unit
	if !(unit > 0) {
		unit = 1000
	}
	first, last := c.Points[0], c.Points[len(c.Points)-1]
	every := sp.Every
	if every == 0 {
		// The same spacing for the course's length in its unit: a mile
		// apart on a ten-mile run, as a kilometre on a ten-kilometre one.
		every = MarkerInterval((last.Distance-first.Distance)/unit*1000) / 1000 * unit
	}
	if every == 0 {
		return nil
	}
	var out []Marker
	next := first.Distance + every
	for i := 1; i < len(c.Points); i++ {
		a, b := c.Points[i-1], c.Points[i]
		for next <= b.Distance && next < last.Distance {
			if next <= a.Distance || b.Distance == a.Distance {
				next += every
				continue
			}
			f := (next - a.Distance) / (b.Distance - a.Distance)
			out = append(out, Marker{
				At:    render.Coord{Lat: a.Lat + f*(b.Lat-a.Lat), Lon: a.Lon + f*(b.Lon-a.Lon)},
				Label: markerLabel((next - first.Distance) / unit),
				Along: next - first.Distance,
			})
			next += every
		}
	}
	return out
}

// markerLabel is a marker's distance in its unit: whole, or to a tenth
// where markers are a fraction of a unit apart.
func markerLabel(d float64) string {
	d = math.Round(d*10) / 10
	if d == math.Trunc(d) {
		return fmt.Sprintf("%.0f", d)
	}
	return fmt.Sprintf("%.1f", d)
}
