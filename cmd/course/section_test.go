package main

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/wisborg/course"
)

func TestParseBound(t *testing.T) {
	at := time.Date(2026, 8, 1, 8, 3, 12, 0, time.UTC)
	for _, tc := range []struct {
		in      string
		kind    boundKind
		metres  float64
		elapsed time.Duration
		at      time.Time
	}{
		{"", noBound, 0, 0, time.Time{}},
		{"12km", byDistance, 12000, 0, time.Time{}},
		{"12.5 KM", byDistance, 12500, 0, time.Time{}},
		{"2mi", byDistance, 2 * 1609.344, 0, time.Time{}},
		{"1nm", byDistance, 1852, 0, time.Time{}},
		{"45m", byElapsed, 0, 45 * time.Minute, time.Time{}},
		{"1h23m45s", byElapsed, 0, time.Hour + 23*time.Minute + 45*time.Second, time.Time{}},
		{"3H", byElapsed, 0, 3 * time.Hour, time.Time{}},
		{"1.5h", byElapsed, 0, 90 * time.Minute, time.Time{}},
		{"1:30", byElapsed, 0, 90 * time.Second, time.Time{}},
		{"1:23:45", byElapsed, 0, time.Hour + 23*time.Minute + 45*time.Second, time.Time{}},
		{"90:00", byElapsed, 0, 90 * time.Minute, time.Time{}},
		{"1:30.5", byElapsed, 0, 90*time.Second + 500*time.Millisecond, time.Time{}},
		{"2026-08-01T09:03:12+01:00", byClock, 0, 0, at},
		{"2026-08-01 08:03:12Z", byClock, 0, 0, at},
	} {
		b, err := parseBound("start", tc.in)
		if err != nil {
			t.Errorf("%q: %v", tc.in, err)
			continue
		}
		if b.kind != tc.kind || b.metres != tc.metres || b.elapsed != tc.elapsed || !b.at.Equal(tc.at) || b.fromEnd {
			t.Errorf("%q is %+v", tc.in, b)
		}
		// With a minus, the same counted back from the finish.
		if tc.kind == byDistance || tc.kind == byElapsed {
			back, err := parseBound("start", "-"+tc.in)
			if err != nil || !back.fromEnd || back.kind != tc.kind || back.metres != tc.metres || back.elapsed != tc.elapsed {
				t.Errorf("-%s is %+v, %v", tc.in, back, err)
			}
		}
	}
}

// A bare number could be kilometres or seconds, and is refused with both
// spelled out; what is no bound at all names every form; a clock with a
// part out of range is a typo, and said so.
func TestParseBoundRefuses(t *testing.T) {
	_, err := parseBound("start", "12")
	if err == nil || !strings.Contains(err.Error(), "12km") || !strings.Contains(err.Error(), "12m") {
		t.Errorf("a bare number: %v", err)
	}
	for _, in := range []string{"12ms", "12 metres", "1s2h", "2026-08-01T09:03:12", "soon", "12m30"} {
		if _, err := parseBound("end", in); !errors.Is(err, errNotABound) {
			t.Errorf("%q: %v", in, err)
		}
	}
	for _, in := range []string{"-", "--5km", "- 5km"} {
		if _, err := parseBound("end", in); !errors.Is(err, errNotABound) {
			t.Errorf("%q: %v", in, err)
		}
	}
	if _, err := parseBound("start", "-5"); err == nil || !strings.Contains(err.Error(), "-5km") {
		t.Errorf("a bare number back from the finish: %v", err)
	}
	if _, err := parseBound("start", "-2026-08-01T09:03:12Z"); err == nil || !strings.Contains(err.Error(), "not counted from the finish") {
		t.Errorf("a moment back from the finish: %v", err)
	}
	if _, err := parseBound("end", "1:75"); err == nil || !strings.Contains(err.Error(), "under 60") {
		t.Errorf("1:75: %v", err)
	}
}

// timedLine is a course of n points 100 m apart, a minute apart, recorded
// with distance, from 06:00 UTC.
func timedLine(n int) *course.Course {
	c := &course.Course{Timed: true, Start: time.Date(2026, 4, 2, 6, 0, 0, 0, time.UTC)}
	for i := 0; i < n; i++ {
		c.Points = append(c.Points, course.Point{
			Lat: 10, Lon: 20 + float64(i)*0.0009, Elapsed: time.Duration(i) * time.Minute,
			HasDistance: true, Distance: float64(i) * 100,
		})
	}
	return c
}

func TestSectionOf(t *testing.T) {
	c := timedLine(51) // 5 km in 50 minutes
	b := func(s string) bound {
		t.Helper()
		v, err := parseBound("start", s)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	for _, tc := range []struct {
		start, end string
		from, to   int
	}{
		{"1km", "2km", 10, 20},
		{"1.05km", "1.95km", 11, 19}, // the points inside, not interpolated
		{"10m", "20m", 10, 20},       // minutes
		{"1km", "30:00", 10, 30},     // the two ends given two ways
		{"", "1km", 0, 10},           // from the start
		{"4km", "", 40, 50},          // to the finish
		{"4km", "9km", 40, 50},       // an end past the finish is the finish
		{"-1km", "", 40, 50},         // the last kilometre
		{"-10m", "", 40, 50},         // the last ten minutes
		{"-2km", "-1km", 30, 40},     // the kilometre before it
		{"1km", "-0:30", 10, 49},     // to half a minute before the finish
		{"-9km", "1km", 0, 10},       // back past the start is the start
	} {
		s, err := sectionOf(c, b(tc.start), b(tc.end))
		if err != nil {
			t.Errorf("%s to %s: %v", tc.start, tc.end, err)
			continue
		}
		if s.From != tc.from || s.To != tc.to {
			t.Errorf("%s to %s is points %d to %d; want %d to %d", tc.start, tc.end, s.From, s.To, tc.from, tc.to)
		}
	}
	// A moment, and one in another zone; and a moment before the course
	// is its start.
	if s, err := sectionOf(c, b("2026-04-02T06:05:00Z"), b("2026-04-02T08:15:00+02:00")); err != nil || s.From != 5 || s.To != 15 {
		t.Errorf("by the clock: %+v, %v", s, err)
	}
	if s, err := sectionOf(c, b("2026-04-02T05:00:00Z"), b("1km")); err != nil || s.From != 0 {
		t.Errorf("a moment before the start: %+v, %v", s, err)
	}
	for _, tc := range []struct{ start, end, want string }{
		{"6km", "", "past the course's finish"},
		{"", "2026-04-02T05:00:00Z", "before the course's start"},
		{"3km", "2km", "nothing from --start 3km to --end 2km"},
		{"1.01km", "1.09km", "nothing from"},
		{"-0km", "", "past the course's finish"},
		{"", "-9km", "before the course's start"},
	} {
		if _, err := sectionOf(c, b(tc.start), b(tc.end)); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s to %s: %v; want %q", tc.start, tc.end, err, tc.want)
		}
	}
	// A plan has distance and no clock.
	plan := timedLine(51)
	plan.Timed = false
	if _, err := sectionOf(plan, b("10m"), bound{}); err == nil || !strings.Contains(err.Error(), "no times") {
		t.Errorf("a time on a plan: %v", err)
	}
	if s, err := sectionOf(plan, b("1km"), b("2km")); err != nil || s.From != 10 || s.To != 20 {
		t.Errorf("a distance on a plan: %+v, %v", s, err)
	}
}

// The default name says which section, so it does not overwrite the map of
// the whole course or of another section.
func TestSectionName(t *testing.T) {
	b := func(s string) bound { v, _ := parseBound("start", s); return v }
	for _, tc := range []struct{ start, end, want string }{
		{"12km", "15km", "run-12km-15km"},
		{"1:30:00", "", "run-1.30.00-finish"},
		{"", "2026-08-01T09:03:12+01:00", "run-start-2026-08-01T09.03.12+01.00"},
		{"-5km", "", "run-last5km-finish"},
		{"10km", "-1:30", "run-10km-last1.30"},
	} {
		if got := sectionName("run", b(tc.start), b(tc.end)); got != tc.want {
			t.Errorf("%s to %s is %q; want %q", tc.start, tc.end, got, tc.want)
		}
	}
}
