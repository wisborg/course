package routemap

import (
	"image/color"
	"strings"
	"testing"
	"time"

	"github.com/wisborg/osmbase/render"

	"github.com/wisborg/course"
)

// Courses here are invented, east along 10°N from 20°E.

func line(n int, step float64, every time.Duration, measured bool) *course.Course {
	c := &course.Course{Timed: every > 0}
	for i := 0; i < n; i++ {
		p := course.Point{Lat: 10, Lon: 20 + float64(i)*step, Elapsed: time.Duration(i) * every}
		if measured {
			p.HasDistance, p.Distance = true, float64(i)*step*109_600
		}
		c.Points = append(c.Points, p)
	}
	return c
}

func view(c *course.Course) render.View {
	b := render.Bounds{West: 180, South: 90, East: -180, North: -90}
	for _, p := range c.Points {
		b.West, b.East = min(b.West, p.Lon), max(b.East, p.Lon)
		b.South, b.North = min(b.South, p.Lat), max(b.North, p.Lat)
	}
	b.South, b.North = b.South-0.01, b.North+0.01
	v, _ := render.Fit(b, 1000, 600, 18)
	return v
}

func TestMarkerInterval(t *testing.T) {
	for _, tc := range []struct{ km, want float64 }{
		{1, 0}, {5, 1000}, {14.9, 1000}, {15, 2000}, {21.1, 3000}, {30, 4000}, {42.2, 5000}, {100, 10000},
	} {
		if got := MarkerInterval(tc.km * 1000); got != tc.want {
			t.Errorf("%v km: every %v m, want %v", tc.km, got, tc.want)
		}
	}
}

// Markers go at each whole interval of recorded distance, placed between
// the fixes either side in proportion, and none past the finish. A course
// with no recorded distance has none: they would be made up from the line.
func TestDistanceMarkers(t *testing.T) {
	c := line(56, 0.001, time.Second, true) // about 6 km
	ms := DistanceMarkers(c)
	if len(ms) != 6 || ms[0].Label != "1" || ms[5].Label != "6" {
		t.Fatalf("markers %+v; want 1 to 6", ms)
	}
	// 1000 m is 0.009124 degrees along, between the 9th and 10th fix.
	if got := ms[0].At.Lon - 20; got < 0.00912 || got > 0.00913 {
		t.Errorf("the first marker is %.6f° along; want 1000 m, placed between fixes", got)
	}
	if got := DistanceMarkers(line(56, 0.001, time.Second, false)); got != nil {
		t.Errorf("markers on a course with no recorded distance: %+v", got)
	}
	part := line(56, 0.001, time.Second, true)
	part.Points[30].HasDistance = false
	if got := DistanceMarkers(part); got != nil {
		t.Errorf("markers on a course with distance missing in places: %+v", got)
	}
}

// A gap in the recording is its own dashed stretch between the fixes either
// side; the rest is solid. A plan has no clock and no gaps.
func TestAGapIsDashed(t *testing.T) {
	c := line(40, 0.0005, time.Second, false)
	for i := 20; i < len(c.Points); i++ {
		c.Points[i].Elapsed += 10 * time.Minute
		c.Points[i].Lon += 0.01 // a kilometre on, ten minutes later
	}
	d := Drawing(c, view(c), Inks{}, testLook, Spacing{}, Marks{}, 1)
	var solid, dashed int
	for _, l := range d.Lines {
		if len(l.Dash) > 0 {
			dashed++
			if len(l.Points) != 2 || l.Points[0].Lon != c.Points[19].Lon || l.Points[1].Lon != c.Points[20].Lon {
				t.Errorf("the gap is drawn %+v; want the two fixes either side", l.Points)
			}
		} else {
			solid++
		}
	}
	if solid != 2 || dashed != 1 {
		t.Errorf("%d solid and %d dashed lines; want 2 and 1", solid, dashed)
	}

	c.Timed = false
	d = Drawing(c, view(c), Inks{}, testLook, Spacing{}, Marks{}, 1)
	if len(d.Lines) != 1 || len(d.Lines[0].Dash) != 0 {
		t.Errorf("a plan's line is %d lines, dashed %v", len(d.Lines), len(d.Lines) > 0 && len(d.Lines[0].Dash) > 0)
	}
}

// A pause where the course stood still is not a gap: nothing was missed.
func TestAPauseInPlaceIsNotAGap(t *testing.T) {
	c := line(40, 0.0005, time.Second, false)
	for i := 20; i < len(c.Points); i++ {
		c.Points[i].Elapsed += 10 * time.Minute
	}
	for _, l := range Drawing(c, view(c), Inks{}, testLook, Spacing{}, Marks{}, 1).Lines {
		if len(l.Dash) > 0 {
			t.Error("a pause in place was dashed as a gap")
		}
	}
}

// The line keeps a point only where it has moved a pixel, and always the
// ends: sixteen thousand fixes are not sixteen thousand points to stroke.
func TestTheLineIsThinnedToThePicture(t *testing.T) {
	c := line(5000, 0.000002, time.Second, false) // 1 m apart, 5 km
	v := view(c)
	d := Drawing(c, v, Inks{}, testLook, Spacing{}, Marks{}, 1)
	if len(d.Lines) != 1 {
		t.Fatalf("%d lines", len(d.Lines))
	}
	pts := d.Lines[0].Points
	if len(pts) > v.Width+2 || pts[0] != (render.Coord{Lat: 10, Lon: 20}) || pts[len(pts)-1].Lon != c.Points[len(c.Points)-1].Lon {
		t.Errorf("%d points kept for a line %d pixels across, ends %v %v", len(pts), v.Width, pts[0], pts[len(pts)-1])
	}
}

// A course that ends where it started has one label, not two written over
// each other.
func TestALoopHasOneLabelAtItsEnds(t *testing.T) {
	c := line(100, 0.0001, time.Second, false)
	c.Points = append(c.Points, c.Points[0])
	var labels []string
	for _, m := range Drawing(c, view(c), Inks{}, testLook, Spacing{}, Marks{}, 1).Markers {
		if m.Label != "" {
			labels = append(labels, m.Label)
		}
	}
	if len(labels) != 1 || labels[0] != "Start and finish" {
		t.Errorf("labels %v", labels)
	}
	c = line(100, 0.0001, time.Second, false)
	labels = nil
	for _, m := range Drawing(c, view(c), Inks{}, testLook, Spacing{}, Marks{}, 1).Markers {
		labels = append(labels, m.Label)
	}
	if len(labels) != 2 || labels[1] != "Start" || labels[0] != "Finish" {
		t.Errorf("labels %v; want the finish, then the start on top", labels)
	}
}

// A gap is measured against the recording's own rhythm: a flight tracker
// that reports every thirty seconds has not lost anything in ninety.
func TestAGapIsLongForItsRecording(t *testing.T) {
	c := line(40, 0.05, 30*time.Second, false) // 5 km every 30 s
	for i := 20; i < len(c.Points); i++ {
		c.Points[i].Elapsed += time.Minute // one report 90 s after the last
	}
	for _, l := range Drawing(c, view(c), Inks{}, testLook, Spacing{}, Marks{}, 1).Lines {
		if len(l.Dash) > 0 {
			t.Error("ninety seconds in a thirty-second recording was drawn as a gap")
		}
	}
}

// No marker is drawn at the finish itself: the finish has its own.
func TestNoMarkerAtTheFinish(t *testing.T) {
	c := line(50, 5000/(49*109_600.0), time.Second, true) // exactly 5 km
	ms := DistanceMarkers(c)
	if len(ms) != 4 || ms[3].Label != "4" {
		t.Errorf("markers %+v; want 1 to 4", ms)
	}
}

// testLook is a course's look as drawn by default: three pixels, a little
// translucent, solid.
var testLook = Look{Width: 3, Opacity: 0.7, Pattern: Solid}

// Markers are spaced and numbered in the distance unit: a mile apart on a
// run of a few miles, numbered 1, 2, 3; a fraction of a unit apart, to a
// tenth; and none when asked for none.
func TestDistanceMarkersInAUnit(t *testing.T) {
	c := line(600, 0.0001, time.Second, true) // about 6.6 km, 4.1 mi
	mile := 1609.344
	ms := DistanceMarkersEvery(c, Spacing{Unit: mile})
	if len(ms) != 4 || ms[0].Label != "1" || ms[3].Label != "4" {
		t.Errorf("auto in miles: %+v; want 1 to 4", ms)
	}
	half := DistanceMarkersEvery(c, Spacing{Every: mile / 2, Unit: mile})
	if len(half) < 8 || half[0].Label != "0.5" || half[1].Label != "1" {
		t.Errorf("every half mile: %+v", half)
	}
	if got := DistanceMarkersEvery(c, Spacing{Every: -1, Unit: mile}); got != nil {
		t.Errorf("none: %+v", got)
	}
}

// With pins, the start and finish are a green and a red pin with no words,
// still the last two markers, finish then start; a loop is one pin for both;
// and a distance marker carries its number inside, as the style asks.
func TestPinsAndNumberedMarkers(t *testing.T) {
	c := line(2001, 0.0001, time.Second, true) // about 22 km with distance
	mk := Marks{Pins: true, Distance: render.ShapeNumberDisc}
	d := Drawing(c, view(c), Inks{}, testLook, Spacing{}, mk, 1)
	n := len(d.Markers)
	if n < 3 {
		t.Fatalf("%d markers, want distance markers and the two ends", n)
	}
	finish, start := d.Markers[n-2], d.Markers[n-1]
	if start.Shape != render.ShapeStartPin || finish.Shape != render.ShapeFinishPin || start.Label != "" || finish.Label != "" {
		t.Errorf("ends %+v, %+v; want a start pin and a finish pin, unlabelled", start, finish)
	}
	if start.Radius <= 0 || finish.Radius <= 0 {
		t.Errorf("ends drawn at %v and %v", start.Radius, finish.Radius)
	}
	for _, m := range d.Markers[:n-2] {
		if m.Shape != render.ShapeNumberDisc || m.Text == "" || m.Label != "" {
			t.Errorf("distance marker %+v; want its number inside a disc, and no label beside", m)
		}
	}

	c.Points = append(c.Points, c.Points[0])
	d = Drawing(c, view(c), Inks{}, testLook, Spacing{}, mk, 1)
	n = len(d.Markers)
	if d.Markers[n-1].Shape != render.ShapeStartFinishPin || d.Markers[n-2].Radius != 0 {
		t.Errorf("a loop's ends %+v, %+v; want one pin for both and no finish drawn", d.Markers[n-2], d.Markers[n-1])
	}

	// The zero Marks draws what it always drew.
	d = Drawing(c, view(c), Inks{}, testLook, Spacing{}, Marks{}, 1)
	for _, m := range d.Markers {
		if m.Shape != render.ShapeDot {
			t.Errorf("with no marks asked for, a %d marker", m.Shape)
		}
	}
}

// A section is drawn as part of its course: its distance markers counted
// from the course's start, as far apart as suits the section's length and
// none outside it, and a pin only at an end of the course it reaches -- the
// other still the last two markers, placed with no size and no words.
func TestASectionIsPartOfItsCourse(t *testing.T) {
	c := line(2001, 0.0001, time.Second, true) // about 22 km, markers every 3
	from, to := 900, 1400                      // about 9.9 to 15.3 km
	part := &course.Course{Timed: true, Points: c.Points[from : to+1]}
	v := view(part)
	for _, mk := range []Marks{{}, {Pins: true, Distance: render.ShapeNumberDisc}} {
		d := SectionDrawing(c, from, to, v, Inks{}, testLook, Spacing{}, mk, 1)
		n := len(d.Markers)
		var labels []string
		for _, m := range d.Markers[:n-2] {
			labels = append(labels, m.Label+m.Text)
		}
		if strings.Join(labels, " ") != "10 11 12 13 14 15" {
			t.Errorf("%+v: markers %q; want 10 to 15, every kilometre as suits 5 km and counted from the course's start", mk, labels)
		}
		for _, end := range d.Markers[n-2:] {
			if end.Radius != 0 || end.Halo != 0 || end.Label != "" || end.Text != "" {
				t.Errorf("%+v: an end the section does not reach is drawn: %+v", mk, end)
			}
		}
		if len(d.Lines) != 1 || len(d.Lines[0].Points) < 2 {
			t.Fatalf("%+v: lines %+v", mk, d.Lines)
		}
		first, last := d.Lines[0].Points[0], d.Lines[0].Points[len(d.Lines[0].Points)-1]
		if first.Lon != c.Points[from].Lon || last.Lon != c.Points[to].Lon {
			t.Errorf("%+v: the line runs %v to %v; want the section's ends", mk, first, last)
		}
	}

	// A section from the start has the start's pin and not the finish's,
	// and no marker hidden under a pin it does not have.
	mk := Marks{Pins: true}
	d := SectionDrawing(c, 0, 1400, view(&course.Course{Points: c.Points[:1401]}), Inks{}, testLook, Spacing{}, mk, 1)
	n := len(d.Markers)
	if start, finish := d.Markers[n-1], d.Markers[n-2]; start.Shape != render.ShapeStartPin || start.Radius == 0 || finish.Radius != 0 {
		t.Errorf("from the start: start %+v, finish %+v", start, finish)
	}
	// As far apart as the style asks, and counted from the start still.
	d = SectionDrawing(c, from, to, v, Inks{}, testLook, Spacing{Every: 2000}, Marks{}, 1)
	if n := len(d.Markers); n != 5 || d.Markers[0].Label != "10" || d.Markers[2].Label != "14" {
		t.Errorf("every 2 km: %+v", d.Markers)
	}
	// The whole course is the drawing it always was.
	whole, all := SectionDrawing(c, 0, len(c.Points)-1, view(c), Inks{}, testLook, Spacing{}, mk, 1), Drawing(c, view(c), Inks{}, testLook, Spacing{}, mk, 1)
	if len(whole.Markers) != len(all.Markers) || whole.Markers[len(whole.Markers)-2].Radius == 0 {
		t.Errorf("the whole course as a section: %d markers, %d drawn whole", len(whole.Markers), len(all.Markers))
	}
}

// The context is the course either side of the section, thin, grey and
// without a halo; a section that starts at the start has context after it
// only.
func TestContextIsTheRestOfTheCourse(t *testing.T) {
	c := line(2001, 0.0001, time.Second, true)
	inks := Inks{Route: color.RGBA{R: 200, A: 255}, Gap: color.RGBA{R: 100, G: 100, B: 100, A: 255}, Halo: color.RGBA{R: 255, G: 255, B: 255, A: 255}}
	part := &course.Course{Points: c.Points[900:1401]}
	lines := Context(c, 900, 1400, view(part), inks, testLook, 1)
	if len(lines) != 2 {
		t.Fatalf("%d lines of context; want the course before the section and after it", len(lines))
	}
	before, after := lines[0].Points, lines[1].Points
	if before[0].Lon != c.Points[0].Lon || before[len(before)-1].Lon != c.Points[900].Lon || after[0].Lon != c.Points[1400].Lon || after[len(after)-1].Lon != c.Points[2000].Lon {
		t.Errorf("the context runs %v-%v and %v-%v", before[0], before[len(before)-1], after[0], after[len(after)-1])
	}
	for _, l := range lines {
		if l.Ink != Translucent(inks.Gap, testLook.Opacity) || l.Width != testLook.Width/2 || l.Halo != 0 {
			t.Errorf("context drawn %+v; want the gap's ink, half as wide, no halo", l)
		}
	}
	if got := Context(c, 0, 1400, view(part), inks, testLook, 1); len(got) != 1 {
		t.Errorf("from the start, %d lines of context; want the rest after it", len(got))
	}
}
