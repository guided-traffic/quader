package conan

import (
	"context"
	"errors"
	"net/url"
	"strconv"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/conan/refs"
	"github.com/guided-traffic/quader/internal/formats/searchguard"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/workmem"
)

// searchTTL is how long a remote keeps an answer of its upstream's recipe search (Q-CONAN-22).
const searchTTL = time.Minute

// cacheStatusPartial marks an answer made without the upstream (R-REPO-047).
const cacheStatusPartial = "quader; detail=partial"

// searchUpstream is the recipe search of a remote (R-CONAN-019): the upstream's answer to the client's pattern, what the pattern matches and
// the caller may read of it, with the references the remote holds and the upstream names no more. An upstream that cannot answer leaves the
// held references, partial; its failure is the answer where the remote holds none. A pattern that is kept away from the upstream (away,
// keptAway) is answered from the held references as well.
func searchUpstream(ctx context.Context, rq *formats.Request, st Store, p refs.Pattern, all, away bool) (out []refs.Ref, partial bool, err error) {
	if from, to := p.Names(); from == to {
		return nil, false, nil // the pattern matches no reference
	}
	held, err := searchRows(ctx, rq, st, p, all)
	if err != nil || away {
		return held, away, err
	}
	up, err := askUpstream(ctx, rq, p)
	if err != nil {
		if len(held) == 0 && !errors.Is(err, formats.ErrOffline) {
			return nil, false, err
		}
		return held, true, nil
	}
	ok, err := readable(ctx, rq, up, all)
	if err != nil {
		return nil, false, err
	}
	out, seen := held, make(map[refs.Ref]bool, len(held)+len(up))
	for _, r := range held {
		seen[r] = true
	}
	for i, r := range up {
		if ok[i] && !seen[r] {
			seen[r] = true
			out = append(out, r)
		}
	}
	if len(out) > maxReferences {
		return nil, false, searchTooLarge()
	}
	return out, false, nil
}

// keptAway reports whether the search guard keeps a pattern over several names from the member's upstream (R-CUR-002, R-CONAN-019): a word
// it spells of a name is kept away from the member. A pattern of one name is the query's package, which the host judges exactly
// (formats.Query.Package): a blocked boost-* keeps no search for boost from the upstream.
func keptAway(ctx context.Context, rq *formats.Request, member formats.RepoRef, p refs.Pattern) (bool, error) {
	if oneName(p) != "" {
		return false, nil
	}
	return searchguard.KeepsAway(ctx, rq, member, p.NameWords())
}

// askUpstream passes the client's pattern to the upstream and reads the references it answers; one that is no reference of Conan 2 or that
// the pattern does not match is left out. An upstream that answers 404 has none.
func askUpstream(ctx context.Context, rq *formats.Request, p refs.Pattern) ([]refs.Ref, error) {
	q, params := rq.URL.Query(), url.Values{}
	for _, k := range []string{queryPattern, queryIgnoreCase} {
		if q.Has(k) {
			params.Set(k, q.Get(k))
		}
	}
	res, err := rq.Host.Remote().Query(ctx, rq, formats.Query{Path: formats.Path{Path: pathSearch}, Params: params, TTL: searchTTL, Package: oneName(p)})
	if e, ok := errs.As(err); ok && e.Kind == errs.NotFound {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	m := workmem.NewMeter(ctx, untrusted.ListingStep)
	defer m.Release()
	list, listed, err := readResults(res.Body, m)
	if err != nil {
		return nil, err
	}
	if listed > maxAnswerEntries {
		return nil, tooManyReferences(listed)
	}
	out := list[:0]
	for _, r := range list {
		if p.Match(r) {
			out = append(out, r)
		}
	}
	return out, nil
}

// refBytes is what a reference that was read takes beside its text: the headers of its four parts.
const refBytes = 64

// oneName is the name a pattern asks for where it names one, "" for a pattern over several.
func oneName(p refs.Pattern) string {
	if from, to := p.Names(); to == from+"\x01" && validName(from) {
		return from
	}
	return ""
}

// tooManyReferences is the 502 of a search that names n recipes, above the bound, where a part of them is no answer.
func tooManyReferences(n int) error {
	return errs.E(errs.UpstreamFailed, errs.CodeUpstreamError,
		"The upstream's answer to the search names more than "+strconv.Itoa(maxAnswerEntries)+" recipes, the most Quader reads.", pastEntries(n))
}

// readResults reads an upstream's recipe search, whose answer takes no number of hits: its first maxAnswerEntries references, those of
// another form than Conan 2's left out, and how many it lists. Each is charged to m before it is read (Q-CONAN-34970).
func readResults(body []byte, m *workmem.Meter) (found []refs.Ref, listed int, err error) {
	if n := int64(len(body)); n > maxAnswerBytes {
		return nil, 0, answerTooLarge(n, maxAnswerBytes)
	}
	results, listed, err := untrusted.ReadListing[string](body, untrusted.Listing{List: "results", First: maxAnswerEntries}, m)
	if err != nil && !untrusted.IsRefused(err) && !untrusted.IsTooLarge(err) {
		return nil, 0, err
	}
	if err != nil || listed < 0 {
		return nil, 0, errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The upstream's answer to the search is not one of a Conan remote.", errs.WithCause(err))
	}
	if err := m.Add(int64(len(results)) * refBytes); err != nil {
		return nil, 0, err
	}
	found = make([]refs.Ref, 0, len(results))
	for _, s := range results {
		if r, err := refs.ParseResult(s); err == nil {
			found = append(found, r)
		}
	}
	return found, listed, nil
}
