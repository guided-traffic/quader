// Package scripts keeps the scripts package files carry, which run on the machine that installs a package or builds with it (api-and-ui.md
// R-UI-221): the tables item_scripts and item_script_reads (migration 00400), one pair for every format. A format hands [Put] the scripts
// it read of a stored file, each made by internal/formats/scripttext, in the transaction that stores the file (formats.PackageWriter's
// SetScripts) or in that of the job that read it. [Files] and [Of] are what the API answers, [Names] what a version runs.
package scripts

import (
	"context"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/scripttext"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/storedtext"
)

// Queries returns the statements of the transaction tx.
func Queries(tx meta.Tx) (*q.Queries, error) {
	ptx, ok := postgres.Unwrap(tx)
	if !ok {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "scripts: the transaction is not a PostgreSQL transaction")
	}
	return q.New(ptx), nil
}

// Put replaces what is known of the scripts of a stored file, in the transaction of qs. read is false for a package file that could not be
// read to the end of its scripts: then nothing is kept of them. sha256 is the content they were read from, so that a file whose bytes
// changed meanwhile keeps no script of the bytes before; nil says that they are the bytes the item holds in this transaction. A file that
// is gone writes nothing. The mark is written first, which holds every other writer of the file until the transaction ends.
func Put(ctx context.Context, qs *q.Queries, itemID int64, sha256 []byte, read bool, list []scripttext.Script) error {
	list, fits := storable(list)
	state := scripttext.Read
	if !read || !fits {
		state, list = scripttext.Unread, nil
	}
	n, err := qs.ItemScriptsMark(ctx, q.ItemScriptsMarkParams{ItemID: itemID, Sha256: sha256, State: state})
	if err != nil || n == 0 {
		return err
	}
	if err := qs.ItemScriptsClear(ctx, itemID); err != nil || len(list) == 0 {
		return err
	}
	p := q.ItemScriptsPutParams{ItemID: itemID}
	for _, x := range list {
		p.Names, p.Interpreters, p.Kinds = append(p.Names, x.Name), append(p.Interpreters, x.Interpreter), append(p.Kinds, x.Kind)
		p.Sizes, p.Bodies = append(p.Sizes, x.Size), append(p.Bodies, x.Text)
		//nolint:gosec // each counts characters of a text of at most scripttext.Max bytes
		p.LineCounts, p.Bidis, p.ControlCounts = append(p.LineCounts, int32(x.Lines)), append(p.Bidis, int32(x.Bidi)), append(p.ControlCounts, int32(x.Controls))
	}
	return qs.ItemScriptsPut(ctx, p)
}

// storable are the scripts with names the table takes. fits is false for a file of more than [scripttext.MaxScripts] scripts or with a
// name or an interpreter over its bound: a part of them would read as if it were all, so the file counts as unread.
func storable(in []scripttext.Script) (out []scripttext.Script, fits bool) {
	if len(in) > scripttext.MaxScripts {
		return nil, false
	}
	out = make([]scripttext.Script, 0, len(in))
	for _, x := range in {
		x.Name, x.Interpreter = storedtext.Clean(x.Name), storedtext.Clean(x.Interpreter)
		if x.Name == "" || len(x.Name) > scripttext.MaxName || len(x.Interpreter) > scripttext.MaxInterpreter {
			return nil, false
		}
		out = append(out, x)
	}
	return out, true
}

// File is a live file of a version with the state of the reading of its scripts (scripttext.Pending, Read or Unread).
type File struct {
	ItemID      int64
	Path, State string
}

// Files are the live files of a version in a repository, by path, with the state of the reading of their scripts, and the version's id; no
// file for a version the repository does not hold.
func Files(ctx context.Context, qs *q.Queries, repoID int64, pkg, version string) (id int64, files []File, err error) {
	rows, err := qs.ItemScriptFiles(ctx, q.ItemScriptFilesParams{RepoID: repoID, Package: pkg, Version: version})
	for _, r := range rows {
		id = r.VersionID
		f := File{ItemID: r.ItemID, Path: r.Path, State: r.State}
		if f.State == "" {
			f.State = scripttext.Pending
		}
		files = append(files, f)
	}
	return id, files, err
}

// Of are the scripts of a live file in the format's order with the state of their reading; a file that is not read has none.
func Of(ctx context.Context, qs *q.Queries, itemID int64) (state string, list []scripttext.Script, err error) {
	rows, err := qs.ItemScripts(ctx, itemID)
	state = scripttext.Pending
	for _, r := range rows {
		if state = r.State; r.Name == "" {
			continue
		}
		list = append(list, scripttext.Script{
			Name: r.Name, Interpreter: r.Interpreter, Kind: r.Kind, Size: r.Size, Text: r.Body, Lines: int(r.Lines), Bidi: int(r.Bidi), Controls: int(r.Controls),
		})
	}
	return state, list, err
}

// Names are the names of the scripts over the files of each version, each once in the given order of the format, for a version whose
// every live file is read; any other version is absent, since a script of the file not read would be missing from the list.
func Names(ctx context.Context, qs *q.Queries, order []string, versionIDs []int64) (map[int64][]string, error) {
	rows, err := qs.ItemScriptNames(ctx, versionIDs)
	if err != nil {
		return nil, err
	}
	return overFiles(order, rows), nil
}

func overFiles(order []string, rows []q.ItemScriptNamesRow) map[int64][]string {
	files, unknown := map[int64][][]string{}, map[int64]bool{}
	for _, r := range rows {
		files[r.VersionID] = append(files[r.VersionID], r.Names)
		unknown[r.VersionID] = unknown[r.VersionID] || !r.Known
	}
	out := make(map[int64][]string, len(files))
	for id, names := range files {
		if !unknown[id] {
			out[id] = scripttext.Names(order, names...)
		}
	}
	return out
}
