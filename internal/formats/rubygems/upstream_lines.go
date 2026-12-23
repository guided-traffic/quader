package rubygems

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"strings"

	"github.com/guided-traffic/quader/internal/formats/rubygems/index"
)

// upstreamLineBytes is the longest line of an upstream's versions or names Quader reads (Q-GEMS-58). A variable so that a unit test passes it
// with a short line.
var upstreamLineBytes = index.MaxLineBytes

// lineNameBytes is how much of a gem's name a warning about its line holds.
const lineNameBytes = 128

// upstreamLines reads an upstream's versions or names line by line, for the build and for a filtered caller: a line longer than
// upstreamLineBytes is passed to its end, and the lines after it are read.
type upstreamLines struct {
	r   *bufio.Reader
	buf []byte
}

func newUpstreamLines(r io.Reader) *upstreamLines {
	return &upstreamLines{r: bufio.NewReaderSize(r, 64<<10)}
}

// next is the next line without its end, valid until the next call; whole is false for one that is too long, of which line is the beginning.
// The end of the document is io.EOF.
func (u *upstreamLines) next() (line []byte, whole bool, err error) {
	u.buf, whole = u.buf[:0], true
	for {
		part, err := u.r.ReadSlice('\n')
		switch {
		case !whole:
		case len(u.buf)+len(bytes.TrimSuffix(part, []byte("\n"))) > upstreamLineBytes:
			whole = false
			u.buf = append(u.buf, part[:min(len(part), lineNameBytes+1)]...)
		default:
			u.buf = append(u.buf, part...)
		}
		if errors.Is(err, bufio.ErrBufferFull) {
			continue
		}
		if err != nil && (!errors.Is(err, io.EOF) || len(u.buf) == 0) {
			return nil, false, err
		}
		return bytes.TrimSuffix(bytes.TrimSuffix(u.buf, []byte("\n")), []byte("\r")), whole, nil
	}
}

// lineName is the gem a line of versions or names begins with, whether the line reads or not.
func lineName(line []byte) string {
	name, _, _ := bytes.Cut(line, []byte(" "))
	return string(name)
}

// logName is a gem's name as a log line holds it, whatever the upstream wrote.
func logName(name string) string {
	return strings.ToValidUTF8(name[:min(len(name), lineNameBytes)], "?")
}
