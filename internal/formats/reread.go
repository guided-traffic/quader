package formats

import (
	"context"
	"errors"

	"github.com/guided-traffic/quader/internal/errs"
)

// ErrStillUnread is the error of [CommitReread] for a file the format's hook marked again.
var ErrStillUnread = errors.New("the format's reader refuses the stored file still")

// CommitReread runs the commit hook of f on a stored file that carried [PropertyUnread] and was read again (storage.md Q-STOR-8750). e is
// the event of a fill of the file as it is stored; was is the version the file belongs to, 0 for none. The caller has locked the item in
// tx and found the same bytes. after reads the item in tx when the hook has run: the value of its [PropertyUnread], "" for none, and its
// version. Every error asks the caller to roll tx back, so that a file which is not taken keeps what it had:
//
//   - [ErrStillUnread]: the hook marked the file again, with the code returned beside it;
//   - an upstream_package_mismatch: the file is another version's than the one it is stored as;
//   - any other error is the hook's.
func CommitReread(ctx context.Context, tx Tx, f Format, e CommitEvent, was VersionID,
	after func(ctx context.Context) (unread string, version VersionID, err error),
) (unread string, err error) {
	e.Origin, e.Replaced, e.ReplacedSHA256, e.Reread = OriginFill, false, nil, true
	// The hook meets the item as a fill's, without a property: what it does not write again is gone.
	if err := e.Packages.SetProperties(ctx, e.Item, nil); err != nil {
		return "", err
	}
	if err := f.OnCommit(ctx, tx, e); err != nil {
		return "", err
	}
	unread, version, err := after(ctx)
	switch {
	case err != nil:
		return "", err
	case unread != "":
		return unread, ErrStillUnread
	case was != 0 && version != was:
		return "", errs.E(errs.UpstreamFailed, errs.CodeUpstreamPackageMismatch, "The stored file "+e.Path.Path+
			" declares another version than the one it is stored as.")
	}
	return "", nil
}
