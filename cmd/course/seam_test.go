package main

import (
	"fmt"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/image/font"

	"github.com/wisborg/osmbase/render"

	"github.com/wisborg/course"
	"github.com/wisborg/course/routemap"
)

// across is a course from lon0 east to lon1, which may be past 180, at
// latitudes lat0 to lat1, with its longitudes as a file has them.
func across(lat0, lon0, lat1, lon1 float64, n int) *course.Course {
	c := &course.Course{}
	for i := 0; i < n; i++ {
		t := float64(i) / float64(n-1)
		c.Points = append(c.Points, course.Point{Lat: lat0 + t*(lat1-lat0), Lon: wrapLon(lon0 + t*(lon1-lon0))})
	}
	return c
}

// A course that crosses the antimeridian turns the frame to put its middle
// at 0°; one that does not, however wide, is drawn as it always was.
func TestSeamShift(t *testing.T) {
	for _, tc := range []struct {
		name string
		cs   []*course.Course
		want float64
	}{
		{"Sydney to San Francisco", []*course.Course{across(-34, 151, 37.6, 237.6, 50)}, wrapLon((151 + 237.6) / 2)},
		{"Fiji, astride the meridian", []*course.Course{across(-17, 179.9, -17.1, 180.1, 5)}, -180},
		{"Copenhagen to Sydney", []*course.Course{across(55.6, 12.6, -34, 151, 50)}, 0},
		{"London to Los Angeles", []*course.Course{across(51.5, -0.5, 34, -118.4, 50)}, 0},
		{"a parkrun", []*course.Course{across(10, 20, 10, 20.01, 50)}, 0},
		// Round the world the short way at each step, wider across the
		// Pacific than across the Atlantic: Sydney to Copenhagen, and Los
		// Angeles to Sydney.
		{"a year of flights", []*course.Course{across(-34, 151, 55.6, 12.6, 50), across(34, -118.4, -34, -209, 50)}, wrapLon((12.6 + 241.6) / 2)},
	} {
		if got := seamShift(tc.cs, nil); math.Abs(wrapLon(got-tc.want)) > 1e-9 {
			t.Errorf("%s: turned %.3f°; want %.3f°", tc.name, got, tc.want)
		}
	}
	// A reference counts as the course does.
	ref := routemap.Reference{Points: []render.Coord{{Lat: -34, Lon: 151}, {Lat: -30, Lon: -170}}}
	if got := seamShift([]*course.Course{across(-34, 151, -34, 151.1, 3)}, []routemap.Reference{ref}); got == 0 {
		t.Error("a reference across the meridian did not turn the frame")
	}
}

// The views a turned frame is drawn from meet at the meridian, a whole
// pixel each, at the frame's own scale, and the frame is where they put it.
func TestHalves(t *testing.T) {
	frame := render.View{Bounds: render.Bounds{West: -100, South: -50, East: 100, North: 60}, Width: 1000, Height: 600}
	shift := -160.0 // the frame's middle at 160°W: 260°E to 60°W, across 180°
	got, hs := halves(frame, shift)
	if len(hs) != 2 {
		t.Fatalf("%d views; want the two sides of the meridian", len(hs))
	}
	l, r := hs[0], hs[1]
	if l.v.Bounds.East != 180 || r.v.Bounds.West != -180 || l.x != 0 || r.x != l.v.Width || l.v.Width+r.v.Width != frame.Width {
		t.Errorf("sides %+v and %+v do not meet at the meridian across %d pixels", l, r, frame.Width)
	}
	per := func(v render.View) float64 { return (v.Bounds.East - v.Bounds.West) / float64(v.Width) }
	if math.Abs(per(l.v)-per(frame)) > 1e-12 || math.Abs(per(r.v)-per(frame)) > 1e-12 {
		t.Errorf("degrees a pixel: %g and %g; the frame's %g", per(l.v), per(r.v), per(frame))
	}
	if d := math.Abs(wrapLon(got.Bounds.West+shift-l.v.Bounds.West)) / per(frame); d > 1e-6 {
		t.Errorf("the frame starts %.3g pixels from its west side", d)
	}
	if d := math.Abs(got.Bounds.West-frame.Bounds.West) / per(frame); d > 0.5 {
		t.Errorf("the frame moved %.2f pixels; no more than half of one", d)
	}
	if got.Bounds.East-got.Bounds.West != frame.Bounds.East-frame.Bounds.West || got.Bounds.South != frame.Bounds.South {
		t.Errorf("the frame changed size: %+v", got.Bounds)
	}

	// Turned, but not across the meridian: one view, at its own longitudes.
	if _, hs := halves(frame, 30); len(hs) != 1 || hs[0].v.Bounds.West != -70 || hs[0].v.Bounds.East != 130 {
		t.Errorf("turned 30°: %+v", hs)
	}
	if got, hs := halves(frame, 0); len(hs) != 1 || hs[0].v != frame || got != frame {
		t.Errorf("not turned: %+v", hs)
	}
}

func TestJoinNotices(t *testing.T) {
	if got := joinNotices("Mapterhorn; Geoscience Australia (CC BY 4.0)", "Mapterhorn; U.S. Geological Survey (Public Domain)"); got != "Mapterhorn; Geoscience Australia (CC BY 4.0); U.S. Geological Survey (Public Domain)" {
		t.Errorf("joined %q", got)
	}
	if got := joinNotices("", "Mapterhorn"); got != "Mapterhorn" {
		t.Errorf("joined %q", got)
	}
}

// A flight from Sydney to San Francisco is drawn across the Pacific, in
// the middle of the picture -- not the whole world the other way round,
// with Africa in the middle and the flight off both edges.
func TestMapAcrossTheAntimeridian(t *testing.T) {
	defer func(f func() bool) { stdinAnswerable = f }(stdinAnswerable)
	stdinAnswerable = func() bool { return false }
	resetFlags(t, mapCmd)

	dir := t.TempDir()
	gpx, out := filepath.Join(dir, "flight.gpx"), filepath.Join(dir, "flight.png")
	var b strings.Builder
	b.WriteString(`<gpx><trk><trkseg>`)
	for i, p := range across(-34, 151, 37.6, 237.6, 200).Points {
		fmt.Fprintf(&b, `<trkpt lat="%s" lon="%s"><time>%s</time></trkpt>`, ftoa6(p.Lat), ftoa6(p.Lon), stamp(60*i))
	}
	b.WriteString(`</trkseg></trk></gpx>`)
	writeFile(t, gpx, b.String())

	o, err := run(t, "map", "--store", filepath.Join(dir, "store"), "--out", out, "--width", "400", "--height", "300", gpx)
	if err != nil {
		t.Fatalf("map: %v\n%s", err, o)
	}
	if strings.Contains(o, "cropped") {
		t.Errorf("the map is cropped:\n%s", o)
	}
	f, err := os.Open(out)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	palette, overlay, err := paletteNamed("light")
	if err != nil {
		t.Fatal(err)
	}
	ink := onGround(routemap.ActivityInks(palette, overlay)[0])
	if !hasColour(img, ink, 180, 220, 0, 300) {
		t.Error("the flight is not drawn across the middle of the map")
	}
	if hasColour(img, ink, 0, 20, 0, 300) || hasColour(img, ink, 380, 400, 0, 300) {
		t.Error("the flight runs off an edge of the map")
	}
}

// The names of the sides of a joined map all go on it, where the sides put
// them; a name from across the meridian goes on where its text crosses it,
// clears them, and stays on the picture -- and nowhere else, since it is
// one the sides already had or left out at an edge.
func TestPlaceSeamNames(t *testing.T) {
	frame := render.View{Bounds: render.Bounds{West: -100, South: -50, East: 100, North: 60}, Width: 1000, Height: 600}
	shift := -160.0
	frame, hs := halves(frame, shift)
	seam := hs[1].x
	r, err := frame.Resolve()
	if err != nil {
		t.Fatal(err)
	}
	face := faceAt(14)
	m := face.Metrics()
	asc, desc := m.Ascent.Ceil(), m.Descent.Ceil()
	// A name centred at pixel (x, y) of the frame, at the ground's own
	// longitude, as a side lifts it: the middle of its box.
	name := func(text string, x, y int) seamName {
		c := r.Coord(float64(x), float64(y)+float64(desc-asc)/2)
		return seamName{PointLabel: render.PointLabel{Text: text, At: render.Coord{Lat: c.Lat, Lon: wrapLon(c.Lon + shift)}, Face: face}}
	}
	sides := [][]seamName{{name("Left", seam-200, 300)}, {name("Right", seam+200, 300), name("Tonga", seam+30, 400)}}
	across := []seamName{
		name("Fiji", seam, 300),       // across the meridian, clear
		name("Tuvalu", seam, 400),     // across it, over Tonga
		name("Left", seam-200, 300),   // a side's own again
		name("Chukotka", seam+5, 3),   // off the top
		name("Wallis", seam-150, 200), // on one side only
	}
	got := map[string]placedName{}
	for _, p := range placeSeamNames(frame, shift, sides, across, seam) {
		got[p.Text] = p
	}
	want := []string{"Left", "Right", "Tonga", "Fiji"}
	if len(got) != len(want) {
		t.Errorf("placed %v; want %v", got, want)
	}
	for _, w := range want {
		if _, ok := got[w]; !ok {
			t.Errorf("%q is not placed", w)
		}
	}
	// Where a side put it: centred on its place, on its baseline.
	f := got["Fiji"]
	if w := font.MeasureString(face, "Fiji").Ceil(); abs(f.x+w/2-seam) > 1 || abs(f.y-300) > 1 {
		t.Errorf("Fiji starts at (%d, %d); want its middle at (%d, 300)", f.x, f.y, seam)
	}
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// The strips either side of the meridian are at the halves' scale, each
// ending at it.
func TestSeamStrips(t *testing.T) {
	_, hs := halves(render.View{Bounds: render.Bounds{West: -100, South: -50, East: 100, North: 60}, Width: 4000, Height: 600}, -160)
	ss := seamStrips(hs)
	l, r := ss[0], ss[1]
	if l.Bounds.East != 180 || r.Bounds.West != -180 || l.Width != 500 || r.Width != 500 {
		t.Errorf("strips %+v and %+v; want 500 pixels each, meeting at the meridian", l, r)
	}
	per := func(v render.View) float64 { return (v.Bounds.East - v.Bounds.West) / float64(v.Width) }
	if math.Abs(per(l)-per(hs[0].v)) > 1e-12 || math.Abs(per(r)-per(hs[1].v)) > 1e-12 || l.Bounds.South != hs[0].v.Bounds.South {
		t.Errorf("the strips are not at the halves' scale")
	}
}
