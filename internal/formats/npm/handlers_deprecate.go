package npm

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/npm/manifest"
	"github.com/guided-traffic/quader/internal/formats/npm/name"
	"github.com/guided-traffic/quader/internal/formats/npm/publish"
	"github.com/guided-traffic/quader/internal/formats/npm/rows"
)

// metadataUpdate is the PUT of a package document without an attachment: npm deprecate (R-NPM-018). npm sends back the
// document it read with ?write=true, `versions[v].deprecated` set on the versions of its range. Only that member of live
// versions is applied, every other field of the body is ignored; a version the body does not name, the caller may not read
// or the package does not hold stays as it is. The changed versions are written in one transaction through the store write of
// the management operation (Format.Deprecate), after manage for each changed one that is a copy of an upstream's: one revision, an npm.deprecate event per version. A body without versions is
// npm owner's partial update, which Quader does not take (PKG-NPM-022). A body whose _rev is a virtual repository's merged
// document's is refused before anything is read (Q-NPM-68 (d)).
func (f *Format) metadataUpdate(ctx context.Context, rq *formats.Request, w http.ResponseWriter, n name.Name, env *publish.Envelope) error {
	if len(env.Versions) == 0 {
		return manifest.BadPublish("maintainer lists are not supported; ownership is managed in Quader")
	}
	want, err := deprecationsOfBody(env.Versions)
	if err != nil {
		return err
	}
	if err := refuseMergedRev(rq, env.Rev); err != nil {
		return err
	}
	st, repo, err := f.writeTarget(ctx, rq, n)
	if err != nil {
		return err
	}
	audit := auditOf(rq)
	var newRev string
	err = rq.Host.Write(ctx, rq, func(tx formats.Tx, pw formats.PackageWriter) error {
		pkg, _, err := pw.EnsureLocked(ctx, repo, n.String(), n.String())
		if err != nil {
			return err
		}
		if err := f.claim(ctx, pw, opDeprecate, n.String(), "", false); err != nil {
			return err
		}
		changes, err := deprecationChanges(ctx, tx, st, int64(pkg.ID), want)
		if err != nil {
			return err
		}
		current := Rev(repo.ID, pkg.ID, pkg.RevSeq)
		if len(changes) == 0 {
			newRev = current // the request changes nothing, whatever its _rev (R-NPM-009)
			return nil
		}
		if env.Rev != "" && env.Rev != current {
			return errs.E(errs.Conflict, errs.CodeNPMStaleRev, "The package changed after the document was read; read it again with ?write=true.")
		}
		for _, c := range changes {
			if err := rq.Host.Authorize(ctx, rq, documentTarget(n, c.Version, formats.ActionDeploy)); err != nil {
				return err
			}
		}
		if err := authorizeMarks(ctx, rq, pw, pkg, n, changes); err != nil {
			return err
		}
		after, at, err := pw.BumpRevision(ctx, pkg)
		if err != nil {
			return err
		}
		for _, c := range changes {
			if err := st.SetDeprecated(ctx, tx, rows.DeprecateInput{
				RepoID: repo.ID, PackageID: int64(pkg.ID), VersionID: c.ID, Name: n.String(), Version: c.Version, Message: want[c.Version], At: at, Audit: audit,
			}); err != nil {
				return err
			}
		}
		newRev = Rev(repo.ID, pkg.ID, after)
		return nil
	})
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, map[string]any{"ok": true, "id": n.String(), "rev": newRev})
}

// authorizeMarks asks manage for each of the versions, whose deprecation a write changes, that is a copy of an upstream's
// (formats.AuthorizeMark). Each is a live version of the locked package.
func authorizeMarks(ctx context.Context, rq *formats.Request, pw formats.PackageWriter, pkg formats.PackageRef, n name.Name, changed []rows.LiveVersion) error {
	live, err := pw.Versions(ctx, pkg)
	if err != nil {
		return err
	}
	byVersion := make(map[string]formats.VersionRow, len(live))
	for _, v := range live {
		byVersion[v.Version] = v
	}
	for _, c := range changed {
		v, ok := byVersion[c.Version]
		if !ok {
			return notFound()
		}
		if err := formats.AuthorizeMark(ctx, rq, documentTarget(n, c.Version, formats.ActionDeploy), v); err != nil {
			return err
		}
	}
	return nil
}

// deprecationChanges are the live versions whose message differs from the one the body asks for.
func deprecationChanges(ctx context.Context, tx formats.Tx, st Store, pkg int64, want map[string]string) ([]rows.LiveVersion, error) {
	live, err := st.LiveVersions(ctx, tx, pkg)
	if err != nil {
		return nil, err
	}
	var out []rows.LiveVersion
	for _, v := range live {
		msg, named := want[v.Version]
		if !named {
			continue
		}
		prev, err := st.Deprecated(ctx, tx, v.ID)
		if err != nil {
			return nil, err
		}
		if prev != msg {
			out = append(out, v)
		}
	}
	return out, nil
}

// deprecationsOfBody reads `deprecated` of every version of the body: a string of at most 1,024 characters, trimmed as the
// management operation trims it; an empty one, or a missing member, clears the version's deprecation.
func deprecationsOfBody(versions map[string]json.RawMessage) (map[string]string, error) {
	out := make(map[string]string, len(versions))
	for v, raw := range versions {
		var m struct {
			Deprecated *json.RawMessage `json:"deprecated"`
		}
		if err := json.Unmarshal(raw, &m); err != nil {
			return nil, manifest.BadPublish("the version " + v + " of the document is not an object")
		}
		msg := ""
		if m.Deprecated != nil && string(*m.Deprecated) != "null" {
			if err := json.Unmarshal(*m.Deprecated, &msg); err != nil {
				return nil, manifest.BadPublish("deprecated of the version " + v + " is not a string")
			}
		}
		msg = strings.TrimSpace(msg)
		if utf8.RuneCountInString(msg) > formats.MaxDeprecationMessage {
			return nil, manifest.BadPublish("the deprecation message of the version " + v + " is longer than 1,024 characters")
		}
		out[v] = msg
	}
	return out, nil
}
