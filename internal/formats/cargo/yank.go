package cargo

import (
	"context"
	"net/http"
	"strconv"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/cargo/index"
	"github.com/guided-traffic/quader/internal/formats/cargo/names"
	"github.com/guided-traffic/quader/internal/formats/cargo/rows"
	"github.com/guided-traffic/quader/internal/formats/cargo/semver"
)

// A Cargo version is yanked as a whole (R-CARGO-012, Q-CARGO-12): its line's yanked is true, a new resolution passes over it, a
// Cargo.lock that pinned it still resolves and downloads it, and its .crate stays served. `cargo yank` and the platform's operation of
// yanked versions (api-and-ui.md R-API-085) are one operation: the row's yanked, the line rewritten with it, the reason for the screens,
// the crate's revision and package.metadata_changed, in one transaction. Cargo's protocol carries no reason.

var _ formats.Yanker = (*Format)(nil)

// okBody is the answer of a yank and an unyank, which Cargo asserts.
const okBody = `{"ok":true}`

// Yank yanks, changes the reason of or unyanks one version of a local repository (R-API-085), decided as a publish is.
func (f *Format) Yank(ctx context.Context, rq *formats.Request, c formats.YankChange) (*formats.Yank, bool, error) {
	return f.yank(ctx, rq, c.Package, c.Version, c.Yank, false)
}

// handleYank is DELETE api/v1/crates/<name>/<version>/yank and PUT …/unyank (R-CARGO-012): 200 {"ok":true}, also when the version already
// was in that state. A yank of a yanked version keeps the reason the platform's operation gave it. Through a virtual repository it acts on
// the deploy target's version, 404 when the target does not hold it (R-CARGO-020).
func (f *Format) handleYank(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	var y *formats.Yank
	if rq.Route.Name == routeYank {
		y = &formats.Yank{}
	}
	trq, err := writeTarget(ctx, rq)
	if err != nil {
		return err
	}
	if _, _, err := f.yank(ctx, trq, rq.Params.Get(paramCrate), rq.Params.Get(paramVersion), y, true); err != nil {
		return err
	}
	h := w.Header()
	h.Set("Content-Type", mediaJSON)
	h.Set("Content-Length", strconv.Itoa(len(okBody)))
	w.WriteHeader(http.StatusOK)
	_, err = w.Write([]byte(okBody))
	return err
}

// yank sets the yank of the version v of the crate name: deploy on the crate's document and the crate's ownership (R-AUTHZ-018), the
// crate's lock, a version the repository does not hold answered as missing, manage for a copy of an upstream's (formats.AuthorizeMark), the row with its rewritten line, the crate's revision and
// the audit event, in one transaction. y nil unyanks. keep says that a yank of a yanked version keeps its reason, as Cargo's protocol,
// which carries none, does. A change that changes nothing writes and records nothing; one whose line would pass maxLineBytes is refused.
func (f *Format) yank(ctx context.Context, rq *formats.Request, name, v string, y *formats.Yank, keep bool) (*formats.Yank, bool, error) {
	if names.Valid(name) != nil {
		return nil, false, notFound("crate " + name)
	}
	if _, err := semver.Parse(v); err != nil {
		return nil, false, notFound("version " + v)
	}
	canonical, versionCanon := names.Canonical(name), semver.Canon(v)
	doc, _ := f.PackageDocumentPath(canonical)
	target := formats.Target{Package: canonical, Version: v, Path: doc.Path, Actions: []formats.Action{formats.ActionDeploy}}
	if err := rq.Host.Authorize(ctx, rq, target); err != nil {
		return nil, false, err
	}
	st, err := hostPort(rq.Host)
	if err != nil {
		return nil, false, err
	}
	repo := rq.RepoRef()
	row, found, err := st.Version(ctx, nil, repo.ID, canonical, versionCanon)
	if err != nil {
		return nil, false, err
	}
	if !found || row.State != rows.StateLive {
		return nil, false, notFound("version " + name + "@" + v)
	}
	var held *formats.Yank
	changed := false
	err = rq.Host.Write(ctx, rq, func(tx formats.Tx, pw formats.PackageWriter) error {
		changed = false
		pkg, _, err := pw.EnsureLocked(ctx, repo, canonical, row.Name)
		if err != nil {
			return err
		}
		if err := pw.Claim(ctx, target, formats.OwnershipWrite{}); err != nil {
			return err
		}
		row, found, err := st.Version(ctx, tx, repo.ID, canonical, versionCanon)
		if err != nil {
			return err
		}
		if !found || row.State != rows.StateLive {
			return notFound("version " + name + "@" + v)
		}
		c := rows.YankChange{
			RepoID: repo.ID, RepoKey: rq.Repo.Name.String(), Actor: rq.Subject.ID, Canonical: canonical, Name: row.Name,
			VersionCanon: versionCanon, Version: row.Version, Yanked: y != nil,
		}
		switch {
		case y != nil && keep && row.Yanked:
			c.Reason = row.YankReason
		case y != nil:
			c.Reason = y.Reason
		}
		if c.Yanked {
			held = &formats.Yank{Reason: c.Reason}
		}
		if row.Yanked == c.Yanked && row.YankReason == c.Reason {
			return nil
		}
		live, err := pw.Versions(ctx, pkg)
		if err != nil {
			return err
		}
		held, ok := formats.LiveVersion(live, row.Version)
		if !ok {
			return notFound("version " + name + "@" + v)
		}
		if err := formats.AuthorizeMark(ctx, rq, target, held); err != nil {
			return err
		}
		if c.Line, err = index.Yanked(row.Line, c.Yanked, maxLineBytes); err != nil {
			return err
		}
		if changed, err = st.SetYank(ctx, tx, c); err != nil || !changed {
			return err
		}
		_, _, err = pw.BumpRevision(ctx, pkg)
		return err
	})
	if err != nil {
		return nil, false, err
	}
	return held, changed, nil
}
