package main

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/wisborg/osmbase/perspective"
	"github.com/wisborg/osmbase/render"

	"github.com/wisborg/course"
	"github.com/wisborg/course/mapstyle"
)

// leg is part of an invented flight: for d, at speed metres a second east,
// from elevation e0 to e1, reported every every.
type leg struct {
	d          time.Duration
	speed      float64
	e0, e1     float64
	every      time.Duration
	unmeasured bool
}

// flown is an invented flight east along 10°N, as the flight package's tests
// fly one: twenty minutes at the stand, a taxi, a roll, a climb to FL350,
// cruise, a descent and landing, a taxi and twenty minutes at the stand. A
// flight tracker's altitude is 0 on the ground.
func flown(measured bool) *course.Course {
	legs := []leg{
		{d: 20 * time.Minute, every: 30 * time.Second},
		{d: time.Minute, speed: 5, every: 5 * time.Second},
		{d: 40 * time.Second, speed: 40, every: 5 * time.Second},
		{d: 10 * time.Minute, speed: 120, e0: 0, e1: 10668, every: 5 * time.Second},
		{d: 20 * time.Minute, speed: 230, e0: 10668, e1: 10668, every: time.Minute},
		{d: 15 * time.Minute, speed: 150, e0: 10668, e1: 100, every: 10 * time.Second},
		{d: 30 * time.Second, speed: 50, every: 5 * time.Second},
		{d: 2 * time.Minute, speed: 8, every: 10 * time.Second},
		{d: 20 * time.Minute, every: 30 * time.Second},
	}
	lat, lon := 10.0, 20.0
	c := &course.Course{Timed: true, Start: time.Date(2026, 10, 23, 7, 0, 0, 0, time.UTC)}
	c.Points = append(c.Points, course.Point{Lat: lat, Lon: lon, HasElevation: measured, HasSpeed: true})
	var t time.Duration
	for _, l := range legs {
		for k := l.every; k <= l.d; k += l.every {
			lon += l.speed * l.every.Seconds() / (111_195 * math.Cos(lat*math.Pi/180))
			c.Points = append(c.Points, course.Point{
				Lat: lat, Lon: lon, Elapsed: t + k,
				HasElevation: measured, Elevation: l.e0 + (l.e1-l.e0)*float64(k)/float64(l.d),
				HasSpeed: true, Speed: l.speed,
			})
		}
		t += l.d
	}
	return c
}

// A flight is drawn at its altitude and never below the ground -- at a
// stand, taxiing, on the roll, where the tracker says 0 and the airport is
// 357 m up -- and anything before or after it is on the ground. A course
// nothing was flown in, or whose flight has no altitudes, is not drawn in
// the air at all.
func TestAloftHeights(t *testing.T) {
	c := flown(true)
	ground := func(render.Coord) (float64, bool) { return 357, true }
	hs := aloftHeights(c, ground)
	if hs == nil {
		t.Fatal("no heights for a flight")
	}
	top := 0.0
	for i, h := range hs {
		if h < 357 {
			t.Errorf("point %d drawn at %.0f m, under the ground", i, h)
		}
		top = max(top, h)
	}
	if top != 10668 {
		t.Errorf("the flight's highest is drawn at %.0f m; want its cruise, 10668 m", top)
	}
	if hs[0] != 357 || hs[len(hs)-1] != 357 {
		t.Errorf("the stands at %.0f and %.0f m; want the ground's 357", hs[0], hs[len(hs)-1])
	}
	if got := aloftHeights(flown(false), ground); got != nil {
		t.Errorf("a flight with no altitudes drawn at heights: %v", got[:3])
	}
	if got := aloftHeights(timedLine(51), ground); got != nil {
		t.Errorf("a run drawn at heights: %v", got[:3])
	}
}

// levelPicture is a picture of level ground round 10°N 20.5°E, a blank map
// laid over it, seen from cam.
func levelPicture(t *testing.T, cam perspective.Camera) *perspective.Picture {
	t.Helper()
	b := render.Bounds{West: 19.5, South: 9.5, East: 21.5, North: 10.5}
	v := render.View{Bounds: b, Width: 512, Height: 256}
	img := image.NewRGBA(image.Rect(0, 0, v.Width, v.Height))
	for i := range img.Pix {
		img.Pix[i] = 0xff
	}
	pic, err := perspective.Render(perspective.Scene{Map: img, View: v, Heights: perspective.Level}, cam, perspective.Options{Width: 400, Height: 250})
	if err != nil {
		t.Fatal(err)
	}
	return pic
}

// screenY places a point at a height where the picture does: it is what
// the room kept above a flight is reckoned with, before there is a picture.
func TestScreenYIsThePictures(t *testing.T) {
	cam := perspective.Camera{Target: render.Coord{Lat: 10, Lon: 20.5}, Distance: 60_000, Heading: 70, Pitch: 35}
	pic := levelPicture(t, cam)
	for _, p := range []struct {
		at render.Coord
		h  float64
	}{
		{render.Coord{Lat: 10, Lon: 20.5}, 0},
		{render.Coord{Lat: 10, Lon: 20.5}, 5000},
		{render.Coord{Lat: 10.05, Lon: 20.6}, 10000},
		{render.Coord{Lat: 9.9, Lon: 20.3}, 2000},
	} {
		_, y, ok := pic.ProjectAt(p.at, p.h)
		if !ok {
			t.Fatalf("%v at %.0f m is not in the picture", p.at, p.h)
		}
		want := (125 - y) / 125
		if got := screenY(cam, p.at, p.h); math.Abs(got-want) > 0.01 {
			t.Errorf("%v at %.0f m is %.3f up the picture; the picture puts it at %.3f", p.at, p.h, got, want)
		}
	}
}

// Framed on its ground track alone, the top of a flight's climb -- 72 km
// along, 10.7 km up -- is above the top of the picture; the room kept above
// it brings it in.
func TestCameraAloftKeepsTheFlightInThePicture(t *testing.T) {
	c := flown(true)
	hs := aloftHeights(c, func(render.Coord) (float64, bool) { return 0, true })
	n := 0
	for n < len(c.Points) && c.Points[n].Elapsed <= 32*time.Minute {
		n++
	}
	c.Points, hs = c.Points[:n], hs[:n]
	pts := framed(c, nil)
	v := mapstyle.View{Heading: "auto", Pitch: 35, FOV: 40, Exaggeration: 1}
	highest := func(cam perspective.Camera) float64 {
		top := math.Inf(-1)
		for i, p := range pts {
			top = max(top, screenY(cam, p, hs[i]))
		}
		return top
	}
	ground, err := cameraFor(v, 1.6, pts)
	if err != nil {
		t.Fatal(err)
	}
	if h := highest(ground); h <= 1 {
		t.Fatalf("framed on the ground, the cruise is %.2f up the picture; this test needs it above the top", h)
	}
	air, err := cameraAloft(v, 1.6, pts, pts, hs)
	if err != nil {
		t.Fatal(err)
	}
	if h := highest(air); h > aloftTop {
		t.Errorf("framed for the flight, the cruise is %.2f up the picture; want no higher than %.2f", h, aloftTop)
	}
}

// A line in the air is drawn where its points are at their heights, not on
// the ground under them; a gradient too, in its colours.
func TestDrawAloft(t *testing.T) {
	cam := perspective.Camera{Target: render.Coord{Lat: 10, Lon: 20.5}, Distance: 60_000, Heading: 0, Pitch: 35}
	from, to := render.Coord{Lat: 10, Lon: 20.4}, render.Coord{Lat: 10, Lon: 20.6}
	c := &course.Course{Points: []course.Point{{Lat: from.Lat, Lon: from.Lon}, {Lat: to.Lat, Lon: to.Lon}}}
	a := newAloft(c, []float64{8000, 8000})
	ink := color.RGBA{R: 0xd0, A: 0xff}
	mid := render.Coord{Lat: 10, Lon: 20.5}

	for _, d := range []render.Drawing{
		{Lines: []render.Line{{Points: []render.Coord{from, to}, Ink: ink, Width: 6}}},
		{Gradients: []render.Gradient{{Points: []render.Coord{from, to}, Values: []float64{1, 1}, Scale: render.Scale{Min: 0, Max: 1, Colours: []color.RGBA{{B: 0xff, A: 0xff}, ink}}, Width: 6}}},
	} {
		pic := levelPicture(t, cam)
		drawAloft(pic, d, a)
		ax, ay, ok := pic.ProjectAt(mid, 8000)
		gx, gy, gok := pic.Project(mid)
		if !ok || !gok || math.Abs(ay-gy) < 20 {
			t.Fatalf("the air at (%.0f, %.0f) and the ground at (%.0f, %.0f) are not apart", ax, ay, gx, gy)
		}
		if got := pic.Image.RGBAAt(int(ax), int(ay)); got != ink {
			t.Errorf("%d lines, %d gradients: the line in the air is %v; want %v", len(d.Lines), len(d.Gradients), got, ink)
		}
		if got := pic.Image.RGBAAt(int(gx), int(gy)); got == ink {
			t.Errorf("%d lines, %d gradients: the line is drawn on the ground", len(d.Lines), len(d.Gradients))
		}
	}
}

// writeFlight writes c as a GPX, with its elevations and times.
func writeFlight(t *testing.T, path string, c *course.Course) {
	t.Helper()
	var b strings.Builder
	b.WriteString(`<gpx><trk><trkseg>`)
	for _, p := range c.Points {
		fmt.Fprintf(&b, `<trkpt lat="%.6f" lon="%.6f"><ele>%.1f</ele><time>%s</time></trkpt>`, p.Lat, p.Lon, p.Elevation, c.Start.Add(p.Elapsed).Format(time.RFC3339))
	}
	b.WriteString(`</trkseg></trk></gpx>`)
	if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
}

// A flight's 3d map says it is drawn at its height, and how high; with no
// terrain, over level ground.
func TestMap3DFlight(t *testing.T) {
	defer func(f func() bool) { stdinAnswerable = f }(stdinAnswerable)
	stdinAnswerable = func() bool { return false }
	resetFlags(t, mapCmd)

	dir := t.TempDir()
	gpx := filepath.Join(dir, "flight.gpx")
	writeFlight(t, gpx, flown(true))
	var stdout, stderr bytes.Buffer
	root.SetOut(&stdout)
	root.SetErr(&stderr)
	root.SetArgs([]string{"map", "--3d", "--store", filepath.Join(dir, "store"), "--out", filepath.Join(dir, "flight.png"), "--width", "400", "--height", "250", gpx})
	defer root.SetArgs(nil)
	if err := root.Execute(); err != nil {
		t.Fatalf("map: %v\n%s", err, stderr.String())
	}
	if !strings.Contains(stdout.String(), "the flight at its height, up to 10668 m, its shadow on the ground\n") {
		t.Errorf("the report does not say the flight is drawn at its height:\n%s", stdout.String())
	}

	// Without its shadow, as --shadow=false or the style asks.
	for _, flag := range []string{"--shadow=false", "--set=view.shadow=false"} {
		resetNow(mapCmd)
		stdout.Reset()
		root.SetArgs([]string{"map", "--3d", flag, "--store", filepath.Join(dir, "store"), "--out", filepath.Join(dir, "flight.png"), "--width", "400", "--height", "250", gpx})
		if err := root.Execute(); err != nil {
			t.Fatalf("map %s: %v\n%s", flag, err, stderr.String())
		}
		if !strings.Contains(stdout.String(), "the flight at its height, up to 10668 m\n") {
			t.Errorf("%s: the report still has a shadow:\n%s", flag, stdout.String())
		}
	}
}
