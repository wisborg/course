package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/wisborg/cobrakit/strava"

	"github.com/wisborg/course"
)

var trimOpts struct {
	start, end string
	out        string
}

var trimCmd = &cobra.Command{
	Use:   "trim FILE",
	Short: "Write a copy of a KML or GPX file without the records outside a stretch of it",
	Long: `trim writes a copy of FILE with only the records from --start to --end in
it, and the file otherwise exactly as it was: the rest of its words, its
layout, its spacing. A flight tracker sometimes adds to a flight what its
transponder sent the night before -- hours of an aircraft towed round a
hangar -- and every command then reads the flight as starting then.

--start and --end take what map's do: a distance along the course (12km,
7.5mi, 3nm), a time into it (45m, 1h23m45s, 1:23:45), either with a minus to
count back from the finish (-5km), or a moment with its zone
(2024-10-12T07:18:33Z). Each is resolved on the course as a summary reads it,
to the moment of the first report at or past --start and the last at or
before --end, and every record of the file from the one moment to the other
is kept -- one a summary leaves out as a stray fix included.

A Flightradar24 KML is trimmed, its reports and the trail drawn between
them, and a GPX, its track points. A FIT file is binary and a TCX's laps
carry totals the records would no longer add up to, so neither is.

The copy is written to --out, or by default to the file's name with the
stretch kept, in this directory; never over FILE itself.`,
	Args: cobra.ExactArgs(1),
	RunE: runTrim,
}

func init() {
	f := trimCmd.Flags()
	f.StringVar(&trimOpts.start, "start", "", "keep the records from here: a distance along the course (12km, 7.5mi, 3nm), a time into it (45m, 1h23m45s, 1:30, 1:23:45), either with a minus to count back from the finish (-5km), or a moment with its zone (2024-10-12T07:18:33Z)")
	f.StringVar(&trimOpts.end, "end", "", "keep the records up to here; the same forms as --start")
	f.StringVarP(&trimOpts.out, "out", "o", "", "the file to write (default: the file's name with the stretch kept, in this directory)")
	root.AddCommand(trimCmd)
}

func runTrim(cmd *cobra.Command, args []string) error {
	path := args[0]
	if _, ok := strava.ID(path); ok {
		return fmt.Errorf("%s is an activity on Strava; trim the file your device recorded", path)
	}
	ext := strings.ToLower(filepath.Ext(path))
	var trim func([]byte, func(time.Time) bool) (trimmed, error)
	switch ext {
	case ".kml":
		trim = trimKML
	case ".gpx":
		trim = trimGPX
	case ".fit":
		return fmt.Errorf("%s: a FIT file is binary, and trim rewrites only KML and GPX; map --start and --end draw a stretch of it", path)
	case ".tcx":
		return fmt.Errorf("%s: a TCX's laps carry totals its records would no longer add up to, and trim rewrites only KML and GPX; map --start and --end draw a stretch of it", path)
	default:
		return fmt.Errorf("%s: trim rewrites only KML and GPX files", path)
	}
	start, err := parseBound("start", trimOpts.start)
	if err != nil {
		return err
	}
	end, err := parseBound("end", trimOpts.end)
	if err != nil {
		return err
	}
	if start.kind == noBound && end.kind == noBound {
		return errors.New("say what to keep, with --start, --end or both")
	}
	c, err := course.Read(path)
	if err != nil {
		return err
	}
	if !c.Timed {
		return fmt.Errorf("%s has no times, and trim keeps a file's records by when they were made", path)
	}
	sec, err := sectionOf(c, start, end)
	if err != nil {
		return err
	}
	from, to := c.Start.Add(c.Points[sec.From].Elapsed), c.Start.Add(c.Points[sec.To].Elapsed)

	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	t, err := trim(data, func(at time.Time) bool { return !at.Before(from) && !at.After(to) })
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}

	out := trimOpts.out
	if out == "" {
		out = sectionName(nameOf(path), start, end) + filepath.Ext(path)
	}
	if same(out, path) {
		return fmt.Errorf("--out %s is the file being trimmed; write the copy elsewhere", out)
	}
	if err := writeAtomic(out, t.data, info.Mode().Perm()); err != nil {
		return err
	}
	w := cmd.OutOrStdout()
	fmt.Fprintf(w, "%-10s %s, %d of %d %s, %s to %s\n", "trimmed", out, t.kept, t.total, t.unit, from.UTC().Format(time.RFC3339), to.UTC().Format(time.RFC3339))
	fmt.Fprintf(w, "%-10s %d before, %d after\n", "left out", t.before, t.after)
	return nil
}

// trimmed is a file trimmed: its bytes, and how many of its records were
// kept, of how many, and left out either side.
type trimmed struct {
	data                       []byte
	kept, total, before, after int
	unit                       string
}

// span is a record in a file: the bytes from its line's start to the end
// of the line it ends on, so that leaving it out leaves no blank line.
type span struct{ from, to int }

// lineSpan is the span of the element from start to end: back over the
// spaces before it on its line, and on over the line's end after it.
func lineSpan(data []byte, start, end int) span {
	from := start
	for from > 0 && (data[from-1] == ' ' || data[from-1] == '\t') {
		from--
	}
	if from > 0 && data[from-1] != '\n' {
		from = start // not alone on its line: only the element goes
	}
	to := end
	if to < len(data) && data[to] == '\r' {
		to++
	}
	if to < len(data) && data[to] == '\n' && from != start {
		to++
	}
	return span{from, to}
}

// elements are the spans of every <name>...</name> in data, and each
// element's own bytes. A self-closing one, <name .../>, is one too.
func elements(data []byte, name string) ([]span, [][]byte) {
	open, closing := []byte("<"+name), []byte("</"+name+">")
	var spans []span
	var bodies [][]byte
	for i := 0; ; {
		s := bytes.Index(data[i:], open)
		if s < 0 {
			return spans, bodies
		}
		s += i
		// <name> or <name ...>, not <nameOther>.
		if next := s + len(open); next < len(data) && !strings.ContainsRune(" \t\r\n>/", rune(data[next])) {
			i = next
			continue
		}
		var e int
		gt := bytes.IndexByte(data[s:], '>')
		if gt > 0 && data[s+gt-1] == '/' {
			e = s + gt + 1
		} else if c := bytes.Index(data[s:], closing); c >= 0 {
			e = s + c + len(closing)
		} else {
			return spans, bodies
		}
		spans = append(spans, lineSpan(data, s, e))
		bodies = append(bodies, data[s:e])
		i = e
	}
}

// inner is the text of the first <name>...</name> in b, trimmed.
func inner(b []byte, name string) (string, bool) {
	s := bytes.Index(b, []byte("<"+name+">"))
	if s < 0 {
		return "", false
	}
	s += len(name) + 2
	e := bytes.Index(b[s:], []byte("</"+name+">"))
	if e < 0 {
		return "", false
	}
	return strings.TrimSpace(string(b[s : s+e])), true
}

// without is data with the spans left out.
func without(data []byte, drop []span) []byte {
	out := make([]byte, 0, len(data))
	at := 0
	for _, s := range drop {
		out = append(out, data[at:s.from]...)
		at = s.to
	}
	return append(out, data[at:]...)
}

// trimKML is a Flightradar24 KML with only the reports keep keeps: each a
// Placemark with a TimeStamp, and the trail drawn between them, a Placemark
// with a LineString for each two reports running, left out where it
// reaches a report left out. A KML laid out otherwise is not trimmed: what
// its lines are of could not be told.
func trimKML(data []byte, keep func(time.Time) bool) (trimmed, error) {
	spans, bodies := elements(data, "Placemark")
	var reports, trail []int
	var coords []string
	for i, b := range bodies {
		switch {
		case bytes.Contains(b, []byte("<when>")):
			reports = append(reports, i)
			c, _ := inner(b, "coordinates")
			coords = append(coords, c)
		case bytes.Contains(b, []byte("<LineString>")):
			trail = append(trail, i)
		}
	}
	if len(reports) == 0 {
		return trimmed{}, errors.New("its records have no times to trim by; trim rewrites a Flightradar24 KML, a report for each position with its time")
	}
	if len(trail) > 0 && len(trail) != len(reports)-1 {
		return trimmed{}, fmt.Errorf("its %d lines do not join its %d reports two by two, as a Flightradar24 file's do, so what each is of cannot be told", len(trail), len(reports))
	}
	for k, i := range trail {
		c, _ := inner(bodies[i], "coordinates")
		ends := strings.Fields(c)
		if len(ends) != 2 || ends[0] != coords[k] || ends[1] != coords[k+1] {
			return trimmed{}, fmt.Errorf("its line %d does not run from report %d to report %d, as a Flightradar24 file's do, so what its lines are of cannot be told", k+1, k+1, k+2)
		}
	}
	t := trimmed{total: len(reports), unit: "reports"}
	kept := make([]bool, len(reports))
	for k, i := range reports {
		w, _ := inner(bodies[i], "when")
		at, err := time.Parse(time.RFC3339, w)
		if err != nil {
			return trimmed{}, fmt.Errorf("report %d's time %q: %w", k+1, w, err)
		}
		kept[k] = keep(at)
	}
	drop := map[int]bool{}
	for k, i := range reports {
		if !kept[k] {
			drop[i] = true
		}
	}
	for k, i := range trail {
		if !kept[k] || !kept[k+1] {
			drop[i] = true
		}
	}
	t.tally(kept)
	if t.kept < 2 {
		return trimmed{}, fmt.Errorf("the stretch keeps %d of its reports", t.kept)
	}
	var out []span
	for i, s := range spans {
		if drop[i] {
			out = append(out, s)
		}
	}
	t.data = without(data, out)
	return t, nil
}

// trimGPX is a GPX with only the track points keep keeps. A point with no
// time cannot be told in or out, and the file is not trimmed.
func trimGPX(data []byte, keep func(time.Time) bool) (trimmed, error) {
	spans, bodies := elements(data, "trkpt")
	if len(spans) == 0 {
		return trimmed{}, errors.New("it has no track points to trim")
	}
	t := trimmed{total: len(spans), unit: "track points"}
	kept := make([]bool, len(spans))
	var drop []span
	for i, b := range bodies {
		w, ok := inner(b, "time")
		if !ok {
			return trimmed{}, fmt.Errorf("track point %d has no time, so whether it is in the stretch cannot be told", i+1)
		}
		at, err := time.Parse(time.RFC3339, w)
		if err != nil {
			return trimmed{}, fmt.Errorf("track point %d's time %q: %w", i+1, w, err)
		}
		if kept[i] = keep(at); !kept[i] {
			drop = append(drop, spans[i])
		}
	}
	t.tally(kept)
	if t.kept < 2 {
		return trimmed{}, fmt.Errorf("the stretch keeps %d of its track points", t.kept)
	}
	t.data = without(data, drop)
	return t, nil
}

// tally counts the records kept, and those left out before the first kept
// and after the last.
func (t *trimmed) tally(kept []bool) {
	first, last := -1, -1
	for i, k := range kept {
		if k {
			t.kept++
			if first < 0 {
				first = i
			}
			last = i
		}
	}
	if first < 0 {
		t.before = len(kept)
		return
	}
	t.before, t.after = first, len(kept)-1-last
}

// same reports whether a and b are one file: by name, or as the system
// knows it, through a link or another spelling of the path.
func same(a, b string) bool {
	if filepath.Clean(a) == filepath.Clean(b) {
		return true
	}
	ia, errA := os.Stat(a)
	ib, errB := os.Stat(b)
	return errA == nil && errB == nil && os.SameFile(ia, ib)
}

// writeAtomic writes data to a temporary name beside path and renames it,
// so an interrupted write never leaves half a file under the name asked for.
// The file is given perm, the file it is a copy of's: a temporary file is
// readable by its owner alone.
func writeAtomic(path string, data []byte, perm os.FileMode) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Chmod(perm); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
