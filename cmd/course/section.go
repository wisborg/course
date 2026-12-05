package main

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/wisborg/fitactivity/units"

	"github.com/wisborg/course"
)

// bound is one end of a section of a course, as --start or --end gives it: a
// distance along the course, a time into it, or a moment on the clock. The
// zero bound is no bound: the course's own start, or its finish.
type bound struct {
	text string
	// metres along the course, for a distance.
	metres float64
	// elapsed since the course's start, for a time into it.
	elapsed time.Duration
	// at is the moment, for a timestamp.
	at   time.Time
	kind boundKind
	// fromEnd is a distance or a time counted back from the course's
	// finish, written with a leading minus: -5km is the last five.
	fromEnd bool
}

type boundKind int

const (
	noBound boundKind = iota
	byDistance
	byElapsed
	byClock
)

// boundDistance is a distance with its unit: kilometres, miles or nautical
// miles, any case, a space between allowed. Metres are not among them: "m"
// is minutes, as in 45m and 1h30m, and a map of a section is rarely shorter
// than a tenth of a kilometre.
var boundDistance = regexp.MustCompile(`^(?i)(\d+(?:\.\d+)?)\s*(km|mi|nm)$`)

// boundDuration is an h/m/s duration, as videofx takes one: hours, minutes
// and seconds, largest first, each at most once and any case, fractions
// allowed. Hand-rolled rather than time.ParseDuration, which takes ms, us and
// ns, none of them a point in an activity, and not an upper-case H.
var boundDuration = regexp.MustCompile(`^(?i)(?:(\d+(?:\.\d+)?)h)?(?:(\d+(?:\.\d+)?)m)?(?:(\d+(?:\.\d+)?)s)?$`)

// boundClockDuration is a stopwatch's time, M:SS or H:MM:SS, the rightmost
// always seconds: 1:30 is a minute and a half.
var boundClockDuration = regexp.MustCompile(`^(\d+):(\d{1,2})(?::(\d{1,2}))?(\.\d+)?$`)

// boundTimestamps are the moments taken, each with its zone: without one
// the same words are a different moment on a machine set to another zone.
var boundTimestamps = []string{time.RFC3339, "2006-01-02 15:04:05Z07:00"}

// errNotABound is a value that is none of the forms a bound takes.
var errNotABound = errors.New("neither a distance nor a time")

// parseBound reads a --start or --end. A bare number is refused, not read:
// on a map it is as likely kilometres as seconds, and read the wrong way it
// is a map of somewhere else, drawn without complaint.
//
// A leading minus counts a distance or a time back from the finish, as
// Python's slices and ffmpeg's -sseof count from the end: --start -5km is
// the last five kilometres, whatever the course's length. A moment is on
// the clock, and has no other way to count.
func parseBound(flag, s string) (bound, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return bound{}, nil
	}
	if _, err := strconv.ParseFloat(s, 64); err == nil {
		return bound{}, fmt.Errorf("--%s %s: say which it is, %skm or %smi for a distance, %sm or %ss for a time", flag, s, s, s, s, s)
	}
	body, fromEnd := strings.CutPrefix(s, "-")
	b := bound{text: s, fromEnd: fromEnd}
	if m := boundDistance.FindStringSubmatch(body); m != nil {
		v, _ := strconv.ParseFloat(m[1], 64)
		var unit units.Unit
		switch strings.ToLower(m[2]) {
		case "km":
			unit = units.Kilometre
		case "mi":
			unit = units.Mile
		case "nm":
			unit = units.NauticalMile
		}
		b.kind, b.metres = byDistance, unit.ToSI(v)
		return b, nil
	}
	if m := boundClockDuration.FindStringSubmatch(body); m != nil {
		d, err := clockBound(m)
		if err != nil {
			return bound{}, fmt.Errorf("--%s %s: %w", flag, s, err)
		}
		b.kind, b.elapsed = byElapsed, d
		return b, nil
	}
	if m := boundDuration.FindStringSubmatch(body); m != nil {
		var secs float64
		given := false
		for i, mult := range []float64{3600, 60, 1} {
			if m[i+1] == "" {
				continue
			}
			v, _ := strconv.ParseFloat(m[i+1], 64)
			secs += v * mult
			given = true
		}
		if given {
			b.kind, b.elapsed = byElapsed, time.Duration(secs*float64(time.Second))
			return b, nil
		}
	}
	for _, layout := range boundTimestamps {
		if t, err := time.Parse(layout, body); err == nil {
			if fromEnd {
				return bound{}, fmt.Errorf("--%s %s: a moment is not counted from the finish; leave out the minus", flag, s)
			}
			b.kind, b.at = byClock, t
			return b, nil
		}
	}
	return bound{}, fmt.Errorf("--%s %s is %w: give a distance (12km, 7.5mi, 3nm), a time into the course (45m, 1h23m45s, 1:30, 1:23:45), either with a minus to count back from the finish (-5km, -10m), or a moment with its zone (2026-08-01T09:03:12+01:00 or ...Z)", flag, s, errNotABound)
}

// clockBound is a boundClockDuration's time. Only the leading part may be 60
// or more: 90:00 is ninety minutes, and 1:75 a typo rather than 135 seconds.
func clockBound(m []string) (time.Duration, error) {
	parts, names := []string{m[1], m[2]}, []string{"minutes", "seconds"}
	mults := []float64{60, 1}
	if m[3] != "" {
		parts, names, mults = []string{m[1], m[2], m[3]}, []string{"hours", "minutes", "seconds"}, []float64{3600, 60, 1}
	}
	parts[len(parts)-1] += m[4]
	var secs float64
	for i, p := range parts {
		v, _ := strconv.ParseFloat(p, 64)
		if i > 0 && v >= 60 {
			return 0, fmt.Errorf("the %s must be under 60; write 90:00 or 90m for ninety minutes", names[i])
		}
		secs += v * mults[i]
	}
	return time.Duration(secs * float64(time.Second)), nil
}

// section is the stretch of a course a map is of: its points from From to
// To, and the bounds asked for.
type section struct {
	From, To   int
	start, end bound
}

// sectionFlags is the section --start and --end ask for, and whether they
// asked for one: without them, the whole course.
func sectionFlags(c *course.Course) (section, bool, error) {
	start, err := parseBound("start", mapOpts.start)
	if err != nil {
		return section{}, false, err
	}
	end, err := parseBound("end", mapOpts.end)
	if err != nil {
		return section{}, false, err
	}
	if start.kind == noBound && end.kind == noBound {
		return section{From: 0, To: len(c.Points) - 1}, false, nil
	}
	s, err := sectionOf(c, start, end)
	return s, err == nil, err
}

// sectionOf is the stretch of c from start to end: from the first point at
// or past start to the last at or before end, either counted back from the
// finish where it says so. Either may be no bound, and
// the two need not be given the same way -- from 12km to 1h30m is a section.
// An end past the finish is the finish, and a moment before the start the
// start; a start past the finish, or an end before the start, has nothing
// to draw.
func sectionOf(c *course.Course, start, end bound) (section, error) {
	n := len(c.Points)
	s := section{From: 0, To: n - 1, start: start, end: end}
	var along []float64
	value := func(b bound) (func(i int) float64, float64, error) {
		switch b.kind {
		case byDistance:
			if along == nil {
				along = c.Along()
			}
			v := b.metres
			if b.fromEnd {
				v = along[n-1] - v
			}
			return func(i int) float64 { return along[i] }, v, nil
		case byElapsed, byClock:
			if !c.Timed {
				return nil, 0, fmt.Errorf("%s is a time, and the course has no times; give a distance, such as 12km", b.text)
			}
			at := b.elapsed
			switch {
			case b.kind == byClock:
				at = b.at.Sub(c.Start)
			case b.fromEnd:
				at = c.Points[n-1].Elapsed - at
			}
			return func(i int) float64 { return float64(c.Points[i].Elapsed) }, float64(at), nil
		}
		return nil, 0, nil
	}
	if start.kind != noBound {
		of, v, err := value(start)
		if err != nil {
			return s, fmt.Errorf("--start %w", err)
		}
		i := 0
		for i < n && of(i) < v {
			i++
		}
		if i >= n-1 {
			return s, fmt.Errorf("--start %s is at or past the course's finish", start.text)
		}
		s.From = i
	}
	if end.kind != noBound {
		of, v, err := value(end)
		if err != nil {
			return s, fmt.Errorf("--end %w", err)
		}
		i := n - 1
		for i >= 0 && of(i) > v {
			i--
		}
		if i <= 0 {
			return s, fmt.Errorf("--end %s is at or before the course's start", end.text)
		}
		s.To = i
	}
	if s.To <= s.From {
		return s, fmt.Errorf("the course has nothing from --start %s to --end %s", orStart(start), orFinish(end))
	}
	return s, nil
}

func orStart(b bound) string {
	if b.kind == noBound {
		return "its start"
	}
	return b.text
}

func orFinish(b bound) string {
	if b.kind == noBound {
		return "its finish"
	}
	return b.text
}

// part is the section's points as a course of their own, for what is worked
// out over the section alone: its colours, where its view is.
func (s section) part(c *course.Course) *course.Course {
	out := *c
	out.Points = c.Points[s.From : s.To+1]
	// The device's totals of climb are the whole activity's.
	out.HasElevationTotals, out.TotalAscent, out.TotalDescent = false, 0, 0
	return &out
}

// line is the section as the report says it: how far along the course it
// begins and ends, of how far the course goes, and when.
func (s section) line(c *course.Course, u units.Set) string {
	along := c.Along()
	out := fmt.Sprintf("%.2f to %s of %s", u.Distance.FromSI(along[s.From]), distance(along[s.To], u), distance(along[len(along)-1], u))
	if c.Timed {
		out += fmt.Sprintf(", %s to %s into it", clock(c.Points[s.From].Elapsed), clock(c.Points[s.To].Elapsed))
	}
	return out
}

// sectionName is what a section's map is called by default: the course's
// name and the bounds as given, so maps of two sections of one course, and
// of the whole of it, do not overwrite each other. A bound counted from the
// finish is written "last5km" rather than "-5km", which would put two
// hyphens together in the name.
func sectionName(name string, start, end bound) string {
	clean := strings.NewReplacer(":", ".", "/", "-", " ", "")
	written := func(b bound, none string) string {
		switch {
		case b.kind == noBound:
			return none
		case b.fromEnd:
			return "last" + clean.Replace(strings.TrimPrefix(b.text, "-"))
		}
		return clean.Replace(b.text)
	}
	return name + "-" + written(start, "start") + "-" + written(end, "finish")
}
