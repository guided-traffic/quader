package vsx

import (
	"context"
	"time"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/vsx/rows"
)

// The minimum release age of a remote (R-VSX-022, the owner's "Option A" of Q-VSX-19): a version the upstream published fewer days ago
// than vsx.minimumReleaseAge is not listed in an answer and not fetched, and its files answer 404, as those of a version the upstream does
// not hold; the editor takes the newest version that is old enough. A .vsix already stored stays served at its file (Q-VSX-61).
//
//	the version's timestamp ── the upstream's, else when the remote first wrote its row (seen_at, Q-VSX-61), else now
//	        │
//	        └▶ younger than the setting's days at the request's clock ─▶ held back: not listed, not fetched, 404 at its files
//
// The setting is the remote's alone: a local repository's versions are the organization's own and a virtual repository has none of its
// own (Q-VSX-33); the system's reads (the scanners') are held to none, as the delivery rules hold them to none (Q-CUR-7).

const day = 24 * time.Hour

// releaseAge is the age the request's repository holds a version to: zero for a repository that is no remote, for a system read and for
// the setting 0.
func releaseAge(rq *formats.Request) time.Duration {
	if rq == nil || rq.Repo == nil || formats.SystemRead(rq) || rq.Repo.Class != formats.Remote {
		return 0
	}
	return time.Duration(settingsOf(rq.Repo.Config).MinimumReleaseAge) * day
}

// heldBack reports whether a version is younger than age at now. It counts from the upstream's timestamp; a version whose document names
// none counts from when the repository first wrote its row (SeenAt), and one of neither from now, so that it waits the whole age.
func heldBack(age time.Duration, v rows.Version, now time.Time) bool {
	if age <= 0 {
		return false
	}
	at := v.PublishedAt
	if at.IsZero() {
		at = v.SeenAt
	}
	if at.IsZero() {
		return true
	}
	return now.Sub(at) < age
}

// objectHeldBack reports whether the release age holds back the version of an upstream's object at l, before its files are fetched: by
// the object's timestamp, else by the version's row, which the page that listed the object wrote.
func objectHeldBack(ctx context.Context, h formats.Host, rq *formats.Request, l location, o upstreamObject) (bool, error) {
	age := releaseAge(rq)
	if age == 0 {
		return false, nil
	}
	v := o.versionRow("")
	if v.PublishedAt.IsZero() {
		st, err := portOf(h.FormatData(ID))
		if err != nil {
			return false, err
		}
		row, found, err := st.ListedVersion(ctx, nil, rq.RepoRef().ID, l.ext.id(), l.version, string(l.platform))
		if err != nil {
			return false, err
		}
		if found {
			v.SeenAt = row.SeenAt
		}
	}
	return heldBack(age, v, time.Now()), nil
}
