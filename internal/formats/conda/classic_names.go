package conda

import (
	"context"
	"errors"
	"io"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/conda/condapkg"
	"github.com/guided-traffic/quader/internal/formats/conda/repodata"
	"github.com/guided-traffic/quader/internal/formats/conda/rows"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/workmem"
)

// listedNames are the package names a stored classic index lists, those of a record that does not read among them: what the shadowing
// check asks for name by name (R-CONDA-016), read once per document and kept in the reading cache (Q-CONDA-28080).
type listedNames struct {
	names []string // sorted, each a string of its own
	// bad is the refusal the reader ended with, nil where it read the document to its end: names holds those before it.
	bad error
	// over is set, and names empty, where the index lists more names than one reading holds.
	over bool
}

// has reports whether the index lists name, as a scan of the document up to the name finds it.
func (l *listedNames) has(name string) (bool, error) {
	if _, ok := slices.BinarySearch(l.names, name); ok {
		return true, nil
	}
	if l.bad != nil {
		return false, invalidUpstream("classic index", l.bad)
	}
	return false, nil
}

// keptNames is the replica's reading of the names of the stored classic index d, at most max of them.
func keptNames(ctx context.Context, c formats.ReadingCache, st Store, d rows.StoredDocument, max int) (*listedNames, error) {
	return formats.LoadReading(ctx, c, readingKey(readingClassicNames, d.Path, d.SHA256), func(ctx context.Context) (*listedNames, int64, error) {
		work := workmem.NewMeter(ctx, classicChargeStep)
		defer work.Release()
		l, err := readNames(ctx, st, d, max, work)
		if err != nil {
			return nil, 0, err
		}
		return l, l.bytes(), nil
	})
}

// readNames reads the names of the stored classic index d to its end or to the first name past max, and charges work before it keeps a
// name: the guard's refusal ends the read.
func readNames(ctx context.Context, st Store, d rows.StoredDocument, max int, work *workmem.Meter) (*listedNames, error) {
	out := &listedNames{}
	set := map[string]struct{}{}
	var busy error
	err := eachClassicName(ctx, st, d, func(name string) bool {
		if _, ok := set[name]; ok {
			return true
		}
		if out.over = len(set) == max; out.over {
			return false
		}
		if busy = work.Add(classicNameCharge + int64(len(name))); busy != nil {
			return false
		}
		set[strings.Clone(name)] = struct{}{} // the file's name is part of a longer text
		return true
	})
	switch {
	case busy != nil:
		return nil, busy
	case out.over:
		return out, nil
	case err == nil:
	case ctx.Err() == nil && !errs.IsOwn(err) && (untrusted.IsRefused(err) || untrusted.IsTooLarge(err)):
		out.bad = err
	default: // the read of the store, or the request's end
		return nil, err
	}
	out.names = make([]string, 0, len(set))
	for name := range set {
		out.names = append(out.names, name)
	}
	slices.Sort(out.names)
	return out, nil
}

// scanNames finds a name by reading the stored classic index d up to it, for an index no reading holds.
func scanNames(ctx context.Context, st Store, d rows.StoredDocument, name string) (found bool, err error) {
	err = eachClassicName(ctx, st, d, func(n string) bool {
		found = n == name
		return !found
	})
	if untrusted.IsRefused(err) || untrusted.IsTooLarge(err) {
		err = invalidUpstream("classic index", err)
	}
	return found, err
}

// eachClassicName hands the package names of the stored classic index d to visit, file by file, until it returns false; a file's name that
// does not parse names no package. An error of opening or reading the stored bytes is the caller's own (errs.Own), also where a decoder
// above them made another of it; every other one is the document's or the request's end.
func eachClassicName(ctx context.Context, st Store, d rows.StoredDocument, visit func(name string) bool) error {
	rc, err := st.OpenDocument(ctx, d)
	if err != nil {
		return errs.Own(err)
	}
	defer rc.Close()
	stored := &storedBytes{r: rc}
	r, done, err := classicReader(stored, strings.HasSuffix(d.Path, ".zst"))
	if err != nil {
		return stored.failure(err)
	}
	defer done()
	cr := repodata.NewReader(untrusted.WithContext(ctx, r), untrusted.DefaultLimits())
	for {
		e, err := cr.NextAny()
		if errors.Is(err, io.EOF) && stored.err == nil {
			return nil
		}
		if err != nil {
			return stored.failure(err)
		}
		if fn, err := condapkg.ParseFileName(e.File); err == nil && !visit(fn.Name) {
			return nil
		}
	}
}

// storedBytes reads a stored document and remembers what its store ended it with.
type storedBytes struct {
	r   io.Reader
	err error
}

func (s *storedBytes) Read(p []byte) (int, error) {
	n, err := s.r.Read(p)
	if err != nil && !errors.Is(err, io.EOF) {
		s.err = err
	}
	return n, err
}

// failure is the store's error where it has one, as the reading request's own, else err.
func (s *storedBytes) failure(err error) error {
	if s.err != nil {
		return errs.Own(s.err)
	}
	return err
}
