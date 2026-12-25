package deb

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"regexp"
	"slices"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/formats/deb/index"
	"github.com/guided-traffic/quader/internal/formats/deb/rows"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/journal"
	"github.com/guided-traffic/quader/internal/journal/held"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/packages"
)

// The replay of deb.coordinates.changed after a restore (R-DEB-032, Q-DEB-302). The package files follow the platform's journal
// (internal/items/journal.go): the item store moves a deleted file into the trash again and brings back what the source restored or
// stored again, and Debian's storage hooks take the version rows and the suites with it. What the platform does not know is where a file
// is listed. An entry names the suites and components a file has after a change, and the replay sets exactly these, also for a file that
// lies in the trash can, whose coordinates count once it is back.
//
// An entry is a claim to be checked against the restored database, not a fact: it acts only on a file a local Debian repository holds at
// the path with exactly the digest, and only within the grammar and the bounds of R-DEB-009. It serves no byte the repository does not
// serve already. The signature (R-HA-054) keeps anybody without the key ring from listing a stored file elsewhere through it.

func init() {
	journal.Register(journal.Handler{Domain: "deb", Events: []string{audit.EventDebCoordinatesChanged}, Apply: replayCoordinatesChanged})
}

// coordinatesEntry is the journal entry of deb.coordinates.changed: the file and every coordinate it has after the change.
type coordinatesEntry struct {
	Repository  int64       `json:"repository"`
	Path        string      `json:"path"`
	SHA256      string      `json:"sha256"`
	Coordinates []coordJSON `json:"coordinates"`
	ActorID     string      `json:"actorId,omitempty"`
}

var sha256Text = regexp.MustCompile(`^[0-9a-f]{64}$`)

// maxPathBytes is the bound of a canonical path (R-STOR-003), applied to an entry before it reaches a statement.
const maxPathBytes = 1024

// decodeCoordinates parses an entry; why says why it is no entry the replay can act on, "" for a usable one.
func decodeCoordinates(o journal.Object) (e coordinatesEntry, digest []byte, want []rows.Coordinate, why string) {
	switch {
	case !o.Into(&e):
		return e, nil, nil, "the entry is not {repository, path, sha256, coordinates}"
	case e.Repository <= 0:
		return e, nil, nil, "the entry names no repository"
	case e.Path == "" || len(e.Path) > maxPathBytes || !sha256Text.MatchString(e.SHA256):
		return e, nil, nil, "the entry names no file by path and digest"
	case len(e.Coordinates) == 0 || len(e.Coordinates) > maxFileCoordinates:
		return e, nil, nil, "the entry names no coordinate or more than 32"
	}
	for _, c := range e.Coordinates {
		if !rows.ValidSuite(c.Distribution) || !rows.ValidSuite(c.Component) {
			return e, nil, nil, "the entry names a suite or a component outside the grammar"
		}
		if n := (rows.Coordinate{Suite: c.Distribution, Component: c.Component}); !slices.Contains(want, n) {
			want = append(want, n)
		}
	}
	digest, _ = hex.DecodeString(e.SHA256) // sha256Text admits only 64 hexadecimal digits
	return e, digest, want, ""
}

// replayCoordinatesChanged applies one deb.coordinates.changed entry: the file has the coordinates the entry names and no other. The
// suites it joined and left are raised and their build is queued in the entry's transaction; the index files of a suite it left are
// withheld until then, as for a file that is gone.
func replayCoordinatesChanged(ctx context.Context, tx meta.Tx, _ journal.Env, o journal.Object) (journal.Result, error) {
	e, digest, want, why := decodeCoordinates(o)
	if why != "" {
		return o.Malformed(why), nil
	}
	res := o.Result(journal.SubjectUnknown, e.Path)
	qs, err := txQueries(tx)
	if err != nil {
		return res, err
	}
	repos, err := qs.DebReplayRepository(ctx, e.Repository)
	if err != nil || len(repos) == 0 {
		return res, err
	}
	res.Subject = repos[0].Ref + " " + e.Path
	if in, err := held.Event(ctx, qs, o); err != nil || in {
		res.Outcome = journal.AlreadyInEffect // the coordinates are as the acts after this one left them (Q-ARCH-1524)
		return res, err
	}
	files, err := qs.DebReplayFile(ctx, q.DebReplayFileParams{RepoID: e.Repository, Path: e.Path, Sha256: digest})
	if err != nil || len(files) == 0 {
		return res, err
	}
	f := files[0]
	current, err := qs.DebCoordinatesOf(ctx, f.ItemID)
	if err != nil {
		return res, err
	}
	have := toCoords(current)
	if sameCoordinates(have, want) {
		res.Outcome = journal.AlreadyInEffect
		return res, nil
	}
	if why, err := beyondBounds(ctx, qs, e.Repository, f.Architecture, have, want); err != nil || why != "" {
		return refused(res, why), err
	}
	var out rows.CoordinatesChanged
	raised, err := changeCoordinates(ctx, qs, e.Repository, f.ItemID, have, want, &out)
	if err != nil {
		return res, err
	}
	g := &group{o: Options{Jobs: jobs.DeclaredQueue{}, Replay: true}}
	g.raise(tx, e.Repository, raised, true, nil)
	g.raiser().Left(tx, e.Repository, suitesOf(out.Removed))
	// The properties of the file, and with them the revision of its package.
	w, err := packages.NewWriter(tx, "deb.")
	if err != nil {
		return res, err
	}
	b := rows.Binary{Package: f.Package, Version: f.Version, Architecture: f.Architecture, Source: f.Source}
	if err := w.SetProperties(ctx, f.ItemID, rows.FileProperties(b, want)); err != nil {
		return res, err
	}
	res.Outcome = journal.Applied
	res.Detail, err = json.Marshal(map[string]any{"repository": repos[0].Ref, "path": e.Path, "added": coordsJSON(out.Added), "removed": coordsJSON(out.Removed)})
	return res, err
}

func refused(res journal.Result, why string) journal.Result {
	res.Outcome = journal.Skipped
	res.Detail, _ = json.Marshal(map[string]string{"reason": why}) //nolint:errcheck // a map of strings marshals
	return res
}

func sameCoordinates(have, want []rows.Coordinate) bool {
	return len(have) == len(want) && !slices.ContainsFunc(want, func(c rows.Coordinate) bool { return !slices.Contains(have, c) })
}

// beyondBounds says which bound of R-DEB-009 the coordinates an entry adds would cross in the restored repository, "" for none. It is
// asked before a row is written, because a refused entry is reported and the replay goes on.
func beyondBounds(ctx context.Context, qs *q.Queries, repoID int64, architecture string, have, want []rows.Coordinate) (string, error) {
	suites := suitesOf(slices.DeleteFunc(slices.Clone(want), func(c rows.Coordinate) bool { return slices.Contains(have, c) }))
	if len(suites) == 0 {
		return "", nil
	}
	known, err := qs.DebSuiteSeqs(ctx, q.DebSuiteSeqsParams{RepoID: repoID, Suites: suites})
	if err != nil {
		return "", err
	}
	count, err := qs.DebSuiteCount(ctx, repoID)
	if err != nil {
		return "", err
	}
	listed, err := qs.DebSuiteComponents(ctx, q.DebSuiteComponentsParams{RepoID: repoID, Suites: suites})
	if err != nil {
		return "", err
	}
	components := make([]rows.Coordinate, 0, len(listed))
	for _, l := range listed {
		components = append(components, rows.Coordinate{Suite: l.Suite, Component: l.Component})
	}
	if why := crossed(count+int64(len(suites)-len(known)), suites, components, want); why != "" {
		return why, nil
	}
	archs, err := architecturesOf(ctx, qs, repoID, suites)
	if err != nil {
		return "", err
	}
	for _, s := range suites {
		if archs.with(s, architecture) > index.MaxArchitectures {
			return "the suite " + s + " would have more than 32 architectures", nil
		}
	}
	return "", nil
}

// crossed is beyondBounds's decision: the suites the repository would have, and per suite the components it lists with those of want.
func crossed(suiteCount int64, suites []string, listed, want []rows.Coordinate) string {
	if suiteCount > maxRepoSuites {
		return "the repository would have more than 64 suites"
	}
	for _, s := range suites {
		n := 0
		for _, c := range listed {
			if c.Suite == s {
				n++
			}
		}
		for _, c := range want {
			if c.Suite == s && !slices.Contains(listed, c) {
				n++
			}
		}
		if n > maxSuiteComponents {
			return "the suite " + s + " would have more than 32 components"
		}
	}
	return ""
}
