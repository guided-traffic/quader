package rubygems

import (
	"bytes"
	"compress/gzip"
	"context"
	"io"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/formats/rubygems/gemver"
	"github.com/guided-traffic/quader/internal/formats/rubygems/index"
	"github.com/guided-traffic/quader/internal/formats/rubygems/marshal"
	"github.com/guided-traffic/quader/internal/formats/rubygems/rows"
	"github.com/guided-traffic/quader/internal/workmem"
)

// The files of a build (R-GEMS-020). Each is a reader that writes the next gem's part when it is read, so a run holds the state of the
// names and of one file at a time some tens of kilobytes. What it holds is charged to the replica's memory (Q-GEMS-38490).
//
//	state of every name ─▶ versions   a line per gem, or the stored file and the lines of the gems that changed
//	                    ─▶ names, state
//	                    ─▶ the three specs files, whose tuples are counted first: their number stands before them

// What the parts of a build cost in memory with the slices and maps made of them, beside their texts: a version entry, a file of a member,
// a name, a text a specs file links to; from the heap they were found to take. buildChargeStep is how much a run charges at a time.
const (
	buildEntryCost  = 64
	buildListedCost = 192
	buildNameCost   = 192
	buildLinkCost   = 96
	buildChargeStep = 1 << 20
)

// buildPart is how much of a file is written ahead of its reader.
const buildPart = 32 << 10

// buildFile is a file of a build, written gem by gem as it is read: begin what stands before the gems, gem a name's part, end what stands
// after them. It is for one goroutine.
type buildFile struct {
	ctx   context.Context //nolint:containedctx // the run's own, for a reader that takes none
	buf   bytes.Buffer
	names []string
	begin func() error
	gem   func(name string) error
	end   func() error
	err   error
}

func (f *buildFile) Read(p []byte) (int, error) {
	for f.err == nil && f.buf.Len() < buildPart {
		f.err = f.next()
	}
	if f.buf.Len() > 0 && (f.err == nil || f.err == io.EOF) { //nolint:errorlint // next answers io.EOF itself
		return f.buf.Read(p)
	}
	return 0, f.err
}

// next writes the file's next part; io.EOF after the last.
func (f *buildFile) next() error {
	if err := f.ctx.Err(); err != nil {
		return err
	}
	switch {
	case f.begin != nil:
		begin := f.begin
		f.begin = nil
		return begin()
	case len(f.names) > 0:
		n := f.names[0]
		f.names = f.names[1:]
		return f.gem(n)
	case f.end != nil:
		end := f.end
		f.end = nil
		return end()
	}
	return io.EOF
}

// storedFile reads a stored file whole. It is opened by its first read, so it does not wait open while the files before it are written.
type storedFile struct {
	open func() (io.ReadCloser, error)
	rc   io.ReadCloser
}

func (f *storedFile) Read(p []byte) (int, error) {
	if f.rc == nil {
		rc, err := f.open()
		if err != nil {
			return 0, err
		}
		f.rc = rc
	}
	return f.rc.Read(p)
}

// Close ends a read of the file, also one that did not reach its end.
func (f *storedFile) Close() error {
	if f.rc == nil {
		return nil
	}
	return f.rc.Close()
}

// close gives back what the run holds: the memory it charged and the stored file it read.
func (b *builder) close() {
	for _, c := range b.open {
		_ = c.Close()
	}
	b.mem.Release()
	b.links.Release()
}

// files are the build's files from the state of every name: versions appended by the lines of the names whose served lines changed, or
// written anew on the first run of a month, on the first build and where a member of the old one left (memberLeft); names, the specs
// files and the state anew when a name changed. They are read one after the other, before the run closes.
func (b *builder) files(ctx context.Context, next map[string]*servedName) (rows.Build, map[string]io.Reader, error) {
	nb := rows.Build{CreatedAt: b.old.CreatedAt}
	for _, s := range b.ms {
		nb.Members = append(nb.Members, s.m.Ref.ID)
		if rr, ok := b.remotes[s.m.Ref.ID]; ok && rr.cursor.Header != "" {
			nb.Cursors = append(nb.Cursors, rr.cursor)
		}
	}
	names := slices.Sorted(maps.Keys(next))
	files := map[string]io.Reader{}
	oldVersions, hasOld := b.old.Files[rows.BuildVersions]
	month := func(t time.Time) string { return t.UTC().Format("2006-01") }
	if !hasOld || !b.old.Built() || month(b.old.CreatedAt) != month(b.now) || b.memberLeft() {
		nb.CreatedAt, b.rewritten = b.now.Truncate(time.Second), true
		files[rows.BuildVersions] = linesFile(ctx, index.VersionsHeader(nb.CreatedAt), names, func(n string) (index.VersionsLine, bool) {
			return index.VersionsLine{Name: n, Versions: next[n].entries, MD5: next[n].md5}, true
		})
	} else if changed := b.changed(next); len(changed) > 0 {
		old := &storedFile{open: func() (io.ReadCloser, error) { return b.st.OpenBlob(ctx, oldVersions, 0, oldVersions.Size) }}
		b.open = append(b.open, old)
		files[rows.BuildVersions] = io.MultiReader(old, linesFile(ctx, "", changed, func(n string) (index.VersionsLine, bool) {
			return appendLine(n, b.before[n], next[n])
		}))
	}
	if len(files) == 0 && sameServed(b.before, next) {
		return nb, files, nil
	}
	files[rows.BuildNames] = namesFile(ctx, names)
	state := &buildFile{ctx: ctx, names: names}
	state.gem = func(n string) error { writeState(&state.buf, n, next[n]); return nil }
	files[rows.BuildState] = state
	counts := map[string]int{}
	for _, n := range names {
		if err := ctx.Err(); err != nil {
			return rows.Build{}, nil, err
		}
		for f, ts := range specsTuples(servedFiles(n, next[n])) {
			counts[f] += len(ts)
		}
	}
	for _, f := range []string{fileSpecs, fileLatestSpecs, filePrereleaseSpecs} {
		files[f] = b.specsFile(ctx, f, counts[f], names, next)
	}
	return nb, files, nil
}

// changed are the names a run appends a line for, in their order.
func (b *builder) changed(next map[string]*servedName) []string {
	var out []string
	for n := range b.before {
		if _, ok := appendLine(n, b.before[n], next[n]); ok {
			out = append(out, n)
		}
	}
	for n, sv := range next {
		if b.before[n] != nil {
			continue
		}
		if _, ok := appendLine(n, nil, sv); ok {
			out = append(out, n)
		}
	}
	slices.Sort(out)
	return out
}

// linesFile is the lines of versions of the names after head; line is a name's, ok false for none.
func linesFile(ctx context.Context, head string, names []string, line func(name string) (l index.VersionsLine, ok bool)) *buildFile {
	f := &buildFile{ctx: ctx, names: names}
	f.buf.WriteString(head)
	f.gem = func(n string) error {
		l, ok := line(n)
		if !ok {
			return nil
		}
		for _, l := range linesOf(l) {
			f.buf.WriteString(l.String())
			f.buf.WriteByte('\n')
		}
		return nil
	}
	return f
}

// namesFile is the names file.
func namesFile(ctx context.Context, names []string) *buildFile {
	f := &buildFile{ctx: ctx, names: names}
	f.buf.WriteString(index.Separator + "\n")
	f.gem = func(n string) error {
		f.buf.WriteString(n)
		f.buf.WriteByte('\n')
		return nil
	}
	return f
}

// specsFile is a specs file of count tuples. What it keeps to link a text it wrote before is charged while it is written.
func (b *builder) specsFile(ctx context.Context, file string, count int, names []string, next map[string]*servedName) *buildFile {
	f := &buildFile{ctx: ctx, names: names}
	var gz *gzip.Writer
	var w *marshal.SpecsWriter
	f.begin = func() error {
		b.links.Release() // of the specs file before
		gz = gzip.NewWriter(&f.buf)
		w = marshal.NewSpecsWriter(gz)
		w.Begin(count)
		return nil
	}
	f.gem = func(n string) error {
		kept := w.Kept()
		for _, t := range specsTuples(servedFiles(n, next[n]))[file] {
			if err := w.Add(t); err != nil {
				return err
			}
		}
		return b.links.Add(int64(w.Kept()-kept) * buildLinkCost)
	}
	f.end = func() error {
		if err := w.End(); err != nil {
			return err
		}
		w = nil
		return gz.Close()
	}
	return f
}

// servedFiles are a name's served entries as the specs files list them: the platform as the entry names it, ruby for a pure gem.
func servedFiles(name string, sv *servedName) []rows.Listed {
	out := make([]rows.Listed, 0, len(sv.entries))
	for _, e := range sv.entries {
		v, err := gemver.Parse(e.Version)
		if err != nil {
			continue
		}
		p := e.Platform
		if p == "" {
			p = gemver.Ruby
		}
		out = append(out, rows.Listed{Name: name, Version: e.Version, Platform: p, Prerelease: v.Prerelease()})
	}
	return out
}

// chargeListed charges the files a request read of a repository, which it holds until it ends.
func chargeListed(ctx context.Context, ls []rows.Listed) error {
	n := int64(len(ls)) * buildListedCost
	for _, l := range ls {
		n += int64(len(l.Fold) + len(l.Name) + len(l.Version) + len(l.Platform))
	}
	return workmem.Hold(ctx, n)
}

// listCost is what the entries of a list, joined by ",", cost with their text.
func listCost(list string) int64 {
	if list == "" {
		return 0
	}
	return int64(len(list)) + int64(strings.Count(list, ",")+1)*buildEntryCost
}
