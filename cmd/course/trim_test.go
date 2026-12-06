package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/wisborg/course"
)

// fr24 is a KML laid out as Flightradar24 writes one: a report for each
// position with its time, at the times given, a degree of longitude apart,
// and a line between each two running. Each report's and line's text is
// returned too, to say what a trimmed copy holds.
func fr24(times ...string) (doc string, reports, lines []string) {
	var b strings.Builder
	b.WriteString("<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n<kml xmlns=\"http://www.opengis.net/kml/2.2\">\n  <Document>\n    <name>XX1/XXX1</name>\n    <Folder>\n      <name>Route</name>\n")
	coord := func(i int) string { return fmt.Sprintf("%d.000000,47.000000,%d", 8+i, 1000*i) }
	for i, at := range times {
		r := fmt.Sprintf("      <Placemark>\n        <name>%s</name>\n        <TimeStamp>\n          <when>%s</when>\n        </TimeStamp>\n        <Point>\n          <altitudeMode>absolute</altitudeMode>\n          <coordinates>%s</coordinates>\n        </Point>\n      </Placemark>\n", at, at, coord(i))
		reports = append(reports, r)
		b.WriteString(r)
	}
	b.WriteString("    </Folder>\n    <Folder>\n      <name>Trail</name>\n")
	for i := 0; i+1 < len(times); i++ {
		l := fmt.Sprintf("      <Placemark>\n        <MultiGeometry>\n          <LineString>\n            <coordinates>%s %s</coordinates>\n          </LineString>\n        </MultiGeometry>\n        <name>P-%d</name>\n      </Placemark>\n", coord(i), coord(i+1), i+1)
		lines = append(lines, l)
		b.WriteString(l)
	}
	b.WriteString("    </Folder>\n  </Document>\n</kml>\n")
	return b.String(), reports, lines
}

func after(t time.Time) func(time.Time) bool {
	return func(at time.Time) bool { return !at.Before(t) }
}

// A trimmed KML is the file with the reports left out, and every line that
// reaches one -- every other byte as it was.
func TestTrimKML(t *testing.T) {
	times := []string{"2024-10-11T22:14:05+00:00", "2024-10-11T22:14:12+00:00", "2024-10-12T07:18:33+00:00", "2024-10-12T07:19:00+00:00", "2024-10-12T07:20:00+00:00"}
	doc, reports, lines := fr24(times...)
	got, err := trimKML([]byte(doc), after(time.Date(2024, 10, 12, 7, 0, 0, 0, time.UTC)))
	if err != nil {
		t.Fatal(err)
	}
	want := doc
	for _, s := range []string{reports[0], reports[1], lines[0], lines[1]} {
		want = strings.Replace(want, s, "", 1)
	}
	if string(got.data) != want {
		t.Errorf("trimmed:\n%s\nwant:\n%s", got.data, want)
	}
	if got.kept != 3 || got.total != 5 || got.before != 2 || got.after != 0 {
		t.Errorf("kept %d of %d, %d before and %d after; want 3 of 5, 2 and 0", got.kept, got.total, got.before, got.after)
	}

	// A trail that is not a line between each two reports running cannot be
	// trimmed with them.
	odd := strings.Replace(doc, lines[2], "", 1)
	if _, err := trimKML([]byte(odd), after(time.Time{})); err == nil || !strings.Contains(err.Error(), "do not join") {
		t.Errorf("a line short: %v", err)
	}
	swapped := strings.Replace(doc, "<coordinates>10.000000,47.000000,2000 11.000000", "<coordinates>11.000000,47.000000,3000 10.000000", 1)
	if _, err := trimKML([]byte(swapped), after(time.Time{})); err == nil || !strings.Contains(err.Error(), "does not run from report 3") {
		t.Errorf("a line between other reports: %v", err)
	}
	if _, err := trimKML([]byte(doc), after(time.Date(2024, 10, 12, 7, 19, 30, 0, time.UTC))); err == nil || !strings.Contains(err.Error(), "keeps 1") {
		t.Errorf("one report kept: %v", err)
	}
	plan := "<kml><Document><Placemark><LineString><coordinates>8,47,0 9,47,0</coordinates></LineString></Placemark></Document></kml>"
	if _, err := trimKML([]byte(plan), after(time.Time{})); err == nil || !strings.Contains(err.Error(), "no times") {
		t.Errorf("a route with no times: %v", err)
	}
}

// A trimmed GPX is the file without the track points left out; a point
// with no time is refused, as nothing says whether it is in.
func TestTrimGPX(t *testing.T) {
	pt := func(i int) string {
		return fmt.Sprintf("      <trkpt lat=\"47\" lon=\"%d\">\n        <ele>400</ele>\n        <time>2024-10-12T07:0%d:00Z</time>\n      </trkpt>\n", 8+i, i)
	}
	doc := "<gpx>\n  <trk>\n    <trkseg>\n" + pt(0) + pt(1) + pt(2) + pt(3) + "    </trkseg>\n  </trk>\n</gpx>\n"
	got, err := trimGPX([]byte(doc), func(at time.Time) bool { return at.Minute() >= 1 && at.Minute() <= 2 })
	if err != nil {
		t.Fatal(err)
	}
	if want := "<gpx>\n  <trk>\n    <trkseg>\n" + pt(1) + pt(2) + "    </trkseg>\n  </trk>\n</gpx>\n"; string(got.data) != want {
		t.Errorf("trimmed:\n%s\nwant:\n%s", got.data, want)
	}
	if got.before != 1 || got.after != 1 {
		t.Errorf("%d before and %d after; want 1 and 1", got.before, got.after)
	}
	untimed := strings.Replace(doc, "<time>2024-10-12T07:02:00Z</time>", "", 1)
	if _, err := trimGPX([]byte(untimed), after(time.Time{})); err == nil || !strings.Contains(err.Error(), "point 3 has no time") {
		t.Errorf("a point with no time: %v", err)
	}
	// <trkptx> is not a track point; a self-closing one is.
	if spans, _ := elements([]byte(`<trkptx/><trkpt lat="1" lon="2"/>`), "trkpt"); len(spans) != 1 {
		t.Errorf("%d track points; want the self-closing one alone", len(spans))
	}
}

// trim writes the copy, named for the stretch kept, reads as the flight
// alone, and leaves the file it trimmed as it was; it never writes over
// that file, and refuses what it does not rewrite.
func TestTrimCommand(t *testing.T) {
	resetFlags(t, trimCmd)
	dir := t.TempDir()
	t.Chdir(dir)
	var times []string
	for i := 0; i < 4; i++ {
		times = append(times, time.Date(2024, 10, 11, 22, 14, 5+10*i, 0, time.UTC).Format(time.RFC3339))
	}
	for i := 0; i < 6; i++ {
		times = append(times, time.Date(2024, 10, 12, 7, 18, 33+5*i, 0, time.UTC).Format(time.RFC3339))
	}
	doc, _, _ := fr24(times...)
	in := filepath.Join(dir, "LX2804.kml")
	if err := os.WriteFile(in, []byte(doc), 0o644); err != nil {
		t.Fatal(err)
	}
	run := func(args ...string) (string, error) {
		t.Helper()
		resetNow(trimCmd)
		var stdout bytes.Buffer
		root.SetOut(&stdout)
		root.SetErr(&bytes.Buffer{})
		root.SetArgs(append([]string{"trim"}, args...))
		defer root.SetArgs(nil)
		err := root.Execute()
		return stdout.String(), err
	}
	out, err := run("--start", "2024-10-12T07:18:33Z", in)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "6 of 10 reports, 2024-10-12T07:18:33Z to 2024-10-12T07:18:58Z") || !strings.Contains(out, "left out   4 before, 0 after") {
		t.Errorf("the report:\n%s", out)
	}
	copied := filepath.Join(dir, "LX2804-2024-10-12T07.18.33Z-finish.kml")
	c, err := course.Read(copied)
	if err != nil {
		t.Fatal(err)
	}
	if !c.Start.Equal(time.Date(2024, 10, 12, 7, 18, 33, 0, time.UTC)) || len(c.Points) != 6 {
		t.Errorf("the copy starts %v with %d points; want 07:18:33 and 6", c.Start, len(c.Points))
	}
	if got, _ := os.ReadFile(in); string(got) != doc {
		t.Error("the file trimmed was changed")
	}

	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{in}, "say what to keep"},
		{[]string{"--start", "1h", "-o", in, in}, "the file being trimmed"},
		{[]string{"--start", "1h", "-o", filepath.Join(dir, ".", "LX2804.kml"), in}, "the file being trimmed"},
		{[]string{"--start", "1h", "run.fit"}, "FIT file is binary"},
		{[]string{"--start", "1h", "run.tcx"}, "totals"},
		{[]string{"--start", "1h", "strava:123"}, "Strava"},
		{[]string{"--start", "12", in}, "12km"},
	} {
		if _, err := run(tc.args...); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("trim %v: %v; want %q", tc.args, err, tc.want)
		}
	}
}
