//go:build integration

package deblocal

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/packages/view"
	"github.com/guided-traffic/quader/test/debstub/debgen"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

const docsCopyright = "Format: https://www.debian.org/doc/packaging-manuals/copyright-format/1.0/\n\nFiles: *\nCopyright: 2026 Quader\n" +
	"License: Apache-2.0\n\nLicense: Apache-2.0\n The text.\n"

// TestR_DEB_038_039_AnUploadedPackageShowsWhatItTellsAboutItself: the version of an uploaded package answers its relations parsed and
// its long description in paragraphs (R-DEB-038); the job the upload queued reads the data archive, so the contents operation answers
// the changelog, the copyright with its licence (which is the version's licence too) and the file list, filtered (R-DEB-039). The
// changelog and the copyright are wiki content: a reader of the artifacts who may not read the wiki gets the file list and the maintainer
// scripts (R-DEB-3980) without them. A name the package provides finds it, and the source package lists its binaries. A file whose data archive the
// reader refuses is stored, served and listed, and its contents say why to who reads the configuration only.
func TestR_DEB_038_039_AnUploadedPackageShowsWhatItTellsAboutItself(t *testing.T) {
	e := newEnvOpts(t, envOpts{seed: func(e *env) {
		e.st.Exec(`UPDATE project SET visibility = 'internal' WHERE key = $1`, project)
		e.st.Exec(`UPDATE repositories SET visibility_artifacts = 'internal', visibility_wiki = 'private' WHERE key = $1`, repo)
	}})
	body := build(t, "quader-docs", "1.2.0-1", func(s *debgen.Spec) {
		s.Source = "quader-suite"
		s.Depends = "libc6 (>= 2.34), python3:any | python3-minimal"
		s.Provides = "quader-doc-reader"
		s.LongDescription = []string{"The first paragraph.", "", "A list:", " * one", " * two"}
		s.Changelog = "quader-docs (1.2.0-1) unstable; urgency=medium\n\n  * Read the data archive.\n\n -- Q <q@example.org>  Thu, 01 Jan 2026 00:00:00 +0000\n"
		s.Copyright = docsCopyright
		s.Files = []string{"/usr/share/quader-docs/a.txt", "/usr/share/quader-docs/b.txt"}
		s.Scripts = []debgen.Script{{Name: "prerm", Text: "#!/bin/sh\n"}, {Name: "postinst", Text: "#!/bin/sh\necho \u202eready\n"}}
	})
	e.mustUpload(e.tokA, "quader-docs_1.2.0-1_amd64.deb", body, http.StatusCreated, []string{"stable"}, "main")
	// A package whose data archive is no tar: stored and listed, its contents refused.
	broken := brokenData(t, "quader-broken", "1.0")
	e.mustUpload(e.tokA, "quader-broken_1.0_amd64.deb", broken, http.StatusCreated, []string{"stable"}, "main")

	id := view.ID("deb", "quader-docs")
	// The management API's requests go to a replica of the role api, which serves no package protocol and builds no format host
	// (R-ARCH-001, Q-ARCH-1070).
	apiRep := e.st.Start(t, testenv.ReplicaOptions{Name: "api-a", Role: "api"})
	ver := e.st.Do(apiRep, "GET", "/api/v1/packages/"+url.PathEscape(id)+"/versions/1.2.0-1", e.tokA, nil)
	if ver.Status != http.StatusOK {
		t.Fatalf("the version: %d %s", ver.Status, ver.Body)
	}
	md, _ := ver.JSON(t)["metadata"].(map[string]any)
	rel, _ := md["relations"].(map[string]any)
	depends, _ := rel["depends"].([]any)
	if len(depends) != 2 || !strings.Contains(jsonOf(t, depends[1]), `{"arch":"any","name":"python3"}`) ||
		!strings.Contains(jsonOf(t, depends[1]), `{"name":"python3-minimal"}`) {
		t.Errorf("depends %s", jsonOf(t, rel["depends"]))
	}
	if long := jsonOf(t, md["longDescription"]); !strings.Contains(long, `"verbatim":true`) || !strings.Contains(long, "The first paragraph.") {
		t.Errorf("longDescription %s", long)
	}
	// Who uses what (api-and-ui.md R-API-086, Q-API-457): a package that depends on a name quader-docs provides uses quader-docs, held
	// without a range by a name provided without a version (Q-API-490); the upload of quader-docs uses python3 (its qualifier ":any"
	// dropped) or python3-minimal, which the list filtered by dependsOn shows (no version of python3 is held, so none has a page).
	viewer := build(t, "quader-viewer", "1.0", func(s *debgen.Spec) { s.Depends = "quader-doc-reader" })
	e.mustUpload(e.tokA, "quader-viewer_1.0_amd64.deb", viewer, http.StatusCreated, []string{"stable"}, "main")
	// Each member on its own: the answer carries more members (the malware state since W-36's P3) between them.
	users := e.st.Do(apiRep, "GET", "/api/v1/packages/"+url.PathEscape(id)+"/versions/1.2.0-1/dependents", e.tokA, nil)
	for _, w := range []string{`"key":"quader-viewer"`, `"name":"quader-viewer","packageId":"` + view.ID("deb", "quader-viewer") +
		`","relations":[{"holds":"yes","kind":"Depends","range":"","via":"quader-doc-reader"}],"version":"1.0"}`} {
		if users.Status != http.StatusOK || !strings.Contains(string(users.Body), w) {
			t.Errorf("the users of quader-docs: %d %s", users.Status, users.Body)
		}
	}
	if a := e.st.Do(apiRep, "GET", "/api/v1/packages?format=deb&dependsOn=python3", e.tokA, nil); a.Status != http.StatusOK ||
		!strings.Contains(string(a.Body), `"name":"quader-docs"`) {
		t.Errorf("the list filtered by dependsOn=python3: %d %s", a.Status, a.Body)
	}
	if a := e.st.Do(apiRep, "GET", "/api/v1/packages?format=deb&dependsOn=quader-docs", e.tokA, nil); a.Status != http.StatusOK ||
		!strings.Contains(string(a.Body), `"name":"quader-viewer"`) || strings.Contains(string(a.Body), `"name":"quader-docs"`) {
		t.Errorf("the list filtered by dependsOn=quader-docs: %d %s", a.Status, a.Body)
	}

	path := "/api/v1/packages/" + url.PathEscape(id) + "/versions/1.2.0-1/contents"
	var c map[string]any
	eventually(t, 60*time.Second, "the data archive read", func() bool {
		a := e.st.Do(apiRep, "GET", path, e.tokA, nil)
		if a.Status != http.StatusOK {
			t.Fatalf("contents: %d %s", a.Status, a.Body)
		}
		c = a.JSON(t)
		return c["state"] == "available"
	})
	if !strings.Contains(jsonOf(t, c["changelog"]), "Read the data archive.") || !strings.Contains(jsonOf(t, c["copyright"]), `"licenses":["Apache-2.0"]`) {
		t.Errorf("changelog %s, copyright %s", jsonOf(t, c["changelog"]), jsonOf(t, c["copyright"]))
	}
	files, _ := c["files"].(map[string]any)
	if files["total"] != float64(5) || !strings.Contains(jsonOf(t, files["items"]), `"path":"/usr/bin/quader-docs"`) {
		t.Errorf("files %s", jsonOf(t, files))
	}
	filtered := e.st.Do(apiRep, "GET", path+"?q=B.TXT&limit=1", e.tokA, nil).JSON(t)
	if ff, _ := filtered["files"].(map[string]any); ff["matched"] != float64(1) || !strings.Contains(jsonOf(t, ff["items"]), "b.txt") {
		t.Errorf("filtered %s", jsonOf(t, filtered["files"]))
	}
	if lic := e.st.Do(apiRep, "GET", "/api/v1/packages/"+url.PathEscape(id)+"/versions/1.2.0-1", e.tokA, nil).JSON(t)["licenses"]; jsonOf(t, lic) != `["Apache-2.0"]` {
		t.Errorf("the version's licences %v", lic)
	}

	// The maintainer scripts of the control archive, in the order a page names them (R-DEB-3980): the text in the scripts' own answer, the names in the
	// version's metadata and in what it runs (R-UI-221); a package without one says so in all three.
	scriptsOf := func(token, pkg, version string) string {
		a := e.st.Do(apiRep, "GET", "/api/v1/packages/"+url.PathEscape(view.ID("deb", pkg))+"/versions/"+version+"/scripts", token, nil).JSON(t)
		return jsonOf(t, map[string]any{"items": a["items"], "state": a["state"]})
	}
	scripts := `{"items":[{"bidi":1,"controls":0,"interpreter":"","kind":"text","lines":2,"name":"postinst","size":24,"text":"#!/bin/sh\necho ready\n"},` +
		`{"bidi":0,"controls":0,"interpreter":"","kind":"text","lines":1,"name":"prerm","size":10,"text":"#!/bin/sh\n"}],"state":"read"}`
	if got := scriptsOf(e.tokA, "quader-docs", "1.2.0-1"); got != scripts {
		t.Errorf("the scripts %s, want %s", got, scripts)
	}
	scriptNames := func(pkg, version string) string {
		v := e.st.Do(apiRep, "GET", "/api/v1/packages/"+url.PathEscape(view.ID("deb", pkg))+"/versions/"+version, e.tokA, nil).JSON(t)
		md, _ := v["metadata"].(map[string]any)
		names, want := jsonOf(t, md["maintainerScripts"]), "null"
		switch names {
		case "null":
		case "[]":
			want = "[]"
		default:
			want = `[{"kind":"maintainer-scripts","names":` + names + `}]`
		}
		if runs := jsonOf(t, v["runs"]); runs != want {
			t.Errorf("%s %s runs %s, want %s", pkg, version, runs, want)
		}
		return names
	}
	if got := scriptNames("quader-docs", "1.2.0-1"); got != `["postinst","prerm"]` {
		t.Errorf("the names of the scripts %s", got)
	}
	eventually(t, 60*time.Second, "the package without a script read", func() bool { return scriptNames("quader-viewer", "1.0") == `[]` })

	outsider := e.st.Token(e.st.User("outsider"), scope.Default())
	o := e.st.Do(apiRep, "GET", path, outsider, nil)
	if o.Status != http.StatusOK || strings.Contains(string(o.Body), `"changelog":`) || strings.Contains(string(o.Body), `"copyright":`) ||
		!strings.Contains(string(o.Body), "/usr/bin/quader-docs") || scriptsOf(outsider, "quader-docs", "1.2.0-1") != scripts {
		t.Errorf("a reader without the wiki: %d %s", o.Status, o.Body)
	}

	// Provides makes the name findable, and the source package lists its binaries.
	for _, q := range []string{"q=quader-doc-reader", "keyword=quader-suite"} {
		list := e.st.Do(apiRep, "GET", "/api/v1/packages?format=deb&"+q, e.tokA, nil)
		if !strings.Contains(string(list.Body), `"name":"quader-docs"`) || strings.Contains(string(list.Body), "quader-broken") {
			t.Errorf("%s: %s", q, list.Body)
		}
	}

	brokenPath := "/api/v1/packages/" + url.PathEscape(view.ID("deb", "quader-broken")) + "/versions/1.0/contents"
	eventually(t, 60*time.Second, "the refusal", func() bool {
		return e.st.Do(apiRep, "GET", brokenPath, e.tokA, nil).JSON(t)["state"] == "unavailable"
	})
	if b := e.st.Do(apiRep, "GET", brokenPath, e.tokAdmin, nil).JSON(t); b["reason"] != "invalid_archive" || b["detail"] == nil ||
		!strings.Contains(scriptsOf(e.tokAdmin, "quader-broken", "1.0"), `"name":"postrm"`) || scriptNames("quader-broken", "1.0") != `["postrm"]` {
		t.Errorf("the reason to an administrator: %v", b)
	}
	if b := e.st.Do(apiRep, "GET", brokenPath, e.tokA, nil).JSON(t); b["reason"] != nil {
		t.Errorf("the reason to a writer who does not read the configuration: %v", b)
	}
	if a := e.st.Do(e.r, "GET", "/api/deb/"+project+"/"+repo+"/pool/q/quader-broken/quader-broken_1.0_amd64.deb", e.tokA, nil); a.Status != http.StatusOK {
		t.Errorf("the refused file is served: %d", a.Status)
	}

	// A file without a row of the current reader (its job ended after its attempts, or a raised reader): the task describe reads it
	// without an upload. The run the scheduler queued on the new database (its latest due slot) ends before the rows go, so it cannot
	// read the files again before the read of "pending".
	eventually(t, 60*time.Second, "the scheduler's run of describe to end", func() bool {
		return e.st.Number(`SELECT count(*) FROM job WHERE kind = 'describe' AND state IN ('queued', 'running')`) == 0
	})
	e.st.Exec(`DELETE FROM deb_contents WHERE item_id NOT IN (SELECT item_id FROM deb_binaries WHERE package = 'quader-docs')`)
	// The row of a reader that knew no script: what it kept stays shown, and nothing is said of the scripts, never that there are none.
	e.st.Exec(`DELETE FROM item_scripts`)
	e.st.Exec(`DELETE FROM item_script_reads`)
	e.st.Exec(`UPDATE deb_contents SET reader = 1`)
	const unknown = `{"items":[],"state":"pending"}`
	if a := e.st.Do(apiRep, "GET", path, e.tokA, nil).JSON(t); a["state"] != "available" || scriptsOf(e.tokA, "quader-docs", "1.2.0-1") != unknown || scriptNames("quader-docs", "1.2.0-1") != "null" {
		t.Errorf("with the row of an older reader: %v, scripts %s", a["state"], scriptsOf(e.tokA, "quader-docs", "1.2.0-1"))
	}
	if a := e.st.Do(apiRep, "GET", brokenPath, e.tokA, nil).JSON(t); a["state"] != "pending" || scriptsOf(e.tokA, "quader-broken", "1.0") != unknown {
		t.Errorf("without its row: %v", a)
	}
	// The daily slot can queue a run meanwhile, which answers the operator's with 409; either run reads the files.
	if a := e.st.Do(apiRep, http.MethodPost, "/api/v1/system/tasks/describe/run", e.tokAdmin, nil); a.Status != http.StatusAccepted &&
		a.Status != http.StatusConflict {
		t.Fatalf("run describe: %d %s", a.Status, a.Body)
	}
	// Three files: quader-docs, quader-broken and quader-viewer.
	eventually(t, 60*time.Second, "the files read again", func() bool {
		return e.st.Number(`SELECT count(*) FROM deb_contents JOIN item_script_reads USING (item_id) WHERE reader = 2 AND item_script_reads.state = 'read'`) == 3 && scriptNames("quader-docs", "1.2.0-1") == `["postinst","prerm"]`
	})
}

// TestR_DEB_039_TheTextsAreThoseOfTheFileShown: a version with a file for each of two architectures answers the changelog and the copyright of
// the file it shows, and with texts=false neither, the file list as before. A character that changes the reading direction is left out of a
// text and counted, left out of a path, which the filter finds as it is shown, and left out of a licence, also of the version's.
func TestR_DEB_039_TheTextsAreThoseOfTheFileShown(t *testing.T) {
	e := newEnv(t)
	for _, arch := range []string{"amd64", "arm64"} {
		e.mustUpload(e.tokA, "quader-arches_1.0_"+arch+".deb", build(t, "quader-arches", "1.0", func(s *debgen.Spec) {
			s.Architecture = arch
			s.Changelog = "quader-arches (1.0) unstable; urgency=medium\n\n  * Built \u202efor " + arch + ".\n\n -- Q <q@example.org>  Thu, 01 Jan 2026 00:00:00 +0000\n"
			s.Copyright = strings.Replace(docsCopyright, "License: Apache", "License: \u202eApache", 1) + "\nComment: " + arch + "\n"
			s.Files = []string{"/usr/share/quader-arches/\u202e" + arch + ".txt"}
		}), http.StatusCreated, []string{"stable"}, "main")
	}
	path := "/api/v1/packages/" + url.PathEscape(view.ID("deb", "quader-arches")) + "/versions/1.0/contents"
	read := func(query string) map[string]any {
		a := e.st.Do(e.r, "GET", path+query, e.tokA, nil)
		if a.Status != http.StatusOK {
			t.Fatalf("contents%s: %d %s", query, a.Status, a.Body)
		}
		return a.JSON(t)
	}
	for _, arch := range []string{"amd64", "arm64"} {
		eventually(t, 60*time.Second, "the data archive of "+arch+" read", func() bool { return read("?architecture=" + arch)["state"] == "available" })
		for _, texts := range []string{"", "&texts=true"} {
			c := read("?architecture=" + arch + texts)
			log, _ := c["changelog"].(map[string]any)
			cr, _ := c["copyright"].(map[string]any)
			if text, _ := log["text"].(string); !strings.Contains(text, "  * Built for "+arch+".\n") || log["bidi"] != float64(1) || log["file"] != "changelog.Debian.gz" {
				t.Errorf("%s%s: the changelog %v", arch, texts, log)
			}
			if text, _ := cr["text"].(string); !strings.HasSuffix(text, "\nComment: "+arch+"\n") || cr["bidi"] != float64(1) || jsonOf(t, cr["licenses"]) != `["Apache-2.0"]` {
				t.Errorf("%s%s: the copyright %v", arch, texts, cr)
			}
		}
		c := read("?architecture=" + arch + "&texts=false")
		if c["changelog"] != nil || c["copyright"] != nil || !strings.Contains(jsonOf(t, c["files"]), `"path":"/usr/share/quader-arches/`+arch+`.txt"`) {
			t.Errorf("%s without its texts: %s", arch, jsonOf(t, c))
		}
		found, _ := read("?texts=false&architecture=" + arch + "&q=quader-arches/" + arch)["files"].(map[string]any)
		if found["matched"] != float64(1) || found["kept"] != float64(4) || !strings.Contains(jsonOf(t, found["items"]), `"altered":true`) {
			t.Errorf("%s by the path it shows: %s", arch, jsonOf(t, found))
		}
	}
	v := e.st.Do(e.r, "GET", "/api/v1/packages/"+url.PathEscape(view.ID("deb", "quader-arches"))+"/versions/1.0", e.tokA, nil).JSON(t)
	if got := jsonOf(t, v["licenses"]); got != `["Apache-2.0"]` {
		t.Errorf("the version's licences %s", got)
	}
}

// brokenData is a package file with a postrm whose data archive is gzip but no tar.
func brokenData(t *testing.T, name, version string) []byte {
	t.Helper()
	var gz bytes.Buffer
	w := gzip.NewWriter(&gz)
	_, _ = w.Write([]byte(strings.Repeat("no tar here ", 100)))
	_ = w.Close()
	ctrl, err := debgen.TarGz(map[string][]byte{
		"./control": []byte(debgen.ControlText(debgen.Hello(name, version, "amd64"), 1)), "./postrm": []byte("#!/bin/sh\n"),
	}, []string{"./control", "./postrm"})
	if err != nil {
		t.Fatal(err)
	}
	return arArchive(
		arMember{"debian-binary", []byte("2.0\n")},
		arMember{"control.tar.gz", ctrl},
		arMember{"data.tar.gz", gz.Bytes()},
	)
}

type arMember struct {
	name string
	data []byte
}

// arArchive writes an ar archive with the members in order.
func arArchive(members ...arMember) []byte {
	var b bytes.Buffer
	b.WriteString("!<arch>\n")
	for _, m := range members {
		fmt.Fprintf(&b, "%-16s%-12d%-6d%-6d%-8s%-10d`\n", m.name+"/", 0, 0, 0, "100644", len(m.data))
		b.Write(m.data)
		if len(m.data)%2 == 1 {
			b.WriteByte('\n')
		}
	}
	return b.Bytes()
}

func eventually(t *testing.T, within time.Duration, what string, ok func() bool) {
	t.Helper()
	testenv.WaitFor(t, what, within, ok)
}

func jsonOf(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
