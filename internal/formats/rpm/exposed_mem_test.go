package rpm

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/rpm/build"
	"github.com/guided-traffic/quader/internal/formats/rpm/repodata"
	"github.com/guided-traffic/quader/internal/formats/rpm/rows"
	"github.com/guided-traffic/quader/internal/formats/rpm/rpmfile"
	"github.com/guided-traffic/quader/internal/formats/rpm/rpmtest"
	"github.com/guided-traffic/quader/internal/formats/rpm/rpmtest/rpmtree"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// exposedTwin is the twin's part an endpoint with exposure rules reads: the generations the twin's builds published by root, the newest
// first, the repomd.xml it signed, and the package files remote members cache by member id, each path with its SHA-256 in hex; asked
// counts the reads of the cached files, states the reads of their state, pages the paths of each read of PathVersions.
type exposedTwin struct {
	gens   map[string][]map[string]string
	signed [][]byte
	cached map[int64]map[string]string
	asked  int
	states int
	pages  []int
}

// cache records a package file a remote member caches.
func (t *twin) cache(memberID int64, path string, body []byte) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.exposed.cached == nil {
		t.exposed.cached = map[int64]map[string]string{}
	}
	if t.exposed.cached[memberID] == nil {
		t.exposed.cached[memberID] = map[string]string{}
	}
	sum := sha256.Sum256(body)
	t.exposed.cached[memberID][path] = hex.EncodeToString(sum[:])
}

// below is what the members cache below a root.
func (t *twin) below(memberIDs []int64, root string) map[int64]map[string]string {
	out := map[int64]map[string]string{}
	for _, id := range memberIDs {
		for p, sum := range t.exposed.cached[id] {
			if root == "" || strings.HasPrefix(p, root+"/") {
				if out[id] == nil {
					out[id] = map[string]string{}
				}
				out[id][p] = sum
			}
		}
	}
	return out
}

// CacheState is the files the members cache below the root, sorted: it changes with them, as the data port's count and sum of ids do.
func (t *twin) CacheState(_ context.Context, memberIDs []int64, root string) (string, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.exposed.states++
	var parts []string
	for id, files := range t.below(memberIDs, root) {
		for p, sum := range files {
			parts = append(parts, fmt.Sprint(id, ":", p, ":", sum))
		}
	}
	slices.Sort(parts)
	return strings.Join(parts, " "), nil
}

func (t *twin) CachedPackages(_ context.Context, memberIDs []int64, root string) (map[int64]map[string]string, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.exposed.asked++
	return t.below(memberIDs, root), nil
}

func (t *twin) Generations(_ context.Context, repoID int64, root string) ([]map[string]string, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return slices.Clone(t.exposed.gens[rootKey(repoID, root)]), nil
}

// SignRepoMD signs as the custody's key would, deterministically: a block that names the digest of the repomd.xml and the time.
func (t *twin) SignRepoMD(_ context.Context, _ int64, repomd []byte, at time.Time) ([]byte, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.exposed.signed = append(t.exposed.signed, repomd)
	return fakeSignature(repomd, at), nil
}

// fakeSignature stands for a detached signature of repomd.xml at a time.
func fakeSignature(repomd []byte, at time.Time) []byte {
	sum := sha256.Sum256(repomd)
	return []byte("-----BEGIN PGP SIGNATURE-----\n\n" + hex.EncodeToString(sum[:]) + " " + at.UTC().Format(time.RFC3339) +
		"\n-----END PGP SIGNATURE-----\n")
}

// publish is the index build of the twin (R-RPM-012): every root with live rows rendered from their frames in their upload order and
// its attached documents at the time at, its files, repomd.xml and signature stored as generated items, the generation recorded as the
// newest.
func publish(at time.Time) func(h *formattest.Host) error {
	return func(h *formattest.Host) error {
		t := twinOf(h)
		repoID := h.Ref().ID
		t.mu.Lock()
		byRoot := map[string][]build.Frames{}
		var roots []string
		for _, id := range t.order {
			r, ok := t.rows[id]
			if !ok || r.State != rows.StateLive || r.RepoID != repoID {
				continue
			}
			if _, seen := byRoot[r.Root]; !seen {
				roots = append(roots, r.Root)
			}
			byRoot[r.Root] = append(byRoot[r.Root], build.Frames{Primary: r.Primary, Filelists: r.Filelists, Other: r.Other})
		}
		attached := map[string][]build.Attached{}
		for _, root := range roots {
			for k, d := range t.docs {
				if name, ok := strings.CutPrefix(k, rootKey(repoID, root)+"\x00"); ok {
					attached[root] = append(attached[root], build.Attached{Name: name, Body: d.Body})
				}
			}
		}
		t.mu.Unlock()
		for _, root := range roots {
			gen, err := rpmtree.Render(byRoot[root], attached[root], at)
			if err != nil {
				return err
			}
			for _, f := range gen.Files {
				h.PutItem(build.Under(root, f.Path), f.Media, f.Body)
			}
			h.PutItem(build.Under(root, build.RepoMD), build.MediaRepoMD, gen.RepoMD)
			h.PutItem(build.Under(root, build.RepoMDSig), build.MediaSignature, fakeSignature(gen.RepoMD, at))
			t.mu.Lock()
			if t.exposed.gens == nil {
				t.exposed.gens = map[string][]map[string]string{}
			}
			key := rootKey(repoID, root)
			t.exposed.gens[key] = append([]map[string]string{gen.Hashed}, t.exposed.gens[key]...)
			t.mu.Unlock()
		}
		return nil
	}
}

// published stores a generation of a root as a build of a virtual repository publishes it (R-RPM-021): the packages of the specs,
// noarch, at the hrefs below the root, rendered at the time at; no package row is written, since a virtual repository holds none.
func published(root string, at time.Time, hrefs []string, specs ...rpmtest.Spec) func(h *formattest.Host) error {
	return publishedWith(root, at, nil, hrefs, specs...)
}

// publishedWith is published with the attached documents of the root.
func publishedWith(root string, at time.Time, attached []build.Attached, hrefs []string, specs ...rpmtest.Spec) func(h *formattest.Host) error {
	return func(h *formattest.Host) error {
		frames := make([]build.Frames, 0, len(specs))
		for i, s := range specs {
			s.Arch, s.Summary = "noarch", "a test package"
			data := rpmtest.Build(s)
			p, err := rpmfile.Read(context.Background(), bytes.NewReader(data))
			if err != nil {
				return err
			}
			sum := sha256.Sum256(data)
			e, err := repodata.Render(p, repodata.Facts{PkgID: hex.EncodeToString(sum[:]), Size: int64(len(data)), FileTime: 1, Href: hrefs[i]})
			if err != nil {
				return err
			}
			frames = append(frames, e.Frames)
		}
		gen, err := rpmtree.Render(frames, attached, at)
		if err != nil {
			return err
		}
		for _, f := range gen.Files {
			h.PutItem(build.Under(root, f.Path), f.Media, f.Body)
		}
		h.PutItem(build.Under(root, build.RepoMD), build.MediaRepoMD, gen.RepoMD)
		h.PutItem(build.Under(root, build.RepoMDSig), build.MediaSignature, fakeSignature(gen.RepoMD, at))
		t := twinOf(h)
		t.mu.Lock()
		defer t.mu.Unlock()
		if t.exposed.gens == nil {
			t.exposed.gens = map[string][]map[string]string{}
		}
		key := rootKey(h.Ref().ID, root)
		t.exposed.gens[key] = append([]map[string]string{gen.Hashed}, t.exposed.gens[key]...)
		return nil
	}
}

// reachPrimary reads what dnf reads of a root's repomd.xml (R-RPM-005): the document, and the primary it names, fetched from the same
// repository and endpoint, held to the digest repomd.xml gives it and decompressed.
func reachPrimary(p string, doc []byte, get func(string) (*formattest.Response, error)) (string, error) {
	md, err := repodata.ReadRepoMD(doc, untrusted.Limits{})
	if err != nil {
		return "", err
	}
	d, ok := md.Find("primary")
	if !ok {
		return "", errors.New("repomd.xml names no primary")
	}
	at := strings.TrimSuffix(p, DirRepodata+"/"+RepoMD) + d.Location
	resp, err := get(at)
	if err != nil {
		return "", err
	}
	if resp.Code != http.StatusOK {
		return "", fmt.Errorf("GET %s: %d %s", at, resp.Code, resp.Body.String())
	}
	if sum := sha256.Sum256(resp.Body.Bytes()); hex.EncodeToString(sum[:]) != d.Checksum {
		return "", fmt.Errorf("%s is not the file repomd.xml names", at)
	}
	r, err := repodata.Decompress(context.Background(), bytes.NewReader(resp.Body.Bytes()), d.Location, 1<<20)
	if err != nil {
		return "", err
	}
	text, err := io.ReadAll(r)
	return string(doc) + string(text), err
}
