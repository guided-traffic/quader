package items

import (
	"context"
	"encoding/hex"
	"path"
	"strconv"
	"time"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/textfold"
)

// The search of files (api-and-ui.md R-API-028): the live files of the repositories a caller reads whole or in part, narrowed by the
// filters, a page at a time by keyset. A name is matched on the ladder of textfold.Match and the page is ranked by it: the rungs are
// read one after the other (SearchFilesByName for exact and prefix, word start, part, then SearchFilesSimilar), each in the order of
// the folded name, so a rung that fills the page leaves the ones below it unread and every statement can stop at the page. A file of
// a repository the caller reads in part is decided by the caller's visibility (the Files listing's rule, internal/files), and a page
// reads at most searchScanLimit rows, so a page may hold fewer hits than its limit and still carry a cursor (as a folder's listing).

// NameFold is the folded name of a file at a canonical path: the last segment, folded (textfold.Fold, Q-HA-511). The writer stores it
// in items.name_fold and the fill writes it for the rows stored without it.
func NameFold(p string) string { return textfold.Fold(path.Base(p)) }

// FillFolds is the fill of TextFolds for the files (ha-and-helm.md Q-HA-511): it writes the folded name of at most limit files stored
// without it and returns how many it wrote.
func FillFolds(ctx context.Context, tx meta.Tx, limit int) (int, error) {
	qs, err := queries(tx)
	if err != nil {
		return 0, err
	}
	rows, err := qs.ItemNameFoldsPending(ctx, int32(min(limit, 1<<30))) //nolint:gosec // bounded above
	if err != nil || len(rows) == 0 {
		return 0, err
	}
	p := q.SetItemNameFoldsParams{Ids: make([]int64, len(rows)), NameFolds: make([]string, len(rows))}
	for i, r := range rows {
		p.Ids[i], p.NameFolds[i] = r.ID, NameFold(r.Path)
	}
	return len(rows), qs.SetItemNameFolds(ctx, p)
}

// SearchSort is the order of a search.
type SearchSort int

// The orders of a search.
const (
	// SortRelevance is the ladder's order: exact and prefix, word start, part, similar; within a rung by folded name (similar: the
	// most similar first). Without a text it is SortName.
	SortRelevance SearchSort = iota
	// SortName is the order of the folded name, every rung together.
	SortName
	// SortModified is the order of the last change; Desc is newest first.
	SortModified
)

// Checksum is a checksum a search asks for: Kind is sha256, sha1, md5 or sha512, Hex its lower-case hexadecimal digits.
type Checksum struct {
	Kind, Hex string
}

// SearchQuery is a search after its parameters were checked (internal/api/v1).
type SearchQuery struct {
	// Repos are the ids of the repositories searched; Whole holds those whose every file the caller reads, every other one is
	// decided per row by the visibility.
	Repos []int64
	Whole map[int64]bool
	// Text is the folded name text, "" for none.
	Text     string
	Checksum Checksum
	// PathLow and PathHigh bound the paths that start with the glob's literal start ("" no bound), PathRegexp is the glob as an
	// anchored regular expression and GlobLike a LIKE pattern of the folded name from its last segment, each "" for none.
	PathLow, PathHigh, PathRegexp, GlobLike string
	// The date filters, nil for none: [From, To).
	CreatedFrom, CreatedTo, ModifiedFrom, ModifiedTo, DownloadedFrom, DownloadedTo *time.Time
	// NotDownloadedSince keeps the files never downloaded or last downloaded before it.
	NotDownloadedSince *time.Time
	Sort               SearchSort
	Desc               bool
	// After are the keys of the cursor of the previous page, nil on the first.
	After []string
	Limit int
}

// Hit is a file a search found.
type Hit struct {
	ID, RepoID int64
	Path, Name string
	NameFold   string
	Size       int64
	MediaType  string
	CreatedAt  time.Time
	ModifiedAt time.Time
	// SHA256 is the hexadecimal digest of the content.
	SHA256    string
	VersionID int64
	// Generated says that Quader wrote the file, which carries no malware state (R-MAL-001).
	Generated bool
	// Match is the rung the name matched on, MatchNone without a text.
	Match textfold.Match
	// score is the similarity of a hit of the last rung, the key of its order.
	score float32
	step  int
}

// SearchPage is a page of a search: the hits, and the keys of the next page's cursor, nil on the last page. More says that a hit the
// caller sees was left out of the page; a page that the scan limit ended carries a cursor without it.
type SearchPage struct {
	Hits []Hit
	Next []string
	More bool
}

// HitVisibility says which hits of repositories the caller reads in part it may see, one bool per hit, in order.
type HitVisibility func(ctx context.Context, hits []Hit) ([]bool, error)

// searchScanLimit bounds the rows one page of a search reads while it skips hits the caller may not see.
const searchScanLimit = 10_000

// searchSealScope is the folder a search's hidden position is sealed for: no path is empty with a NUL, so no listing shares it.
const searchSealScope = "\x00search"

// searchStep is one statement of a search's order: a rung of the ladder by name, the similar rung, or the order of the time.
type searchStep struct {
	tier    int32
	similar bool
	byTime  bool
}

// steps are the statements of the query's order, in order.
func (sq SearchQuery) steps() []searchStep {
	anyTier := int32(0)
	if sq.Text != "" {
		anyTier = 9
	}
	switch {
	case sq.Sort == SortModified:
		return []searchStep{{tier: anyTier, byTime: true}}
	case sq.Text == "" || sq.Sort == SortName:
		return []searchStep{{tier: anyTier}}
	}
	out := []searchStep{{tier: 1}, {tier: 2}}
	n := utf8.RuneCountInString(sq.Text)
	if n >= textfold.MinPart {
		out = append(out, searchStep{tier: 3})
	}
	if n >= textfold.MinSimilar {
		out = append(out, searchStep{similar: true})
	}
	return out
}

// searchPos is a position in a step: the keys of its order of the last row read.
type searchPos struct {
	score float32
	name  string
	id    int64
	time  time.Time
}

func invalidSearchCursor() error {
	return errs.E(errs.Invalid, errs.CodeInvalidCursor, "The cursor is not valid for this request. Start the search again without a cursor.")
}

// Search reads a page of the query: at most sq.Limit hits and the cursor of the next page.
func (s *Store) Search(ctx context.Context, sq SearchQuery, visible HitVisibility) (SearchPage, error) {
	steps := sq.steps()
	want := sq.Limit + 1
	var page SearchPage
	err := s.read(ctx, func(qs *q.Queries) error {
		if err := qs.FileSearchSettings(ctx, textfold.SimilarityThreshold); err != nil {
			return err
		}
		start, pos, err := s.searchStart(ctx, qs, sq, steps)
		if err != nil {
			return err
		}
		r := searchRun{s: s, qs: qs, sq: sq, steps: steps, visible: visible, want: want}
		page, err = r.run(ctx, start, pos)
		return err
	})
	return page, err
}

// searchRun is the state of one page.
type searchRun struct {
	s       *Store
	qs      *q.Queries
	sq      SearchQuery
	steps   []searchStep
	visible HitVisibility
	want    int
	hits    []Hit
	scanned int
}

// run reads the steps from start, the first after pos, until the page is full, the steps end or the scan limit is reached.
func (r *searchRun) run(ctx context.Context, start int, pos *searchPos) (SearchPage, error) {
	chunk := min(r.want, maxChunk)
	var last *Hit
	lastVisible := false
	resume := len(r.steps)
	for si := start; si < len(r.steps); si++ {
		resume = si
		for {
			rows, err := r.fetch(ctx, r.steps[si], pos, int32(chunk)) //nolint:gosec // at most maxChunk
			if err != nil {
				return SearchPage{}, err
			}
			r.scanned += len(rows)
			if len(rows) > 0 {
				h := rows[len(rows)-1]
				last, pos = &h, &searchPos{score: h.score, name: h.NameFold, id: h.ID, time: h.ModifiedAt}
			}
			ok, err := r.decide(ctx, rows)
			if err != nil {
				return SearchPage{}, err
			}
			for i, h := range rows {
				if ok[i] && len(r.hits) < r.want {
					r.hits = append(r.hits, h)
				}
			}
			if len(rows) > 0 {
				lastVisible = ok[len(rows)-1]
			}
			if len(rows) < chunk {
				resume, pos, last = si+1, nil, nil
				break
			}
			if len(r.hits) >= r.want || r.scanned >= searchScanLimit {
				return r.page(resume, last, lastVisible), nil
			}
			chunk = min(chunk*2, maxChunk) // the caller sees little of what matches: read more per statement
		}
		if len(r.hits) >= r.want || r.scanned >= searchScanLimit {
			break
		}
	}
	return r.page(resume, last, lastVisible), nil
}

// page cuts the hits to the limit and makes the next cursor: after the page's last hit when a hit was left over, else, when the scan
// limit ended the page before the steps ended, at the last row read (sealed when the caller may not see it) or at the start of the
// next step.
func (r *searchRun) page(resume int, last *Hit, lastVisible bool) SearchPage {
	out := SearchPage{Hits: r.hits}
	switch {
	case len(r.hits) > r.sq.Limit:
		out.Hits = r.hits[:r.sq.Limit]
		out.Next, out.More = visibleKeys(out.Hits[len(out.Hits)-1]), true
	case resume >= len(r.steps):
	case last == nil:
		out.Next = []string{"s", strconv.Itoa(resume)}
	case lastVisible:
		out.Next = visibleKeys(*last)
	default:
		out.Next = []string{"h", strconv.Itoa(last.step), sealPosition(r.s.cursors, 0, searchSealScope, last.ID)}
	}
	if out.Hits == nil {
		out.Hits = []Hit{}
	}
	return out
}

// visibleKeys are the cursor keys after a hit the caller sees: its step and the keys of the step's order.
func visibleKeys(h Hit) []string {
	return []string{
		"v", strconv.Itoa(h.step), strconv.FormatFloat(float64(h.score), 'g', -1, 32), h.NameFold, strconv.FormatInt(h.ID, 10),
		h.ModifiedAt.UTC().Format(time.RFC3339Nano),
	}
}

// searchStart reads the cursor: the step to begin with and the position in it, nil to begin the step at its start.
func (s *Store) searchStart(ctx context.Context, qs *q.Queries, sq SearchQuery, steps []searchStep) (int, *searchPos, error) {
	k := sq.After
	if len(k) == 0 {
		return 0, nil, nil
	}
	if len(k) < 2 {
		return 0, nil, invalidSearchCursor()
	}
	step, err := strconv.Atoi(k[1])
	if err != nil || step < 0 || step >= len(steps) {
		return 0, nil, invalidSearchCursor()
	}
	switch {
	case k[0] == "s" && len(k) == 2:
		return step, nil, nil
	case k[0] == "v" && len(k) == 6:
		score, err1 := strconv.ParseFloat(k[2], 32)
		id, err2 := strconv.ParseInt(k[4], 10, 64)
		t, err3 := time.Parse(time.RFC3339Nano, k[5])
		if err1 != nil || err2 != nil || err3 != nil {
			return 0, nil, invalidSearchCursor()
		}
		return step, &searchPos{score: float32(score), name: k[3], id: id, time: t}, nil
	case k[0] == "h" && len(k) == 3:
		seal, ok := cutHidden(k[2])
		if !ok {
			return 0, nil, invalidSearchCursor()
		}
		id, ok := openPosition(s.cursors, 0, searchSealScope, seal)
		if !ok {
			return 0, nil, invalidSearchCursor()
		}
		rows, err := qs.SearchFilePosition(ctx, q.SearchFilePositionParams{NameText: sq.Text, ID: id})
		if err != nil {
			return 0, nil, err
		}
		if len(rows) != 1 {
			return 0, nil, invalidSearchCursor()
		}
		return step, &searchPos{score: rows[0].Score, name: rows[0].NameFold, id: id, time: rows[0].ModifiedAt.Time}, nil
	}
	return 0, nil, invalidSearchCursor()
}

// cutHidden is the sealed part of a hidden position.
func cutHidden(s string) (string, bool) {
	if len(s) < len(hiddenPosition) || s[:len(hiddenPosition)] != hiddenPosition {
		return "", false
	}
	return s[len(hiddenPosition):], true
}

// decide says which rows the caller sees: every row of a repository it reads whole, the others as the visibility says.
func (r *searchRun) decide(ctx context.Context, rows []Hit) ([]bool, error) {
	out := make([]bool, len(rows))
	var ask []Hit
	var at []int
	for i, h := range rows {
		if r.sq.Whole[h.RepoID] {
			out[i] = true
			continue
		}
		ask, at = append(ask, h), append(at, i)
	}
	if len(ask) == 0 {
		return out, nil
	}
	if r.visible == nil {
		return out, nil
	}
	ok, err := r.visible(ctx, ask)
	if err != nil {
		return nil, err
	}
	for j, i := range at {
		out[i] = j < len(ok) && ok[j]
	}
	return out, nil
}

// filters are the statements' filters of the query, in the form the generated parameters take them.
type searchFilters struct {
	csKind, csHex                                    string
	pathLow, pathHigh, pathRe, globLike              string
	createdFrom, createdTo, modifiedFrom, modifiedTo string
	hasDl                                            bool
	dlFrom, dlTo, notDl                              string
	low, high, contains, word, text                  string
	hasHigh, fuzzy                                   bool
}

func (sq SearchQuery) filters() searchFilters {
	f := searchFilters{
		csKind: sq.Checksum.Kind, csHex: sq.Checksum.Hex, pathLow: sq.PathLow, pathHigh: sq.PathHigh, pathRe: sq.PathRegexp,
		globLike: sq.GlobLike, createdFrom: stamp(sq.CreatedFrom), createdTo: stamp(sq.CreatedTo), modifiedFrom: stamp(sq.ModifiedFrom),
		modifiedTo: stamp(sq.ModifiedTo), hasDl: sq.DownloadedFrom != nil || sq.DownloadedTo != nil, dlFrom: stamp(sq.DownloadedFrom),
		dlTo: stamp(sq.DownloadedTo), notDl: stamp(sq.NotDownloadedSince), text: sq.Text,
	}
	if sq.Text != "" {
		f.low, f.high, f.hasHigh = textfold.PrefixBounds(sq.Text)
		f.word = textfold.WordStart(sq.Text)
		n := utf8.RuneCountInString(sq.Text)
		if n >= textfold.MinPart {
			f.contains = textfold.Contains(sq.Text)
		}
		f.fuzzy = n >= textfold.MinSimilar
	}
	return f
}

func stamp(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.UTC().Format(time.RFC3339Nano)
}

// fetch reads at most limit rows of a step after pos.
func (r *searchRun) fetch(ctx context.Context, st searchStep, pos *searchPos, limit int32) ([]Hit, error) {
	f := r.sq.filters()
	var out []Hit
	add := func(id, repo int64, p, nameFold string, size int64, media string, created, modified time.Time, sha []byte, version int64,
		generated bool, score float32,
	) {
		h := Hit{
			ID: id, RepoID: repo, Path: p, Name: path.Base(p), NameFold: nameFold, Size: size, MediaType: media, CreatedAt: created.UTC(),
			ModifiedAt: modified.UTC(), SHA256: hex.EncodeToString(sha), VersionID: version, Generated: generated, score: score,
			Match: textfold.MatchOf(nameFold, r.sq.Text),
		}
		if r.sq.Text != "" && (st.similar || h.Match == textfold.MatchNone) {
			h.Match = textfold.MatchSimilar
		}
		out = append(out, h)
	}
	switch {
	case st.similar:
		p := q.SearchFilesSimilarParams{
			Repos: r.sq.Repos, CsKind: f.csKind, CsHex: f.csHex, PathLow: f.pathLow, PathHigh: f.pathHigh, PathRe: f.pathRe,
			GlobLike: f.globLike, CreatedFrom: f.createdFrom, CreatedTo: f.createdTo, ModifiedFrom: f.modifiedFrom, ModifiedTo: f.modifiedTo,
			HasDl: f.hasDl, DlFrom: f.dlFrom, DlTo: f.dlTo, NotDl: f.notDl, NameText: f.text, Low: f.low, HasHigh: f.hasHigh, High: f.high,
			Word: f.word, Contains: f.contains, MaxRows: limit,
		}
		if pos != nil {
			p.HasAfter, p.AfterScore, p.AfterName, p.AfterID = true, pos.score, pos.name, pos.id
		}
		rows, err := r.qs.SearchFilesSimilar(ctx, p)
		for _, x := range rows {
			add(x.ID, x.RepoID, x.Path, x.NameFold, x.Size, x.MediaType, x.CreatedAt.Time, x.ModifiedAt.Time, x.BlobSha256, x.VersionID, x.Generated, x.Score)
		}
		if err != nil {
			return nil, err
		}
	case st.byTime:
		p := q.SearchFilesByModifiedParams{
			Repos: r.sq.Repos, CsKind: f.csKind, CsHex: f.csHex, PathLow: f.pathLow, PathHigh: f.pathHigh, PathRe: f.pathRe,
			GlobLike: f.globLike, CreatedFrom: f.createdFrom, CreatedTo: f.createdTo, ModifiedFrom: f.modifiedFrom, ModifiedTo: f.modifiedTo,
			HasDl: f.hasDl, DlFrom: f.dlFrom, DlTo: f.dlTo, NotDl: f.notDl, Tier: st.tier, Low: f.low, HasHigh: f.hasHigh, High: f.high,
			Word: f.word, Contains: f.contains, Fuzzy: f.fuzzy, NameText: f.text, Descending: r.sq.Desc, MaxRows: limit,
		}
		if pos != nil {
			p.HasAfter, p.AfterTime, p.AfterID = true, pos.time.UTC().Format(time.RFC3339Nano), pos.id
		}
		rows, err := r.qs.SearchFilesByModified(ctx, p)
		for _, x := range rows {
			add(x.ID, x.RepoID, x.Path, x.NameFold, x.Size, x.MediaType, x.CreatedAt.Time, x.ModifiedAt.Time, x.BlobSha256, x.VersionID, x.Generated, 0)
		}
		if err != nil {
			return nil, err
		}
	default:
		p := q.SearchFilesByNameParams{
			Repos: r.sq.Repos, CsKind: f.csKind, CsHex: f.csHex, PathLow: f.pathLow, PathHigh: f.pathHigh, PathRe: f.pathRe,
			GlobLike: f.globLike, CreatedFrom: f.createdFrom, CreatedTo: f.createdTo, ModifiedFrom: f.modifiedFrom, ModifiedTo: f.modifiedTo,
			HasDl: f.hasDl, DlFrom: f.dlFrom, DlTo: f.dlTo, NotDl: f.notDl, Tier: st.tier, Low: f.low, HasHigh: f.hasHigh, High: f.high,
			Contains: f.contains, Word: f.word, Fuzzy: f.fuzzy, NameText: f.text, MaxRows: limit,
		}
		if pos != nil {
			p.HasAfter, p.AfterName, p.AfterID = true, pos.name, pos.id
		}
		rows, err := r.qs.SearchFilesByName(ctx, p)
		for _, x := range rows {
			add(x.ID, x.RepoID, x.Path, x.NameFold, x.Size, x.MediaType, x.CreatedAt.Time, x.ModifiedAt.Time, x.BlobSha256, x.VersionID, x.Generated, 0)
		}
		if err != nil {
			return nil, err
		}
	}
	for i := range out {
		out[i].step = r.stepIndex(st)
	}
	return out, nil
}

// stepIndex is the index of a step in the query's order.
func (r *searchRun) stepIndex(st searchStep) int {
	for i, s := range r.steps {
		if s == st {
			return i
		}
	}
	return 0
}

// HitVersion is the package and version a hit belongs to.
type HitVersion struct {
	Format, Name, DisplayName, Version string
}

// HitVersions reads the package and version of the versions the hits of a page belong to, by version id.
func (s *Store) HitVersions(ctx context.Context, ids []int64) (map[int64]HitVersion, error) {
	out := map[int64]HitVersion{}
	if len(ids) == 0 {
		return out, nil
	}
	err := s.read(ctx, func(qs *q.Queries) error {
		rows, err := qs.SearchFileVersions(ctx, ids)
		for _, r := range rows {
			out[r.ID] = HitVersion{Format: r.Format, Name: r.Name, DisplayName: r.DisplayName, Version: r.DisplayVersion}
		}
		return err
	})
	return out, err
}
