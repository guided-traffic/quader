package npm

import (
	"context"

	"github.com/guided-traffic/quader/internal/journal"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// The replay of the dist-tags and the deprecations (R-NPM-047, Q-NPM-14280). An act on a version repeats only while the package's document
// holds that version with the bytes the entry names: a tag never points to a version that is gone, or to other bytes than at the source.
// So a tag a client set on a version the backup does not hold stays where the backup or the last replayed act has it (H-51).

// served reports whether the package's document holds the entry's version with the entry's bytes.
func (h holding) served(integrity string) bool { return h.stored == integrity && h.tombstone == "" }

// tagSet is what the replay of npm.dist_tag.set does, by the version the tag names now.
func (h holding) tagSet(e packageEntry, now string) journal.Outcome {
	switch {
	case !h.served(e.Integrity):
		return journal.SubjectUnknown
	case now == e.Version:
		return journal.AlreadyInEffect
	}
	return journal.Applied
}

// deprecated is what the replay of npm.deprecate does, by the message the version carries now.
func (h holding) deprecated(e packageEntry, now string) journal.Outcome {
	switch {
	case !h.served(e.Integrity):
		return journal.SubjectUnknown
	case now == *e.Message:
		return journal.AlreadyInEffect
	}
	return journal.Applied
}

// replayTagSet applies one npm.dist_tag.set entry: the tag points to the version again.
func replayTagSet(ctx context.Context, tx meta.Tx, env journal.Env, o journal.Object) (journal.Result, error) {
	r, res, done, err := begin(ctx, tx, env, o)
	if err != nil || done {
		return res, err
	}
	tags, err := r.tags(ctx)
	if err != nil {
		return res, err
	}
	if res.Outcome = r.tagSet(r.packageEntry, tags[r.Tag]); res.Outcome != journal.Applied {
		return res, nil
	}
	tags[r.Tag] = r.Version
	if err := r.storeTags(ctx, tags); err != nil {
		return res, err
	}
	return r.applied(res, "tagged")
}

// replayTagDelete applies one npm.dist_tag.delete entry: the tag is removed, whichever version it names.
func replayTagDelete(ctx context.Context, tx meta.Tx, env journal.Env, o journal.Object) (journal.Result, error) {
	r, res, done, err := begin(ctx, tx, env, o)
	if err != nil || done {
		return res, err
	}
	if r.pkg == 0 {
		res.Outcome = journal.SubjectUnknown
		return res, nil
	}
	tags, err := r.tags(ctx)
	if err != nil {
		return res, err
	}
	if tags[r.Tag] == "" {
		res.Outcome = journal.AlreadyInEffect
		return res, nil
	}
	delete(tags, r.Tag)
	if err := r.storeTags(ctx, tags); err != nil {
		return res, err
	}
	return r.applied(res, "untagged")
}

// replayDeprecate applies one npm.deprecate entry: the version carries the message again, or none.
func replayDeprecate(ctx context.Context, tx meta.Tx, env journal.Env, o journal.Object) (journal.Result, error) {
	r, res, done, err := begin(ctx, tx, env, o)
	if err != nil || done {
		return res, err
	}
	id, now, err := r.message(ctx)
	if err != nil {
		return res, err
	}
	if res.Outcome = r.deprecated(r.packageEntry, now); res.Outcome != journal.Applied {
		return res, nil
	}
	if _, err := r.qs.NPMSetDeprecated(ctx, q.NPMSetDeprecatedParams{VersionID: id, Message: *r.Message, At: stamp(r.now), PackageID: r.pkg}); err != nil {
		return res, err
	}
	if _, err := r.qs.BumpPackageRevision(ctx, r.pkg); err != nil {
		return res, err
	}
	did := "deprecated"
	if *r.Message == "" {
		did = "cleared"
	}
	return r.applied(res, did)
}

// message reads the id of the entry's version and the deprecation it carries, 0 and "" where the package's document does not hold it.
func (r *replaying) message(ctx context.Context) (int64, string, error) {
	live, err := r.qs.NPMLiveVersions(ctx, r.pkg)
	if err != nil {
		return 0, "", err
	}
	for _, v := range live {
		if v.Version != r.Version {
			continue
		}
		msgs, err := r.qs.NPMVersionDeprecated(ctx, v.ID)
		if err != nil || len(msgs) == 0 {
			return v.ID, "", err
		}
		return v.ID, msgs[0], nil
	}
	return 0, "", nil
}
