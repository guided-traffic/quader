package pypi

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"maps"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/pypi/index"
	"github.com/guided-traffic/quader/internal/formats/pypi/rows"
)

// The kit's fixtures of the remote class (R-PYPI-013 to R-PYPI-015): check 4 over a project page in pypi.org's two forms, whose files
// live on files.pythonhosted.org; check 22 over the lookup of a project's page; checks 23, 24 and 28 over six with the versions 1.16
// (Kept) and 1.17 (Refused), a wheel with its announced core metadata and an sdist each, of a few hundred bytes.

const (
	upstreamIndex = "https://pypi.org/simple/"
	upstreamFiles = "https://files.pythonhosted.org/packages/"
)

// upstreamFile is one file of an upstream's page; metadata is a wheel's core metadata the page announces, nil for none.
type upstreamFile struct {
	name     string
	body     []byte
	metadata []byte
}

// upstreamURL is a file's address on the files host, under a path of its digest as pypi.org gives it.
func upstreamURL(f upstreamFile) string {
	sum := sha256.Sum256(f.body)
	h := hex.EncodeToString(sum[:])
	return upstreamFiles + h[:2] + "/" + h[2:4] + "/" + h[4:] + "/" + f.name
}

// upstreamJSONPage is a project page in PEP 691's JSON as pypi.org serves it: absolute addresses, the digest, size, upload time.
func upstreamJSONPage(project string, files ...upstreamFile) []byte {
	type file struct {
		Filename     string            `json:"filename"`
		URL          string            `json:"url"`
		Hashes       map[string]string `json:"hashes"`
		Size         int               `json:"size"`
		UploadTime   string            `json:"upload-time"`
		Yanked       bool              `json:"yanked"`
		CoreMetadata any               `json:"core-metadata"`
	}
	doc := struct {
		Meta     map[string]string `json:"meta"`
		Name     string            `json:"name"`
		Files    []file            `json:"files"`
		Versions []string          `json:"versions"`
	}{Meta: map[string]string{"api-version": "1.4"}, Name: project, Files: []file{}, Versions: []string{}}
	for _, f := range files {
		sum := sha256.Sum256(f.body)
		var core any = false
		if f.metadata != nil {
			ms := sha256.Sum256(f.metadata)
			core = map[string]string{"sha256": hex.EncodeToString(ms[:])}
		}
		doc.Files = append(doc.Files, file{
			Filename: f.name, URL: upstreamURL(f), Hashes: map[string]string{"sha256": hex.EncodeToString(sum[:])}, Size: len(f.body),
			UploadTime: "2026-10-01T10:00:00.000000Z", CoreMetadata: core,
		})
		if v := canonicalOf(project, f.name); v != "" && !contains(doc.Versions, v) {
			doc.Versions = append(doc.Versions, v)
		}
	}
	b, err := json.Marshal(doc)
	if err != nil {
		panic(err)
	}
	return b
}

// upstreamHTMLPage is a project page in PEP 503's HTML as pypi.org serves it: absolute addresses with the digest in the fragment.
func upstreamHTMLPage(project string, files ...upstreamFile) []byte {
	var b strings.Builder
	b.WriteString("<!DOCTYPE html>\n<html>\n  <head>\n    <meta name=\"pypi:repository-version\" content=\"1.4\">\n    <title>Links for " + project + "</title>\n  </head>\n  <body>\n")
	for _, f := range files {
		sum := sha256.Sum256(f.body)
		fmt.Fprintf(&b, "    <a href=\"%s#sha256=%s\" >%s</a><br />\n", upstreamURL(f), hex.EncodeToString(sum[:]), f.name)
	}
	b.WriteString("  </body>\n</html>\n")
	return []byte(b.String())
}

func contains(s []string, v string) bool {
	for _, e := range s {
		if e == v {
			return true
		}
	}
	return false
}

// pageLinks are the addresses a page names, in either form.
func pageLinks(doc []byte) []string {
	pg, _, err := index.Parse(doc)
	if err != nil {
		return nil
	}
	out := make([]string, 0, len(pg.Files))
	for _, f := range pg.Files {
		out = append(out, f.URL)
	}
	return out
}

// remoteSixFiles are six's files of the remote fixtures: a wheel with its core metadata and an sdist of each version.
func remoteSixFiles(versions ...string) []upstreamFile {
	var out []upstreamFile
	for _, v := range versions {
		out = append(out,
			upstreamFile{name: "six-" + v + "-py3-none-any.whl", body: wheelOf("six", v, "remote "+v), metadata: []byte(meta("six", v))},
			upstreamFile{name: "six-" + v + ".tar.gz", body: sdistOf("six", v, "remote "+v)},
		)
	}
	return out
}

// remoteFixture is check 4's: the page of six in JSON and of seven in HTML, both naming their files on files.pythonhosted.org.
func remoteFixture() *formattest.RemoteFixture {
	six := remoteSixFiles("1.16", "1.17")
	seven := []upstreamFile{{name: "seven-1.0.tar.gz", body: sdistOf("seven", "1.0", "remote")}}
	return &formattest.RemoteFixture{
		// The origin the pages' links name: pypi.org's pages link to its files host, and no address of it may be left.
		Upstream: "https://files.pythonhosted.org",
		Docs: []formattest.RemoteDoc{
			{Name: "a project page in JSON", Path: dirSimple + "/six", Request: "simple/six/", Body: upstreamJSONPage("six", six...)},
			{Name: "a project page in HTML", Path: dirSimple + "/seven", Request: "simple/seven/", Body: upstreamHTMLPage("seven", seven...)},
		},
		DownloadLinks: pageLinks,
	}
}

// remoteUpstream is a fake upstream over six's page, files and core metadata of the versions.
func remoteUpstream(versions ...string) *formattest.MemRemote {
	files := remoteSixFiles(versions...)
	m := &formattest.MemRemote{Docs: map[string][]byte{dirSimple + "/six": upstreamJSONPage("six", files...)}, Artifacts: map[string][]byte{}}
	for _, f := range files {
		m.Artifacts[FilePath("six", f.name)] = f.body
		if f.metadata != nil {
			m.Artifacts[MetadataPath("six", f.name)] = f.metadata
		}
	}
	return m
}

// remoteDelivery is the fixture of checks 23, 24 and 28: six 1.16 (Kept) and 1.17 (Refused).
func remoteDelivery() *formattest.DeliveryFixture {
	all := remoteUpstream("1.16", "1.17")
	return &formattest.DeliveryFixture{
		Remote: func() *formattest.MemRemote {
			return &formattest.MemRemote{Docs: maps.Clone(all.Docs), Artifacts: maps.Clone(all.Artifacts)}
		},
		Upstream: upstreamIndex,
		Package:  "six", Refused: "1.17", Kept: "1.16",
		Documents:    []string{"simple/six/"},
		Artifact:     "packages/six/six-1.17-py3-none-any.whl",
		KeptArtifact: "packages/six/six-1.16-py3-none-any.whl",
		// Check 24 (Q-REPO-494): the upstream dropped 1.17, whose wheel the remote cached; the page lists it still.
		Held: &formattest.HeldFixture{
			Dropped: func() *formattest.MemRemote {
				m := remoteUpstream("1.16")
				maps.Copy(m.Artifacts, all.Artifacts)
				return m
			},
			Hold: func(h *formattest.Host) error {
				tw, ok := h.FormatData(ID).(*twin)
				if !ok {
					return fmt.Errorf("the host's PyPI data port is %T, no twin", h.FormatData(ID))
				}
				name := "six-1.17-py3-none-any.whl"
				b := all.Artifacts[FilePath("six", name)]
				return tw.PutFile(context.Background(), nil, rows.File{
					RepoID: h.Ref().ID, Project: "six", Filename: name, Version: "1.17", Kind: rows.KindWheel, SHA256: sha256.Sum256(b),
					Size: int64(len(b)), State: rows.StateLive, UploadedAt: time.Date(2026, 10, 1, 10, 0, 0, 0, time.UTC),
				})
			},
			Lists: []string{"simple/six/"},
		},
	}
}

// remoteProbes are check 28's requests that name the Refused version besides Delivery.Artifact: its sdist.
func remoteProbes() []string { return []string{"packages/six/six-1.17.tar.gz"} }

// catalogueFixture is check 22's: pypi.org's page of six with two versions, read by the exact name.
func catalogueFixture() *formattest.CatalogueFixture {
	return &formattest.CatalogueFixture{Cases: []formattest.CatalogueCase{{
		Name: "pypi.org", Base: upstreamIndex, Limit: 1, Package: "six", Absent: "absent", Malformed: "six/1.17.0",
		Documents: map[string][]byte{dirSimple + "/six": upstreamJSONPage("six", remoteSixFiles("1.16", "1.17")...)},
	}}}
}
