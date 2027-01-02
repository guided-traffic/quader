package huggingface

import (
	"cmp"
	"context"
	"crypto/sha1" //nolint:gosec // the git blob digest of the fixture's files
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/huggingface/rows"
)

// The fixture's upstream: one model of two commits, each of four files of a few bytes. Of each commit, config.json and tokenizer.json
// match the default downloadFiles, so the plan of a commit is two files and the kit's check of a probe of the version sees one that
// leaves a file out (R-REPO-065); README.md is in git as well, model.gguf and tokenizer.json in LFS. A local repository's seeds write the
// first three.

const (
	hubURL    = "https://huggingface.co/"
	testModel = "acme/tiny"
	// refusedCommit is the commit the default branch names, the version the kit's delivery rule refuses; keptCommit the commit of the
	// tag v1.0. Neither occurs in a digest of the fixture.
	refusedCommit = "fedcba0987654321fedcba0987654321fedcba09"
	keptCommit    = "1234567890abcdef1234567890abcdef12345678"
	// otherModel is the second package of check 21.
	otherModel  = "acme/other"
	otherCommit = "abababababababababababababababababababab"
	// testDataset is the fixture's dataset, of the model's ID and its two commits: a second package beside the model (R-HF-041).
	testDataset = datasetPrefix + testModel
)

// cardSample is the body text of every commit's model card (R-HF-018), the fixture's wiki sample: no other file, document or header of
// the fixture holds it.
const cardSample = "The tiny model answers every prompt with its own card."

// testFile is one file of a commit.
type testFile struct {
	path string
	data []byte
	lfs  bool
}

// commitFiles are the files of a commit: the commit is in their content, so that two commits hold different bytes.
func commitFiles(commit string) []testFile {
	return []testFile{
		{path: "config.json", data: []byte(`{"model_type":"tiny","commit":"` + commit[:8] + `"}`)},
		{path: "README.md", data: []byte("---\nlicense: mit\n---\n# tiny " + commit[:8] + "\n\n" + cardSample + "\n")},
		{path: "model.gguf", data: []byte("GGUF tiny weights " + commit[:8]), lfs: true},
	}
}

// gitOID is the git blob digest of data.
func gitOID(data []byte) string {
	h := sha1.New() //nolint:gosec // see the import
	h.Write([]byte("blob " + strconv.Itoa(len(data)) + "\x00"))
	h.Write(data)
	return hex.EncodeToString(h.Sum(nil))
}

// listingDoc is the stored page of a commit's listing, the whole listing in one page.
func listingDoc(files []testFile) []byte {
	page := listingPage{Entries: []Entry{}}
	for _, f := range files {
		e := Entry{Type: entryFile, OID: gitOID(f.data), Size: int64(len(f.data)), Path: f.path}
		if f.lfs {
			sum := sha256.Sum256(f.data)
			e.OID = gitOID([]byte("version https://git-lfs.github.com/spec/v1\n"))
			e.LFS = &LFS{OID: hex.EncodeToString(sum[:]), Size: int64(len(f.data)), PointerSize: 130}
		}
		page.Entries = append(page.Entries, e)
	}
	b, err := json.Marshal(page)
	if err != nil {
		panic(err)
	}
	return b
}

// modelInfoDoc is a model info as the Hub writes it, with a xetHash the format removes.
func modelInfoDoc(id, commit string) []byte {
	return []byte(`{"_id":"0","id":"` + id + `","sha":"` + commit + `","private":false,"gated":false,"tags":["gguf"],` +
		`"siblings":[{"rfilename":"config.json"},{"rfilename":"model.gguf","xetHash":"00"}]}`)
}

// refsDocOf are the refs of the fixture's model: main names main, the tag v1.0 names tag.
func refsDocOf(main, tag string) []byte {
	return []byte(`{"branches":[{"name":"main","ref":"refs/heads/main","targetCommit":"` + main + `"}],` +
		`"tags":[{"name":"v1.0","ref":"refs/tags/v1.0","targetCommit":"` + tag + `"}],"converts":[]}`)
}

// hubFiles are the files of a commit on the fixture's Hub: commitFiles and tokenizer.json, the second file of a probe's plan, in LFS as a
// large tokenizer is on the Hub, so that the kit's check 28 holds a planned file to the SHA-256 its listing names (R-HF-007); a
// dataset's are datasetFiles.
func hubFiles(pkg, commit string) []testFile {
	if nameOf(pkg).typ == typeDataset {
		return datasetFiles(commit)
	}
	return append(commitFiles(commit), testFile{path: "tokenizer.json", data: []byte(`{"version":"1.0","commit":"` + commit[:8] + `"}`), lfs: true})
}

// datasetFiles are the files of a commit of the fixture's dataset: a card, a CSV file in git and a Parquet file in LFS, each naming the
// commit and none the model card's wiki sample.
func datasetFiles(commit string) []testFile {
	return []testFile{
		{path: "README.md", data: []byte("---\nlicense: mit\ntask_categories:\n- text-classification\n---\n# tickets " + commit[:8] + "\n")},
		{path: "data/train.csv", data: []byte("text,label\nhello " + commit[:8] + ",1\n")},
		{path: "data/train.parquet", data: []byte("PAR1 tickets " + commit[:8] + " PAR1"), lfs: true},
	}
}

// infoDoc is the info of a package at a commit as the Hub writes it: a model's, or a dataset's of its ID without the type's prefix.
func infoDoc(pkg, commit string) []byte {
	if n := nameOf(pkg); n.typ == typeDataset {
		return []byte(`{"_id":"0","id":"` + n.id + `","sha":"` + commit + `","private":false,"gated":false,"tags":["task_categories:text-classification"],` +
			`"siblings":[{"rfilename":"README.md"},{"rfilename":"data/train.parquet","xetHash":"00"}],"cardData":{"license":"mit"}}`)
	}
	return modelInfoDoc(pkg, commit)
}

// addCommit puts a commit's documents and files into m.
func addCommit(m *formattest.MemRemote, pkg, commit string) {
	files := hubFiles(pkg, commit)
	m.Docs[RevisionInfoPath(pkg, commit)] = infoDoc(pkg, commit)
	m.Docs[ListingPath(pkg, commit)] = listingDoc(files)
	for _, f := range files {
		m.Artifacts[FilePath(pkg, commit, f.path)] = f.data
	}
}

// upstream is the fixture's Hub: the model with both commits, the default branch at refusedCommit, the other model, and the dataset of
// the model's ID with the model's commits, refs and branch.
func upstream() *formattest.MemRemote {
	m := &formattest.MemRemote{Docs: map[string][]byte{}, Artifacts: map[string][]byte{}}
	for _, pkg := range []string{testModel, testDataset} {
		m.Docs[InfoPath(pkg)] = infoDoc(pkg, refusedCommit)
		m.Docs[RevisionInfoPath(pkg, "main")] = infoDoc(pkg, refusedCommit)
		m.Docs[RevisionInfoPath(pkg, "v1.0")] = infoDoc(pkg, keptCommit)
		m.Docs[RefsPath(pkg)] = refsDocOf(refusedCommit, keptCommit)
		addCommit(m, pkg, refusedCommit)
		addCommit(m, pkg, keptCommit)
	}
	m.Docs[InfoPath(otherModel)] = modelInfoDoc(otherModel, otherCommit)
	m.Docs[RefsPath(otherModel)] = refsDocOf(otherCommit, otherCommit)
	addCommit(m, otherModel, otherCommit)
	return m
}

// onRemote runs a content case on a remote repository over the fixture's Hub.
func onRemote() *formattest.ContentRemote {
	return &formattest.ContentRemote{URL: hubURL, Upstream: upstream}
}

// fillCommit stores every file of a commit of a model, or of a dataset, as a remote's fill stores it once the commit's listing proved it.
func fillCommit(id, commit string) func(h *formattest.Host) error {
	files := commitFiles(commit)
	if nameOf(id).typ == typeDataset {
		files = datasetFiles(commit)
	}
	return func(h *formattest.Host) error {
		bind(h)
		for _, f := range files {
			p := formats.Path{Path: FilePath(id, commit, f.path)}
			s, _ := parseStored(p.Path)
			if _, err := h.Fill(ctxBackground(), p, "", f.data, inspection(ctxBackground(), h.FillContext(), s)); err != nil {
				return err
			}
		}
		return nil
	}
}

// memStore is the in-memory twin of the data port: it reads the kit host's generic rows as internal/formatdata/huggingface reads the
// database's, and keeps the listings in a map. A fixture's seed binds it to the host it seeds.
type memStore struct {
	h        *formattest.Host
	mu       sync.Mutex
	listings map[string]any
	// docs are the stored documents Documents reads, those of every repository; a test of the screens sets them.
	docs []rows.Document
	// reads counts the calls of Documents by their prefix.
	reads map[string]int
	// files are the stored files File reads, by their stored path, those of every version; a test of the model card sets them.
	files map[string][]byte
	// attrs are the attributes of versions by row id that VersionAttributes reads; a test of the screens sets them.
	attrs map[int64][]byte
	// commits are the commits of the versions of attrs by row id, which LatestFacts reads the newest of.
	commits map[int64]string
	// nameReads counts the calls of NameDocuments.
	nameReads int
	// loc are the rows of a local repository (fixture_local_test.go).
	loc *memLocal
	// bySHA256 counts the calls of LocalFilesBySHA256, listed those of LocalFiles.
	bySHA256, listed int
	// names is the count CountLocalRefs answers instead of the twin's rows, where a test sets it: a model at its bound without its rows.
	names int
}

func (m *memStore) File(_ context.Context, _ int64, path string, max int64) ([]byte, bool, error) {
	b, ok := m.files[path]
	if !ok || int64(len(b)) > max {
		return nil, ok, nil
	}
	return b, true, nil
}

func (m *memStore) Documents(_ context.Context, _ int64, prefix string, want func(path, variant string) bool) ([]rows.Document, error) {
	m.mu.Lock()
	if m.reads == nil {
		m.reads = map[string]int{}
	}
	m.reads[prefix]++
	m.mu.Unlock()
	var out []rows.Document
	for _, d := range m.docs {
		if strings.HasPrefix(d.Path, prefix) && want(d.Path, d.Variant) {
			out = append(out, d)
		}
	}
	return out, nil
}

func (m *memStore) RepoDocuments(ctx context.Context, repoID int64, prefix string, want func(path, variant string) bool) ([]rows.Document, [32]byte, error) {
	docs, _ := m.Documents(ctx, repoID, prefix, want)
	all := documentsText(docs)
	_, sum, _, err := formattest.StoredDocument(ctx, all, int64(len(all)))
	return docs, sum, err
}

func (m *memStore) RepoDocumentsDigest(ctx context.Context, _ formats.Tx, repoID int64, prefix string, want func(path, variant string) bool) ([32]byte, error) {
	docs, err := m.Documents(ctx, repoID, prefix, want)
	return formattest.StoredDigest(documentsText(docs)), err
}

// documentsText are the documents as one text, nil for none.
func documentsText(docs []rows.Document) []byte {
	var out []byte
	for _, d := range docs {
		out = fmt.Appendf(out, "%s %s %s\n", d.Path, d.Variant, d.Body)
	}
	return out
}

// RefDocuments reads the documents of every repository at the paths of each query, by model, as the data port's statement selects them.
func (m *memStore) RefDocuments(_ context.Context, _ int64, rqs []rows.RefsQuery, want func(model, path, variant string) bool) (map[string][]rows.Document, error) {
	out := map[string][]rows.Document{}
	for _, rq := range rqs {
		for _, d := range m.docs {
			at := d.Path == rq.Info || d.Path == rq.Refs || strings.HasPrefix(d.Path, rq.Revisions)
			if at && d.Variant == "" && want(rq.Model, d.Path, d.Variant) {
				out[rq.Model] = append(out[rq.Model], d)
			}
		}
	}
	return out, nil
}

// NameDocuments reads as RefDocuments does, within the budget of one call.
func (m *memStore) NameDocuments(ctx context.Context, repoID int64, rqs []rows.RefsQuery, want func(model, path, variant string) bool) (map[string][]rows.Document, error) {
	got, _ := m.RefDocuments(ctx, repoID, rqs, want)
	out := map[string][]rows.Document{}
	var budget rows.NameBudget
	for _, rq := range rqs {
		var sizes []int64
		for _, d := range got[rq.Model] {
			sizes = append(sizes, int64(len(d.Body)))
		}
		if len(sizes) > 0 && budget.Admit(len(sizes), sizes) {
			out[rq.Model] = got[rq.Model]
		}
	}
	m.nameReads++
	return out, nil
}

// CommitAttributes reads attrs by the commits a test names in commits.
func (m *memStore) CommitAttributes(_ context.Context, _ int64, of []rows.Commit) (map[rows.Commit][]byte, error) {
	out := map[rows.Commit][]byte{}
	for id, c := range m.commits {
		for _, x := range of {
			if x.ID == c {
				out[x] = m.attrs[id]
			}
		}
	}
	return out, nil
}

func (m *memStore) VersionAttributes(_ context.Context, ids []int64) (map[int64][]byte, error) {
	out := map[int64][]byte{}
	for _, id := range ids {
		if a, ok := m.attrs[id]; ok {
			out[id] = a
		}
	}
	return out, nil
}

// LatestFacts reads the queried documents of every repository, and the commit of commits with the newest committedAt of its
// attributes: a test of the latest commit sets the documents, the attributes and the commits of one model.
func (m *memStore) LatestFacts(_ context.Context, qs []rows.LatestQuery) (map[int64]rows.LatestFacts, error) {
	out := map[int64]rows.LatestFacts{}
	newest, at := "", ""
	for id, c := range m.commits {
		var va versionAttributes
		if json.Unmarshal(m.attrs[id], &va) == nil && va.CommittedAt > at {
			newest, at = c, va.CommittedAt
		}
	}
	for _, x := range qs {
		f := rows.LatestFacts{Newest: newest}
		for _, d := range m.docs {
			if d.Variant == "" && (d.Path == x.Info || d.Path == x.Refs || d.Path == x.Main) {
				f.Documents = append(f.Documents, d)
			}
		}
		out[x.VersionID] = f
	}
	return out, nil
}

func (m *memStore) CachedListing(key string) (any, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	v, ok := m.listings[key]
	return v, ok
}

func (m *memStore) CacheListing(key string, v any, _ int64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.listings == nil {
		m.listings = map[string]any{}
	}
	m.listings[key] = v
}

var _ Store = (*memStore)(nil)

func (m *memStore) Stored(ctx context.Context, _ int64, name string, limit int) ([]string, error) {
	if m.h == nil || limit <= 0 {
		return nil, nil
	}
	vs, _, err := m.h.Packages().Versions(ctx, m.h.Ref(), name)
	if err != nil {
		return nil, err
	}
	slices.SortFunc(vs, func(a, b formats.VersionRow) int {
		if c := b.CreatedAt.Compare(a.CreatedAt); c != 0 {
			return c
		}
		return cmp.Compare(b.ID, a.ID)
	})
	out := []string{}
	for _, v := range vs[:min(len(vs), limit)] {
		out = append(out, v.Version)
	}
	return out, nil
}

// hostOptions are the options of a kit host: the twin of the data port.
func hostOptions() formattest.HostOptions {
	return formattest.HostOptions{Data: &memStore{}, XetTokens: fixedXetTokens{}, Resolver: proceedResolver{}}
}

// fixedXetTokens issues the one token of the fixture, as the composition root's issuer would for the caller (R-HF-029).
type fixedXetTokens struct{}

// fixedXetToken is the token fixedXetTokens issues and fixedXetExpiry the moment it expires.
const (
	fixedXetToken  = "xet-token-of-the-fixture" //nolint:gosec // G101: a test's stand-in, no credential
	fixedXetExpiry = 1_900_000_000
)

func (fixedXetTokens) Issue(*formats.Request, string, bool) (string, time.Time, error) {
	return fixedXetToken, time.Unix(fixedXetExpiry, 0), nil
}

// bind binds the host's twin to the host.
func bind(h *formattest.Host) {
	if m, ok := h.FormatData(ID).(*memStore); ok {
		m.h = h
	}
}
