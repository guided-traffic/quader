package terraform

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"os"
	"slices"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/terraform/rows"
)

// memStore is the in-memory twin of the data port for the kit and the unit tests: the rows by repository, name and version.
type memStore struct {
	mu         sync.Mutex
	versions   map[string]rows.Version
	tombstones map[string]rows.Tombstone
}

var _ Store = (*memStore)(nil)

func newMem() *memStore {
	return &memStore{versions: map[string]rows.Version{}, tombstones: map[string]rows.Tombstone{}}
}

func memKey(repoID int64, name, ver string) string {
	return fmt.Sprintf("%d\x00%s\x00%s", repoID, name, ver)
}

func (m *memStore) PutVersion(_ context.Context, _ formats.Tx, v rows.Version) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.versions[memKey(v.RepoID, v.Name, v.Version)] = v
	return nil
}

func (m *memStore) RemoveVersion(_ context.Context, _ formats.Tx, repoID int64, t rows.Tombstone, purge bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	k := memKey(repoID, t.Name, t.Version)
	if _, dead := m.tombstones[k]; !dead {
		t.DeletedAt = time.Unix(1765400000, 0).UTC()
		m.tombstones[k] = t
	}
	if purge {
		delete(m.versions, k)
	}
	return nil
}

func (m *memStore) Tombstoned(_ context.Context, _ formats.Tx, repoID int64, name, ver string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	_, ok := m.tombstones[memKey(repoID, name, ver)]
	return ok, nil
}

func (m *memStore) ClearTombstone(_ context.Context, _ formats.Tx, repoID int64, name, ver string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.tombstones, memKey(repoID, name, ver))
	return nil
}

func (m *memStore) ViewRows(_ context.Context, keys []rows.VersionKey) ([]rows.ViewRow, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []rows.ViewRow
	for _, k := range keys {
		if v, ok := m.versions[memKey(k.RepoID, k.Name, k.Version)]; ok {
			out = append(out, rows.ViewRow{VersionID: k.VersionID, Version: v})
		}
	}
	return out, nil
}

func (m *memStore) Stored(_ context.Context, repoID int64, name string, limit int) ([]string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var vs []rows.Version
	for _, v := range m.versions {
		if v.RepoID == repoID && v.Name == name {
			if _, dead := m.tombstones[memKey(repoID, name, v.Version)]; !dead {
				vs = append(vs, v)
			}
		}
	}
	slices.SortFunc(vs, func(a, b rows.Version) int {
		if c := b.PublishedAt.Compare(a.PublishedAt); c != 0 {
			return c
		}
		return bytes.Compare(b.SortKey, a.SortKey)
	})
	out := make([]string, 0, min(limit, len(vs)))
	for _, v := range vs[:min(limit, len(vs))] {
		out = append(out, v.Version)
	}
	return out, nil
}

// hostOptions is a fresh host over the twin.
func hostOptions() formattest.HostOptions { return formattest.HostOptions{Data: newMem()} }

// fixture reads an archive of testdata: made with the real tar (bsdtar 3.5) and zip (Info-ZIP 3.0) from a module that
// `terraform validate` (Terraform 1.15.8) accepts; the crafted ones from the same files with a link, a traversal or an absolute name.
func fixture(name string) []byte {
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		panic(err)
	}
	return b
}

// put uploads an archive through the route.
func put(h *formattest.Host, path string, body []byte) (*formattest.Response, error) {
	return h.Serve(context.Background(), http.MethodPut, path, bytes.NewReader(body), false, func(r *http.Request) {
		r.ContentLength = int64(len(body))
	})
}

// publishModule publishes acme/network/aws at the version through the route and fails on any answer but 201.
func publishModule(ver, archive string) func(h *formattest.Host) error {
	return publishAs("acme", "network", "aws", ver, archive)
}

func publishAs(ns, name, system, ver, archive string) func(h *formattest.Host) error {
	return func(h *formattest.Host) error {
		r, err := put(h, "upload/modules/"+ns+"/"+name+"/"+system+"/"+ver, fixture(archive))
		if err == nil && r.Code != http.StatusCreated {
			err = fmt.Errorf("publish %s: status %d: %s", ver, r.Code, r.Body.String())
		}
		return err
	}
}
