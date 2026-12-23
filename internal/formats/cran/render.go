package cran

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/cran/dcf"
	"github.com/guided-traffic/quader/internal/formats/cran/rds"
	"github.com/guided-traffic/quader/internal/formats/cran/rows"
	"github.com/guided-traffic/quader/internal/formats/cran/version"
	"github.com/guided-traffic/quader/internal/workmem"
)

// RenderVersion is the version of the rendering of the indexes and of Meta/archive.rds: it is part of a rendition's key and its ETag, and
// rises when the bytes rendered from the same rows change.
const RenderVersion = 1

// entryFields are the fields of an entry (R-CRAN-005): R's standard fields of a repository's index in R's order, as
// tools::write_PACKAGES of R 4.6.2 writes them (tools:::.get_standard_repository_db_fields), NeedsCompilation for the sources and Built
// for a binary; then the fields Quader writes beside them, by name: File for a binary, as write_PACKAGES adds it to every binary's entry,
// the commit's time and the file's SHA-256.
func entryFields(binary bool) []string {
	cols := []string{
		"Package", "Version", "Priority", "Depends", "Imports", "LinkingTo", "Suggests", "Enhances", "License", "License_is_FOSS",
		"License_restricts_use", "OS_type", "Archs", "MD5sum",
	}
	if binary {
		return append(cols, "Built", "File", "Published", "SHA256")
	}
	return append(cols, "NeedsCompilation", "Published", "SHA256")
}

// publishedLayout is the time of Published as CRAN writes it, in UTC: "2026-12-21 10:00:00 UTC".
const publishedLayout = "2006-01-02 15:04:05 UTC"

// index is a contrib directory's index as one parsed form (Q-CRAN-6): per entry its name and its record. The three forms are written from
// it and never disagree; PACKAGES.rds alone needs the matrix of the entries by their fields, which rds builds.
type index struct {
	binary  bool
	names   []string
	records []dcf.Record
	// union says whose entries the index joins and dir where, for the refusal of a matrix past max (Q-CRAN-123); a local directory's
	// index has none: its columns are Quader's own.
	union, dir string
	max        indexBounds
	// skipped counts the entries left out because a value would not read back in R (dcf.Record.Check); none is expected of a file
	// pkgfile read.
	skipped int
}

func newIndex(binary bool) *index { return &index{binary: binary} }

// add adds the entry of a file, the newest of its name in the directory (Q-CRAN-8): the standard fields as the DESCRIPTION writes them,
// an empty value missing as write_PACKAGES makes it; MD5sum, SHA256 and Published of the file's row; File of a binary. An entry whose
// value would not read back is left out of every form.
func (x *index) add(f *rows.File) error {
	var pairs [][2]string
	if err := json.Unmarshal(f.Description, &pairs); err != nil {
		return fmt.Errorf("cran: the DESCRIPTION of %s/%s: %w", f.Dir, f.File, err)
	}
	cols := entryFields(x.binary)
	row := make([]string, len(cols))
	set := func(name, value string) {
		if i := slices.Index(cols, name); i >= 0 && value != "" {
			row[i] = value
		}
	}
	for _, p := range pairs {
		if p[0] != "MD5sum" && p[0] != "SHA256" && p[0] != "Published" && p[0] != "File" {
			set(p[0], p[1])
		}
	}
	set("MD5sum", hex.EncodeToString(f.MD5[:]))
	set("SHA256", hex.EncodeToString(f.SHA256[:]))
	set("Published", f.StoredAt.UTC().Format(publishedLayout))
	set("File", f.File)
	rec := dcf.Record{Fields: make([]dcf.Field, 0, len(cols))}
	for i, c := range cols {
		if row[i] != "" {
			rec.Fields = append(rec.Fields, dcf.Field{Name: c, Value: row[i]})
		}
	}
	// An entry whose value R would read otherwise stays out of every form (Q-CRAN-59); Check also refuses text that is not UTF-8,
	// which the RDS writer refuses.
	if readsBack := rec.Check() == nil; !readsBack {
		x.skipped++
		return nil
	}
	x.names = append(x.names, f.Name)
	x.records = append(x.records, rec)
	return nil
}

// textBytes is the most the text form of the index takes: each field its name, its value and the marks of its lines.
func (x *index) textBytes() int64 {
	var n int64
	for _, r := range x.records {
		n++
		for _, f := range r.Fields {
			n += int64(len(f.Name)+len(f.Value)+2*strings.Count(f.Value, "\n")) + 6
		}
	}
	return n
}

// plain is PACKAGES: one record per entry, a blank line between two, written by the leaf's renderer (Q-CRAN-38). size is textBytes.
func (x *index) plain(size int64) ([]byte, error) {
	var buf bytes.Buffer
	buf.Grow(int(size))
	w := dcf.NewWriter(&buf)
	for _, r := range x.records {
		if err := w.Write(r); err != nil {
			return nil, err
		}
	}
	return buf.Bytes(), nil
}

// columns are the columns of PACKAGES.rds: R's standard fields of the directory first, then every other field in the order the records
// first name it. An index that joins others' entries is held to the bounds of one upstream's index, before a cell is built (Q-CRAN-123).
func (x *index) columns() ([]string, map[string]int, error) {
	cols := entryFields(x.binary)
	at := make(map[string]int, len(cols))
	for i, c := range cols {
		at[c] = i
	}
	seen, named := make([]bool, len(cols)), int64(0)
	for _, r := range x.records {
		for _, f := range r.Fields {
			i, ok := at[f.Name]
			if !ok {
				i = len(cols)
				at[f.Name], cols, seen = i, append(cols, f.Name), append(seen, false)
			}
			if seen[i] {
				continue
			}
			seen[i] = true
			if named++; x.union != "" && named > x.max.fields {
				return nil, nil, x.tooWide("distinct field names", errs.BoundCRANIndexFieldNames, x.max.fields, named)
			}
		}
	}
	if cells := int64(len(x.records)) * int64(len(cols)); x.union != "" && cells > x.max.cells {
		return nil, nil, x.tooWide("cells of entries times fields", errs.BoundCRANIndexCells, x.max.cells, cells)
	}
	return cols, at, nil
}

// tooWide is the 502 of PACKAGES.rds alone: R then reads PACKAGES.gz, whose text needs no matrix (Q-CRAN-123).
func (x *index) tooWide(what string, key errs.BoundKey, limit, count int64) error {
	return errs.E(errs.UpstreamFailed, errs.CodeUpstreamItemTooLarge, x.union+" have more than "+strconv.FormatInt(limit, 10)+" "+what+
		" in the index of "+x.dir+", the most Quader writes into "+FilePackagesRDS+". "+FilePackagesGz+" and "+FilePackages+
		" hold every entry.", errs.WithBound(key, limit, count))
}

// cellBytes is what a cell of PACKAGES.rds takes: the matrix's element, and its marks in the stream, whose buffer grows by doubling.
const cellBytes = 24 + 3*8

// rds is PACKAGES.rds: the character matrix of the entries, the names as row names, gzip-compressed (Q-CRAN-6, Q-CRAN-43), NA where an
// entry has no such field.
func (x *index) rds(ctx context.Context) ([]byte, error) {
	cols, at, err := x.columns()
	if err != nil {
		return nil, err
	}
	n := len(x.records)
	release, err := workmem.Charge(ctx, cellBytes*int64(n)*int64(len(cols)+1)+3*x.textBytes())
	if err != nil {
		return nil, err
	}
	defer release()
	cells := make([]rds.String, n*len(cols))
	for i := range cells {
		cells[i] = rds.NA
	}
	for r, rec := range x.records {
		for _, f := range rec.Fields {
			cells[at[f.Name]*n+r] = rds.Str(f.Value)
		}
	}
	v, err := rds.Matrix{Rows: x.names, Cols: cols, Cells: cells}.Value()
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := rds.Write(&buf, v); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// form renders one of the three files of the index and charges what the rendering holds.
func (x *index) form(ctx context.Context, file string) ([]byte, error) {
	if file == FilePackagesRDS {
		return x.rds(ctx)
	}
	size := x.textBytes()
	held := size
	if file == FilePackagesGz {
		held *= 2
	}
	release, err := workmem.Charge(ctx, held)
	if err != nil {
		return nil, err
	}
	defer release()
	plain, err := x.plain(size)
	if err != nil || file != FilePackagesGz {
		return plain, err
	}
	return gzipped(plain)
}

// gzipped compresses b at the default level, with no name and no time in the header, so that the same index gives the same bytes.
func gzipped(b []byte) ([]byte, error) {
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	if _, err := zw.Write(b); err != nil {
		return nil, err
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// newest keeps, of the files of one name in a directory, the one of the highest version as R orders it (Q-CRAN-8): what
// tools::write_PACKAGES keeps with latestOnly. A version R does not read never wins over one it reads.
type newest struct {
	best *rows.File
	v    version.Version
	ok   bool
}

func (n *newest) offer(f *rows.File) {
	v, err := version.Parse(f.Version)
	if n.best != nil && (err != nil || n.ok && version.Compare(v, n.v) <= 0) {
		return
	}
	c := *f
	n.best, n.v, n.ok = &c, v, err == nil
}

// renderIndex reads a contrib directory's files and renders its index for a caller: the newest file of every name the filter lets pass,
// by name. A directory without a file renders the empty index (Q-CRAN-10).
func renderIndex(dir contribDir, files func(begin func(rows.Revision) error, file func(*rows.File) error) error, filter nameFilter) (*index, rows.Revision, error) {
	var (
		x    *index
		rev  rows.Revision
		cur  string
		best newest
	)
	flush := func() error {
		if best.best == nil {
			return nil
		}
		err := x.add(best.best)
		best = newest{}
		return err
	}
	begin := func(r rows.Revision) error {
		x, rev, cur, best = newIndex(dir.binary()), r, "", newest{}
		return nil
	}
	file := func(f *rows.File) error {
		if filter != nil && !filter(f.Name) {
			return nil
		}
		if f.Name != cur {
			if err := flush(); err != nil {
				return err
			}
			cur = f.Name
		}
		best.offer(f)
		return nil
	}
	if err := files(begin, file); err != nil {
		return nil, rows.Revision{}, err
	}
	if x == nil {
		x = newIndex(dir.binary())
	}
	if err := flush(); err != nil {
		return nil, rows.Revision{}, err
	}
	return x, rev, nil
}
