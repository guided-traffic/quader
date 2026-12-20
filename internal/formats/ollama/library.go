package ollama

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// The tags ollama.com lists of a model (formats/ollama.md R-OLL-016, Q-OLL-65, Q-OLL-75). registry.ollama.ai answers no tags list, but the
// site the library lives on shows a model's tags on one page, /<namespace>/<model>/tags (/library/<model>/tags for a model of the
// library). The catalogue of a remote of the preset `ollama` reads that page when a person looks a model up by a name without a tag
// (discover.VersionsRequest.Lookup: the lookup of the tab Upstream and the preview of a download or a sync), and nowhere else: one request
// of at most maxTagsPageBytes, sent to the preset's catalogue host without a credential, and of the page only the rows of the model
// itself: the links href="/<namespace>/<model>:<tag>" and the facts each row shows beside its tag (pageTag, Q-OLL-73). A page that
// answers another status, is larger, or names no such link lists nothing, and the lookup asks the registry for latest as it does at every
// other upstream (Q-OLL-30).
//
// What a lookup read is kept in ollama_listed_tags (Q-OLL-76), and a run that plans without a lookup, a download's or a sync's, lists
// those tags with the held ones; a 404 forgets them. Nothing else reads the page: no worker, no push, no copy.
//
//	a person's lookup, a preview ─▶ GET https://ollama.com/library/glm-5.4/tags ─▶ … <a href="/library/glm-5.4:cloud" …> … ─▶ [{cloud, 128K, text}] ─▶ kept
//	a planner's run              ─▶ the kept rows; none kept: Unlisted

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

// pageList is what the lookup knows of the tags the page lists: rows, in the page's order; fresh where this call read the page; known
// where the page was read now or a lookup before kept what it listed.
type pageList struct {
	rows         []pageTag
	fresh, known bool
}

// listKeeper keeps what a lookup read of a name's page for one repository (RemoteStore's listed tags).
type listKeeper struct {
	st     RemoteStore
	repoID int64
}

// keptLists is the keeper of the repository an upstream is lent for; nil without the data port or a repository.
func keptLists(st Store, ider discover.RepositoryIDer) *listKeeper {
	if st == nil || ider == nil {
		return nil
	}
	return &listKeeper{st: st, repoID: ider.RepositoryID()}
}

// listedTags are the tags the page lists of a name (Q-OLL-75): read from ollama.com at a person's lookup of the first page and kept,
// otherwise the rows a lookup kept before. A page that answers 404 forgets them; a page that cannot be read, or names no tag, is no
// failure of the lookup, which then takes what was kept.
func listedTags(ctx context.Context, u discover.Upstream, keep *listKeeper, name string, rq discover.VersionsRequest) (pageList, error) {
	if rq.Lookup && len(rq.Cursor) == 0 {
		res, err := u.Get(ctx, tagsPageURL(name), "text/html", maxTagsPageBytes)
		switch {
		case err != nil || res == nil:
		case res.Status == http.StatusOK:
			if rows := tagsOfPage(res.Body, name); len(rows) > 0 {
				return pageList{rows: rows, fresh: true, known: true}, keep.keep(ctx, name, rows)
			}
		case res.Status == http.StatusNotFound:
			return pageList{fresh: true, known: true}, keep.forget(ctx, name)
		}
	}
	rows, found, err := keep.kept(ctx, name)
	return pageList{rows: rows, known: found}, err
}

func (k *listKeeper) keep(ctx context.Context, name string, rows []pageTag) error {
	if k == nil {
		return nil
	}
	b, err := json.Marshal(rows)
	if err != nil {
		return err
	}
	return k.st.KeepListedTags(ctx, k.repoID, name, b)
}

func (k *listKeeper) forget(ctx context.Context, name string) error {
	if k == nil {
		return nil
	}
	return k.st.ForgetListedTags(ctx, k.repoID, name)
}

// kept are the rows a lookup kept; a row whose tag does not fold is left out, as the page's reader leaves it out.
func (k *listKeeper) kept(ctx context.Context, name string) ([]pageTag, bool, error) {
	if k == nil {
		return nil, false, nil
	}
	b, found, err := k.st.ListedTags(ctx, k.repoID, name)
	if err != nil || !found {
		return nil, false, err
	}
	var rows []pageTag
	if err := json.Unmarshal(b, &rows); err != nil {
		return nil, false, fmt.Errorf("ollama: the kept tags of %s: %w", name, err)
	}
	rows = slices.DeleteFunc(rows, func(r pageTag) bool {
		tag, ok := FoldTag(r.Tag)
		return !ok || tag != r.Tag
	})
	return rows[:min(len(rows), maxListedTags)], true, nil
}

// pageTag is what a row of the tags page tells of a tag (Q-OLL-73). A value the row does not show in the form the reader knows is its zero
// value, and the tag stays.
// The JSON names are those of the rows kept in ollama_listed_tags (Q-OLL-76).
type pageTag struct {
	Tag string `json:"tag"`
	// Cut is the manifest's digest as the page cuts it: the first 12 hexadecimal digits, in lower case.
	Cut string `json:"cut,omitempty"`
	// Size is the size the page shows, two or three digits and a decimal unit ("19GB"), in bytes; a cloud model's row shows none.
	Size int64 `json:"size,omitempty"`
	// MLX is the page's mark of a model for Ollama's mlx runner. A row without it is not a GGUF: a tag of both formats and an image model
	// in safetensors carry none.
	MLX bool `json:"mlx,omitempty"`
	// Context is the context window as the page writes it, "1M" or "128K"; "" where it shows a dash.
	Context string `json:"context,omitempty"`
	// Inputs are what the model takes, in lower case: text, image.
	Inputs []string `json:"inputs,omitempty"`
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

// cloudNamed reports whether ollama.com names a tag as a cloud model's: the tag `cloud` or one ending in `-cloud` (glm-5.4:cloud,
// gpt-oss:120b-cloud). The name only chooses which listed tags the lookup reads; the mark is the config's (cloudOf).
func cloudNamed(tag string) bool { return tag == "cloud" || strings.HasSuffix(tag, "-cloud") }
