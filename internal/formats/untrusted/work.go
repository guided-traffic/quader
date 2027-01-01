package untrusted

import (
	"compress/bzip2"
	"context"
	"io"

	"github.com/guided-traffic/quader/internal/workmem"
)

// bzip2Memory is what the standard library's bzip2 decoder allocates for blocks of 900 kB, the largest there are: 3.6 MB with the first
// block, and the tables of the later ones.
const bzip2Memory = 3700 << 10

// decoderWork charges what one decoder allocates, before it does, to the work memory of the context it was opened with (Q-ARCH-219300).
// A decoder keeps its largest allocation, so what is charged is the growth over it.
type decoderWork struct {
	charge  func(bytes int64) error
	release func()
	held    int64
}

// NewBzip2Reader reads the bzip2 stream r, at most max decompressed bytes, with the standard library's decoder, which is charged
// [bzip2Memory] as [NewXZReader] charges a dictionary.
func NewBzip2Reader(ctx context.Context, r io.Reader, max int64) (io.Reader, error) {
	work := newDecoderWork(ctx)
	if err := work.hold(bzip2Memory); err != nil {
		return nil, err
	}
	return &decoderStream{r: Limit(bzip2.NewReader(r), max), work: work}, nil
}

func newDecoderWork(ctx context.Context) *decoderWork {
	m := workmem.NewMeter(ctx, 1) // exact: each amount is known before its allocation
	return &decoderWork{charge: m.Add, release: m.Release}
}

// hold says that the decoder is about to hold n bytes in all. The guard's refusal is the read's: the decoder allocates nothing then.
func (w *decoderWork) hold(n int64) error {
	if n <= w.held {
		return nil
	}
	if err := w.charge(n - w.held); err != nil {
		return err
	}
	w.held = n
	return nil
}

// CloseDecoder gives back what the decoder r of this package is charged, for a caller that leaves its stream before the end and goes on
// with other work; r is not read after it. Without it the charge ends with the request, or with the step of a job. A reader that is no such
// decoder is left alone.
func CloseDecoder(r io.Reader) {
	if d, ok := r.(*decoderStream); ok {
		d.work.release()
	}
}

// decoderStream gives back what a decoder is charged at the end of its stream or at its first error.
type decoderStream struct {
	r    io.Reader
	work *decoderWork
}

func (d *decoderStream) Read(p []byte) (int, error) {
	n, err := d.r.Read(p)
	if err != nil {
		d.work.release()
	}
	return n, err
}
