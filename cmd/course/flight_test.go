package main

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/wisborg/fitactivity"
	"github.com/wisborg/fitactivity/units"
	"github.com/wisborg/osmbase/locate"

	"github.com/wisborg/course"
	"github.com/wisborg/course/flight"
	"github.com/wisborg/course/summary"
)

func TestWriteFlights(t *testing.T) {
	u, err := units.Of(units.Imperial)
	if err != nil {
		t.Fatal(err)
	}
	if err := u.Use(units.Distance, "nm"); err != nil {
		t.Fatal(err)
	}
	if err := u.Use(units.Speed, "kn"); err != nil {
		t.Fatal(err)
	}
	f := fitactivity.Flight{Number: "XX1", Callsign: "XXX1", From: "AAA", To: "BBB", Aircraft: "Test 100", AircraftType: "T100", Registration: "ZZ-ZZZ"}
	c := &course.Course{Start: time.Date(2026, 10, 23, 7, 0, 0, 0, time.UTC), Flights: []fitactivity.Flight{f}}
	min := func(m int) time.Duration { return time.Duration(m) * time.Minute }
	l := legPlace{
		Leg: flight.Leg{
			Flight: &c.Flights[0],
			Out:    flight.Event{Elapsed: min(10)}, In: flight.Event{Elapsed: min(100)}, InLast: true,
			Off: flight.Event{Elapsed: min(20)}, On: flight.Event{Elapsed: min(90), Lat: -33.94, Lon: 151.18}, HasOff: true, HasOn: true,
			Holds: []flight.Hold{{Start: flight.Event{Elapsed: min(70)}, End: flight.Event{Elapsed: min(78)},
				Laps:      []flight.Lap{{Start: flight.Event{Elapsed: min(70)}, End: flight.Event{Elapsed: min(78)}}},
				HasLevels: true, From: 7003, To: 6393, Lat: -32.69, Lon: 150.956}},
			// One approach given up at the airport it landed at, and one
			// far from it.
			GoArounds: []flight.GoAround{
				{At: flight.Event{Elapsed: min(60), Lat: -32.69, Lon: 150.956}, Lowest: 1480 * 0.3048},
				{At: flight.Event{Elapsed: min(85), Lat: -33.95, Lon: 151.19}, Lowest: 25 * 0.3048, Touched: true, Runway: &flight.Use{Designator: "16R"}},
			},
			TakeOff: &flight.Use{Designator: "34R"},
			Cruise:  []flight.Level{{Altitude: 34000 * 0.3048}}, HasHighest: true, Highest: 38000 * 0.3048,
			HasTopSpeed: true, TopSpeed: 232,
			Flown: 1852 * 400, Direct: 1852 * 380,
		},
		From: &locate.Match{Name: "Invented Airport"},
	}
	var b strings.Builder
	writeFlights(&b, c, []legPlace{l}, u)
	want := `
XX1 (XXX1) · Test 100 (T100) · ZZ-ZZZ
  from      AAA Invented Airport, runway 34R
  to        BBB
  times     out 07:10:00, off 07:20:00, on 08:30:00, in 08:40:00 UTC (still moving at the last report)
            block at least 1:30:00, air 1:10:00
  cruise    FL340 (highest FL380)
  holding   1 lap left, 08:10:00–08:18:00 UTC (8 min), FL230 to FL210, 76 nm N of BBB
  go-around 08:00:00 UTC from 1480 ft, 76 nm N of BBB, landed 30 min later
  go-around 08:25:00 UTC after touching down on 16R, landed 5 min later
  speed     top 451 kn over the ground
  distance  400.00 nm flown, 380.00 nm direct
`
	if b.String() != want {
		t.Errorf("got\n%s\nwant\n%s", b.String(), want)
	}
}

func TestLevel_AFlightLevelOnlyForATrackerAboveEveryTransition(t *testing.T) {
	u, _ := units.Of(units.Imperial)
	for _, c := range []struct {
		m       float64
		tracker bool
		want    string
	}{
		{35000 * 0.3048, true, "FL350"},
		{35000 * 0.3048, false, "35000 ft"},
		{9000 * 0.3048, true, "9000 ft"},
	} {
		if got := level(c.m, c.tracker, u); got != c.want {
			t.Errorf("level(%v, %v) = %q, want %q", c.m, c.tracker, got, c.want)
		}
	}
}

func TestLegTitle_WhatTheFileSays(t *testing.T) {
	for _, c := range []struct {
		f    *fitactivity.Flight
		want string
	}{
		{nil, "flight"},
		{&fitactivity.Flight{}, "flight"},
		{&fitactivity.Flight{Callsign: "THA951"}, "THA951"},
		{&fitactivity.Flight{Number: "TG951", Callsign: "TG951"}, "TG951"},
		{&fitactivity.Flight{Number: "TG951", AircraftType: "B77W"}, "TG951 · B77W"},
	} {
		if got := legTitle(legPlace{Leg: flight.Leg{Flight: c.f}}); got != c.want {
			t.Errorf("legTitle(%+v) = %q, want %q", c.f, got, c.want)
		}
	}
}

// The chain's ends take the flight's airports only where the course was
// already flying or still was, and only at a depth that names no airports
// of its own.
func TestFlightEnds(t *testing.T) {
	from, to, own := &locate.Match{Name: "Departed"}, &locate.Match{Name: "Arrived"}, &locate.Match{Name: "Own"}
	legs := []legPlace{{Leg: flight.Leg{OutFirst: true, InLast: true}, From: from, To: to}}
	for _, c := range []struct {
		name     string
		s        summary.Summary
		legs     []legPlace
		dep, arr *locate.Match
	}{
		{"in the air at both ends", summary.Summary{Depth: locate.Locality}, legs, from, to},
		{"its own airports kept", summary.Summary{Depth: locate.Locality, Departure: own}, legs, own, to},
		{"from the stand to the stand", summary.Summary{Depth: locate.Locality}, []legPlace{{From: from, To: to}}, nil, nil},
		{"area depth names them as rows", summary.Summary{Depth: locate.Area}, legs, nil, nil},
		{"no flight", summary.Summary{Depth: locate.Locality}, nil, nil, nil},
	} {
		s := c.s
		flightEnds(&s, c.legs)
		if s.Departure != c.dep || s.Arrival != c.arr {
			t.Errorf("%s: departure %v, arrival %v; want %v, %v", c.name, s.Departure, s.Arrival, c.dep, c.arr)
		}
	}
}

// The JSON says what found each airport, and says nothing where none was.
func TestJSONFlights_SayWhatFoundTheAirports(t *testing.T) {
	c := &course.Course{Start: time.Date(2026, 11, 19, 22, 28, 39, 0, time.UTC)}
	got := jsonFlights(c, []legPlace{
		{From: &locate.Match{Name: "Ryan's Creek Aerodrome"}, FromBy: "runway", To: &locate.Match{Name: "Invercargill Airport"}, ToBy: "in"},
		{},
	})
	if got[0].FromBy != "runway" || got[0].ToBy != "in" {
		t.Errorf("from by %q, to by %q; want runway, in", got[0].FromBy, got[0].ToBy)
	}
	b, err := json.Marshal(got[1])
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), "_by") {
		t.Errorf("a leg with no airports says what found them: %s", b)
	}
}
