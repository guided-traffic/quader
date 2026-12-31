package rubygems

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"slices"

	"github.com/guided-traffic/quader/internal/formatdata/marks"
	"github.com/guided-traffic/quader/internal/formats/rubygems/index"
	"github.com/guided-traffic/quader/internal/formats/rubygems/names"
	"github.com/guided-traffic/quader/internal/formats/rubygems/rows"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/journal"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// A yank in the revocation journal and its replay (R-HA-054, Q-HA-63450; internal/formatdata/marks). A yank takes a version with all its
// files or one platform's, so its entry names each file it took by the last part of its name and its SHA-256. The replay sets the rows of
// those files, computes the gem's info MD5 again and queues the builds of the virtual repositories above, as the yank did.

const formatID = "rubygems"

func init() { marks.Register(formatID, decodeMark) }

// yankEntries are the entries of a yank or of its undoing, one per [marks.MaxFiles] files; none when no file is live.
func yankEntries(ctx context.Context, qs *q.Queries, c rows.YankChange) ([]json.RawMessage, error) {
	rs, err := qs.RubyGemsFiles(ctx, q.RubyGemsFilesParams{RepoID: c.RepoID, NameFold: c.Fold})
	if err != nil {
		return nil, err
	}
	took := make(map[string]bool, len(c.Files))
	for _, f := range c.Files {
		took[f] = true
	}
	var files []marks.File
	for _, r := range rs {
		if r.Version == c.Version && r.State == rows.StateLive && took[r.Platform] {
			files = append(files, marks.File{Name: r.Platform, SHA256: hex.EncodeToString(r.Sha256)})
		}
	}
	change, mark := marks.YankEntry(c.Yanked, c.Reason)
	var out []json.RawMessage
	for part := range slices.Chunk(files, marks.MaxFiles) {
		entry, err := marks.Encode(marks.Entry{
			Format: formatID, Repository: c.RepoID, Package: c.Name, Version: c.Version, Files: part, Change: change,
		}, mark)
		if err != nil {
			return nil, err
		}
		out = append(out, entry)
	}
	return out, nil
}

func decodeMark(e marks.Entry) (marks.Apply, string) {
	yanked, y, why := marks.ReadYank(e)
	if why == "" && slices.ContainsFunc(e.Files, func(f marks.File) bool { return f.Name == "" }) {
		why = marks.NoChange
	}
	return func(ctx context.Context, t marks.Target) (journal.Outcome, error) {
		return repeatYank(ctx, t, yanked, y.Reason)
	}, why
}

func repeatYank(ctx context.Context, t marks.Target, yanked bool, reason string) (journal.Outcome, error) {
	// The queue writes in the entry's transaction; a store without a recorder writes no event.
	st := &Store{b: Builds{Jobs: jobs.DeclaredQueue{}}}
	e, fold := t.Entry, names.Fold(t.Entry.Package)
	g, found, err := st.Gem(ctx, t.Tx, e.Repository, fold)
	if err != nil || !found || g.Name != e.Package {
		return journal.SubjectUnknown, err
	}
	if _, err := st.LockGem(ctx, t.Tx, e.Repository, fold, e.Package); err != nil {
		return journal.SubjectUnknown, err
	}
	files, err := st.Files(ctx, t.Tx, e.Repository, fold)
	if err != nil {
		return journal.SubjectUnknown, err
	}
	var took []string
	for i, f := range files {
		if f.Version == e.Version && f.State == rows.StateLive &&
			slices.Contains(e.Files, marks.File{Name: f.Platform, SHA256: hex.EncodeToString(f.SHA256[:])}) {
			took = append(took, f.Platform)
			files[i].Yanked = yanked
		}
	}
	if len(took) == 0 {
		return journal.SubjectUnknown, nil
	}
	sum, err := index.InfoMD5(rows.IndexLines(files))
	if err != nil {
		return journal.SubjectUnknown, nil //nolint:nilerr // the gem's info file does not read: nothing is written, and the replay goes on
	}
	changed, err := st.SetYank(ctx, t.Tx, rows.YankChange{RepoID: e.Repository, Fold: fold, Version: e.Version, Files: took, Yanked: yanked, Reason: reason})
	if err != nil || !changed {
		return marks.Outcome(false), err
	}
	return journal.Applied, st.SetInfoMD5(ctx, t.Tx, e.Repository, fold, sum)
}
