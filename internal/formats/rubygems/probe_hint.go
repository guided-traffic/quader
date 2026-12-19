package rubygems

import (
	"bytes"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/rubygems/index"
)

// The connection test's hint and facts (formats/rubygems.md R-GEMS-018, Q-GEMS-49): the test asks <url>versions (the probe path) and
// reads the first 64 KiB of the answer, the start of the compact index's list of every gem, which rubygems.org serves on its own host
// too [V-live]. A compact index's versions has its separator line --- within its first lines, after the line of created_at. The common
// mistakes are a site's page where the source URL belongs (a gem's page on rubygems.org, a project's site), and a source that serves no
// compact index, an old gem server that serves only the specs files. A refusal is the stage Credential's. A hint fails the test's stage
// Format, and the screen says it in its language by the code (connection-test-words.ts). A versions the hint passes names on the stage
// Format where the remote reads the compact index, which differs from the source for rubygems.org (Q-GEMS-17), when the file was written
// and where the catalogue's search is.
//
//	a web page with 2xx, 404 or 410                    ─▶ HintWebPage
//	404 or 410 that is no web page                     ─▶ HintNoCompactIndex
//	2xx without --- in its first 4 KiB                 ─▶ HintIndexUnreadable
//	versions with ---, a refusal, a 5xx                ─▶ none
const (
	HintWebPage         = "rubygems_web_page"
	HintNoCompactIndex  = "rubygems_no_compact_index"
	HintIndexUnreadable = "rubygems_index_unreadable"
)

var (
	_ formats.ProbeHinter = remoteAdapter{}
	_ formats.ProbeNamer  = remoteAdapter{}
)

// ProbeHint reads the answer to the upstream test's probe of a RubyGems remote.
func (remoteAdapter) ProbeHint(a formats.ProbeAnswer) (formats.ProbeHint, bool) {
	success := a.Status >= http.StatusOK && a.Status < http.StatusMultipleChoices
	absent := a.Status == http.StatusNotFound || a.Status == http.StatusGone
	switch {
	case (success || absent) && a.WebPage():
		return formats.ProbeHint{Code: HintWebPage, Message: a.Address + " answered with a web page, not as a gem source. A gem " +
			"source's URL is the one a Gemfile's source line names, such as https://rubygems.org/."}, true
	case absent:
		return formats.ProbeHint{Code: HintNoCompactIndex, Message: a.Address + " answered " + strconv.Itoa(a.Status) + ": the " +
			"source serves no compact index. Quader reads a gem source's compact index (versions, info/<name>), as Bundler does."}, true
	case success && !hasSeparator(a.Body):
		return formats.ProbeHint{Code: HintIndexUnreadable, Message: a.Address + " answered, but not with a compact index's versions, " +
			"whose line --- stands within its first lines."}, true
	}
	return formats.ProbeHint{}, false
}

// hasSeparator reports whether the start of a versions holds its separator line, as PrepareFill reads it.
func hasSeparator(body []byte) bool {
	head := body[:min(len(body), headBytes)]
	return bytes.HasPrefix(head, []byte(index.Separator+"\n")) || bytes.Contains(head, []byte("\n"+index.Separator+"\n"))
}

// ProbeFacts names what a versions the hint passed says of the upstream: the compact index the remote reads (index.rubygems.org for
// rubygems.org, Q-GEMS-17), the time the upstream wrote the file, where its first line names one, and the search the catalogue asks.
func (remoteAdapter) ProbeFacts(a formats.ProbeAnswer) []formats.ProbeFact {
	base, ok := sourceOf(a.Address)
	if !ok {
		return nil
	}
	facts := []formats.ProbeFact{{Name: "indexUrl", Value: indexBase(base).String()}}
	if created, ok := createdAt(a.Body); ok {
		facts = append(facts, formats.ProbeFact{Name: "created", Value: created})
	}
	if search, err := searchURL(base, ""); err == nil {
		search.RawQuery = ""
		facts = append(facts, formats.ProbeFact{Name: "searchUrl", Value: search.String()})
	}
	return facts
}

// sourceOf is the source URL a probe's address of versions was asked below.
func sourceOf(address string) (*url.URL, bool) {
	u, err := url.Parse(address)
	if err != nil || u.Host == "" || !strings.HasSuffix(u.Path, "/"+pathVersions) {
		return nil, false
	}
	u.Path = strings.TrimSuffix(u.Path, pathVersions)
	u.RawPath, u.RawQuery = "", ""
	return u, true
}

// createdAt reads the time of the line created_at that rubygems.org writes before the separator [V-live], in UTC; ok is false for a
// file without one or whose value is no time.
func createdAt(body []byte) (string, bool) {
	line, _, _ := bytes.Cut(body[:min(len(body), headBytes)], []byte("\n"))
	v, ok := bytes.CutPrefix(line, []byte("created_at: "))
	if !ok {
		return "", false
	}
	t, err := time.Parse(time.RFC3339, strings.TrimSpace(string(v)))
	if err != nil {
		return "", false
	}
	return t.UTC().Format(time.RFC3339), true
}
