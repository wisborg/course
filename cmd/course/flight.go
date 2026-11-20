package main

import (
	"context"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/wisborg/fitactivity/units"
	"github.com/wisborg/osmbase/locate"
	"github.com/wisborg/output"

	"github.com/wisborg/course"
	"github.com/wisborg/course/flight"
)

// legPlace is a leg with the airports it left and reached, where the store
// names them, and what each was found by: FromBy "out" or ToBy "in" when the
// aerodrome holds that event's fix, "runway" when it holds the middle of the
// runway used instead. A Match's source and distance are those of the point
// looked up, so they say nothing of the fix when it was the runway.
type legPlace struct {
	flight.Leg
	From, To     *locate.Match
	FromBy, ToBy string
}

// flightLegs are the flights in c, with their runways and airports from the
// store where it holds them. An airport is the aerodrome the leg stood in at
// that end, or else the one holding the runway it used: a tracker that found
// the aircraft only once it was in the air, or lost it before it stopped,
// saw it nowhere inside the airport.
func flightLegs(ctx context.Context, c *course.Course, st *store, lang string) ([]legPlace, error) {
	src := st.tileSource()
	var find flight.Finder
	if src != nil {
		find = func(lat, lon float64) ([]flight.Runway, error) { return flight.Runways(src, lat, lon) }
	}
	legs, err := flight.Legs(c, find)
	if err != nil || len(legs) == 0 {
		return nil, err
	}
	out := make([]legPlace, len(legs))
	// Four places a leg: where it left and reached, and the middles of the
	// runways it took off from and landed on -- the ends again where the
	// map had no runway.
	var ends []locate.Coord
	runway := func(u *flight.Use, e flight.Event) locate.Coord {
		if u == nil {
			return locate.Coord{Lat: e.Lat, Lon: e.Lon}
		}
		lat, lon := u.Middle()
		return locate.Coord{Lat: lat, Lon: lon}
	}
	for i, l := range legs {
		out[i].Leg = l
		ends = append(ends, locate.Coord{Lat: l.Out.Lat, Lon: l.Out.Lon}, locate.Coord{Lat: l.In.Lat, Lon: l.In.Lon},
			runway(l.TakeOff, l.Out), runway(l.Landing, l.In))
	}
	if src == nil {
		return out, nil
	}
	places, err := locate.AtEach(ctx, src, ends, locate.Options{Language: lang, Levels: []locate.Level{locate.Area}})
	if err != nil {
		return nil, err
	}
	// An event with no runway is looked up twice, at its own fix, so its
	// second answer is never the runway's.
	at := func(event string, fix, rw locate.Place) (*locate.Match, string) {
		for _, c := range []struct {
			p  locate.Place
			by string
		}{{fix, event}, {rw, "runway"}} {
			if m, ok := c.p.Match(locate.Area); ok && m.Kind == "aerodrome" {
				return &m, c.by
			}
		}
		return nil, ""
	}
	for i := range out {
		p := places[4*i : 4*i+4]
		out[i].From, out[i].FromBy = at("out", p[0], p[2])
		out[i].To, out[i].ToBy = at("in", p[1], p[3])
	}
	return out, nil
}

// flightUnits is the units a flight is written in: nautical miles, feet and
// knots, as fitdash writes one, unless --units or --unit say otherwise.
func flightUnits(cmd *cobra.Command, f output.Format) (units.Set, error) {
	if f != output.Text || cmd.Flags().Changed("units") || len(unitOpts.each) > 0 {
		return unitsShown(cmd, f)
	}
	u, err := units.Of(units.Imperial)
	if err != nil {
		return u, err
	}
	for q, name := range map[units.Quantity]string{units.Distance: "nm", units.Speed: "kn"} {
		if err := u.Use(q, name); err != nil {
			return u, err
		}
	}
	return u, nil
}

// reportGap is how long without a report before off or on is worth saying:
// longer than a tracker's usual interval near the ground.
const reportGap = 30 * time.Second

// highestMargin is how far above the highest cruise level, in metres, the
// highest altitude must be to be worth saying: a thousand feet, a level's
// spacing, and not a tracker's overshoot of the level it was cleared to.
const highestMargin = 1000 * 0.3048

// transitionCeiling is the highest transition altitude anywhere, in metres:
// above it a pressure altitude is a flight level everywhere.
const transitionCeiling = 18_000 * 0.3048

// writeFlights writes each leg as a block: what flew, between where, when,
// how high, how fast and how far. A flight tracker's altitudes are pressure
// altitudes, so its cruise is written as flight levels.
func writeFlights(w io.Writer, c *course.Course, legs []legPlace, u units.Set) {
	tracker := len(c.Flights) > 0
	for _, l := range legs {
		fmt.Fprintln(w)
		fmt.Fprintln(w, legTitle(l))
		row := func(label, format string, a ...any) {
			fmt.Fprintf(w, "  %-9s %s\n", label, fmt.Sprintf(format, a...))
		}
		var code [2]string
		if l.Flight != nil {
			code = [2]string{l.Flight.From, l.Flight.To}
		}
		row("from", "%s", airportLine(code[0], l.From, l.TakeOff))
		row("to", "%s", airportLine(code[1], l.To, l.Landing))

		times := []string{"out " + utc(c, l.Out.Elapsed)}
		if l.HasOff {
			times = append(times, "off "+utc(c, l.Off.Elapsed))
		}
		if l.HasOn {
			times = append(times, "on "+utc(c, l.On.Elapsed))
		}
		times = append(times, "in "+utc(c, l.In.Elapsed))
		line := strings.Join(times, ", ") + " UTC"
		var notes []string
		// A time is the first report of its event, so a tracker that lost
		// the aircraft just before it -- over the threshold, as often as
		// not -- puts it late by as long as it was lost. A parked aircraft
		// is reported seldom, so before out and in a gap is only worth
		// saying when the aircraft was well under way by the end of it.
		for _, e := range []struct {
			name   string
			ev     flight.Event
			ok     bool
			ground bool
		}{{"out", l.Out, !l.OutFirst, true}, {"off", l.Off, l.HasOff, false}, {"on", l.On, l.HasOn, false}, {"in", l.In, !l.InLast, true}} {
			if !e.ok || e.ev.Index == 0 {
				continue
			}
			p, q := c.Points[e.ev.Index-1], c.Points[e.ev.Index]
			if e.ground && course.Metres(p.Lat, p.Lon, q.Lat, q.Lon) <= flight.StandReach {
				continue
			}
			if gap := q.Elapsed - p.Elapsed; gap > reportGap {
				notes = append(notes, fmt.Sprintf("no reports for %s before %s", while(gap), e.name))
			}
		}
		if l.OutFirst {
			notes = append(notes, "already moving at the first report")
		}
		if l.InLast {
			notes = append(notes, "still moving at the last report")
		}
		if len(notes) > 0 {
			line += " (" + strings.Join(notes, "; ") + ")"
		}
		row("times", "%s", line)
		block := "block " + clock(l.Block())
		if l.OutFirst || l.InLast {
			block = "block at least " + clock(l.Block())
		}
		if air, ok := l.Air(); ok {
			block += ", air " + clock(air)
		}
		row("", "%s", block)

		var levels []string
		top := 0.0
		for _, lv := range l.Cruise {
			levels = append(levels, level(lv.Altitude, tracker, u))
			top = max(top, lv.Altitude)
		}
		switch {
		case len(levels) > 0:
			line := strings.Join(levels, ", ")
			// A level reached but not held -- a climb too high, given back
			// -- is not cruise, but it is the flight's highest.
			if l.HasHighest && l.Highest >= top+highestMargin {
				line += " (highest " + level(math.Round(l.Highest/flight.LevelStep)*flight.LevelStep, tracker, u) + ")"
			}
			row("cruise", "%s", line)
		case l.HasHighest:
			row("highest", "%s", level(l.Highest, tracker, u))
		}
		label := "holding"
		for _, h := range l.Holds {
			row(label, "%s", holdLine(c, l, h, code[1], tracker, u))
			label = ""
		}
		for _, g := range l.GoArounds {
			row("go-around", "%s", goAroundLine(c, l, g, code[1], tracker, u))
		}
		if l.HasTopSpeed {
			row("speed", "top %s over the ground", units.FormatSpeed(l.TopSpeed, u.Speed))
		}
		row("distance", "%s flown, %s direct", distance(l.Flown, u), distance(l.Direct, u))
	}
}

// holdLine is one hold: "1 lap left, 06:37:15–06:45:24 UTC (8 min), FL230
// to FL210, 75 nm NNW of SYD", and with several laps how long each took,
// "2 laps right (6 and 3 min)". Where it was is said from where the leg
// landed, as a hold is placed by the approach it waits for.
func holdLine(c *course.Course, l legPlace, h flight.Hold, code string, tracker bool, u units.Set) string {
	turn := "left"
	if h.Right {
		turn = "right"
	}
	laps := "1 lap " + turn
	if n := len(h.Laps); n > 1 {
		each := make([]string, n)
		for i, lap := range h.Laps {
			each[i] = strconv.Itoa(int(lap.Duration().Round(time.Minute).Minutes()))
		}
		laps = fmt.Sprintf("%d laps %s (%s and %s min)", n, turn, strings.Join(each[:n-1], ", "), each[n-1])
	}
	parts := []string{
		laps,
		fmt.Sprintf("%s–%s UTC (%s)", utc(c, h.Start.Elapsed), utc(c, h.End.Elapsed), minutes(h.Duration())),
	}
	if h.HasLevels {
		from := level(math.Round(h.From/flight.LevelStep)*flight.LevelStep, tracker, u)
		to := level(math.Round(h.To/flight.LevelStep)*flight.LevelStep, tracker, u)
		if from == to {
			parts = append(parts, "at "+from)
		} else {
			parts = append(parts, from+" to "+to)
		}
	}
	parts = append(parts, fromLanding(l, code, h.Lat, h.Lon, u))
	return strings.Join(parts, ", ")
}

// fromLanding is where a position was from where the leg landed: "75 nm
// NNW of SYD".
func fromLanding(l legPlace, code string, lat, lon float64, u units.Set) string {
	end := l.In
	if l.HasOn {
		end = l.On
	}
	where := "of where it landed"
	switch {
	case code != "":
		where = "of " + code
	case l.To != nil:
		where = "of " + l.To.Name
	}
	d := course.Metres(end.Lat, end.Lon, lat, lon)
	return fmt.Sprintf("%.0f %s %s %s", u.Distance.FromSI(d), u.Distance.Name, compassPoint(end.Lat, end.Lon, lat, lon), where)
}

// farReach is how far, in metres, from where a leg landed a go-around must
// be to say where it was: further than one airport's approaches, so an
// approach given up somewhere else -- before a diversion -- is placed.
const farReach = 20_000.0

// goAroundLine is one approach given up: "18:53:23 UTC from 650 ft on 30L,
// landed 15 min later", or "21:02:36 UTC after touching down on 24R, ..."
// when it was given up on the runway, with where it was when that was not
// where the leg landed. The lowest it came is a height off the ground, not
// a level, and is said as reported.
func goAroundLine(c *course.Course, l legPlace, g flight.GoAround, code string, tracker bool, u units.Set) string {
	line := utc(c, g.At.Elapsed) + " UTC from " + level(g.Lowest, tracker, u)
	if g.Touched {
		line = utc(c, g.At.Elapsed) + " UTC after touching down"
	}
	if g.Runway != nil {
		line += " on " + g.Runway.Designator
	}
	parts := []string{line}
	if end := l.On; course.Metres(end.Lat, end.Lon, g.At.Lat, g.At.Lon) > farReach {
		parts = append(parts, fromLanding(l, code, g.At.Lat, g.At.Lon, u))
	}
	parts = append(parts, "landed "+minutes(l.On.Elapsed-g.At.Elapsed)+" later")
	return strings.Join(parts, ", ")
}

// while is a stretch of time without reports: "86 s", or "10 min" once
// seconds stop meaning much.
func while(d time.Duration) string {
	if d < 2*time.Minute {
		return fmt.Sprintf("%.0f s", d.Seconds())
	}
	return minutes(d)
}

// minutes is a duration to the nearest minute: "8 min".
func minutes(d time.Duration) string {
	return fmt.Sprintf("%d min", int(d.Round(time.Minute).Minutes()))
}

// compassPoint is the direction from one position to another as one of the
// sixteen points of the compass.
func compassPoint(lat1, lon1, lat2, lon2 float64) string {
	points := []string{"N", "NNE", "NE", "ENE", "E", "ESE", "SE", "SSE", "S", "SSW", "SW", "WSW", "W", "WNW", "NW", "NNW"}
	rad := math.Pi / 180
	x := (lon2 - lon1) * math.Cos((lat1+lat2)/2*rad)
	y := lat2 - lat1
	b := math.Mod(math.Atan2(x, y)/rad+360, 360)
	return points[int(math.Round(b/22.5))%16]
}

// legTitle is what flew: "QF483 (QFA483) · Boeing 737-838 (B738) · VH-VXL",
// or "flight" where the file does not say.
func legTitle(l legPlace) string {
	f := l.Flight
	if f == nil {
		return "flight"
	}
	var parts []string
	add := func(s string) {
		if s != "" {
			parts = append(parts, s)
		}
	}
	name := f.Number
	if f.Callsign != "" && f.Callsign != f.Number {
		if name == "" {
			name = f.Callsign
		} else {
			name += " (" + f.Callsign + ")"
		}
	}
	add(name)
	aircraft := f.Aircraft
	if f.AircraftType != "" {
		if aircraft == "" {
			aircraft = f.AircraftType
		} else {
			aircraft += " (" + f.AircraftType + ")"
		}
	}
	add(aircraft)
	add(f.Registration)
	if len(parts) == 0 {
		return "flight"
	}
	return strings.Join(parts, " · ")
}

// airportLine is one end of a leg: "SYD Sydney (Kingsford Smith) Airport,
// runway 34L", with whatever of it is known.
func airportLine(code string, m *locate.Match, rw *flight.Use) string {
	var parts []string
	if code != "" {
		parts = append(parts, code)
	}
	if m != nil {
		parts = append(parts, m.Name)
	}
	s := strings.Join(parts, " ")
	if s == "" {
		s = "(not named in the store)"
	}
	if rw != nil {
		s += ", runway " + rw.Designator
	}
	return s
}

// level is an altitude as a pilot says it: a flight level for a tracker's
// pressure altitude above every transition altitude, and otherwise in the
// elevation unit.
func level(m float64, tracker bool, u units.Set) string {
	if tracker && m >= transitionCeiling {
		return fmt.Sprintf("FL%03.0f", m/0.3048/100)
	}
	return short(m, u)
}

// utc is a moment of the course as a time of day in UTC.
func utc(c *course.Course, elapsed time.Duration) string {
	return c.Start.Add(elapsed).UTC().Format("15:04:05")
}

type jsonEvent struct {
	Time      time.Time `json:"time" yaml:"time"`
	ElapsedS  float64   `json:"elapsed_s" yaml:"elapsed_s"`
	Latitude  float64   `json:"latitude" yaml:"latitude"`
	Longitude float64   `json:"longitude" yaml:"longitude"`
}

type jsonLap struct {
	Start jsonEvent `json:"start" yaml:"start"`
	End   jsonEvent `json:"end" yaml:"end"`
}

type jsonHold struct {
	Start     jsonEvent `json:"start" yaml:"start"`
	End       jsonEvent `json:"end" yaml:"end"`
	Laps      []jsonLap `json:"laps" yaml:"laps"`
	Turn      string    `json:"turn" yaml:"turn"`
	FromM     *float64  `json:"from_m,omitempty" yaml:"from_m,omitempty"`
	ToM       *float64  `json:"to_m,omitempty" yaml:"to_m,omitempty"`
	Latitude  float64   `json:"latitude" yaml:"latitude"`
	Longitude float64   `json:"longitude" yaml:"longitude"`
}

type jsonGoAround struct {
	At      jsonEvent `json:"at" yaml:"at"`
	LowestM float64   `json:"lowest_m" yaml:"lowest_m"`
	Touched bool      `json:"touched_down" yaml:"touched_down"`
	Runway  string    `json:"runway,omitempty" yaml:"runway,omitempty"`
}

type jsonLevel struct {
	AltitudeM float64 `json:"altitude_m" yaml:"altitude_m"`
	HeldS     float64 `json:"held_s" yaml:"held_s"`
}

type jsonLeg struct {
	Number        string         `json:"number,omitempty" yaml:"number,omitempty"`
	Callsign      string         `json:"callsign,omitempty" yaml:"callsign,omitempty"`
	FromCode      string         `json:"from_code,omitempty" yaml:"from_code,omitempty"`
	ToCode        string         `json:"to_code,omitempty" yaml:"to_code,omitempty"`
	Aircraft      string         `json:"aircraft,omitempty" yaml:"aircraft,omitempty"`
	AircraftType  string         `json:"aircraft_type,omitempty" yaml:"aircraft_type,omitempty"`
	Registration  string         `json:"registration,omitempty" yaml:"registration,omitempty"`
	From          *locate.Match  `json:"from,omitempty" yaml:"from,omitempty"`
	FromBy        string         `json:"from_by,omitempty" yaml:"from_by,omitempty"`
	To            *locate.Match  `json:"to,omitempty" yaml:"to,omitempty"`
	ToBy          string         `json:"to_by,omitempty" yaml:"to_by,omitempty"`
	TakeOffRunway string         `json:"take_off_runway,omitempty" yaml:"take_off_runway,omitempty"`
	LandingRunway string         `json:"landing_runway,omitempty" yaml:"landing_runway,omitempty"`
	Out           jsonEvent      `json:"out" yaml:"out"`
	Off           *jsonEvent     `json:"off,omitempty" yaml:"off,omitempty"`
	On            *jsonEvent     `json:"on,omitempty" yaml:"on,omitempty"`
	In            jsonEvent      `json:"in" yaml:"in"`
	OutIsFirstFix bool           `json:"out_is_first_fix" yaml:"out_is_first_fix"`
	InIsLastFix   bool           `json:"in_is_last_fix" yaml:"in_is_last_fix"`
	Cruise        []jsonLevel    `json:"cruise" yaml:"cruise"`
	HighestM      *float64       `json:"highest_m,omitempty" yaml:"highest_m,omitempty"`
	TopSpeedMS    *float64       `json:"top_speed_m_s,omitempty" yaml:"top_speed_m_s,omitempty"`
	FlownM        float64        `json:"flown_m" yaml:"flown_m"`
	DirectM       float64        `json:"direct_m" yaml:"direct_m"`
	Holds         []jsonHold     `json:"holds" yaml:"holds"`
	GoArounds     []jsonGoAround `json:"go_arounds" yaml:"go_arounds"`
}

// jsonFlights is the legs for JSON and YAML, in metres and seconds; a time
// the course could not tell is left out, never written as zero.
func jsonFlights(c *course.Course, legs []legPlace) []jsonLeg {
	ev := func(e flight.Event) jsonEvent {
		return jsonEvent{Time: c.Start.Add(e.Elapsed).UTC(), ElapsedS: e.Elapsed.Seconds(), Latitude: e.Lat, Longitude: e.Lon}
	}
	out := []jsonLeg{}
	for _, l := range legs {
		j := jsonLeg{From: l.From, FromBy: l.FromBy, To: l.To, ToBy: l.ToBy, Out: ev(l.Out), In: ev(l.In),
			OutIsFirstFix: l.OutFirst, InIsLastFix: l.InLast,
			Cruise: []jsonLevel{}, FlownM: l.Flown, DirectM: l.Direct}
		if f := l.Flight; f != nil {
			j.Number, j.Callsign, j.FromCode, j.ToCode = f.Number, f.Callsign, f.From, f.To
			j.Aircraft, j.AircraftType, j.Registration = f.Aircraft, f.AircraftType, f.Registration
		}
		if l.TakeOff != nil {
			j.TakeOffRunway = l.TakeOff.Designator
		}
		if l.Landing != nil {
			j.LandingRunway = l.Landing.Designator
		}
		if l.HasOff {
			e := ev(l.Off)
			j.Off = &e
		}
		if l.HasOn {
			e := ev(l.On)
			j.On = &e
		}
		for _, lv := range l.Cruise {
			j.Cruise = append(j.Cruise, jsonLevel{AltitudeM: lv.Altitude, HeldS: lv.Held.Seconds()})
		}
		if l.HasHighest {
			v := l.Highest
			j.HighestM = &v
		}
		if l.HasTopSpeed {
			v := l.TopSpeed
			j.TopSpeedMS = &v
		}
		j.Holds = []jsonHold{}
		for _, h := range l.Holds {
			jh := jsonHold{Start: ev(h.Start), End: ev(h.End), Laps: []jsonLap{}, Turn: "left", Latitude: h.Lat, Longitude: h.Lon}
			for _, lap := range h.Laps {
				jh.Laps = append(jh.Laps, jsonLap{Start: ev(lap.Start), End: ev(lap.End)})
			}
			if h.Right {
				jh.Turn = "right"
			}
			if h.HasLevels {
				from, to := h.From, h.To
				jh.FromM, jh.ToM = &from, &to
			}
			j.Holds = append(j.Holds, jh)
		}
		j.GoArounds = []jsonGoAround{}
		for _, g := range l.GoArounds {
			jg := jsonGoAround{At: ev(g.At), LowestM: g.Lowest, Touched: g.Touched}
			if g.Runway != nil {
				jg.Runway = g.Runway.Designator
			}
			j.GoArounds = append(j.GoArounds, jg)
		}
		out = append(out, j)
	}
	return out
}
