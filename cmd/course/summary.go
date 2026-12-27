package main

import (
	"errors"
	"fmt"
	"io"
	"math"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/wisborg/fitactivity/units"
	"github.com/wisborg/osmbase/fetch"
	"github.com/wisborg/osmbase/locate"
	"github.com/wisborg/osmbase/slice"
	"github.com/wisborg/output"
	"github.com/wisborg/output/table"

	"github.com/wisborg/course"
	"github.com/wisborg/course/summary"

	"github.com/wisborg/cobrakit/strava"
	cw "github.com/wisborg/cobrakit/weather"
)

var summaryOpts struct {
	detailed bool
	depth    string
	maxRows  int
	store    string
	archive  string
	language string
	prefix   string
	gap      float64
	yes      bool
	format   formatFlag
	strava   bool
	gear     bool
	weather  cw.Options
	every    string
	raw      bool
	pauses   bool
}

var summaryCmd = &cobra.Command{
	Use:   "summary COURSE [COURSE ...]",
	Short: "Say where a course went",
	Long: `summary says where a course went: by default as one line, a chain of the
places it passed through, and with --detailed as the change log behind it --
one row each time the course entered a different place, with how far in it was.

At street depth, a stretch on no named way -- a path, a station concourse --
is named by its suburb when it is at least --suburb-gap metres long or in a
suburb other than the streets either side; otherwise it is left out of the
line, and shown in --detailed.

--depth is the finest level named: country, region, city, locality, macrohood,
neighbourhood, area (a park, a campus, an airport) or street. Named water -- a sea, a strait, a bay -- is named at
every depth. The default, auto, takes the finest depth whose change log fits
--max-rows rows: a local run is named street by street, a flight no finer than
the towns it flew over -- the airports at its ends are named all the same --
and a long one falls back to regions and countries by itself.

A flight -- a stretch faster than anything taxis -- gets a block after the
summary: what flew, from where and which runway, its out, off, on and in times,
its cruise levels, any holds, top speed and distance, in nautical miles, feet and knots
unless --units or --unit say otherwise.

With --strava, a file is given what Strava says about the activity that
started when it did: its title, above the line; with --detailed, its page,
description and segments; all of it in JSON and YAML. A course can also be an
activity on Strava, strava:ID; see "course strava".

With --pauses, a recording's pauses are listed: when the timer stopped and
started again, how far along the course, and how far it moved meanwhile --
after the line, with --detailed, and in JSON and YAML. Several files merged
are paused between them, as they are in fitdash.

Several files are one course, merged in the order they were recorded.`,
	Args: cobra.MinimumNArgs(1),
	RunE: runSummary,
}

func init() {
	f := summaryCmd.Flags()
	f.BoolVar(&summaryOpts.detailed, "detailed", false, "the change log rather than one line")
	f.StringVar(&summaryOpts.depth, "depth", "auto", "the finest level named: auto, "+depthNames())
	f.IntVar(&summaryOpts.maxRows, "max-rows", summary.DefaultMaxRows, "the most rows --depth auto may produce")
	f.StringVar(&summaryOpts.store, "store", "", "the osmbase store to read places from (default: osmbase's own)")
	f.StringVar(&summaryOpts.archive, "archive", "", "which archive in the store, when it holds several")
	f.StringVar(&summaryOpts.language, "lang", "", "prefer names in this language, e.g. en; default is the local spelling")
	f.StringVar(&summaryOpts.prefix, "prefix", "city", "what the one line names ahead of its chain: city (the city's mapped extent, or the place whose reach the course is most within), locality (the locality level's answer), or none")
	f.BoolVar(&summaryOpts.yes, "yes", false, "fetch the map the summary needs without asking")
	f.Float64Var(&summaryOpts.gap, "suburb-gap", summary.DefaultSuburbGap, "at street depth, how long in metres a stretch on no named way must be to be named by its suburb when the streets either side are in the same one")
	f.BoolVar(&summaryOpts.strava, "strava", false, "give a file Strava's title, description and segments, from your activity there that started when it did; see \"course strava\"")
	f.BoolVar(&summaryOpts.gear, "strava-gear", false, "with a course from Strava, ask for its gear's brand, model and description too, shown with --detailed")
	summaryOpts.format = formatFlag{Format: output.Text}
	f.Var(&summaryOpts.format, "format", "output format: text, csv, json or yaml")
	cw.AddFlags(f, &summaryOpts.weather, "say the weather the course was done in -- its temperatures, dew point and "+
		"wind, and on a run what the wind, the heat and the altitude cost it -- with --detailed and in JSON and YAML. "+
		"It is Open-Meteo's model weather, at a place every 10 km along the course (twenty spread along a longer one), and NOTE that fetching it sends "+
		"the area and hours of the course to open-meteo.com, once; the answer is kept under your user cache directory")
	f.StringVar(&summaryOpts.every, "weather-every", "", "with --weather, a row of the weather along the course each "+
		"distance or duration -- 2km, 1mi, 30m (minutes), 1h -- shown with --detailed and in JSON and YAML: where and when, "+
		"the temperature, dew point, humidity, wind, gusts, the wind as you met it, and the sunlight "+
		"(default every km, or mile, on foot, and every 5 on anything else)")
	f.BoolVar(&summaryOpts.raw, "weather-raw", false, "with --weather, put the weather as fetched in JSON and YAML too: "+
		"each place's hourly readings")
	f.BoolVar(&summaryOpts.pauses, "pauses", false, "list where the recording was paused: when the timer stopped and "+
		"started again, by elapsed time, the timer's own and the time of day, how far along, and how far it moved meanwhile")
	root.AddCommand(summaryCmd)
}

func depthNames() string {
	var names []string
	for _, d := range summary.Depths {
		names = append(names, d.String())
	}
	return strings.Join(names, ", ")
}

func parseDepth(s string) (locate.Level, bool, error) {
	if s == "auto" {
		return 0, true, nil
	}
	if l, ok := locate.ParseLevel(s); ok {
		for _, d := range summary.Depths {
			if d == l {
				return l, false, nil
			}
		}
	}
	return 0, false, fmt.Errorf("--depth %q is not auto or one of %s", s, depthNames())
}

func runSummary(cmd *cobra.Command, args []string) error {
	depth, auto, err := parseDepth(summaryOpts.depth)
	if err != nil {
		return err
	}
	pre, ok := summary.Prefixes[summaryOpts.prefix]
	if !ok {
		return fmt.Errorf("--prefix %q is not city, locality or none", summaryOpts.prefix)
	}
	c, err := course.ReadWith(loader(cmd, strava.Fetch{Attach: summaryOpts.strava, Gear: summaryOpts.gear}), args...)
	if err != nil {
		return err
	}
	wx, err := resolveWeather(cmd, c)
	if err != nil {
		return err
	}
	spacing, err := parseEvery(summaryOpts.every)
	if err != nil {
		return err
	}
	if !summaryOpts.weather.Weather {
		for _, name := range []string{"weather-every", "weather-raw"} {
			if cmd.Flags().Changed(name) {
				fmt.Fprintf(cmd.ErrOrStderr(), "course: --%s is only read with --weather\n", name)
			}
		}
	}
	if len(c.Points) == 0 {
		// No position, so no weather either: said, if it was asked for.
		cw.WriteNote(cmd.ErrOrStderr(), wx, c.Track, units.Set{}, "the summary")
		// Nowhere to look up: what Strava says about it is all there is to
		// say, where it says anything, and there is no store to open.
		if c.Strava != nil {
			return writeUnplaced(cmd, c)
		}
		return errors.New("the course has no positions to look up")
	}
	st, err := openStore(summaryOpts.store, summaryOpts.archive)
	if err != nil {
		return err
	}
	n, offered := summaryNeed(st, c, depth, auto)
	if offered && offerToFill(cmd.Context(), cmd.ErrOrStderr(), n, summaryOpts.yes) {
		if st, err = openStore(summaryOpts.store, summaryOpts.archive); err != nil {
			return err
		}
	}
	if err := st.empty(); err != nil {
		return err
	}
	legs, err := flightLegs(cmd.Context(), c, st, summaryOpts.language)
	if err != nil {
		return err
	}
	s, err := summary.Summarise(cmd.Context(), c, st.tileSource(), summary.Options{
		Depth: depth, Auto: auto, MaxRows: summaryOpts.maxRows, Flight: len(legs) > 0,
		Language: summaryOpts.language, Boundaries: st.boundarySource(),
		Holdings: st.holdings(), Prefix: pre, SuburbGap: summaryOpts.gap,
	})
	if err != nil {
		return err
	}
	flightEnds(s, legs)
	var all []locate.Match
	for _, l := range legs {
		for _, m := range []*locate.Match{l.From, l.To} {
			if m != nil {
				all = append(all, *m)
			}
		}
	}
	for _, r := range s.Rows {
		all = append(all, r.Places...)
	}
	for _, m := range []*locate.Match{s.Departure, s.Arrival} {
		if m != nil {
			all = append(all, *m)
		}
	}
	credits := st.credits(all)

	// The offer has already said what the store lacks, and a wide course
	// needs only its ends: the note is for a local course nobody was asked
	// about -- one whose store holds most of it, but not all.
	if !offered && len(n.areas) <= 1 {
		writeShortfall(cmd.ErrOrStderr(), st, s)
	}

	out := cmd.OutOrStdout()
	shown := unitsShown
	if len(legs) > 0 {
		shown = flightUnits
	}
	u, err := shown(cmd, summaryOpts.format.Format)
	if err != nil {
		return err
	}
	// What was sent, and the credit, on stderr whatever the format: stdout
	// is the summary, which a script may be reading.
	cw.WriteNote(cmd.ErrOrStderr(), wx, c.Track, u, "the summary")
	costs, hasCosts := weatherCosts(wx, c, u)
	data := jsonSummary(c, s, legs, credits)
	if spacing == (every{}) {
		spacing = defaultEvery(c.Sport, u)
	}
	along := weatherAlong(wx.Report, c, spacing)
	data.Weather = weatherJSON(cw.JSONOf(wx, c.Track, costs, hasCosts), along, spacing, wx.Report, summaryOpts.raw)
	paused, located := pauses(c)
	if summaryOpts.pauses {
		data.Pauses = pausesJSON(paused, located)
	}
	doc := output.Document{Data: data}
	if summaryOpts.format.Format == output.Text {
		writeTitle(out, c)
	}
	if summaryOpts.format.Format == output.Text && !summaryOpts.detailed {
		writeOneLiner(out, s, nil)
		writeFlights(out, c, legs, u)
		writeCredits(out, credits)
		if summaryOpts.pauses {
			writePauses(out, c, paused, located, u)
		}
		return nil
	}
	doc.Table = summaryTable(s, u)
	if err := doc.Write(out, summaryOpts.format.Format); err != nil {
		return err
	}
	if summaryOpts.format.Format == output.Text {
		writeFlights(out, c, legs, u)
		writeStrava(out, c, u)
		writeWeather(out, wx, c, costs, hasCosts, u)
		writeWeatherAlong(out, along, u)
		if summaryOpts.pauses {
			writePauses(out, c, paused, located, u)
		}
		writeFooter(out, c, s, credits, u)
	}
	return nil
}

// flightEnds gives the chain the airports the flight block names, at an end
// where the course was already flying or still was: there the course's own
// first or last fix is outside the airport, and only the runway, which the
// leg's airport is found by, says which it was. At area depth or finer the
// airports are rows, and are left to them.
func flightEnds(s *summary.Summary, legs []legPlace) {
	if len(legs) == 0 || s.Depth >= locate.Area {
		return
	}
	if first := legs[0]; s.Departure == nil && first.OutFirst {
		s.Departure = first.From
	}
	if last := legs[len(legs)-1]; s.Arrival == nil && last.InLast {
		s.Arrival = last.To
	}
}

// writeShortfall says, on stderr so it reaches a person whatever the format,
// which levels the store could not name along this course for want of the
// map, and how to fill it. Without it a run through an unfetched city reads
// as a run through a city with no streets.
func writeShortfall(w io.Writer, st *store, s *summary.Summary) {
	if len(s.Short) == 0 {
		return
	}
	var parts []string
	for _, sh := range s.Short {
		parts = append(parts, fmt.Sprintf("%s (%d of %d tiles at zoom %d)", sh.Level, sh.Held, sh.Wanted, sh.Zoom))
	}
	fmt.Fprintf(w, "course: %s holds too little of the map along this course to name %s.\n", st.root, strings.Join(parts, ", "))
	fmt.Fprintf(w, "        Fill it with \"osmbase fetch --store %s\" over the course's area.\n", st.root)
}

// localSpan is how wide a course may be, in metres corner to corner, for its
// whole area to be worth fetching at street detail: a run, a ride, a day's
// walk. Wider is a drive or a flight, whose middle is named by country and
// sea outlines and needs no map, and whose ends -- where it started and
// finished, an airport -- are all that is fetched.
const localSpan = 100_000.0

// endReach is how far round each end of a wide course is fetched, in
// degrees: an airport's worth.
const endReach = 0.03

// summaryNeed is the map a summary at depth needs, and whether the store
// lacks it:
// along the whole of a local course, at the ends of a wide one, at the zoom
// the finest level asked for is read at. Levels the boundaries answer need
// none.
func summaryNeed(st *store, c *course.Course, depth locate.Level, auto bool) (need, bool) {
	finest := depth
	if auto {
		finest = summary.Depths[len(summary.Depths)-1]
	}
	z, ok := finest.Zoom()
	if !ok || len(c.Points) == 0 || (st.boundaries != nil && st.boundaries.Covers(finest)) {
		return need{}, false
	}
	b := slice.Bounds{West: 180, South: 90, East: -180, North: -90}
	for _, p := range c.Points {
		b.West, b.East = min(b.West, p.Lon), max(b.East, p.Lon)
		b.South, b.North = min(b.South, p.Lat), max(b.North, p.Lat)
	}
	n := need{root: st.root, archive: st.manifest.Source, zoom: z}
	if course.Metres(b.South, b.West, b.North, b.East) <= localSpan {
		const pad = 0.003
		n.areas = []slice.Bounds{{West: b.West - pad, South: b.South - pad, East: b.East + pad, North: b.North + pad}}
		n.why = "along this course, which a summary to " + finest.String() + " depth needs"
	} else {
		for _, p := range []course.Point{c.Points[0], c.Points[len(c.Points)-1]} {
			n.areas = append(n.areas, slice.Bounds{West: p.Lon - endReach, South: p.Lat - endReach, East: p.Lon + endReach, North: p.Lat + endReach})
		}
		n.why = "round where this course started and finished, which a summary needs to name them"
	}
	if st.tiles == nil {
		n.why = "a summary to " + finest.String() + " depth needs one"
		return n, true
	}
	n.zoom = fetch.DrawnZoom(st.tiles, z)
	for _, a := range n.areas {
		held, wanted, err := st.tiles.HeldAt(a, n.zoom)
		if err != nil {
			return n, false
		}
		n.held, n.wanted = n.held+held, n.wanted+wanted
	}
	// The summary's own threshold for a depth it can choose: see
	// summary.DefaultHeld.
	if float64(n.held) >= summary.DefaultHeld*float64(n.wanted) {
		return n, false
	}
	return n, true
}

func writeOneLiner(w io.Writer, s *summary.Summary, credits []string) {
	line := s.OneLiner()
	if line == "" {
		line = "(no named place along this course in the store)"
	}
	fmt.Fprintln(w, line)
	writeCredits(w, credits)
}

// writeCredits writes the credits the one line owes, indented under it.
func writeCredits(w io.Writer, credits []string) {
	for _, c := range credits {
		fmt.Fprintf(w, "  %s\n", c)
	}
}

// summaryTable is the change log for a terminal or CSV: one column per level
// that named anything, so a flight is not a table of empty street columns.
func summaryTable(s *summary.Summary, u units.Set) *table.Table {
	var levels []locate.Level
	for _, l := range locate.Levels {
		for _, r := range s.Rows {
			if _, ok := placeAt(r, l); ok {
				levels = append(levels, l)
				break
			}
		}
	}
	var cols []table.Column
	if s.Timed {
		cols = append(cols, table.Column{Header: "elapsed", Align: table.Right})
	}
	if s.Measured {
		cols = append(cols, table.Column{Header: u.Distance.Name, Align: table.Right, Format: "%.2f"})
	}
	for _, l := range levels {
		cols = append(cols, table.Column{Header: l.String()})
	}
	t := table.New(cols...)
	for _, r := range s.Rows {
		var cells []any
		if s.Timed {
			cells = append(cells, clock(r.Elapsed))
		}
		if s.Measured {
			cells = append(cells, u.Distance.FromSI(r.Distance))
		}
		for _, l := range levels {
			name := ""
			if m, ok := placeAt(r, l); ok {
				name = m.Name
				if m.Source == locate.Near {
					name = "~" + name
				}
			}
			cells = append(cells, name)
		}
		t.MustAppend(cells...)
	}
	return t
}

func placeAt(r summary.Row, l locate.Level) (locate.Match, bool) {
	for _, m := range r.Places {
		if m.Level == l {
			return m, true
		}
	}
	return locate.Match{}, false
}

func writeFooter(w io.Writer, c *course.Course, s *summary.Summary, credits []string, u units.Set) {
	how := "chosen"
	if s.Auto {
		how = fmt.Sprintf("auto, the finest within %d rows", summaryOpts.maxRows)
	}
	fmt.Fprintf(w, "\ndepth %s (%s); ~ is the nearest named, not a boundary or area holding the course\n", s.Depth, how)
	writeStarted(w, c)
	finish := []string{}
	if s.Finish.HasElapsed {
		finish = append(finish, clock(s.Finish.Elapsed))
	}
	if s.Finish.HasDistance {
		finish = append(finish, distance(s.Finish.Distance, u))
	}
	if len(finish) > 0 {
		fmt.Fprintf(w, "finish %s\n", strings.Join(finish, ", "))
	}
	if !s.Timed {
		fmt.Fprintf(w, "no times: this course is a plan, not a recording\n")
	}
	if c.Dropped > 0 {
		fmt.Fprintf(w, "%d rogue fixes left out\n", c.Dropped)
	}
	for _, cr := range credits {
		fmt.Fprintf(w, "%s\n", cr)
	}
}

// writeStarted writes the date and time the activity started: by the clocks
// where it was, with how far they are from UTC, or in UTC where the file does
// not say; and nothing for a plan.
func writeStarted(w io.Writer, c *course.Course) {
	const layout = "2006-01-02 15:04:05"
	if at := startedAtLocal(c); at != nil {
		fmt.Fprintf(w, "started %s (%s)\n", at.Format(layout), utcOffset(*at))
	} else if at := startedAt(c); at != nil {
		fmt.Fprintf(w, "started %s UTC\n", at.Format(layout))
	}
}

// utcOffset is how far a time's zone is from UTC as people write it: UTC+10,
// UTC-3:30, and UTC alone for none.
func utcOffset(at time.Time) string {
	_, seconds := at.Zone()
	if seconds == 0 {
		return "UTC"
	}
	sign, minutes := '+', seconds/60
	if minutes < 0 {
		sign, minutes = '-', -minutes
	}
	out := fmt.Sprintf("UTC%c%d", sign, minutes/60)
	if m := minutes % 60; m != 0 {
		out += fmt.Sprintf(":%02d", m)
	}
	return out
}

// startedAt is when the activity started, in UTC, or nil for a plan.
func startedAt(c *course.Course) *time.Time {
	if !c.Timed || c.Start.IsZero() {
		return nil
	}
	at := c.Start.UTC()
	return &at
}

// startedAtLocal is when the activity started by the clocks where it was, or
// nil for a plan and for a file that does not say what they were.
func startedAtLocal(c *course.Course) *time.Time {
	at := startedAt(c)
	if at == nil || c.Track == nil {
		return nil
	}
	local, ok := c.Track.LocalTime(*at)
	if !ok {
		return nil
	}
	return &local
}

// clock is an elapsed time as a stopwatch shows it, truncated.
func clock(d time.Duration) string {
	d = d.Truncate(time.Second)
	return fmt.Sprintf("%d:%02d:%02d", int(d.Hours()), int(d.Minutes())%60, int(d.Seconds())%60)
}

type jsonRow struct {
	ElapsedS  *float64       `json:"elapsed_s,omitempty" yaml:"elapsed_s,omitempty"`
	DistanceM *float64       `json:"distance_m,omitempty" yaml:"distance_m,omitempty"`
	LengthM   *float64       `json:"length_m,omitempty" yaml:"length_m,omitempty"`
	Latitude  float64        `json:"latitude" yaml:"latitude"`
	Longitude float64        `json:"longitude" yaml:"longitude"`
	Places    []locate.Match `json:"places" yaml:"places"`
}

type jsonDoc struct {
	Sources      []string      `json:"sources" yaml:"sources"`
	Sport        string        `json:"sport,omitempty" yaml:"sport,omitempty"`
	StartedAt    *time.Time    `json:"started_at,omitempty" yaml:"started_at,omitempty"`
	StartedLocal *time.Time    `json:"started_at_local,omitempty" yaml:"started_at_local,omitempty"`
	Depth        locate.Level  `json:"depth" yaml:"depth"`
	Auto         bool          `json:"depth_auto" yaml:"depth_auto"`
	Prefix       string        `json:"prefix,omitempty" yaml:"prefix,omitempty"`
	Departure    *locate.Match `json:"departure,omitempty" yaml:"departure,omitempty"`
	Arrival      *locate.Match `json:"arrival,omitempty" yaml:"arrival,omitempty"`
	OneLiner     string        `json:"one_liner" yaml:"one_liner"`
	Rows         []jsonRow     `json:"rows" yaml:"rows"`
	Finish       *jsonRow      `json:"finish,omitempty" yaml:"finish,omitempty"`
	Flights      []jsonLeg     `json:"flights,omitempty" yaml:"flights,omitempty"`
	Title        string        `json:"title,omitempty" yaml:"title,omitempty"`
	Description  string        `json:"description,omitempty" yaml:"description,omitempty"`
	Strava       *jsonStrava   `json:"strava,omitempty" yaml:"strava,omitempty"`
	Weather      *jsonWeather  `json:"weather,omitempty" yaml:"weather,omitempty"`
	Pauses       *jsonPauses   `json:"pauses,omitempty" yaml:"pauses,omitempty"`
	Dropped      int           `json:"rogue_fixes_left_out" yaml:"rogue_fixes_left_out"`
	Credits      []string      `json:"credits" yaml:"credits"`
}

// jsonSummary is the summary for JSON and YAML. A time or a distance the
// course did not record is left out of each row, never written as zero.
func jsonSummary(c *course.Course, s *summary.Summary, legs []legPlace, credits []string) jsonDoc {
	conv := func(m summary.Mark, lat, lon float64, places []locate.Match) jsonRow {
		r := jsonRow{Latitude: lat, Longitude: lon, Places: places}
		if m.HasElapsed {
			v := m.Elapsed.Seconds()
			r.ElapsedS = &v
		}
		if m.HasDistance {
			v := m.Distance
			r.DistanceM = &v
		}
		return r
	}
	d := jsonDoc{Sources: c.Sources, Sport: c.Sport, StartedAt: startedAt(c), StartedLocal: startedAtLocal(c), Depth: s.Depth, Auto: s.Auto, OneLiner: s.OneLiner(),
		Prefix: s.Prefix, Departure: s.Departure, Arrival: s.Arrival,
		Dropped: c.Dropped, Credits: credits, Rows: []jsonRow{}}
	for _, r := range s.Rows {
		row := conv(r.Mark, r.Lat, r.Lon, r.Places)
		length := math.Round(r.Length)
		row.LengthM = &length
		d.Rows = append(d.Rows, row)
	}
	last := c.Points[len(c.Points)-1]
	if f := conv(s.Finish, last.Lat, last.Lon, nil); f.ElapsedS != nil || f.DistanceM != nil {
		f.Places = nil
		d.Finish = &f
	}
	if len(legs) > 0 {
		d.Flights = jsonFlights(c, legs)
	}
	d.Title, d.Description, d.Strava = c.Title, c.Description, jsonStravaOf(c)
	if d.Credits == nil {
		d.Credits = []string{}
	}
	return d
}
