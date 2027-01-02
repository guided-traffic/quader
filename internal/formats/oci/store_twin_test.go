package oci

import (
	"bytes"
	"context"
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/oci/rows"
)

// The list and delete side of the in-memory twin of the data port (twin_test.go has the push and pull side): the tags list, the referrers,
// the reads of the removal hook and the record of a deletion. The tests of this side seed the twin directly (putManifest, putTag), so the
// methods ignore the repository id: one repository is under test. memStore names the twin where a test speaks of this side.
type memStore = twin

// lists is the state of the list and delete side; it lives in the twin and is made on first use.
type lists struct {
	tags    map[string]map[string][32]byte // by name, then tag
	blobs   map[string]bool                // names that hold a blob item
	deleted []rows.ManifestDeleted
	// held are the tags a remote holds, by name (HeldTags): a test that drops a tag upstream seeds them with holdTags.
	held map[string][]string
}

func newMemStore() *memStore { return newTwin() }

func (t *twin) l() *lists {
	if t.lists == nil {
		t.lists = &lists{tags: map[string]map[string][32]byte{}, blobs: map[string]bool{}}
	}
	return t.lists
}

// putManifest records a manifest row with its references.
func (t *twin) putManifest(m rows.Manifest, refs ...rows.Reference) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if m.MediaType == "" {
		m.MediaType = "application/vnd.oci.image.manifest.v1+json"
	}
	k := mkey{0, m.Name, m.Digest}
	t.manifests[k] = m
	t.refs[k] = refs
}

func (t *twin) putTag(name, tag string, d [32]byte) {
	t.mu.Lock()
	defer t.mu.Unlock()
	l := t.l()
	if l.tags[name] == nil {
		l.tags[name] = map[string][32]byte{}
	}
	l.tags[name][tag] = d
}

func (t *twin) Tags(_ context.Context, _ int64, name, after string, limit int) (rows.TagPage, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	var all []string
	for tag := range t.l().tags[name] {
		if tag > after {
			all = append(all, tag)
		}
	}
	sort.Strings(all)
	page := rows.TagPage{Tags: all}
	if len(all) > limit {
		page.Tags, page.Next = all[:limit], all[limit-1]
	}
	return page, nil
}

func (t *twin) Holds(_ context.Context, _ int64, name string) (bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if len(t.l().tags[name]) > 0 || t.l().blobs[name] {
		return true, nil
	}
	for k := range t.manifests {
		if k.name == name {
			return true, nil
		}
	}
	return false, nil
}

func (t *twin) Referrers(_ context.Context, _ int64, name string, subject [32]byte, artifactType string, after *[32]byte, limit int) ([]rows.Manifest, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	var out []rows.Manifest
	for k, m := range t.manifests {
		if k.name != name || m.Subject == nil || *m.Subject != subject {
			continue
		}
		if artifactType != "" && m.ArtifactType != artifactType {
			continue
		}
		if after != nil && bytes.Compare(m.Digest[:], after[:]) <= 0 {
			continue
		}
		out = append(out, m)
	}
	slices.SortFunc(out, func(a, b rows.Manifest) int { return bytes.Compare(a.Digest[:], b.Digest[:]) })
	return out[:min(len(out), limit)], nil
}

func (t *twin) ReferencedBy(_ context.Context, _ formats.Tx, _ int64, name string, target [32]byte) ([][32]byte, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	var out [][32]byte
	for k, refs := range t.refs {
		if k.name != name {
			continue
		}
		for _, r := range refs {
			if r.Target == target {
				out = append(out, k.digest)
				break
			}
		}
	}
	return out, nil
}

func (t *twin) RemoveManifest(_ context.Context, _ formats.Tx, _ int64, name string, d [32]byte) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	for k := range t.manifests {
		if k.name == name && k.digest == d {
			delete(t.manifests, k)
			delete(t.refs, k)
		}
	}
	return nil
}

func (t *twin) TagsPointingAt(_ context.Context, _ formats.Tx, _ int64, name string, d [32]byte) ([]string, error) {
	var live map[string][32]byte
	if t.host != nil {
		live = t.host.LiveItems(name + "/" + dirTags + "/")
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	seen := map[string]bool{}
	var out []string
	for tag, got := range t.l().tags[name] {
		if got == d {
			out, seen[tag] = append(out, tag), true
		}
	}
	// The tags a push stored through the in-memory host, as the PostgreSQL port reads the items table.
	for p, got := range live {
		if tag := strings.TrimPrefix(p, name+"/"+dirTags+"/"); got == d && !seen[tag] {
			out = append(out, tag)
		}
	}
	sort.Strings(out)
	return out, nil
}

func (t *twin) SubjectManifests(ctx context.Context, _ formats.Tx, repoID int64, name string, subject [32]byte) ([][32]byte, error) {
	ms, _ := t.Referrers(ctx, repoID, name, subject, "", nil, 1<<20)
	var out [][32]byte
	for _, m := range ms {
		out = append(out, m.Digest)
	}
	return out, nil
}

func (t *twin) Children(_ context.Context, _ formats.Tx, _ int64, name string, manifest [32]byte) ([][32]byte, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	var out [][32]byte
	for k, refs := range t.refs {
		if k.name != name || k.digest != manifest {
			continue
		}
		for _, r := range refs {
			if r.Kind == rows.KindManifest {
				out = append(out, r.Target)
			}
		}
	}
	return out, nil
}

func (t *twin) RecordManifestDeleted(_ context.Context, _ formats.Tx, in rows.ManifestDeleted) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.l().deleted = append(t.l().deleted, in)
	return nil
}

func (t *twin) CatalogNames(_ context.Context, _ int64, after string, limit int) ([]string, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	seen := map[string]bool{}
	for k := range t.manifests {
		if k.name > after {
			seen[k.name] = true
		}
	}
	var out []string
	for n := range seen {
		out = append(out, n)
	}
	sort.Strings(out)
	return out[:min(len(out), limit)], nil
}

// manifestKey names a manifest row of the single repository under test.
func manifestKey(name string, d [32]byte) mkey { return mkey{0, name, d} }

// digestN is a digest whose first byte is n, so digests sort in the order of their numbers.
func digestN(n byte) [32]byte {
	var d [32]byte
	d[0] = n
	d[31] = 1
	return d
}

// TagTargets reads a tag's manifest from the seeded tags, else from the item the in-memory host stores at the path.
func (t *twin) TagTargets(_ context.Context, _ formats.Tx, _ int64, paths []string) (map[string][32]byte, error) {
	out := map[string][32]byte{}
	for _, p := range paths {
		name, kind, tag, ok := splitLayout(p)
		if !ok || kind != dirTags {
			continue
		}
		t.mu.Lock()
		d, seeded := t.l().tags[name][tag]
		t.mu.Unlock()
		if seeded {
			out[p] = d
			continue
		}
		if t.host != nil {
			if ev, ok := t.host.SignatureEventOf(p, formats.OriginUpload); ok && len(ev.Digests.SHA256) == 32 {
				copy(d[:], ev.Digests.SHA256)
				out[p] = d
			}
		}
	}
	return out, nil
}

// EnqueueSignatureFetch records the targets the format queued; a subject that is not the digest the target names is an error.
func (t *twin) EnqueueSignatureFetch(_ context.Context, _ formats.Tx, _ int64, target string, subject [32]byte, refresh bool) error {
	if !strings.HasSuffix(target, "@"+digestText(subject)) {
		return fmt.Errorf("twin: subject %x is not the digest of target %q", subject, target)
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.calls["EnqueueSignatureFetch"]++
	if refresh {
		t.calls["EnqueueSignatureFetch:refresh"]++
	}
	t.fetches = append(t.fetches, target)
	return nil
}

// holdTags seeds the tags of a name a remote holds: their stored tag documents (HeldTags).
func (t *twin) holdTags(name string, tags ...string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.l().held == nil {
		t.l().held = map[string][]string{}
	}
	t.l().held[name] = append(t.l().held[name], tags...)
}

// HeldTags returns the tags holdTags seeded for the name, in byte order.
func (t *twin) HeldTags(_ context.Context, _ int64, name string) ([]string, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	out := slices.Clone(t.l().held[name])
	sort.Strings(out)
	return out, nil
}

// ManifestTags reads the seeded tags (putTag) and the references of the seeded indexes as the port's statement does; the repository of the
// answer is the one asked for.
func (t *twin) ManifestTags(_ context.Context, of []rows.ManifestName, skip, perManifest, limit int) ([]rows.ManifestTag, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.calls["ManifestTags"]++
	var out []rows.ManifestTag
	for _, m := range of {
		holders := map[[32]byte]string{m.Digest: ""}
		for k, refs := range t.refs {
			for _, r := range refs {
				if k.name != m.Name || r.Target != m.Digest || r.Platform == "" || r.Platform == rows.AttestationPlatform {
					continue
				}
				if !slices.ContainsFunc(refs, func(o rows.Reference) bool { return o.Platform == r.Platform && o.Target != r.Target }) {
					holders[k.digest] = r.Platform
				}
			}
		}
		var of []rows.ManifestTag
		for tag, d := range t.l().tags[m.Name] {
			if platform, ok := holders[d]; ok {
				of = append(of, rows.ManifestTag{ManifestName: m, Tag: tag, Platform: platform})
			}
		}
		slices.SortFunc(of, func(a, b rows.ManifestTag) int { return strings.Compare(a.Platform+" "+a.Tag, b.Platform+" "+b.Tag) })
		of = of[min(skip, len(of)):]
		out = append(out, of[:min(perManifest, len(of))]...)
	}
	return out[:min(limit, len(out))], nil
}
