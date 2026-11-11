package flight

import "github.com/wisborg/course"

// GoAround is an approach given up: the aircraft came down toward a runway
// and climbed away again before it landed.
type GoAround struct {
	// At is the lowest the approach came, where the climb away began, and
	// Lowest its elevation.
	At     Event
	Lowest float64

	// Touched reports that the aircraft was on the ground there: as low as
	// a fix must be not to be in the air, by the test that finds when the
	// leg landed. A go-around after touching down is a balked landing.
	Touched bool

	// Runway is the runway the approach was lined up with, where the map
	// had it.
	Runway *Use
}

const (
	// goAroundHeight is how far, in metres, above the last report in the
	// air before landing an approach must come down to be one: two
	// thousand feet. That last report is a few hundred feet above the field
	// at most, so this is a field's height measured the way the course
	// measures it -- a flight tracker's altitudes are pressure altitudes,
	// and its ground reports zero at a field two thousand feet up.
	goAroundHeight = 2000 * 0.3048

	// goAroundClimb is how far, in metres, the aircraft must come down to
	// the lowest point and climb away from it again: a thousand feet, well
	// clear of a tracker's scatter and of a step on a descent, and less
	// than the climb to any missed approach altitude.
	goAroundClimb = 1000 * 0.3048
)

// goArounds are the approaches given up between fixes a and b, the leg's
// first fix in the air and its first back on the ground: every time the
// course came down by goAroundClimb to within goAroundHeight of the height
// it landed from and climbed by goAroundClimb again. Each is placed at the
// last of its lowest reports, and touched down when that was below
// airborne above ground, the elevation reported where the leg landed.
func goArounds(pts []course.Point, a, b int, ground float64) []GoAround {
	ref, ok := 0.0, false
	for i := b - 1; i >= a && !ok; i-- {
		ref, ok = pts[i].Elevation, pts[i].HasElevation
	}
	if !ok {
		return nil
	}
	var out []GoAround
	peak, low := 0.0, -1
	seen := false
	for i := a; i < b; i++ {
		if !pts[i].HasElevation {
			continue
		}
		e := pts[i].Elevation
		switch {
		case !seen:
			peak, seen = e, true
		case low < 0 && e > peak:
			peak = e
		case low < 0 && e <= peak-goAroundClimb:
			low = i
		case low >= 0 && e <= pts[low].Elevation:
			low = i
		case low >= 0 && e >= pts[low].Elevation+goAroundClimb:
			if pts[low].Elevation <= ref+goAroundHeight {
				out = append(out, GoAround{At: event(pts, low), Lowest: pts[low].Elevation,
					Touched: pts[low].Elevation < ground+airborne})
			}
			peak, low = e, -1
		}
	}
	return out
}

// approachFixes are the fixes round the approach given up at g that the
// runway is named from: the last finalWindow of it, lined up with the
// runway, and the first rollWindow of the climb away, which goes on along
// it -- an approach that curves onto the runway, as into a valley, is
// lined up only at the very end.
func approachFixes(pts []course.Point, g GoAround) []int {
	var out []int
	for i := g.At.Index; i >= 0 && pts[i].Elapsed >= g.At.Elapsed-finalWindow; i-- {
		out = append([]int{i}, out...)
	}
	for i := g.At.Index + 1; i < len(pts) && pts[i].Elapsed <= g.At.Elapsed+rollWindow; i++ {
		out = append(out, i)
	}
	return out
}
