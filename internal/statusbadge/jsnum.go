package statusbadge

import (
	"math"
	"strconv"
	"strings"
)

// The numbers of a picture are written as the approved drawing's script wrote them (web/scripts/status-badge-drawing.mjs and the sheet
// the owner approved on 2026-12-01): the rounding of JavaScript's Math.round, a number's shortest form, and opentype.js's path data.
// Holding to them keeps the bytes of a state the same as the approved sheet's, which TestR_VULN_055_ThePicturesAreTheApprovedSheets compares.

// jsRound is Math.round: halves toward positive infinity.
func jsRound(v float64) float64 { return math.Floor(v + 0.5) }

// r1 and r2 round to one and two decimals as the script did (Math.round(n * 10) / 10).
func r1(v float64) float64 { return jsRound(v*10) / 10 }
func r2(v float64) float64 { return jsRound(v*100) / 100 }

// num writes a number as JavaScript's String(n) does for the values of a picture: the shortest form, no exponent, no "-0".
func num(v float64) string {
	if v == 0 {
		return "0"
	}
	return strconv.FormatFloat(v, 'f', -1, 64)
}

// frac writes a number below one without its leading zero, as the drawing writes a gradient's coordinates (".04").
func frac(v float64) string {
	s := num(v)
	if strings.HasPrefix(s, "0.") {
		return s[1:]
	}
	return s
}

// roundDecimal is opentype.js's roundDecimal: the decimal part shifted by its decimal string, rounded and shifted back, so that 1.005
// rounds as its decimal form reads.
func roundDecimal(v float64, places int) float64 {
	integer := math.Floor(v)
	part := v - integer
	shifted, err := strconv.ParseFloat(strconv.FormatFloat(part, 'f', -1, 64)+"e+"+strconv.Itoa(places), 64)
	if err != nil {
		return v
	}
	back, err := strconv.ParseFloat(num(jsRound(shifted))+"e-"+strconv.Itoa(places), 64)
	if err != nil {
		return v
	}
	return integer + back
}

// pathNumber is opentype.js's floatToString of toPathData: a whole number without decimals, any other with exactly places of them.
func pathNumber(v float64, places int) string {
	rounded := roundDecimal(v, places)
	if jsRound(v) == rounded {
		return num(rounded)
	}
	return strconv.FormatFloat(rounded, 'f', places, 64)
}

// command is one command of a path: its letter and its coordinates.
type command struct {
	op   byte
	args []float64
}

// pathData is opentype.js's Path.toPathData(places) of commands without Z (a glyph's path drawn without a stroke has none): the
// redundant lines dropped (optimizeCommands), the values packed with a space before every one that is not negative.
func pathData(cmds []command, places int) string {
	var b strings.Builder
	for _, c := range optimize(cmds) {
		b.WriteByte(c.op)
		for i, v := range c.args {
			if v >= 0 && i > 0 {
				b.WriteByte(' ')
			}
			b.WriteString(pathNumber(v, places))
		}
	}
	return b.String()
}

// optimize is opentype.js's optimizeCommands for a path without Z: a closing line that ends within a unit of the start, and a line
// to the point it starts at, are dropped.
func optimize(cmds []command) []command {
	out := make([]command, 0, len(cmds))
	var startX, startY float64
	for i, c := range cmds {
		var prev *command
		if len(out) > 0 {
			prev = &out[len(out)-1]
		}
		out = append(out, c)
		switch {
		case c.op == 'M':
			startX, startY = c.args[0], c.args[1]
		case c.op == 'L' && (i+1 == len(cmds) || cmds[i+1].op == 'Z'):
			if math.Abs(c.args[0]-startX) <= 1 && math.Abs(c.args[1]-startY) <= 1 {
				out = out[:len(out)-1]
			}
		case c.op == 'L' && prev != nil && end(*prev) == [2]float64{c.args[0], c.args[1]}:
			out = out[:len(out)-1]
		}
	}
	return out
}

// end is the point a command ends at.
func end(c command) [2]float64 {
	n := len(c.args)
	if n < 2 {
		return [2]float64{math.NaN(), math.NaN()}
	}
	return [2]float64{c.args[n-2], c.args[n-1]}
}
