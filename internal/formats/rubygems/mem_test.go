package rubygems

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/rubygems/gemtest"
	"github.com/guided-traffic/quader/internal/formats/rubygems/names"
	"github.com/guided-traffic/quader/internal/formats/rubygems/rows"
)

// twin is the in-memory twin of the data port: the gems by their fold, the files in the order of their publishes, the published events and
// the package versions whose facts were written.
type twin struct {
	mu        sync.Mutex
	listings  atomic.Int64 // the calls of Listed
	gems      []rows.Gem
	files     []rows.File
	published []rows.Published
	// docs are the documents a remote stored, by repository and path, as the engine stores them.
	docs map[docKey][]byte
	// versions are the package versions PutVersionFacts named, by id: the twin's way from a version to its files.
	versions map[int64]twinVersion
	// builds are the built indexes by repository, blobs their files and the remotes' stored documents by digest; requested counts
	// RequestBuild, onRequest builds at once where a test asks (buildsFor), clock is the time a build is stored at and putErr, where a
	// test sets it, is what PutBuild answers.
	builds    map[int64]rows.Build
	blobs     map[[32]byte][]byte
	requested int
	// repos are the qualified names a test gave repositories, by id; asked counts AddressFiles.
	repos     map[int64]string
	asked     int
	onRequest func(repoID int64) error
	clock     func() time.Time
	claims    string
	putErr    error
	// took is what a test says the last build of a repository took, pauses are the waits BuildPause asked the next runs for, and started is
	// when the run that stored the last build began.
	took    map[int64]time.Duration
	pauses  []time.Duration
	started time.Time
	// nameMembers are the members the builds took their names from, by repository.
	nameMembers map[int64]map[string]int64
}

// twinVersion is a package version of a repository.
type twinVersion struct {
	repoID        int64
	fold, version string
}

// docKey names a stored document of a remote.
type docKey struct {
	repo int64
	path string
}

// storeDocument stores a remote's document as the engine stores what it fetched.
func (t *twin) storeDocument(repoID int64, path string, doc []byte) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.docs == nil {
		t.docs = map[docKey][]byte{}
	}
	t.docs[docKey{repo: repoID, path: path}] = bytes.Clone(doc)
}

func (t *twin) StoredDocument(ctx context.Context, repoID int64, path string, limit int64) ([]byte, [32]byte, bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return formattest.StoredDocument(ctx, t.docs[docKey{repo: repoID, path: path}], limit)
}

func (t *twin) HoldDocumentDigest(_ context.Context, tx formats.Tx, repoID int64, path string) ([32]byte, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return formattest.HeldDigest(tx, t.docs[docKey{repo: repoID, path: path}])
}

var _ Store = (*twin)(nil)

func newTwin() *twin { return &twin{clock: time.Now} }

func (t *twin) gem(repoID int64, fold string) int {
	return slices.IndexFunc(t.gems, func(g rows.Gem) bool { return g.RepoID == repoID && g.Fold == fold })
}

func (t *twin) Gem(_ context.Context, _ formats.Tx, repoID int64, fold string) (rows.Gem, bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if i := t.gem(repoID, fold); i >= 0 {
		return t.gems[i], true, nil
	}
	return rows.Gem{}, false, nil
}

func (t *twin) LockGem(_ context.Context, _ formats.Tx, repoID int64, fold, name string) (string, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if i := t.gem(repoID, fold); i >= 0 {
		return t.gems[i].Name, nil
	}
	t.gems = append(t.gems, rows.Gem{RepoID: repoID, Fold: fold, Name: name})
	return name, nil
}

func (t *twin) Files(_ context.Context, _ formats.Tx, repoID int64, fold string) ([]rows.File, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	var out []rows.File
	for _, f := range t.files {
		if f.RepoID == repoID && f.Fold == fold {
			f.Spec = nil
			out = append(out, f)
		}
	}
	return out, nil
}

func (t *twin) PutFile(_ context.Context, _ formats.Tx, f rows.File) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	i := slices.IndexFunc(t.files, func(x rows.File) bool {
		return x.RepoID == f.RepoID && x.Fold == f.Fold && x.Version == f.Version && x.Platform == f.Platform
	})
	if i >= 0 {
		if t.files[i].State == rows.StateLive && (!t.files[i].Unread || t.files[i].SHA256 != f.SHA256) {
			return fmt.Errorf("twin: %s %s %s is live", f.Fold, f.Version, f.Platform)
		}
		t.files = slices.Delete(t.files, i, i+1)
	}
	f.State = rows.StateLive
	t.files = append(t.files, f)
	return nil
}

func (t *twin) SetInfoMD5(_ context.Context, _ formats.Tx, repoID int64, fold, md5 string) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if i := t.gem(repoID, fold); i >= 0 {
		t.gems[i].InfoMD5 = md5
		return nil
	}
	return fmt.Errorf("twin: no gem %s", fold)
}

func (t *twin) SetYank(_ context.Context, _ formats.Tx, c rows.YankChange) (bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	changed := false
	for i := range t.files {
		f := &t.files[i]
		if f.RepoID != c.RepoID || f.Fold != c.Fold || f.Version != c.Version || f.State != rows.StateLive || !slices.Contains(c.Files, f.Platform) {
			continue
		}
		if f.Yanked != c.Yanked || f.YankReason != c.Reason {
			f.Yanked, f.YankReason, changed = c.Yanked, c.Reason, true
		}
	}
	return changed, nil
}

func (t *twin) ListedSize(_ context.Context, repoID int64) (files, texts int64, err error) {
	for _, l := range t.list(repoID) {
		files++
		texts += int64(len(l.Fold) + len(l.Name) + len(l.Version) + len(l.Platform))
	}
	return files, texts, nil
}

func (t *twin) Listed(_ context.Context, repoID int64) ([]rows.Listed, error) {
	t.listings.Add(1)
	return t.list(repoID), nil
}

func (t *twin) list(repoID int64) []rows.Listed {
	t.mu.Lock()
	defer t.mu.Unlock()
	var out []rows.Listed
	for _, f := range t.files {
		if f.RepoID != repoID || f.State != rows.StateLive || f.Yanked || f.Unread {
			continue
		}
		g := t.gems[t.gem(repoID, f.Fold)]
		out = append(out, rows.Listed{
			Fold: f.Fold, Name: g.Name, InfoMD5: g.InfoMD5, Version: f.Version, Platform: f.Platform,
			Prerelease: f.Prerelease,
		})
	}
	slices.SortStableFunc(out, func(a, b rows.Listed) int { return cmp.Compare(a.Name, b.Name) })
	return out
}

func (t *twin) Spec(_ context.Context, repoID int64, fold, version, platform string) (rows.File, bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, f := range t.files {
		if f.RepoID == repoID && f.Fold == fold && f.Version == version && f.Platform == platform && f.State == rows.StateLive && !f.Unread {
			return f, true, nil
		}
	}
	return rows.File{}, false, nil
}

// PutVersionFacts notes the version: the rows of its dependencies and runtime are internal/formatdata/rubygems's.
func (t *twin) PutVersionFacts(_ context.Context, _ formats.Tx, versionID, repoID int64, fold, version string) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.versions == nil {
		t.versions = map[int64]twinVersion{}
	}
	t.versions[versionID] = twinVersion{repoID: repoID, fold: fold, version: version}
	return nil
}

// ViewFiles reads the live files of the versions PutVersionFacts named, by platform.
func (t *twin) ViewFiles(_ context.Context, versionIDs []int64, spec bool) ([]rows.ViewFile, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	var out []rows.ViewFile
	for _, id := range versionIDs {
		v, ok := t.versions[id]
		if !ok {
			continue
		}
		var fs []rows.ViewFile
		for _, f := range t.files {
			if f.RepoID != v.repoID || f.Fold != v.fold || f.Version != v.version || f.State != rows.StateLive {
				continue
			}
			var s struct {
				Summary *string `json:"summary"`
			}
			_ = json.Unmarshal(f.Spec, &s)
			vf := rows.ViewFile{
				VersionID: id, Platform: f.Platform, SHA256: f.SHA256, Size: f.Size, Attestations: f.Attestations, Yanked: f.Yanked,
				YankReason: f.YankReason, Unread: f.Unread,
			}
			if s.Summary != nil {
				vf.Summary = *s.Summary
			}
			if spec {
				vf.Spec = f.Spec
			}
			fs = append(fs, vf)
		}
		slices.SortFunc(fs, func(a, b rows.ViewFile) int { return cmp.Compare(a.Platform, b.Platform) })
		out = append(out, fs...)
	}
	return out, nil
}

// AddressFiles reads the files at a content address of the versions in the repositories the test named (repos), as they were published.
func (t *twin) AddressFiles(_ context.Context, versions []rows.VersionRef) ([]rows.AddressFile, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.asked++
	var out []rows.AddressFile
	for _, f := range t.files {
		ref := rows.VersionRef{Repo: t.repos[f.RepoID], Fold: f.Fold, Version: f.Version}
		if !names.Address(f.Platform) || f.State == rows.StateDeleted || !slices.Contains(versions, ref) {
			continue
		}
		var s struct {
			Platform     string          `json:"platform"`
			RequiredRuby json.RawMessage `json:"requiredRuby"`
		}
		_ = json.Unmarshal(f.Spec, &s)
		out = append(out, rows.AddressFile{VersionRef: ref, Name: f.Name, Address: f.Platform, Platform: s.Platform, RequiredRuby: s.RequiredRuby})
	}
	return out, nil
}

// ViewFind finds nothing: the summary search is the PostgreSQL port's statement.
func (t *twin) ViewFind(context.Context, []string, string, int) ([]int64, error) { return nil, nil }

func (t *twin) StoredVersions(_ context.Context, repoID int64, fold string, limit int) ([]string, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	var out []string
	for i := len(t.files) - 1; i >= 0 && len(out) < limit; i-- {
		if f := t.files[i]; f.RepoID == repoID && f.Fold == fold && f.State == rows.StateLive && !slices.Contains(out, f.Version) {
			out = append(out, f.Version)
		}
	}
	return out, nil
}

func (t *twin) RecordPublished(_ context.Context, _ formats.Tx, p rows.Published) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.published = append(t.published, p)
	return nil
}

func (t *twin) file(repoID int64, fold, version, platform string) int {
	return slices.IndexFunc(t.files, func(f rows.File) bool {
		return f.RepoID == repoID && f.Fold == fold && f.Version == version && f.Platform == platform
	})
}

func (t *twin) RemoveFile(_ context.Context, _ formats.Tx, repoID int64, fold, version, platform, state string) (bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	i := t.file(repoID, fold, version, platform)
	if i < 0 || t.files[i].State == rows.StateDeleted {
		return false, nil
	}
	if t.files[i].RemovedAt.IsZero() {
		t.files[i].RemovedAt = time.Now()
	}
	t.files[i].State = state
	return true, nil
}

func (t *twin) RestoreFile(_ context.Context, _ formats.Tx, repoID int64, fold, version, platform string) (bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	i := t.file(repoID, fold, version, platform)
	if i < 0 || t.files[i].State != rows.StateTrashed {
		return false, nil
	}
	t.files[i].State, t.files[i].RemovedAt = rows.StateLive, time.Time{}
	return true, nil
}

func (t *twin) CopyFile(_ context.Context, _ formats.Tx, c rows.CopiedFile) (bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	i := t.file(c.FromRepoID, c.FromFold, c.Version, c.Platform)
	if i < 0 || t.files[i].State != rows.StateLive || t.files[i].Unread {
		return false, nil
	}
	f := t.files[i]
	f.RepoID, f.Fold, f.Yanked, f.YankReason = c.ToRepoID, c.Fold, c.Yanked, c.YankReason
	if j := t.file(c.ToRepoID, c.Fold, c.Version, c.Platform); j >= 0 {
		if t.files[j].State == rows.StateLive {
			return false, fmt.Errorf("twin: %s %s %s is live", c.Fold, c.Version, c.Platform)
		}
		t.files = slices.Delete(t.files, j, j+1)
	}
	t.files = append(t.files, f)
	return true, nil
}

func (t *twin) SetAttestations(_ context.Context, _ formats.Tx, f rows.File) (bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	i := t.file(f.RepoID, f.Fold, f.Version, f.Platform)
	if i < 0 || t.files[i].State != rows.StateLive || t.files[i].SHA256 != f.SHA256 {
		return false, nil
	}
	t.files[i].Attestations = true
	return true, nil
}

// proceedResolver lets every first version through the shadowing check.
type proceedResolver struct{ formattest.Resolver }

func (proceedResolver) ShadowCheck(context.Context, *formats.Request, string) (formats.ShadowOutcome, error) {
	return formats.ShadowOutcome{Proceed: true}, nil
}

// hostOptions is a fresh host over the twin and a resolver that lets every push through.
func hostOptions() formattest.HostOptions {
	return formattest.HostOptions{Data: newTwin(), Resolver: proceedResolver{}}
}

// send sends a request of the format's routes.
func send(h *formattest.Host, method, p string, body []byte, opts ...func(*http.Request)) (*formattest.Response, error) {
	return h.Serve(context.Background(), method, p, bytes.NewReader(body), false, append([]func(*http.Request){func(r *http.Request) {
		r.ContentLength = int64(len(body))
	}}, opts...)...)
}

// octets sets the Content-Type of a raw push.
func octets(r *http.Request) { r.Header.Set("Content-Type", "application/octet-stream") }

// pushed is a seed step: the push of a gem that must store it.
func pushed(s gemtest.Spec) func(h *formattest.Host) error {
	return func(h *formattest.Host) error {
		r, err := send(h, http.MethodPost, pathPush, gemtest.Gem(s), octets)
		if err == nil && r.Code != http.StatusOK {
			err = fmt.Errorf("push %s: %d %s", gemtest.Full(s), r.Code, r.Body.String())
		}
		return err
	}
}

func (t *twin) Build(_ context.Context, repoID int64) (rows.Build, bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	b, ok := t.builds[repoID]
	if ok {
		b.Files = maps.Clone(b.Files)
		b.Cursors = slices.Clone(b.Cursors)
	}
	return b, ok, nil
}

func (t *twin) PutBuild(_ context.Context, b rows.Build, files map[string]io.Reader, ns rows.NameMembers) error {
	if t.putErr != nil {
		return t.putErr
	}
	read := map[string][]byte{}
	for n, r := range files {
		body, err := io.ReadAll(r)
		if err != nil {
			return err
		}
		read[n] = body
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.init()
	old := t.builds[b.RepoID]
	b.Files = maps.Clone(old.Files)
	if b.Files == nil {
		b.Files = map[string]rows.Blob{}
	}
	for n, body := range read {
		sum := sha256.Sum256(body)
		t.blobs[sum] = body
		b.Files[n] = rows.Blob{SHA256: sum, Size: int64(len(body))}
	}
	b.BuiltAt, b.Failed, b.Failure, t.started = t.clock(), "", "", b.Started
	t.builds[b.RepoID] = b
	if ns.Whole || t.nameMembers[b.RepoID] == nil {
		if t.nameMembers == nil {
			t.nameMembers = map[int64]map[string]int64{}
		}
		t.nameMembers[b.RepoID] = map[string]int64{}
	}
	for n, m := range ns.Members {
		t.nameMembers[b.RepoID][n] = m
	}
	if ns.Rewritten {
		maps.DeleteFunc(t.nameMembers[b.RepoID], func(_ string, m int64) bool { return m == 0 })
	}
	return nil
}

func (t *twin) BuildMember(_ context.Context, repoID int64, name string) (int64, bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	id, ok := t.nameMembers[repoID][name]
	return id, ok, nil
}

func (t *twin) init() {
	if t.builds == nil {
		t.builds = map[int64]rows.Build{}
	}
	if t.blobs == nil {
		t.blobs = map[[32]byte][]byte{}
	}
}

func (t *twin) FailBuild(_ context.Context, repoID int64, fingerprint, reason string) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.init()
	b := t.builds[repoID]
	b.RepoID, b.Failed, b.Failure = repoID, fingerprint, reason
	t.builds[repoID] = b
	return nil
}

func (t *twin) RequestBuild(_ context.Context, repoID int64, _ bool) error {
	t.mu.Lock()
	t.requested++
	run := t.onRequest
	t.mu.Unlock()
	if run == nil {
		return nil
	}
	return run(repoID)
}

// twinInterval is the twin's rubygems.virtual_index_interval.
const twinInterval = time.Minute

func (t *twin) BuildPause(_ context.Context, repoID int64) (time.Duration, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	rest := t.builds[repoID].BuiltAt.Add(min(t.took[repoID], twinInterval)).Sub(t.clock())
	if rest <= 0 {
		return 0, nil
	}
	t.pauses = append(t.pauses, rest)
	return rest, nil
}

func (t *twin) ClaimsFingerprint(context.Context, []int64) (string, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.claims, nil
}

func (t *twin) StoredBlob(_ context.Context, repoID int64, path string) (rows.Blob, bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	doc, ok := t.docs[docKey{repo: repoID, path: path}]
	if !ok {
		return rows.Blob{}, false, nil
	}
	t.init()
	sum := sha256.Sum256(doc)
	t.blobs[sum] = doc
	return rows.Blob{SHA256: sum, Size: int64(len(doc))}, true, nil
}

func (t *twin) OpenBlob(_ context.Context, b rows.Blob, off, n int64) (io.ReadCloser, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	body, ok := t.blobs[b.SHA256]
	if !ok || off < 0 || n < 0 || off+n > int64(len(body)) {
		return nil, fmt.Errorf("twin: no blob of %d bytes from %d", n, off)
	}
	return io.NopCloser(bytes.NewReader(body[off : off+n])), nil
}

// buildsFor makes the twin build what a request of the Host asks for at once, as the job rubygems-index would: the Host's repository,
// a remote under its rules or a virtual repository over the Host's members, read without a claim.
func (t *twin) buildsFor(h *formattest.Host) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.onRequest = func(repoID int64) error {
		// The job keeps a build's error and tries again; the request that asked sees only the failure FailBuild recorded.
		_ = RunIndex(context.Background(), t, hostSource{h}, repoID, false, t.clock())
		return nil
	}
}

// hostSource is the repository model of a Host for a build.
type hostSource struct{ h *formattest.Host }

func (s hostSource) BuildRepository(_ context.Context, id int64) (BuildRepo, bool, error) {
	if id != s.h.Ref().ID {
		return BuildRepo{}, false, nil
	}
	return BuildRepoOf(&formats.Request{Repo: s.h.Repo()}), true, nil
}

func (s hostSource) CatchUp(context.Context) error { return nil }
