// Package rds reads and writes R's serialization format, the bytes of `saveRDS` and `readRDS`, for the CRAN format
// (formats/cran.md R-CRAN-005, R-CRAN-009, R-CRAN-018).
//
// The writer writes version 3 in XDR as R 4.6.2 does in a UTF-8 locale: the character matrix of an index's `PACKAGES.rds`
// and the named list of data frames of `Meta/archive.rds`, gzip-compressed as Quader serves them. The strict reader takes
// versions 2 and 3, gzip, bzip2, xz or no compression, and only `NULL`, plain logical, integer, double and character
// vectors, lists, attribute pair lists and symbols; compact sequences and wrapped vectors are expanded. Every other type (a
// closure, an environment, a promise, byte code, an external pointer) refuses the stream with a [*TypeError], before
// anything of it is built. It reads within [Limits]: inflated bytes, nodes and depth, each checked against a declared count
// before anything is allocated. [ReadArchive] reads an upstream's archive.rds one data frame at a time and tells its caller what it is
// about to hold.
//
// The package imports errs, internal/formats/untrusted (errors and the bounded xz reader) and the standard library only.
// Its encoding follows R 4.6.2's src/main/serialize.c and src/main/altclasses.c.
package rds

import (
	"math"
	"time"
)

// Type is the type of an R value the package reads and writes, numbered as R's SEXPTYPE.
type Type uint8

// The types of a [Value].
const (
	Null      Type = 0  // NULL
	Symbol    Type = 1  // a symbol, its name in Value.Name
	Logical   Type = 10 // a logical vector in Value.Ints: 0, 1 or NAInteger
	Integer   Type = 13 // an integer vector in Value.Ints
	Double    Type = 14 // a double vector in Value.Doubles
	Character Type = 16 // a character vector in Value.Strings
	List      Type = 19 // a list (R's generic vector) in Value.Elems
)

// String returns R's name of the type, as typeof() writes it.
func (t Type) String() string {
	switch t {
	case Null:
		return "NULL"
	case Symbol:
		return "symbol"
	case Logical:
		return "logical"
	case Integer:
		return "integer"
	case Double:
		return "double"
	case Character:
		return "character"
	case List:
		return "list"
	}
	return "unknown"
}

// NAInteger is R's NA of an integer or a logical vector.
const NAInteger int32 = math.MinInt32

// A String is one element of a character vector: its text in UTF-8, or NA.
type String struct {
	Text string
	NA   bool
}

// Str is the element with the text s.
func Str(s string) String { return String{Text: s} }

// NA is the missing element of a character vector.
var NA = String{NA: true}

// A Value is an R value of one of the types the package reads and writes.
type Value struct {
	Type    Type
	Ints    []int32   // Logical, Integer
	Doubles []float64 // Double
	Strings []String  // Character
	Elems   []*Value  // List
	Name    string    // Symbol
	// Attrs are the value's attributes in their order; a "class" attribute makes it an object, as in R.
	Attrs []Attr
}

// An Attr is one attribute of a value: its name and its value.
type Attr struct {
	Name  string
	Value *Value
}

// Len is the number of elements of a vector; 0 for NULL and a symbol.
func (v *Value) Len() int {
	switch v.Type {
	case Logical, Integer:
		return len(v.Ints)
	case Double:
		return len(v.Doubles)
	case Character:
		return len(v.Strings)
	case List:
		return len(v.Elems)
	}
	return 0
}

// Attr returns the attribute name, or nil.
func (v *Value) Attr(name string) *Value {
	for _, a := range v.Attrs {
		if a.Name == name {
			return a.Value
		}
	}
	return nil
}

// Inherits reports whether the value's "class" attribute names class, as R's inherits().
func (v *Value) Inherits(class string) bool {
	c := v.Attr("class")
	if c == nil || c.Type != Character {
		return false
	}
	for _, s := range c.Strings {
		if !s.NA && s.Text == class {
			return true
		}
	}
	return false
}

// Strs is a character vector of the texts ss, none NA.
func Strs(ss ...string) *Value {
	v := &Value{Type: Character, Strings: make([]String, len(ss))}
	for i, s := range ss {
		v.Strings[i] = Str(s)
	}
	return v
}

// A Matrix is a character matrix with named rows and columns: an index's PACKAGES.rds holds one, the packages' names as
// row names and the fields as column names (R-CRAN-005).
type Matrix struct {
	Rows []string
	Cols []string
	// Cells are the cells in column order, as R holds them: row r's cell of column c is Cells[c*len(Rows)+r].
	Cells []String
}

// An Archive is the content of a contrib directory's Meta/archive.rds: per package, the files of its archived versions,
// oldest first (R-CRAN-009).
type Archive []ArchivedPackage

// An ArchivedPackage is one element of an [Archive]: a data frame named by the package.
type ArchivedPackage struct {
	Name  string
	Files []ArchivedFile
}

// An ArchivedFile is one row of an [ArchivedPackage]'s data frame, with the columns of file.info that Quader writes
// (Q-CRAN-9).
type ArchivedFile struct {
	// Path is the row name: <pkg>/<pkg>_<ver>.tar.gz, relative to the Archive directory.
	Path string
	// Size is the file's size in bytes (a double in R).
	Size float64
	// Mode is the file's mode, an octmode in R: 0o644 for every file Quader writes.
	Mode int32
	// MTime, CTime and ATime are POSIXct values: seconds since the epoch in UTC, as file.info computes them ([Seconds]).
	MTime, CTime, ATime float64
}

// Seconds is t as R's POSIXct, computed as file.info computes it from a timespec: the seconds plus 1e-9 times the
// nanoseconds.
func Seconds(t time.Time) float64 { return float64(t.Unix()) + 1e-9*float64(t.Nanosecond()) }

// Time is the POSIXct value s as a time in UTC, to the nearest microsecond: R's own printing goes no finer, and a value read
// back from a stream is never exact past it.
func Time(s float64) time.Time {
	sec := math.Floor(s)
	usec := math.Round((s - sec) * 1e6)
	return time.Unix(int64(sec), int64(usec)*1000).UTC()
}
