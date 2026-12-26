package maven

import (
	"archive/zip"
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/maven/rows"
	"github.com/guided-traffic/quader/internal/openpgp"
)

// twin is the in-memory twin of the data port: the rows of maven_files by repository and path in the order of their deploys, the
// builds with their uploader and mark (the newest read as maven_builds' primary key orders them), the published events, and the facts
// of each version by its id as PutVersionFacts wrote them (view_test.go). A file is stored a second after the one before it, from t0,
// unless stamps names its time. host is the Host whose version rows GroupPluginFacts reads, as the PostgreSQL port reads
// package_versions (bound by newHostOf); reads counts the calls that read the port.
type twin struct {
	mu        sync.Mutex
	files     map[fileKey]rows.File
	order     []fileKey
	builds    []rows.Build
	published []rows.Published
	stamps    map[string]time.Time
	facts     map[int64][]byte
	host      *formattest.Host
	reads     int
}

var _ Store = (*twin)(nil)

// fileKey is a row's key: the repository and the path, as maven_files keys it. Kit check 31 copies between two repositories of one twin.
type fileKey struct {
	repo int64
	path string
}

// at is the key of a path in the repository of the kit's Host (id 1).
func at(path string) fileKey { return fileKey{1, path} }

// t0 is when the twin's first file is stored.
var t0 = time.Date(2026, 12, 13, 10, 15, 0, 0, time.UTC)

func newTwin() *twin {
	return &twin{files: map[fileKey]rows.File{}, stamps: map[string]time.Time{}, facts: map[int64][]byte{}}
}

func (t *twin) File(_ context.Context, _ formats.Tx, repoID int64, path string) (rows.File, bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.reads++
	f, ok := t.files[fileKey{repoID, path}]
	return f, ok, nil
}

func (t *twin) PutFile(_ context.Context, _ formats.Tx, f rows.File) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	f.StoredAt = t0.Add(time.Duration(len(t.order)) * time.Second)
	if at, ok := t.stamps[f.Path]; ok {
		f.StoredAt = at
	}
	k := fileKey{f.RepoID, f.Path}
	if held, ok := t.files[k]; ok && !held.Removed && held.SHA256 == f.SHA256 { // a second read of the same bytes, as the statement has it
		f.StoredAt, t.files[k] = held.StoredAt, f
		return nil
	}
	t.files[k] = f
	t.order = append(t.order, k)
	return nil
}

func (t *twin) PutBuild(_ context.Context, _ formats.Tx, b rows.Build) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, x := range t.builds {
		if x.RepoID == b.RepoID && x.GroupID == b.GroupID && x.ArtifactID == b.ArtifactID && x.Version == b.Version && x.Number == b.Number && x.Time.Equal(b.Time) {
			return nil
		}
	}
	t.builds = append(t.builds, b)
	return nil
}

func (t *twin) NewestBuild(_ context.Context, _ formats.Tx, repoID int64, groupID, artifactID, version string) (rows.Build, bool, error) {
	return t.newestBuild(repoID, groupID, artifactID, version, func(rows.Build) bool { return true })
}

func (t *twin) NewestStampedBuild(_ context.Context, _ formats.Tx, repoID int64, groupID, artifactID, version, uploader string) (rows.Build, bool, error) {
	return t.newestBuild(repoID, groupID, artifactID, version, func(b rows.Build) bool { return b.Stamped && b.Uploader == uploader })
}

// newestBuild is the build of the version with the highest number, then the latest stamp, among those keep takes, as the port orders them.
func (t *twin) newestBuild(repoID int64, groupID, artifactID, version string, keep func(rows.Build) bool) (rows.Build, bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.reads++
	var out rows.Build
	found := false
	for _, b := range t.builds {
		if b.RepoID != repoID || b.GroupID != groupID || b.ArtifactID != artifactID || b.Version != version || !keep(b) {
			continue
		}
		if !found || b.Number > out.Number || b.Number == out.Number && b.Time.After(out.Time) {
			out, found = b, true
		}
	}
	return out, found, nil
}

func (t *twin) StoredVersions(_ context.Context, repoID int64, groupID, artifactID string, limit int) ([]string, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.reads++
	var out []string
	for i := len(t.order) - 1; i >= 0 && len(out) < limit; i-- {
		f := t.files[t.order[i]]
		if t.order[i].repo == repoID && f.GroupID == groupID && f.ArtifactID == artifactID && !f.Removed && !slices.Contains(out, f.Version) {
			out = append(out, f.Version)
		}
	}
	return out, nil
}

func (t *twin) LiveFiles(_ context.Context, _ formats.Tx, repoID int64, groupID, artifactID, version string) ([]rows.File, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.reads++
	var out []rows.File
	for k, f := range t.files {
		if k.repo == repoID && f.GroupID == groupID && f.ArtifactID == artifactID && (version == "" || f.Version == version) && !f.Removed {
			out = append(out, f)
		}
	}
	slices.SortFunc(out, func(a, b rows.File) int { return strings.Compare(a.Path, b.Path) })
	return out, nil
}

func (t *twin) GroupJARs(_ context.Context, repoID int64, groupID string) ([]rows.File, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.reads++
	var out []rows.File
	for k, f := range t.files {
		if k.repo == repoID && f.GroupID == groupID && f.Classifier == "" && f.Extension == "jar" && !f.Removed {
			out = append(out, f)
		}
	}
	slices.SortFunc(out, func(a, b rows.File) int { return strings.Compare(a.Path, b.Path) })
	return out, nil
}

func (t *twin) GroupPluginFacts(_ context.Context, _ int64, groupID string, versions map[string]string) (map[string][]byte, error) {
	t.mu.Lock()
	t.reads++
	h := t.host
	t.mu.Unlock()
	if h == nil {
		return nil, errors.New("maven twin: GroupPluginFacts reads the version rows of a Host, and none is bound (newHostOf)")
	}
	out := map[string][]byte{}
	for _, v := range h.StoredVersions() {
		g, a, _ := strings.Cut(v.Package, ":")
		if want, ok := versions[a]; ok && g == groupID && v.Version == want {
			out[a] = v.Attributes
		}
	}
	return out, nil
}

func (t *twin) Archetypes(_ context.Context, repoID int64, after rows.ArchetypeKey, limit int) ([]rows.Archetype, error) {
	t.mu.Lock()
	t.reads++
	h := t.host
	var out []rows.Archetype
	for k, f := range t.files {
		if k.repo == repoID && f.Archetype && !f.Removed {
			out = append(out, rows.Archetype{
				ArchetypeKey: rows.ArchetypeKey{GroupID: f.GroupID, ArtifactID: f.ArtifactID, Version: f.Version, Path: f.Path},
				BuildNumber:  f.BuildNumber, BuildTime: f.BuildTime,
			})
		}
	}
	t.mu.Unlock()
	order := func(a, b rows.ArchetypeKey) int {
		return cmp.Or(strings.Compare(a.GroupID, b.GroupID), strings.Compare(a.ArtifactID, b.ArtifactID),
			strings.Compare(a.Version, b.Version), strings.Compare(a.Path, b.Path))
	}
	out = slices.DeleteFunc(out, func(a rows.Archetype) bool { return order(a.ArchetypeKey, after) <= 0 })
	slices.SortFunc(out, func(a, b rows.Archetype) int { return order(a.ArchetypeKey, b.ArchetypeKey) })
	out = out[:min(limit, len(out))]
	if h == nil {
		return out, nil
	}
	for _, v := range h.StoredVersions() {
		for i, a := range out {
			var fx rows.Facts
			if a.GroupID+":"+a.ArtifactID == v.Package && a.Version == v.Version && json.Unmarshal(v.Attributes, &fx) == nil {
				out[i].Description = fx.Description
			}
		}
	}
	return out, nil
}

func (t *twin) MarkRemoved(_ context.Context, _ formats.Tx, repoID int64, path string) (rows.File, bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	f, ok := t.files[fileKey{repoID, path}]
	if !ok || f.Removed {
		return rows.File{}, false, nil
	}
	f.Removed = true
	t.files[fileKey{repoID, path}] = f
	return f, true, nil
}

func (t *twin) MarkRestored(_ context.Context, _ formats.Tx, repoID int64, path string) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if f, ok := t.files[fileKey{repoID, path}]; ok {
		f.Removed = false
		t.files[fileKey{repoID, path}] = f
	}
	return nil
}

func (t *twin) DeleteEmptyBuild(_ context.Context, _ formats.Tx, b rows.Build) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	for k, f := range t.files {
		if k.repo == b.RepoID && f.GroupID == b.GroupID && f.ArtifactID == b.ArtifactID && f.Version == b.Version && f.BuildNumber == b.Number &&
			f.BuildTime.Equal(b.Time) && (!f.Removed || t.host != nil && t.host.Trashed(k.path)) {
			return nil
		}
	}
	t.builds = slices.DeleteFunc(t.builds, func(x rows.Build) bool {
		return x.RepoID == b.RepoID && x.GroupID == b.GroupID && x.ArtifactID == b.ArtifactID && x.Version == b.Version && x.Number == b.Number && x.Time.Equal(b.Time)
	})
	return nil
}

func (t *twin) RecordPublished(_ context.Context, _ formats.Tx, p rows.Published) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.published = append(t.published, p)
	return nil
}

// proceedResolver lets every first version through the shadowing check.
type proceedResolver struct{ formattest.Resolver }

func (proceedResolver) ShadowCheck(context.Context, *formats.Request, string) (formats.ShadowOutcome, error) {
	return formats.ShadowOutcome{Proceed: true}, nil
}

// hostOptions is a fresh host over the twin and a resolver that lets every deploy through.
func hostOptions() formattest.HostOptions {
	return formattest.HostOptions{Data: newTwin(), Resolver: proceedResolver{}}
}

// newHostOf is the Host of the options with its twin bound to it.
func newHostOf(o formattest.HostOptions) *formattest.Host {
	h := formattest.NewHost(New(), o)
	twinOf(h).bind(h)
	return h
}

// portReads is how often the port was read.
func (t *twin) portReads() int {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.reads
}

// bind makes the twin read the version rows of h.
func (t *twin) bind(h *formattest.Host) {
	t.mu.Lock()
	t.host = h
	t.mu.Unlock()
}

func twinOf(h *formattest.Host) *twin { return h.FormatData(ID).(*twin) }

// pomOf is the POM of a version, a few hundred bytes: its coordinates, a name and one dependency.
func pomOf(group, artifact, version string) []byte {
	return []byte(`<?xml version="1.0" encoding="UTF-8"?>
<project xmlns="http://maven.apache.org/POM/4.0.0">
  <modelVersion>4.0.0</modelVersion>
  <groupId>` + group + `</groupId>
  <artifactId>` + artifact + `</artifactId>
  <version>` + version + `</version>
  <name>` + artifact + `</name>
  <dependencies>
    <dependency><groupId>org.slf4j</groupId><artifactId>slf4j-api</artifactId><version>2.0.17</version></dependency>
  </dependencies>
</project>
`)
}

// jarOf stands for a JAR: the deploy reads no JAR, so any bytes are one.
func jarOf(seed string) []byte { return []byte("PK\x03\x04 the classes of " + seed) }

// put sends PUT of body to a path of the layout.
func put(h *formattest.Host, p string, body []byte) (*formattest.Response, error) {
	return h.Serve(context.Background(), http.MethodPut, p, bytes.NewReader(body), false, func(r *http.Request) {
		r.ContentLength = int64(len(body))
	})
}

// get sends GET of a path of the layout.
func get(h *formattest.Host, p string) (*formattest.Response, error) {
	return h.Serve(context.Background(), http.MethodGet, p, nil, false)
}

// deployed is a seed step: the PUT of a file that must store it.
func deployed(p string, body []byte) func(h *formattest.Host) error {
	return func(h *formattest.Host) error {
		r, err := put(h, p, body)
		if err == nil && r.Code != http.StatusCreated {
			err = fmt.Errorf("deploy %s: %d %s", p, r.Code, r.Body.String())
		}
		return err
	}
}

// folderOf is the version folder of coordinates `g:a:v`.
func folderOf(group, artifact, version string) string {
	return strings.ReplaceAll(group, ".", "/") + "/" + artifact + "/" + version
}

// release is a seed step: a release's POM and JAR, as `mvn deploy` sends them.
func release(group, artifact, version string) func(h *formattest.Host) error {
	return func(h *formattest.Host) error {
		dir := folderOf(group, artifact, version) + "/" + artifact + "-" + version
		if err := deployed(dir+".jar", jarOf(group+":"+artifact+":"+version))(h); err != nil {
			return err
		}
		return deployed(dir+".pom", pomOf(group, artifact, version))(h)
	}
}

// pluginJARBytes is a plugin's JAR of a few hundred bytes: its descriptor with the goal prefix and a name.
func pluginJARBytes(prefix string) []byte { return descriptorJAR("The "+prefix+" plugin", prefix) }

// descriptorJAR is a JAR that holds only a plugin descriptor naming prefix, and name when it is not empty.
func descriptorJAR(name, prefix string) []byte {
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	w, err := z.Create("META-INF/maven/plugin.xml")
	if name != "" {
		name = "<name>" + name + "</name>"
	}
	if err == nil {
		_, err = w.Write([]byte("<plugin>" + name + "<goalPrefix>" + prefix + "</goalPrefix></plugin>"))
	}
	if err == nil {
		err = z.Close()
	}
	if err != nil {
		panic(err)
	}
	return b.Bytes()
}

// plugin is a seed step: a plugin's release, its POM of packaging maven-plugin and its JAR whose descriptor names prefix. It binds the
// twin to the Host, which the kit builds itself.
func plugin(group, artifact, version, prefix string) func(h *formattest.Host) error {
	return func(h *formattest.Host) error {
		twinOf(h).bind(h)
		dir := folderOf(group, artifact, version) + "/" + artifact + "-" + version
		pom := bytes.Replace(pomOf(group, artifact, version), []byte("<name>"), []byte("<packaging>maven-plugin</packaging>\n  <name>"), 1)
		if err := deployed(dir+".pom", pom)(h); err != nil {
			return err
		}
		return deployed(dir+".jar", pluginJARBytes(prefix))(h)
	}
}

// detachSign signs data detached with a release key made by the test, armored as Maven's signing plugins write an `.asc`: Ed25519,
// milliseconds.
func detachSign(t testing.TB, data []byte) []byte {
	t.Helper()
	created := time.Now().Add(-time.Hour)
	secret, _, _, err := openpgp.Generate("Release key", created)
	if err != nil {
		t.Fatal(err)
	}
	key, err := openpgp.ParseSecret(secret, nil, time.Now(), openpgp.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	sig, err := openpgp.DetachSign(data, []*openpgp.Key{key}, time.Now().Add(-time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	return sig
}
