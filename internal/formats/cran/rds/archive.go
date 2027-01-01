package rds

import (
	"context"
	"fmt"
	"io"
	"math"
	"strconv"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// ReadArchive reads an upstream's Meta/archive.rds from r as [Read] reads a value, within lim, and gives the archive it holds
// (R-CRAN-018): a list named by package whose elements are data frames with the files' paths as row names and at least the column mtime.
// The columns size, mode, ctime and atime are taken where present (ctime and atime default to mtime, mode to 0o644); every other column
// (CRAN's uid, gid, uname and grname) is left. A value of another shape is refused. The paths are given as written: whether a path is
// <pkg>/<pkg>_<ver>.tar.gz is the caller's to check.
//
// One data frame at a time is held whole (Q-CRAN-121):
//
//	list ─▶ data frame ─▶ its files kept (≤ Files, ≤ TextBytes) ─▶ the frame dropped ─▶ the next ─▶ … ─▶ names, matched by position
//
// charge is told what the reader is about to hold before it does: the files kept and the largest frame beside them, not the sum of the
// frames. Its refusal ends the read. A nil charge charges nobody.
func ReadArchive(ctx context.Context, r io.Reader, lim Limits, charge func(n int64) error) (Archive, error) {
	return document(ctx, r, lim, charge, func(d *decoder) (Archive, error) { return d.archive() })
}

func (d *decoder) archive() (Archive, error) {
	frames, names, err := d.frames(1)
	if err != nil {
		return nil, err
	}
	ns, err := nameVector(names, len(frames))
	if err != nil {
		return nil, err
	}
	if err := d.keepText(ns); err != nil {
		return nil, err
	}
	out := make(Archive, len(frames))
	for i, files := range frames {
		out[i] = ArchivedPackage{Name: ns[i].Text, Files: files}
	}
	return out, nil
}

// frames reads the archive's list, or a wrapper of it, at depth: the files of each element in their order, and the list's names, which
// come after its elements.
func (d *decoder) frames(depth int) ([][]ArchivedFile, *Value, error) {
	flags, err := d.int()
	if err != nil {
		return nil, nil, err
	}
	if err := d.nests(depth); err != nil {
		return nil, nil, err
	}
	switch t := int(flags & 0xff); {
	case t == int(List) && flags>>levelShift&maskS4 == 0:
		return d.listed(flags, depth)
	case t == sxpAltrep:
		return d.wrappedFrames(depth)
	}
	if _, err := d.itemFlags(flags, depth, false); err != nil { // a type the reader does not take is refused as Read refuses it
		return nil, nil, err
	}
	return nil, nil, notAList()
}

func notAList() error { return refused("the archive is not a list") }

// listed reads a plain list's elements and names after its flags.
func (d *decoder) listed(flags int32, depth int) ([][]ArchivedFile, *Value, error) {
	if err := d.node(1); err != nil {
		return nil, nil, err
	}
	n, err := d.length()
	if err != nil {
		return nil, nil, err
	}
	if err := d.fits(n, 4); err != nil { // each element is at least its flags
		return nil, nil, err
	}
	if err := d.node(n); err != nil {
		return nil, nil, err
	}
	var out [][]ArchivedFile
	for i := range n {
		el, err := d.item(depth+1, true)
		if err != nil {
			return nil, nil, err
		}
		files, err := d.frameFiles(el)
		if untrusted.IsRefused(err) {
			return nil, nil, untrusted.Refused("The RDS archive's entry "+entryName(i, el)+" is not a data frame of archived files.", errs.WithCause(err))
		}
		if err != nil {
			return nil, nil, err
		}
		d.drop()
		if err := d.keep(packageBytes); err != nil {
			return nil, nil, err
		}
		out = append(out, files)
	}
	if flags&flagAttr == 0 {
		return out, nil, nil
	}
	attrs, err := d.attrs(depth + 1)
	if err != nil {
		return nil, nil, err
	}
	return out, (&Value{Attrs: attrs}).Attr("names"), nil
}

// wrappedFrames reads an ALTREP object after its flags: a wrapper of the list, whose names are the wrapper's.
func (d *decoder) wrappedFrames(depth int) ([][]ArchivedFile, *Value, error) {
	if err := d.node(1); err != nil {
		return nil, nil, err
	}
	class, t, err := d.altrepOf(depth + 1)
	if err != nil {
		return nil, nil, err
	}
	if t != List {
		if _, err := d.altrepValue(class, t, depth+1); err != nil {
			return nil, nil, err
		}
		return nil, nil, notAList()
	}
	if err := d.wrapper(); err != nil {
		return nil, nil, err
	}
	out, _, err := d.frames(depth + 1)
	if err != nil {
		return nil, nil, err
	}
	meta, err := d.item(depth+1, false)
	if err != nil {
		return nil, nil, err
	}
	if meta.Type != Integer {
		return nil, nil, notWrapped()
	}
	attrs, err := d.attrs(depth + 1)
	if err != nil {
		return nil, nil, err
	}
	return out, (&Value{Attrs: attrs}).Attr("names"), nil
}

// entryName says which element of the archive a refusal means: its place, counted from 1, and its first file where it names one. The
// packages' names come after the elements.
func entryName(i int64, el *Value) string {
	s := strconv.FormatInt(i+1, 10)
	if rows := el.Attr("row.names"); rows != nil && len(rows.Strings) > 0 && len(rows.Strings[0].Text) <= 256 {
		s += fmt.Sprintf(" (%q)", rows.Strings[0].Text)
	}
	return s
}

// nameVector is a character vector of n names, none NA; an empty list may have none.
func nameVector(v *Value, n int) ([]String, error) {
	if v == nil && n == 0 {
		return nil, nil
	}
	if v == nil || v.Type != Character || len(v.Strings) != n {
		return nil, refused("the names are not a character vector of %d", n)
	}
	for _, s := range v.Strings {
		if s.NA {
			return nil, refused("a name is NA")
		}
	}
	return v.Strings, nil
}

// keepText holds the texts to the bound of what the archive keeps, before they are kept.
func (d *decoder) keepText(ss []String) error {
	for _, s := range ss {
		d.text += int64(len(s.Text))
	}
	if d.text > d.lim.TextBytes {
		return tooLarge(fmt.Sprintf("the RDS archive holds more than %d bytes of paths and names", d.lim.TextBytes), ErrText,
			errs.WithBound(errs.BoundRDSArchiveText, d.lim.TextBytes, d.text))
	}
	return nil
}

// frameFiles is what the archive keeps of one data frame.
func (d *decoder) frameFiles(v *Value) ([]ArchivedFile, error) {
	if v.Type != List || !v.Inherits("data.frame") {
		return nil, refused("it is not a data frame")
	}
	rows := v.Attr("row.names")
	if rows == nil || rows.Type != Character {
		return nil, refused("its row names are not the files' paths")
	}
	paths, err := nameVector(rows, len(rows.Strings))
	if err != nil {
		return nil, err
	}
	cols, err := nameVector(v.Attr("names"), len(v.Elems))
	if err != nil {
		return nil, err
	}
	if d.files += len(paths); d.files > d.lim.Files {
		return nil, tooLarge(fmt.Sprintf("the RDS archive lists more than %d files", d.lim.Files), ErrFiles,
			errs.WithBound(errs.BoundRDSArchiveFiles, int64(d.lim.Files), int64(d.files)))
	}
	before := d.text
	if err := d.keepText(paths); err != nil {
		return nil, err
	}
	if err := d.keep(int64(len(paths))*(fileBytes+textSlack) + d.text - before); err != nil {
		return nil, err
	}
	files := make([]ArchivedFile, len(paths))
	for i, p := range paths {
		files[i] = ArchivedFile{Path: p.Text, Mode: 0o644}
	}
	return files, takeColumns(files, cols, v.Elems)
}

// takeColumns takes the columns of an archive's data frame into files.
func takeColumns(files []ArchivedFile, cols []String, elems []*Value) error {
	var mtime, ctime, atime bool
	for i, c := range cols {
		if err := setColumn(files, c.Text, elems[i]); err != nil {
			return err
		}
		mtime, ctime, atime = mtime || c.Text == "mtime", ctime || c.Text == "ctime", atime || c.Text == "atime"
	}
	if !mtime {
		return refused("it has no column mtime")
	}
	for i := range files {
		if !ctime {
			files[i].CTime = files[i].MTime
		}
		if !atime {
			files[i].ATime = files[i].MTime
		}
	}
	return nil
}

// setColumn takes one column of an archive's data frame into files; a column Quader does not write is left.
func setColumn(files []ArchivedFile, name string, col *Value) error {
	var set func(f *ArchivedFile, x float64)
	switch name {
	case "size":
		set = func(f *ArchivedFile, x float64) { f.Size = x }
	case "mtime":
		set = func(f *ArchivedFile, x float64) { f.MTime = x }
	case "ctime":
		set = func(f *ArchivedFile, x float64) { f.CTime = x }
	case "atime":
		set = func(f *ArchivedFile, x float64) { f.ATime = x }
	case "mode":
		if col.Type != Integer || len(col.Ints) != len(files) {
			return refused("its column mode is not an integer per file")
		}
		for i, m := range col.Ints {
			files[i].Mode = m
		}
		return nil
	default:
		return nil
	}
	if col.Type != Double || len(col.Doubles) != len(files) {
		return refused("its column %s is not a double per file", name)
	}
	for i, x := range col.Doubles {
		if math.IsNaN(x) || math.IsInf(x, 0) {
			return refused("its column %s holds a value that is not finite", name)
		}
		set(&files[i], x)
	}
	return nil
}
