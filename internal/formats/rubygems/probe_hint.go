package rubygems

import (
	"bytes"
	"context"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/rubygems/index"
	"github.com/guided-traffic/quader/internal/upstreamurl"
)

// The connection test's hint, facts and own stage (formats/rubygems.md R-GEMS-018, Q-GEMS-49, Q-GEMS-12790): the test asks <url>versions (the
// probe path) and reads the first 64 KiB of the answer, the start of the compact index's list of every gem, which rubygems.org serves on
// its own host too [V-live]. A compact index's versions has its separator line --- within its first lines, after the line of created_at. The common
// mistakes are a site's page where the source URL belongs (a gem's page on rubygems.org, a project's site), and a source that serves no
// compact index, an old gem server that serves only the specs files. A refusal is the stage Credential's. A hint fails the test's stage
// Format, and the screen says it in its language by the code (connection-test-words.ts). A versions the hint passes names on the stage
// Format where the catalogue's search is. The stage index then judges the compact index where the remote reads it (Q-GEMS-17): for
// rubygems.org the versions of index.rubygems.org, asked as a fetch asks it and read to its first 64 KiB; for any other source the answer
// the test has already.
//
//	a web page with 2xx, 404 or 410                    ─▶ HintWebPage
//	404 or 410 that is no web page                     ─▶ HintNoCompactIndex
//	2xx without --- in its first 4 KiB                 ─▶ HintIndexUnreadable
//	versions with ---, a refusal, a 5xx                ─▶ none
//	index   the source serves its own compact index    ─▶ passes on the probe's answer, asks nothing
//	        a host the repository may not reach        ─▶ foreign_host_denied, nothing asked
//	        no answer                                  ─▶ the request's reason (name_not_found, egress_denied, timeout, …)
//	        an answer that is no versions with ---     ─▶ ReasonIndexHostUnreadable
const (
	HintWebPage         = "rubygems_web_page"
	HintNoCompactIndex  = "rubygems_no_compact_index"
	HintIndexUnreadable = "rubygems_index_unreadable"
	// ReasonIndexHostUnreadable fails the stage index: the compact index's own host answered, but not with versions.
	ReasonIndexHostUnreadable = "rubygems_index_host_unreadable"
)

// StageIndex is the format's own stage of the test: the compact index where the remote reads it.
const StageIndex = "index"

var (
	_ formats.ProbeHinter = remoteAdapter{}
	_ formats.ProbeNamer  = remoteAdapter{}
	_ formats.ProbeStager = remoteAdapter{}
)

// ProbeHint reads the answer to the upstream test's probe of a RubyGems remote.
func (remoteAdapter) ProbeHint(a formats.ProbeAnswer) (formats.ProbeHint, bool) {
	success := succeeded(a.Status)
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

func succeeded(status int) bool {
	return status >= http.StatusOK && status < http.StatusMultipleChoices
}

// hasSeparator reports whether the start of a versions holds its separator line, as PrepareFill reads it.
func hasSeparator(body []byte) bool {
	head := body[:min(len(body), headBytes)]
	return bytes.HasPrefix(head, []byte(index.Separator+"\n")) || bytes.Contains(head, []byte("\n"+index.Separator+"\n"))
}

// ProbeFacts names the search the catalogue asks, below the source the versions the hint passed was asked on.
func (remoteAdapter) ProbeFacts(a formats.ProbeAnswer) []formats.ProbeFact {
	base, ok := sourceOf(a.Address)
	if !ok {
		return nil
	}
	search, err := searchURL(base, "")
	if err != nil {
		return nil
	}
	search.RawQuery = ""
	return []formats.ProbeFact{{Name: "searchUrl", Value: search.String()}}
}

// ProbeStages implements [formats.ProbeStager].
func (remoteAdapter) ProbeStages() []string { return []string{StageIndex} }

// ProbeStageBytes implements [formats.ProbeStager]: the start of versions, which holds its separator line; rubygems.org's file is 25 MB.
func (remoteAdapter) ProbeStageBytes() int64 { return 0 }

// ProbeStage implements [formats.ProbeStager]: the versions of the compact index the remote reads (indexBase), the probe's own answer
// where the source serves it, and what it says: where it is and the time the upstream wrote it, where its first line names one.
func (remoteAdapter) ProbeStage(ctx context.Context, name string, r formats.ProbeRun) formats.ProbeVerdict {
	source, ok := sourceOf(r.Answer.Address)
	if name != StageIndex || !ok {
		return formats.ProbeVerdict{Code: ReasonIndexHostUnreadable, Message: "The RubyGems format has no stage " + name + " for " + r.Answer.Address + "."}
	}
	base, a := indexBase(source), r.Answer
	v := formats.ProbeVerdict{Facts: []formats.ProbeFact{{Name: "indexUrl", Value: base.String()}}}
	if base.Host != source.Host {
		u, err := upstreamurl.Path(base, pathVersions)
		if err == nil {
			a, err = r.Ask(ctx, u)
		}
		if err != nil {
			v.Err = err
			return v
		}
	}
	if why := notVersions(a); why != "" {
		v.Code, v.Message = ReasonIndexHostUnreadable, a.Address+" answered "+why+". The remote reads the compact index there, so every "+
			"read of a gem's versions would fail."
		return v
	}
	if created, ok := createdAt(a.Body); ok {
		v.Facts = append(v.Facts, formats.ProbeFact{Name: "created", Value: created})
	}
	return v
}

// notVersions says what an answer is instead of a compact index's versions, "" for one that is.
func notVersions(a formats.ProbeAnswer) string {
	switch {
	case !succeeded(a.Status):
		return strconv.Itoa(a.Status)
	case a.WebPage():
		return "with a web page"
	case !hasSeparator(a.Body):
		return "with no line --- within its first lines, which a compact index's versions has"
	}
	return ""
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
