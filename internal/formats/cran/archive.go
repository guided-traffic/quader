package cran

import (
	"bytes"
	"cmp"
	"context"
	"log/slog"
	"net/http"
	"slices"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/cran/rds"
	"github.com/guided-traffic/quader/internal/formats/cran/rows"
	"github.com/guided-traffic/quader/internal/observability"
)

// Archived versions (R-CRAN-009, Q-CRAN-8, Q-CRAN-9): a source version that is not the newest of its name stays at
// src/contrib/<pkg>_<ver>.tar.gz and is also served at src/contrib/Archive/<pkg>/<pkg>_<ver>.tar.gz, an address of the same item, and
// listed in src/contrib/Meta/archive.rds, which remotes, renv and pak read to install a version by its number. Binaries are not archived.
//
//	GET src/contrib/Meta/archive.rds              ─▶ the directory's files ─▶ per name every version but the newest, oldest first
//	GET src/contrib/Archive/<pkg>/<pkg>_<ver>…    ─▶ the name's files ─▶ not the newest? the item at src/contrib/<file>

// fileMode is the mode archive.rds names for every file: Quader writes no file system, and R's own archive holds 0644.
const fileMode = 0o644

// handleArchiveIndex is GET and HEAD of src/contrib/Meta/archive.rds of a local repository (R-CRAN-009): rendered from the rows of
// src/contrib under its revision, for the caller's view and the endpoint's, as the index is (R-CRAN-008, R-CRAN-026). A remote's joins
// its upstream's (handleRemoteArchive, R-CRAN-018); a virtual's merges its members' by the choice of its source index (handleVirtualList,
// R-CRAN-020).
func (f *Format) handleArchiveIndex(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	switch rq.RepoRef().Class {
	case formats.Remote:
		return f.handleRemoteArchive(ctx, rq, w)
	case formats.Virtual:
		loc, _ := parsePath(archivePath)
		return f.handleVirtualList(ctx, rq, w, loc, mediaRDS)
	}
	view := filesView(rq)
	return serveList(ctx, rq, w, dirSources, rq.Path.Path, mediaRDS, func(ctx context.Context, st Store, filter nameFilter) (rendering, error) {
		a, rev, err := renderArchive(view.directory(func(begin func(rows.Revision) error, file func(*rows.File) error) error {
			return st.Directory(ctx, rq.RepoRef().ID, dirSources, begin, file)
		}), filter)
		if err != nil {
			return rendering{}, err
		}
		v, err := a.Value()
		if err != nil {
			return rendering{}, err
		}
		var buf bytes.Buffer
		if err := rds.Write(&buf, v); err != nil {
			return rendering{}, err
		}
		return rendering{body: buf.Bytes(), rev: rev}, nil
	})
}

// renderArchive reads the files of src/contrib and builds archive.rds for a caller (Q-CRAN-9): per name the filter lets pass, by name,
// the files of every version but the newest as R orders them (Q-CRAN-8), oldest upload first, each with its size and its upload's time
// as mtime, ctime and atime. A name with one version is not listed; a directory without an archived version gives the empty list.
func renderArchive(files func(begin func(rows.Revision) error, file func(*rows.File) error) error, filter nameFilter) (rds.Archive, rows.Revision, error) {
	var (
		out   rds.Archive
		rev   rows.Revision
		group []rows.File
		best  newest
	)
	flush := func() {
		if len(group) > 1 {
			out = append(out, archived(group, best.best))
		}
		group, best = group[:0], newest{}
	}
	begin := func(r rows.Revision) error {
		out, rev, group, best = nil, r, nil, newest{}
		return nil
	}
	file := func(f *rows.File) error {
		if filter != nil && !filter(f.Name) {
			return nil
		}
		if len(group) > 0 && group[0].Name != f.Name {
			flush()
		}
		c := *f
		c.Description = nil
		group = append(group, c)
		best.offer(&c)
		return nil
	}
	if err := files(begin, file); err != nil {
		return nil, rows.Revision{}, err
	}
	flush()
	if out == nil {
		out = rds.Archive{}
	}
	return out, rev, nil
}

// archived is the element of archive.rds of one name: its files but the newest, oldest upload first.
func archived(group []rows.File, newest *rows.File) rds.ArchivedPackage {
	fs := make([]rows.File, 0, len(group)-1)
	for _, f := range group {
		if f.ItemID != newest.ItemID {
			fs = append(fs, f)
		}
	}
	slices.SortFunc(fs, func(a, b rows.File) int {
		return cmp.Or(a.StoredAt.Compare(b.StoredAt), cmp.Compare(a.ItemID, b.ItemID))
	})
	p := rds.ArchivedPackage{Name: group[0].Name, Files: make([]rds.ArchivedFile, len(fs))}
	for i, f := range fs {
		t := rds.Seconds(f.StoredAt)
		p.Files[i] = rds.ArchivedFile{Path: f.Name + "/" + f.File, Size: float64(f.Size), Mode: fileMode, MTime: t, CTime: t, ATime: t}
	}
	return p
}

// handleArchived is GET and HEAD of src/contrib/Archive/<pkg>/<pkg>_<ver>.tar.gz of a local repository (R-CRAN-009): the stored source
// package of that version when it is not the newest of its name the request's view admits, with the answers of every download of it;
// 404 for that newest version, for a file the repository does not hold, and for a directory below Archive/ that is not the file's
// package. A remote serves the file stored at src/contrib/<file>, or fetches it (handleRemoteFile, Q-CRAN-65).
func (f *Format) handleArchived(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	loc, ok := parsePath(rq.Path.Path)
	if !ok || loc.kind != kindArchived {
		return notServed(rq.Path.Path)
	}
	// The read is decided on the file served, the source package at its upload path.
	served := dirSources + "/" + loc.file
	target := formats.Target{Package: loc.name, Version: loc.version, Path: served, Actions: []formats.Action{formats.ActionRead}}
	if err := rq.Host.Authorize(ctx, rq, target); err != nil {
		return err
	}
	if loc.name == "" || loc.sub != segArchive+"/"+loc.name {
		return notServed(rq.Path.Path)
	}
	switch rq.RepoRef().Class {
	case formats.Remote:
		return f.handleRemoteFile(ctx, rq, w, loc)
	case formats.Virtual:
		return f.handleVirtualFile(ctx, rq, w, loc)
	}
	st, err := hostPort(rq.Host)
	if err != nil {
		return err
	}
	fs, err := st.NameFiles(ctx, rq.RepoRef().ID, dirSources, loc.name)
	if err != nil {
		return err
	}
	fs = filesView(rq).keep(fs) // the newest is the newest the endpoint admits, as archive.rds lists it (R-CRAN-026)
	var best newest
	held := false
	for i := range fs {
		best.offer(&fs[i])
		held = held || fs[i].File == loc.file
	}
	if !held || best.best.File == loc.file {
		return notServed(rq.Path.Path)
	}
	it, found, err := rq.Host.Items().Stat(ctx, rq.RepoRef(), formats.Path{Path: served})
	if err != nil {
		return err
	}
	if !found || it.Folder {
		return notServed(rq.Path.Path)
	}
	return rq.Host.Items().Serve(ctx, rq, fileWriter{ResponseWriter: w}, it, formats.ServeStored)
}

// logOf is the request's logger, else the one its context carries (never the process's default, R-OPS-009).
func logOf(ctx context.Context, rq *formats.Request) *slog.Logger {
	if rq.Log != nil {
		return rq.Log
	}
	return observability.LoggerFrom(ctx)
}
