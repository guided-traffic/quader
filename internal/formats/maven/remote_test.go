package maven

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/maven/metadata"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// remoteHost is a host of a remote repository over the fake upstream.
func remoteHost(up *formattest.MemRemote) *formattest.Host {
	o := hostOptions()
	o.Class, o.RemoteURL, o.Remote = formats.Remote, kitUpstream, up
	return newHostOf(o)
}

// fill stores a fetched file as the engine does: the fill hook for a POM, then the fill commit. It returns the file's properties.
func fill(t *testing.T, h *formattest.Host, p string, data []byte) map[string]string {
	t.Helper()
	ctx := context.Background()
	ra := h.Format().Remote().(formats.FillInspector)
	var ins *formats.Inspection
	if ra.InspectsFill(formats.Path{Path: p}) {
		base, _ := url.Parse(kitUpstream)
		rc := formats.RemoteContext{Repo: h.Repo(), Upstream: base, Data: h.FormatData(ID)}
		var err error
		if ins, err = ra.InspectFill(ctx, rc, formats.Path{Path: p}, formattest.Spool(data)); err != nil {
			t.Fatalf("InspectFill %s: %v", p, err)
		}
	}
	c, err := h.Fill(ctx, formats.Path{Path: p}, "", data, ins)
	if err != nil {
		t.Fatalf("fill %s: %v", p, err)
	}
	return h.ItemProperties(c.Item.ID)
}

// announced is what the remote's gate announces for a file.
func announced(t *testing.T, h *formattest.Host, p string) (formats.Digests, error) {
	t.Helper()
	rq, err := h.NewRequest(context.Background(), http.MethodGet, p, nil)
	if err != nil {
		t.Fatal(err)
	}
	return h.Format().Remote().BeforeArtifact(context.Background(), h, rq, formats.Path{Path: p})
}

// TestR_MVN_014_AFileIsCheckedAgainstItsUpstreamsSHA1: the gate announces the SHA-1 the upstream's `.sha1` names, in sha1sum's form and
// BSD's, so that the engine stores nothing of a file that differs; an upstream without a `.sha1`, or with one that names no SHA-1,
// announces none (H-3418); a stored file asks nothing; a file of the kind the repository does not take is not there (R-MVN-005).
// Milliseconds; files of a few hundred bytes.
func TestR_MVN_014_AFileIsCheckedAgainstItsUpstreamsSHA1(t *testing.T) {
	up := kitRemote(kitKept)
	h := remoteHost(up)
	jar := kitFile(kitKept, "jar")
	sum := sha1Of(up.Artifacts[jar])
	raw, _ := hex.DecodeString(string(sum))
	for _, c := range []struct {
		name string
		body []byte
		want []byte
	}{
		{"the hex alone", sum, raw},
		{"sha1sum's form", append(append([]byte(nil), sum...), "  kit-1.2.0.jar\n"...), raw},
		{"BSD's form", []byte("SHA1 (kit-1.2.0.jar) = " + string(sum) + "\n"), raw},
		{"no SHA-1", []byte("<html>not found</html>"), nil},
		{"an MD5's length", sum[:32], nil},
	} {
		up.Docs[jar+".sha1"] = c.body
		d, err := announced(t, h, jar)
		if err != nil || !bytes.Equal(d.SHA1, c.want) || d.SHA256 != nil {
			t.Errorf("%s: announced %x, %v; want the SHA-1 %x", c.name, d.SHA1, err, c.want)
		}
	}
	delete(up.Docs, jar+".sha1")
	if d, err := announced(t, h, jar); err != nil || d.SHA1 != nil {
		t.Errorf("an upstream without a .sha1 announced %x, %v; want nothing", d.SHA1, err)
	}

	h.Repo().Config = json.RawMessage(`{"maven":{"versionPolicy":"snapshots"}}`)
	if _, err := announced(t, h, jar); err == nil {
		t.Error("a release on a remote that takes snapshots alone is served")
	}
	before := len(up.Asked())
	resp, err := h.Serve(context.Background(), http.MethodGet, jar, nil, false)
	if err != nil || resp.Code != http.StatusNotFound || len(up.Asked()) != before {
		t.Errorf("GET of a release on a remote that takes snapshots alone: %v %v, asked %v; want 404 and no upstream request", resp, err, up.Asked()[before:])
	}
}

// TestR_MVN_014_ARemoteRecordsWhatItFetchesAsALocalDoes: a fetched POM makes the version with its facts, read and never checked (a POM
// that does not read is kept without them), the JAR after it joins the version, and both have their rows; a checksum file of a stored
// file is Quader's digest, of one not stored the upstream's, and 404 where the upstream has none. Milliseconds; files of a few hundred
// bytes.
func TestR_MVN_014_ARemoteRecordsWhatItFetchesAsALocalDoes(t *testing.T) {
	up := kitRemote(kitKept)
	h := remoteHost(up)
	pom, jar := kitFile(kitKept, "pom"), kitFile(kitKept, "jar")
	fill(t, h, pom, up.Artifacts[pom])
	fill(t, h, jar, up.Artifacts[jar])
	vs := h.StoredVersions()
	if len(vs) != 1 || vs[0].Package != kitPackage || vs[0].Version != kitKept || vs[0].LeadPath != pom {
		t.Fatalf("versions %+v, want %s %s led by its POM", vs, kitPackage, kitKept)
	}
	tw := twinOf(h)
	if _, ok := tw.files[at(pom)]; !ok {
		t.Errorf("no row of %s", pom)
	}
	if _, ok := tw.files[at(jar)]; !ok {
		t.Errorf("no row of %s", jar)
	}

	broken := kitFile("2.0.0", "pom")
	fill(t, h, broken, []byte("<project><groupId>somebody.else"))
	if !slices.ContainsFunc(h.StoredVersions(), func(v formattest.StoredVersion) bool { return v.Version == "2.0.0" && v.LeadPath == broken }) {
		t.Errorf("a POM that does not read is not kept as its version's lead: %+v", h.StoredVersions())
	}

	ctx := context.Background()
	resp, err := h.Serve(ctx, http.MethodGet, jar+".sha1", nil, false)
	if err != nil || resp.Code != http.StatusOK || !bytes.Equal(resp.Body.Bytes(), sha1Of(up.Artifacts[jar])) {
		t.Errorf("the stored JAR's .sha1: %v %v", resp, err)
	}
	other := kitFile("3.0.0", "jar")
	up.Docs[other+".sha1"] = []byte(strings.Repeat("ab", 20) + "  kit-3.0.0.jar\n")
	if resp, err := h.Serve(ctx, http.MethodGet, other+".sha1", nil, false); err != nil || resp.Body.String() != strings.Repeat("ab", 20) {
		t.Errorf("an unstored file's .sha1: %v %v, want the upstream's digest alone", resp, err)
	}
	if resp, err := h.Serve(ctx, http.MethodGet, other+".md5", nil, false); err != nil || resp.Code != http.StatusNotFound {
		t.Errorf("an unstored file's .md5 the upstream does not have: %v %v, want 404", resp, err)
	}
}

// TestR_MVN_014_APOMADeployWouldRefuseIsMarked: a fetched POM is stored whatever it says, and its property maven.unread holds the code a
// deploy at its path answers: invalid_pom for one that does not read or whose version the POM alone does not resolve, pom_coordinates for
// one of another artifact; a POM of its path has no such property. Milliseconds; POMs of a few hundred bytes.
func TestR_MVN_014_APOMADeployWouldRefuseIsMarked(t *testing.T) {
	p := kitFile(kitKept, "pom")
	for _, c := range []struct {
		name string
		body []byte
		want string
	}{
		{"its path's POM", pomOf(kitGroup, kitArtifact, kitKept), ""},
		{"a POM that does not read", []byte("<project><groupId>somebody.else"), errs.CodeInvalidPOM},
		{"a version the POM does not resolve", pomOf(kitGroup, kitArtifact, "${revision}"), errs.CodeInvalidPOM},
		{"another artifact's POM", pomOf(kitGroup, "other", kitKept), errs.CodePOMCoordinates},
	} {
		h := remoteHost(kitRemote(kitKept))
		props := fill(t, h, p, c.body)
		vs := h.StoredVersions()
		if len(vs) != 1 || vs[0].LeadPath != p {
			t.Fatalf("%s: versions %+v, want the POM's", c.name, vs)
		}
		if props["maven.unread"] != c.want || props["maven.version"] != kitKept {
			t.Errorf("%s: properties %v, want maven.unread %q", c.name, props, c.want)
		}
	}
}

// TestR_MVN_014_AMainJARStreamsToItsClientAndAPOMIsHeld: the fill hook reads a version's POM and its main JAR; the main JAR, a release's
// and a snapshot build's, streams to the client that leads its fetch while it arrives, the engine withholding its last 64 KiB until the
// hook read the spooled whole, and the POM is held until the hook took it (Q-MVN-63). A classified JAR has no hook and streams as any
// file. Milliseconds; no bytes.
func TestR_MVN_014_AMainJARStreamsToItsClientAndAPOMIsHeld(t *testing.T) {
	caps := formats.CapabilitiesOf(remoteHost(kitRemote()).Format()).Remote
	if caps.Fill == nil || caps.FillStreams == nil {
		t.Fatalf("the remote adapter's fill hook = %v, streams %v: want a hook that streams", caps.Fill, caps.FillStreams)
	}
	build := "org/acme/kit/2.0-SNAPSHOT/kit-2.0-20261213.101500-3"
	for p, want := range map[string][2]bool{
		kitFile(kitKept, "jar"): {true, true},
		build + ".jar":          {true, true},
		kitFile(kitKept, "pom"): {true, false},
		build + ".pom":          {true, false},
		"org/acme/kit/" + kitKept + "/kit-" + kitKept + "-sources.jar": {false, false},
	} {
		fp := formats.Path{Path: p}
		if got := [2]bool{caps.Fill.InspectsFill(fp), caps.FillStreams.StreamsFill(fp)}; got != want {
			t.Errorf("%s: inspected, streams = %v, want %v", p, got, want)
		}
	}
}

// TestR_MVN_029_ARemoteFetchesAnSbtPluginsLegacyName: a remote matches an sbt plugin's file by its legacy name, asks its upstream for it,
// announces the SHA-1 of the upstream's `.sha1` for the check, and records the fetched POM and JAR as a version of the folder's
// coordinates led by the POM, the rows at the legacy paths; the path is content of that version (Q-MVN-58). Milliseconds; a POM and a
// JAR of a few hundred bytes.
func TestR_MVN_029_ARemoteFetchesAnSbtPluginsLegacyName(t *testing.T) {
	const (
		pkg = "org.acme:sbt-kit_2.12_1.0"
		pom = "org/acme/sbt-kit_2.12_1.0/1.0/sbt-kit-1.0.pom"
		jar = "org/acme/sbt-kit_2.12_1.0/1.0/sbt-kit-1.0.jar"
	)
	up := kitRemote(kitKept)
	for p, body := range map[string][]byte{pom: pomOf("org.acme", "sbt-kit", "1.0"), jar: jarOf(pkg + ":1.0")} {
		up.Artifacts[p], up.Docs[p+".sha1"] = body, sha1Of(body)
	}
	h := remoteHost(up)
	if info := h.Format().Classify(formats.Path{Path: jar}); info.Kind != formats.Content || info.Package != pkg || info.Version != "1.0" {
		t.Errorf("Classify(%s) = %+v, want content of %s 1.0", jar, info, pkg)
	}
	raw, _ := hex.DecodeString(string(sha1Of(up.Artifacts[jar])))
	if d, err := announced(t, h, jar); err != nil || !bytes.Equal(d.SHA1, raw) {
		t.Errorf("announced %x, %v; want the upstream's SHA-1 %x", d.SHA1, err, raw)
	}
	resp, err := get(h, jar)
	if err != nil || resp.Code != http.StatusOK || !bytes.Equal(resp.Body.Bytes(), up.Artifacts[jar]) || !slices.Contains(up.Asked(), "artifact "+jar) {
		t.Fatalf("GET %s: %v %v, asked %v; want the upstream's bytes", jar, resp, err, up.Asked())
	}
	fill(t, h, pom, up.Artifacts[pom])
	fill(t, h, jar, up.Artifacts[jar])
	vs := h.StoredVersions()
	if len(vs) != 1 || vs[0].Package != pkg || vs[0].Version != "1.0" || vs[0].LeadPath != pom {
		t.Fatalf("versions %+v, want %s 1.0 led by its legacy POM", vs, pkg)
	}
	tw := twinOf(h)
	for _, p := range []string{pom, jar} {
		if row, ok := tw.files[at(p)]; !ok || row.ArtifactID != "sbt-kit_2.12_1.0" || row.Version != "1.0" {
			t.Errorf("the row of %s: %+v, %v", p, row, ok)
		}
	}
}

// TestR_MVN_014_ARemotesDocumentListsTheUpstreamsVersionsAndTheHeld: an artifact's document is rendered from the upstream's versions and
// the versions the remote holds that the upstream no longer lists, less the kind the repository does not take; its .sha1 is the
// digest of the same bytes; a snapshot version's document is served as the upstream wrote it. Milliseconds; documents of under 1 KiB.
func TestR_MVN_014_ARemotesDocumentListsTheUpstreamsVersionsAndTheHeld(t *testing.T) {
	up := kitRemote(kitKept, "2.0-SNAPSHOT")
	h := remoteHost(up)
	if err := holdRefused(h); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	listed := func() []string {
		t.Helper()
		resp, err := h.Serve(ctx, http.MethodGet, kitDocument, nil, false)
		if err != nil || resp.Code != http.StatusOK {
			t.Fatalf("GET %s: %v %v", kitDocument, resp, err)
		}
		u, err := metadata.Read(resp.Body.Bytes(), untrusted.DefaultLimits())
		if err != nil {
			t.Fatal(err)
		}
		sum, err := h.Serve(ctx, http.MethodGet, kitDocument+".sha1", nil, false)
		if err != nil || sum.Body.String() != string(sha1Of(resp.Body.Bytes())) {
			t.Errorf("the document's .sha1 %q is not the digest of its bytes", sum.Body.String())
		}
		return u.Versions
	}
	if got := listed(); !slices.Equal(got, []string{kitKept, kitRefused, "2.0-SNAPSHOT"}) {
		t.Errorf("listed %v, want the upstream's versions and the held one in order", got)
	}
	h.Repo().Config = json.RawMessage(`{"maven":{"versionPolicy":"releases"}}`)
	if got := listed(); !slices.Equal(got, []string{kitKept, kitRefused}) {
		t.Errorf("a remote of releases lists %v", got)
	}
	h.Repo().Config = nil

	snap := "org/acme/kit/2.0-SNAPSHOT/maven-metadata.xml"
	up.Docs[snap] = []byte(`<metadata><groupId>org.acme</groupId><artifactId>kit</artifactId><version>2.0-SNAPSHOT</version>` +
		`<versioning><snapshot><timestamp>20261213.101500</timestamp><buildNumber>3</buildNumber></snapshot></versioning></metadata>`)
	resp, err := h.Serve(ctx, http.MethodGet, snap, nil, false)
	if err != nil || !bytes.Equal(resp.Body.Bytes(), up.Docs[snap]) {
		t.Errorf("a snapshot version's document: %v %v, want the upstream's bytes", resp, err)
	}
}

// TestR_MVN_008_ARemotesBaseVersionNameIsTheBuildItsUpstreamNames: a snapshot's base-version name reads the snapshot version's document
// and answers the build's file it names, fetched as that file and never as a document; a kind no build has is 404. Milliseconds; files
// of a few hundred bytes.
func TestR_MVN_008_ARemotesBaseVersionNameIsTheBuildItsUpstreamNames(t *testing.T) {
	up := kitRemote()
	folder := "org/acme/kit/2.0-SNAPSHOT/"
	build := folder + "kit-2.0-20261213.101500-3.jar"
	up.Docs[folder+"maven-metadata.xml"] = []byte(`<metadata><groupId>org.acme</groupId><artifactId>kit</artifactId>
<version>2.0-SNAPSHOT</version><versioning><snapshot><timestamp>20261213.101500</timestamp><buildNumber>3</buildNumber></snapshot>
<snapshotVersions><snapshotVersion><extension>jar</extension><value>2.0-20261213.101500-3</value></snapshotVersion></snapshotVersions>
</versioning></metadata>`)
	up.Artifacts[build] = jarOf("build 3")
	h := remoteHost(up)
	ctx := context.Background()
	resp, err := h.Serve(ctx, http.MethodGet, folder+"kit-2.0-SNAPSHOT.jar", nil, false)
	if err != nil || resp.Code != http.StatusOK || !bytes.Equal(resp.Body.Bytes(), up.Artifacts[build]) {
		t.Fatalf("the base-version name: %v %v, want build 3's JAR", resp, err)
	}
	if !slices.Contains(up.Asked(), "artifact "+build) || slices.Contains(up.Asked(), "metadata "+folder+"kit-2.0-SNAPSHOT.jar") {
		t.Errorf("asked %v, want the build's file as a file and the name never as a document", up.Asked())
	}
	if resp, err := h.Serve(ctx, http.MethodGet, folder+"kit-2.0-SNAPSHOT-sources.jar", nil, false); err != nil || resp.Code != http.StatusNotFound {
		t.Errorf("a kind no build has: %v %v, want 404", resp, err)
	}
}

// TestR_REPO_065_WhatAProbeOfMavenIs: a HEAD of a version's file tells the host of a probe of its version with the version's POM; a
// GET of the file, a HEAD of a checksum file and the artifact's document do not (R-MVN-015). Milliseconds; files of a few hundred bytes.
func TestR_REPO_065_WhatAProbeOfMavenIs(t *testing.T) {
	up := kitRemote(kitKept)
	h := remoteHost(up)
	ctx := context.Background()
	jar := kitFile(kitKept, "jar")
	if resp, err := h.Serve(ctx, http.MethodHead, jar, nil, false); err != nil || resp.Code != http.StatusOK {
		t.Fatalf("HEAD: %v %v", resp, err)
	}
	got := up.ProbesSeen()
	want := []formats.Path{{Path: kitFile(kitKept, "pom")}}
	if len(got) != 1 || got[0].Name != kitPackage || got[0].Version != kitKept || !slices.Equal(got[0].Files, want) {
		t.Fatalf("probes %+v, want one of %s %s with %v", got, kitPackage, kitKept, want)
	}
	up.Probes = nil
	for _, c := range []struct{ method, path string }{
		{http.MethodGet, jar}, {http.MethodHead, jar + ".sha1"}, {http.MethodGet, kitDocument},
	} {
		if _, err := h.Serve(ctx, c.method, c.path, nil, false); err != nil {
			t.Fatal(err)
		}
		if n := len(up.ProbesSeen()); n != 0 {
			t.Errorf("%s %s told %d probes, want none", c.method, c.path, n)
		}
	}
}

// TestR_ARCH_028_AReplicaWithoutRoomFetchesTheMainJARAgain: a plugin's JAR whose entries the memory guard has no room for fails the fill
// with the guard's refusal; it is not stored as a JAR that names nothing. Unit, microseconds; a JAR of a few hundred bytes.
func TestR_ARCH_028_AReplicaWithoutRoomFetchesTheMainJARAgain(t *testing.T) {
	const p = "org/acme/acme-maven-plugin/1.0/acme-maven-plugin-1.0.jar"
	h := remoteHost(&formattest.MemRemote{})
	hook, sp := h.Format().Remote().(formats.FillInspector), formattest.Spool(pluginJARBytes("acme"))
	full := formattest.WorkLedger{Refuse: true}
	if ins, err := hook.InspectFill(full.In(t.Context()), h.FillContext(), formats.Path{Path: p}, sp); !untrusted.NoRoom(err) {
		t.Errorf("%+v, %v, want the guard's refusal", ins, err)
	}
	var room formattest.WorkLedger
	ins, err := hook.InspectFill(room.In(t.Context()), h.FillContext(), formats.Path{Path: p}, sp)
	if err != nil || ins.Payload.(*fillJAR).jar.prefix != "acme" || room.Charged == 0 || room.Held != 0 {
		t.Errorf("%+v, %v, %d bytes charged, %d held", ins, err, room.Charged, room.Held)
	}
}
