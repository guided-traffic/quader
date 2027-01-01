package deb

import (
	"context"

	"github.com/guided-traffic/quader/internal/formats/deb/rows"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// FileParses lists the indexes that could list a package file of the scope and have no rows of the hash the current release of their
// directory names, in every release directory of the remote (R-DEB-022, Q-DEB-160), each with where its deb-remote-parse stands
// (Q-DEB-163). A port without a queue (the restore's commands) lists none.
func (s remoteStore) FileParses(ctx context.Context, sc rows.FileScope) ([]rows.IndexParse, error) {
	if s.o.Jobs == nil {
		return nil, nil
	}
	list, err := s.fileParses(ctx, sc)
	if err != nil || len(list) == 0 {
		return nil, err
	}
	keys := make([]string, len(list))
	for i, a := range list {
		keys[i] = parseDedupKey(a.RepoID, a.Dir, a.Path)
	}
	var states []q.DebRemoteParseStatesRow
	if err := s.g().read(ctx, nil, func(qs *q.Queries) error {
		var err error
		states, err = qs.DebRemoteParseStates(ctx, keys)
		return err
	}); err != nil {
		return nil, err
	}
	by := make(map[string]rows.ParseState, len(states))
	for _, st := range states {
		switch {
		case st.Runs:
			by[st.Key] = rows.ParseRuns
		case st.Retries:
			by[st.Key] = rows.ParseRetries
		}
	}
	out := make([]rows.IndexParse, len(list))
	for i, a := range list {
		out[i] = rows.IndexParse{Dir: a.Dir, Path: a.Path, State: by[keys[i]]}
	}
	return out, nil
}

// Offline reports whether the installation asks no upstream now ([Options.Offline]).
func (s remoteStore) Offline() bool { return s.o.Offline != nil && s.o.Offline() }

// QueueParses enqueues deb-remote-parse for the indexes of the repository in one transaction. The run reads the release again when its
// document is gone (usableRelease) and fetches the index through the background path, as for a client's fetch of the index. The enqueue
// keeps the run time of a parse that waits for its retry (EnqueueSpec.KeepRetry, Q-DEB-163): one that another replica queued and that
// failed after FileParses read it keeps its backoff.
func (s remoteStore) QueueParses(ctx context.Context, repoID int64, list []rows.IndexParse) error {
	if s.o.Jobs == nil || len(list) == 0 {
		return nil
	}
	return s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		for _, p := range list {
			spec := parseSpec(ParseArgs{RepoID: repoID, Dir: p.Dir, Path: p.Path})
			spec.KeepRetry = true
			if _, err := s.o.Jobs.Enqueue(ctx, tx, spec); err != nil {
				return err
			}
		}
		return nil
	})
}

// fileParses lists the parses of the indexes that could list a package file of the scope (rows.IndexesForFile) and have no rows of the
// hash the current release of their directory names.
func (s remoteStore) fileParses(ctx context.Context, sc rows.FileScope) ([]ParseArgs, error) {
	var files []q.DebRemoteFilesOfComponentRow
	var parsed []q.DebRemoteIndexesOfDirsRow
	err := s.g().read(ctx, nil, func(qs *q.Queries) error {
		var err error
		files, err = qs.DebRemoteFilesOfComponent(ctx, q.DebRemoteFilesOfComponentParams{
			RepoID: sc.RepoID, AnyComponent: sc.AnyComponent, Component: sc.Component,
		})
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
		for _, ref := range rows.IndexesForFile(list, sc) {
			if sha, ok := have[[2]string{dir, ref.Path}]; !ok || sha != ref.SHA256 {
				out = append(out, ParseArgs{RepoID: sc.RepoID, Dir: dir, Path: ref.Path})
			}
		}
	}
	return out, nil
}
