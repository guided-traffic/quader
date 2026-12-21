package cran

import (
	"bytes"
	"compress/gzip"
	"encoding/hex"
	"encoding/json"
	"fmt"

	"github.com/guided-traffic/quader/internal/formats/cran/dcf"
	"github.com/guided-traffic/quader/internal/formats/cran/rds"
	"github.com/guided-traffic/quader/internal/formats/cran/rows"
	"github.com/guided-traffic/quader/internal/formats/cran/version"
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

// index is a contrib directory's index as one parsed form (Q-CRAN-6): the columns, and per name one row of cells, NA where the entry has
// no such field. The three forms are written from it and never disagree.
type index struct {
	cols    []string
	at      map[string]int
	names   []string
	cells   [][]rds.String
	records []dcf.Record
	// skipped counts the entries left out because a value would not read back in R (dcf.Record.Check); none is expected of a file
	// pkgfile read.
	skipped int
}

func newIndex(binary bool) *index {
	cols := entryFields(binary)
	at := make(map[string]int, len(cols))
	for i, c := range cols {
		at[c] = i
	}
	return &index{cols: cols, at: at}
}

// add adds the entry of a file, the newest of its name in the directory (Q-CRAN-8): the standard fields as the DESCRIPTION writes them,
// an empty value missing as write_PACKAGES makes it; MD5sum, SHA256 and Published of the file's row; File of a binary. An entry whose
// value would not read back is left out of every form.
func (x *index) add(f *rows.File) error {
	var pairs [][2]string
	if err := json.Unmarshal(f.Description, &pairs); err != nil {
		return fmt.Errorf("cran: the DESCRIPTION of %s/%s: %w", f.Dir, f.File, err)
	}
	row := make([]rds.String, len(x.cols))
	for i := range row {
		row[i] = rds.NA
	}
	set := func(name, value string) {
		if i, ok := x.at[name]; ok && value != "" {
			row[i] = rds.Str(value)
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
	rec := dcf.Record{Fields: make([]dcf.Field, 0, len(x.cols))}
	for i, c := range x.cols {
		if !row[i].NA {
			rec.Fields = append(rec.Fields, dcf.Field{Name: c, Value: row[i].Text})
		}
	}
	// An entry whose value R would read otherwise stays out of every form (Q-CRAN-59); Check also refuses text that is not UTF-8,
	// which the RDS writer refuses.
	if readsBack := rec.Check() == nil; !readsBack {
		x.skipped++
		return nil
	}
	x.names = append(x.names, f.Name)
	x.cells = append(x.cells, row)
	x.records = append(x.records, rec)
	return nil
}

// plain is PACKAGES: one record per entry, a blank line between two, written by the leaf's renderer (Q-CRAN-38).
func (x *index) plain() ([]byte, error) {
	var buf bytes.Buffer
	w := dcf.NewWriter(&buf)
	for _, r := range x.records {
		if err := w.Write(r); err != nil {
			return nil, err
		}
	}
	return buf.Bytes(), nil
}

// rds is PACKAGES.rds: the character matrix of the entries, the names as row names, gzip-compressed (Q-CRAN-6, Q-CRAN-43).
func (x *index) rds() ([]byte, error) {
	v, err := rds.Matrix{Rows: x.names, Cols: x.cols, Cells: x.cells}.Value()
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := rds.Write(&buf, v); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// form renders one of the three files of the index.
func (x *index) form(file string) ([]byte, error) {
	switch file {
	case FilePackagesRDS:
		return x.rds()
	case FilePackagesGz:
		plain, err := x.plain()
		if err != nil {
			return nil, err
		}
		return gzipped(plain)
	}
	return x.plain()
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
