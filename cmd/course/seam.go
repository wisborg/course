package main

import (
	"image"
	"image/color"
	"image/draw"
	"math"
	"slices"
	"sort"
	"strings"

	"golang.org/x/image/font"
	"golang.org/x/image/math/fixed"

	"github.com/spf13/cobra"

	"github.com/wisborg/osmbase/mercator"
	"github.com/wisborg/osmbase/render"
	"github.com/wisborg/osmbase/slice"
	"github.com/wisborg/osmbase/terrain"

	"github.com/wisborg/course"
	"github.com/wisborg/course/routemap"
)

// A flat map of a course that crosses the antimeridian -- a flight from
// Sydney to San Francisco, a year of flights round the Pacific -- was fitted
// to the course's longitudes as numbers, -122 to 151, and so drew the whole
// world the other way round, with the Pacific crossings running off both
// edges of the picture. osmbase draws no view across the meridian: it
// renders the two sides, and its caller joins them.
//
// So the map is drawn in a frame turned about the poles, its longitudes
// shifted to put the middle of the course at 0°: in it the course is a
// rectangle like any other, and everything drawn over the map -- the lines,
// markers, labels, legend -- is drawn as on any map. Only the map under it
// is drawn at the ground's own longitudes, as the two views either side of
// the meridian, joined edge to edge.

// seamShift is how far east to turn the frame for the courses and drawn
// references, in degrees: the middle of the narrowest band of longitude
// that holds them all, where that band crosses the antimeridian, and 0
// where it does not -- every course that does not cross it is drawn as it
// always was.
func seamShift(cs []*course.Course, refs []routemap.Reference) float64 {
	var lons []float64
	for _, c := range cs {
		for _, p := range c.Points {
			lons = append(lons, wrapLon(p.Lon))
		}
	}
	for _, r := range refs {
		for _, piece := range r.Drawn() {
			for _, p := range piece {
				lons = append(lons, wrapLon(p.Lon))
			}
		}
	}
	if len(lons) < 2 {
		return 0
	}
	sort.Float64s(lons)
	// The band is the world less its widest gap. The gap round the back,
	// from the easternmost to the westernmost, is the band as the numbers
	// have it, which needs no turning.
	wrapGap := lons[0] + 360 - lons[len(lons)-1]
	best, at := wrapGap, -1
	for i := 1; i < len(lons); i++ {
		if g := lons[i] - lons[i-1]; g > best {
			best, at = g, i
		}
	}
	if at < 0 {
		return 0
	}
	west, east := lons[at], lons[at-1]+360
	return wrapLon((west + east) / 2)
}

// wrapLon is lon in -180 to 180, 180 itself becoming -180's neighbour as
// itself.
func wrapLon(lon float64) float64 {
	lon = math.Mod(lon+180, 360)
	if lon < 0 {
		lon += 360
	}
	return lon - 180
}

// shiftCourse is c in the frame turned by shift: a copy, its points' own
// longitudes left as they were.
func shiftCourse(c *course.Course, shift float64) *course.Course {
	s := *c
	s.Points = append([]course.Point(nil), c.Points...)
	for i := range s.Points {
		s.Points[i].Lon = wrapLon(s.Points[i].Lon - shift)
	}
	return &s
}

// shiftRefs are refs in the frame turned by shift, as shiftCourse.
func shiftRefs(refs []routemap.Reference, shift float64) []routemap.Reference {
	turn := func(pts []render.Coord) []render.Coord {
		out := make([]render.Coord, len(pts))
		for i, p := range pts {
			out[i] = render.Coord{Lat: p.Lat, Lon: wrapLon(p.Lon - shift)}
		}
		return out
	}
	out := make([]routemap.Reference, len(refs))
	for i, r := range refs {
		out[i] = r
		out[i].Points = turn(r.Points)
		out[i].Apart = nil
		for _, piece := range r.Apart {
			out[i].Apart = append(out[i].Apart, turn(piece))
		}
	}
	return out
}

// half is one of the views a map is drawn from, at the ground's own
// longitudes, and where in the picture its left edge goes.
type half struct {
	v render.View
	x int
}

// halves are the views a picture of frame, the frame turned by shift, is
// drawn from at the ground's own longitudes: frame itself, turned back,
// where that does not cross the antimeridian, and otherwise its two sides,
// each a whole number of pixels wide. The frame is given back moved by the
// part of a pixel that makes the sides meet the meridian at a pixel's edge,
// so the map and what is drawn over it agree to the pixel.
func halves(frame render.View, shift float64) (render.View, []half) {
	if shift == 0 {
		return frame, []half{{v: frame}}
	}
	w := float64(frame.Width)
	span := frame.Bounds.East - frame.Bounds.West
	west := wrapLon(frame.Bounds.West + shift)
	if west == 180 {
		west = -180
	}
	east := west + span
	whole := func(west float64) []half {
		v := frame
		v.Bounds.West, v.Bounds.East = west, west+span
		return []half{{v: v}}
	}
	if east <= 180 {
		return frame, whole(west)
	}
	perPixel := span / w
	left := int(math.Round((180 - west) / perPixel))
	switch {
	case left <= 0:
		return frame, whole(west - 360)
	case left >= frame.Width:
		// A hair west, to end at the meridian.
		frame.Bounds.West = wrapLon(180 - span - shift)
		frame.Bounds.East = frame.Bounds.West + span
		return frame, whole(180 - span)
	}
	lv, rv := frame, frame
	lv.Width, rv.Width = left, frame.Width-left
	lv.Bounds.West, lv.Bounds.East = 180-float64(left)*perPixel, 180
	rv.Bounds.West, rv.Bounds.East = -180, -180+float64(rv.Width)*perPixel
	frame.Bounds.West = wrapLon(lv.Bounds.West - shift)
	frame.Bounds.East = frame.Bounds.West + span
	return frame, []half{{v: lv}, {v: rv, x: left}}
}

// viewsOf are the halves' views.
func viewsOf(hs []half) []render.View {
	vs := make([]render.View, len(hs))
	for i, h := range hs {
		vs[i] = h.v
	}
	return vs
}

// lifting is which names basemap takes off the map into its result.
type lifting int

const (
	// liftNone draws every name on the map.
	liftNone lifting = iota
	// liftPlaces takes the places' names off, placed as on any map.
	liftPlaces
	// liftAll takes every name off, placed as if the map went on past
	// its edges.
	liftAll
)

// joinedBasemap is basemap drawn from each half and joined into one picture
// of the frame. Its result says what the two said together: how much of
// the picture the map and terrain cover, as shares of the whole, and every
// elevation source either credits, once.
//
// Each side leaves out the names of places that would run off it -- at the
// meridian too, where the picture goes on, leaving a gap down the middle of
// the Pacific: Fiji, astride it; Auckland, whose name reaches over it. So
// the sides' place names are taken off them, placed as each placed them,
// and to them are added those that cross the meridian, from a narrow strip
// either side of it rendered placing names as if the map went on: each where
// it clears the names already there. Names along lines -- roads, contour
// heights -- stay on their side, and the few across the meridian, mostly
// ocean, are left out.
func joinedBasemap(cmd *cobra.Command, src *slice.Source, m slice.Manifest, ts *terrain.Store, frame render.View, shift float64, hs []half, p render.Palette, labelSize float64) (*image.RGBA, *render.Result, error) {
	if len(hs) == 1 {
		return basemap(cmd, src, m, ts, hs[0].v, p, labelSize, nil, liftNone)
	}
	img := image.NewRGBA(image.Rect(0, 0, frame.Width, frame.Height))
	var joined *render.Result
	var sides [][]seamName
	for side, h := range hs {
		part, res, err := basemap(cmd, src, m, ts, h.v, p, labelSize, nil, liftPlaces)
		if err != nil {
			return nil, nil, err
		}
		draw.Draw(img, image.Rect(h.x, 0, h.x+h.v.Width, frame.Height), part, image.Point{}, draw.Src)
		if res == nil {
			continue
		}
		sides = append(sides, liftedPlaces(res, side))
		share := float64(h.v.Width) / float64(frame.Width)
		if joined == nil {
			joined = &render.Result{Zoom: res.Zoom, ContinuousZoom: res.ContinuousZoom, Attribution: res.Attribution, TerrainZoom: res.TerrainZoom, ContourInterval: res.ContourInterval}
		}
		joined.Covered += share * res.Covered
		joined.Overzoomed += share * res.Overzoomed
		joined.TerrainCovered += share * res.TerrainCovered
		joined.TilesRequested += res.TilesRequested
		joined.TilesDrawn += res.TilesDrawn
		joined.TerrainNotice = joinNotices(joined.TerrainNotice, res.TerrainNotice)
		joined.ContourInterval = max(joined.ContourInterval, res.ContourInterval)
	}
	if joined == nil {
		return img, nil, nil
	}
	joined.Image = img
	var across []seamName
	for side, strip := range seamStrips(hs) {
		// Names only: no terrain to shade a picture thrown away.
		_, res, err := basemap(cmd, src, m, nil, strip, p, labelSize, nil, liftAll)
		if err != nil {
			return nil, nil, err
		}
		across = append(across, liftedPlaces(res, side)...)
	}
	names := placeSeamNames(frame, shift, sides, across, hs[1].x)
	drawSeamNames(img, names, p)
	return img, joined, nil
}

// seamStrips are narrow views either side of the meridian, at the halves'
// scale: wide enough to hold the place of any name reaching over it.
func seamStrips(hs []half) []render.View {
	l, r := hs[0].v, hs[1].v
	w := min(max(256, (l.Width+r.Width)/8), l.Width, r.Width)
	per := (l.Bounds.East - l.Bounds.West) / float64(l.Width)
	ls, rs := l, r
	ls.Width, rs.Width = w, w
	ls.Bounds.West = 180 - float64(w)*per
	rs.Bounds.East = -180 + float64(w)*per
	return []render.View{ls, rs}
}

// seamName is a place's name one side of a joined map lifted off itself,
// and which side.
type seamName struct {
	render.PointLabel
	side int
}

// liftedPlaces are the places' names res lifted, most important first.
func liftedPlaces(res *render.Result, side int) []seamName {
	if res == nil {
		return nil
	}
	out := make([]seamName, len(res.PointLabels))
	for i := range res.PointLabels {
		out[i] = seamName{PointLabel: res.PointLabels[i], side: side}
	}
	return out
}

// placedName is a name where it is drawn on the joined picture: the start
// of its text, on its baseline.
type placedName struct {
	seamName
	x, y int
}

// placeSeamNames are the names that go on the joined picture of frame, the
// frame turned by shift, whose sides meet at pixel seam: every name of each
// side, each where its side put it, and then each name of across whose
// text crosses the seam, where it clears every name already taken and
// stays on the picture. A side's names never overlap one another, nor
// reach over the seam, so it is only names across it that are left out.
func placeSeamNames(frame render.View, shift float64, sides [][]seamName, across []seamName, seam int) []placedName {
	r, err := frame.Resolve()
	if err != nil {
		return nil
	}
	const pad = render.DefaultLabelPadding
	place := func(n seamName) (placedName, image.Rectangle, bool) {
		if n.Face == nil {
			return placedName{}, image.Rectangle{}, false
		}
		w := font.MeasureString(n.Face, n.Text).Ceil()
		m := n.Face.Metrics()
		asc, desc := m.Ascent.Ceil(), m.Descent.Ceil()
		// A side gives the middle of the name's box; its text starts half
		// its width left of that, on a baseline below the middle by half
		// the ascent less the descent.
		cx, cy := r.WorldPixel(mercator.Project(wrapLon(n.At.Lon-shift), n.At.Lat))
		x, y := int(math.Round(cx)), int(math.Round(cy+float64(asc-desc)/2))
		box := image.Rect(x-w/2-pad, y-asc-pad, x+w/2+pad, y+desc+pad)
		return placedName{seamName: n, x: x - w/2, y: y}, box, true
	}
	var taken []image.Rectangle
	var out []placedName
	for _, side := range sides {
		for _, n := range side {
			if p, box, ok := place(n); ok {
				taken = append(taken, box)
				out = append(out, p)
			}
		}
	}
	picture := image.Rect(0, 0, frame.Width, frame.Height)
	for _, n := range across {
		p, box, ok := place(n)
		if !ok || box.Min.X >= seam || box.Max.X <= seam || !box.In(picture) || slices.ContainsFunc(taken, box.Overlaps) {
			continue
		}
		taken = append(taken, box)
		out = append(out, p)
	}
	return out
}

// drawSeamNames draws the names placed on img as a render draws a place's
// name on a flat map: in the palette's label ink, its quieter one for a
// minor place, or its boundary ink for a country or a state, with no halo.
func drawSeamNames(img *image.RGBA, names []placedName, p render.Palette) {
	for _, n := range names {
		ink := p.Label
		switch {
		case n.Political && p.BoundaryLabel != (color.RGBA{}):
			ink = p.BoundaryLabel
		case n.Minor && p.LabelMinor != (color.RGBA{}):
			ink = p.LabelMinor
		}
		d := font.Drawer{Dst: img, Src: image.NewUniform(ink), Face: n.Face, Dot: fixed.P(n.x, n.y)}
		d.DrawString(n.Text)
	}
}

// joinNotices is the elevation sources of two notices, each once, in the
// order they come: a notice is its sources joined by "; ".
func joinNotices(a, b string) string {
	if a == "" || a == b {
		return b
	}
	if b == "" {
		return a
	}
	parts := strings.Split(a, "; ")
	seen := map[string]bool{}
	for _, s := range parts {
		seen[s] = true
	}
	for _, s := range strings.Split(b, "; ") {
		if !seen[s] {
			parts = append(parts, s)
			seen[s] = true
		}
	}
	return strings.Join(parts, "; ")
}
