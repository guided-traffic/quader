package deb

import (
	"context"

	"github.com/guided-traffic/quader/internal/formats/deb/rows"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// ParseForFile enqueues deb-remote-parse for every index that could list a package file of the scope and has no rows of the hash the
// current release of its directory names, in every release directory of the remote (R-DEB-022, Q-DEB-160), and reports whether it
// enqueued any. The run reads the release again when its document is gone (usableRelease) and fetches the index through the background
// path, as for a client's fetch of the index. A port without a queue (the restore's commands) parses nothing.
func (s remoteStore) ParseForFile(ctx context.Context, sc rows.FileScope) (bool, error) {
	if s.o.Jobs == nil {
		return false, nil
	}
	list, err := s.fileParses(ctx, sc)
	if err != nil || len(list) == 0 {
		return false, err
	}
	err = s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		for _, a := range list {
			if _, err := s.o.Jobs.Enqueue(ctx, tx, parseSpec(a)); err != nil {
				return err
			}
		}
		return nil
	})
	return err == nil, err
}

// FileParseState reports where the parses ParseForFile would enqueue for the scope stand (rows.ParseState): one that runs, waits for its
// first attempt or is due outweighs one that waits for its retry; none of either, as for an index without its rows whose job ended (no key
// verifies its release) or one with no attempt left, is ended.
func (s remoteStore) FileParseState(ctx context.Context, sc rows.FileScope) (rows.ParseState, error) {
	if s.o.Jobs == nil {
		return rows.ParseEnded, nil
	}
	list, err := s.fileParses(ctx, sc)
	if err != nil || len(list) == 0 {
		return rows.ParseEnded, err
	}
	keys := make([]string, len(list))
	for i, a := range list {
		keys[i] = parseDedupKey(a.RepoID, a.Dir, a.Path)
	}
	var st q.DebRemoteParseStateRow
	err = s.g().read(ctx, nil, func(qs *q.Queries) error {
		var err error
		st, err = qs.DebRemoteParseState(ctx, keys)
		return err
	})
	switch {
	case err != nil:
		return rows.ParseEnded, err
	case st.Runs:
		return rows.ParseRuns, nil
	case st.Retries:
		return rows.ParseRetries, nil
	}
	return rows.ParseEnded, nil
}

// fileParses lists the parses of the indexes that could list a package file of the scope (rows.IndexesForFile) and have no rows of the
// hash the current release of their directory names.
func (s remoteStore) fileParses(ctx context.Context, sc rows.FileScope) ([]ParseArgs, error) {
	var files []q.DebRemoteFilesOfComponentRow
	var parsed []q.DebRemoteIndexesOfDirsRow
	err := s.g().read(ctx, nil, func(qs *q.Queries) error {
		var err error
		files, err = qs.DebRemoteFilesOfComponent(ctx, q.DebRemoteFilesOfComponentParams{RepoID: sc.RepoID, Component: sc.Component})
		if err != nil || len(files) == 0 {
			return err
		}
		var dirs []string
		for _, f := range files {
			if len(dirs) == 0 || dirs[len(dirs)-1] != f.Dir {
				dirs = append(dirs, f.Dir)
			}
		}
		parsed, err = qs.DebRemoteIndexesOfDirs(ctx, q.DebRemoteIndexesOfDirsParams{RepoID: sc.RepoID, Dirs: dirs})
		return err
	})
	if err != nil {
		return nil, err
	}
	have := make(map[[2]string][32]byte, len(parsed))
	for _, p := range parsed {
		have[[2]string{p.Dir, p.Path}] = sum32(p.Sha256)
	}
	var out []ParseArgs
	for i := 0; i < len(files); {
		dir := files[i].Dir
		var list []rows.ReleaseFile
		for ; i < len(files) && files[i].Dir == dir; i++ {
			list = append(list, rows.ReleaseFile{Path: files[i].Path, SHA256: sum32(files[i].Sha256), Size: files[i].Size})
		}
		for _, ref := range rows.IndexesForFile(list, sc.Component, sc.Architecture) {
			if sha, ok := have[[2]string{dir, ref.Path}]; !ok || sha != ref.SHA256 {
				out = append(out, ParseArgs{RepoID: sc.RepoID, Dir: dir, Path: ref.Path})
			}
		}
	}
	return out, nil
}
