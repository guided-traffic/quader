// Package marks keeps the marks of versions and packages in the revocation journal (docs/spec/ha-and-helm.md R-HA-054, Q-HA-63450): an
// unlist, a yank, a retirement, a retraction, a discontinuation, a deprecation, and the undoing of each. Every one is the audit event
// package.metadata_changed, so there is one entry and one replay handler; what a mark holds and how it is written is each format's part.
//
//	the format's store, in the act's transaction          a restore's replay, per entry
//	  EncodeVersion / Encode ─▶ audit.Event.Journal ─▶ …  ─▶ replay (replay.go): the checks every act shares, in order
//	                                                         └▶ the format's Decode, then its Apply
//
// The data ports of the formats import it and register their part with [Register] in an init; it knows no format.
package marks

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/journal"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// The bounds of an entry's texts, in characters, checked before any statement. MaxReason and MaxMessage are those of the operations
// (formats.MaxYankReason, formats.MaxDeprecationMessage; api-and-ui.md R-API-085).
const (
	MaxReason  = 512
	MaxMessage = 1024
	maxText    = 512
	// MaxFiles is the most files one entry names; an act on more is written in several (RubyGems' yank).
	MaxFiles = audit.MaxArrayItems
)

// File is a file the act was about: its SHA-256 and, in a format whose acts take single files of a version, its name there.
type File struct {
	Name   string `json:"name,omitempty"`
	SHA256 string `json:"sha256"`
}

// Entry is the journal entry of one act. An act on a version names Version and the files it was about; one on a whole package names
// neither. Mark is the format's part, absent for an act that undoes one.
type Entry struct {
	Format     string `json:"format"`
	Repository int64  `json:"repository"`
	// Package and Version are the names of the generic rows (packages.name, package_versions.version).
	Package string          `json:"package"`
	Version string          `json:"version,omitempty"`
	Files   []File          `json:"files,omitempty"`
	Change  string          `json:"change"`
	Mark    json.RawMessage `json:"mark,omitempty"`
}

// Target is what an act is repeated on: the entry, whose checks passed, and the rows the replay found under the package's lock. For an act
// on a version Entry.Files holds only the files the version has live.
type Target struct {
	Tx    meta.Tx
	Q     *q.Queries
	Entry Entry
	// VersionID and Attributes are the live version's, zero for an act on a package.
	VersionID  int64
	Attributes []byte
	display    string // the version as its acts' audit events name it
}

// Apply repeats an act on the format's rows: Applied, AlreadyInEffect for a target that is as the act left it, SubjectUnknown for one the
// format does not hold so. The replay raises the package's revision itself.
type Apply func(ctx context.Context, t Target) (journal.Outcome, error)

// Decode reads the format's part of an entry. The text says why the replay cannot act on it, "" for a usable one; it runs no statement
// and refuses what the operation refuses.
type Decode func(e Entry) (Apply, string)

var reg = struct {
	mu sync.RWMutex
	by map[string]Decode
}{by: map[string]Decode{}}

// Register adds a format's part. A format registered twice is a programming error and panics.
func Register(format string, d Decode) {
	reg.mu.Lock()
	defer reg.mu.Unlock()
	if _, dup := reg.by[format]; dup || format == "" || d == nil {
		panic(fmt.Sprintf("marks: Register(%q) needs a format that is not registered and its Decode", format))
	}
	reg.by[format] = d
}

// Registered reports whether a format's marks are repeated by this package.
func Registered(format string) bool { return decoderOf(format) != nil }

func decoderOf(format string) Decode {
	reg.mu.RLock()
	defer reg.mu.RUnlock()
	return reg.by[format]
}

// Encode is the entry of an act, with the format's mark, nil for an act that undoes one.
func Encode(e Entry, mark any) (json.RawMessage, error) {
	if mark != nil {
		raw, err := json.Marshal(mark)
		if err != nil {
			return nil, err
		}
		e.Mark = raw
	}
	return json.Marshal(e)
}

// EncodeVersion is the entry of an act on a live version, with the digest of the version's file. A version without a live file gets no
// entry (nil): no replay could find it.
func EncodeVersion(ctx context.Context, qs *q.Queries, e Entry, mark any) (json.RawMessage, error) {
	sums, err := qs.MarksDigest(ctx, q.MarksDigestParams{RepoID: e.Repository, Name: e.Package, Version: e.Version})
	if err != nil || len(sums) == 0 {
		return nil, err
	}
	e.Files = []File{{SHA256: hex.EncodeToString(sums[0])}}
	return Encode(e, mark)
}

var sha256Hex = regexp.MustCompile(`^[0-9a-f]{64}$`)

// decode reads an entry and its format's part; the text says why it is no entry the replay can act on.
func decode(raw json.RawMessage) (Entry, Apply, string) {
	var e Entry
	if Strict(raw, &e) != nil {
		return e, nil, "the entry is not the entry of a mark"
	}
	if why := e.check(); why != "" {
		return e, nil, why
	}
	d := decoderOf(e.Format)
	if d == nil {
		return e, nil, "no format of this name repeats a mark"
	}
	apply, why := d(e)
	return e, apply, why
}

// check says why the members every format shares make no usable entry.
func (e Entry) check() string {
	switch {
	case e.Repository <= 0 || e.Package == "" || !Text(e.Package, maxText) || !Text(e.Version, maxText):
		return "the entry is incomplete"
	case (e.Version == "") != (len(e.Files) == 0):
		return "the entry names a version without its files, or files without a version"
	case len(e.Files) > MaxFiles:
		return "the entry names too many files"
	case slices.ContainsFunc(e.Files, func(f File) bool { return !sha256Hex.MatchString(f.SHA256) || !Text(f.Name, maxText) }):
		return "the entry names a file by no SHA-256"
	}
	return ""
}

// Strict decodes one JSON value into v and refuses an unknown member and anything after the value.
func Strict(raw []byte, v any) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if err := d.Decode(v); err != nil {
		return err
	}
	if _, err := d.Token(); !errors.Is(err, io.EOF) {
		return errors.New("marks: data after the value")
	}
	return nil
}

// Text reports whether s is a text a row can hold, of at most n characters.
func Text(s string, n int) bool {
	return utf8.ValidString(s) && utf8.RuneCountInString(s) <= n && !strings.ContainsRune(s, 0)
}

// The texts of a refused part.
const (
	NoChange = "the entry names no change of the format"
	NoMark   = "the entry holds no mark the format could have written"
)

// Act reads the format's part of an entry about a version (ofVersion) or a package: set and undo are the changes of the act and of its
// undoing. It reports whether the entry sets the mark, whose members it decodes into mark, or undoes it, which carries none. A mark
// without members may be left out.
func (e Entry) Act(ofVersion bool, set, undo string, mark any) (sets bool, why string) {
	switch {
	case ofVersion != (e.Version != ""), e.Change != set && e.Change != undo:
		return false, NoChange
	case e.Change == undo:
		if len(e.Mark) > 0 {
			return false, NoMark
		}
		return false, ""
	case len(e.Mark) > 0 && Strict(e.Mark, mark) != nil:
		return false, NoMark
	}
	return true, ""
}

// changes are the change of the entry and the one that undoes it, or that it undoes: the acts of which the last decides.
func (e Entry) changes() []string {
	for _, pair := range [][]string{
		{audit.ChangeYank, audit.ChangeUnyank}, {audit.ChangeUnlist, audit.ChangeRelist}, {audit.ChangeDeprecate, audit.ChangeUndeprecate},
	} {
		if slices.Contains(pair, e.Change) {
			return pair
		}
	}
	return nil
}

// OneFile reports whether the entry names one file and no name for it: the entry of a format whose acts take a version whole.
func (e Entry) OneFile() bool { return len(e.Files) == 1 && e.Files[0].Name == "" }

// Yank is the mark of a yank or a retraction: its reason, "" for none.
type Yank struct {
	Reason string `json:"reason,omitempty"`
}

// ReadYank reads the part of an entry that yanks or unyanks a version.
func ReadYank(e Entry) (yanked bool, y Yank, why string) {
	yanked, why = e.Act(true, audit.ChangeYank, audit.ChangeUnyank, &y)
	if why == "" && !Text(y.Reason, MaxReason) {
		why = NoMark
	}
	return yanked, y, why
}

// YankEntry is the change and the mark of a yank, or of its undoing.
func YankEntry(yanked bool, reason string) (change string, mark any) {
	if !yanked {
		return audit.ChangeUnyank, nil
	}
	return audit.ChangeYank, Yank{Reason: reason}
}

// Outcome is Applied for a changed row and AlreadyInEffect for one that was not.
func Outcome(changed bool) journal.Outcome {
	if changed {
		return journal.Applied
	}
	return journal.AlreadyInEffect
}
