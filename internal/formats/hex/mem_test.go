package hex

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/hex/etf"
	"github.com/guided-traffic/quader/internal/formats/hex/hextest"
	"github.com/guided-traffic/quader/internal/formats/hex/registry"
	"github.com/guided-traffic/quader/internal/formats/hex/rows"
)

// testKey is the repository key of the twin: one 2048-bit RSA key per test binary, made once.
var testKey = sync.OnceValue(func() *rsa.PrivateKey {
	k, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		panic(err)
	}
	return k
})

// twinRow is a release the twin holds.
type twinRow struct {
	rows.Release
	at time.Time
	// What an upstream says of the release, and its documentation. A remote's row without an item holds no tarball.
	retired   *rows.Retirement
	unknown   []byte
	docs      int64
	versionID int64
	// infected is the malware gate's verdict: the registry resources of its repository leave the release out.
	infected bool
}

// detail is the release as the package's information and the screens read it.
func (r twinRow) detail() rows.Detail {
	return rows.Detail{
		Version: r.Version, OuterChecksum: r.OuterChecksum, Requirements: r.Requirements, Meta: r.Meta, Retired: r.retired,
		HasDocs: r.docs != 0, PublishedAt: r.at, ChangedAt: r.at,
	}
}

// packageKey names a package of a repository.
type packageKey struct {
	repo int64
	name string
}

// twin is the in-memory twin of the data port: the releases by repository, name and version in the order of their publishes, and the
// published and retirement events. Of the items' state it knows what the admission of a publish asks, whether a tarball lies in the
// trash; a row is served until its tarball is removed for good, and has the documentation it was given.
type twin struct {
	mu        sync.Mutex
	host      *formattest.Host // told by a request below api/ (call, post); nil in a test without one
	releases  []twinRow
	published []rows.Published
	retired   []rows.RetireChange
	packages  map[packageKey]rows.UpstreamPackage
	lists     map[int64]rows.KeyLists
	// written is the release PutRelease or HoldRelease wrote last, whose version PutDependencies is told of next.
	written int
	// settings is the hex member of the remote's settings, nil for the kit's; replaced the proxy.upstream_replaced events recorded.
	settings json.RawMessage
	replaced []rows.ReplacedEvent
	// key is the repositories' primary key, testKey when nil; a test promotes another by setting it. signs counts the signatures made
	// with it (Q-HEX-117).
	key   *rsa.PrivateKey
	signs int
}

// primary is the key the twin's repositories sign with.
func (t *twin) primary() *rsa.PrivateKey {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.key != nil {
		return t.key
	}
	return testKey()
}

// signed is how many signatures the twin's keys made.
func (t *twin) signed() int {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.signs
}

// HeldReplaced lists the held releases of up's package whose outer checksum up names otherwise.
func (t *twin) HeldReplaced(_ context.Context, _ formats.Tx, up rows.Upstream) ([]rows.Replaced, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	var out []rows.Replaced
	for _, r := range up.Releases {
		if i := t.find(up.RepoID, up.Name, r.Version); i >= 0 && t.releases[i].ItemID != 0 && t.releases[i].OuterChecksum != r.OuterChecksum {
			out = append(out, rows.Replaced{Version: r.Version, Held: t.releases[i].OuterChecksum, Listed: r.OuterChecksum, ItemID: t.releases[i].ItemID})
		}
	}
	return out, nil
}

func (t *twin) RecordReplaced(_ context.Context, _ formats.Tx, e rows.ReplacedEvent) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.replaced = append(t.replaced, e)
	return nil
}

func (t *twin) RemoteSettings(context.Context, formats.Tx, int64) (json.RawMessage, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.settings != nil {
		return t.settings, nil
	}
	return json.Marshal(kitSettings())
}

func (t *twin) DropKeyLists(_ context.Context, _ formats.Tx, repoID int64) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	delete(t.lists, repoID)
	return nil
}

// release drops the tarball of a held release, as the removal of its item does (the foreign key's SET NULL).
func (t *twin) release(repoID int64, name, version string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if i := t.find(repoID, name, version); i >= 0 {
		t.releases[i].ItemID = 0
	}
}

var _ Store = (*twin)(nil)

func newTwin() *twin {
	return &twin{packages: map[packageKey]rows.UpstreamPackage{}, lists: map[int64]rows.KeyLists{}}
}

func (t *twin) find(repoID int64, name, version string) int {
	return slices.IndexFunc(t.releases, func(r twinRow) bool {
		return r.RepoID == repoID && r.Name == name && r.Version == version
	})
}

func (t *twin) Release(_ context.Context, _ formats.Tx, repoID int64, name, version string) (rows.Held, bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	i := t.find(repoID, name, version)
	if i < 0 {
		return rows.Held{}, false, nil
	}
	r := t.releases[i]
	trashed := false
	if t.host != nil {
		_, trashed = t.host.ItemState(r.ItemID)
	}
	return rows.Held{
		Version: r.Version, InnerChecksum: r.InnerChecksum, OuterChecksum: r.OuterChecksum, Stored: r.ItemID != 0, Trashed: trashed, Retired: r.retired,
		DocsItem: r.docs,
	}, true, nil
}

func (t *twin) PutRelease(_ context.Context, _ formats.Tx, r rows.Release) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if i := t.find(r.RepoID, r.Name, r.Version); i >= 0 {
		return fmt.Errorf("twin: %s %s is held", r.Name, r.Version)
	}
	t.releases = append(t.releases, twinRow{Release: r, at: time.Now().UTC().Truncate(time.Microsecond)})
	t.written = len(t.releases) - 1
	return nil
}

func (t *twin) DropRelease(_ context.Context, _ formats.Tx, repoID int64, name, version string, itemID int64) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if i := t.find(repoID, name, version); i >= 0 && t.releases[i].ItemID == itemID {
		t.releases = slices.Delete(t.releases, i, i+1)
	}
	return nil
}

// sorted are the releases of a repository by name and in Elixir's order.
func (t *twin) sorted(repoID int64) []twinRow {
	var out []twinRow
	for _, r := range t.releases {
		if r.RepoID == repoID {
			out = append(out, r)
		}
	}
	slices.SortFunc(out, func(a, b twinRow) int {
		if a.Name != b.Name {
			return compareText(a.Name, b.Name)
		}
		return bytes.Compare(a.Precedence, b.Precedence)
	})
	return out
}

func (t *twin) Listed(_ context.Context, repoID int64) ([]rows.Listed, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	var out []rows.Listed
	for _, r := range t.sorted(repoID) {
		if r.ItemID != 0 && !r.infected {
			out = append(out, rows.Listed{Name: r.Name, Version: r.Version, Retired: r.retired != nil, ChangedAt: r.at})
		}
	}
	return out, nil
}

// served are the releases of a package, those without a tarball only where all is set.
func (t *twin) served(repoID int64, name string, all bool) []rows.Served {
	t.mu.Lock()
	defer t.mu.Unlock()
	var out []rows.Served
	for _, r := range t.sorted(repoID) {
		if r.Name == name && (all || r.ItemID != 0) && !r.infected {
			out = append(out, rows.Served{
				Version: r.Version, InnerChecksum: r.InnerChecksum, OuterChecksum: r.OuterChecksum, Requirements: r.Requirements,
				Retired: r.retired, Unknown: r.unknown, PublishedAt: r.at, ChangedAt: r.at, Held: r.ItemID != 0,
			})
		}
	}
	return out
}

func (t *twin) PackageReleases(_ context.Context, repoID int64, name string) ([]rows.Served, error) {
	return t.served(repoID, name, false), nil
}

func (t *twin) UpstreamReleases(_ context.Context, repoID int64, name string) ([]rows.Served, error) {
	return t.served(repoID, name, true), nil
}

func (t *twin) Withheld(_ context.Context, repoIDs []int64, names []string) ([]rows.Withheld, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	var out []rows.Withheld
	for _, r := range t.releases {
		if r.infected && r.ItemID != 0 && slices.Contains(repoIDs, r.RepoID) && slices.Contains(names, r.Name) {
			out = append(out, rows.Withheld{RepoID: r.RepoID, Name: r.Name, Version: r.Version})
		}
	}
	return out, nil
}

func (t *twin) UpstreamPackage(_ context.Context, repoID int64, name string) (rows.UpstreamPackage, bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	p, ok := t.packages[packageKey{repoID, name}]
	return p, ok, nil
}

// PutUpstream answers changed for every read: the kit asks whether a change is announced, the statement's own comparison is the
// integration test's.
func (t *twin) PutUpstream(_ context.Context, _ formats.Tx, up rows.Upstream) (bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.packages[packageKey{up.RepoID, up.Name}] = rows.UpstreamPackage{ReadAt: time.Now(), Unknown: up.Unknown}
	t.dropUnheld(up.RepoID, up.Name)
	for _, r := range up.Releases {
		row := twinRow{
			Release: rows.Release{
				RepoID: up.RepoID, Name: up.Name, Version: r.Version, Precedence: r.Precedence, InnerChecksum: r.InnerChecksum,
				OuterChecksum: r.OuterChecksum, Requirements: r.Requirements,
			},
			at: r.PublishedAt, retired: r.Retired, unknown: r.Unknown,
		}
		if i := t.find(up.RepoID, up.Name, r.Version); i >= 0 {
			row.Release, row.docs = t.releases[i].Release, t.releases[i].docs
			t.releases[i] = row
			continue
		}
		t.releases = append(t.releases, row)
	}
	return true, nil
}

func (t *twin) dropUnheld(repoID int64, name string) {
	t.releases = slices.DeleteFunc(t.releases, func(r twinRow) bool { return r.RepoID == repoID && r.Name == name && r.ItemID == 0 })
}

func (t *twin) HoldRelease(_ context.Context, _ formats.Tx, r rows.Release) (bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	i := t.find(r.RepoID, r.Name, r.Version)
	if i < 0 || t.releases[i].OuterChecksum != r.OuterChecksum {
		return false, nil
	}
	t.written = i
	t.releases[i].ItemID, t.releases[i].Meta, t.releases[i].Readme = r.ItemID, r.Meta, r.Readme
	return true, nil
}

func (t *twin) DropUpstream(_ context.Context, _ formats.Tx, repoID int64, names []string) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, n := range names {
		delete(t.packages, packageKey{repoID, n})
		t.dropUnheld(repoID, n)
	}
	return nil
}

func (t *twin) KeyLists(_ context.Context, repoID int64) (rows.KeyLists, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.lists[repoID], nil
}

func (t *twin) PutKeyList(_ context.Context, _ formats.Tx, repoID int64, list string, body []byte) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	l := t.lists[repoID]
	if list == rows.ListIntermediate {
		l.Intermediate = body
	} else {
		l.Signing = body
	}
	t.lists[repoID] = l
	return nil
}

func (t *twin) PackageDetails(_ context.Context, repoID int64, name string) ([]rows.Detail, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	var out []rows.Detail
	for _, r := range t.sorted(repoID) {
		if r.Name == name && r.ItemID != 0 && !r.infected {
			out = append(out, r.detail())
		}
	}
	return out, nil
}

func (t *twin) SetDocs(_ context.Context, _ formats.Tx, repoID int64, name, version string, itemID int64) (bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	i := t.find(repoID, name, version)
	if i >= 0 {
		t.releases[i].docs = itemID
	}
	return i >= 0, nil
}

func (t *twin) SetRetirement(_ context.Context, _ formats.Tx, c rows.RetireChange) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if i := t.find(c.RepoID, c.Name, c.Version); i >= 0 {
		t.releases[i].retired = c.Retired
		t.retired = append(t.retired, c)
	}
	return nil
}

// ViewVersions reads the versions' rows by the ids PutDependencies was told of, which name the release written last before it.
func (t *twin) ViewVersions(_ context.Context, ids []int64, readme bool) ([]rows.ViewVersion, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	var out []rows.ViewVersion
	for _, r := range t.releases {
		if slices.Contains(ids, r.versionID) {
			v := rows.ViewVersion{ID: r.versionID, Name: r.Name, InnerChecksum: r.InnerChecksum, Readme: r.Readme, Detail: r.detail()}
			if !readme {
				v.Readme.Text = nil
			}
			out = append(out, v)
		}
	}
	return out, nil
}

func (t *twin) ViewFind(_ context.Context, _ []string, text string, limit int) ([]int64, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	var out []int64
	for _, r := range t.releases {
		if strings.Contains(strings.ToLower(r.Meta.Description), strings.ToLower(text)) && len(out) < limit {
			out = append(out, r.versionID)
		}
	}
	return out, nil
}

func (t *twin) PutDependencies(_ context.Context, _ formats.Tx, versionID int64) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.releases[t.written].versionID = versionID
	return nil
}

func (t *twin) CopyRelease(ctx context.Context, tx formats.Tx, from, to int64, name, version string, itemID int64) (bool, error) {
	t.mu.Lock()
	i := t.find(from, name, version)
	if i < 0 {
		t.mu.Unlock()
		return false, nil
	}
	r := t.releases[i]
	t.mu.Unlock()
	r.RepoID, r.ItemID = to, itemID
	if err := t.PutRelease(ctx, tx, r.Release); err != nil {
		return false, err
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.releases[t.find(to, name, version)].retired = r.retired
	return true, nil
}

func (t *twin) CallerEmail(context.Context, string) (string, error) { return "alice@example.com", nil }

func (t *twin) StoredVersions(_ context.Context, repoID int64, name string, limit int) ([]string, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	var out []string
	for i := len(t.releases) - 1; i >= 0 && len(out) < limit; i-- {
		if r := t.releases[i]; r.RepoID == repoID && r.Name == name {
			out = append(out, r.Version)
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

func (t *twin) PublicKey(context.Context, int64) ([]byte, error) {
	der, err := x509.MarshalPKIXPublicKey(&t.primary().PublicKey)
	if err != nil {
		return nil, err
	}
	return pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der}), nil
}

// SignRegistry signs with the twin's primary key and counts the signature, as the port does: a pem of another key signs nothing.
func (t *twin) SignRegistry(_ context.Context, _ int64, pem, payload []byte) ([]byte, error) {
	sig, err := signAs(t.primary(), pem, payload)
	if err == nil {
		t.mu.Lock()
		t.signs++
		t.mu.Unlock()
	}
	return sig, err
}

// signAs is the port's SignRegistry over the opened primary key: rows.ErrSigningKeyChanged when pem names another key.
func signAs(key *rsa.PrivateKey, pem, payload []byte) ([]byte, error) {
	want, err := registry.ParseRSAPublicKey(pem)
	if err != nil {
		return nil, err
	}
	if !want.Equal(key.Public()) {
		return nil, rows.ErrSigningKeyChanged
	}
	return registry.SignRSA(payload, key)
}

// proceedResolver lets every first version through the shadowing check.
type proceedResolver struct{ formattest.Resolver }

func (proceedResolver) ShadowCheck(context.Context, *formats.Request, string) (formats.ShadowOutcome, error) {
	return formats.ShadowOutcome{Proceed: true}, nil
}

// hostOptions is a fresh host over the twin and a resolver that lets every publish through, for alice; a remote is set up with the key of
// the kit's upstream.
func hostOptions() formattest.HostOptions {
	return formattest.HostOptions{
		Data: newTwin(), Resolver: proceedResolver{}, Subject: authz.Subject{Kind: principal.KindUser, ID: "p-alice", Name: "alice"},
		Document: map[string]any{string(ID): kitSettings()},
	}
}

// post sends the publish of a tarball under the path's name.
func post(h *formattest.Host, name string, body []byte) (*formattest.Response, error) {
	bind(h)
	return h.Serve(context.Background(), http.MethodPost, "api/packages/"+name+"/releases", bytes.NewReader(body), false,
		func(r *http.Request) {
			r.ContentLength = int64(len(body))
			r.Header.Set("Content-Type", "application/octet-stream")
		})
}

// bind gives the twin of a host's data port the host it reads the items' state from.
func bind(h *formattest.Host) {
	if t, ok := h.FormatData(ID).(*twin); ok {
		t.mu.Lock()
		defer t.mu.Unlock()
		t.host = h
	}
}

// call sends a request below api/ with a body, nil for none.
func call(h *formattest.Host, method, p string, body []byte) (*formattest.Response, error) {
	bind(h)
	return h.Serve(context.Background(), method, p, bytes.NewReader(body), false,
		func(r *http.Request) { r.ContentLength = int64(len(body)) })
}

// done is a seed step or a change: a request below api/ that must answer the status.
func done(status int, method, p string, body []byte) func(h *formattest.Host) error {
	return func(h *formattest.Host) error {
		r, err := call(h, method, p, body)
		if err == nil && r.Code != status {
			err = fmt.Errorf("%s %s: %d %s", method, p, r.Code, r.Body.String())
		}
		return err
	}
}

// retireBody is the term `mix hex.retire` sends.
func retireBody(reason, message string) []byte {
	b, err := etf.Encode(etf.Map{{Key: "reason", Value: reason}, {Key: "message", Value: message}})
	if err != nil {
		panic(err)
	}
	return b
}

// seedDocs is a seed step: the publish of a release's documentation of one page holding the text.
func seedDocs(name, version, text string) func(h *formattest.Host) error {
	return done(http.StatusCreated, http.MethodPost, "api/packages/"+name+"/releases/"+version+"/docs",
		hextest.Docs([2]string{"index.html", text}))
}

// get sends GET of a path of the layout.
func get(h *formattest.Host, p string) (*formattest.Response, error) {
	return h.Serve(context.Background(), http.MethodGet, p, nil, false)
}

// published is a seed step: the publish of a release that must store it.
func published(s hextest.Spec) func(h *formattest.Host) error {
	return func(h *formattest.Host) error {
		r, err := post(h, s.Name, hextest.Build(s))
		if err == nil && r.Code != http.StatusCreated {
			err = fmt.Errorf("publish %s %s: %d %s", s.Name, s.Version, r.Code, r.Body.String())
		}
		return err
	}
}

// seedRelease is a seed step: the publish of a release of one module.
func seedRelease(name, version string) func(h *formattest.Host) error {
	return published(hextest.Spec{Name: name, Version: version})
}
