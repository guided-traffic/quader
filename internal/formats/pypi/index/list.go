package index

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"path"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// ErrNotAList is the cause of every refusal of ParseList: the body is no project list of a simple index in either form, or one of an
// API version above 1 (formats/pypi.md R-PYPI-016).
var ErrNotAList = errors.New("not a project list of a simple index")

// ParseList reads the project list of an upstream index, the index URL's own page (PEP 503, PEP 691), and hands each project name to
// each as the upstream wrote it, in the list's order: the caller normalizes and checks it. PEP 691's JSON is read when the body starts
// with "{" (its `projects`, one entry at a time, so a list of several hundred thousand names is never held as a tree), PEP 503's HTML
// otherwise (an anchor's text, or the last segment of its href where the text is empty). A major API version above 1 is refused; a
// caller that keeps what each saw only after a nil error keeps nothing of a refused list.
func ParseList(body []byte, each func(name string)) error {
	if b := bytes.TrimLeft(bytes.TrimPrefix(body, []byte("\xef\xbb\xbf")), " \t\r\n"); len(b) > 0 && b[0] == '{' {
		return parseListJSON(b, each)
	}
	return parseListHTML(body, each)
}

func notAList(format string, args ...any) error {
	return fmt.Errorf("%w: "+format, append([]any{ErrNotAList}, args...)...)
}

// parseListJSON walks the top-level object of PEP 691's list: `meta` is checked, `projects` read entry by entry, every other member
// skipped.
func parseListJSON(body []byte, each func(string)) error {
	dec := json.NewDecoder(bytes.NewReader(body))
	if t, err := dec.Token(); err != nil || t != json.Delim('{') {
		return notAList("the JSON is no object")
	}
	sawMeta, sawProjects := false, false
	for dec.More() {
		t, err := dec.Token()
		if err != nil {
			return notAList("the JSON does not parse: %v", err)
		}
		switch key, _ := t.(string); key {
		case "meta":
			var meta struct {
				APIVersion string `json:"api-version"`
			}
			if err := dec.Decode(&meta); err != nil {
				return notAList("the JSON's meta does not parse: %v", err)
			}
			if !apiMajorOK(meta.APIVersion) {
				return notAList("api-version %q is above 1", meta.APIVersion)
			}
			sawMeta = true
		case "projects":
			if err := listProjects(dec, each); err != nil {
				return err
			}
			sawProjects = true
		default:
			var skip json.RawMessage
			if err := dec.Decode(&skip); err != nil {
				return notAList("the JSON does not parse: %v", err)
			}
		}
	}
	if _, err := dec.Token(); err != nil {
		return notAList("the JSON does not parse: %v", err)
	}
	if !sawMeta || !sawProjects {
		return notAList("the JSON has no meta or no projects")
	}
	return nil
}

// listProjects reads the array `projects` of PEP 691's list, one {"name": …} at a time.
func listProjects(dec *json.Decoder, each func(string)) error {
	if t, err := dec.Token(); err != nil || t != json.Delim('[') {
		return notAList("the JSON's projects is no array")
	}
	for dec.More() {
		var p struct {
			Name string `json:"name"`
		}
		if err := dec.Decode(&p); err != nil {
			return notAList("a project of the JSON does not parse: %v", err)
		}
		if p.Name != "" {
			each(p.Name)
		}
	}
	if _, err := dec.Token(); err != nil {
		return notAList("the JSON's projects does not end: %v", err)
	}
	return nil
}

// parseListHTML reads PEP 503's list: one anchor per project, its text the name.
func parseListHTML(body []byte, each func(string)) error {
	z := html.NewTokenizer(bytes.NewReader(body))
	sawHTML := false
	var href string
	var text strings.Builder
	inAnchor := false
	for {
		switch z.Next() {
		case html.ErrorToken:
			if !sawHTML {
				return notAList("the body is no HTML page")
			}
			return nil
		case html.StartTagToken, html.SelfClosingTagToken:
			name, hasAttr := z.TagName()
			switch atom.Lookup(name) {
			case atom.Html, atom.Body, atom.Head:
				sawHTML = true
			case atom.Meta:
				attrs := tagAttrs(z, hasAttr)
				if attrs["name"] == "pypi:repository-version" && !apiMajorOK(attrs["content"]) {
					return notAList("pypi:repository-version %q is above 1", attrs["content"])
				}
			case atom.A:
				sawHTML, inAnchor = true, true
				href = tagAttrs(z, hasAttr)["href"]
				text.Reset()
			}
		case html.TextToken:
			if inAnchor {
				text.Write(z.Text())
			}
		case html.EndTagToken:
			if name, _ := z.TagName(); atom.Lookup(name) == atom.A && inAnchor {
				inAnchor = false
				if n := anchorName(text.String(), href); n != "" {
					each(n)
				}
			}
		}
	}
}

// tagAttrs are a tag's attributes, the first of each name.
func tagAttrs(z *html.Tokenizer, hasAttr bool) map[string]string {
	attrs := map[string]string{}
	for hasAttr {
		var k, v []byte
		k, v, hasAttr = z.TagAttr()
		if _, dup := attrs[string(k)]; !dup {
			attrs[string(k)] = string(v)
		}
	}
	return attrs
}

// anchorName is a project's name in PEP 503's list: the anchor's text, or the last segment of its href's path.
func anchorName(text, href string) string {
	if n := strings.TrimSpace(text); n != "" {
		return n
	}
	u, err := url.Parse(strings.TrimSpace(href))
	if err != nil {
		return ""
	}
	n, err := url.PathUnescape(path.Base(strings.TrimSuffix(u.EscapedPath(), "/")))
	if err != nil || n == "." || n == "/" {
		return ""
	}
	return n
}
