package readme

// goldmark cannot be stopped once it runs, and some shapes of Markdown cost it time that grows with the square of their size (measured on
// goldmark v1.8.7, each of the three below takes from seconds to minutes at 512 KiB):
//
//   - a link destination that runs on to the end of its line, `[a](` repeated: every `](` reads the rest of the line again;
//   - containers nested on one line, `> ` or `1. ` repeated: every block quote and list item computes the column of its position from
//     the start of the line;
//   - emphasis delimiters that never match, `*a_` repeated: every closer looks for its opener among all delimiters of the paragraph.
//
// shapeCost estimates that work in one pass over the source, before goldmark sees it. A source whose estimate is above maxShapeCost is not
// rendered: it answers the escaped text, as a rendering over its time does (R-UI-008).

// The weights of the three measures, in hundredths of a nanosecond of goldmark's work per unit, taken from the slowest shape of each
// family measured; R-UI-008 records the measured worst case at the bound.
const (
	weightLinkScan  = 500 // per byte a link destination reads
	weightDelimiter = 450 // per closer and delimiter it passes in one paragraph
	weightNesting   = 25  // per square column of the container markers that open a line
)

// maxShapeCost is the most estimated work a source may take: a quarter of a second, an eighth of the time limit, so that a source just
// below it renders within the limit together with its ordinary, linear work on a processor slower or busier than the one measured.
const maxShapeCost = 25_000_000_000

// shapeCost estimates the quadratic work goldmark does for src, in hundredths of a nanosecond. It reads src once and keeps a few counters.
func shapeCost(src string) int64 {
	s := shapeScan{atLineStart: true, blank: true}
	for i := 0; i < len(src); i++ {
		s.byte(src, i)
	}
	s.endLine()
	s.endParagraph()
	return s.links*weightLinkScan + s.delims*weightDelimiter + s.nesting*weightNesting
}

type shapeScan struct {
	// links is the sum of the bytes every link destination reads: goldmark reads a destination after `](` up to the next white space
	// (to the next `>` for one in angle brackets) and, when it finds no closing parenthesis, starts again at the next `](`.
	links int64
	// skipping are the destinations that have seen only white space after their `(`, scanning those that read a plain destination,
	// angled those that read one in angle brackets.
	skipping, scanning, angled int64

	// delims is the sum over the paragraphs of their closers times the delimiters that stay in the list: a closer looks for its opener
	// among every delimiter before it, and only a closer that cannot open and finds no opener is dropped from the list. closers, runs
	// and closeOnly count the paragraph's so far; blank says the line so far is white space.
	delims, closers, runs, closeOnly int64
	blank                            bool

	// nesting is the sum over the lines of the square of the columns their container markers take: block quote markers, list markers and
	// the white space between them. prefix is the current line's so far; atLineStart says the line is still in its markers.
	nesting, prefix int64
	atLineStart     bool
}

func (s *shapeScan) byte(src string, i int) {
	c := src[i]
	if c == '\n' {
		s.endLine()
		return
	}
	if s.atLineStart {
		s.marker(src, i, c)
	}
	if c != ' ' && c != '\t' && c != '\r' {
		s.blank = false
	}
	s.destination(src, i, c)
	if (c == '*' || c == '_' || c == '~') && (i == 0 || src[i-1] != c) {
		s.delimiter(src, i, c)
	}
}

// marker counts the columns of the container markers that open a line: white space (a tab as four), `>`, a bullet `-`, `+` or `*`
// followed by white space, and an ordered marker of up to nine digits and `.` or `)` followed by white space.
func (s *shapeScan) marker(src string, i int, c byte) {
	next := func(j int) bool { return j >= len(src) || src[j] == ' ' || src[j] == '\t' || src[j] == '\n' }
	switch {
	case c == '\t':
		s.prefix += 4
	case c == ' ' || c == '>':
		s.prefix++
	case (c == '-' || c == '+' || c == '*') && next(i+1):
		s.prefix++
	case c >= '0' && c <= '9':
		j := i
		for j < len(src) && j-i < 9 && src[j] >= '0' && src[j] <= '9' {
			j++
		}
		if j < len(src) && (src[j] == '.' || src[j] == ')') && next(j+1) {
			s.prefix++ // the digits and the dot follow as their own bytes
			return
		}
		s.atLineStart = false
	case c == '.' || c == ')':
		if i > 0 && src[i-1] >= '0' && src[i-1] <= '9' {
			s.prefix++
			return
		}
		s.atLineStart = false
	default:
		s.atLineStart = false
	}
}

// destination follows the link destinations that are open at byte i.
func (s *shapeScan) destination(src string, i int, c byte) {
	switch {
	case c == ' ' || c == '\t' || c == '\r':
		s.scanning = 0
	case s.skipping > 0 && c == '<':
		s.angled, s.skipping = s.angled+s.skipping, 0
	default:
		s.scanning, s.skipping = s.scanning+s.skipping, 0
	}
	if c == '>' {
		s.angled = 0
	}
	s.links += s.scanning + s.angled
	if c == '(' && i > 0 && src[i-1] == ']' {
		s.skipping++
	}
}

// delimiter counts the run of c that starts at i, and the closers among the runs, by the flanking rules goldmark applies: every run is
// kept as a delimiter, and one that can close looks back over all of them.
func (s *shapeScan) delimiter(src string, i int, c byte) {
	j := i
	for j < len(src) && src[j] == c {
		j++
	}
	var before, after byte = ' ', ' '
	if i > 0 {
		before = src[i-1]
	}
	if j < len(src) {
		after = src[j]
	}
	left := !space(after) && (!punct(after) || space(before) || punct(before))
	right := !space(before) && (!punct(before) || space(after) || punct(after))
	opens, closes := left, right
	if c == '_' {
		opens, closes = left && (!right || punct(before)), right && (!left || punct(after))
	}
	s.runs++
	if closes {
		s.closers++
		if !opens {
			s.closeOnly++
		}
	}
}

func (s *shapeScan) endLine() {
	s.nesting += s.prefix * s.prefix
	s.prefix, s.atLineStart = 0, true
	s.skipping, s.scanning, s.angled = 0, 0, 0
	if s.blank {
		s.endParagraph()
	}
	s.blank = true
}

func (s *shapeScan) endParagraph() {
	s.delims += s.closers * (s.runs - s.closeOnly)
	s.closers, s.runs, s.closeOnly = 0, 0, 0
}

func space(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f' || c == '\v'
}

func punct(c byte) bool {
	return c >= '!' && c <= '/' || c >= ':' && c <= '@' || c >= '[' && c <= '`' || c >= '{' && c <= '~'
}
