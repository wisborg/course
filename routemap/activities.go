package routemap

import (
	"fmt"
	"image/color"
	"strings"

	"github.com/wisborg/osmbase/render"

	"github.com/wisborg/course"
)

// ActivityInks are the inks several activities drawn on one map are told
// apart by, in turn: the course's own route ink first, so one activity looks
// as a course always has, then a blue, a purple, a green, a petrol and a
// plum; a seventh activity takes the first ink again, told apart by its
// number. None is any of
// the references' inks -- pink, orange, teal, brown -- or a course's start,
// finish or gap ink, so an activity is never taken for a reference or for a
// gap in another; each is checked against the palette's land, water and
// background.
func ActivityInks(p render.Palette, o render.Overlay) []color.RGBA {
	route := InksFor(p, o).Route
	if luminance(p.Land) < 0.5 {
		return []color.RGBA{
			route,
			{R: 0x90, G: 0xCA, B: 0xF9, A: 0xff}, // light blue
			{R: 0xCE, G: 0x93, B: 0xD8, A: 0xff}, // light purple
			{R: 0xA5, G: 0xD6, B: 0xA7, A: 0xff}, // light green
			{R: 0x80, G: 0xDE, B: 0xEA, A: 0xff}, // light cyan
			{R: 0xFF, G: 0xE0, B: 0x82, A: 0xff}, // light amber
		}
	}
	return []color.RGBA{
		route,
		{R: 0x15, G: 0x65, B: 0xC0, A: 0xff}, // blue
		{R: 0x6A, G: 0x1B, B: 0x9A, A: 0xff}, // purple
		{R: 0x2E, G: 0x6B, B: 0x1E, A: 0xff}, // green
		{R: 0x00, G: 0x60, B: 0x80, A: 0xff}, // petrol
		{R: 0x88, G: 0x0E, B: 0x4F, A: 0xff}, // plum
	}
}

// ActivitiesDrawing is several activities on one map: each its own line in
// its own ink from actInks and look from looks, its own distance markers,
// and its start and finish, numbered from 1 in the order given.
//
// Where one activity ends and the next begins -- the run to a parkrun, the
// parkrun, the run home -- their ends are one place, and a dot and a label
// for each would be drawn over one another into something nobody can read.
// So ends at one place are one marker, labelled with all of them in order:
// "Finish 1 · Start and finish 2 · Start 3". It is the start's ink if
// anything starts there, and the finish's otherwise.
//
// A flight's ends are its airports, and an airport is one place however
// far apart the stands its flights used: a year of flights from home is one
// marker at home, labelled with the airport's code, SYD, not with the dozen
// flights that left and reached it -- the legend says which those were.
// Places whose markers would be drawn over one another, three airports of
// an island on a map of the world, are one marker too, labelled with each:
// "ZQN · IVC · SZS".
func ActivitiesDrawing(acts []*course.Course, v render.View, inks Inks, actInks []color.RGBA, looks []Look, sp Spacing, mk Marks, scale float64) render.Drawing {
	if scale <= 0 {
		scale = 1
	}
	_, halo, dot, _ := sizes(scale)
	var d render.Drawing
	var ends []end
	for i, a := range acts {
		if len(a.Points) == 0 {
			continue
		}
		own := inks
		own.Route = actInks[i%len(actInks)]
		one := Drawing(a, v, own, looks[i%len(looks)], sp, mk, scale)
		d.Lines = append(d.Lines, one.Lines...)
		// Drawing's last two markers are the finish and the start; the
		// ends are drawn here instead, together.
		d.Markers = append(d.Markers, one.Markers[:len(one.Markers)-2]...)
		first, last := a.Points[0], a.Points[len(a.Points)-1]
		var from, to string
		if f := a.Flights; len(f) > 0 {
			from, to = f[0].From, f[len(f)-1].To
		}
		ends = append(ends,
			end{at: render.Coord{Lat: first.Lat, Lon: first.Lon}, n: i + 1, start: true, code: from},
			end{at: render.Coord{Lat: last.Lat, Lon: last.Lon}, n: i + 1, finish: true, code: to})
	}
	// Markers closer than apart are drawn over one another: a pin's head is
	// wide, a place's ring small.
	apart := 3 * dot
	if mk.Places {
		apart = 2 * placeSize * dot
	}
	var finishes, starts []render.Marker
	for _, g := range clusters(placesOf(ends), v, apart) {
		m := render.Marker{At: g.at, Ink: inks.Finish, Radius: dot, Halo: halo, HaloInk: inks.Halo, Label: g.label()}
		anyStart, anyFinish := g.has()
		switch {
		case mk.Places:
			// A ring, the same for a start and a finish: in a network most
			// places are both, and the lines say where each went.
			m.Shape, m.Radius, m.Halo = render.ShapeNumberRing, placeSize*dot, halo*0.75
			m.Ink = placeInk(inks)
		case mk.Pins:
			// Pins, keeping their labels: with several activities the
			// numbers say whose end it is, which no pin can.
			m.Radius, m.Halo = endPin*dot, halo*0.75
			switch {
			case anyStart && anyFinish:
				m.Shape = render.ShapeStartFinishPin
			case anyStart:
				m.Shape = render.ShapeStartPin
			default:
				m.Shape = render.ShapeFinishPin
			}
		}
		if anyStart {
			if !mk.Places {
				m.Ink = inks.Start
			}
			starts = append(starts, m)
		} else {
			finishes = append(finishes, m)
		}
	}
	// Starts on top, as a single course's is.
	d.Markers = append(append(d.Markers, finishes...), starts...)
	return d
}

// placeSize is a place's ring's radius, in dots: small, so that a network's
// airports are points on it and not balloons over it.
const placeSize = 0.8

// placeInk is a place's ring and its name: near black on a light map, near
// white on a dark one, as the halo is not.
func placeInk(inks Inks) color.RGBA {
	if luminance(inks.Halo) < 0.5 {
		return color.RGBA{R: 0xEC, G: 0xEF, B: 0xF1, A: 0xff}
	}
	return color.RGBA{R: 0x26, G: 0x32, B: 0x38, A: 0xff}
}

// end is an activity's start or finish: where it is, whose, and the
// airport's code where it is a flight's and the file names it.
type end struct {
	at            render.Coord
	n             int
	start, finish bool
	code          string
}

// place is the ends at one place: one airport's, or one end with no code.
type place struct {
	at   render.Coord
	code string
	ends []end
}

// placesOf groups ends by airport, in the order the first of each comes,
// at the middle of the airport's ends. An end with no code is a place of
// its own.
func placesOf(ends []end) []place {
	var ps []place
	byCode := map[string]int{}
	for _, e := range ends {
		if i, ok := byCode[e.code]; ok && e.code != "" {
			ps[i].ends = append(ps[i].ends, e)
			continue
		}
		if e.code != "" {
			byCode[e.code] = len(ps)
		}
		ps = append(ps, place{at: e.at, code: e.code, ends: []end{e}})
	}
	for i := range ps {
		var lat, lon float64
		for _, e := range ps[i].ends {
			lat, lon = lat+e.at.Lat, lon+e.at.Lon
		}
		n := float64(len(ps[i].ends))
		ps[i].at = render.Coord{Lat: lat / n, Lon: lon / n}
	}
	return ps
}

// cluster is the places one marker stands for, at the first one's place.
type cluster struct {
	at     render.Coord
	places []place
}

// clusters are the places within apart pixels of a cluster's first, in
// order, each place in one.
func clusters(ps []place, v render.View, apart float64) []cluster {
	used := make([]bool, len(ps))
	var cs []cluster
	for i := range ps {
		if used[i] {
			continue
		}
		c := cluster{at: ps[i].at, places: []place{ps[i]}}
		used[i] = true
		for j := i + 1; j < len(ps); j++ {
			if !used[j] && pixelDistance(v, ps[i].at, ps[j].at) < apart {
				c.places = append(c.places, ps[j])
				used[j] = true
			}
		}
		cs = append(cs, c)
	}
	return cs
}

// has says whether anything starts and anything finishes at c.
func (c cluster) has() (start, finish bool) {
	for _, p := range c.places {
		for _, e := range p.ends {
			start, finish = start || e.start, finish || e.finish
		}
	}
	return start, finish
}

// label is what c is called: each airport's code, and each other end as
// "Start 3" or "Finish 2", an activity's own start and finish together as
// "Start and finish 4".
func (c cluster) label() string {
	var parts []string
	var loose []end
	flush := func() {
		for k := 0; k < len(loose); k++ {
			e := loose[k]
			if k+1 < len(loose) && loose[k+1].n == e.n {
				parts = append(parts, fmt.Sprintf("Start and finish %d", e.n))
				k++
				continue
			}
			word := "Finish"
			if e.start {
				word = "Start"
			}
			parts = append(parts, fmt.Sprintf("%s %d", word, e.n))
		}
		loose = nil
	}
	for _, p := range c.places {
		if p.code != "" {
			flush()
			parts = append(parts, p.code)
			continue
		}
		loose = append(loose, p.ends...)
	}
	flush()
	return strings.Join(parts, " · ")
}
