package vsx

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/vsx/platform"
	"github.com/guided-traffic/quader/internal/formats/vsx/rows"
	"github.com/guided-traffic/quader/internal/formats/vsx/version"
)

// Removing from a repository and restoring into it (R-VSX-029). `ovsx unpublish`, a delete on the screen, a path of /files/, a cleanup
// rule, a move and the purge of the trash all reach the storage hook below in the transaction of the removal, and so does a restore:
//
//	trash    ─▶ the rows stay, and no answer names the version, as every read asks for its live item; the generic version goes to the
//	            trash with its last live .vsix
//	delete   ─▶ the file's row goes with its item, the version's when no .vsix of it is left, live or in the trash: the version is free
//	move        for a publish of any bytes (Q-VSX-26)
//	purge
//	restore  ─▶ the version is named again with the same facts and time
//
// Each raises the package's revision, and a local extension's own row follows its newest live version.

var (
	_ formats.ItemsRestorer = (*Format)(nil)
	_ formats.RemovalLocker = (*Format)(nil)
)

// maxDeleteBody bounds the body of an unpublish and of a namespace's creation: 1 MiB names every version of a large extension.
const maxDeleteBody = 1 << 20

// targetVersion is an entry of an unpublish's list: a version, of one target platform or, without one, of every platform.
type targetVersion struct {
	Version        string `json:"version"`
	TargetPlatform string `json:"targetPlatform"`
}

// successBody is Open VSX's ResultJson of a write that succeeded, which ovsx prints.
type successBody struct {
	Success string `json:"success"`
}

// handleDelete is POST api/<ns>/<ext>/delete, as `ovsx unpublish` sends it: allVersions=true for the whole extension, or a JSON list of
// versions and platforms. The .vsix files go to the trash (R-STOR-022) in one transaction, decided one by one; one the caller may not
// delete refuses the whole request. The answer names each version deleted, none where the repository holds none of them.
func (f *Format) handleDelete(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	e, ok := extensionOf(rq.Params.Get(paramNS), rq.Params.Get(paramExt))
	if !ok {
		return notFound("extension " + short(rq.Params.Get(paramID)))
	}
	target := formats.Target{Package: e.id(), Path: e.document(), Actions: []formats.Action{formats.ActionDelete}}
	if err := rq.Host.Authorize(ctx, rq, target); err != nil {
		return err
	}
	want, err := deleteWanted(rq)
	if err != nil {
		return err
	}
	st, err := portOf(rq.Host.FormatData(ID))
	if err != nil {
		return err
	}
	repo := rq.RepoRef()
	if _, found, err := rq.Host.Packages().Package(ctx, repo, e.id()); err != nil {
		return err
	} else if !found {
		return writeResult(w, http.StatusOK, successBody{})
	}
	var lines []string
	err = rq.Host.Write(ctx, rq, func(tx formats.Tx, pw formats.PackageWriter) error {
		lines = nil
		if _, _, err := pw.EnsureLocked(ctx, repo, e.id(), e.id()); err != nil {
			return err
		}
		if err := pw.Claim(ctx, target, formats.OwnershipWrite{}); err != nil {
			return err
		}
		live, err := st.LiveFiles(ctx, tx, repo.ID, e.id())
		if err != nil {
			return err
		}
		var paths []string
		for _, l := range live {
			if want(l) {
				paths = append(paths, l.Path)
				lines = append(lines, "Deleted "+versionName(location{ext: e, version: l.Version, platform: platform.Platform(l.Platform)}))
			}
		}
		if len(paths) == 0 {
			return nil
		}
		allowed, err := rq.Host.PathsAllowed(ctx, rq, formats.ActionDelete, paths)
		if err != nil {
			return err
		}
		if len(allowed) != len(paths) || slices.Contains(allowed, false) {
			return errs.E(errs.Forbidden, errs.CodeForbidden, "You may not delete every version named; nothing was deleted.")
		}
		return pw.DeleteItems(ctx, repo, paths...)
	})
	if err != nil {
		return err
	}
	return writeResult(w, http.StatusOK, successBody{Success: strings.Join(lines, "\n")})
}

// deleteWanted reads which .vsix files an unpublish names.
func deleteWanted(rq *formats.Request) (func(rows.LiveFile) bool, error) {
	if rq.URL.Query().Get("allVersions") == allTrue {
		return func(rows.LiveFile) bool { return true }, nil
	}
	var list []targetVersion
	if err := readJSONBody(rq.Body, &list); err != nil || len(list) == 0 {
		return nil, errs.E(errs.Invalid, errs.CodeInvalid,
			`An unpublish names its versions: allVersions=true, or a JSON list of {"version", "targetPlatform"}.`, errs.WithCause(err))
	}
	named := map[targetVersion]bool{}
	for _, t := range list {
		if _, err := version.Parse(t.Version); err != nil {
			return nil, err
		}
		if t.TargetPlatform != "" {
			if _, err := platform.Parse(t.TargetPlatform); err != nil {
				return nil, err
			}
		}
		named[t] = true
	}
	return func(l rows.LiveFile) bool {
		return named[targetVersion{Version: l.Version}] || named[targetVersion{Version: l.Version, TargetPlatform: l.Platform}]
	}, nil
}

// readJSONBody reads a request's body of at most maxDeleteBody bytes as one JSON value.
func readJSONBody(r io.Reader, v any) error {
	b, err := io.ReadAll(io.LimitReader(r, maxDeleteBody+1))
	if err != nil {
		return err
	}
	if len(b) > maxDeleteBody {
		return errs.E(errs.TooLarge, errs.CodeTooLarge, "The body is larger than 1 MiB.")
	}
	return json.Unmarshal(b, v)
}

// removedFile is a .vsix among the items of a removal or a restore.
type removedFile struct {
	item    int64
	loc     location
	version formats.VersionID
}

// filesOf picks the .vsix files of an event's items by extension, and the extensions in order; any other path is none of a version.
func filesOf(items []formats.RemovedItem) (map[string][]removedFile, []string) {
	out := map[string][]removedFile{}
	var ids []string
	for _, it := range items {
		l, ok := parseStored(it.Item.Path)
		if !ok || l.kind != fileVSIX {
			continue
		}
		id := l.ext.id()
		if _, ok := out[id]; !ok {
			ids = append(ids, id)
		}
		out[id] = append(out[id], removedFile{item: it.Item.ID, loc: l, version: it.Version})
	}
	slices.Sort(ids)
	return out, ids
}

func itemIDs(files []removedFile) []int64 {
	out := make([]int64, len(files))
	for i, r := range files {
		out[i] = r.item
	}
	return out
}

// LockRemoval takes the package rows of the extensions whose .vsix files a removal or a restore takes, in the IDs' order, before the item
// store changes the files' rows: a publish writes its file and then takes the package row in OnCommit, so a removal that changed rows
// first and locked in its hook could wait for a publish that waits for it.
func (f *Format) LockRemoval(ctx context.Context, _ formats.Tx, w formats.PackageWriter, repo formats.RepoRef, paths []string) error {
	var ids []string
	for _, p := range paths {
		if l, ok := parseStored(p); ok && l.kind == fileVSIX && !slices.Contains(ids, l.ext.id()) {
			ids = append(ids, l.ext.id())
		}
	}
	slices.Sort(ids)
	for _, id := range ids {
		if _, _, err := w.EnsureLocked(ctx, repo, id, id); err != nil {
			return err
		}
	}
	return nil
}

// OnItemsRemoved runs in the transaction that removed .vsix files (R-VSX-029): the format's rows follow, and a version goes with the last
// of its live .vsix files, to the trash while one of them lies there, for good when none is left.
func (f *Format) OnItemsRemoved(ctx context.Context, tx formats.Tx, e formats.ItemsEvent) error {
	return eachExtension(ctx, e, func(st Store, id string, files []removedFile) error {
		if err := st.RemoveFiles(ctx, tx, e.Repo.ID, e.Repo.Class == formats.Local, id, itemIDs(files), e.Reason == "trash"); err != nil {
			return err
		}
		done := map[formats.VersionID]bool{}
		for _, r := range files {
			if r.version == 0 || done[r.version] {
				continue
			}
			done[r.version] = true
			live, trashed, err := st.VersionCounts(ctx, tx, e.Repo.ID, id, r.loc.version)
			if err != nil {
				return err
			}
			if live > 0 {
				continue
			}
			if err := e.Packages.TrashOrDeleteVersion(ctx, r.version, trashed == 0); err != nil {
				return err
			}
		}
		return nil
	})
}

// OnItemsRestored runs in the transaction that restored .vsix files from the trash (R-VSX-029, storage.md R-STOR-022): their rows stayed
// and the item store brings the version back, so the answers name it again with the same facts and time.
func (f *Format) OnItemsRestored(ctx context.Context, tx formats.Tx, e formats.ItemsEvent) error {
	return eachExtension(ctx, e, func(st Store, id string, files []removedFile) error {
		return st.RestoreFiles(ctx, tx, e.Repo.ID, e.Repo.Class == formats.Local, id, itemIDs(files))
	})
}

// eachExtension runs fn for the .vsix files of each extension of an event under the package row's lock, and raises its revision.
func eachExtension(ctx context.Context, e formats.ItemsEvent, fn func(st Store, id string, files []removedFile) error) error {
	groups, ids := filesOf(e.Items)
	if len(ids) == 0 {
		return nil
	}
	st, err := portOf(e.Data)
	if err != nil {
		return err
	}
	for _, id := range ids {
		pkg, _, err := e.Packages.EnsureLocked(ctx, e.Repo, id, id)
		if err != nil {
			return err
		}
		if err := fn(st, id, groups[id]); err != nil {
			return err
		}
		if _, _, err := e.Packages.BumpRevision(ctx, pkg); err != nil {
			return err
		}
	}
	return nil
}
