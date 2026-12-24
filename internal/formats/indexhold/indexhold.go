// Package indexhold is what a format answers for an index a job builds while it is withheld after a restore (repositories-and-proxy.md
// R-REPO-081, Q-ARCH-1534). A restore's replay that takes a file out leaves the index published before the backup, which still names it;
// until the unit's next build published, the index answers 503, so no client reads an index that names a file the repository does not
// serve. A format that builds its indexes with internal/formatdata/indexjob names the unit of a path and gets the rest here:
//
//	replay takes a file out  ─▶ indexjob.Raiser.Left ─▶ index_holds ─▶ item lookup (Key) ─▶ Check: 503
//	build publishes the unit ─▶ indexjob.Publish deletes the row it read ─▶ served
package indexhold

import (
	"context"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
)

// Port is the part of a data port that reads the hold of a unit; the port embeds indexjob.Holds, which implements it.
type Port interface {
	// IndexHold reports whether the index of a unit is withheld, and why its last build failed, "" when none has since.
	IndexHold(ctx context.Context, repoID int64, unit string) (held bool, reason string, err error)
}

// retryAfter is the Retry-After of a withheld index: a build starts within seconds of the first worker. keyRetryAfter is the one of a
// repository without a signing key, which waits for a person: every 503 names a time, and an early one would only be asked in vain.
const (
	retryAfter    = 5 * time.Second
	keyRetryAfter = time.Minute
)

// The reasons the answer knows, indexjob.ReasonNoSigningKey (the build found no usable primary key, R-REPO-080) and
// indexjob.ReasonMemberWithheld (a virtual repository's member waits itself), after which a format may name the member.
const (
	reasonNoSigningKey   = "no_signing_key"
	reasonMemberWithheld = "member_withheld"
)

// Key is the key of a unit's hold for [formats.ServeFactsKeyer]: the item lookup of a download reads the hold with the item, so the
// check costs no statement of its own (R-ARCH-027).
func Key(unit string) formats.ServeKey {
	return formats.ServeKey{Kind: formats.ServeIndexUnit, Package: unit}
}

// Check refuses an index file of a withheld unit with 503; id is the format, it the stored file. A format calls it from its
// ServeCheck, and where it reads a stored index to make another answer of it, which runs no serve check. The facts of the item's lookup
// decide when they were read for the unit: they are of the same snapshot as the item. A hold that is gone since was lifted by a build that
// replaced the item too, so the one at hand still names what left, and it is refused. The data port decides only without the facts, for a
// caller that reads the index after the check; with them it gives the words of the refusal: while no build failed the client is told to
// come back, a repository without a signing key says that a person has to act.
func Check(ctx context.Context, h formats.Host, id formats.ID, it formats.ItemRef, unit string) error {
	read := it.Facts.For(Key(unit))
	if read && !it.Facts.Tombstoned {
		return nil
	}
	st, ok := h.FormatData(id).(Port)
	if !ok {
		return errs.E(errs.Internal, errs.CodeInternal, "The data port of the format "+string(id)+" reads no withheld index.")
	}
	held, reason, err := st.IndexHold(ctx, it.Repo.ID, unit)
	if err != nil {
		return err
	}
	if !held && !read {
		return nil
	}
	name := "The index of " + unit
	if unit == "" {
		name = "The index of the repository"
	}
	switch code, _, _ := strings.Cut(reason, ":"); code {
	case "":
		return errs.E(errs.Unavailable, errs.CodeUnavailable, name+" is being built again after a restore; try again in a moment.",
			errs.WithRetryAfter(retryAfter))
	case reasonNoSigningKey:
		return errs.E(errs.Unavailable, errs.CodeUnavailable, name+" cannot be built again after a restore: the repository has no usable "+
			"signing key. It is served once an administrator of the repository has given it one.", errs.WithRetryAfter(keyRetryAfter))
	case reasonMemberWithheld:
		return errs.E(errs.Unavailable, errs.CodeUnavailable, name+" is being built again after a restore and waits for the index of a "+
			"member; the index state of the repository names the reason.", errs.WithRetryAfter(retryAfter))
	}
	return errs.E(errs.Unavailable, errs.CodeUnavailable, name+" could not be built again after a restore yet; the index state of the "+
		"repository says why.", errs.WithRetryAfter(retryAfter))
}
