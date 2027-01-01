package terraform

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"os"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/terraform/providerdocs"
	"github.com/guided-traffic/quader/internal/formats/terraform/rows"
	"github.com/guided-traffic/quader/internal/openpgp"
	"github.com/guided-traffic/quader/internal/openpgp/openpgptest"
)

// memStore is the in-memory twin of the data port for the kit and the unit tests: the rows by repository, name and version, and the
// keys of a rotation (R-TF-021): the primary key, the next key while one exists, and the signatures beside a publish's own.
type memStore struct {
	mu         sync.Mutex
	versions   map[string]rows.Version
	tombstones map[string]rows.Tombstone
	// primary and next are the fingerprints of the keys that sign; next is "" outside a rotation, retired the keys a promotion retired.
	primary, next string
	retired       []string
	// signatures are the stored signatures by version and fingerprint.
	signatures map[string]map[string][]byte
	// docs are the documentation sets by version (R-TF-023).
	docs map[string]rows.DocSet
	// queued are the repositories whose reindex is queued.
	queued map[int64]bool
	// storedKeys are the version folders whose signatures a fill had checked again (R-SIG-006), by repository.
	storedKeys []string
	// docsQueued are the provider versions ("<name> <version>") whose documentation fetch is queued (R-TF-024).
	docsQueued []string
	// sums are the SHA-256 of a remote's stored SHA256SUMS documents by their stored paths (RemoteSums).
	sums map[string][32]byte
	// documents are a remote's stored documents by their paths (StoredDocument), and remoteDocs reads those of a remote engine's store.
	// documentErr is the error of every such read, nil for none.
	documents   map[string][]byte
	remoteDocs  func(path string) ([]byte, bool)
	documentErr error
	// locations are the locations held for a fetch (HoldLocation); noLocations is a memory without room for one.
	locations   sync.Map
	noLocations bool
	// itemProps reads the properties a storage hook set on an item (ModuleSubdirectory); nil reads none.
	itemProps func(id int64) map[string]string
	// noRing is the port of a backup's replay, which holds no key ring: Sign is not called, and the restore queues the reindex (Q-HA-587).
	noRing bool
	// liveItems reads the host's live files below a path prefix with their SHA-256 (LiveDigests, formattest.Host.LiveItems); nil reads
	// none.
	liveItems func(prefix string) map[string][32]byte
	// versionOf names the generic id and the repository's qualified name of a stored version for DocFind, which the kit's WikiSearch
	// case binds to its host; nil finds nothing.
	versionOf func(repoID int64, name, ver string) (id int64, repo string, ok bool)
}

// DocFind implements the port over the documentation sets with the rule of the index (providerdocs.Name): a resource's or a data
// source's name as a configuration writes it.
func (m *memStore) DocFind(_ context.Context, repos []string, name string, slugs []string, limit int) ([]int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []int64
	for k, set := range m.docs {
		v := m.versions[k]
		id, repo, ok := int64(0), "", false
		if m.versionOf != nil {
			id, repo, ok = m.versionOf(v.RepoID, v.Name, v.Version)
		}
		if !ok || !slices.Contains(repos, repo) {
			continue
		}
		for _, pg := range set.Pages {
			if (pg.Kind == rows.DocResources || pg.Kind == rows.DocDataSources) && slices.Contains(slugs, pg.Slug) &&
				providerdocs.Name(pg.Kind, pg.Slug, v.Name[strings.LastIndexByte(v.Name, '/')+1:]) == name {
				out = append(out, id)
				break
			}
		}
	}
	slices.Sort(out)
	slices.Reverse(out) // the versions stored last first, as the statement answers them (Q-API-569)
	return out[:min(len(out), limit)], nil
}

var _ Store = (*memStore)(nil)

func newMem() *memStore {
	return &memStore{
		versions: map[string]rows.Version{}, tombstones: map[string]rows.Tombstone{}, primary: memKeyFingerprint,
		signatures: map[string]map[string][]byte{}, docs: map[string]rows.DocSet{}, queued: map[int64]bool{}, sums: map[string][32]byte{},
		documents: map[string][]byte{},
	}
}

func (m *memStore) PutDocSet(_ context.Context, _ formats.Tx, repoID int64, name, ver string, set rows.DocSet) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	k := memKey(repoID, name, ver)
	if _, ok := m.versions[k]; !ok {
		return fmt.Errorf("the documentation of %s %s before its version's row", name, ver)
	}
	m.docs[k] = set
	return nil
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
		delete(m.docs, k)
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

func (m *memStore) ViewRows(_ context.Context, keys []rows.VersionKey, want rows.ViewWant) ([]rows.ViewRow, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []rows.ViewRow
	for _, k := range keys {
		if v, ok := m.versions[memKey(k.RepoID, k.Name, k.Version)]; ok {
			has := v.Readme.Text != ""
			if !want.Readme {
				v.Readme.Text = ""
			}
			views := v.Views
			v.Views = nil
			var provisioners []string
			for _, mv := range views {
				if want.Views {
					if mv.Interface != nil && strings.HasPrefix(mv.Path, "modules/") {
						provisioners = append(provisioners, mv.Interface.Provisioners...)
					}
					mv.Readme.Text, mv.Interface = "", nil
					v.Views = append(v.Views, mv)
				}
			}
			if !want.Views {
				v.Interface = nil
			}
			if m.itemProps != nil {
				v.Files = slices.Clone(v.Files)
				for i := range v.Files {
					v.Files[i].Unencrypted = m.itemProps(v.Files[i].ItemID)[rows.PropertyUnencryptedSource] == "true"
				}
			}
			slices.Sort(provisioners)
			r := rows.ViewRow{VersionID: k.VersionID, Version: v, HasReadme: has, SubmoduleProvisioners: slices.Compact(provisioners)}
			if d, ok := m.docs[memKey(k.RepoID, k.Name, k.Version)]; ok {
				r.Docs = &rows.DocHead{Source: d.Source, Pages: len(d.Pages)}
			}
			out = append(out, r)
		}
	}
	return out, nil
}

func (m *memStore) ModuleView(_ context.Context, repoID int64, name, ver, path string) (rows.ModuleView, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, mv := range m.versions[memKey(repoID, name, ver)].Views {
		if mv.Path == path {
			return mv, true, nil
		}
	}
	return rows.ModuleView{}, false, nil
}

func (m *memStore) QueueProviderDocs(_ context.Context, _ formats.Tx, _ int64, name, ver string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.docsQueued = append(m.docsQueued, name+" "+ver)
	return nil
}

func (m *memStore) HoldLocation(_ context.Context, repoID int64, name, ver, location string) bool {
	if m.noLocations {
		return false
	}
	m.locations.Store(rows.VersionKey{RepoID: repoID, Name: name, Version: ver}, location)
	return true
}

func (m *memStore) HeldLocation(repoID int64, name, ver string) (string, bool) {
	loc, ok := m.locations.Load(rows.VersionKey{RepoID: repoID, Name: name, Version: ver})
	s, _ := loc.(string)
	return s, ok
}

func (m *memStore) StoredDocument(_ context.Context, _ int64, path string, limit int64) ([]byte, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.documentErr != nil {
		return nil, false, m.documentErr
	}
	d, ok := m.documents[path]
	if !ok && m.remoteDocs != nil {
		d, ok = m.remoteDocs(path)
	}
	if !ok || int64(len(d)) > limit {
		return nil, false, nil
	}
	return bytes.Clone(d), true, nil
}

func (m *memStore) VersionFiles(_ context.Context, repoID int64, name, ver string) ([]string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []string
	for _, f := range m.versions[memKey(repoID, name, ver)].Files {
		out = append(out, f.Name)
	}
	sort.Strings(out)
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

// memKeyFingerprint is the fingerprint of the twin's primary signing key: the RSA 3072 test fixture of internal/openpgp/openpgptest, the
// same for every repository. memNextFingerprint is the fixture of the next key of a rotation.
const (
	memKeyFingerprint  = openpgptest.RSAFingerprint
	memNextFingerprint = openpgptest.NextFingerprint
)

// memSigningKey parses the fixture once; a test that signs reads it through the twin.
var memSigningKey = sync.OnceValues(func() (*openpgp.Key, error) { return memOpen(openpgptest.RSASecret) })

var memNextKey = sync.OnceValues(func() (*openpgp.Key, error) { return memOpen(openpgptest.NextSecret) })

func memOpen(secret func() ([]byte, error)) (*openpgp.Key, error) {
	b, err := secret()
	if err != nil {
		return nil, err
	}
	return openpgp.ParseSecret(b, nil, openpgptest.RSACreated.Add(time.Hour), openpgp.Limits{})
}

func memKeyOf(fingerprint string) (*openpgp.Key, error) {
	if fingerprint == memNextFingerprint {
		return memNextKey()
	}
	return memSigningKey()
}

func memPublicOf(fingerprint string) (string, error) {
	read := openpgptest.RSAPublic
	if fingerprint == memNextFingerprint {
		read = openpgptest.NextPublic
	}
	b, err := read()
	return string(b), err
}

// memSigned are the signatures memSign made: one content has one signature for a fixture key, though its salt is drawn at random, so that
// two hosts of one fixture hold the same bytes (check 36).
var memSigned sync.Map

// memSign signs data with one of the fixture keys at a fixed time after their creation.
func memSign(fingerprint string, data []byte) (rows.Signature, error) {
	of := fingerprint + "\x00" + string(data)
	if sig, ok := memSigned.Load(of); ok {
		return sig.(rows.Signature), nil
	}
	k, err := memKeyOf(fingerprint)
	if err != nil {
		return rows.Signature{}, err
	}
	sig, err := openpgp.DetachSignBinary(data, []*openpgp.Key{k}, openpgptest.RSACreated.Add(2*time.Hour))
	if err != nil {
		return rows.Signature{}, err
	}
	first, _ := memSigned.LoadOrStore(of, rows.Signature{Signature: sig, Fingerprint: fingerprint})
	return first.(rows.Signature), nil
}

func (m *memStore) signers() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.next == "" {
		return []string{m.primary}
	}
	return []string{m.primary, m.next}
}

// CanSign is false for the twin of a backup's replay (noRing).
func (m *memStore) CanSign() bool { return !m.noRing }

func (m *memStore) Sign(_ context.Context, _ int64, data []byte) ([]rows.Signature, error) {
	if m.noRing {
		return nil, fmt.Errorf("the signing keys need the stored-secret key ring")
	}
	var out []rows.Signature
	for _, fp := range m.signers() {
		sig, err := memSign(fp, data)
		if err != nil {
			return nil, err
		}
		out = append(out, sig)
	}
	return out, nil
}

func (m *memStore) PutSignatures(_ context.Context, _ formats.Tx, repoID int64, name, ver string, sigs []rows.Signature, fileKey string) error {
	want := m.signers()
	if len(want) != len(sigs) {
		return fmt.Errorf("the keys changed during the publish")
	}
	for i, sig := range sigs {
		if sig.Fingerprint != want[i] {
			return fmt.Errorf("the keys changed during the publish")
		}
		if sig.Fingerprint != fileKey && !m.signed(memKey(repoID, name, ver), sig.Fingerprint) {
			m.putSignature(memKey(repoID, name, ver), sig)
		}
	}
	return nil
}

// signed reports whether the version k holds a stored signature by the key fp.
func (m *memStore) signed(k, fp string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	_, ok := m.signatures[k][fp]
	return ok
}

// LiveDigests reads the host's live files (liveItems); nil reads none.
func (m *memStore) LiveDigests(_ context.Context, _ formats.Tx, _ int64, paths []string) (map[string][]byte, error) {
	out := map[string][]byte{}
	if m.liveItems == nil {
		return out, nil
	}
	for _, p := range paths {
		if d, ok := m.liveItems(p)[p]; ok {
			out[p] = d[:]
		}
	}
	return out, nil
}

func (m *memStore) putSignature(k string, sig rows.Signature) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.signatures[k] == nil {
		m.signatures[k] = map[string][]byte{}
	}
	m.signatures[k][sig.Fingerprint] = sig.Signature
}

func (m *memStore) ServedKey(_ context.Context, repoID int64, name, ver, signedBy string) (rows.ServedKey, bool, error) {
	m.mu.Lock()
	sigs := m.signatures[memKey(repoID, name, ver)]
	fp := signedBy
	if sigs[m.primary] != nil {
		fp = m.primary
	}
	stored := sigs[fp] != nil
	m.mu.Unlock()
	pub, err := memPublicOf(fp)
	return rows.ServedKey{Fingerprint: fp, PublicKey: pub, Stored: stored}, err == nil, err
}

// CopyVersion writes the source's row of a version under the target, as the statements of the data port do: the files the copy linked
// on their target items, the documentation set.
func (m *memStore) CopyVersion(_ context.Context, _ formats.Tx, in rows.CopyInput) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	src, ok := m.versions[memKey(in.SourceRepoID, in.Name, in.Version)]
	to := memKey(in.TargetRepoID, in.Name, in.Version)
	if _, taken := m.versions[to]; !ok || taken {
		return false, nil
	}
	v := src
	v.RepoID, v.PublishedBy, v.PublishedAt, v.SignedBy, v.Files = in.TargetRepoID, in.PublishedBy, time.Now(), in.SignedBy, nil
	for _, f := range src.Files {
		if id, ok := in.Items[f.ItemID]; ok {
			f.ItemID = id
			v.Files = append(v.Files, f)
		}
	}
	m.versions[to] = v
	if d, ok := m.docs[memKey(in.SourceRepoID, in.Name, in.Version)]; ok {
		m.docs[to] = d
	}
	return true, nil
}

func (m *memStore) StoredSignature(_ context.Context, repoID int64, name, ver, keyID string) ([]byte, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	k := memKey(repoID, name, ver)
	if _, dead := m.tombstones[k]; dead {
		return nil, false, nil
	}
	for fp, sig := range m.signatures[k] {
		if fp[24:] == keyID {
			return sig, true, nil
		}
	}
	return nil, false, nil
}

func (m *memStore) Keys(context.Context, int64) ([]rows.SigningKey, error) {
	m.mu.Lock()
	keys := []struct{ fp, state string }{{m.primary, rows.KeyPrimary}}
	if m.next != "" {
		keys = append(keys, struct{ fp, state string }{m.next, rows.KeyNext})
	}
	for _, fp := range m.retired {
		keys = append(keys, struct{ fp, state string }{fp, rows.KeyRetired})
	}
	m.mu.Unlock()
	out := make([]rows.SigningKey, 0, len(keys))
	for _, k := range keys {
		pub, err := memPublicOf(k.fp)
		if err != nil {
			return nil, err
		}
		out = append(out, rows.SigningKey{
			Fingerprint: k.fp, Algorithm: 1, Bits: 3072, KeyCreated: openpgptest.RSACreated, State: k.state, Origin: rows.KeyGenerated, PublicKey: pub,
		})
	}
	return out, nil
}

// addNext starts a rotation with the second fixture key.
func (m *memStore) addNext() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.next = memNextFingerprint
}

// resign signs every stored provider version with the next key, as the job terraform-resign does: the SHA256SUMS rendered from the
// digests of the version's zips.
func (m *memStore) resign() error {
	m.mu.Lock()
	next := m.next
	var todo []rows.Version
	for _, v := range m.versions {
		if v.Kind == rows.KindProvider && v.SignedBy != next {
			todo = append(todo, v)
		}
	}
	m.mu.Unlock()
	for _, v := range todo {
		zips := map[string][]byte{}
		for _, f := range v.Files {
			if strings.HasSuffix(f.Name, ".zip") {
				zips[f.Name] = f.SHA256[:]
			}
		}
		sig, err := memSign(next, rows.RenderSHA256SUMS(zips))
		if err != nil {
			return err
		}
		m.putSignature(memKey(v.RepoID, v.Name, v.Version), sig)
	}
	return nil
}

// promote makes the next key the primary one, retires the old primary and keeps the new primary's signatures alone.
func (m *memStore) promote() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.retired = append(m.retired, m.primary)
	m.primary, m.next = m.next, ""
	for k, sigs := range m.signatures {
		for fp := range sigs {
			if fp != m.primary && fp != m.versions[k].SignedBy {
				delete(sigs, fp)
			}
		}
	}
}

// signedByNext reports whether a stored signature by the next key's fingerprint exists.
func (m *memStore) signedByNext() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, sigs := range m.signatures {
		if _, ok := sigs[memNextFingerprint]; ok {
			return true
		}
	}
	return false
}

func (m *memStore) RecordPublished(context.Context, formats.Tx, rows.Published) error { return nil }

func (m *memStore) QueueReindex(_ context.Context, _ formats.Tx, repoID int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.queued[repoID] = true
	return nil
}

// reindex runs the queued reindexes as the job terraform-reindex signs: every live provider version of a queued repository gets the
// signature of each key that signs now and has not signed it.
func (m *memStore) reindex() error {
	signers := m.signers()
	m.mu.Lock()
	var todo []rows.Version
	for k, v := range m.versions {
		if _, dead := m.tombstones[k]; !dead && m.queued[v.RepoID] && v.Kind == rows.KindProvider {
			todo = append(todo, v)
		}
	}
	m.queued = map[int64]bool{}
	m.mu.Unlock()
	for _, v := range todo {
		zips := map[string][]byte{}
		for _, f := range v.Files {
			if strings.HasSuffix(f.Name, ".zip") {
				zips[f.Name] = f.SHA256[:]
			}
		}
		for _, fp := range signers {
			if fp == v.SignedBy {
				continue
			}
			sig, err := memSign(fp, rows.RenderSHA256SUMS(zips))
			if err != nil {
				return err
			}
			m.putSignature(memKey(v.RepoID, v.Name, v.Version), sig)
		}
	}
	return nil
}

func (m *memStore) RecordVerified(_ context.Context, v rows.Version) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	k := memKey(v.RepoID, v.Name, v.Version)
	if old, ok := m.versions[k]; ok {
		old.SignedBy = v.SignedBy
		v = old
	} else {
		v.Files = nil
	}
	m.versions[k] = v
	return nil
}

// KeysStored records the folder whose signatures the format asked to check again.
func (m *memStore) KeysStored(_ context.Context, _ formats.Tx, repoID int64, folder string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.storedKeys = append(m.storedKeys, fmt.Sprintf("%d %s", repoID, folder))
	return nil
}

func (m *memStore) PutRemoteFile(_ context.Context, _ formats.Tx, repoID int64, name, ver string, f rows.File) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	k := memKey(repoID, name, ver)
	v, ok := m.versions[k]
	if !ok {
		return false, nil
	}
	v.Files = append(slices.DeleteFunc(slices.Clone(v.Files), func(o rows.File) bool { return o.Name == f.Name }), f)
	m.versions[k] = v
	return true, nil
}

// Held reads the twin's versions with a file; the twin has no trash, so every file it holds is live.
func (m *memStore) Held(_ context.Context, repoID int64, name string) ([]rows.Version, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []rows.Version
	for _, v := range m.versions {
		if v.RepoID == repoID && v.Name == name && len(v.Files) > 0 {
			v.Files = slices.Clone(v.Files)
			slices.SortFunc(v.Files, func(a, b rows.File) int { return strings.Compare(a.Name, b.Name) })
			out = append(out, v)
		}
	}
	slices.SortFunc(out, func(a, b rows.Version) int { return bytes.Compare(b.SortKey, a.SortKey) })
	return out, nil
}

// ModuleSubdirectory reads the property the fill set on the archive's item through the host's store.
func (m *memStore) ModuleSubdirectory(_ context.Context, itemID int64) (string, bool, error) {
	if m.itemProps == nil {
		return "", false, nil
	}
	dir, ok := m.itemProps(itemID)[rows.PropertySubdirectory]
	return dir, ok, nil
}

// RemoteSums reads what the twin was told of a remote's SHA256SUMS (sums, keyed by the stored path) beside the version's row.
func (m *memStore) RemoteSums(_ context.Context, repoID int64, name, ver, sumsPath string) (rows.RemoteSums, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	v, ok := m.versions[memKey(repoID, name, ver)]
	d, stored := m.sums[sumsPath]
	if !ok || !stored || v.Kind != rows.KindProvider {
		return rows.RemoteSums{}, false, nil
	}
	return rows.RemoteSums{SHA256: d, SignedBy: v.SignedBy}, true, nil
}

// hostOptions is a fresh host over the twin, whose resolver finds no remote member a publish would shadow (R-REPO-048).
func hostOptions() formattest.HostOptions {
	return formattest.HostOptions{Data: newMem(), Resolver: noShadow{}}
}

// noShadow is a resolver that finds no remote member to shadow.
type noShadow struct{ formattest.Resolver }

func (noShadow) ShadowCheck(context.Context, *formats.Request, string) (formats.ShadowOutcome, error) {
	return formats.ShadowOutcome{Proceed: true}, nil
}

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
