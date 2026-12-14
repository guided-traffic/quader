package helm

import (
	"context"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/helm/rows"
)

// The remote's part of the twin (RemoteStore): the rows of helm_remote_entries by chart and canonical version.

func (t *twin) RemoteEntrySums(context.Context, formats.Tx, int64) (map[rows.EntryKey][32]byte, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	out := make(map[rows.EntryKey][32]byte, len(t.entries))
	for k, e := range t.entries {
		out[k] = e.Sum
	}
	return out, nil
}

func (t *twin) PutRemoteEntries(_ context.Context, _ formats.Tx, _ int64, es []rows.RemoteEntry) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.puts += len(es)
	for _, e := range es {
		t.entries[e.Key()] = e
	}
	return nil
}

func (t *twin) DropRemoteEntries(_ context.Context, _ formats.Tx, _ int64, keys []rows.EntryKey) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, k := range keys {
		delete(t.entries, k)
	}
	return nil
}

func (t *twin) RemoteEntry(_ context.Context, _ formats.Tx, _ int64, name, version string) (rows.RemoteEntry, bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	e, ok := t.entries[rows.EntryKey{Name: name, Version: version}]
	return e, ok, nil
}

func (t *twin) RemoteChartEntries(_ context.Context, _ int64, name string) ([]rows.RemoteEntry, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	var out []rows.RemoteEntry
	for k, e := range t.entries {
		if k.Name == name {
			out = append(out, e)
		}
	}
	return out, nil
}

// RemoteIndexRows hands the entries, each as stored where the remote holds its version, and the live versions no entry lists, by name
// byte for byte, as the statement does.
func (t *twin) RemoteIndexRows(_ context.Context, repoID int64, begin func(rows.Revision) error, row func(*rows.IndexRow) error) error {
	t.mu.Lock()
	rev := rows.Revision{Revision: t.revision, ChangedAt: t.changed}
	var out []rows.IndexRow
	for k, e := range t.entries {
		r := rows.IndexRow{Name: e.Name, Display: e.Display, Chart: e.Chart, UploadedAt: e.Created}
		if e.HasDigest {
			r.SHA256 = e.SHA256
		}
		if v, ok := t.versions[vkey{repoID, k.Name, k.Version}]; ok && v.State == rows.StateLive {
			r.Display, r.SHA256, r.Chart = v.Display, v.SHA256, v.Chart
			if r.UploadedAt.IsZero() {
				r.UploadedAt = v.UploadedAt
			}
		}
		out = append(out, r)
	}
	for k, v := range t.versions {
		if _, listed := t.entries[rows.EntryKey{Name: k.name, Version: k.version}]; k.repo == repoID && !listed && v.State == rows.StateLive {
			out = append(out, rows.IndexRow{Name: v.Name, Display: v.Display, SHA256: v.SHA256, Chart: v.Chart, UploadedAt: v.UploadedAt})
		}
	}
	t.mu.Unlock()
	slices.SortFunc(out, func(a, b rows.IndexRow) int {
		if c := strings.Compare(a.Name, b.Name); c != 0 {
			return c
		}
		return strings.Compare(a.Display, b.Display)
	})
	if err := begin(rev); err != nil {
		return err
	}
	for i := range out {
		if err := row(&out[i]); err != nil {
			return err
		}
	}
	return nil
}
