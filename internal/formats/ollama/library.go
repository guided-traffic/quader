package ollama

import (
	"bytes"
	"context"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// The tags ollama.com lists of a model (formats/ollama.md R-OLL-016, Q-OLL-65). registry.ollama.ai answers no tags list, but the site the
// library lives on shows a model's tags on one page, /<namespace>/<model>/tags (/library/<model>/tags for a model of the library). The
// catalogue of a remote of the preset `ollama` reads that page for a lookup by a name without a tag: one request of at most
// maxTagsPageBytes, sent to the preset's catalogue host without a credential, and of the page only the rows of the model itself: the
// links href="/<namespace>/<model>:<tag>" and the facts each row shows beside its tag (pageTag, Q-OLL-73). A page that answers another
// status, is larger, or names no such link lists nothing, and the lookup asks the registry for latest as it does at every other upstream
// (Q-OLL-30).
//
// The page is read for three callers, each through a function of its own, and parsed by tagsOfPage alone:
//
//	a person's lookup, and a download's preview  ─▶ listedTags, through Package
//	the planner of a package's download          ─▶ listedTags, through Package (formathost's MirrorHost.Versions)
//	the shadowing check                          ─▶ ShadowList and ReadShadowList (Q-OLL-69)
//
//	GET https://ollama.com/library/glm-5.4/tags ─▶ … <a href="/library/glm-5.4:cloud" …> … ─▶ [{cloud, 128K, text}]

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

// listedTags are the rows of the tags ollama.com lists of a name, in the page's order; none where the page cannot be read or names none. A failure is
// no failure of the lookup, which then asks the registry for latest.
func listedTags(ctx context.Context, u discover.Upstream, name string) []pageTag {
	res, err := u.Get(ctx, tagsPageURL(name), "text/html", maxTagsPageBytes)
	if err != nil || res == nil || res.Status != http.StatusOK {
		return nil
	}
	return tagsOfPage(res.Body, name)
}

// pageTag is what a row of the tags page tells of a tag (Q-OLL-73). A value the row does not show in the form the reader knows is its zero
// value, and the tag stays.
type pageTag struct {
	Tag string
	// Cut is the manifest's digest as the page cuts it: the first 12 hexadecimal digits, in lower case.
	Cut string
	// Size is the size the page shows, two or three digits and a decimal unit ("19GB"), in bytes; a cloud model's row shows none.
	Size int64
	// MLX is the page's mark of a model for Ollama's mlx runner. A row without it is not a GGUF: a tag of both formats and an image model
	// in safetensors carry none.
	MLX bool
	// Context is the context window as the page writes it, "1M" or "128K"; "" where it shows a dash.
	Context string
	// Inputs are what the model takes, in lower case: text, image.
	Inputs []string
}

// The bounds and the forms of a row. A row is about 4 KB of markup, its link twice in it; maxRowBytes ends the last one before the
// page's foot.
const (
	maxRowBytes  = 8 << 10
	maxRowInputs = 8
)

var (
	rowCut     = regexp.MustCompile(`^[0-9a-f]{12}$`)
	rowSize    = regexp.MustCompile(`^([0-9]{1,6}(?:\.[0-9]{1,3})?) ?([kmgt])b$`)
	rowContext = regexp.MustCompile(`^([0-9]{1,6}(?:\.[0-9]{1,3})?[kmb]?) context window$`)
	rowInputs  = regexp.MustCompile(`^([a-z]{1,16}(?:, [a-z]{1,16})*) input$`)
)

// tagsOfPage is the one reader of a tags page (Q-OLL-65, Q-OLL-73): every row of the name, found by its links href="/<name>:<tag>", compared
// without case, each tag folded and once, in the page's order; a text that is no tag is left out, and a link to another model, to the
// model's own page or to anything else is not read. What a row says is read from the text between its tags, up to the next such link,
// never from the markup's classes.
//
//	<a href="/library/m:30b-nvfp4"> m:30b-nvfp4 | MLX | 4cf00de1d524 | 19GB • 1M context window | Text, Image input • yesterday
func tagsOfPage(page []byte, name string) []pageTag {
	link := []byte(`href="/` + strings.ToLower(name) + `:`)
	rest := bytes.ToLower(page)
	at := map[string]int{}
	var out []pageTag
	for i := bytes.Index(rest, link); i >= 0; i = bytes.Index(rest, link) {
		rest = rest[i+len(link):]
		end := bytes.IndexByte(rest, '"')
		if end < 0 {
			break
		}
		tag, ok := FoldTag(string(rest[:end]))
		rest = rest[end:]
		if !ok {
			continue
		}
		n, known := at[tag]
		if !known {
			if len(out) == maxListedTags {
				break
			}
			n = len(out)
			at[tag] = n
			out = append(out, pageTag{Tag: tag})
		}
		row := rest[:min(len(rest), maxRowBytes)]
		if next := bytes.Index(row, link); next >= 0 {
			row = row[:next]
		}
		out[n].read(row)
	}
	return out
}

// read takes what a row's markup says, after a link of the tag; a value the row before it told stays.
func (t *pageTag) read(row []byte) {
	marked := false
	for _, s := range rowTexts(row) {
		switch {
		case s == "mlx":
			marked = true
		case rowCut.MatchString(s):
			// The mark stands before the digest, in both forms of a row.
			t.MLX = t.MLX || marked
			if t.Cut == "" {
				t.Cut = s
			}
			marked = false
		case t.Size == 0 && rowSize.MatchString(s):
			t.Size = decimalBytes(rowSize.FindStringSubmatch(s))
		case t.Context == "" && rowContext.MatchString(s):
			t.Context = strings.ToUpper(rowContext.FindStringSubmatch(s)[1])
		case t.Inputs == nil && rowInputs.MatchString(s):
			in := strings.Split(rowInputs.FindStringSubmatch(s)[1], ", ")
			t.Inputs = in[:min(len(in), maxRowInputs)]
		}
	}
}

// rowTexts are the texts between a row's tags, cut at the bullets that part its facts, their white space made one space.
func rowTexts(row []byte) []string {
	var out []string
	for {
		open := bytes.IndexByte(row, '>')
		if open < 0 {
			return out
		}
		row = row[open+1:]
		text := row
		if next := bytes.IndexByte(row, '<'); next >= 0 {
			text = row[:next]
		}
		for part := range strings.SplitSeq(string(text), "•") {
			if s := strings.Join(strings.Fields(part), " "); s != "" {
				out = append(out, s)
			}
		}
	}
}

// decimalBytes is the number of bytes of a size of the page, whose units are powers of ten, as Ollama writes them.
func decimalBytes(m []string) int64 {
	n, err := strconv.ParseFloat(m[1], 64)
	if err != nil {
		return 0
	}
	unit := map[string]float64{"k": 1e3, "m": 1e6, "g": 1e9, "t": 1e12}[m[2]]
	return int64(math.Round(n * unit))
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
