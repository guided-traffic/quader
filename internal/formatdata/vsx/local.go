package vsx

import (
	"context"
	"encoding/json"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/formats/vsx/rows"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/textfold"
)

// The rows of a local repository (formats/vsx.md R-VSX-027 to R-VSX-030): a publish writes the version's row, the file's with what the
// .vsix says of itself, and the extension's, which always is what the newest live version says. The state of a file, live or in the
// trash, is its item's.

// HeldFile implements the port.
func (s *Store) HeldFile(ctx context.Context, tx meta.Tx, repoID int64, folded, version, platform string) (rows.Held, bool, error) {
	var rs []q.VsxHeldFileRow
	err := s.run(ctx, tx, func(qs *q.Queries) (err error) {
		rs, err = qs.VsxHeldFile(ctx, q.VsxHeldFileParams{RepoID: repoID, Folded: folded, Version: version, Platform: platform})
		return err
	})
	if err != nil || len(rs) == 0 {
		return rows.Held{}, false, err
	}
	h := rows.Held{Trashed: rs[0].Trashed}
	copy(h.SHA256[:], rs[0].BlobSha256)
	return h, true, nil
}

// PutPublished implements the port.
func (s *Store) PutPublished(ctx context.Context, tx meta.Tx, repoID int64, folded string, v rows.Version, f rows.File) error {
	err := s.run(ctx, tx, func(qs *q.Queries) error {
		e := f.Contents.Extension(folded)
		err := qs.VsxEnsureExtension(ctx, q.VsxEnsureExtensionParams{
			RepoID: repoID, Folded: folded, Namespace: e.Namespace, Name: e.Name, DisplayName: e.DisplayName, Facts: facts(e.Facts),
		})
		if err != nil {
			return err
		}
		return qs.VsxPutVersion(ctx, versionParams(repoID, folded, "", v))
	})
	if err != nil {
		return err
	}
	if err := s.PutFile(ctx, tx, repoID, folded, f); err != nil {
		return err
	}
	return s.settle(ctx, tx, repoID, folded)
}

// settle writes the extension's row as its newest live version says it; nothing for an extension without one.
func (s *Store) settle(ctx context.Context, tx meta.Tx, repoID int64, folded string) error {
	var raw []json.RawMessage
	err := s.run(ctx, tx, func(qs *q.Queries) (err error) {
		raw, err = qs.VsxNewestContents(ctx, q.VsxNewestContentsParams{RepoID: repoID, Folded: folded})
		return err
	})
	if err != nil || len(raw) == 0 {
		return err
	}
	var c rows.Contents
	if err := json.Unmarshal(raw[0], &c); err != nil {
		return err
	}
	return s.MirrorExtension(ctx, tx, repoID, c.Extension(folded))
}

// FileByItem implements the port.
func (s *Store) FileByItem(ctx context.Context, tx meta.Tx, repoID, itemID int64) (rows.Source, bool, error) {
	var rs []q.VsxFileByItemRow
	err := s.run(ctx, tx, func(qs *q.Queries) (err error) {
		rs, err = qs.VsxFileByItem(ctx, q.VsxFileByItemParams{RepoID: repoID, ItemID: itemID})
		return err
	})
	if err != nil || len(rs) == 0 {
		return rows.Source{}, false, err
	}
	r := rs[0]
	out := rows.Source{Folded: r.Folded, File: rows.File{ItemID: itemID, Version: r.Version, Platform: r.Platform, Assets: r.Assets}}
	if err := json.Unmarshal(r.Contents, &out.Contents); err != nil {
		return rows.Source{}, false, err
	}
	copy(out.SHA256[:], r.BlobSha256)
	return out, true, nil
}

// LiveFiles implements the port.
func (s *Store) LiveFiles(ctx context.Context, tx meta.Tx, repoID int64, folded string) ([]rows.LiveFile, error) {
	var out []rows.LiveFile
	err := s.run(ctx, tx, func(qs *q.Queries) error {
		rs, err := qs.VsxLiveFiles(ctx, q.VsxLiveFilesParams{RepoID: repoID, Folded: folded})
		out = make([]rows.LiveFile, 0, len(rs))
		for _, r := range rs {
			out = append(out, rows.LiveFile{Version: r.Version, Platform: r.Platform, Path: r.Path})
		}
		return err
	})
	return out, err
}

// VersionCounts implements the port.
func (s *Store) VersionCounts(ctx context.Context, tx meta.Tx, repoID int64, folded, version string) (live, trashed int64, err error) {
	err = s.run(ctx, tx, func(qs *q.Queries) error {
		r, err := qs.VsxVersionCounts(ctx, q.VsxVersionCountsParams{RepoID: repoID, Folded: folded, Version: version})
		live, trashed = r.Live, r.Trashed
		return err
	})
	return live, trashed, err
}

// RemoveFiles implements the port: a file's row goes with its item (the cascade of vsx_files), so what is left to do is the versions
// without a file, an extension without a version and, in a local repository, the extension's row.
func (s *Store) RemoveFiles(ctx context.Context, tx meta.Tx, repoID int64, local bool, folded string, _ []int64, trashed bool) error {
	if !trashed {
		err := s.run(ctx, tx, func(qs *q.Queries) error {
			if err := qs.VsxDropUnheld(ctx, q.VsxDropUnheldParams{RepoID: repoID, Folded: folded}); err != nil {
				return err
			}
			return qs.VsxDropBareExtensions(ctx, q.VsxDropBareExtensionsParams{RepoID: repoID, Folded: []string{folded}})
		})
		if err != nil {
			return err
		}
	}
	if !local {
		return nil
	}
	return s.settle(ctx, tx, repoID, folded)
}

// RestoreFiles implements the port: a restored item's rows stayed, so only the extension's may name an older version.
func (s *Store) RestoreFiles(ctx context.Context, tx meta.Tx, repoID int64, local bool, folded string, _ []int64) error {
	if !local {
		return nil
	}
	return s.settle(ctx, tx, repoID, folded)
}

// Search implements the port.
func (s *Store) Search(ctx context.Context, repoID int64, in rows.Search) ([]rows.Hit, error) {
	var out []rows.Hit
	err := s.run(ctx, nil, func(qs *q.Queries) error {
		rs, err := qs.VsxSearch(ctx, q.VsxSearchParams{
			RepoID: repoID, Platform: in.Platform, Text: textfold.Pattern(in.Text), Category: textfold.Pattern(in.Category),
			Tag: textfold.Pattern(in.Tag),
		})
		out = make([]rows.Hit, 0, len(rs))
		for _, r := range rs {
			out = append(out, rows.Hit{Folded: r.Folded, DisplayName: r.DisplayName, PublishedAt: time.UnixMicro(r.PublishedAtUs).UTC()})
		}
		return err
	})
	return out, err
}

// Malicious implements the port.
func (s *Store) Malicious(ctx context.Context, repoID int64) ([]string, error) {
	var out []string
	err := s.run(ctx, nil, func(qs *q.Queries) (err error) {
		out, err = qs.VsxMalicious(ctx, repoID)
		return err
	})
	return out, err
}

// RecordPublished writes package.published of a published .vsix, with the guards of a first version (audit.PublishGuards: the auto
// claim's outcome, an undetermined shadowing check), and repository.remote_package_shadowed when the version shadows a remote member's
// package on the strength of manage (R-REPO-048), in the transaction of the publish.
func (s *Store) RecordPublished(ctx context.Context, tx meta.Tx, in rows.Published) error {
	if s.o.Recorder == nil {
		return nil
	}
	details := audit.Published{
		Package: in.Name, Version: in.Version, Files: []audit.PublishedFile{audit.File(in.Path, in.SHA256, in.Size)},
		// The version is the unit its files' events name, so that the audit log shows the .vsix files of its platforms as one row
		// (R-OPS-056).
		Format: "vsx", Unit: in.Name + "@" + in.Version, CopiedFrom: in.CopiedFrom,
	}
	details.Guards(in.Claim, in.ShadowUndetermined)
	raw, err := details.Data()
	if err != nil {
		return err
	}
	if err := s.o.Recorder.RecordTx(ctx, tx, s.event(ctx, audit.EventPackagePublished, in, raw)); err != nil {
		return err
	}
	if len(in.Shadowed) == 0 {
		return nil
	}
	exposure := make([]map[string]string, len(in.Shadowed))
	for i, p := range in.Shadowed {
		exposure[i] = map[string]string{"virtual": p.Virtual, "remote": p.Remote}
	}
	if raw, err = json.Marshal(map[string]any{"package": in.Name, "exposure": exposure}); err != nil {
		return err
	}
	return s.o.Recorder.RecordTx(ctx, tx, s.event(ctx, audit.EventRepositoryRemotePackageShadowed, in, raw))
}

func (s *Store) event(ctx context.Context, typ string, in rows.Published, details []byte) audit.Event {
	ev := audit.Event{
		Type: typ, Outcome: audit.Success,
		Subject:    audit.Subject{Kind: "package", Name: in.RepoKey + "/" + in.Name},
		Repository: in.RepoKey, Path: in.Name, Details: details,
	}
	if s.o.Source != nil {
		ev.Source = s.o.Source(ctx)
	}
	ev.Actor = s.actorOf(ctx, in.Actor)
	return ev
}

// actorOf describes the actor of an event by the principal's id: the actor of the request when it is that principal, else a user with
// that id.
func (s *Store) actorOf(ctx context.Context, id string) audit.Actor {
	if s.o.Actor != nil {
		if a := s.o.Actor(ctx); a.Kind != "" && a.ID == id {
			return a
		}
	}
	if id == "" {
		return audit.Actor{Kind: "system", Name: "vsx"}
	}
	return audit.Actor{Kind: "user", ID: id}
}
