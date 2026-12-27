package vsx

import (
	"bytes"
	"context"
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/formats/vsx/platform"
	"github.com/guided-traffic/quader/internal/formats/vsx/rows"
)

// twin is the in-memory twin of the data port (R-VSX-013): the extensions by their folded ID, the versions a page lists, the files a fill
// stored and the documents the engine stored, by repository. internal/formatdata/vsx is the port over PostgreSQL; the integration area
// test/integration/vsxremote holds the two to the same answers.
type twin struct {
	mu         sync.Mutex
	extensions map[string]rows.Extension
	versions   map[string]rows.Version
	files      map[string]rows.File
	documents  map[string][]byte
	// mapped are the stored paths the URL map holds a row of (R-REPO-043): the kit's host keeps no URL map, so a test notes them.
	mapped map[string]bool
	// keys are the keys the remote's fills handed KeyStored, by repository and key ID.
	keys []string
	// stored are the versions the fills stored, by repository and folded ID, in the order of their first .vsix.
	stored map[string][]string
	// viewFiles and assets are what the screens read of the versions' .vsix files, as a test seeds them: the kit's host links no item
	// to a version the twin could follow.
	viewFiles []rows.ViewFile
	assets    map[string]map[string]rows.Asset
	// trashed are the files that lie in the trash and sums the digests the audit event of a publish named, by the key of files.
	trashed map[string]bool
	sums    map[string][32]byte
	// published are the publishes and copies recorded in the audit log, malicious the extensions a scan found malicious.
	published []rows.Published
	malicious []string
	// directories are the zip directories kept of stored .vsix files, by digest.
	directories map[string]*untrusted.ZipDirectory
}

var _ Store = (*twin)(nil)

func newTwin() *twin {
	return &twin{
		extensions: map[string]rows.Extension{}, versions: map[string]rows.Version{}, files: map[string]rows.File{},
		documents: map[string][]byte{}, mapped: map[string]bool{}, stored: map[string][]string{}, assets: map[string]map[string]rows.Asset{},
		trashed: map[string]bool{}, sums: map[string][32]byte{}, directories: map[string]*untrusted.ZipDirectory{},
	}
}

func (t *twin) Directory(sha256 []byte) (*untrusted.ZipDirectory, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	d, ok := t.directories[string(sha256)]
	return d, ok
}

func (t *twin) KeepDirectory(sha256 []byte, d *untrusted.ZipDirectory) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.directories[string(sha256)] = d
}

func repoKey(repoID int64, parts ...string) string {
	k := strconv.FormatInt(repoID, 10)
	for _, p := range parts {
		k += " " + p
	}
	return k
}

func (t *twin) MirrorExtension(_ context.Context, _ formats.Tx, repoID int64, e rows.Extension) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.extensions[repoKey(repoID, e.Folded)] = e
	return nil
}

func (t *twin) MirrorPage(_ context.Context, _ formats.Tx, repoID int64, e rows.Extension, page string, versions []rows.Version) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if _, ok := t.extensions[repoKey(repoID, e.Folded)]; !ok {
		t.extensions[repoKey(repoID, e.Folded)] = e
	}
	listed := map[string]bool{}
	for _, v := range versions {
		k := repoKey(repoID, e.Folded, v.Version, v.Platform)
		listed[k] = true
		v.SeenAt = time.Now().UTC() // the column's default; a later write keeps it, as the store's upsert does
		if was, ok := t.versions[k]; ok && !was.SeenAt.IsZero() {
			v.SeenAt = was.SeenAt
		}
		t.versions[k] = v
	}
	for k, v := range t.versions {
		if v.Page != page || listed[k] {
			continue
		}
		if _, held := t.files[k]; held {
			v.Page = ""
			t.versions[k] = v
			continue
		}
		delete(t.versions, k)
	}
	return nil
}

func (t *twin) DropPages(_ context.Context, _ formats.Tx, repoID int64, pages []string) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	prefix := repoKey(repoID) + " "
	for k, v := range t.versions {
		if len(k) < len(prefix) || k[:len(prefix)] != prefix || !slices.Contains(pages, v.Page) {
			continue
		}
		if _, held := t.files[k]; held {
			v.Page = ""
			t.versions[k] = v
			continue
		}
		delete(t.versions, k)
	}
	return nil
}

func (t *twin) ListedVersion(_ context.Context, _ formats.Tx, repoID int64, folded, version, platform string) (rows.Version, bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	v, ok := t.versions[repoKey(repoID, folded, version, platform)]
	return v, ok, nil
}

func (t *twin) PutFile(_ context.Context, _ formats.Tx, repoID int64, folded string, f rows.File) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.files[repoKey(repoID, folded, f.Version, f.Platform)] = f
	k := repoKey(repoID, folded)
	t.stored[k] = append(slices.DeleteFunc(t.stored[k], func(v string) bool { return v == f.Version }), f.Version)
	return nil
}

func (t *twin) ViewFiles(_ context.Context, versionIDs []int64) ([]rows.ViewFile, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	var out []rows.ViewFile
	for _, f := range t.viewFiles {
		if slices.Contains(versionIDs, f.VersionID) {
			out = append(out, f)
		}
	}
	return out, nil
}

func (t *twin) ViewAssets(_ context.Context, f rows.ViewFile, _ untrusted.Limits, want map[string]int64) (map[string]rows.Asset, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	out := map[string]rows.Asset{}
	for kind, max := range want {
		a, ok := t.assets[f.Path][kind]
		if !ok {
			continue
		}
		if int64(len(a.Data)) > max {
			a.Data, a.Cut = a.Data[:max], true
		}
		out[kind] = a
	}
	return out, nil
}

// ViewFind finds nothing: the description search is a statement over the rows, which the integration area vsxremote runs (view_test.go).
func (*twin) ViewFind(context.Context, []string, string, int) ([]int64, error) { return nil, nil }

func (t *twin) StoredVersions(_ context.Context, repoID int64, folded string, limit int) ([]string, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	vs := slices.DeleteFunc(slices.Clone(t.stored[repoKey(repoID, folded)]), func(v string) bool {
		live, _ := t.counts(repoID, folded, v)
		return live == 0
	})
	slices.Reverse(vs)
	return vs[:min(len(vs), max(limit, 0))], nil
}

func (t *twin) StoredDocument(_ context.Context, _ formats.Tx, repoID int64, path string, limit int64) ([]byte, bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	doc, ok := t.documents[repoKey(repoID, path)]
	if !ok || int64(len(doc)) > limit {
		return nil, false, nil
	}
	return slices.Clone(doc), true, nil
}

func (t *twin) Extensions(_ context.Context, _ formats.Tx, repoID int64, folded []string) ([]rows.Listed, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	var out []rows.Listed
	for _, f := range folded {
		e, ok := t.extensions[repoKey(repoID, f)]
		if !ok {
			continue
		}
		l := rows.Listed{Extension: e}
		prefix := repoKey(repoID, f) + " "
		for k, v := range t.versions {
			if !strings.HasPrefix(k, prefix) {
				continue
			}
			f, held := t.files[k]
			if held = held && !t.trashed[k]; held {
				v.Assets = f.Assets
			}
			if held || v.Page != "" {
				l.Versions = append(l.Versions, v)
			}
		}
		out = append(out, l)
	}
	return out, nil
}

func (t *twin) Folded(_ context.Context, _ formats.Tx, repoID int64) ([]string, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	var out []string
	prefix := repoKey(repoID) + " "
	for k, e := range t.extensions {
		if strings.HasPrefix(k, prefix) {
			out = append(out, e.Folded)
		}
	}
	slices.Sort(out)
	return out, nil
}

func (t *twin) KeyStored(_ context.Context, _ formats.Tx, repoID int64, keyID string) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.keys = append(t.keys, repoKey(repoID, keyID))
	return nil
}

func (t *twin) Mapped(_ context.Context, _ formats.Tx, repoID int64, paths []string) ([]string, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	var out []string
	for _, p := range paths {
		if t.mapped[repoKey(repoID, p)] {
			out = append(out, p)
		}
	}
	return out, nil
}

// counts are the live and the trashed .vsix files of a version; the caller holds the lock.
func (t *twin) counts(repoID int64, folded, version string) (live, trashed int64) {
	prefix := repoKey(repoID, folded, version) + " "
	for k := range t.files {
		switch {
		case !strings.HasPrefix(k, prefix):
		case t.trashed[k]:
			trashed++
		default:
			live++
		}
	}
	return live, trashed
}

// liveFiles are the live files of an extension by key; the caller holds the lock.
func (t *twin) liveFiles(repoID int64, folded string) map[string]rows.File {
	out := map[string]rows.File{}
	for k, f := range t.files {
		if strings.HasPrefix(k, repoKey(repoID, folded)+" ") && !t.trashed[k] {
			out[k] = f
		}
	}
	return out
}

// settle writes a local extension's row as its newest live version says it; the caller holds the lock.
func (t *twin) settle(repoID int64, folded string) {
	var newest rows.File
	var key []byte
	for k, f := range t.liveFiles(repoID, folded) {
		if sk := t.versions[k].SortKey; newest.Version == "" || bytes.Compare(sk, key) > 0 || bytes.Equal(sk, key) && f.Platform == "universal" {
			newest, key = f, sk
		}
	}
	if newest.Version != "" {
		t.extensions[repoKey(repoID, folded)] = newest.Contents.Extension(folded)
	}
}

func (t *twin) HeldFile(_ context.Context, _ formats.Tx, repoID int64, folded, version, platform string) (rows.Held, bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	k := repoKey(repoID, folded, version, platform)
	_, ok := t.files[k]
	return rows.Held{SHA256: t.sums[k], Trashed: t.trashed[k]}, ok, nil
}

func (t *twin) PutPublished(ctx context.Context, tx formats.Tx, repoID int64, folded string, v rows.Version, f rows.File) error {
	if err := t.PutFile(ctx, tx, repoID, folded, f); err != nil {
		return err
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.versions[repoKey(repoID, folded, v.Version, v.Platform)] = v
	t.settle(repoID, folded)
	return nil
}

func (t *twin) FileByItem(_ context.Context, _ formats.Tx, repoID, itemID int64) (rows.Source, bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for k, f := range t.files {
		if f.ItemID == itemID && strings.HasPrefix(k, repoKey(repoID)+" ") && !t.trashed[k] {
			return rows.Source{Folded: strings.Split(k, " ")[1], File: f, SHA256: t.sums[k]}, true, nil
		}
	}
	return rows.Source{}, false, nil
}

func (t *twin) LiveFiles(_ context.Context, _ formats.Tx, repoID int64, folded string) ([]rows.LiveFile, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	var out []rows.LiveFile
	ns, name, _ := strings.Cut(folded, ".")
	for _, f := range t.liveFiles(repoID, folded) {
		l := location{ext: extension{ns: ns, name: name}, version: f.Version, platform: platform.Platform(f.Platform)}
		out = append(out, rows.LiveFile{Version: f.Version, Platform: f.Platform, Path: l.stored()})
	}
	slices.SortFunc(out, func(a, b rows.LiveFile) int { return strings.Compare(a.Path, b.Path) })
	return out, nil
}

func (t *twin) VersionCounts(_ context.Context, _ formats.Tx, repoID int64, folded, version string) (live, trashed int64, err error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	live, trashed = t.counts(repoID, folded, version)
	return live, trashed, nil
}

func (t *twin) RemoveFiles(_ context.Context, _ formats.Tx, repoID int64, local bool, folded string, items []int64, trashed bool) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	prefix := repoKey(repoID, folded) + " "
	for k, f := range t.files {
		switch {
		case !strings.HasPrefix(k, prefix) || !slices.Contains(items, f.ItemID):
		case trashed:
			t.trashed[k] = true
		default:
			delete(t.files, k)
			delete(t.trashed, k)
			delete(t.sums, k)
			if t.versions[k].Page == "" {
				delete(t.versions, k)
			}
		}
	}
	if local {
		t.settle(repoID, folded)
	}
	return nil
}

func (t *twin) RestoreFiles(_ context.Context, _ formats.Tx, repoID int64, local bool, folded string, items []int64) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	for k, f := range t.files {
		if slices.Contains(items, f.ItemID) {
			delete(t.trashed, k)
		}
	}
	if local {
		t.settle(repoID, folded)
	}
	return nil
}

func (t *twin) Search(_ context.Context, repoID int64, s rows.Search) ([]rows.Hit, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	holds := func(text, part string) bool { return strings.Contains(strings.ToLower(text), strings.ToLower(part)) }
	var out []rows.Hit
	for k, e := range t.extensions {
		if !strings.HasPrefix(k, repoKey(repoID)+" ") {
			continue
		}
		var facts struct {
			Description      string
			Categories, Tags []string
		}
		if err := json.Unmarshal(e.Facts, &facts); err != nil {
			return nil, err
		}
		in := func(list []string, word string) bool {
			return word == "" || slices.ContainsFunc(list, func(v string) bool { return strings.EqualFold(v, word) })
		}
		text := holds(e.Folded, s.Text) || holds(e.DisplayName, s.Text) || holds(facts.Description, s.Text) ||
			slices.ContainsFunc(facts.Tags, func(v string) bool { return holds(v, s.Text) })
		if !text || !in(facts.Categories, s.Category) || !in(facts.Tags, s.Tag) {
			continue
		}
		h := rows.Hit{Folded: e.Folded, DisplayName: e.DisplayName}
		found := false
		for fk, f := range t.liveFiles(repoID, e.Folded) {
			if s.Platform != "" && f.Platform != s.Platform {
				continue
			}
			found = true
			if at := t.versions[fk].PublishedAt; at.After(h.PublishedAt) {
				h.PublishedAt = at
			}
		}
		if found {
			out = append(out, h)
		}
	}
	return out, nil
}

func (t *twin) Malicious(context.Context, int64) ([]string, error) { return t.malicious, nil }

func (t *twin) RecordPublished(_ context.Context, _ formats.Tx, p rows.Published) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.published = append(t.published, p)
	if l, ok := parseStored(p.Path); ok {
		for k := range t.files {
			_, rest, _ := strings.Cut(k, " ")
			if rest == strings.Join([]string{l.ext.id(), l.version, string(l.platform)}, " ") {
				if _, ok := t.sums[k]; !ok {
					t.sums[k] = p.SHA256
				}
			}
		}
	}
	return nil
}

// mapPath notes a URL map row of a stored path.
func (t *twin) mapPath(repoID int64, path string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.mapped[repoKey(repoID, path)] = true
}

// storeDocument stores a document as the engine stores what it fetched.
func (t *twin) storeDocument(repoID int64, path string, doc []byte) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.documents[repoKey(repoID, path)] = slices.Clone(doc)
}

// file is the row of a stored .vsix.
func (t *twin) file(repoID int64, folded, version, platform string) (rows.File, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	f, ok := t.files[repoKey(repoID, folded, version, platform)]
	return f, ok
}

// proceedResolver answers the shadowing check of a first publish as an engine that found no remote serving the name.
type proceedResolver struct{ formattest.Resolver }

func (proceedResolver) ShadowCheck(context.Context, *formats.Request, string) (formats.ShadowOutcome, error) {
	return formats.ShadowOutcome{Proceed: true}, nil
}

// localOptions are the kit's host of a local repository of the format, with a fresh twin.
func localOptions() formattest.HostOptions {
	return formattest.HostOptions{Data: newTwin(), Class: formats.Local, Resolver: proceedResolver{}}
}

// kitOptions are the kit's host of any class: a local's, with the members and the upstreams of the virtual repository's cases.
func kitOptions() formattest.HostOptions {
	o := localOptions()
	o.Remote = kitMembers()
	for _, m := range []formats.RepoRef{vLocal, vRemote, vMirror} {
		o.Members = append(o.Members, vsxRepo(m))
	}
	return o
}

// remoteOptions are the kit's host of a remote over the kit's upstream, with a fresh twin.
func remoteOptions() formattest.HostOptions {
	return formattest.HostOptions{
		Data: newTwin(), Class: formats.Remote, RemoteURL: kitUpstream, Remote: kitRemote(kitKept, kitRefused),
	}
}

// testHost is a remote over up with a fresh twin.
func testHost(up *formattest.MemRemote) *formattest.Host { return testHostOver(up, newTwin()) }

// testHostOver is a remote over up whose data port is tw, so that a second host reads what the first one's fills wrote.
func testHostOver(up *formattest.MemRemote, tw *twin) *formattest.Host {
	o := remoteOptions()
	o.Remote, o.Data = up, tw
	return formattest.NewHost(New(), o)
}

// codeOf is the code of an error of errs, "" for none.
func codeOf(err error) string {
	if e, ok := errs.As(err); ok {
		return e.Code
	}
	return ""
}
