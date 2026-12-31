package huggingface

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/formattest/crafted"
	"github.com/guided-traffic/quader/internal/formats/huggingface/rows"
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/workmem"
)

// free is a meter of work no guard counts.
func free() *workmem.Meter { return readMeter(context.Background()) }

// parsePage is a stored page read whole.
func parsePage(doc []byte) (listingPage, error) {
	page := listingPage{Entries: []Entry{}}
	next, err := walkPage(doc, 0, func(e Entry) error { page.Entries = append(page.Entries, e); return nil })
	page.Next = next
	return page, err
}

// fillDoc reads doc as the fill of the path does.
func fillDoc(ctx context.Context, path string, doc []byte) error {
	_, err := remoteAdapter{}.PrepareFill(ctx, formats.RemoteContext{}, formats.Path{Path: path}, "", bytes.NewReader(doc), int64(len(doc)))
	return err
}

// lower sets a bound to n for the test.
func lower(t *testing.T, bound *int, n int) {
	t.Helper()
	was := *bound
	*bound = n
	t.Cleanup(func() { *bound = was })
}

// wantBound wants the format's 502, marked as a refusal by Quader's own bound of limit.
func wantBound(t *testing.T, what string, err error, key errs.BoundKey, limit int) {
	t.Helper()
	e, ok := errs.As(err)
	b, over := errs.BoundOf(err)
	if !ok || e.Kind != errs.UpstreamFailed || e.Code != errs.CodeUpstreamFailed || !over || b.Key != key || b.Limit != int64(limit) || b.Value != b.Limit+1 {
		t.Errorf("%s: %v (bound %+v), want 502 upstream_failed of the bound %s of %d", what, err, b, key, limit)
	}
}

// listOf is a list's text: head, n entries with their number for each #, and tail.
func listOf(head, entry string, n int, tail string) []byte {
	entries := make([]string, n)
	for i := range entries {
		entries[i] = strings.ReplaceAll(entry, "#", strconv.Itoa(i))
	}
	return []byte(head + strings.Join(entries, ",") + tail)
}

// The least a name of the refs and an entry of a listing say.
const (
	leastRef   = `{"targetCommit":"` + keptCommit + `"}`
	leastEntry = `{"type":"file","oid":"` + keptCommit + `","path":"f#"}`
)

// TestR_HF_016_AnInfoOfTooManyValuesIsRefused: with the bound at 12 values an info of 12 is filled and read, and one of 13 is refused by
// the fill, by a client's read of a stored one, by the lookup and by the card's commit, each with Quader's own bound; the screens take
// nothing from it. Unit tier, microseconds, documents of some 100 bytes.
func TestR_HF_016_AnInfoOfTooManyValuesIsRefused(t *testing.T) {
	lower(t, &maxInfoValues, 12)
	ctx := context.Background()
	atBound := listOf(`{"sha":"`+keptCommit+`","s":[`, `0`, 9, `]}`)
	over := listOf(`{"sha":"`+keptCommit+`","s":[`, `0`, 10, `]}`)
	path := InfoPath(testModel)
	for _, tc := range []struct {
		doc     []byte
		refused bool
	}{{atBound, false}, {over, true}} {
		up := &formattest.MemRemote{Docs: map[string][]byte{RevisionInfoPath(testModel, defaultRevision): tc.doc}}
		h := remoteHost(up, formattest.HostOptions{})
		cat, _, err := formattest.CatalogueUpstream(formattest.CatalogueCase{Base: hubURL, Documents: map[string][]byte{path: tc.doc}})
		if err != nil {
			t.Fatal(err)
		}
		for name, read := range map[string]func() error{
			"the fill": func() error { return fillDoc(ctx, path, tc.doc) },
			"a client's read": func() error {
				rq, err := h.NewRequest(ctx, http.MethodGet, path, nil)
				if err != nil {
					t.Fatal(err)
				}
				rq.Params = formats.Params{paramModel: testModel}
				return Format{}.modelInfo(ctx, rq, httptest.NewRecorder())
			},
			"the lookup": func() error {
				_, err := remoteAdapter{}.Package(ctx, cat, testModel, discover.VersionsRequest{Limit: 1})
				return err
			},
			"the card's commit": func() error { _, err := cardCommit(ctx, cat, testModel, ""); return err },
		} {
			if err := read(); tc.refused {
				wantBound(t, name, err, errs.BoundUpstreamDocumentValues, 12)
			} else if err != nil {
				t.Errorf("%s of an info at the bound: %v", name, err)
			}
		}
	}
}

// TestR_HF_016_AnEntryPastAListsBoundIsNotDecoded: with the bounds at three, name 4 of the refs and entry 4 of an upstream's page, of a
// stored page and of a listing over two pages are refused before they are decoded, which the broken JSON there shows; one entry fewer and
// the reader gets to the broken one, which is the upstream's fault. The refs' lists are counted together. Unit tier, microseconds,
// documents of some 400 bytes.
func TestR_HF_016_AnEntryPastAListsBoundIsNotDecoded(t *testing.T) {
	lower(t, &maxRefs, 3)
	lower(t, &maxRemoteEntries, 3)
	refs := func(doc []byte) error { _, err := parseRefs(free(), doc); return err }
	for name, l := range map[string]struct {
		head, entry string
		read        func(doc []byte) error
	}{
		"the refs":              {`{"branches":[`, leastRef, refs},
		"the refs' three lists": {`{"tags":[` + leastRef + `],"converts":[` + leastRef + `],"branches":[`, leastRef, refs},
		"an upstream's page":    {`[`, leastEntry, func(doc []byte) error { _, err := convertPage(free(), doc, nil, nil); return err }},
		"a stored page":         {`{"entries":[`, leastEntry, func(doc []byte) error { return fillDoc(context.Background(), ListingPath(testModel, keptCommit), doc) }},
		"a listing's second page": {`{"entries":[`, leastEntry, func(doc []byte) error {
			b := newListingBuilder(keptCommit)
			if _, err := b.add(free(), []byte(`{"next":"2","entries":[`+strings.ReplaceAll(leastEntry, "#", "")+`]}`)); err != nil {
				t.Fatal(err)
			}
			_, err := b.add(free(), doc)
			return err
		}},
	} {
		n := 3
		switch name {
		case "the refs' three lists":
			n = 1
		case "a listing's second page":
			n = 2
		}
		wantBound(t, name, l.read(listOf(l.head, l.entry, n, `,{broken`)), errs.BoundUpstreamListEntries, 3)
		err := l.read(listOf(l.head, l.entry, n-1, map[bool]string{true: `{broken`, false: `,{broken`}[n == 1]))
		if _, bounded := errs.BoundOf(err); errs.KindOf(err) != errs.UpstreamFailed || bounded {
			t.Errorf("%s: a broken entry within the bound: %v", name, err)
		}
	}
}

// TestR_HF_016_APageEndsAtItsFirstBadEntry: 1 MB of empty objects is refused at the first, an upstream's page, a stored one and the refs
// alike, without room for the others: a page decoded whole cost 221 MB. Unit tier, 1 MB made in the test, some 50 ms; nothing is decoded
// per entry, so the bound holds under the race detector as it does without it.
func TestR_HF_016_APageEndsAtItsFirstBadEntry(t *testing.T) {
	const n, limit = 1 << 20 / 3, 256 << 10
	for name, l := range map[string]struct {
		doc  []byte
		read func(doc []byte) error
	}{
		"an upstream's page": {listOf(`[`, `{}`, n, `]`), func(doc []byte) error { _, err := convertPage(free(), doc, nil, nil); return err }},
		"a stored page":      {listOf(`{"entries":[`, `{}`, n, `]}`), func(doc []byte) error { _, err := newListingBuilder(keptCommit).add(free(), doc); return err }},
		"the refs":           {listOf(`{"branches":[`, `{}`, n, `]}`), func(doc []byte) error { _, err := parseRefs(free(), doc); return err }},
	} {
		var err error
		used := crafted.Allocated(func() { err = l.read(l.doc) })
		if _, bounded := errs.BoundOf(err); errs.KindOf(err) != errs.UpstreamFailed || bounded {
			t.Errorf("%s: %v, want the first entry refused", name, err)
		}
		if used > limit {
			t.Errorf("%s: %d bytes allocated to refuse %d", name, used, len(l.doc))
		}
	}
}

// TestR_HF_016_TheRefsReadAsTheHubWritesThem: a list that is null, a list the format does not know and a target in upper case are taken, and
// a document that is no object, goes on after its value or names no commit is refused. Unit tier, microseconds.
func TestR_HF_016_TheRefsReadAsTheHubWritesThem(t *testing.T) {
	r, err := parseRefs(free(), []byte(`{"tags":null,"pullRequests":[{"x":[1]}],"converts":[],"branches":[{"name":"main","ref":"refs/heads/main","targetCommit":"`+strings.ToUpper(keptCommit)+`"}]}`))
	if err != nil || len(r.Branches) != 1 || r.Branches[0].Name != "main" || r.Tags != nil || len(r.Converts) != 0 {
		t.Errorf("%+v, %v", r, err)
	}
	for _, bad := range []string{``, `[]`, `null`, `{"branches":{}}`, `{"branches":[1]}`, `{"branches":[]}{}`, `{"tags":[{"targetCommit":"v1"}]}`} {
		if _, err := parseRefs(free(), []byte(bad)); errs.KindOf(err) != errs.UpstreamFailed {
			t.Errorf("%s: %v, want a 502", bad, err)
		}
	}
}

// TestR_CUR_007_AHitsTagsAreReadAsFarAsAScreenShowsThem: the tags of an info and a hit are the first 32 that hold text, whatever follows;
// a member that is no list of texts gives none, and gated is read of every form the Hub gives it. Unit tier, microseconds.
func TestR_CUR_007_AHitsTagsAreReadAsFarAsAScreenShowsThem(t *testing.T) {
	got := keywords(listOf(`["", "gguf",`, `"t#"`, 40, `,{broken`))
	if len(got) != discover.MaxKeywords || got[0] != "gguf" || got[1] != "t0" {
		t.Errorf("%d tags, %v", len(got), got)
	}
	if got := keywords([]byte(`["a","b"]`)); !slices.Equal(got, []string{"a", "b"}) {
		t.Errorf("two tags: %v", got)
	}
	for _, none := range []string{``, `null`, `[]`, `"gguf"`, `{"a":1}`, `["a",1]`} {
		if got := keywords([]byte(none)); len(got) != 0 {
			t.Errorf("%s: %v", none, got)
		}
	}
	for member, want := range map[string]bool{``: false, `null`: false, `false`: false, `true`: true, `"auto"`: true, `"manual"`: true, `"false"`: false, `""`: false, `1`: false} {
		if gated([]byte(member)) != want {
			t.Errorf("gated %s: want %v", member, want)
		}
	}
}

// TestR_ARCH_005_WhatIsReadOfAnUpstreamsDocumentIsCharged (Q-HF-189): each reader charges the memory guard for what it keeps, the upstream's
// page while it arrives and the answers of a tree and of a form of paths included, and gives all of it back; a charge the guard refuses is the reader's answer, 503 server_busy, and never a
// document called broken. Unit tier and in-memory host, some 50 ms, documents of up to 40 KB.
func TestR_ARCH_005_WhatIsReadOfAnUpstreamsDocumentIsCharged(t *testing.T) {
	const n = 300
	refs := listOf(`{"branches":[`, `{"name":"b#","targetCommit":"`+keptCommit+`"}`, n, `]}`)
	tree := listOf(`[`, leastEntry, n, `]`)
	page := listOf(`{"entries":[`, leastEntry, n, `]}`)
	info := listOf(`{"sha":"`+keptCommit+`","siblings":[`, `{"rfilename":"f#","xetHash":"0"}`, n, `]}`)
	listing := ListingPath(testModel, keptCommit)
	docs := map[string][]byte{RevisionInfoPath(testModel, keptCommit): info, InfoPath(testModel): info, RefsPath(testModel): refs, listing: page}
	cat, _, err := formattest.CatalogueUpstream(formattest.CatalogueCase{Base: hubURL, Documents: docs})
	if err != nil {
		t.Fatal(err)
	}
	search := &cannedUpstream{answers: map[string]formattest.CannedAnswer{
		searchURL(typeModel, ""): {Status: http.StatusOK, Body: listOf(`[`, `{"id":"acme/m#","tags":["gguf"]}`, n, `]`)},
	}}
	stored := func() portsOf { // a port of its own per read: no listing is cached
		m := &memStore{}
		for path, body := range docs {
			m.docs = append(m.docs, rows.Document{Path: path, Body: body})
		}
		return portsOf{m}
	}
	version := []formats.ViewVersion{{ID: 1, Package: testModel, Version: keptCommit}}
	at := func(ctx context.Context, h *formattest.Host, query string, handler formats.HandlerFunc) error {
		rq, err := h.NewRequest(ctx, http.MethodGet, InfoPath(testModel)+query, nil)
		if err != nil {
			t.Fatal(err)
		}
		rq.Params = formats.Params{paramModel: testModel, paramRev: keptCommit}
		return handler(ctx, rq, httptest.NewRecorder())
	}
	request := func(ctx context.Context, handler formats.HandlerFunc) error { // a host of its own: no listing is cached
		return at(ctx, remoteHost(&formattest.MemRemote{Docs: docs}, formattest.HostOptions{}), "", handler)
	}
	warm := remoteHost(&formattest.MemRemote{Docs: docs}, formattest.HostOptions{})
	if err := at(t.Context(), warm, "", Format{}.tree); err != nil { // its listing is cached: what is charged is the answer
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		least int64
		read  func(ctx context.Context) error
	}{
		"the fill of the refs": {n * refCost, func(ctx context.Context) error { return fillDoc(ctx, RefsPath(testModel), refs) }},
		"the fill of a page":   {int64(len(page)), func(ctx context.Context) error { return fillDoc(ctx, listing, page) }},
		"a page as it arrives": {int64(3 * len(tree)), func(ctx context.Context) error {
			rq, err := http.NewRequestWithContext(ctx, http.MethodGet, hubURL+listing, nil)
			if err != nil {
				t.Fatal(err)
			}
			resp := &http.Response{Request: rq, Header: http.Header{}, Body: io.NopCloser(bytes.NewReader(tree))}
			if err := (remoteAdapter{}).AcceptResponse(formats.Path{Path: listing}, resp); err != nil {
				return err
			}
			_, err = io.Copy(io.Discard, resp.Body)
			_ = resp.Body.Close()
			return err
		}},
		"the refs route":         {n * refCost, func(ctx context.Context) error { return request(ctx, Format{}.refs) }},
		"the tree":               {n * entryCost, func(ctx context.Context) error { return request(ctx, Format{}.tree) }},
		"the answer of a tree":   {int64(2 * len(tree)), func(ctx context.Context) error { return at(ctx, warm, "?recursive=true", Format{}.tree) }},
		"the answer of a folder": {int64(2*len(tree)) + n*childCost, func(ctx context.Context) error { return at(ctx, warm, "", Format{}.tree) }},
		"the answer of a form of paths": {int64(2*len(tree)) + n*childCost, func(ctx context.Context) error {
			form := string(listOf(``, `paths=f#`, n, ``))
			rq, err := warm.NewRequest(ctx, http.MethodPost, InfoPath(testModel)+"/paths-info/"+keptCommit, strings.NewReader(strings.ReplaceAll(form, ",", "&")))
			if err != nil {
				t.Fatal(err)
			}
			return Format{}.pathsInfo(ctx, rq, httptest.NewRecorder())
		}},
		"the info": {int64(len(info)), func(ctx context.Context) error { return request(ctx, Format{}.modelInfo) }},
		"the lookup": {n * refCost, func(ctx context.Context) error {
			_, err := remoteAdapter{}.Package(ctx, cat, testModel, discover.VersionsRequest{Limit: 1})
			return err
		}},
		"a version's plan": {n * entryCost, func(ctx context.Context) error {
			_, _, err := remoteAdapter{}.VersionProbe(ctx, cat, testModel, keptCommit)
			return err
		}},
		"the search": {n * hitCost, func(ctx context.Context) error {
			_, err := remoteAdapter{}.Search(ctx, search, discover.SearchQuery{Text: catalogueSearch, Limit: 2})
			return err
		}},
		"the screens' refs": {n * refCost, func(ctx context.Context) error {
			_, err := viewAdapter{}.Describe(ctx, stored(), version, 0, nil)
			return err
		}},
		"the screens' listing": {n * entryCost, func(ctx context.Context) error {
			_, err := storedListing(ctx, stored().s, 1, testModel, keptCommit)
			return err
		}},
		"the latest commit": {n * refCost, func(ctx context.Context) error { _, err := Format{}.ViewLatest(ctx, stored(), version); return err }},
	} {
		l := &formattest.WorkLedger{}
		if err := c.read(l.In(context.Background())); err != nil || l.Charged < c.least || l.Held != 0 {
			t.Errorf("%s: %v, charged %d and still held %d, want at least %d and 0", name, err, l.Charged, l.Held, c.least)
		}
		l = &formattest.WorkLedger{Refuse: true}
		if e, ok := errs.As(c.read(l.In(context.Background()))); !ok || e.Kind != errs.Unavailable || e.Code != errs.CodeServerBusy {
			t.Errorf("%s without room: %v, want server_busy", name, e)
		}
	}
}

// TestR_REPO_079_ARefsCommitIsListedOnce: a commit that several branches and tags name is one version of the model, in the order the refs
// name the commits first. Unit tier, microseconds; four refs.
func TestR_REPO_079_ARefsCommitIsListedOnce(t *testing.T) {
	ref := func(commit string) []refEntry { return []refEntry{{TargetCommit: commit}} }
	refs := refsDoc{Branches: ref(keptCommit), Tags: append(ref(otherCommit), ref(keptCommit)...), Converts: ref(otherCommit)}
	got, ok := remoteAdapter{}.ListedVersions(formats.Path{Path: RefsPath(testModel)}, "", namedRefs{id: testModel, refs: refs})
	if !ok || !got.Partial || len(got.Packages) != 1 || got.Packages[0].Name != testModel ||
		!slices.Equal(got.Packages[0].Versions, []string{keptCommit, otherCommit}) {
		t.Errorf("%+v, %v", got, ok)
	}
}
