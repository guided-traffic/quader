package apk

import (
	"context"
	"maps"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/apk/rows"
)

// The remote's part of the twin (RemoteStore): the records of the stored indexes by path and their entries.

func (t *twin) RemoteIndex(_ context.Context, _ formats.Tx, _ int64, path string) (rows.RemoteIndex, bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	ix, ok := t.indexes[path]
	return ix, ok, nil
}

func (t *twin) PutRemoteIndex(_ context.Context, _ formats.Tx, _ int64, ix rows.RemoteIndex, es []rows.RemoteEntry) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.indexes == nil {
		t.indexes, t.entries = map[string]rows.RemoteIndex{}, map[string][]rows.RemoteEntry{}
	}
	t.indexes[ix.Path], t.entries[ix.Path] = ix, slices.Clone(es)
	return nil
}

func (t *twin) SetRemoteIndexKeys(_ context.Context, _ int64, path string, doc, keys [32]byte) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if ix, ok := t.indexes[path]; ok && ix.DocSHA256 == doc {
		ix.KeysSHA256 = keys
		t.indexes[path] = ix
	}
	return nil
}

func (t *twin) DropRemoteIndexes(_ context.Context, _ formats.Tx, _ int64, paths []string) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, p := range paths {
		delete(t.indexes, p)
		delete(t.entries, p)
	}
	return nil
}

// remoteRows are the entries of every stored index, in the order of their paths.
func (t *twin) remoteRows(keep func(rows.RemoteEntry) bool) []rows.RemoteEntry {
	t.mu.Lock()
	defer t.mu.Unlock()
	var out []rows.RemoteEntry
	for _, p := range sortedNames(t.entries) {
		for _, e := range t.entries[p] {
			if keep(e) {
				out = append(out, e)
			}
		}
	}
	return out
}

func (t *twin) RemoteFileEntries(_ context.Context, _ formats.Tx, _ int64, keys [32]byte, dir, name, version string) ([]rows.RemoteEntry, error) {
	return t.remoteRows(func(e rows.RemoteEntry) bool {
		return e.Dir == dir && e.Name == name && e.Version == version && t.indexes[e.IndexPath].KeysSHA256 == keys
	}), nil
}

func (t *twin) RemoteIndexPaths(context.Context, int64) ([]string, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return slices.Sorted(maps.Keys(t.indexes)), nil
}

func (t *twin) RemoteDirs(_ context.Context, _ int64) ([]string, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	var out []string
	for _, ix := range t.indexes {
		if !slices.Contains(out, ix.Dir) {
			out = append(out, ix.Dir)
		}
	}
	slices.Sort(out)
	return out, nil
}

func inDirs(dirs []string, dir string) bool { return len(dirs) == 0 || slices.Contains(dirs, dir) }

func (t *twin) RemoteNames(_ context.Context, _ int64, dirs []string, after string, limit int) ([]string, error) {
	var out []string
	for _, e := range t.remoteRows(func(e rows.RemoteEntry) bool { return inDirs(dirs, e.Dir) && e.Name > after }) {
		if !slices.Contains(out, e.Name) {
			out = append(out, e.Name)
		}
	}
	slices.Sort(out)
	return out[:min(len(out), limit)], nil
}

func (t *twin) RemoteSearch(_ context.Context, _ int64, dirs, words []string, after string, limit int) ([]string, error) {
	var out []string
	for _, e := range t.remoteRows(func(e rows.RemoteEntry) bool { return inDirs(dirs, e.Dir) && e.Name > after }) {
		all := true
		for _, w := range words {
			all = all && strings.Contains(strings.ToLower(e.Name), strings.ToLower(w))
		}
		if all && !slices.Contains(out, e.Name) {
			out = append(out, e.Name)
		}
	}
	slices.Sort(out)
	return out[:min(len(out), limit)], nil
}

func (t *twin) RemoteNameEntries(_ context.Context, _ int64, name string, dirs []string) ([]rows.RemoteEntry, error) {
	return t.remoteRows(func(e rows.RemoteEntry) bool { return e.Name == name && inDirs(dirs, e.Dir) }), nil
}
