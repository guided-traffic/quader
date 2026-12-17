package indexbuild

import (
	"errors"
	"strconv"
	"strings"
)

// MaxWaitFor is the number of units one index state read may wait for (R-API-090).
const MaxWaitFor = 64

// WaitTarget is a unit and the change number a read waits for its published number to reach.
type WaitTarget struct {
	Unit string
	Seq  int64
}

// ErrWaitFor is the error of a wait list that does not parse; ErrWaitForTooMany of one that names more than MaxWaitFor units.
var (
	ErrWaitFor        = errors.New("waitFor is a list of <unit>:<changeSeq>, separated by commas")
	ErrWaitForTooMany = errors.New("waitFor names more than 64 units")
)

// ParseWaitFor reads the wait list of an index state read, `<unit>:<changeSeq>[,…]` (R-API-090). A unit is the format's name of it
// (a Debian suite, an RPM root such as el10/x86_64) and may be empty (an RPM repository's root at depth 0), so the change number is
// what follows the last colon. Empty entries are skipped.
func ParseWaitFor(raw string) ([]WaitTarget, error) {
	var out []WaitTarget
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		i := strings.LastIndexByte(part, ':')
		if i < 0 {
			return nil, ErrWaitFor
		}
		seq, err := strconv.ParseInt(part[i+1:], 10, 64)
		if err != nil || seq < 0 {
			return nil, ErrWaitFor
		}
		out = append(out, WaitTarget{Unit: part[:i], Seq: seq})
	}
	if len(out) > MaxWaitFor {
		return nil, ErrWaitForTooMany
	}
	return out, nil
}
