package main

import (
	"image/color"
	"math"

	"github.com/wisborg/osmbase/mercator"
	"github.com/wisborg/osmbase/perspective"
	"github.com/wisborg/osmbase/raster"
	"github.com/wisborg/osmbase/render"

	"github.com/wisborg/course"
	"github.com/wisborg/course/flight"
	"github.com/wisborg/course/mapstyle"
	"github.com/wisborg/course/routemap"
)

// A course flown is drawn in 3d at its height, not laid on the ground: an
// aircraft at 37,000 ft drawn over every ridge it passed was drawn driving
// across them. Only a flight is: a hike's altitude is a GPS's, tens of
// metres off either way, and drawn at it the line would float over the
// path in places and sink under it in others.

// aloftHeights is the height each of c's points is drawn at, in metres above
// sea level, when c has a flight in it with altitudes: within a flight, from
// stand to stand, its altitude and never below the ground there; anywhere
// else, the ground. nil when nothing in c was flown, or no altitude says how
// high.
//
// A flight tracker reports an aircraft on the ground at 0 wherever the
// airport is -- Queenstown's is 357 m up -- and a barometer reads a little
// low on the way down; the ground is the floor of both. A fix with no
// altitude in a flight is at the last one reported.
func aloftHeights(c *course.Course, ground func(render.Coord) (float64, bool)) []float64 {
	legs, err := flight.Legs(c, nil)
	if err != nil || len(legs) == 0 {
		return nil
	}
	flown := make([]bool, len(c.Points))
	measured := false
	for _, l := range legs {
		for i := max(l.Out.Index, 0); i <= l.In.Index && i < len(c.Points); i++ {
			flown[i] = true
			measured = measured || c.Points[i].HasElevation
		}
	}
	if !measured {
		return nil
	}
	hs := make([]float64, len(c.Points))
	last := math.NaN()
	for i, p := range c.Points {
		g, ok := ground(render.Coord{Lat: p.Lat, Lon: p.Lon})
		if !ok {
			g = 0
		}
		hs[i] = g
		if !flown[i] {
			last = math.NaN()
			continue
		}
		if p.HasElevation {
			last = p.Elevation
		}
		if last > g {
			hs[i] = last
		}
	}
	return hs
}

// groundOf is the height of the ground at a place, from src; never known
// without a source, where the ground is drawn level at sea level.
func groundOf(src render.HeightSource) func(render.Coord) (float64, bool) {
	return func(c render.Coord) (float64, bool) {
		if src == nil {
			return 0, false
		}
		const d = 0.00001
		v := render.View{Bounds: render.Bounds{West: c.Lon - d, East: c.Lon + d, South: c.Lat - d, North: c.Lat + d}, Width: 1, Height: 1}
		hs, err := render.Heights(src, v)
		if err != nil || len(hs) == 0 || math.IsNaN(float64(hs[0])) {
			return 0, false
		}
		return float64(hs[0]), true
	}
}

// aloft is a course's heights, looked up by place: a line's and a
// gradient's points are the course's own, and a marker between two of them
// takes the nearer's.
type aloft struct {
	at  map[render.Coord]float64
	pts []render.Coord
	hs  []float64
	top float64
}

func newAloft(c *course.Course, hs []float64) *aloft {
	a := &aloft{at: make(map[render.Coord]float64, len(hs)), hs: hs}
	for i, p := range c.Points {
		at := render.Coord{Lat: p.Lat, Lon: p.Lon}
		a.at[at] = hs[i]
		a.pts = append(a.pts, at)
		a.top = max(a.top, hs[i])
	}
	return a
}

// height is how high the course is drawn at c.
func (a *aloft) height(c render.Coord) float64 {
	if h, ok := a.at[c]; ok {
		return h
	}
	best, h := math.Inf(1), 0.0
	for i, p := range a.pts {
		if d := course.Metres(c.Lat, c.Lon, p.Lat, p.Lon); d < best {
			best, h = d, a.hs[i]
		}
	}
	return h
}

// locate is where c is seen at the course's height there.
func (a *aloft) locate(pic *perspective.Picture) func(render.Coord) (x, y float64, seen bool) {
	return func(c render.Coord) (float64, float64, bool) { return pic.LocateAt(c, a.height(c)) }
}

// aloftTop is how near the top of the picture the highest of a course drawn
// at its height may come: on the scale the picture's middle is 0 and its top
// edge 1, so a twentieth of the picture's height clear.
const aloftTop = 0.9

// cameraAloft is cameraFor for a course drawn at its height: the camera
// fitted to the ground under it, pts, with room kept above for the height
// -- as much as the highest of the course's points, aloft, needs to stay
// in the picture. A flight framed on its ground track alone had its cruise
// above the top of the picture.
//
// The camera's ground is taken to be the lowest of the course, which is
// where an aircraft left from: the room is reckoned before the terrain is
// read, and the difference is a few hundred metres under ten thousand.
func cameraAloft(v mapstyle.View, aspect float64, pts, aloft []render.Coord, hs []float64) (perspective.Camera, error) {
	floor := math.Inf(1)
	for _, h := range hs {
		floor = min(floor, h)
	}
	ex := v.Exaggeration
	if ex == 0 {
		ex = 1
	}
	top := 0.0
	for range 10 {
		cam, err := cameraRoom(v, aspect, pts, top)
		if err != nil {
			return cam, err
		}
		highest := math.Inf(-1)
		for i, p := range aloft {
			highest = max(highest, screenY(cam, p, (hs[i]-floor)*ex))
		}
		if highest <= aloftTop || top >= maxAloftRoom {
			return cam, nil
		}
		// From the picture's middle to its top is half its height.
		top = min(top+(highest-aloftTop)/2+0.01, maxAloftRoom)
	}
	return cameraRoom(v, aspect, pts, top)
}

// maxAloftRoom is the most of the picture kept above the ground for a
// course's height: past it the ground is a strip along the bottom.
const maxAloftRoom = 0.8

// screenY is how high in cam's picture a place up metres above the ground
// looked at appears: 0 in the middle, 1 at the top edge, -1 at the bottom;
// +Inf behind the camera. The projection is perspective's own -- the
// target's Mercator metres, the camera D back along its line of sight -- so
// the two agree, which a test holds them to.
func screenY(cam perspective.Camera, c render.Coord, up float64) float64 {
	const circumference = 40075016.686
	tx, ty := mercator.Project(cam.Target.Lon, cam.Target.Lat)
	scale := circumference * math.Cos(cam.Target.Lat*math.Pi/180)
	wx, wy := mercator.Project(c.Lon, c.Lat)
	east, north := (wx-tx)*scale, -(wy-ty)*scale
	h, p := cam.Heading*math.Pi/180, cam.Pitch*math.Pi/180
	f := [3]float64{math.Sin(h) * math.Cos(p), math.Cos(h) * math.Cos(p), -math.Sin(p)}
	u := [3]float64{math.Sin(h) * math.Sin(p), math.Cos(h) * math.Sin(p), math.Cos(p)}
	d := [3]float64{east + f[0]*cam.Distance, north + f[1]*cam.Distance, up + f[2]*cam.Distance}
	depth := d[0]*f[0] + d[1]*f[1] + d[2]*f[2]
	if depth <= 0 {
		return math.Inf(1)
	}
	fov := cam.FOV
	if fov == 0 {
		fov = perspective.DefaultFOV
	}
	return (d[0]*u[0] + d[1]*u[1] + d[2]*u[2]) / (depth * math.Tan(fov*math.Pi/360))
}

// hiddenAlpha is how strongly a stretch of the course behind a hill is
// drawn: enough to follow it, not so much as to be taken for in front.
const hiddenAlpha = 0.35

// edgeSteps is how many times an edge is halved to find where a line
// leaves the picture: a twelfth halving of a segment the height of a
// picture is under a pixel of it.
const edgeSteps = 12

// gradientBands is how many colours a gradient drawn in the air is drawn
// in: one stroke for each, every segment of its colour in it, rather than
// one for each of a thousand segments.
const gradientBands = 64

// drawAloft draws d's lines and gradients over pic at the course's heights,
// rather than on the ground under them: each point placed where it is seen
// at its height, a stretch behind a hill drawn faintly, and a line leaving
// the picture drawn to its edge. Halos go under every seen stretch first,
// then the lines, then the gradients, as render.Draw orders them.
func drawAloft(pic *perspective.Picture, d render.Drawing, a *aloft) {
	s := raster.NewSurfaceOn(pic.Image)
	var path raster.Path
	fill := func(ink color.RGBA, draw func()) {
		path.Reset()
		draw()
		if !path.Empty() {
			s.Fill(&path, ink)
		}
	}
	type stroke struct {
		pts    []render.Coord
		width  float64
		halo   float64
		haloIn color.RGBA
	}
	var all []stroke
	for _, l := range d.Lines {
		all = append(all, stroke{l.Points, l.Width, l.Halo, l.HaloInk})
	}
	for _, g := range d.Gradients {
		all = append(all, stroke{g.Points, g.Width, g.Halo, g.HaloInk})
	}
	for _, st := range all {
		if st.halo > 0 && st.width > 0 {
			fill(st.haloIn, func() {
				for _, seg := range a.segments(pic, st.pts) {
					if seg.seen {
						path.Stroke(seg.pts, raster.Stroke{Width: float32(st.width + 2*st.halo)})
					}
				}
			})
		}
	}
	for _, l := range d.Lines {
		if l.Width <= 0 {
			continue
		}
		segs := a.segments(pic, l.Points)
		for _, seen := range []bool{false, true} {
			ink := l.Ink
			if !seen {
				ink = routemap.Translucent(ink, hiddenAlpha)
			}
			fill(ink, func() {
				var phase float32
				for _, seg := range segs {
					if seg.seen == seen {
						phase = path.Stroke(seg.pts, raster.Stroke{Width: float32(l.Width), Dash: l.Dash, DashPhase: phase})
					}
				}
			})
		}
	}
	for _, g := range d.Gradients {
		drawGradientAloft(pic, g, a, fill, &path)
	}
}

// drawGradientAloft draws g at the course's heights: each segment in the
// colour of the mean of its ends' values, every segment of one of
// gradientBands colours in one stroke.
func drawGradientAloft(pic *perspective.Picture, g render.Gradient, a *aloft, fill func(color.RGBA, func()), path *raster.Path) {
	type band struct {
		t    int // -1 for no value
		seen bool
	}
	pieces := map[band][][]raster.Point{}
	for i := 0; i+1 < len(g.Points); i++ {
		v := (g.Values[i] + g.Values[i+1]) / 2
		b := band{t: -1}
		if !math.IsNaN(v) {
			b.t = int(math.Round(g.Scale.At(v) * gradientBands))
		}
		for _, seg := range a.segments(pic, g.Points[i:i+2]) {
			b.seen = seg.seen
			pieces[b] = append(pieces[b], seg.pts)
		}
	}
	for b, segs := range pieces {
		ink := g.Unknown
		if b.t >= 0 {
			t := float64(b.t) / gradientBands
			ink = g.Scale.Colour(g.Scale.Min + t*(g.Scale.Max-g.Scale.Min))
		}
		if !b.seen {
			ink = routemap.Translucent(ink, hiddenAlpha)
		}
		if ink.A == 0 {
			continue
		}
		fill(ink, func() {
			for _, pts := range segs {
				path.Stroke(pts, raster.Stroke{Width: float32(g.Width)})
			}
		})
	}
}

// aloftSegment is a run of a line as the picture shows it: its points in
// the picture's pixels, and whether it is seen or behind the ground.
type aloftSegment struct {
	pts  []raster.Point
	seen bool
}

// segments are pts placed at their heights, in runs seen and runs hidden,
// broken where the line leaves the picture and drawn up to its edge there.
// A segment is seen when both its ends are.
func (a *aloft) segments(pic *perspective.Picture, pts []render.Coord) []aloftSegment {
	type placed struct {
		x, y     float64
		in, seen bool
	}
	ps := make([]placed, len(pts))
	for i, p := range pts {
		h := a.height(p)
		x, y, in := pic.ProjectAt(p, h)
		_, _, seen := pic.LocateAt(p, h)
		ps[i] = placed{x, y, in, in && seen}
	}
	var out []aloftSegment
	var cur *aloftSegment
	add := func(seen bool, from, to raster.Point) {
		if cur == nil || cur.seen != seen || cur.pts[len(cur.pts)-1] != from {
			out = append(out, aloftSegment{pts: []raster.Point{from}, seen: seen})
			cur = &out[len(out)-1]
		}
		cur.pts = append(cur.pts, to)
	}
	pt := func(x, y float64) raster.Point { return raster.Point{X: float32(x), Y: float32(y)} }
	for i := 0; i+1 < len(ps); i++ {
		p, q := ps[i], ps[i+1]
		switch {
		case p.in && q.in:
			add(p.seen && q.seen, pt(p.x, p.y), pt(q.x, q.y))
		case p.in || q.in:
			x, y, ok := a.edge(pic, pts[i], pts[i+1], p.in)
			if !ok {
				continue
			}
			if p.in {
				add(p.seen, pt(p.x, p.y), pt(x, y))
			} else {
				add(q.seen, pt(x, y), pt(q.x, q.y))
			}
		}
	}
	return out
}

// edge is where the segment from p to q, one end in the picture and the
// other not, leaves it: found by halving, each point between at the height
// between its ends'. pIn says which end is in.
func (a *aloft) edge(pic *perspective.Picture, p, q render.Coord, pIn bool) (x, y float64, ok bool) {
	hp, hq := a.height(p), a.height(q)
	lo, hi := 0.0, 1.0
	if !pIn {
		lo, hi = 1, 0
	}
	for range edgeSteps {
		mid := (lo + hi) / 2
		c := render.Coord{Lat: p.Lat + (q.Lat-p.Lat)*mid, Lon: p.Lon + (q.Lon-p.Lon)*mid}
		if mx, my, in := pic.ProjectAt(c, hp+(hq-hp)*mid); in {
			lo, x, y, ok = mid, mx, my, true
		} else {
			hi = mid
		}
	}
	return x, y, ok
}
