// Package index is the model of the pages of a simple repository index and their two forms (formats/pypi.md R-PYPI-006, R-PYPI-007,
// Q-PYPI-4): the project list `simple/` and a project's page `simple/<project>/`, rendered as PEP 503's HTML with PEP 629's version
// meta element or as PEP 691's JSON with PEP 700's members, at api-version 1.1, and the choice between them by Accept (negotiate.go).
// Every class builds one model (a local repository from its rows, a remote from its stored upstream page, a virtual from the merge) and
// renders it here, so a page has the same bytes whatever host, bound host, virtual repository or Bastion it is read through: a file's
// URL is relative (Q-PYPI-6). It is a leaf: it imports nothing of the format.
//
//	                      ┌─▶ HTML  <a href="../../packages/six/<file>#sha256=…" data-requires-python=… data-core-metadata=…>
//	Page{Name, Files} ────┤
//	                      └─▶ JSON  {"meta": {"api-version": "1.1"}, "name", "files": [{url, hashes, size, upload-time, …}], "versions"}
package index

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"html"
	"net/url"
	"time"
)

// APIVersion is the version of the simple repository API the pages announce: 1.1 adds size, upload-time and versions to 1.0
// (Q-PYPI-4). Tracks (1.2), provenance (1.3) and project status (1.4) are not served.
const APIVersion = "1.1"

// File is one file of a project's page (R-PYPI-007).
type File struct {
	Filename string
	// URL is the file's address relative to the page, without the hash fragment: FileURL.
	URL string
	// SHA256 is the file's digest in hexadecimal.
	SHA256 string
	Size   int64
	// UploadTime is when the file was stored; the zero time leaves upload-time out.
	UploadTime time.Time
	// RequiresPython is the specifier set of the file's metadata, "" for none.
	RequiresPython string
	// Yanked says that the file's version is yanked, with YankReason, "" for none (PEP 592).
	Yanked     bool
	YankReason string
	// CoreMetadata is the digest of a wheel's core metadata in hexadecimal (PEP 658, PEP 714), "" when there is none.
	CoreMetadata string
}

// Page is a project's page: its normalized name, its files in the order they are listed, and its versions (PEP 700).
type Page struct {
	Name     string
	Files    []File
	Versions []string
}

// List is the project list: the normalized names of the projects, in the order they are listed.
type List struct {
	Projects []string
}

// FileURL is the address of a distribution file relative to its project's page `simple/<project>/`: `../../packages/<project>/<file>`
// (Q-PYPI-6), the file name escaped as a path segment.
func FileURL(project, filename string) string {
	return "../../packages/" + project + "/" + url.PathEscape(filename)
}

// ETag is the strong validator of a page: a digest of its bytes, so that the HTML and the JSON of one model differ and a change of any
// byte changes it.
func ETag(body []byte) string {
	sum := sha256.Sum256(body)
	return `"` + hex.EncodeToString(sum[:16]) + `"`
}

// Render writes a page in a form.
func (p Page) Render(f Form) []byte {
	if f == JSON {
		return p.json()
	}
	return p.html()
}

// Render writes the project list in a form.
func (l List) Render(f Form) []byte {
	if f == JSON {
		return l.json()
	}
	return l.html()
}

const htmlHead = "<!DOCTYPE html>\n<html>\n  <head>\n    <meta name=\"pypi:repository-version\" content=\"" + APIVersion + "\">\n"

func (l List) html() []byte {
	var b bytes.Buffer
	b.WriteString(htmlHead)
	b.WriteString("    <title>Simple index</title>\n  </head>\n  <body>\n")
	for _, p := range l.Projects {
		n := html.EscapeString(p)
		b.WriteString("    <a href=\"" + html.EscapeString(url.PathEscape(p)) + "/\">" + n + "</a>\n")
	}
	b.WriteString("  </body>\n</html>\n")
	return b.Bytes()
}

func (p Page) html() []byte {
	var b bytes.Buffer
	name := html.EscapeString(p.Name)
	b.WriteString(htmlHead)
	b.WriteString("    <title>Links for " + name + "</title>\n  </head>\n  <body>\n    <h1>Links for " + name + "</h1>\n")
	for _, f := range p.Files {
		b.WriteString("    <a href=\"" + html.EscapeString(f.URL+"#sha256="+f.SHA256) + "\"")
		if f.RequiresPython != "" {
			b.WriteString(" data-requires-python=\"" + html.EscapeString(f.RequiresPython) + "\"")
		}
		if f.CoreMetadata != "" {
			// PEP 714's attribute and, for clients that know only it, PEP 658's.
			v := "sha256=" + f.CoreMetadata
			b.WriteString(" data-core-metadata=\"" + v + "\" data-dist-info-metadata=\"" + v + "\"")
		}
		if f.Yanked {
			b.WriteString(" data-yanked=\"" + html.EscapeString(f.YankReason) + "\"")
		}
		b.WriteString(">" + html.EscapeString(f.Filename) + "</a><br>\n")
	}
	b.WriteString("  </body>\n</html>\n")
	return b.Bytes()
}

type meta struct {
	APIVersion string `json:"api-version"`
}

type jsonProject struct {
	Name string `json:"name"`
}

type jsonList struct {
	Meta     meta          `json:"meta"`
	Projects []jsonProject `json:"projects"`
}

type jsonFile struct {
	Filename       string            `json:"filename"`
	URL            string            `json:"url"`
	Hashes         map[string]string `json:"hashes"`
	RequiresPython string            `json:"requires-python,omitempty"`
	CoreMetadata   map[string]string `json:"core-metadata,omitempty"`
	// Yanked is false, true for a yank without a reason, or the reason (PEP 592, PEP 691).
	Yanked     any    `json:"yanked"`
	Size       int64  `json:"size"`
	UploadTime string `json:"upload-time,omitempty"`
}

type jsonPage struct {
	Meta     meta       `json:"meta"`
	Name     string     `json:"name"`
	Files    []jsonFile `json:"files"`
	Versions []string   `json:"versions"`
}

// uploadTime is PEP 700's form of a time: UTC with microseconds and Z.
const uploadTime = "2006-01-02T15:04:05.000000Z"

func (l List) json() []byte {
	doc := jsonList{Meta: meta{APIVersion}, Projects: make([]jsonProject, len(l.Projects))}
	for i, p := range l.Projects {
		doc.Projects[i] = jsonProject{Name: p}
	}
	return encode(doc)
}

func (p Page) json() []byte {
	doc := jsonPage{Meta: meta{APIVersion}, Name: p.Name, Files: make([]jsonFile, len(p.Files)), Versions: p.Versions}
	if doc.Versions == nil {
		doc.Versions = []string{}
	}
	for i, f := range p.Files {
		jf := jsonFile{
			Filename: f.Filename, URL: f.URL, Hashes: map[string]string{"sha256": f.SHA256}, RequiresPython: f.RequiresPython,
			Yanked: false, Size: f.Size,
		}
		// The JSON form names the core metadata only as core-metadata: pip of about 22.3 fails on dist-info-metadata (PEP 714).
		if f.CoreMetadata != "" {
			jf.CoreMetadata = map[string]string{"sha256": f.CoreMetadata}
		}
		switch {
		case f.Yanked && f.YankReason != "":
			jf.Yanked = f.YankReason
		case f.Yanked:
			jf.Yanked = true
		}
		if !f.UploadTime.IsZero() {
			jf.UploadTime = f.UploadTime.UTC().Format(uploadTime)
		}
		doc.Files[i] = jf
	}
	return encode(doc)
}

// encode writes a document as compact JSON with a trailing newline; a specifier's "<" and ">" stay as they are.
func encode(v any) []byte {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		panic(err) // the documents are built of strings, numbers and maps of strings
	}
	return b.Bytes()
}
