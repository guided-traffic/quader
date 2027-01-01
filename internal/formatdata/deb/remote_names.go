package deb

import (
	"context"
	"path"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/formats/deb/rows"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// The shadowing check of what a remote stores (formats/debian.md R-DEB-023). HoldsName is asked of every remote whose rows do not list the
// name (Q-DEB-301, Q-DEB-105270): a virtual repository lists a held file whatever the upstream's index lists now (R-DEB-025). An offline
// remote serves what it stores, so a scope that ServesName leaves unknown is settled by the indexes stored of it (Q-DEB-300):
//
//	a generation of an index of the scope is pending  ─▶ unknown: the parse goes on
//	a stored index of the scope without rows          ─▶ unknown: its parse needs no upstream
//	neither                                           ─▶ not served: no index the remote stores could list the name

// indexCopies are the places a copy of one unparsed index can be stored at, each with the digests that make the file there a copy of it;
// none is any file.
type indexCopies map[string][][32]byte

// add adds the plain path of an index variant of a directory and its by-hash directories.
func (c indexCopies) add(dir, file string, sha ...[32]byte) {
	at := join(dir, file)
	for _, place := range []string{at, path.Dir(at) + "/by-hash/SHA256", path.Dir(at) + "/by-hash/SHA512"} {
		c[place] = append(c[place], sha...)
	}
}

// HoldsName implements the port.
func (s remoteStore) HoldsName(ctx context.Context, sc rows.NameScope) (held bool, err error) {
	err = s.g().read(ctx, nil, func(qs *q.Queries) (err error) {
		held, err = qs.DebRemoteHoldsName(ctx, q.DebRemoteHoldsNameParams{
			RepoID: sc.RepoID, Name: sc.Name, Suites: sc.Suites, Components: sc.Components, Architectures: sc.Architectures,
			RecordedOnly: sc.RecordedOnly,
		})
		return err
	})
	return held, err
}

// ServesStoredName implements the port.
func (s remoteStore) ServesStoredName(ctx context.Context, sc rows.NameScope) (served, known bool, err error) {
	if sc, err = s.withRemote(ctx, sc); err != nil {
		return false, false, err
	}
	dirs := scopeDirs(sc)
	st, err := s.settled(ctx, sc, dirs)
	if err != nil {
		return false, false, err
	}
	if len(st.open) > 0 {
		if waits, err := s.storedUnparsed(ctx, sc, st.open); err != nil || waits {
			return false, false, err
		}
	}
	served, err = s.listed(ctx, sc, dirs) // after the state of the parses: one that ended since ServesName asked has its rows now
	return served, err == nil, err
}

// storedUnparsed reports whether an index of the scope below the directories is being parsed, or is stored and has no rows.
func (s remoteStore) storedUnparsed(ctx context.Context, sc rows.NameScope, dirs []string) (bool, error) {
	var pending []q.DebRemotePendingIndexesRow
	var files []q.DebRemoteFilesOfDirsRow
	var parsed []q.DebRemoteIndexesOfDirsRow
	var stored []q.DebRemoteStoredCopiesRow
	var copies indexCopies
	err := s.g().read(ctx, nil, func(qs *q.Queries) error {
		var err error
		if pending, err = qs.DebRemotePendingIndexes(ctx, q.DebRemotePendingIndexesParams{RepoID: sc.RepoID, Dirs: dirs}); err != nil {
			return err
		}
		if files, err = qs.DebRemoteFilesOfDirs(ctx, q.DebRemoteFilesOfDirsParams{RepoID: sc.RepoID, Dirs: dirs}); err != nil {
			return err
		}
		if parsed, err = qs.DebRemoteIndexesOfDirs(ctx, q.DebRemoteIndexesOfDirsParams{RepoID: sc.RepoID, Dirs: dirs}); err != nil {
			return err
		}
		copies = unparsedCopies(sc, dirs, files, parsed)
		places := make([]string, 0, len(copies))
		for p := range copies {
			places = append(places, p)
		}
		stored, err = qs.DebRemoteStoredCopies(ctx, q.DebRemoteStoredCopiesParams{RepoID: sc.RepoID, Paths: places, Folders: places})
		return err
	})
	if err != nil {
		return false, err
	}
	return slices.ContainsFunc(pending, func(p q.DebRemotePendingIndexesRow) bool {
		return !rows.IsSources(p.Path) && rows.InScope(p.Path, sc.Components, sc.Architectures)
	}) || slices.ContainsFunc(stored, func(c q.DebRemoteStoredCopiesRow) bool {
		want := copies[c.Place]
		return len(want) == 0 || slices.Contains(want, sum32(c.Sha256))
	}), nil
}

// unparsedCopies are the places of the scope's indexes below the directories that have no rows: of a directory whose release is
// recorded, every variant the release lists of an index whose preferred one is not parsed, by its digest; of any other directory every
// index file the scope could have, whatever its bytes are. A copy of an index an earlier release listed is none: no parse reads it.
func unparsedCopies(sc rows.NameScope, dirs []string, files []q.DebRemoteFilesOfDirsRow, parsed []q.DebRemoteIndexesOfDirsRow) indexCopies {
	out := indexCopies{}
	for _, dir := range dirs {
		var list []rows.ReleaseFile
		for _, f := range files {
			if f.Dir == dir {
				list = append(list, rows.ReleaseFile{Path: f.Path, SHA256: sum32(f.Sha256)})
			}
		}
		if len(list) == 0 {
			for _, base := range possibleIndexes(sc) {
				for _, suffix := range rows.IndexSuffixes() {
					out.add(dir, base+suffix)
				}
			}
			continue
		}
		for _, ref := range rows.PreferredIndexes(list, false) {
			if !rows.InScope(ref.Path, sc.Components, sc.Architectures) || slices.ContainsFunc(parsed, func(p q.DebRemoteIndexesOfDirsRow) bool {
				return p.Dir == dir && p.Path == ref.Path && sum32(p.Sha256) == ref.SHA256
			}) {
				continue
			}
			for _, f := range list {
				if strings.HasPrefix(f.Path, ref.Path) && slices.Contains(rows.IndexSuffixes(), f.Path[len(ref.Path):]) {
					out.add(dir, f.Path, f.SHA256)
				}
			}
		}
	}
	return out
}

// possibleIndexes are the Packages indexes a suite can have in the scope: one per component and architecture, all among them, and one at the
// top of the directory (rows.InScope).
func possibleIndexes(sc rows.NameScope) []string {
	out := []string{"Packages"}
	for _, c := range sc.Components {
		out = append(out, c+"/binary-all/Packages")
		for _, a := range sc.Architectures {
			out = append(out, c+"/binary-"+a+"/Packages")
		}
	}
	return out
}
