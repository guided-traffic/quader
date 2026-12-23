package index

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"path"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// ErrNotAPage is the cause of a refusal of Parse: the body is no project page of a simple index in either form, or one of an API
// version above 1 (formats/pypi.md R-PYPI-013). A page of more files than Quader reads is refused with the bound's mark instead
// (errs.BoundOf).
var ErrNotAPage = errors.New("not a project page of a simple index")

// maxFiles bounds the files of a project page, counted while the page is read (Q-ARCH-1583): the largest page found on pypi.org on
// 2026-12-23, ddtrace's, lists 47,691. A variable, so that a test lowers it.
var maxFiles = 100_000

// maxYankReason is the most characters of a yank reason that are kept, those the column of a yank takes (R-PYPI-012).
const maxYankReason = 512

// Parse reads a project page of an upstream index in the form it came in (R-PYPI-013, Q-PYPI-11): PEP 691's JSON when the body starts
// with "{", PEP 503's HTML otherwise. Each file keeps its URL as the upstream wrote it, without its fragment, for the caller to resolve
// against the page's address; its name is the JSON's filename, or the last segment of the HTML link's path, as pip reads it. Only a
// SHA-256 is kept of the hashes and of the core metadata's (a page with another hash alone leaves the file unverified, H-3250). A file's
// provenance (PEP 740) is kept as the upstream wrote it, for the caller to resolve (R-PYPI-029). The page's name is the JSON's, "" for HTML, which names none. A major API version above 1 is refused; a higher minor version is read.
func Parse(body []byte) (Page, Form, error) {
	if b := bytes.TrimLeft(bytes.TrimPrefix(body, []byte("\xef\xbb\xbf")), " \t\r\n"); len(b) > 0 && b[0] == '{' {
		p, err := parseJSON(b)
		return p, JSON, err
	}
	p, err := parseHTML(body)
	return p, HTML, err
}

// apiMajorOK reports whether an api-version names a major version this reader knows: "1" or "1.<minor>", or none.
func apiMajorOK(v string) bool {
	v = strings.TrimSpace(v)
	if v == "" {
		return true
	}
	major, _, _ := strings.Cut(v, ".")
	return major == "1"
}

func refused(format string, args ...any) error {
	return fmt.Errorf("%w: "+format, append([]any{ErrNotAPage}, args...)...)
}

type upstreamJSONFile struct {
	Filename       string            `json:"filename"`
	URL            string            `json:"url"`
	Hashes         map[string]string `json:"hashes"`
	RequiresPython *string           `json:"requires-python"`
	Yanked         json.RawMessage   `json:"yanked"`
	CoreMetadata   json.RawMessage   `json:"core-metadata"`
	DistInfo       json.RawMessage   `json:"dist-info-metadata"`
	Size           int64             `json:"size"`
	UploadTime     string            `json:"upload-time"`
	Provenance     *string           `json:"provenance"`
}

// parseJSON walks the top-level object of PEP 691's page: `meta` and `name` are read, `files` file by file, each into the page's model as it
// comes, and the one past maxFiles refuses the page before it is built; every other member is passed over.
func parseJSON(body []byte) (Page, error) {
	var meta *struct {
		APIVersion string `json:"api-version"`
	}
	var p Page
	dec := json.NewDecoder(bytes.NewReader(body))
	err := untrusted.WalkObject(dec, maxFiles, func(key string) error {
		switch key {
		case "meta":
			return dec.Decode(&meta)
		case "name":
			return dec.Decode(&p.Name)
		case "files":
			p.Files = []File{}
			return untrusted.WalkArray(dec, maxFiles, func() error {
				var jf upstreamJSONFile
				if err := dec.Decode(&jf); err != nil {
					return err
				}
				if jf.Filename == "" || jf.URL == "" {
					return refused("a file without a filename or a url")
				}
				p.Files = append(p.Files, jf.file())
				return nil
			})
		}
		return nil
	})
	if err == nil {
		if _, end := dec.Token(); end != io.EOF {
			err = refused("the JSON holds data after the page")
		}
	}
	switch {
	case errors.Is(err, ErrNotAPage) || untrusted.IsTooLarge(err):
		return Page{}, err
	case err != nil:
		if e, ok := errs.As(err); ok {
			return Page{}, refused("%s", e.Detail)
		}
		return Page{}, refused("the JSON does not parse: %v", err)
	case meta == nil || p.Files == nil:
		return Page{}, refused("the JSON has no meta or no files")
	case !apiMajorOK(meta.APIVersion):
		return Page{}, refused("api-version %q is above 1", meta.APIVersion)
	}
	return p, nil
}

// file is the page's model of an entry.
func (jf upstreamJSONFile) file() File {
	f := File{Filename: jf.Filename, URL: stripFragment(jf.URL), SHA256: hexDigest(jf.Hashes["sha256"]), Size: max(jf.Size, 0)}
	if jf.RequiresPython != nil {
		f.RequiresPython = *jf.RequiresPython
	}
	if t, err := time.Parse(time.RFC3339Nano, jf.UploadTime); err == nil {
		f.UploadTime = t.UTC()
	}
	f.Yanked, f.YankReason = jsonYank(jf.Yanked)
	f.CoreMetadata = jsonCoreMetadata(jf.CoreMetadata)
	if f.CoreMetadata == "" {
		f.CoreMetadata = jsonCoreMetadata(jf.DistInfo)
	}
	if jf.Provenance != nil {
		f.Provenance = strings.TrimSpace(*jf.Provenance)
	}
	return f
}

// jsonYank reads PEP 691's yanked: false, true, or the reason.
func jsonYank(raw json.RawMessage) (bool, string) {
	var b bool
	if json.Unmarshal(raw, &b) == nil {
		return b, ""
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return true, yankReason(s)
	}
	return false, ""
}

// yankReason is an upstream's yank reason as Quader stores and serves it: valid UTF-8, a line break or a tab as a space, no other control
// character, at most maxYankReason characters. The field is free text of the project's maintainer (R-PYPI-012, Q-ARCH-1585).
func yankReason(s string) string {
	s = strings.TrimSpace(strings.Map(func(r rune) rune {
		switch {
		case r == '\n' || r == '\t':
			return ' '
		case unicode.IsControl(r):
			return -1
		}
		return r
	}, strings.ToValidUTF8(s, string(utf8.RuneError))))
	n := 0
	for i := range s {
		if n == maxYankReason {
			return s[:i]
		}
		n++
	}
	return s
}

// jsonCoreMetadata reads PEP 714's core-metadata: false, true without a digest (which names none Quader can check), or the hashes.
func jsonCoreMetadata(raw json.RawMessage) string {
	var hashes map[string]string
	if json.Unmarshal(raw, &hashes) == nil {
		return hexDigest(hashes["sha256"])
	}
	return ""
}

func parseHTML(body []byte) (Page, error) {
	z := html.NewTokenizer(bytes.NewReader(body))
	p := Page{Files: []File{}}
	sawHTML, anchors := false, 0
	for {
		switch z.Next() {
		case html.ErrorToken:
			if !sawHTML {
				return Page{}, refused("the body is no HTML page")
			}
			return p, nil
		case html.StartTagToken, html.SelfClosingTagToken:
			name, hasAttr := z.TagName()
			attrs := map[string]string{}
			for hasAttr {
				var k, v []byte
				k, v, hasAttr = z.TagAttr()
				if _, dup := attrs[string(k)]; !dup {
					attrs[string(k)] = string(v)
				}
			}
			switch atom.Lookup(name) {
			case atom.Html, atom.Body, atom.Head:
				sawHTML = true
			case atom.Meta:
				if attrs["name"] == "pypi:repository-version" && !apiMajorOK(attrs["content"]) {
					return Page{}, refused("pypi:repository-version %q is above 1", attrs["content"])
				}
			case atom.A:
				sawHTML = true
				if anchors++; anchors > maxFiles {
					return Page{}, untrusted.TooLarge(fmt.Sprintf("the page has more than %d links", maxFiles),
						errs.WithBound(errs.BoundUpstreamListEntries, int64(maxFiles), int64(anchors)))
				}
				if f, ok := htmlFile(attrs); ok {
					p.Files = append(p.Files, f)
				}
			}
		}
	}
}

// htmlFile reads one anchor of PEP 503's page: its href, the hash in its fragment, and the data attributes of PEP 503, PEP 592 and
// PEP 658/714. An anchor without an href, or whose path names no file, is no file.
func htmlFile(attrs map[string]string) (File, bool) {
	href, ok := attrs["href"]
	if !ok {
		return File{}, false
	}
	u, err := url.Parse(strings.TrimSpace(href))
	if err != nil {
		return File{}, false
	}
	name, err := url.PathUnescape(path.Base(u.EscapedPath()))
	if err != nil || name == "" || name == "." || name == "/" {
		return File{}, false
	}
	f := File{Filename: name, URL: stripFragment(strings.TrimSpace(href)), RequiresPython: attrs["data-requires-python"]}
	if algo, sum, ok := strings.Cut(u.Fragment, "="); ok && algo == "sha256" {
		f.SHA256 = hexDigest(sum)
	}
	if reason, ok := attrs["data-yanked"]; ok {
		f.Yanked, f.YankReason = true, yankReason(reason)
	}
	meta, ok := attrs["data-core-metadata"]
	if !ok {
		meta = attrs["data-dist-info-metadata"]
	}
	if algo, sum, ok := strings.Cut(meta, "="); ok && algo == "sha256" {
		f.CoreMetadata = hexDigest(sum)
	}
	f.Provenance = strings.TrimSpace(attrs["data-provenance"])
	return f, true
}

// stripFragment is a URL without its fragment, as written otherwise.
func stripFragment(u string) string {
	if i := strings.IndexByte(u, '#'); i >= 0 {
		return u[:i]
	}
	return u
}

// hexDigest is a SHA-256 in lower-case hexadecimal, "" for anything that is none.
func hexDigest(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	if len(s) != 64 {
		return ""
	}
	if _, err := hex.DecodeString(s); err != nil {
		return ""
	}
	return s
}
