package main

import (
	"fmt"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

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
