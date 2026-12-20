package conan

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/conan/refs"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// searchTTL is how long a remote keeps an answer of its upstream's recipe search (Q-CONAN-22).
const searchTTL = time.Minute

// cacheStatusPartial marks an answer made without the upstream (R-REPO-047).
const cacheStatusPartial = "quader; detail=partial"

// searchUpstream is the recipe search of a remote (R-CONAN-019): the upstream's answer to the client's pattern, what the pattern matches and
// the caller may read of it, with the references the remote holds and the upstream names no more. An upstream that cannot answer leaves the
// held references, marked partial; its failure is the answer where the remote holds none.
func searchUpstream(w http.ResponseWriter) func(context.Context, *formats.Request, Store, refs.Pattern, bool) ([]refs.Ref, error) {
	return func(ctx context.Context, rq *formats.Request, st Store, p refs.Pattern, all bool) ([]refs.Ref, error) {
		if from, to := p.Names(); from == to {
			return nil, nil // the pattern matches no reference
		}
		held, err := searchRows(ctx, rq, st, p, all)
		if err != nil {
			return nil, err
		}
		up, err := askUpstream(ctx, rq, p)
		if err != nil {
			if len(held) == 0 && !errors.Is(err, formats.ErrOffline) {
				return nil, err
			}
			w.Header().Set("Cache-Status", cacheStatusPartial)
			return held, nil
		}
		ok, err := readable(ctx, rq, up, all)
		if err != nil {
			return nil, err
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
			return nil, searchTooLarge()
		}
		return out, nil
	}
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
	list, err := readResults(res.Body)
	if err != nil {
		return nil, err
	}
	out := list[:0]
	for _, r := range list {
		if p.Match(r) {
			out = append(out, r)
		}
	}
	return out, nil
}

// oneName is the name a pattern asks for where it names one, "" for a pattern over several.
func oneName(p refs.Pattern) string {
	if from, to := p.Names(); to == from+"\x01" && validName(from) {
		return from
	}
	return ""
}

// readResults reads an upstream's recipe search: its references, those of another form than Conan 2's left out.
func readResults(body []byte) ([]refs.Ref, error) {
	if len(body) > maxAnswerBytes {
		return nil, answerTooLarge()
	}
	var in struct {
		Results []string `json:"results"`
	}
	lim := untrusted.DefaultLimits()
	lim.DocumentBytes = maxAnswerBytes
	if err := untrusted.UnmarshalJSON(body, lim, &in); err != nil || in.Results == nil || len(in.Results) > maxAnswerEntries {
		return nil, errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The upstream's answer to the search is not one of a Conan remote.")
	}
	out := make([]refs.Ref, 0, len(in.Results))
	for _, s := range in.Results {
		if r, err := refs.ParseResult(s); err == nil {
			out = append(out, r)
		}
	}
	return out, nil
}
