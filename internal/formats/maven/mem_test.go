package maven

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/maven/rows"
)

// twin is the in-memory twin of the data port: the rows of maven_files by path in the order of their deploys, the builds, and the
// published events.
type twin struct {
	mu        sync.Mutex
	files     map[string]rows.File
	order     []string
	builds    []rows.Build
	published []rows.Published
}

var _ Store = (*twin)(nil)

func newTwin() *twin { return &twin{files: map[string]rows.File{}} }

func (t *twin) File(_ context.Context, _ formats.Tx, _ int64, path string) (rows.File, bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	f, ok := t.files[path]
	return f, ok, nil
}

func (t *twin) PutFile(_ context.Context, _ formats.Tx, f rows.File) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.files[f.Path] = f
	t.order = append(t.order, f.Path)
	return nil
}

func (t *twin) PutBuild(_ context.Context, _ formats.Tx, b rows.Build) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, x := range t.builds {
		if x.GroupID == b.GroupID && x.ArtifactID == b.ArtifactID && x.Version == b.Version && x.Number == b.Number && x.Time.Equal(b.Time) {
			return nil
		}
	}
	t.builds = append(t.builds, b)
	return nil
}

func (t *twin) StoredVersions(_ context.Context, _ int64, groupID, artifactID string, limit int) ([]string, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	var out []string
	for i := len(t.order) - 1; i >= 0 && len(out) < limit; i-- {
		f := t.files[t.order[i]]
		if f.GroupID == groupID && f.ArtifactID == artifactID && !f.Removed && !slices.Contains(out, f.Version) {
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

// proceedResolver lets every first version through the shadowing check.
type proceedResolver struct{ formattest.Resolver }

func (proceedResolver) ShadowCheck(context.Context, *formats.Request, string) (formats.ShadowOutcome, error) {
	return formats.ShadowOutcome{Proceed: true}, nil
}

// hostOptions is a fresh host over the twin and a resolver that lets every deploy through.
func hostOptions() formattest.HostOptions {
	return formattest.HostOptions{Data: newTwin(), Resolver: proceedResolver{}}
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
