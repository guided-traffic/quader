package tools

// MaxValues bounds the values of a JSON text a turn decodes whole: an event of the model endpoint, an answer of a read tool or of the
// docs search, a call's arguments, the browser's view (Q-AGENT-75, Q-AGENT-8860). A text's bytes alone do not bound what it takes once
// it is decoded.
const MaxValues = 16 << 10

// ValueCounter counts the values of a JSON text byte by byte, without decoding it: the commas and opening brackets outside strings. A
// line end closes every string, as JSON has none inside one, so a quote on another line of an event stream hides nothing.
type ValueCounter struct {
	N       int
	str     bool
	escaped bool
}

// Take counts the text's next byte.
func (c *ValueCounter) Take(b byte) {
	switch {
	case b == '\n':
		c.str, c.escaped = false, false
	case c.escaped:
		c.escaped = false
	case c.str:
		c.escaped, c.str = b == '\\', b != '"'
	case b == '"':
		c.str = true
	case b == ',' || b == '{' || b == '[':
		c.N++
	}
}

// TooManyValues reports whether a JSON text holds more than MaxValues values.
func TooManyValues[T ~string | ~[]byte](text T) bool {
	var c ValueCounter
	for i := 0; i < len(text) && c.N <= MaxValues; i++ {
		c.Take(text[i])
	}
	return c.N > MaxValues
}
