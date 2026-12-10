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
	"github.com/guided-traffic/quader/internal/openpgp"
	"github.com/guided-traffic/quader/internal/openpgp/openpgptest"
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
	k := memKey(v.RepoID, v.Name, v.Version)
	// Each file of a provider publish writes the version's row with its own file, as the statements do: the files add up.
	if old, ok := m.versions[k]; ok {
		files := slices.DeleteFunc(slices.Clone(old.Files), func(f rows.File) bool {
			return slices.ContainsFunc(v.Files, func(n rows.File) bool { return n.Name == f.Name })
		})
		v.Files = append(files, v.Files...)
	}
	m.versions[k] = v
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

// memKeyFingerprint is the fingerprint of the twin's signing key: the RSA 3072 test fixture of internal/openpgp/openpgptest, the same
// for every repository.
const memKeyFingerprint = openpgptest.RSAFingerprint

// memSigningKey parses the fixture once; a test that signs reads it through the twin.
var memSigningKey = sync.OnceValues(func() (*openpgp.Key, error) {
	b, err := openpgptest.RSASecret()
	if err != nil {
		return nil, err
	}
	return openpgp.ParseSecret(b, nil, openpgptest.RSACreated.Add(time.Hour), openpgp.Limits{})
})

func (m *memStore) Sign(_ context.Context, _ int64, data []byte) (rows.Signature, error) {
	k, err := memSigningKey()
	if err != nil {
		return rows.Signature{}, err
	}
	sig, err := openpgp.DetachSignBinary(data, []*openpgp.Key{k}, openpgptest.RSACreated.Add(2*time.Hour))
	return rows.Signature{Signature: sig, Fingerprint: memKeyFingerprint}, err
}

func (m *memStore) PublicKey(_ context.Context, _ int64, fingerprint string) (string, bool, error) {
	if fingerprint != memKeyFingerprint {
		return "", false, nil
	}
	b, err := openpgptest.RSAPublic()
	return string(b), err == nil, err
}

func (m *memStore) Keys(ctx context.Context, repoID int64) ([]rows.SigningKey, error) {
	pub, _, err := m.PublicKey(ctx, repoID, memKeyFingerprint)
	return []rows.SigningKey{{Fingerprint: memKeyFingerprint, Algorithm: 1, Bits: 3072, KeyCreated: openpgptest.RSACreated, State: rows.KeyPrimary, PublicKey: pub}}, err
}

func (m *memStore) RecordPublished(context.Context, formats.Tx, rows.Published) error { return nil }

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
