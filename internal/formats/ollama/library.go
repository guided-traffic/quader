package ollama

import (
	"bytes"
	"context"
	"net/http"
	"net/url"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// The tags ollama.com lists of a model (formats/ollama.md R-OLL-016, Q-OLL-65). registry.ollama.ai answers no tags list, but the site the
// library lives on shows a model's tags on one page, /<namespace>/<model>/tags (/library/<model>/tags for a model of the library). The
// catalogue of a remote of the preset `ollama` reads that page for a lookup by a name without a tag: one request of at most
// maxTagsPageBytes, sent to the preset's catalogue host without a credential, and of the page only the links to a tag of the model
// itself, href="/<namespace>/<model>:<tag>". Nothing else of the page is read: its sizes are rounded ("2.0GB") and stand for no byte
// count. A page that answers another status, is larger, or names no such link lists nothing, and the lookup asks the registry for latest
// as it does at every other upstream (Q-OLL-30). The shadowing check reads the same page where the manifests it probes are not served
// (ShadowList, Q-OLL-69).
//
//	GET https://ollama.com/library/glm-5.4/tags ─▶ … <a href="/library/glm-5.4:cloud" …> … ─▶ [cloud]

// libraryHost is the site of the preset `ollama`: its search (R-CUR-029) and its tags pages, the preset's catalogue host.
const libraryHost = "ollama.com"

// maxTagsPageBytes bounds the tags page: llama3.2's lists 63 tags in 231 KB (2026-12-18), so a model with several hundred tags fits.
const maxTagsPageBytes = 2 << 20

// maxListedTags bounds the tags one page lists, as maxHeld bounds the tags a remote holds of a name.
const maxListedTags = maxHeld

// tagsPageURL is the page of ollama.com that lists the tags of a name. A name passed its grammar, so nothing here needs escaping.
func tagsPageURL(name string) *url.URL {
	return &url.URL{Scheme: "https", Host: libraryHost, Path: "/" + name + "/tags"}
}

// listedTags are the tags ollama.com lists of a name, in the page's order; none where the page cannot be read or names none. A failure is
// no failure of the lookup, which then asks the registry for latest.
func listedTags(ctx context.Context, u discover.Upstream, name string) []string {
	res, err := u.Get(ctx, tagsPageURL(name), "text/html", maxTagsPageBytes)
	if err != nil || res == nil || res.Status != http.StatusOK {
		return nil
	}
	return tagsOfPage(res.Body, name)
}

// tagsOfPage reads the tags a tags page links of the name: every href="/<name>:<tag>", compared without case, each tag folded and once,
// a text that is no tag left out. A link to another model, to the model's own page or to anything else is not read.
func tagsOfPage(page []byte, name string) []string {
	prefix := []byte(`href="/` + strings.ToLower(name) + `:`)
	rest := bytes.ToLower(page)
	seen := map[string]bool{}
	var out []string
	for len(out) < maxListedTags {
		i := bytes.Index(rest, prefix)
		if i < 0 {
			break
		}
		rest = rest[i+len(prefix):]
		end := bytes.IndexByte(rest, '"')
		if end < 0 {
			break
		}
		if tag, ok := FoldTag(string(rest[:end])); ok && !seen[tag] {
			seen[tag] = true
			out = append(out, tag)
		}
		rest = rest[end:]
	}
	return out
}

var _ formats.ShadowLister = remoteAdapter{}

// ShadowList implements [formats.ShadowLister] (Q-OLL-69): at the preset `ollama`, the shadowing check whose probes of the manifests
// found the name not served reads the model's tags page, the request and the bound of listedTags. The page is named only in the round
// of `latest`, the check's last (documentTarget): a push's round of its own tag or digest is followed by that round, and a configuration
// change's check has no other. Another upstream lists no tags (H-3114).
//
//	push of glm-5.4:mytag ─▶ GET …/manifests/mytag 404 ─▶ GET …/manifests/latest 404 ─▶ GET ollama.com/library/glm-5.4/tags ─▶ cloud: served
func (remoteAdapter) ShadowList(ctx context.Context, rc formats.RemoteContext, doc formats.Path) (formats.ListPage, bool) {
	name, kind, tail, ok := splitLayout(doc.Path)
	if !ok || kind != dirTags || tail != "" || rc.Upstream == nil || presetOf(rc.Upstream) != presetOllama {
		return formats.ListPage{}, false
	}
	if t := documentTarget(ctx, name); t.kind != dirTags || t.tail != lookedUpTag {
		return formats.ListPage{}, false
	}
	return formats.ListPage{URL: tagsPageURL(name), Accept: "text/html", MaxBody: maxTagsPageBytes}, true
}

// ReadShadowList implements [formats.ShadowLister]: a page that links a tag of the name serves it; a 404, ollama.com's answer for a
// model it does not have, and a page that links none do not (Q-OLL-70); any other status is undetermined.
func (remoteAdapter) ReadShadowList(_ formats.RemoteContext, doc formats.Path, status int, body []byte) formats.ShadowVerdict {
	name, _, _, ok := splitLayout(doc.Path)
	switch {
	case !ok:
		return formats.ShadowUndetermined
	case status == http.StatusNotFound:
		return formats.ShadowNotServed
	case status != http.StatusOK:
		return formats.ShadowUndetermined
	case len(tagsOfPage(body, name)) > 0:
		return formats.ShadowServed
	}
	return formats.ShadowNotServed
}

// cloudNamed reports whether ollama.com names a tag as a cloud model's: the tag `cloud` or one ending in `-cloud` (glm-5.4:cloud,
// gpt-oss:120b-cloud). The name only chooses which listed tags the lookup reads; the mark is the config's (cloudOf).
func cloudNamed(tag string) bool { return tag == "cloud" || strings.HasSuffix(tag, "-cloud") }
