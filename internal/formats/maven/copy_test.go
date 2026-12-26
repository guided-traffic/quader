package maven

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/maven/rows"
	"github.com/guided-traffic/quader/internal/formats/maven2/layout"
)

// copyHosts are a source and a target repository over one twin, as the platform's port serves every repository of the format.
func copyHosts(t *testing.T) (src, dst *formattest.Host) {
	t.Helper()
	o := hostOptions()
	src = newHostOf(o)
	o.RepoKey, o.RepoID, o.FirstID = "maven-release", 2, 1<<20
	return src, formattest.NewHost(New(), o)
}

// copyMaven copies pkg:version of src into dst as the platform does: every live item of the version is linked into dst on the same
// bytes (a path dst holds with those bytes is unchanged), then OnItemsCopied runs in dst's transaction.
func copyMaven(t *testing.T, src, dst *formattest.Host, pkg, version string) error {
	t.Helper()
	ctx := context.Background()
	sp, sv, ok := src.VersionRows(pkg, version)
	if !ok {
		t.Fatalf("the source holds no %s %s", pkg, version)
	}
	ev := formats.CopyEvent{
		Source: src.Ref(), Target: dst.Ref(), Package: pkg, Version: version, TargetPackage: pkg, TargetVersion: version,
		SourcePackage: sp, SourceVersion: sv, Actor: "alice", TargetConfig: dst.Repo().Config, Data: twinOf(dst),
	}
	held := dst.LiveItems("")
	for p, sum := range src.LiveItems("") {
		it, ok, err := src.Items().Stat(ctx, src.Ref(), formats.Path{Path: p})
		if err != nil || !ok || it.Version != sv.ID {
			continue
		}
		rc, err := src.Items().Open(ctx, it)
		if err != nil {
			t.Fatal(err)
		}
		b, err := io.ReadAll(rc)
		_ = rc.Close()
		if err != nil {
			t.Fatal(err)
		}
		ci := formats.CopiedItem{Source: it.Ref, Version: sv.ID, SHA256: sum[:], Size: int64(len(b))}
		if h, ok := held[p]; ok && h == sum {
			d, _, _ := dst.Items().Stat(ctx, dst.Ref(), formats.Path{Path: p})
			ci.Target, ci.Unchanged = d.Ref, true
		} else {
			ci.Target = dst.PutItem(p, mediaOf(mustParse(t, p)), b)
		}
		ev.Items = append(ev.Items, ci)
	}
	rq, err := dst.NewRequest(ctx, http.MethodPut, folderOf("org.acme", "lib", version)+"/x", nil)
	if err != nil {
		t.Fatal(err)
	}
	return dst.WriteCopy(ctx, rq, func(tx formats.Tx, w formats.PackageWriter) error {
		ev.Packages = w
		return New().OnItemsCopied(ctx, tx, ev)
	})
}

// published are the twin's package.published events of a repository.
func published(h *formattest.Host, repoKey string) []rows.Published {
	tw := twinOf(h)
	tw.mu.Lock()
	defer tw.mu.Unlock()
	var out []rows.Published
	for _, p := range tw.published {
		if p.RepoKey == repoKey {
			out = append(out, p)
		}
	}
	return out
}

// TestR_MVN_025_ACopiedVersionIsStoredAsItsDeploy: a snapshot version copied into another local repository takes every build's files
// with their rows, its builds with the caller as uploader, its newest POM as lead and package.published with the source; the target's
// snapshot document names the newest build; the same copy again changes nothing; a later build joins the target's version and leads it
// (Q-MVN-47); and a path the target removed with other bytes refuses the copy with maven_file_exists (R-MVN-011, R-MVN-013,
// storage.md R-STOR-019). Milliseconds; the in-memory twin, files of bytes.
func TestR_MVN_025_ACopiedVersionIsStoredAsItsDeploy(t *testing.T) {
	const lib, snap = "org.acme:lib", "4.3-SNAPSHOT"
	src, dst := copyHosts(t)
	if err := twoBuilds(detachSign(t, jarOf("build 7")))(src); err != nil {
		t.Fatal(err)
	}
	if err := copyMaven(t, src, dst, lib, snap); err != nil {
		t.Fatalf("the copy: %v", err)
	}
	tw := twinOf(dst)
	tw.mu.Lock()
	var builds int
	for _, b := range tw.builds {
		if b.RepoID == 2 && b.Uploader == "alice" {
			builds++
		}
	}
	tw.mu.Unlock()
	if builds != 2 {
		t.Errorf("the target records %d builds by the caller, want 2", builds)
	}
	pubs := published(dst, "it/maven-release")
	if len(pubs) != 5 || pubs[0].CopiedFrom != "it/main" || pubs[0].Claim == "" {
		t.Errorf("package.published of the copy: %+v", pubs)
	}
	doc, err := get(dst, folderOf("org.acme", "lib", snap)+"/maven-metadata.xml")
	if err != nil || doc.Code != http.StatusOK || !strings.Contains(doc.Body.String(), "<buildNumber>7</buildNumber>") {
		t.Fatalf("the target's snapshot document: %v %d %s", err, doc.Code, doc.Body.String())
	}

	if err := copyMaven(t, src, dst, lib, snap); err != nil || len(published(dst, "it/maven-release")) != 5 {
		t.Errorf("the same copy again: %v, %d events", err, len(published(dst, "it/maven-release")))
	}

	b8 := folderOf("org.acme", "lib", snap) + "/lib-4.3-20261214.080000-8"
	if err := deployed(b8+".pom", pomOf("org.acme", "lib", snap))(src); err != nil {
		t.Fatal(err)
	}
	if err := copyMaven(t, src, dst, lib, snap); err != nil {
		t.Fatalf("a later build: %v", err)
	}
	pom, _, _ := dst.Items().Stat(context.Background(), dst.Ref(), formats.Path{Path: b8 + ".pom"})
	if _, v, ok := dst.VersionRows(lib, snap); !ok || v.LeadItem != pom.Ref.ID || buildOf(v.Attributes) != 8 {
		t.Errorf("the joined version leads with %d (%s), want build 8's POM %d", v.LeadItem, v.Attributes, pom.Ref.ID)
	}

	if err := release("org.acme", "lib", "1.0")(dst); err != nil {
		t.Fatal(err)
	}
	dir := folderOf("org.acme", "lib", "1.0") + "/lib-1.0"
	if err := dst.Remove(context.Background(), nil, "delete", dir+".jar", dir+".pom"); err != nil {
		t.Fatal(err)
	}
	if err := deployed(dir+".jar", jarOf("other bytes"))(src); err != nil {
		t.Fatal(err)
	}
	err = copyMaven(t, src, dst, lib, "1.0")
	if e, ok := errs.As(err); !ok || e.Code != errs.CodeMavenFileExists {
		t.Errorf("a removed path with other bytes: %v, want maven_file_exists", err)
	}
}

// TestR_MVN_4900_ACopiedArchetypeIsListedByItsTarget: the mark travels with the copy, which reads no JAR. Milliseconds; the in-memory twin,
// files of bytes.
func TestR_MVN_4900_ACopiedArchetypeIsListedByItsTarget(t *testing.T) {
	src, dst := copyHosts(t)
	seeded(t, src, archetypeRelease("org.acme", "lib", "1.0", "A library"), release("org.acme", "lib", "2.0"))
	for _, v := range []string{"1.0", "2.0"} {
		if err := copyMaven(t, src, dst, "org.acme:lib", v); err != nil {
			t.Fatal(err)
		}
	}
	wantArchetypes(t, dst, "org.acme:lib:1.0 = A library")
}

// TestR_MVN_005_ACopyAsksTheTargetsVersionPolicy: a target that takes one kind of version refuses the other's copy with the words of a
// deploy and holds nothing of it; the default policy takes both (R-MVN-025). Milliseconds; the in-memory twin, files of bytes.
func TestR_MVN_005_ACopyAsksTheTargetsVersionPolicy(t *testing.T) {
	const lib, snap = "org.acme:lib", "4.3-SNAPSHOT"
	src, dst := copyHosts(t)
	if err := twoBuilds(detachSign(t, jarOf("build 7")))(src); err != nil {
		t.Fatal(err)
	}
	if err := release("org.acme", "lib", "1.0")(src); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ policy, version, text string }{
		{PolicyReleases, snap, "The repository does not take a snapshot: org.acme:lib 4.3-SNAPSHOT."},
		{PolicySnapshots, "1.0", "The repository does not take a release: org.acme:lib 1.0."},
	} {
		dst.Repo().Config = []byte(`{"maven":{"versionPolicy":"` + tc.policy + `"}}`)
		err := copyMaven(t, src, dst, lib, tc.version)
		if e, ok := errs.As(err); !ok || e.Code != errs.CodeVersionPolicy || e.Detail != tc.text {
			t.Errorf("%s into %s: %v, want version_policy and %q", tc.version, tc.policy, err, tc.text)
		}
		if _, _, ok := dst.VersionRows(lib, tc.version); ok || len(published(dst, "it/maven-release")) != 0 {
			t.Errorf("%s into %s left a version or an event", tc.version, tc.policy)
		}
	}
	dst.Repo().Config = nil
	for _, v := range []string{snap, "1.0"} {
		if err := copyMaven(t, src, dst, lib, v); err != nil {
			t.Errorf("%s into a repository that takes both: %v", v, err)
		}
	}
}

func mustParse(t *testing.T, p string) layout.Path {
	t.Helper()
	lp, ok := fileOf(p)
	if !ok {
		t.Fatalf("%s is no file of the layout", p)
	}
	return lp
}
