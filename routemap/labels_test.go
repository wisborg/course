package routemap

import (
	"image"
	"image/color"
	"image/draw"
	"testing"

	"github.com/wisborg/fitactivity"
	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"

	"github.com/wisborg/osmbase/render"

	"github.com/wisborg/course"
)

func testFace(t *testing.T) font.Face {
	t.Helper()
	f, err := opentype.Parse(goregular.TTF)
	if err != nil {
		t.Fatal(err)
	}
	face, err := opentype.NewFace(f, &opentype.FaceOptions{Size: 14, DPI: 72})
	if err != nil {
		t.Fatal(err)
	}
	return face
}

// flightBetween is a flight from one airport to another, as a flight
// tracker's file names them.
func flightBetween(from, to string, a, b render.Coord) *course.Course {
	return &course.Course{
		Points:  []course.Point{{Lat: a.Lat, Lon: a.Lon}, {Lat: (a.Lat + b.Lat) / 2, Lon: (a.Lon + b.Lon) / 2}, {Lat: b.Lat, Lon: b.Lon}},
		Flights: []fitactivity.Flight{{From: from, To: to}},
	}
}

var (
	syd = render.Coord{Lat: -33.94, Lon: 151.18}
	mel = render.Coord{Lat: -37.67, Lon: 144.84}
	zqn = render.Coord{Lat: -45.02, Lon: 168.74}
	szs = render.Coord{Lat: -46.90, Lon: 168.10}
	ivc = render.Coord{Lat: -46.41, Lon: 168.31}
)

// A network of flights on a map of the world is a marker for each airport,
// however many flights left and reached it and however far apart their
// stands, named by its code; airports too close to draw apart are one
// marker named for each.
func TestActivitiesByAirport(t *testing.T) {
	sydIntl := render.Coord{Lat: syd.Lat - 0.01, Lon: syd.Lon - 0.02} // another terminal
	acts := []*course.Course{
		flightBetween("SYD", "MEL", syd, mel),
		flightBetween("MEL", "SYD", mel, sydIntl),
		flightBetween("SYD", "ZQN", sydIntl, zqn),
		flightBetween("SZS", "IVC", szs, ivc),
	}
	v, _ := render.Fit(render.Bounds{West: -180, South: -60, East: 180, North: 70}, 800, 600, 18)
	inks := InksFor(render.LightPalette(), render.LightOverlay())
	actInks := []color.RGBA{{R: 1, A: 0xff}}
	looks := []Look{{Width: 3, Opacity: 1}}
	for _, tc := range []struct {
		mk    Marks
		shape map[string]render.MarkerShape
	}{
		{Marks{Places: true}, map[string]render.MarkerShape{"SYD": render.ShapeNumberRing, "MEL": render.ShapeNumberRing, "ZQN · SZS · IVC": render.ShapeNumberRing}},
		// A pin's head is wider than a ring: Sydney's and Melbourne's would
		// be drawn over each other.
		{Marks{Pins: true}, map[string]render.MarkerShape{"SYD · MEL": render.ShapeStartFinishPin, "ZQN · SZS · IVC": render.ShapeStartFinishPin}},
	} {
		d := ActivitiesDrawing(acts, v, inks, actInks, looks, Spacing{}, tc.mk, 1)
		got := map[string]render.MarkerShape{}
		for _, m := range d.Markers {
			got[m.Label] = m.Shape
		}
		if len(got) != len(tc.shape) {
			t.Errorf("%+v: markers %v; want %v", tc.mk, got, tc.shape)
		}
		for label, shape := range tc.shape {
			if s, ok := got[label]; !ok || s != shape {
				t.Errorf("%+v: %q drawn as %d (found %v); want %d", tc.mk, label, s, ok, shape)
			}
		}
	}

	// A flight whose file names no airports is labelled as any activity is.
	unnamed := flightBetween("", "", mel, syd)
	d := ActivitiesDrawing([]*course.Course{acts[0], unnamed}, v, inks, actInks, looks, Spacing{}, Marks{Places: true}, 1)
	var labels []string
	for _, m := range d.Markers {
		labels = append(labels, m.Label)
	}
	want := map[string]bool{"SYD · Finish 2": true, "MEL · Start 2": true}
	if len(labels) != 2 || !want[labels[0]] || !want[labels[1]] {
		t.Errorf("labels %q; want %v", labels, want)
	}
}

// Labels are placed clear of one another, of every marker but their own
// and of the legend -- where osmbase then writes them, not only where they
// were meant to go.
func TestPlaceLabels(t *testing.T) {
	face := testFace(t)
	v, _ := render.Fit(render.Bounds{West: 0, South: 0, East: 10, North: 7.5}, 400, 300, 18)
	at := func(x, y float64) render.Coord {
		lon, lat := coordAt(v, x, y)
		return render.Coord{Lat: lat, Lon: lon}
	}
	inks := []color.RGBA{{R: 0xC0, A: 0xff}, {G: 0xA0, A: 0xff}, {B: 0xC0, A: 0xff}, {R: 0x90, B: 0x90, A: 0xff}}
	white := color.RGBA{0xff, 0xff, 0xff, 0xff}
	// A row of rings too close for a label between any two, the last at
	// the picture's right edge, under the legend's corner.
	var d render.Drawing
	for i, x := range []float64{180, 210, 240, 380} {
		d.Markers = append(d.Markers, render.Marker{At: at(x, 120), Shape: render.ShapeNumberRing, Ink: inks[i], Radius: 5, Halo: 1.5, HaloInk: white, Label: []string{"Sydney", "MEL", "OOL", "AKL"}[i]})
	}
	legend := image.Rect(300, 0, 400, 100)
	placed := PlaceLabels(d, v, face, legend)
	if len(placed.Markers) != 2*len(d.Markers) {
		t.Fatalf("%d markers; want each and its label", len(placed.Markers))
	}
	img := image.NewRGBA(image.Rect(0, 0, v.Width, v.Height))
	draw.Draw(img, img.Bounds(), image.NewUniform(white), image.Point{}, draw.Src)
	if err := render.Draw(img, v, placed, face); err != nil {
		t.Fatal(err)
	}
	foot := make([]rect, len(d.Markers))
	for i, m := range d.Markers {
		foot[i] = footprint(m, pixelAt(v, m.At)).grow(1)
	}
	// Each label's letters: the pixels in its ink outside its own ring.
	text := make([]rect, len(d.Markers))
	for i := range text {
		r := rect{1e9, 1e9, -1e9, -1e9}
		for y := 0; y < v.Height; y++ {
			for x := 0; x < v.Width; x++ {
				if img.RGBAAt(x, y) != inks[i] || foot[i].overlap(rect{float64(x), float64(y), float64(x + 1), float64(y + 1)}) > 0 {
					continue
				}
				r = rect{min(r.x0, float64(x)), min(r.y0, float64(y)), max(r.x1, float64(x+1)), max(r.y1, float64(y+1))}
			}
		}
		if r.x1 < r.x0 {
			t.Fatalf("label %q is nowhere in the picture", d.Markers[i].Label)
		}
		text[i] = r
	}
	l := rect{float64(legend.Min.X), float64(legend.Min.Y), float64(legend.Max.X), float64(legend.Max.Y)}
	for i, r := range text {
		name := d.Markers[i].Label
		if r.overlap(l) > 0 {
			t.Errorf("%q at %v is under the legend", name, r)
		}
		for j := range d.Markers {
			if j == i {
				continue
			}
			if r.overlap(foot[j]) > 0 {
				t.Errorf("%q at %v is over %q's ring", name, r, d.Markers[j].Label)
			}
			if j > i && r.overlap(text[j]) > 0 {
				t.Errorf("%q at %v is over %q at %v", name, r, d.Markers[j].Label, text[j])
			}
		}
		// Beside its own ring, not across the picture.
		c := pixel(v, d.Markers[i].At)
		if gap := max(r.x0-c[0], c[0]-r.x1, r.y0-c[1], c[1]-r.y1); gap > 20 {
			t.Errorf("%q at %v is %.0f pixels from its ring", name, r, gap)
		}
	}
}

// coordAt is pixel's inverse.
func TestCoordAt(t *testing.T) {
	v, _ := render.Fit(render.Bounds{West: 100, South: -50, East: 180, North: 0}, 640, 480, 18)
	for _, p := range [][2]float64{{0, 0}, {320, 240}, {639.5, 12.25}} {
		lon, lat := coordAt(v, p[0], p[1])
		got := pixel(v, render.Coord{Lat: lat, Lon: lon})
		if d := max(got[0]-p[0], p[0]-got[0], got[1]-p[1], p[1]-got[1]); d > 1e-6 {
			t.Errorf("%v goes to %v", p, got)
		}
	}
}
