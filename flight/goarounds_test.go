package flight

import (
	"testing"
	"time"
)

// approachFlight is a flight east along 10°N up to its first approach,
// given up at 150 m, as stretches with how long they take: the stand, a
// taxi, the roll, a climb to 3000 m, a cruise and the approach. Every
// place here is invented.
func approachFlight() ([]stretch, time.Duration) {
	ss := []stretch{
		{d: 30 * time.Minute, every: 30 * time.Second},
		{d: time.Minute, speed: 5, bearing: 180, every: 5 * time.Second},
		{d: 40 * time.Second, speed: 40, bearing: 90, every: 5 * time.Second},
		{d: 10 * time.Minute, speed: 120, bearing: 90, e0: 0, e1: 3000, every: 5 * time.Second},
		{d: 10 * time.Minute, speed: 200, bearing: 90, e0: 3000, e1: 3000, every: 30 * time.Second},
		{d: 8 * time.Minute, speed: 90, bearing: 90, e0: 3000, e1: 150, every: 5 * time.Second},
	}
	return ss, total(ss)
}

func total(ss []stretch) time.Duration {
	var t time.Duration
	for _, s := range ss {
		t += s.d
	}
	return t
}

// landing is a final approach from e down to the runway east, the roll, a
// taxi and the stand.
func landing(e float64) []stretch {
	return []stretch{
		{d: 4 * time.Minute, speed: 80, bearing: 90, e0: e, e1: 100, every: 5 * time.Second},
		{d: 30 * time.Second, speed: 50, bearing: 90, every: 5 * time.Second},
		{d: 2 * time.Minute, speed: 8, bearing: 0, every: 10 * time.Second},
		{d: 30 * time.Minute, every: 30 * time.Second},
	}
}

// A go-around and the circuit back to the runway: up to 1200 m straight
// ahead, a right turn onto the downwind leg and another onto final. The
// circuit turns all the way round, but it is the way back to land, not a
// hold.
func TestGoArounds_TheCircuitBackIsNotAHold(t *testing.T) {
	ss, lowest := approachFlight()
	ss = append(ss, stretch{d: 2 * time.Minute, speed: 90, bearing: 90, e0: 150, e1: 1200, every: 5 * time.Second})
	ss = append(ss, turn(90, 180, 90, 1200, time.Minute)...)
	ss = append(ss, stretch{d: 4 * time.Minute, speed: 90, bearing: 270, e0: 1200, e1: 1200, every: 5 * time.Second})
	ss = append(ss, turn(270, 180, 90, 1200, time.Minute)...)
	ss = append(ss, landing(1200)...)
	legs, err := Legs(fly(10, 20, ss...), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(legs) != 1 {
		t.Fatalf("got %d legs, want 1", len(legs))
	}
	l := legs[0]
	if len(l.GoArounds) != 1 {
		t.Fatalf("got %d go-arounds, want 1: %+v", len(l.GoArounds), l.GoArounds)
	}
	if g := l.GoArounds[0]; g.At.Elapsed != lowest || g.Lowest != 150 || g.Touched {
		t.Errorf("go-around at %v from %v m (touched %v), want %v from 150 m in the air", g.At.Elapsed, g.Lowest, g.Touched, lowest)
	}
	if len(l.Holds) != 0 {
		t.Errorf("holds %+v in the circuit after a go-around", l.Holds)
	}
}

// A go-around and then a hold: a right turn off the missed approach, a
// long leg south to the fix and two laps there, the same way round. The
// hold is the two laps, not the turn off the missed approach and the leg
// out to it.
func TestGoArounds_AHoldAfterOneBeginsAtTheHold(t *testing.T) {
	ss, _ := approachFlight()
	ss = append(ss, stretch{d: 2 * time.Minute, speed: 90, bearing: 90, e0: 150, e1: 1500, every: 5 * time.Second})
	ss = append(ss, turn(90, 90, 90, 1500, 30*time.Second)...)
	ss = append(ss, stretch{d: 5 * time.Minute, speed: 110, bearing: 180, e0: 1500, e1: 1500, every: 10 * time.Second})
	fix := total(ss)
	ss = append(ss, racetrack(2, 1500)...)
	ss = append(ss, turn(180, -90, 110, 1500, time.Minute)...)
	ss = append(ss, stretch{d: 5 * time.Minute, speed: 110, bearing: 90, e0: 1500, e1: 1500, every: 10 * time.Second})
	ss = append(ss, landing(1500)...)
	legs, err := Legs(fly(10, 20, ss...), nil)
	if err != nil {
		t.Fatal(err)
	}
	l := legs[0]
	if len(l.GoArounds) != 1 {
		t.Fatalf("got %d go-arounds, want 1", len(l.GoArounds))
	}
	if len(l.Holds) != 1 {
		t.Fatalf("got %d holds, want 1: %+v", len(l.Holds), l.Holds)
	}
	h := l.Holds[0]
	if len(h.Laps) != 2 || !h.Right {
		t.Errorf("hold of %d laps, right %v; want 2 right", len(h.Laps), h.Right)
	}
	if d := h.Start.Elapsed - fix; d < 0 || d > 15*time.Second {
		t.Errorf("hold starts at %v, want just after %v at the fix", h.Start.Elapsed, fix)
	}
}

// A landing given up after the wheels were on the runway: down to the
// ground, a few seconds' roll, and away again at speed.
func TestGoArounds_AfterTouchingDown(t *testing.T) {
	ss, _ := approachFlight()
	ss[len(ss)-1].e1 = 5
	ss = append(ss, stretch{d: 10 * time.Second, speed: 65, bearing: 90, e0: 5, e1: 5, every: 2 * time.Second})
	ss = append(ss, stretch{d: 2 * time.Minute, speed: 80, bearing: 90, e0: 5, e1: 1200, every: 5 * time.Second})
	ss = append(ss, turn(90, 180, 90, 1200, time.Minute)...)
	ss = append(ss, stretch{d: 4 * time.Minute, speed: 90, bearing: 270, e0: 1200, e1: 1200, every: 5 * time.Second})
	ss = append(ss, turn(270, 180, 90, 1200, time.Minute)...)
	ss = append(ss, landing(1200)...)
	legs, _ := Legs(fly(10, 20, ss...), nil)
	if len(legs) != 1 {
		t.Fatalf("got %d legs, want 1: a touch-and-go is not a landing", len(legs))
	}
	if gs := legs[0].GoArounds; len(gs) != 1 || !gs[0].Touched {
		t.Errorf("go-arounds %+v, want one after touching down", gs)
	}
}

// Neither a landing nor a step on the way down is a go-around: a descent
// to 3000 m and a climb back to 3500 m is far above where it landed, and a
// climb of less than goAroundClimb on the approach is a tracker's scatter.
func TestGoArounds_NotEveryClimbIsOne(t *testing.T) {
	legs, _ := Legs(oneFlight(), nil)
	if len(legs) != 1 || len(legs[0].GoArounds) != 0 {
		t.Errorf("go-arounds %+v in a flight that landed first time", legs[0].GoArounds)
	}
	ss, _ := approachFlight()
	ss = ss[:len(ss)-1]
	ss = append(ss,
		stretch{d: 5 * time.Minute, speed: 150, bearing: 90, e0: 3000, e1: 2000, every: 10 * time.Second},
		stretch{d: 2 * time.Minute, speed: 150, bearing: 90, e0: 2000, e1: 2500, every: 10 * time.Second},
		stretch{d: 5 * time.Minute, speed: 90, bearing: 90, e0: 2500, e1: 300, every: 5 * time.Second},
		stretch{d: time.Minute, speed: 90, bearing: 90, e0: 300, e1: 450, every: 5 * time.Second},
	)
	ss = append(ss, landing(450)...)
	legs, _ = Legs(fly(10, 20, ss...), nil)
	if len(legs) != 1 || len(legs[0].GoArounds) != 0 {
		t.Errorf("go-arounds %+v in a step and a bump on the way down", legs[0].GoArounds)
	}
}

// Without elevations there is no telling an approach from anything else.
func TestGoArounds_NoneWithoutElevations(t *testing.T) {
	ss, _ := approachFlight()
	ss = append(ss, stretch{d: 2 * time.Minute, speed: 90, bearing: 90, e0: 150, e1: 1200, every: 5 * time.Second})
	ss = append(ss, landing(1200)...)
	for i := range ss {
		ss[i].noElevations = true
	}
	legs, _ := Legs(fly(10, 20, ss...), nil)
	if len(legs) != 1 || len(legs[0].GoArounds) != 0 {
		t.Errorf("go-arounds %+v without elevations", legs[0].GoArounds)
	}
}
