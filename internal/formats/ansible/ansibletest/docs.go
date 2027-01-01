package ansibletest

import (
	"context"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/ansible/rows"
	"github.com/guided-traffic/quader/internal/textfold"
)

// The twin of the documentation group of the data port (R-ANS-033 to R-ANS-036). It keeps the sets as they were put and answers the
// reads with the rules of the PostgreSQL store that a handler can tell apart: the states, a queued row that is older than an hour counting
// as none, an upstream_error older than an hour due for a retry, the tree in type and name order with the counts before the query, and the match of a term against the name (a substring) or
// the search text (a prefix of a word).

// queuedFetchLife is how long a queued fetch row counts, and how long an upstream_error holds before a retry (R-ANS-033, R-ANS-042).
const queuedFetchLife = time.Hour

type docRow struct {
	set   rows.DocSet
	built time.Time
}

type fetchRow struct {
	state, reason string
	at            time.Time
}

// DocsFillJob is one job ansible-docs-fill the twin was asked to queue.
type DocsFillJob struct {
	RepoID        int64
	Name, Version string
}

func (s *Store) docInit() {
	if s.docs == nil {
		s.docs, s.fetches = map[key]docRow{}, map[key]fetchRow{}
	}
}

func (s *Store) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// PutDocs stores the set and deletes the fetch row of the version.
func (s *Store) PutDocs(_ context.Context, _ formats.Tx, repoID int64, name, version string, d rows.DocSet) error {
	defer s.lock()()
	s.docInit()
	k := key{repoID, name, version}
	s.docs[k] = docRow{set: d, built: s.now()}
	delete(s.fetches, k)
	return nil
}

// RemoveDocs deletes the rows of a version.
func (s *Store) RemoveDocs(_ context.Context, _ formats.Tx, repoID int64, name, version string) error {
	defer s.lock()()
	s.docInit()
	k := key{repoID, name, version}
	delete(s.docs, k)
	delete(s.fetches, k)
	return nil
}

// SetDocFetch records the fetch row of a version.
func (s *Store) SetDocFetch(_ context.Context, _ formats.Tx, repoID int64, name, version, state, reason string) error {
	defer s.lock()()
	s.docInit()
	s.fetches[key{repoID, name, version}] = fetchRow{state: state, reason: reason, at: s.now()}
	return nil
}

// EnqueueDocsFill records the queued fetch row and the job, unless the version already has a queued one.
func (s *Store) EnqueueDocsFill(_ context.Context, _ formats.Tx, repoID int64, name, version string) error {
	defer s.lock()()
	s.docInit()
	k := key{repoID, name, version}
	if f, ok := s.fetches[k]; ok && f.state == rows.DocFetchQueued && s.now().Sub(f.at) < queuedFetchLife {
		return nil
	}
	s.fetches[k] = fetchRow{state: rows.DocFetchQueued, at: s.now()}
	s.DocsJobs = append(s.DocsJobs, DocsFillJob{RepoID: repoID, Name: name, Version: version})
	return nil
}

func (s *Store) docState(k key) rows.DocState {
	if r, ok := s.docs[k]; ok && !none(r.set) {
		return rows.DocState{
			State: rows.DocAvailable, Source: r.set.Source, Entries: len(r.set.Entries), Truncated: r.set.Truncated, BuiltAt: r.built,
		}
	}
	f, ok := s.fetches[k]
	switch {
	case !ok:
	case f.state == rows.DocFetchQueued && s.now().Sub(f.at) < queuedFetchLife:
		return rows.DocState{State: rows.DocPending}
	case f.state == rows.DocFetchUnavailable:
		return rows.DocState{
			State: rows.DocUnavailable, Reason: f.reason,
			RetryDue: f.reason == rows.DocReasonUpstreamError && s.now().Sub(f.at) >= queuedFetchLife,
		}
	case f.state == rows.DocFetchNone && s.now().Sub(f.at) < queuedFetchLife:
		return rows.DocState{State: rows.DocNone, NoneKnown: true}
	}
	return rows.DocState{State: rows.DocNone}
}

// DocState reads the state of a version.
func (s *Store) DocState(_ context.Context, repoID int64, name, version string) (rows.DocState, error) {
	defer s.lock()()
	s.docInit()
	return s.docState(key{repoID, name, version}), nil
}

// DocTree reads the tree: the entries in type and name order, those that match q, and the counts before q.
func (s *Store) DocTree(_ context.Context, repoID int64, name, version string, q *rows.DocQuery) (rows.DocTree, error) {
	defer s.lock()()
	s.docInit()
	k := key{repoID, name, version}
	t := rows.DocTree{State: s.docState(k), Counts: map[string]int{}}
	r, ok := s.docs[k]
	if !ok {
		return t, nil
	}
	t.Warnings = append(t.Warnings, r.set.Warnings...)
	entries := append([]rows.DocEntry(nil), r.set.Entries...)
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].Type != entries[j].Type {
			return entries[i].Type < entries[j].Type
		}
		return entries[i].Name < entries[j].Name
	})
	t.CountBeforeQuery = len(entries)
	for _, e := range entries {
		t.Counts[e.Type]++
		if q == nil || matchEntry(e, q.Terms) {
			t.Entries = append(t.Entries, rows.DocEntryHead{Type: e.Type, Name: e.Name, ShortDescription: e.ShortDescription, HasDocs: e.HasDocs})
		}
	}
	for _, f := range docFiles(r.set) {
		if title := rows.DocFileTitle(f); q == nil || matchTerms(title, "", q.Terms) {
			t.Files = append(t.Files, rows.DocFileHead{Name: f.Name, Title: title})
		}
	}
	return t, nil
}

// docFiles lists the README first, then the files of docs/ in name order.
func docFiles(d rows.DocSet) []rows.DocFile {
	var out []rows.DocFile
	if d.Readme != nil {
		out = append(out, *d.Readme)
	}
	files := append([]rows.DocFile(nil), d.Files...)
	sort.Slice(files, func(i, j int) bool { return files[i].Name < files[j].Name })
	return append(out, files...)
}

func matchEntry(e rows.DocEntry, terms []string) bool { return matchTerms(e.Name, e.SearchText, terms) }

// matchTerms is the rule of R-ANS-036: every term is a part of the name in any case, or every one of its words begins a word of the
// search text.
func matchTerms(name, search string, terms []string) bool {
	held := textfold.Words(search)
	begins := func(w string) bool {
		return slices.ContainsFunc(held, func(h string) bool { return strings.HasPrefix(h, w) })
	}
	folded := textfold.Fold(name)
	for _, term := range terms {
		words := textfold.Words(term)
		if !strings.Contains(folded, textfold.Fold(term)) && (len(words) == 0 || slices.ContainsFunc(words, func(w string) bool { return !begins(w) })) {
			return false
		}
	}
	return true
}

// DocEntry reads one entry.
func (s *Store) DocEntry(_ context.Context, repoID int64, name, version, typ, entry string) (rows.DocEntry, bool, error) {
	defer s.lock()()
	s.docInit()
	for _, e := range s.docs[key{repoID, name, version}].set.Entries {
		if e.Type == typ && e.Name == entry {
			return e, true, nil
		}
	}
	return rows.DocEntry{}, false, nil
}

// DocFile reads the README or a file of docs/.
func (s *Store) DocFile(_ context.Context, repoID int64, name, version, file string) (rows.DocFile, bool, error) {
	defer s.lock()()
	s.docInit()
	for _, f := range docFiles(s.docs[key{repoID, name, version}].set) {
		if f.Name == file {
			return f, true, nil
		}
	}
	return rows.DocFile{}, false, nil
}

// DocSet reads the whole set.
func (s *Store) DocSet(_ context.Context, repoID int64, name, version string) (rows.DocSet, bool, error) {
	defer s.lock()()
	s.docInit()
	r, ok := s.docs[key{repoID, name, version}]
	if !ok || none(r.set) {
		return rows.DocSet{}, false, nil
	}
	return r.set, true, nil
}

// none reports whether a stored set records only that the archive yields no documentation, which reads as none, as the store's does
// (Q-ANS-167).
func none(d rows.DocSet) bool { return d.Source == rows.DocSourceGenerated && d.Empty() }

// StoredDocs returns the set stored for a version as it was put, an empty one included, for a test that checks what was recorded.
func (s *Store) StoredDocs(repoID int64, name, version string) (rows.DocSet, bool) {
	defer s.lock()()
	s.docInit()
	r, ok := s.docs[key{repoID, name, version}]
	return r.set, ok
}

// RebuildDocs does nothing: the reindex is tested against PostgreSQL.
func (s *Store) RebuildDocs(context.Context, int64, rows.ArchiveReader, string) (string, bool, error) {
	return "", true, nil
}

// RebuildRemoteDocs does nothing, for the same reason.
func (s *Store) RebuildRemoteDocs(context.Context, int64, string) (string, bool, error) {
	return "", true, nil
}

// changelogKey is the key of [Store.Changelogs]: "<repository id>/<name>/<version>".
func changelogKey(repoID int64, name, version string) string {
	return strconv.FormatInt(repoID, 10) + "/" + name + "/" + version
}

// PutArchiveTexts records the changelog of a version, nil for none (R-ANS-053), its fragments (R-ANS-063) and the argument specs of its
// roles (R-ANS-052).
func (s *Store) PutArchiveTexts(_ context.Context, _ formats.Tx, repoID int64, name, version string, t rows.ArchiveTexts) error {
	defer s.lock()()
	if s.Fragments == nil {
		s.Fragments = map[string][]rows.DocFragment{}
	}
	s.Fragments[changelogKey(repoID, name, version)] = append([]rows.DocFragment(nil), t.Fragments...)
	if s.RoleSpecs == nil {
		s.RoleSpecs = map[string][]rows.RoleSpecs{}
	}
	s.RoleSpecs[changelogKey(repoID, name, version)] = append([]rows.RoleSpecs(nil), t.Roles...)
	c := t.Changelog
	if s.Changelogs == nil {
		s.Changelogs = map[string]*rows.DocChangelog{}
	}
	if c != nil {
		cp := *c
		c = &cp
	}
	s.Changelogs[changelogKey(repoID, name, version)] = c
	return nil
}

// ChangelogHead reads the changelog of a version without its body (R-ANS-036, Q-API-263).
func (s *Store) ChangelogHead(_ context.Context, repoID int64, name, version string) (rows.DocChangelog, bool, error) {
	defer s.lock()()
	c := s.Changelogs[changelogKey(repoID, name, version)]
	if c == nil {
		return rows.DocChangelog{}, false, nil
	}
	head := *c
	head.Body = ""
	return head, true, nil
}

// DocChangelog reads the changelog of a version.
func (s *Store) DocChangelog(_ context.Context, repoID int64, name, version string) (rows.DocChangelog, bool, error) {
	defer s.lock()()
	if c := s.Changelogs[changelogKey(repoID, name, version)]; c != nil {
		return *c, true, nil
	}
	return rows.DocChangelog{}, false, nil
}

// DocFragments reads the fragments of the names, every one for nil.
func (s *Store) DocFragments(_ context.Context, repoID int64, name, version string, names []string) ([]rows.DocFragment, error) {
	defer s.lock()()
	var out []rows.DocFragment
	for _, f := range s.Fragments[changelogKey(repoID, name, version)] {
		if names == nil || slices.Contains(names, f.Name) {
			out = append(out, f)
		}
	}
	return out, nil
}

// FragmentHolders lists the versions of a collection in the repositories, the highest of each first.
func (s *Store) FragmentHolders(_ context.Context, repoIDs []int64, name string) ([]rows.DocVersionKey, error) {
	defer s.lock()()
	var out []rows.DocVersionKey
	for _, id := range repoIDs {
		for _, v := range s.sorted(id, name) {
			out = append(out, rows.DocVersionKey{RepoID: id, Name: name, Version: v.Version})
		}
	}
	return out, nil
}

// Requirement is what a version declares it needs of another collection.
func (s *Store) Requirement(_ context.Context, repoID int64, name, ver, collection string) (string, error) {
	defer s.lock()()
	return s.versions[key{repoID, name, ver}].Dependencies[collection], nil
}

// SearchDocs finds nothing: the search across collections is tested against PostgreSQL (R-ANS-058).
func (s *Store) SearchDocs(context.Context, rows.DocSearch) ([]rows.DocHit, error) { return nil, nil }

// DocCandidates finds nothing: the search across collections is tested against PostgreSQL (R-ANS-058).
func (s *Store) DocCandidates(context.Context, []int64, string, []string, int) ([]rows.DocVersionKey, error) {
	return nil, nil
}
