package terraform

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/formats/terraform/providerdocs"
	"github.com/guided-traffic/quader/internal/formats/terraform/rows"
	"github.com/guided-traffic/quader/internal/formats/terraform/version"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/openpgp"
)

// The reindex of the provider versions (R-TF-011, Q-TF-57): after the modules, the job terraform-reindex walks the live files below
// providers/ in path order, one version folder at a time, and writes the rows of tf_versions and tf_files of a version from its items:
// the zips with their digests and h1: hashes, Quader's SHA256SUMS and its signature, and the publisher's files. It writes a version only
// when what is stored proves it: the SHA256SUMS is what the zips' digests render, and its signature (a copied version's is a row,
// Q-TF-84) verifies under one of the repository's keys, retired ones included, which becomes the version's signing key. Anything else is counted as skipped and left as it
// is; the job never rewrites a stored file. A proven version that lacks the signature of a key that signs now (the primary key after a
// promotion, the next key during a rotation) gets it, as the job terraform-resign would give it (R-TF-021): the rows of a version
// carry its stored signatures, so a rebuild of lost rows would otherwise leave the download answer naming a retired key.

// BlobReader opens a stored blob whole, verified against its digest as it is read: the reindex reads a provider version's signature
// and manifest with it.
type BlobReader interface {
	Open(ctx context.Context, sha256 [32]byte, size int64) (io.ReadCloser, error)
}

// providerReindexBatch is the number of files one step reads: a version has at most 64 zips and five other files, so a full batch
// always holds a whole version.
const providerReindexBatch = 500

// maxStoredSmallFile bounds the read of a stored signature or manifest; the publish refused larger ones.
const maxStoredSmallFile = 64 << 10

// providerItem is a stored file of a provider version, the version's folder cut off its path.
type providerItem struct {
	q.TerraformProviderItemsAfterRow
	file string
}

// providerFolder splits the path of a provider version's file: providers/<namespace>/<type>/<version>/<file>, file a name of the
// release or publisher/<name>. The package is in lower case, as the format stores it.
func providerFolder(p string) (name, ver, file string, ok bool) {
	seg := strings.SplitN(p, "/", 5)
	if len(seg) != 5 || seg[0] != "providers" || !version.Valid(seg[3]) || seg[4] == "" {
		return "", "", "", false
	}
	for _, s := range seg[1:3] {
		if s == "" || s != strings.ToLower(s) {
			return "", "", "", false
		}
	}
	return seg[1] + "/" + seg[2], seg[3], seg[4], true
}

// ProviderRebuildStep reads the files after the checkpoint (reindex_read.go) and writes the rows of the versions they hold, all in one
// transaction. The last version of a full batch may continue in the next one, so it waits for the next step.
func (s *Store) ProviderRebuildStep(ctx context.Context, repoID int64, checkpoint string) (RebuildResult, error) {
	res := RebuildResult{Next: checkpoint}
	after := q.TerraformProviderItemsAfterParams{RepoID: repoID, After: checkpoint, RowLimit: providerReindexBatch}
	var needs []providerNeeds
	if err := s.read(ctx, nil, func(qs *q.Queries) error {
		list, err := qs.TerraformProviderItemsAfter(ctx, after)
		if err != nil {
			return err
		}
		needs = nil
		for _, g := range groupProviderItems(list) {
			n, err := needsOf(ctx, qs, repoID, g)
			if err != nil {
				return err
			}
			needs = append(needs, n)
		}
		return nil
	}); err != nil {
		return res, err
	}
	files := s.readProviders(ctx, needs, stepBytes)
	err := s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		res = RebuildResult{Next: checkpoint}
		qs, err := txQueries(tx)
		if err != nil {
			return err
		}
		list, err := qs.TerraformProviderItemsAfter(ctx, after)
		if err != nil {
			return err
		}
		groups := groupProviderItems(list)
		res.Done = len(list) < providerReindexBatch
		if !res.Done && len(groups) > 1 {
			groups = groups[:len(groups)-1]
		}
		return s.writeProviders(ctx, qs, repoID, groups, files, &res)
	})
	return res, err
}

// writeProviders writes the rows of a step's version folders and raises the revision of every package whose rows changed. The package rows
// come before the keys, as in a publish and a restore.
func (s *Store) writeProviders(ctx context.Context, qs *q.Queries, repoID int64, groups []providerGroup, files providerFiles, res *RebuildResult) error {
	var names []string
	for _, g := range groups {
		if !g.foreign {
			names = append(names, g.name)
		}
	}
	if err := lockPackages(ctx, qs, repoID, names); err != nil {
		return err
	}
	keys, err := s.reindexKeys(ctx, qs, repoID)
	if err != nil {
		return err
	}
	touched := map[string]bool{}
	for _, g := range groups {
		outcome, err := s.rebuildProvider(ctx, qs, repoID, g, keys, files)
		if err != nil {
			return err
		}
		if outcome == unread {
			res.Done = false
			break
		}
		res.count(g.items[len(g.items)-1].Path, g.name, outcome, touched)
	}
	return bumpPackages(ctx, qs, repoID, touched)
}

// providerGroup is the files of one version folder, or the files of a path that is no version's.
type providerGroup struct {
	name, ver string
	items     []providerItem
	foreign   bool
}

// groupProviderItems groups the files of a batch by their version folder: path order keeps a folder's files together.
func groupProviderItems(list []q.TerraformProviderItemsAfterRow) []providerGroup {
	var out []providerGroup
	for _, r := range list {
		name, ver, file, ok := providerFolder(r.Path)
		if !ok {
			out = append(out, providerGroup{items: []providerItem{{TerraformProviderItemsAfterRow: r}}, foreign: true})
			continue
		}
		if n := len(out); n > 0 && !out[n-1].foreign && out[n-1].name == name && out[n-1].ver == ver {
			out[n-1].items = append(out[n-1].items, providerItem{r, file})
			continue
		}
		out = append(out, providerGroup{name: name, ver: ver, items: []providerItem{{r, file}}})
	}
	return out
}

// reindexKeys are what a step verifies and signs with: the public keys of every key of the repository, retired ones included, since a
// version keeps the signature of the key that was primary at its publish; and the sealed keys that sign now, share-locked against a
// change of the keys for the step's transaction.
type reindexKeys struct {
	certs   []openpgp.Certificate
	signers []q.TerraformSigningKeySecretsRow
}

func (s *Store) reindexKeys(ctx context.Context, qs *q.Queries, repoID int64) (reindexKeys, error) {
	if _, err := qs.TerraformShareSigners(ctx, repoID); err != nil {
		return reindexKeys{}, err
	}
	signers, err := qs.TerraformSigningKeySecrets(ctx, repoID)
	if err != nil {
		return reindexKeys{}, err
	}
	list, err := qs.TerraformPublicKeys(ctx, repoID)
	if err != nil {
		return reindexKeys{}, err
	}
	out := reindexKeys{signers: signers}
	for _, k := range list {
		certs, err := openpgp.ParseOwnCertificates([]byte(k.PublicKey), openpgp.Limits{})
		if err != nil {
			return reindexKeys{}, fmt.Errorf("terraform: the stored public key %s: %w", k.Fingerprint, err)
		}
		out.certs = append(out.certs, certs...)
	}
	return out, nil
}

// rebuildProvider writes the rows of one version folder and reports what it did.
func (s *Store) rebuildProvider(ctx context.Context, qs *q.Queries, repoID int64, g providerGroup, keys reindexKeys, files providerFiles) (int, error) {
	if g.foreign {
		return skipped, nil
	}
	dead, err := qs.TerraformTombstoned(ctx, q.TerraformTombstonedParams{RepoID: repoID, Name: g.name, Version: g.ver})
	if err != nil || dead {
		return skipped, err // a deleted number stays withheld (R-TF-003)
	}
	if s.o.Blobs == nil {
		return skipped, errNotBuilt("the reindex of the providers without the blob store")
	}
	needs, err := needsOf(ctx, qs, repoID, g)
	if err != nil {
		return skipped, err
	}
	if !files.has(needs) {
		return unread, nil
	}
	v, rendered, ok, err := provenProvider(ctx, qs, repoID, g, keys.certs, files)
	if err != nil || !ok {
		return skipped, err
	}
	wrote, err := putVersion(ctx, qs, v)
	if err != nil {
		return unchanged, err
	}
	signed, err := s.cosign(ctx, qs, v, rendered, keys.signers)
	if err != nil {
		return unchanged, err
	}
	documented, err := rebuildDocs(ctx, qs, repoID, g, needs.docs, files)
	if err != nil || (!wrote && !signed && !documented) {
		return unchanged, err
	}
	return written, nil
}

// docsArchive is the documentation archive the publish of a version folder stored (R-TF-023), nil for none.
func docsArchive(g providerGroup) *providerItem {
	var archive *providerItem
	for i := range g.items {
		if strings.HasPrefix(g.items[i].file, "publisher/") && strings.HasSuffix(g.items[i].file, "_docs.tar.gz") {
			archive = &g.items[i]
		}
	}
	if archive == nil || archive.Size > providerdocs.MaxArchiveBytes {
		return nil
	}
	return archive
}

// rebuildDocs writes the documentation set of a proven version from the archive its publish stored (R-TF-011, R-TF-023), when the
// version holds the archive and no set: the reader is the publish's, so the pages are those the publish wrote. An archive the reader
// refuses now leaves the version without a set; the job goes on. It reports whether it wrote a set.
func rebuildDocs(ctx context.Context, qs *q.Queries, repoID int64, g providerGroup, archive *providerItem, files providerFiles) (bool, error) {
	if archive == nil {
		return false, nil
	}
	set, _, err := files.docs.of(archive.Sha256)
	if err != nil || set == nil {
		return false, err
	}
	return true, putDocSet(ctx, qs, repoID, g.name, g.ver, *set)
}

// cosign stores the signatures of the keys that sign now that a proven version lacks; the key of its publish has its own file, the key
// of its copy its row. It reports whether it stored any. Without the key ring it signs nothing.
func (s *Store) cosign(ctx context.Context, qs *q.Queries, v rows.Version, rendered []byte, signers []q.TerraformSigningKeySecretsRow) (bool, error) {
	if s.o.Ring == nil {
		return false, nil
	}
	var added bool
	now := time.Now()
	for _, k := range signers {
		if k.Fingerprint == v.SignedBy {
			continue
		}
		have, err := qs.TerraformStoredSignature(ctx, q.TerraformStoredSignatureParams{RepoID: v.RepoID, Name: v.Name, Version: v.Version, KeyID: k.Fingerprint[24:]})
		if err != nil {
			return false, err
		}
		if len(have) > 0 {
			continue
		}
		sig, err := signWith(s.o.Ring, k.ID, k.PrivateKey, rendered, now)
		if err != nil {
			return false, err
		}
		if _, err := qs.TerraformPutSignature(ctx, q.TerraformPutSignatureParams{
			RepoID: v.RepoID, Name: v.Name, Version: v.Version, Fingerprint: k.Fingerprint, Signature: sig,
		}); err != nil {
			return false, err
		}
		added = true
	}
	return added, nil
}

// providerProof are the files of a version folder that prove its version: the SHA256SUMS the zips' digests render, which its stored one
// is, the publish's signature file and the publisher's manifest, each nil where the folder has none.
type providerProof struct {
	rendered      []byte
	sig, manifest *providerItem
}

// proofOf finds them; ok is false where the folder lacks the zips or a SHA256SUMS that is what their digests render.
func proofOf(g providerGroup) (p providerProof, ok bool) {
	zips := map[string][]byte{}
	var sums *providerItem
	for i := range g.items {
		it := &g.items[i]
		switch {
		case strings.HasPrefix(it.file, "publisher/"):
			if strings.HasSuffix(it.file, "_manifest.json") {
				p.manifest = it
			}
		case strings.HasSuffix(it.file, ".zip"):
			zips[it.file] = it.Sha256
		case strings.HasSuffix(it.file, "_SHA256SUMS"):
			sums = it
		case strings.HasSuffix(it.file, "_SHA256SUMS.sig"):
			p.sig = it
		}
	}
	if len(zips) == 0 || sums == nil {
		return p, false
	}
	p.rendered = rows.RenderSHA256SUMS(zips)
	d := sha256.Sum256(p.rendered)
	return p, bytes.Equal(d[:], sums.Sha256)
}

// provenProvider builds the rows of a version from its files when they prove it: zips, a SHA256SUMS that is what their digests render,
// and a signature of it that verifies under one of the repository's keys: the publish's signature file, or for a copied version, which
// has none, the stored signature of the key its row names (Q-TF-84). It answers the rendered SHA256SUMS with the rows; ok is false
// when the files do not prove the version.
func provenProvider(ctx context.Context, qs *q.Queries, repoID int64, g providerGroup, certs []openpgp.Certificate, files providerFiles) (rows.Version, []byte, bool, error) {
	proof, ok := proofOf(g)
	if !ok {
		return rows.Version{}, nil, false, nil
	}
	rendered := proof.rendered
	sigBytes, err := signatureOf(ctx, qs, repoID, g, proof.sig, files)
	if err != nil || sigBytes == nil {
		return rows.Version{}, nil, false, err
	}
	signer, err := openpgp.VerifyDetached(rendered, sigBytes, certs, time.Now(), openpgp.Limits{})
	if err != nil {
		return rows.Version{}, nil, false, nil //nolint:nilerr // a signature that does not verify is a finding, not a failure of the job
	}
	protocols := []string{"5.0"}
	if proof.manifest != nil {
		body, _, err := files.small.of(proof.manifest.Sha256)
		if err != nil {
			return rows.Version{}, nil, false, err
		}
		var ok bool
		if protocols, ok = manifestProtocols(body); !ok {
			return rows.Version{}, nil, false, nil
		}
	}
	lead := g.items[0]
	for _, it := range g.items {
		if strings.HasSuffix(it.file, ".zip") && !strings.Contains(it.file, "/") {
			lead = it
			break
		}
	}
	at := time.Now().UTC()
	if lead.CreatedAt.Valid {
		at = lead.CreatedAt.Time
	}
	v := rows.Version{
		RepoID: repoID, Name: g.name, Version: g.ver, Kind: rows.KindProvider, SortKey: version.Key(g.ver), PublishedBy: lead.CreatedBy,
		PublishedAt: at, Protocols: protocols, SignedBy: signer,
	}
	for _, it := range g.items {
		f := rows.File{Name: it.file, ItemID: it.ItemID, Size: it.Size, H1: it.H1}
		copy(f.SHA256[:], it.Sha256)
		v.Files = append(v.Files, f)
	}
	return v, rendered, true, nil
}

// signatureOf reads the signature a version is proven by: its signature file, or without one the stored signature of the key the
// version's row names, which only a copied version's row carries alone; nil when the version has neither.
func signatureOf(ctx context.Context, qs *q.Queries, repoID int64, g providerGroup, sig *providerItem, files providerFiles) ([]byte, error) {
	if sig != nil {
		body, _, err := files.small.of(sig.Sha256)
		return body, err
	}
	list, err := qs.TerraformSignerSignature(ctx, q.TerraformSignerSignatureParams{RepoID: repoID, Name: g.name, Version: g.ver})
	if err != nil || len(list) == 0 {
		return nil, err
	}
	return list[0], nil
}

// readSmall reads a stored signature or manifest whole; the blob store verifies it against its digest.
func (s *Store) readSmall(ctx context.Context, it *providerItem) ([]byte, error) {
	if it.Size > maxStoredSmallFile {
		return nil, nil
	}
	var d [32]byte
	copy(d[:], it.Sha256)
	r, err := s.o.Blobs.Open(ctx, d, it.Size)
	if err != nil {
		return nil, err
	}
	defer func() { _ = r.Close() }()
	return io.ReadAll(io.LimitReader(r, maxStoredSmallFile+1))
}

// manifestProtocol is a protocol version of a manifest, as the publish checked it (R-TF-006).
var manifestProtocol = regexp.MustCompile(`^[0-9]{1,3}\.[0-9]{1,3}$`)

// manifestProtocols reads metadata.protocol_versions of a stored manifest: ["5.0"] without the member, ok false for a manifest the
// publish would have refused.
func manifestProtocols(body []byte) ([]string, bool) {
	var m struct {
		Metadata struct {
			ProtocolVersions *[]string `json:"protocol_versions"`
		} `json:"metadata"`
	}
	if json.Unmarshal(body, &m) != nil {
		return nil, false
	}
	if m.Metadata.ProtocolVersions == nil {
		return []string{"5.0"}, true
	}
	got := *m.Metadata.ProtocolVersions
	if len(got) == 0 || len(got) > 16 {
		return nil, false
	}
	var out []string
	for _, p := range got {
		if !manifestProtocol.MatchString(p) {
			return nil, false
		}
		if !slices.Contains(out, p) {
			out = append(out, p)
		}
	}
	return out, true
}
