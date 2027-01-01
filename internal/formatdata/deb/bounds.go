package deb

import (
	"cmp"
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/deb/index"
	"github.com/guided-traffic/quader/internal/formats/deb/rows"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// A local repository stores what its index build can write and its virtual repositories can read (R-DEB-009, Q-DEB-2720). deb_index_sums
// keeps what the files of each architecture add to a suite's component; the writers of deb_coordinates hand their changes to count, and
// the transaction's pre-commit step adds them under the suites' rows and checks what it added to.

// indexKey names the files of one architecture in a component of a suite.
type indexKey struct{ Suite, Component, Architecture string }

// indexSum is what files add to an index: their paragraphs and the bytes of these.
type indexSum struct{ Paragraphs, Bytes int64 }

func (s indexSum) add(o indexSum) indexSum {
	return indexSum{Paragraphs: s.Paragraphs + o.Paragraphs, Bytes: s.Bytes + o.Bytes}
}

// readerBounds are what Quader's readers take of one index of a local member: a virtual's merge reads all of it and shares its set of
// packages between the members, so one member fills at most half of it.
var readerBounds = indexSum{Paragraphs: index.MaxMergedParagraphs / 2, Bytes: maxIndexRead}

// listing is what the indexes of some suites of a local repository list, with the architectures its settings name.
type listing struct {
	sums       map[indexKey]indexSum
	configured []string
}

func newListing() listing {
	return listing{sums: map[indexKey]indexSum{}, configured: index.DefaultArchitectures()}
}

// configure takes the configured architectures of the stored document; one the service did not write leaves the defaults.
func (l *listing) configure(doc []byte) {
	var set []string
	if json.Unmarshal(doc, &set) == nil && set != nil {
		l.configured = set
	}
}

// components and architectures are the numbers a suite's Release lists.
func (l listing) components(suite string) int {
	set := map[string]bool{}
	for k := range l.sums {
		if k.Suite == suite {
			set[k.Component] = true
		}
	}
	return len(set)
}

func (l listing) architectures(suite string) int {
	set := map[string]bool{}
	for _, a := range l.configured {
		set[a] = true
	}
	for k := range l.sums {
		if k.Suite == suite && k.Architecture != index.All {
			set[k.Architecture] = true
		}
	}
	return len(set)
}

// suitesFit refuses a listing that takes one of the suites past the components or the architectures it may have.
func (l listing) suitesFit(suites []string, pointer string) error {
	for _, s := range suites {
		if l.components(s) > maxSuiteComponents {
			return outOfRange(pointer, maxSuiteComponents, "A suite has at most 32 components.")
		}
		if l.architectures(s) > index.MaxArchitectures {
			return outOfRange(pointer, index.MaxArchitectures, "A suite has at most 32 architectures.")
		}
	}
	return nil
}

// indexesFit refuses a listing in which an index that grew passes a bound. The index of an architecture lists its files and those of all, so
// a file of all is held to the bound in every architecture of its component.
func (l listing) indexesFit(grew []indexKey, most indexSum) error {
	for _, k := range grew {
		all := indexKey{k.Suite, k.Component, index.All}
		held := []indexKey{k}
		if k == all {
			for o := range l.sums {
				if o.Suite == k.Suite && o.Component == k.Component && o != all {
					held = append(held, o)
				}
			}
			slices.SortFunc(held, compareKeys)
		}
		for _, h := range held {
			has := l.sums[h]
			if h != all {
				has = has.add(l.sums[all])
			}
			if err := indexFull(h, has, most); err != nil {
				return err
			}
		}
	}
	return nil
}

func compareKeys(a, b indexKey) int {
	return cmp.Or(strings.Compare(a.Suite, b.Suite), strings.Compare(a.Component, b.Component), strings.Compare(a.Architecture, b.Architecture))
}

// indexFull is the 409 of a write that would take an index to has, nil when the readers take it.
func indexFull(k indexKey, has, most indexSum) error {
	bound, limit, what := "", int64(0), ""
	switch {
	case has.Paragraphs > most.Paragraphs:
		bound, limit, what = "paragraphs", most.Paragraphs, thousands(most.Paragraphs)+" packages"
	case has.Bytes > most.Bytes:
		bound, limit, what = "bytes", most.Bytes, thousands(most.Bytes)+" bytes of control data"
	default:
		return nil
	}
	return errs.E(errs.Conflict, errs.CodeDebIndexFull, fmt.Sprintf(
		"The index of %s/%s for %s is full: it would list more than Quader reads of one index (%s). The limit is Quader's own; no setting raises it. "+
			"Nothing was stored. Remove packages the suite no longer needs for good (a file in the trash still counts), or publish into another suite "+
			"or component.", k.Suite, k.Component, k.Architecture, what),
		errs.WithExtension("suite", k.Suite), errs.WithExtension("component", k.Component), errs.WithExtension("architecture", k.Architecture),
		errs.WithExtension("bound", bound), errs.WithExtension("limit", limit))
}

// thousands writes a number with a comma between its groups of three.
func thousands(n int64) string {
	s := fmt.Sprint(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

// indexBytes is what a file adds to an index that lists it: its paragraph and the line that separates it from the next.
func indexBytes(b rows.Binary) (int64, error) {
	p, err := index.Paragraph(rows.IndexEntry{
		Package: b.Package, Version: b.Version, Architecture: b.Architecture, Control: b.Control, Filename: b.Path, Size: b.Size,
		MD5: strings.Repeat("0", 32), SHA256: hex.EncodeToString(b.SHA256[:]), // every MD5 is 32 digits; the item's blob holds the file's
	})
	if err != nil {
		return 0, err
	}
	return int64(len(p)) + 1, nil
}

// pendingSums are the changes a transaction attempt made to the listing, per repository. They rewind with a savepoint (meta.Rewindable),
// so a copy's refused unit adds nothing.
type pendingSums struct {
	repos map[int64]map[indexKey]indexSum
}

type sumsSlot struct{}

// Checkpoint implements meta.Rewindable.
func (p *pendingSums) Checkpoint() func() {
	saved := make(map[int64]map[indexKey]indexSum, len(p.repos))
	for id, m := range p.repos {
		saved[id] = maps.Clone(m)
	}
	return func() { p.repos = saved }
}

// pendingOf is what tx changed in the listing of a repository so far.
func pendingOf(tx meta.Tx, repoID int64) map[indexKey]indexSum {
	if p, _ := tx.Value(sumsSlot{}).(*pendingSums); p != nil {
		return p.repos[repoID]
	}
	return nil
}

// count adds a file's coordinates, or with left takes them, to the sums of the repository: once, in the pre-commit step, under the rows of
// the suites, which the step raised or the transaction created. A file that joins is held to the settings as they stand at the commit; one
// that leaves crosses no bound.
func (g *group) count(tx meta.Tx, repoID int64, architecture string, bytes int64, coordinates []rows.Coordinate, left bool) {
	if len(coordinates) == 0 {
		return
	}
	p, _ := tx.Value(sumsSlot{}).(*pendingSums)
	if p == nil {
		p = &pendingSums{repos: map[int64]map[indexKey]indexSum{}}
		tx.SetValue(sumsSlot{}, p)
	}
	m := p.repos[repoID]
	if m == nil {
		m = map[indexKey]indexSum{}
		p.repos[repoID] = m
		g.raise(tx, repoID, nil, false, func(ctx context.Context, qs *q.Queries, _ map[string]rows.SuiteSeq) error {
			return g.applySums(ctx, qs, repoID, p.repos[repoID])
		})
	}
	one := indexSum{Paragraphs: 1, Bytes: bytes}
	if left {
		one = indexSum{Paragraphs: -1, Bytes: -bytes}
	} else {
		g.raiser().GoesBy(tx, repoID) // applySums holds the suites to deb.architectures
	}
	for _, c := range coordinates {
		k := indexKey{c.Suite, c.Component, architecture}
		m[k] = m[k].add(one)
	}
}

// applySums writes the transaction's changes and refuses one that took a suite or an index past its bounds. A restore's replay repeats
// writes the source took, in an order that may pass the size of an index on the way, and is not held to it.
func (g *group) applySums(ctx context.Context, qs *q.Queries, repoID int64, changes map[indexKey]indexSum) error {
	add, take, grew := splitChanges(changes)
	if len(take) > 0 {
		arg := q.DebTakeIndexSumsParams{RepoID: repoID}
		for _, k := range take {
			arg.Suites, arg.Components, arg.Architectures = append(arg.Suites, k.Suite), append(arg.Components, k.Component), append(arg.Architectures, k.Architecture)
			arg.Paragraphs, arg.Bytes = append(arg.Paragraphs, changes[k].Paragraphs), append(arg.Bytes, changes[k].Bytes)
		}
		if err := qs.DebTakeIndexSums(ctx, arg); err != nil {
			return err
		}
	}
	if len(grew) == 0 {
		return nil
	}
	suites := suitesIn(grew)
	arg := q.DebAddIndexSumsParams{RepoID: repoID, Suites: suites}
	for _, k := range add {
		arg.AddSuites, arg.AddComponents = append(arg.AddSuites, k.Suite), append(arg.AddComponents, k.Component)
		arg.AddArchitectures = append(arg.AddArchitectures, k.Architecture)
		arg.AddParagraphs, arg.AddBytes = append(arg.AddParagraphs, changes[k].Paragraphs), append(arg.AddBytes, changes[k].Bytes)
	}
	rs, err := qs.DebAddIndexSums(ctx, arg)
	if err != nil {
		return err
	}
	l := newListing()
	for _, r := range rs {
		l.sums[indexKey{r.Suite, r.Component, r.Architecture}] = indexSum{Paragraphs: r.Paragraphs, Bytes: r.Bytes}
		l.configure(r.Configured)
	}
	if err := l.suitesFit(suites, "/coordinates"); err != nil || g.o.Replay {
		return err
	}
	return l.indexesFit(grew, readerBounds)
}

// splitChanges orders a transaction's changes: those to add, those that take something from an index, which a row must exist for, and
// the indexes that hold more afterwards.
func splitChanges(changes map[indexKey]indexSum) (add, take, grew []indexKey) {
	for _, k := range slices.SortedFunc(maps.Keys(changes), compareKeys) {
		d := changes[k]
		if d.Paragraphs > 0 || d.Bytes > 0 {
			grew = append(grew, k)
		}
		switch {
		case d.Paragraphs < 0 || d.Bytes < 0:
			take = append(take, k)
		case d != indexSum{}:
			add = append(add, k)
		}
	}
	return add, take, grew
}

func suitesIn(keys []indexKey) []string {
	var out []string
	for _, k := range keys {
		if !slices.Contains(out, k.Suite) {
			out = append(out, k.Suite)
		}
	}
	return out
}

// listingOf reads what the suites of a local repository list, without a lock.
func listingOf(ctx context.Context, qs *q.Queries, repoID int64, suites []string) (listing, error) {
	l := newListing()
	docs, err := qs.DebConfiguredArchitectures(ctx, repoID)
	if err != nil {
		return l, err
	}
	for _, d := range docs {
		l.configure(d)
	}
	rs, err := qs.DebIndexSums(ctx, q.DebIndexSumsParams{RepoID: repoID, Suites: suites})
	for _, r := range rs {
		l.sums[indexKey{r.Suite, r.Component, r.Architecture}] = indexSum{Paragraphs: r.Paragraphs, Bytes: r.Bytes}
	}
	return l, err
}

// IndexTakes implements the port: the refusals of the pre-commit step before anything is stored, without a lock. In a transaction it
// counts what the transaction added already.
func (s localStore) IndexTakes(ctx context.Context, tx meta.Tx, b rows.Binary) error {
	if len(b.Coordinates) == 0 {
		return nil
	}
	bytes, err := indexBytes(b)
	if err != nil {
		return err
	}
	return s.readTx(ctx, tx, func(tx meta.Tx, qs *q.Queries) error {
		suites := suitesOf(b.Coordinates)
		l, err := listingOf(ctx, qs, b.RepoID, suites)
		if err != nil {
			return err
		}
		for k, d := range pendingOf(tx, b.RepoID) {
			if l.sums[k] = l.sums[k].add(d); l.sums[k].Paragraphs <= 0 {
				delete(l.sums, k)
			}
		}
		var grew []indexKey
		for _, c := range b.Coordinates {
			k := indexKey{c.Suite, c.Component, b.Architecture}
			l.sums[k] = l.sums[k].add(indexSum{Paragraphs: 1, Bytes: bytes})
			grew = append(grew, k)
		}
		if err := l.suitesFit(suites, "/coordinates"); err != nil {
			return err
		}
		return l.indexesFit(grew, readerBounds)
	})
}

// IndexSettingsChanged raises every suite of a local repository whose settings give other indexes from now on, in tx, so the next build
// publishes them (R-DEB-008), and refuses architectures that a suite cannot list beside those of its files (R-DEB-009).
func (s localStore) IndexSettingsChanged(ctx context.Context, tx meta.Tx, repoID int64) error {
	qs, err := txQueries(tx)
	if err != nil {
		return err
	}
	list, err := qs.DebSuitesOf(ctx, repoID)
	if err != nil || len(list) == 0 {
		return err
	}
	var suites, listed []string
	for _, x := range list {
		suites = append(suites, x.Suite)
		if x.Listed {
			listed = append(listed, x.Suite)
		}
	}
	s.raise(tx, repoID, listed, len(listed) > 0, func(ctx context.Context, qs *q.Queries, _ map[string]rows.SuiteSeq) error {
		l, err := listingOf(ctx, qs, repoID, suites)
		if err != nil {
			return err
		}
		return l.suitesFit(suites, "/deb/architectures")
	})
	return nil
}
