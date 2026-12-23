package avatar

import (
	"errors"
	"image"
	"math"
)

// The bounds of a cut (R-API-055).
const (
	// MaxZoom is the largest zoom of a cut.
	MaxZoom = 8
	// MinCut is the fewest pixels of the picture a cut covers on a side. It is MinSide: every accepted picture holds such a square.
	MinCut = MinSide
)

// ErrCut is a cut with a number outside its range (Cut.Refused names them).
var ErrCut = errors.New("avatar: the cut is outside its range")

// Cut says which square of a picture the icon shows: Zoom is the shorter side of the picture divided by the side of the square, X and
// Y are the point of the picture under the centre of the square, as fractions of its width and its height. The picture is the turned
// one, as a person sees it.
type Cut struct{ Zoom, X, Y float64 }

// CentreCut is the cut of a picture sent without one: the largest square in its middle.
func CentreCut() Cut { return Cut{Zoom: 1, X: 0.5, Y: 0.5} }

// Refused names the numbers of the cut that are outside their range, NaN among them: zoom is 1 to MaxZoom, x and y are 0 to 1.
func (c Cut) Refused() []string {
	var out []string
	if !(c.Zoom >= 1 && c.Zoom <= MaxZoom) { //nolint:staticcheck // QF1001: the negated comparison refuses NaN too
		out = append(out, "zoom")
	}
	if !(c.X >= 0 && c.X <= 1) { //nolint:staticcheck // QF1001: as above
		out = append(out, "x")
	}
	if !(c.Y >= 0 && c.Y <= 1) { //nolint:staticcheck // QF1001: as above
		out = append(out, "y")
	}
	return out
}

// Place returns the square of a picture of w by h pixels that the cut means, and the cut that was made: the square lies inside the
// picture and covers at least MinCut pixels a side, and the returned cut gives the same square again. The caller has refused a cut
// outside its range and a picture under MinSide.
//
// The formula exists twice, here and in the browser's code, and testdata/cut-cases.json holds both to the same squares. A product is
// converted before it is subtracted from: Go may fuse the two into one operation with one rounding, the browser never does.
func (c Cut) Place(w, h int) (image.Rectangle, Cut) {
	m := float64(min(w, h))
	zoom := min(max(c.Zoom, 1), MaxZoom, m/MinCut)
	side := min(max(roundHalfUp(m/zoom), MinCut), m)
	left := min(max(roundHalfUp(float64(c.X*float64(w))-side/2), 0), float64(w)-side)
	top := min(max(roundHalfUp(float64(c.Y*float64(h))-side/2), 0), float64(h)-side)
	made := Cut{Zoom: zoom, X: (left + side/2) / float64(w), Y: (top + side/2) / float64(h)}
	x, y, n := int(left), int(top), int(side)
	return image.Rect(x, y, x+n, y+n), made
}

// roundHalfUp is floor(v + 0.5), what the browser's Math.round does; math.Round rounds a negative half away from zero.
func roundHalfUp(v float64) float64 { return math.Floor(v + 0.5) }
