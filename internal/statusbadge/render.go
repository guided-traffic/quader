package statusbadge

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"
)

// Picture is a state rendered: the SVG, the badge service's endpoint document, and a strong tag of each.
type Picture struct {
	SVG, JSON         []byte
	SVGETag, JSONETag string
}

// The badge's measures (the owner's approved sheet of 2026-12-01): 20 px high, the mark 16 px at (4, 2), the label 24 px from the
// left edge, 6 px of room after a text, the message 23 px after the symbol's field start (6 without a symbol), 7 px at the right end.
const (
	height     = 20
	markX      = 4
	markY      = 2
	markSize   = 16
	labelX     = 24
	textY      = 14
	symbolX    = 3
	symbolY    = 2
	symbolSize = 16
	font       = "Verdana,DejaVu Sans,Geneva,sans-serif"
	fontSize   = 11
)

// crestBox is the crest's visible box inside its square of 100 (x 11.3 to 88.7, y 4 to 96): a state's glyph is fitted to its height
// and centred on its centre, so every symbol is as tall as the crest (the owner, 2026-12-01: "Das Schild von malware scan genau so groß
// wie das von den vulnerabilities"). TestR_VULN_055_EverySymbolIsAsTallAsTheCrest reads it from the crest's path.
var crestBox = struct{ h, cy float64 }{h: 92.0 / 100, cy: 50.0 / 100}

// Render draws a state. It reads nothing but the state: the same state gives the same bytes for every package and on every replica.
func Render(s State) Picture {
	svg := []byte(svgOf(s))
	doc, _ := json.Marshal(endpointDoc{SchemaVersion: 1, Label: s.Check.Label(), Message: s.Words, Color: strings.TrimPrefix(colourOf(s), "#")})
	return Picture{SVG: svg, JSON: doc, SVGETag: tagOf(svg), JSONETag: tagOf(doc)}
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

// colourOf is the state's colour in the endpoint document: the grade's fill, the symbol's tone, the text colour for a neutral state.
func colourOf(s State) string {
	if g, ok := drawing.Grades[s.Grade]; ok && s.Grade != "N/A" {
		return g.Fill
	}
	if s.Glyph == "" {
		return drawing.Colours.Text
	}
	return toneColour(s.Tone)
}

// toneColour is a tone's colour in the light scheme (_tokens.scss --quader-status-*, the text colour).
func toneColour(t Tone) string {
	switch t {
	case ToneOK:
		return drawing.Colours.OK
	case ToneWarn:
		return drawing.Colours.Warn
	case ToneBad:
		return drawing.Colours.Bad
	}
	return drawing.Colours.Text
}

// svgOf is the picture of the approved sheet (badge of badge-b-gen.mjs): a dark field with the wall and the check's name, a light field
// with the state's symbol and its words.
func svgOf(s State) string {
	label, msg := s.Check.Label(), s.Words
	symbol := s.Grade != "" || s.Glyph != ""
	msgX := 6.0
	if symbol {
		msgX = 23
	}
	lw := r1(labelX + width(label) + 6)
	mw := r1(msgX + width(msg) + 7)
	w := r1(lw + mw)
	name := esc(label + ": " + msg)
	var b strings.Builder
	b.Grow(2600)
	b.WriteString(`<svg xmlns="http://www.w3.org/2000/svg" width="` + num(w) + `" height="` + num(height) + `" viewBox="0 0 ` + num(w) + ` ` + num(height) +
		`" role="img" aria-label="` + name + `"><title>` + name + `</title>`)
	b.WriteString(`<path d="M3 0H` + num(lw) + `V20H3a3 3 0 0 1-3-3V3a3 3 0 0 1 3-3z" fill="` + drawing.Colours.Tile + `"/>`)
	b.WriteString(`<path d="M` + num(lw) + ` 0H` + num(r1(w-3)) + `a3 3 0 0 1 3 3v14a3 3 0 0 1-3 3H` + num(lw) + `z" fill="` + drawing.Colours.Ground + `"/>`)
	writeMark(&b, markX, markY, markSize)
	switch {
	case s.Grade != "":
		writeCrest(&b, lw+symbolX, symbolY, symbolSize, s.Grade)
	case s.Glyph != "":
		writeGlyph(&b, s.Glyph, lw+symbolX, symbolY, symbolSize, toneColour(s.Tone))
	}
	b.WriteString(`<g font-family="` + font + `" font-size="` + num(fontSize) + `">`)
	writeText(&b, labelX, label, drawing.Colours.Label)
	writeText(&b, lw+msgX, msg, drawing.Colours.Text)
	b.WriteString(`</g></svg>`)
	return b.String()
}

// writeText writes one text with its width fixed by textLength, so a viewer without Verdana fits its fallback into the same box.
func writeText(b *strings.Builder, x float64, s, fill string) {
	b.WriteString(`<text x="` + num(r1(x)) + `" y="` + num(textY) + `" fill="` + fill + `" textLength="` + num(width(s)) + `">` + esc(s) + `</text>`)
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

// writeCrest writes the grade's crest of grade-shield.ts in a square of size at (x, y): the gradient fill, S's gold rim, the letter as
// an outline; N/A flat and white, so it stands out on the light field ("NA weiß").
func writeCrest(b *strings.Builder, x, y, size float64, grade string) {
	g, ok := drawing.Grades[grade]
	if !ok {
		return
	}
	c := drawing.Crest
	var body string
	if grade == "N/A" {
		body = `<path d="` + c.Path + `" fill="#ffffff"/>`
	} else {
		b.WriteString(`<defs><linearGradient id="f"` + coords(c.Fill) + `><stop offset="0" stop-color="` + g.Light + `"/><stop offset="1" stop-color="` + g.Dark + `"/></linearGradient>`)
		body = `<path d="` + c.Path + `" fill="url(#f)"/>`
		if grade == "S" {
			b.WriteString(`<linearGradient id="r"` + coords(c.Rim) + `><stop offset="0" stop-color="` + c.RimStops[0] + `"/><stop offset=".5" stop-color="` +
				c.RimStops[1] + `"/><stop offset="1" stop-color="` + c.RimStops[2] + `"/></linearGradient>`)
			body += `<path d="` + c.Path + `" fill="none" stroke="url(#r)" stroke-width="` + num(c.RimWidth) + `" stroke-linejoin="round"/>`
		}
		b.WriteString(`</defs>`)
	}
	b.WriteString(`<g transform="translate(` + num(x) + ` ` + num(y) + `) scale(` + num(size/100) + `)">` + body + `<path d="` + g.Letter + `" fill="` + g.Ink + `"/></g>`)
}

// coords are a gradient's coordinates as the drawing writes them.
func coords(c [4]float64) string {
	return ` x1="` + frac(c[0]) + `" y1="` + frac(c[1]) + `" x2="` + frac(c[2]) + `" y2="` + frac(c[3]) + `"`
}

// writeGlyph writes a glyph of the icon font in a square of size at (x, y), fitted to the crest's visible height and centred on the
// crest's centre, placed with opentype.js's arithmetic (Glyph.getPath) so its outline is the one the approved sheet drew.
func writeGlyph(b *strings.Builder, name string, x, y, size float64, fill string) {
	q, ok := drawing.Glyphs[name]
	if !ok {
		return
	}
	bb := q.BBox
	fs := min(size*crestBox.h/(bb[3]-bb[1]), size/(bb[2]-bb[0])) * q.UnitsPerEm
	k := fs / q.UnitsPerEm
	gx := x + size/2 - (bb[0]+bb[2])/2*k
	gy := y + size*crestBox.cy + (bb[1]+bb[3])/2*k
	b.WriteString(`<path d="` + glyphPath(q, gx, gy, fs) + `" fill="` + fill + `"/>`)
}

// glyphPath is Glyph.getPath(x, y, fontSize).toPathData(2) of opentype.js: the outline scaled by 1 / unitsPerEm * fontSize, y flipped,
// without a closing command (a path without a stroke gets none there).
func glyphPath(q glyphData, x, y, fontSize float64) string {
	scale := 1 / q.UnitsPerEm * fontSize
	out := make([]command, 0, len(q.cmds))
	for _, c := range q.cmds {
		switch c.op {
		case 'M', 'L':
			out = append(out, command{op: c.op, args: []float64{x + c.args[0]*scale, y + -c.args[1]*scale}})
		case 'Q':
			out = append(out, command{op: 'Q', args: []float64{x + c.args[0]*scale, y + -c.args[1]*scale, x + c.args[2]*scale, y + -c.args[3]*scale}})
		}
	}
	return pathData(out, 2)
}

// esc escapes a text for XML, as the drawing did.
func esc(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;").Replace(s)
}
