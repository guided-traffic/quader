package statusbadge

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"math"
	"strconv"
	"strings"
)

// Picture is a state rendered: the SVG, the badge service's endpoint document, and a strong tag of each.
type Picture struct {
	SVG, JSON         []byte
	SVGETag, JSONETag string
}

// The badge's measures (the sheet the owner approved on 2027-01-01, Q-VULN-14900): 20 px high with corners of 3 px, the mark 16 px at
// (4, 2), the label 24 px from the left edge and 5 px of room after it, 5 px on either side of the message. The texts are written ten
// times their size and scaled down, so a viewer places them to a tenth of a pixel.
const (
	height    = 20
	corner    = 3
	markX     = 4
	markY     = 2
	markSize  = 16
	labelX    = 24
	textRoom  = 5
	textScale = 10
	textY     = 140
	shadowY   = 150
	font      = "Verdana,Geneva,DejaVu Sans,sans-serif"
	fontSize  = 110
)

// The badge's colours, this one place their source: the label's field and the field of each state. They are the badge's own, not tones of
// the web: white words stand on every one of them, on any page.
const (
	colourLabel   = "#555"
	colourText    = "#fff"
	colourShadow  = "#010101"
	colourGood    = "#22863a"
	colourB       = "#5a8a00"
	colourWarn    = "#a87400"
	colourD       = "#c8561c"
	colourBad     = "#c9372c"
	colourNeutral = "#6e7781"
)

// Render draws a state. It reads nothing but the state: the same state gives the same bytes for every package and on every replica.
func Render(s State) Picture {
	svg := []byte(svgOf(s))
	doc, _ := json.Marshal(endpointDoc{SchemaVersion: 1, Label: s.Check.Label(), Message: s.Words, Color: strings.TrimPrefix(colourOf(s), "#")})
	return PictureOf(svg, doc)
}

// PictureOf is a kept picture's bytes with their tags, as Render made them.
func PictureOf(svg, doc []byte) Picture {
	return Picture{SVG: svg, JSON: doc, SVGETag: tagOf(svg), JSONETag: tagOf(doc)}
}

// endpointDoc is the badge service's endpoint schema, the form of this repository's own coverage badge (test/coverage/report.sh).
type endpointDoc struct {
	SchemaVersion int    `json:"schemaVersion"`
	Label         string `json:"label"`
	Message       string `json:"message"`
	Color         string `json:"color"`
}

// tagOf is a strong ETag over the bytes.
func tagOf(b []byte) string {
	sum := sha256.Sum256(b)
	return `"` + hex.EncodeToString(sum[:16]) + `"`
}

// colourOf is the colour of a state's field, in the picture and in the endpoint document: the grade's, else the tone's, grey for N/A and
// every neutral state.
func colourOf(s State) string {
	switch s.Grade {
	case "S", "A":
		return colourGood
	case "B":
		return colourB
	case "C":
		return colourWarn
	case "D":
		return colourD
	case "E":
		return colourBad
	}
	switch s.Tone {
	case ToneOK:
		return colourGood
	case ToneWarn:
		return colourWarn
	case ToneBad:
		return colourBad
	}
	return colourNeutral
}

// svgOf is the picture of the approved sheet, the usual shape of a badge: a grey field with the wall and the check's name, a field in the
// state's colour with its words, a light gradient over both, and a soft and a hard shadow below each text.
func svgOf(s State) string {
	label, msg := s.Check.Label(), s.Words
	lw, mw := width(label), width(msg)
	left := r1(labelX + lw + textRoom)
	right := r1(mw + 2*textRoom)
	w := num(r1(left + right))
	name := esc(label + ": " + msg)
	var b strings.Builder
	b.Grow(2600)
	b.WriteString(`<svg xmlns="http://www.w3.org/2000/svg" width="` + w + `" height="` + num(height) + `" viewBox="0 0 ` + w + ` ` + num(height) +
		`" role="img" aria-label="` + name + `"><title>` + name + `</title>`)
	b.WriteString(`<filter id="b"><feGaussianBlur stdDeviation="16"/></filter>`)
	b.WriteString(`<linearGradient id="s" x2="0" y2="100%"><stop offset="0" stop-color="#bbb" stop-opacity=".1"/><stop offset="1" stop-opacity=".1"/></linearGradient>`)
	b.WriteString(`<clipPath id="r"><rect width="` + w + `" height="` + num(height) + `" rx="` + num(corner) + `"/></clipPath><g clip-path="url(#r)">`)
	b.WriteString(`<rect width="` + num(left) + `" height="` + num(height) + `" fill="` + colourLabel + `"/>`)
	b.WriteString(`<rect x="` + num(left) + `" width="` + num(right) + `" height="` + num(height) + `" fill="` + colourOf(s) + `"/>`)
	b.WriteString(`<rect width="` + w + `" height="` + num(height) + `" fill="url(#s)"/></g>`)
	writeMark(&b, markX, markY, markSize)
	b.WriteString(`<g text-anchor="middle" font-family="` + font + `" text-rendering="geometricPrecision" font-size="` + num(fontSize) + `" transform="scale(.1)">`)
	writeText(&b, labelX, lw, label)
	writeText(&b, left+textRoom, mw, msg)
	b.WriteString(`</g></svg>`)
	return b.String()
}

// writeText writes one text centred on its box from x, w wide, above its two shadows, which no reader is told. The width is fixed by
// textLength, so a viewer without Verdana fits its fallback into the same box.
func writeText(b *strings.Builder, x, w float64, s string) {
	at := `x="` + whole((x+w/2)*textScale) + `" textLength="` + whole(w*textScale) + `"`
	s = esc(s)
	b.WriteString(`<g aria-hidden="true" fill="` + colourShadow + `"><text ` + at + ` y="` + num(shadowY) + `" fill-opacity=".8" filter="url(#b)">` + s +
		`</text><text ` + at + ` y="` + num(shadowY) + `" fill-opacity=".3">` + s + `</text></g>`)
	b.WriteString(`<text ` + at + ` y="` + num(textY) + `" fill="` + colourText + `">` + s + `</text>`)
}

// writeMark writes the wall of three courses (mark-geometry.ts) at size px, in the mark's colours on a dark ground.
func writeMark(b *strings.Builder, x, y, size float64) {
	s := size / drawing.Wall.Grid
	rect := func(r [4]float64, fill string) {
		b.WriteString(`<rect x="` + num(r1(x+r[0]*s)) + `" y="` + num(r1(y+r[1]*s)) + `" width="` + num(r1(r[2]*s)) + `" height="` + num(r1(r[3]*s)) +
			`" rx="` + num(r2(drawing.Wall.Radius*s)) + `" fill="` + fill + `"/>`)
	}
	for _, st := range drawing.Wall.Stones {
		rect(st, drawing.Colours.Stone)
	}
	rect(drawing.Wall.Coloured, drawing.Colours.Coloured)
}

// r1 and r2 round to one and two decimals, halves up. The conversion keeps a processor from fusing the product with the sum, which would
// round a half differently than another does: the bytes of a state are the same on every replica.
func r1(v float64) float64 { return math.Floor(float64(v*10)+0.5) / 10 }
func r2(v float64) float64 { return math.Floor(float64(v*100)+0.5) / 100 }

// num writes a number of a picture in its shortest form, without an exponent.
func num(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }

// whole writes a number of the scaled texts without decimals.
func whole(v float64) string { return strconv.FormatFloat(v, 'f', 0, 64) }

// esc escapes a text for XML.
func esc(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;").Replace(s)
}
