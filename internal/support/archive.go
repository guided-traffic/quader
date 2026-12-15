package support

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"errors"
	"io"
	"time"
)

// A part is a gzip-compressed tar of the files of its plan (R-OPS-027). partWriter writes them in the plan's order and keeps the plan
// current: a file written is included, a file whose source failed is failed with the redacted error, a file a source cannot give is
// absent with its reason. Everything but a binary profile passes the redaction of redact.go on its way in; a profile loses its string
// labels instead (profile_labels.go).

// partWriter writes the files of one part.
type partWriter struct {
	gz    *gzip.Writer
	tw    *tar.Writer
	now   time.Time
	items []Item
}

func newPartWriter(w io.Writer, items []Item, now time.Time) *partWriter {
	gz := gzip.NewWriter(w)
	return &partWriter{gz: gz, tw: tar.NewWriter(gz), now: now, items: items}
}

// asked reports whether the plan asks for the file.
func (p *partWriter) asked(name string) bool {
	for _, it := range p.items {
		if it.Name == name {
			return it.State == ItemIncluded
		}
	}
	return false
}

// mark sets a file's state in the plan.
func (p *partWriter) mark(name, state, reason string) {
	for i := range p.items {
		if p.items[i].Name == name {
			p.items[i].State, p.items[i].Reason = state, reason
			return
		}
	}
}

// fail marks a file whose source failed; the error text is redacted, it can name an address.
func (p *partWriter) fail(name string, err error) { p.mark(name, ItemFailed, Text(err.Error())) }

// absent marks a file this installation cannot give.
func (p *partWriter) absent(name, reason string) { p.mark(name, ItemAbsent, reason) }

// raw writes a file as it is: a profile without its labels, or bytes that were redacted already.
func (p *partWriter) raw(name string, data []byte) error {
	if err := p.tw.WriteHeader(&tar.Header{Name: name, Mode: 0o644, Size: int64(len(data)), ModTime: p.now, Typeflag: tar.TypeReg}); err != nil {
		return err
	}
	_, err := p.tw.Write(data)
	return err
}

// text writes free text after [Text].
func (p *partWriter) text(name, s string) error { return p.raw(name, []byte(Text(s))) }

// json writes a value as a JSON document after [JSON].
func (p *partWriter) json(name string, v any) error {
	data, err := MarshalJSON(v)
	if err != nil {
		return err
	}
	return p.raw(name, data)
}

// source writes one asked file from a reader of its value: an error of the source marks the file failed and the part goes on; an
// error of the writer ends the part.
func (p *partWriter) source(ctx context.Context, name string, read func(context.Context) (any, error)) error {
	if !p.asked(name) {
		return nil
	}
	if read == nil {
		p.absent(name, "this replica has no source of it")
		return nil
	}
	v, err := read(ctx)
	var a absence
	switch {
	case errors.As(err, &a):
		p.absent(name, string(a))
		return nil
	case err != nil:
		p.fail(name, err)
		return ctx.Err()
	}
	return p.json(name, v)
}

// close ends the tar and the gzip stream.
func (p *partWriter) close() error {
	if err := p.tw.Close(); err != nil {
		return err
	}
	return p.gz.Close()
}

// absence is what a source returns for a file this installation cannot give: the reason the part list shows.
type absence string

func (a absence) Error() string { return string(a) }

// Absent is the error a cluster source returns for a file this installation cannot give, with the reason the part list shows (the
// slow queries without pg_stat_statements).
func Absent(reason string) error { return absence(reason) }
