package maven

import (
	"bytes"
	"context"
	"crypto/md5"  //nolint:gosec // a client's checksum file, as sbt writes it
	"crypto/sha1" //nolint:gosec // as above
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/maven/rows"
)

// The principals of the stamping tests: alice publishes with sbt, bob is a second writer of the repository.
const (
	alice = "alice"
	bob   = "bob"
)

// sbtDir is the version folder sbt 1 publishes `org.acme:lib_3:0.2.0-SNAPSHOT` to, its files by their base-version names.
const sbtDir = "org/acme/lib_3/0.2.0-SNAPSHOT/"

// stampHost is a host over the twin whose requests alice sends.
func stampHost() *formattest.Host {
	o := hostOptions()
	o.Subject = authz.Subject{ID: alice, Name: alice}
	return newHostOf(o)
}

// putAs sends PUT of body to p as the principal id and answers the status and the body.
func putAs(t *testing.T, h *formattest.Host, id, p string, body []byte) (int, string) {
	t.Helper()
	rq, err := h.NewRequest(context.Background(), http.MethodPut, p, bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	rq.Subject = authz.Subject{ID: id, Name: id}
	rq.ContentLength = int64(len(body))
	r := h.ServeRequest(rq, false)
	return r.Code, r.Body.String()
}

// sums are the .sha1 and .md5 bodies sbt sends after a file.
func sums(body []byte) (sha, md string) {
	s := sha1.Sum(body) //nolint:gosec // a client's checksum file
	m := md5.Sum(body)  //nolint:gosec // as above
	return hex.EncodeToString(s[:]), hex.EncodeToString(m[:])
}

// publishSbt replays what sbt 1.13.2's publish sends for lib_3 0.2.0-SNAPSHOT, the credentials' 401 left to the integration test: the
// POM first, then the JAR, the sources and the javadoc, each file followed by its .sha1 and .md5, every name the base version's. Each
// answer must be 201.
func publishSbt(t *testing.T, h *formattest.Host, seed string) {
	t.Helper()
	files := []struct {
		name string
		body []byte
	}{
		{"lib_3-0.2.0-SNAPSHOT.pom", pomOf("org.acme", "lib_3", "0.2.0-SNAPSHOT")},
		{"lib_3-0.2.0-SNAPSHOT.jar", jarOf(seed)},
		{"lib_3-0.2.0-SNAPSHOT-sources.jar", jarOf(seed + " sources")},
		{"lib_3-0.2.0-SNAPSHOT-javadoc.jar", jarOf(seed + " javadoc")},
	}
	for _, f := range files {
		sha, md := sums(f.body)
		mustPut(t, h, sbtDir+f.name, f.body, http.StatusCreated, "")
		mustPut(t, h, sbtDir+f.name+".sha1", []byte(sha), http.StatusCreated, "")
		mustPut(t, h, sbtDir+f.name+".md5", []byte(md), http.StatusCreated, "")
	}
}

// builds are the twin's build rows of a version.
func builds(h *formattest.Host, version string) []rows.Build {
	tw := twinOf(h)
	tw.mu.Lock()
	defer tw.mu.Unlock()
	var out []rows.Build
	for _, b := range tw.builds {
		if b.Version == version {
			out = append(out, b)
		}
	}
	return out
}

// TestR_MVN_028_AnSbtPublishIsOneBuildQuaderStamps: sbt 1's publish of a snapshot by its base-version names is stored as one build that
// Quader numbers and times (UTC, to the second), marked stamped with its publisher, each checksum file declared on its stamped file; a
// second publish is build 2, which the version's maven-metadata.xml and a read of a base-version name answer (R-MVN-028, Q-MVN-54 to
// Q-MVN-56). Unit over the twin; 24 bodies of a few dozen to a few hundred bytes per publish; milliseconds.
func TestR_MVN_028_AnSbtPublishIsOneBuildQuaderStamps(t *testing.T) {
	h := stampHost()
	start := time.Now().UTC().Truncate(time.Second)
	publishSbt(t, h, "first")
	got := builds(h, "0.2.0-SNAPSHOT")
	if len(got) != 1 {
		t.Fatalf("one publish recorded %d builds, want 1: %+v", len(got), got)
	}
	b := got[0]
	if b.Number != 1 || !b.Stamped || b.Uploader != alice || b.Time.Location() != time.UTC || b.Time.Nanosecond() != 0 ||
		b.Time.Before(start) || b.Time.After(time.Now()) {
		t.Fatalf("the build is %+v, want number 1 stamped by alice now in UTC to the second", b)
	}
	stamp := b.Time.Format("20060102.150405") + "-1"
	for _, name := range []string{".pom", ".jar", "-sources.jar", "-javadoc.jar"} {
		p := sbtDir + "lib_3-0.2.0-" + stamp + name
		if !stored(t, h, p) || stored(t, h, sbtDir+"lib_3-0.2.0-SNAPSHOT"+name) {
			t.Fatalf("%s is not stored at its stamped path alone", name)
		}
		if d := h.Declared(p); d.SHA1 == nil || d.MD5 == nil {
			t.Fatalf("the checksum files of %s were not declared on its stamped file: %+v", p, d)
		}
	}
	publishSbt(t, h, "second")
	got = builds(h, "0.2.0-SNAPSHOT")
	if len(got) != 2 || got[1].Number != 2 || !got[1].Stamped {
		t.Fatalf("a second publish recorded %+v, want build 2 stamped", got)
	}
	r, err := get(h, sbtDir+"maven-metadata.xml")
	if err != nil || !strings.Contains(r.Body.String(), "<buildNumber>2</buildNumber>") {
		t.Fatalf("the version's maven-metadata.xml does not name build 2: %v\n%s", err, r.Body.String())
	}
	r, err = get(h, sbtDir+"lib_3-0.2.0-SNAPSHOT.jar")
	if err != nil || r.Code != http.StatusOK || !bytes.Equal(r.Body.Bytes(), jarOf("second")) {
		t.Fatalf("the base-version name reads %d %q, want build 2's JAR", r.Code, r.Body.String())
	}
}

// TestR_MVN_028_ABuildAnotherDeployMadeIsNeverJoined: a base-version file joins only its publisher's newest build that Quader stamped:
// not a build Maven stamped, not another principal's, and the file of a kind the build holds, or held and lost, opens the next build
// (R-MVN-028, Q-MVN-55). Unit over the twin; bodies of bytes; milliseconds.
func TestR_MVN_028_ABuildAnotherDeployMadeIsNeverJoined(t *testing.T) {
	h := stampHost()
	const pom, jar = sbtDir + "lib_3-0.2.0-SNAPSHOT.pom", sbtDir + "lib_3-0.2.0-SNAPSHOT.jar"
	mustPut(t, h, sbtDir+"lib_3-0.2.0-20261213.101500-7.jar", jarOf("7"), http.StatusCreated, "")
	mustPut(t, h, pom, pomOf("org.acme", "lib_3", "0.2.0-SNAPSHOT"), http.StatusCreated, "")
	if code, body := putAs(t, h, bob, jar, jarOf("bob")); code != http.StatusCreated {
		t.Fatalf("bob's JAR: %d %s", code, body)
	}
	mustPut(t, h, jar, jarOf("alice"), http.StatusCreated, "")
	mustPut(t, h, jar, jarOf("alice again"), http.StatusCreated, "")
	want := []struct {
		number   int
		uploader string
		stamped  bool
	}{{7, alice, false}, {8, alice, true}, {9, bob, true}, {10, alice, true}, {11, alice, true}}
	got := builds(h, "0.2.0-SNAPSHOT")
	if len(got) != len(want) {
		t.Fatalf("%d builds recorded, want %d: %+v", len(got), len(want), got)
	}
	for i, w := range want {
		if g := got[i]; g.Number != w.number || g.Uploader != w.uploader || g.Stamped != w.stamped {
			t.Fatalf("build %d is %+v, want %+v", i, g, w)
		}
	}
	// The JAR of build 11 removed, its tombstone keeps the kind: the next JAR opens build 12.
	tw := twinOf(h)
	tw.mu.Lock()
	for k, f := range tw.files {
		if f.BuildNumber == 11 {
			f.Removed = true
			tw.files[k] = f
		}
	}
	tw.mu.Unlock()
	mustPut(t, h, jar, jarOf("after the removal"), http.StatusCreated, "")
	if got := builds(h, "0.2.0-SNAPSHOT"); got[len(got)-1].Number != 12 {
		t.Fatalf("a JAR after the removed one joined build %d, want 12", got[len(got)-1].Number)
	}
}

// TestR_MVN_028_ACopiedBuildIsNeverOpen: a build copied into a repository is recorded unmarked, so a base-version deploy of the same
// principal there opens the build above it (R-MVN-028). Unit over the twin; bodies of bytes; milliseconds.
func TestR_MVN_028_ACopiedBuildIsNeverOpen(t *testing.T) {
	o := hostOptions()
	o.Subject = authz.Subject{ID: alice, Name: alice}
	src := newHostOf(o)
	o.RepoKey, o.RepoID, o.FirstID = "maven-release", 2, 1<<20
	dst := formattest.NewHost(New(), o)
	const dir = "org/acme/lib/4.3-SNAPSHOT/"
	mustPut(t, src, dir+"lib-4.3-SNAPSHOT.jar", jarOf("src"), http.StatusCreated, "")
	if err := copyMaven(t, src, dst, "org.acme:lib", "4.3-SNAPSHOT"); err != nil {
		t.Fatal(err)
	}
	mustPut(t, dst, dir+"lib-4.3-SNAPSHOT.pom", pomOf("org.acme", "lib", "4.3-SNAPSHOT"), http.StatusCreated, "")
	var copied, opened *rows.Build
	for _, b := range builds(src, "4.3-SNAPSHOT") {
		switch {
		case b.RepoID == 2 && b.Number == 1:
			copied = &b
		case b.RepoID == 2 && b.Number == 2:
			opened = &b
		}
	}
	if copied == nil || copied.Stamped || opened == nil || !opened.Stamped {
		t.Fatalf("the target's builds are %+v, want build 1 copied unmarked and the POM's build 2 stamped", builds(src, "4.3-SNAPSHOT"))
	}
}

// TestR_MVN_028_ABaseVersionChecksumNeedsItsStampedFile: a base-version checksum file is declared on the file of its kind in its
// sender's newest stamped build, a wrong one 409 checksum_mismatch; before that file, for another principal's file and for a removed one
// it is 409 snapshot_checksum_without_file (R-MVN-028, Q-MVN-56). Unit over the twin; bodies of bytes; milliseconds.
func TestR_MVN_028_ABaseVersionChecksumNeedsItsStampedFile(t *testing.T) {
	h := stampHost()
	const jar = sbtDir + "lib_3-0.2.0-SNAPSHOT.jar"
	body := jarOf("alice")
	sha, _ := sums(body)
	mustPut(t, h, jar+".sha1", []byte(sha), http.StatusConflict, "snapshot_checksum_without_file")
	mustPut(t, h, jar, body, http.StatusCreated, "")
	mustPut(t, h, jar+".sha1", []byte(strings.Repeat("0", 40)), http.StatusConflict, "checksum_mismatch")
	mustPut(t, h, jar+".sha1", []byte(sha), http.StatusCreated, "")
	mustPut(t, h, sbtDir+"lib_3-0.2.0-SNAPSHOT-sources.jar.sha1", []byte(sha), http.StatusConflict, "snapshot_checksum_without_file")
	if code, out := putAs(t, h, bob, jar+".sha1", []byte(sha)); code != http.StatusConflict || !strings.HasPrefix(out, "snapshot_checksum_without_file: ") {
		t.Fatalf("bob's checksum of alice's file: %d %s", code, out)
	}
	tw := twinOf(h)
	tw.mu.Lock()
	for k, f := range tw.files {
		f.Removed = true
		tw.files[k] = f
	}
	tw.mu.Unlock()
	mustPut(t, h, jar+".sha1", []byte(sha), http.StatusConflict, "snapshot_checksum_without_file")
}

// TestR_MVN_028_ADeployMeanwhileMakesTheFileChooseAgain: two deploys of base-version names at once end as the rule places them in the
// order they commit. A POM that chose build 1 while a JAR, then another JAR, opened builds 1 and 2 is placed in build 2 by OnCommit's
// choice under the lock; a JAR whose stamped path another JAR took meanwhile is placed in the next build; no file is lost (R-MVN-028).
// Unit over the twin; bodies of bytes; milliseconds.
func TestR_MVN_028_ADeployMeanwhileMakesTheFileChooseAgain(t *testing.T) {
	h := stampHost()
	const pom, jar = sbtDir + "lib_3-0.2.0-SNAPSHOT.pom", sbtDir + "lib_3-0.2.0-SNAPSHOT.jar"
	h.OnNextWrite(func() {
		mustPut(t, h, jar, jarOf("one"), http.StatusCreated, "")
		mustPut(t, h, jar, jarOf("two"), http.StatusCreated, "")
	})
	mustPut(t, h, pom, pomOf("org.acme", "lib_3", "0.2.0-SNAPSHOT"), http.StatusCreated, "")
	got := builds(h, "0.2.0-SNAPSHOT")
	if len(got) != 2 {
		t.Fatalf("%d builds recorded, want 2: %+v", len(got), got)
	}
	newest := got[1]
	if p := sbtDir + "lib_3-0.2.0-" + newest.Time.Format("20060102.150405") + "-2.pom"; !stored(t, h, p) {
		t.Fatalf("the POM is not in build 2 at %s", p)
	}
	h.OnNextWrite(func() {
		mustPut(t, h, sbtDir+"lib_3-0.2.0-SNAPSHOT-sources.jar", jarOf("three sources"), http.StatusCreated, "")
	})
	mustPut(t, h, sbtDir+"lib_3-0.2.0-SNAPSHOT-sources.jar", jarOf("four sources"), http.StatusCreated, "")
	if got := builds(h, "0.2.0-SNAPSHOT"); len(got) != 3 {
		t.Fatalf("the sources whose path was taken recorded %d builds, want 3: %+v", len(got), got)
	}
	for _, seed := range []string{"one", "two", "three sources", "four sources"} {
		found := false
		for _, sum := range h.LiveItems("") {
			found = found || sum == sha256.Sum256(jarOf(seed))
		}
		if !found {
			t.Fatalf("the file of %q was lost", seed)
		}
	}
}

// TestR_MVN_028_ADeployThroughFilesAnswersTheStampedPath: through /files/ a base-version file is stamped as through the Maven route, and
// the answer names its build's path; its checksum file is answered as declared on that file (R-MVN-028, Q-MVN-52). Unit over the twin;
// bodies of bytes; milliseconds.
func TestR_MVN_028_ADeployThroughFilesAnswersTheStampedPath(t *testing.T) {
	h, f := stampHost(), New()
	deploy := func(p string, body []byte) formats.Deployed {
		t.Helper()
		rq, err := h.NewRequest(context.Background(), http.MethodPut, p, bytes.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		rq.ContentLength = int64(len(body))
		d, err := f.RawDeploy(context.Background(), rq, formats.Digests{})
		if err != nil {
			t.Fatalf("PUT /files/ %s: %v", p, err)
		}
		return d
	}
	body := jarOf("files")
	d := deploy(sbtDir+"lib_3-0.2.0-SNAPSHOT.jar", body)
	b := builds(h, "0.2.0-SNAPSHOT")
	if len(b) != 1 {
		t.Fatalf("%d builds, want 1", len(b))
	}
	want := sbtDir + "lib_3-0.2.0-" + b[0].Time.Format("20060102.150405") + "-1.jar"
	if d.Path != want || !d.Created {
		t.Fatalf("the JAR answered %+v, want %s created", d, want)
	}
	sha, _ := sums(body)
	if d := deploy(sbtDir+"lib_3-0.2.0-SNAPSHOT.jar.sha1", []byte(sha)); d.Path != want || d.Checksum == nil || d.Checksum.Pending {
		t.Fatalf("its .sha1 answered %+v, want declared on %s", d, want)
	}
}
