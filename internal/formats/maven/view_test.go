package maven

import (
	"archive/zip"
	"bytes"
	"cmp"
	"context"
	"encoding/binary"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/maven/jar"
	"github.com/guided-traffic/quader/internal/formats/maven/rows"
)

func (t *twin) PutVersionFacts(_ context.Context, _ formats.Tx, versionID int64, facts []byte) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.facts[versionID] = slices.Clone(facts)
	return nil
}

// ViewVersions answers as the store does: a version's facts, per classifier and extension the newest build's live file, size 0, and
// the live builds below the newest, newest first, with the uploader's id for a name.
func (t *twin) ViewVersions(_ context.Context, vs []rows.VersionRef, files bool) (map[int64]rows.ViewVersion, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.reads++
	out := map[int64]rows.ViewVersion{}
	for _, v := range vs {
		r := rows.ViewVersion{Attributes: t.facts[v.ID]}
		newest := map[[2]string]rows.File{}
		for _, f := range t.files {
			if !files || f.Removed || f.GroupID != v.GroupID || f.ArtifactID != v.ArtifactID || f.Version != v.Version {
				continue
			}
			k := [2]string{f.Classifier, f.Extension}
			if held, ok := newest[k]; !ok || f.BuildNumber > held.BuildNumber {
				newest[k] = f
			}
		}
		for _, f := range newest {
			r.Files = append(r.Files, rows.ViewFile{
				Path: f.Path, Classifier: f.Classifier, Extension: f.Extension, BuildNumber: f.BuildNumber, BuildTime: f.BuildTime,
			})
		}
		slices.SortFunc(r.Files, func(a, b rows.ViewFile) int { return strings.Compare(a.Path, b.Path) })
		if files {
			r.EarlierBuilds, r.EarlierBuildCount = t.earlierBuilds(v)
		}
		if _, ok := t.facts[v.ID]; ok || len(r.Files) > 0 {
			out[v.ID] = r
		}
	}
	return out, nil
}

// earlierBuilds are the live builds of a version below its newest, newest first, at most rows.MaxEarlierBuilds, and their count.
func (t *twin) earlierBuilds(v rows.VersionRef) ([]rows.ViewBuild, int) {
	var out []rows.ViewBuild
	for _, b := range t.builds {
		if b.GroupID != v.GroupID || b.ArtifactID != v.ArtifactID || b.Version != v.Version {
			continue
		}
		live := false
		for _, f := range t.files {
			live = live || (!f.Removed && f.GroupID == b.GroupID && f.ArtifactID == b.ArtifactID && f.Version == b.Version &&
				f.BuildNumber == b.Number && f.BuildTime.Equal(b.Time))
		}
		if live {
			out = append(out, rows.ViewBuild{Number: b.Number, Time: b.Time, StoredAt: b.StoredAt, Uploader: b.Uploader})
		}
	}
	slices.SortFunc(out, func(a, b rows.ViewBuild) int { return cmp.Or(cmp.Compare(b.Number, a.Number), b.Time.Compare(a.Time)) })
	if len(out) < 2 {
		return nil, 0
	}
	return out[1:min(len(out), rows.MaxEarlierBuilds+1)], len(out) - 1
}

// ViewFind finds the versions whose facts' description contains text in any case.
func (t *twin) ViewFind(_ context.Context, _ []string, text string, limit int) ([]int64, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.reads++
	var out []int64
	for id, b := range t.facts {
		var fx rows.Facts
		if json.Unmarshal(b, &fx) == nil && strings.Contains(strings.ToLower(fx.Description), strings.ToLower(text)) {
			out = append(out, id)
		}
	}
	slices.Sort(out)
	return out[:min(len(out), limit)], nil
}

// classFile is the start of a class file of a major version and a few bytes of its constant pool.
func classFile(major uint16) []byte {
	b := binary.BigEndian.AppendUint32(nil, 0xCAFEBABE)
	b = binary.BigEndian.AppendUint16(b, 0)
	b = binary.BigEndian.AppendUint16(b, major)
	return append(b, 0, 2, 1, 0, 1, 'A')
}

// javaJAR is a JAR as the leaf's test builds the JAR of a plugin: a class of the major version, a module descriptor of 53 and a class
// for Java 17 under META-INF/versions/, which declare nothing (Q-MVN-25), and with a prefix the plugin's descriptor and with a processor the
// service entry that names it. Under 1 KiB.
func javaJAR(major uint16, prefix string, processors ...string) []byte {
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	entries := [][2]string{
		{"module-info.class", string(classFile(53))},
		{"META-INF/versions/17/a/A.class", string(classFile(61))},
		{"a/A.class", string(classFile(major))},
	}
	if prefix != "" {
		entries = append(entries, [2]string{"META-INF/maven/plugin.xml", "<plugin><goalPrefix>" + prefix + "</goalPrefix></plugin>"})
	}
	for _, p := range processors {
		entries = append(entries, [2]string{jar.ProcessorService, p + "\n"})
	}
	for _, e := range entries {
		w, err := z.Create(e[0])
		if err == nil {
			_, err = w.Write([]byte(e[1]))
		}
		if err != nil {
			panic(err)
		}
	}
	if err := z.Close(); err != nil {
		panic(err)
	}
	return b.Bytes()
}

// factsOfVersion is the facts a version's attributes hold.
func factsOfVersion(t *testing.T, r formats.VersionRow) rows.Facts {
	t.Helper()
	var fx rows.Facts
	if err := json.Unmarshal(r.Attributes, &fx); err != nil {
		t.Fatalf("the attributes of %s: %v", r.Version, err)
	}
	return fx
}

// TestR_MVN_023_TheMainJARsClassesDeclareTheJavaItNeeds: a version's main JAR declares the Java line of its classes, before or after
// its POM, in the attributes and in the facts the runtime's extractor reads; a classified JAR declares nothing, and a snapshot's newer
// build replaces the older one's line. Unit through the deploy route, milliseconds; JARs under 1 KiB.
func TestR_MVN_023_TheMainJARsClassesDeclareTheJavaItNeeds(t *testing.T) {
	h := newHost()
	dir := folderOf("org.acme", "lib", "1.0") + "/lib-1.0"
	mustPut(t, h, dir+".jar", javaJAR(61, ""), 201, "")
	mustPut(t, h, dir+".pom", pomOf("org.acme", "lib", "1.0"), 201, "")
	mustPut(t, h, dir+"-sources.jar", javaJAR(65, ""), 201, "")
	r := versionRow(t, h, "1.0")
	if fx := factsOfVersion(t, r); fx.Java != "17" || fx.Name != "lib" {
		t.Fatalf("the facts of 1.0 = %+v, want java 17 beside the POM's name", fx)
	}
	if got := string(twinOf(h).facts[int64(r.ID)]); !strings.Contains(got, `"java":"17"`) || !strings.Contains(got, `"artifactId":"slf4j-api"`) {
		t.Fatalf("the facts the extractors read = %s, want java 17 and the POM's dependency", got)
	}

	snap := folderOf("org.acme", "lib", "4.3-SNAPSHOT") + "/lib-4.3-"
	mustPut(t, h, snap+"20261213.101500-1.pom", pomOf("org.acme", "lib", "4.3-SNAPSHOT"), 201, "")
	mustPut(t, h, snap+"20261213.101500-1.jar", javaJAR(52, ""), 201, "")
	if fx := factsOfVersion(t, versionRow(t, h, "4.3-SNAPSHOT")); fx.Java != "8" {
		t.Fatalf("build 1's java = %q, want 8", fx.Java)
	}
	mustPut(t, h, snap+"20261213.111500-2.jar", javaJAR(65, ""), 201, "")
	if fx := factsOfVersion(t, versionRow(t, h, "4.3-SNAPSHOT")); fx.Java != "21" {
		t.Fatalf("build 2's java = %q, want 21", fx.Java)
	}
}

// TestR_MVN_023_AnOlderBuildsJavaDoesNotReplaceANewerOnes: the merge of a JAR's facts takes the line of the newest build that has one,
// and keeps the plugin's prefix beside it. Unit of the pure merge, microseconds.
func TestR_MVN_023_AnOlderBuildsJavaDoesNotReplaceANewerOnes(t *testing.T) {
	held, _, err := withJAR(nil, &jarFacts{java: "17", prefix: "acme", build: 2})
	if err != nil {
		t.Fatal(err)
	}
	if _, changed, err := withJAR(held, &jarFacts{java: "8", build: 1}); err != nil || changed {
		t.Fatalf("build 1's java replaced build 2's (%v %v)", changed, err)
	}
	next, changed, err := withJAR(held, &jarFacts{java: "21", build: 3})
	if err != nil || !changed || !strings.Contains(string(next), `"java":"21"`) || !strings.Contains(string(next), `"goalPrefix":"acme"`) {
		t.Fatalf("build 3's facts = %s %v %v, want java 21 and the prefix kept", next, changed, err)
	}
}

// TestR_MVN_023_ARemoteReadsJavaFromAFetchedMainJAR: a remote's fetched main JAR declares its line as a deployed one does, before its
// POM is fetched. Unit through the fill, milliseconds; one JAR under 1 KiB.
func TestR_MVN_023_ARemoteReadsJavaFromAFetchedMainJAR(t *testing.T) {
	h := remoteHost(kitRemote("1.0"))
	fill(t, h, kitFile("1.0", "jar"), javaJAR(55, ""))
	vs, _, err := h.Packages().Versions(context.Background(), h.Ref(), "org.acme:kit")
	if err != nil || len(vs) != 1 {
		t.Fatalf("the versions of org.acme:kit = %v %v, want 1.0", vs, err)
	}
	if fx := factsOfVersion(t, vs[0]); fx.Java != "11" {
		t.Fatalf("the fetched JAR's java = %q, want 11", fx.Java)
	}
	if got := string(twinOf(h).facts[int64(vs[0].ID)]); !strings.Contains(got, `"java":"11"`) {
		t.Fatalf("the facts the extractors read = %s, want java 11", got)
	}
}

// TestR_MVN_023_AVersionSaysWhichAnnotationProcessorsItsMainJARNames: the page of a version names the annotation processors of its main JAR,
// read from its content, before or after its POM; a classified JAR's are not the version's, and a snapshot's are those of its newest build,
// one that names none included, in whichever order the builds arrive. Unit through the deploy route, milliseconds; JARs under 1 KiB.
func TestR_MVN_023_AVersionSaysWhichAnnotationProcessorsItsMainJARNames(t *testing.T) {
	h := newHost()
	says := func(version string, want ...string) {
		t.Helper()
		d := describe(t, h, versionRow(t, h, version), formats.ViewDetails)
		var got []string
		for _, r := range d.Runs {
			if r.Kind != formats.RunAnnotationProcessor {
				t.Fatalf("%s runs %+v", version, d.Runs)
			}
			got = r.Names
		}
		if !slices.Equal(got, want) || slices.Contains(d.ContentMetadata, formats.ContentRuns) != (len(want) > 0) {
			t.Fatalf("%s runs %+v, content metadata %v, want the processors %v", version, d.Runs, d.ContentMetadata, want)
		}
	}
	dir := folderOf("org.acme", "lib", "1.0") + "/lib-1.0"
	mustPut(t, h, dir+".jar", javaJAR(61, "", "org.acme.A"), 201, "")
	mustPut(t, h, dir+".pom", pomOf("org.acme", "lib", "1.0"), 201, "")
	mustPut(t, h, dir+"-tests.jar", javaJAR(61, "", "org.acme.T"), 201, "")
	says("1.0", "org.acme.A")

	snap := folderOf("org.acme", "lib", "4.3-SNAPSHOT") + "/lib-4.3-"
	mustPut(t, h, snap+"20261213.101500-1.pom", pomOf("org.acme", "lib", "4.3-SNAPSHOT"), 201, "")
	mustPut(t, h, snap+"20261213.111500-2.jar", javaJAR(61, "", "org.acme.B"), 201, "")
	mustPut(t, h, snap+"20261213.101500-1.jar", javaJAR(61, "", "org.acme.A"), 201, "")
	says("4.3-SNAPSHOT", "org.acme.B")
	mustPut(t, h, snap+"20261213.121500-3.jar", javaJAR(61, ""), 201, "")
	says("4.3-SNAPSHOT")
	mustPut(t, h, snap+"20261213.111500-2.jar", javaJAR(61, "", "org.acme.B"), 200, "")
	says("4.3-SNAPSHOT")
}

// TestR_MVN_023_ACopysAnnotationProcessorsAreItsNewestBuilds: the facts of a version files are copied to take the processors of the source's
// JAR where its build is not older, and keep their own where it is or where the source's POM alone leads. Unit of the pure merge, microseconds.
func TestR_MVN_023_ACopysAnnotationProcessorsAreItsNewestBuilds(t *testing.T) {
	const held = `{"java":"17","javaBuild":2,"processors":["a.Held"],"processorsBuild":2}`
	for name, c := range map[string]struct {
		src, want string
		pom       bool
	}{
		"an older build":          {`{"java":"17","javaBuild":1,"processors":["a.Src"],"processorsBuild":1}`, `"processors":["a.Held"],"processorsBuild":2`, false},
		"a newer one":             {`{"java":"17","javaBuild":3,"processors":["a.Src"],"processorsBuild":3}`, `"processors":["a.Src"],"processorsBuild":3`, false},
		"a newer one names none":  {`{"java":"17","javaBuild":3}`, ``, false},
		"a POM that leads, alone": {`{"name":"lib"}`, `"processors":["a.Held"],"processorsBuild":2`, true},
	} {
		next, changed, err := mergedFacts([]byte(held), []byte(c.src), c.pom)
		if err != nil {
			t.Fatal(err)
		}
		if !changed {
			next = []byte(held)
		}
		if got := string(next); !strings.Contains(got, c.want) || c.want == "" && strings.Contains(got, "processors") {
			t.Errorf("%s: %s, want %q", name, got, c.want)
		}
	}
}

// viewPOM is a POM with what the version screen shows: a description, a licence, an SCM, a parent and dependencies of four scopes.
const viewPOM = `<?xml version="1.0" encoding="UTF-8"?>
<project xmlns="http://maven.apache.org/POM/4.0.0">
  <modelVersion>4.0.0</modelVersion>
  <parent><groupId>org.acme</groupId><artifactId>parent</artifactId><version>3</version><relativePath/></parent>
  <artifactId>lib</artifactId>
  <version>VERSION</version>
  <name>Acme Lib</name>
  <description>Reads Acme files</description>
  <url>https://acme.example/lib</url>
  <licenses><license><name>Apache-2.0</name><url>https://www.apache.org/licenses/LICENSE-2.0</url></license></licenses>
  <scm><url>https://git.acme.example/lib</url></scm>
  <properties><junit.version>5.13.4</junit.version></properties>
  <dependencies>
    <dependency><groupId>org.junit</groupId><artifactId>junit-bom</artifactId><version>${junit.version}</version><scope>test</scope></dependency>
    <dependency><groupId>org.slf4j</groupId><artifactId>slf4j-api</artifactId><version>[2.0,3.0)</version></dependency>
    <dependency><groupId>jakarta.servlet</groupId><artifactId>jakarta.servlet-api</artifactId><version>6.1.0</version><scope>provided</scope><optional>true</optional></dependency>
    <dependency><groupId>org.acme</groupId><artifactId>native</artifactId><version>1.0</version><classifier>linux</classifier><scope>runtime</scope></dependency>
  </dependencies>
</project>
`

// describe is the details of one version of org.acme:lib as the screens read them.
func describe(t *testing.T, h formats.DataPorts, r formats.VersionRow, want formats.ViewFields) formats.ViewData {
	t.Helper()
	out, err := New().View().Describe(context.Background(), h,
		[]formats.ViewVersion{{ID: r.ID, Package: "org.acme:lib", Version: r.Version}}, want, nil)
	if err != nil {
		t.Fatal(err)
	}
	return out[r.ID]
}

// metadataJSON is a member of the metadata as JSON.
func metadataJSON(t *testing.T, d formats.ViewData, member string) string {
	t.Helper()
	b, err := json.Marshal(d.Metadata[member])
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// TestR_MVN_021_AVersionIsDescribedByItsPOMItsFilesAndItsDependenciesByScope: the summary is the POM's description; the details name
// its licences and hold the POM's facts, the dependencies grouped by scope in Maven's order, the files with the POM first, the main
// artifact, then the classified ones, each beside its `.asc`, a snapshot's newest build per kind, and java and plugin as content of the
// main JAR's path. Unit through the deploy route and the view, milliseconds; a POM of 1.4 KiB and files under 1 KiB.
func TestR_MVN_021_AVersionIsDescribedByItsPOMItsFilesAndItsDependenciesByScope(t *testing.T) {
	h := newHost()
	dir := folderOf("org.acme", "lib", "1.0") + "/lib-1.0"
	main := javaJAR(61, "acme")
	mustPut(t, h, dir+".pom", []byte(strings.Replace(viewPOM, "VERSION", "1.0", 1)), 201, "")
	mustPut(t, h, dir+".jar", main, 201, "")
	mustPut(t, h, dir+".jar.asc", detachSign(t, main), 201, "")
	mustPut(t, h, dir+"-sources.jar", jarOf("sources"), 201, "")
	r := versionRow(t, h, "1.0")

	if d := describe(t, h, r, formats.ViewSummary); d.Description != "Reads Acme files" || d.Metadata != nil {
		t.Fatalf("the summary = %+v, want the description alone", d)
	}
	d := describe(t, h, r, formats.ViewSummary|formats.ViewDetails)
	if !slices.Equal(d.Licenses, []string{"Apache-2.0"}) || d.Metadata[memberKind] != kindArtifact {
		t.Fatalf("the licences %v and kind %v", d.Licenses, d.Metadata[memberKind])
	}
	for member, want := range map[string]string{
		memberPOM: `{"packaging":"jar","name":"Acme Lib","url":"https://acme.example/lib","parent":{"groupId":"org.acme","artifactId":"parent","version":"3"},` +
			`"scm":{"url":"https://git.acme.example/lib"}}`,
		memberDependencies: `[{"scope":"compile","dependencies":[{"groupId":"org.slf4j","artifactId":"slf4j-api","version":"[2.0,3.0)"}]},` +
			`{"scope":"provided","dependencies":[{"groupId":"jakarta.servlet","artifactId":"jakarta.servlet-api","version":"6.1.0","optional":true}]},` +
			`{"scope":"runtime","dependencies":[{"groupId":"org.acme","artifactId":"native","version":"1.0","classifier":"linux"}]},` +
			`{"scope":"test","dependencies":[{"groupId":"org.junit","artifactId":"junit-bom","version":"5.13.4"}]}]`,
		memberFiles: `[{"path":"` + dir + `.pom","extension":"pom","size":0},` +
			`{"path":"` + dir + `.jar","extension":"jar","size":0,"signature":"` + dir + `.jar.asc"},` +
			`{"path":"` + dir + `-sources.jar","classifier":"sources","extension":"jar","size":0}]`,
		memberJava:   `"17"`,
		memberPlugin: `{"goalPrefix":"acme"}`,
	} {
		if got := metadataJSON(t, d, member); got != want {
			t.Errorf("member %s =\n%s\nwant\n%s", member, got, want)
		}
	}
	if !slices.Equal(d.ContentMetadata, []string{memberJava, memberPlugin}) || !slices.Equal(d.ContentPaths, []string{dir + ".jar"}) {
		t.Fatalf("content metadata %v of %v, want java and plugin of the main JAR", d.ContentMetadata, d.ContentPaths)
	}

	snap := folderOf("org.acme", "lib", "4.3-SNAPSHOT") + "/lib-4.3-"
	for _, b := range []string{"20261213.101500-1", "20261213.111500-2"} {
		mustPut(t, h, snap+b+".pom", []byte(strings.Replace(viewPOM, "VERSION", "4.3-SNAPSHOT", 1)), 201, "")
	}
	mustPut(t, h, snap+"20261213.101500-1.jar", jarOf("build 1"), 201, "")
	files := metadataJSON(t, describe(t, h, versionRow(t, h, "4.3-SNAPSHOT"), formats.ViewDetails), memberFiles)
	want := `[{"path":"` + snap + `20261213.111500-2.pom","extension":"pom","size":0,"build":"20261213.111500-2"},` +
		`{"path":"` + snap + `20261213.101500-1.jar","extension":"jar","size":0,"build":"20261213.101500-1"}]`
	if files != want {
		t.Fatalf("the snapshot's files =\n%s\nwant\n%s", files, want)
	}
}

// TestR_MVN_009_ASnapshotVersionListsItsEarlierBuildsNewestFirst: a snapshot version's details list its live builds below the newest,
// newest first, each named by its stamp, with their count; a build whose files are removed leaves the list, and a release and a snapshot
// version of one build list none. Unit through the deploy route and the view, milliseconds; POMs of a few hundred bytes.
func TestR_MVN_009_ASnapshotVersionListsItsEarlierBuildsNewestFirst(t *testing.T) {
	h := newHost()
	snap := folderOf("org.acme", "lib", "4.3-SNAPSHOT") + "/lib-4.3-"
	pom := []byte(strings.Replace(viewPOM, "VERSION", "4.3-SNAPSHOT", 1))
	mustPut(t, h, snap+"20261213.101500-1.pom", pom, 201, "")
	if d := describe(t, h, versionRow(t, h, "4.3-SNAPSHOT"), formats.ViewDetails); d.Metadata[memberEarlier] != nil {
		t.Fatalf("a snapshot version of one build lists %s", metadataJSON(t, d, memberEarlier))
	}
	for _, b := range []string{"20261213.111500-2", "20261213.121500-3"} {
		mustPut(t, h, snap+b+".pom", pom, 201, "")
	}
	d := describe(t, h, versionRow(t, h, "4.3-SNAPSHOT"), formats.ViewDetails)
	want := `[{"build":"20261213.111500-2","number":2,"builtAt":"2026-12-13T11:15:00Z","storedAt":"0001-01-01T00:00:00Z","size":0},` +
		`{"build":"20261213.101500-1","number":1,"builtAt":"2026-12-13T10:15:00Z","storedAt":"0001-01-01T00:00:00Z","size":0}]`
	if got := metadataJSON(t, d, memberEarlier); got != want || d.Metadata[memberEarlierCount] != 2 {
		t.Fatalf("the earlier builds =\n%s (%v)\nwant\n%s (2)", got, d.Metadata[memberEarlierCount], want)
	}
	if err := h.Remove(context.Background(), nil, "delete", snap+"20261213.111500-2.pom"); err != nil {
		t.Fatal(err)
	}
	d = describe(t, h, versionRow(t, h, "4.3-SNAPSHOT"), formats.ViewDetails)
	if got := metadataJSON(t, d, memberEarlier); !strings.Contains(got, `"number":1`) || strings.Contains(got, `"number":2`) || d.Metadata[memberEarlierCount] != 1 {
		t.Fatalf("after build 2's removal the earlier builds = %s (%v), want build 1", got, d.Metadata[memberEarlierCount])
	}
	mustPut(t, h, folderOf("org.acme", "lib", "1.0")+"/lib-1.0.pom", []byte(strings.Replace(viewPOM, "VERSION", "1.0", 1)), 201, "")
	if d := describe(t, h, versionRow(t, h, "1.0"), formats.ViewDetails); d.Metadata[memberEarlier] != nil {
		t.Fatalf("a release lists earlier builds %s", metadataJSON(t, d, memberEarlier))
	}
}

// TestR_MVN_021_AVersionIsFoundByItsDescription: the text of a search finds the versions whose POM's description holds it, in any
// case; keywords find nothing. Unit through the view, milliseconds.
func TestR_MVN_021_AVersionIsFoundByItsDescription(t *testing.T) {
	h := newHost()
	mustPut(t, h, folderOf("org.acme", "lib", "1.0")+"/lib-1.0.pom", []byte(strings.Replace(viewPOM, "VERSION", "1.0", 1)), 201, "")
	v := New().View()
	got, err := v.Find(context.Background(), h, formats.ViewFind{Text: "acme FILES"}, 10)
	if err != nil || len(got) != 1 || got[0] != versionRow(t, h, "1.0").ID {
		t.Fatalf("Find = %v %v, want 1.0", got, err)
	}
	if got, err := v.Find(context.Background(), h, formats.ViewFind{Keyword: "acme"}, 10); err != nil || len(got) != 0 {
		t.Fatalf("Find by keyword = %v %v, want none", got, err)
	}
}

// TestR_MVN_009_AnOutsideCallersEarlierBuildsNameNoUploader: beside the earlier builds with who stored each, the view gives the same list
// without the uploaders for a caller who is not told who uploaded (R-API-058). Unit, microseconds.
func TestR_MVN_009_AnOutsideCallersEarlierBuildsNameNoUploader(t *testing.T) {
	d := formats.ViewData{Metadata: map[string]any{}}
	earlierBuilds(&d, rows.ViewVersion{EarlierBuildCount: 1, EarlierBuilds: []rows.ViewBuild{{Number: 2, Size: 12, Uploader: "user:priya"}}})
	inside, outside := d.Metadata[memberEarlier].([]buildView), d.OutsideMetadata[memberEarlier].([]buildView)
	if len(inside) != 1 || inside[0].Uploader != "user:priya" || len(d.OutsideMetadata) != 1 {
		t.Fatalf("inside %+v, outside %+v", inside, d.OutsideMetadata)
	}
	inside[0].Uploader = ""
	if !slices.Equal(inside, outside) {
		t.Errorf("outside %+v, want %+v", outside, inside)
	}
}
