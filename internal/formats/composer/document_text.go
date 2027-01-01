package composer

import (
	"context"
	"encoding/json"
	"strconv"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/composer/minify"
	"github.com/guided-traffic/quader/internal/workmem"
)

// A document Quader writes (R-COMPOSER-005, R-COMPOSER-015, R-COMPOSER-019) is bounded and charged to the replica's memory guard as it
// grows, entry by entry, before the entry is written:
//
//	head ──▶ add: the entry minified ──▶ within the bound? ──▶ charged ──▶ written ──▶ … ──▶ end: the filter, the closing brackets
//	                                         └─ refused (tooLarge)  └─ 503 server_busy
//
// What charges it is a workmem.Meter, or a rowsMeter where the entries are written while the rows they come from are read.

// documentText is a package's document as it is written.
type documentText struct {
	// max bounds the text in bytes; charge takes what is about to be written from the memory guard.
	max    int
	charge func(n int64) error
	// tooLarge is the refusal of a text of size bytes, above max.
	tooLarge func(size int64) error

	buf     []byte
	size    int
	last    minify.Minifier
	entries int
}

// text is an empty document of the format, charged by charge.
func (f *Format) text(charge func(n int64) error) *documentText {
	return &documentText{max: f.documentBytes, charge: charge}
}

// open begins the document of name, also one begun before.
func (t *documentText) open(name string) {
	t.buf = append(t.buf[:0], `{"minified":"`+minified+`","packages":{`...)
	t.buf = append(append(t.buf, quote(name)...), ":["...)
	t.size, t.last, t.entries = len(t.buf), minify.Minifier{}, 0
}

// take bounds and charges n bytes more of text.
func (t *documentText) take(n int) error {
	if t.size += n; t.size > t.max {
		return t.tooLarge(int64(t.size))
	}
	return t.charge(int64(n))
}

// add writes the next entry, minified against the one before.
func (t *documentText) add(e minify.Entry) error {
	e = t.last.Next(e)
	n := e.Size()
	if t.entries > 0 {
		n++
	}
	if err := t.take(n); err != nil {
		return err
	}
	if t.entries > 0 {
		t.buf = append(t.buf, ',')
	}
	t.entries++
	t.buf = e.AppendJSON(t.buf)
	return nil
}

// end closes the document, with its filter member unless filter is nil, and returns it.
func (t *documentText) end(filter json.RawMessage) ([]byte, error) {
	t.buf = append(t.buf, "]}"...)
	if filter != nil {
		if err := t.charge(int64(len(filter))); err != nil {
			return nil, err
		}
		t.buf = append(append(t.buf, `,"filter":`...), filter...)
	}
	return append(t.buf, '}'), nil
}

// tooLargeText is the sentence of a document past the bound; of names whose document it is.
func tooLargeText(of string) string {
	return "The document of " + of + " is larger than the bound of a rendered document (" + strconv.Itoa(maxDocumentBytes>>20) + " MiB)."
}

// ownTooLarge is the refusal of a document of Quader's own rows past the bound: a state of the repository, which its caller reads.
func ownTooLarge(of string) func(int64) error {
	return func(int64) error {
		return errs.E(errs.Internal, errs.CodeInternal, tooLargeText(of), errs.WithShownDetail())
	}
}

// rowsMeter charges what is written while a package's rows are read. That reading holds a database connection, which a wait for memory
// would keep from a request that holds memory and needs one (Q-COMPOSER-28910): the first step is charged before the rows are read, with
// the wait, and every further one at once or not at all.
type rowsMeter struct {
	ctx        context.Context
	room, used int64
	releases   []func()
}

func newRowsMeter(ctx context.Context) *rowsMeter { return &rowsMeter{ctx: ctx} }

// before charges the first step, waiting for room; it is called before the rows are read.
func (m *rowsMeter) before() error {
	release, err := workmem.Charge(m.ctx, meterStep)
	if err != nil {
		return err
	}
	m.releases, m.room = append(m.releases, release), m.room+meterStep
	return nil
}

// restart says that the rows are read from the start again, and what was written of them is garbage.
func (m *rowsMeter) restart() { m.used = 0 }

// Add charges n bytes more, without a wait.
func (m *rowsMeter) Add(n int64) error {
	if more := m.used + n - m.room; more > 0 {
		more = max(more, meterStep)
		release, ok := workmem.ChargeNow(m.ctx, more)
		if !ok {
			return errs.E(errs.Unavailable, errs.CodeServerBusy, "The replica is at the limit of what its memory holds; retry.",
				errs.WithRetryAfter(time.Second))
		}
		m.releases, m.room = append(m.releases, release), m.room+more
	}
	m.used += n
	return nil
}

// Release gives back all that was charged, once what was written is garbage or kept elsewhere.
func (m *rowsMeter) Release() {
	for _, release := range m.releases {
		release()
	}
	m.releases, m.room, m.used = nil, 0, 0
}
