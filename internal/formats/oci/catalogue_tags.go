package oci

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// What the upstream catalogue reads of an image's tags (formats/oci.md R-OCI-038, Q-OCI-354, Q-OCI-355). An image's tags are its
// versions, which the catalogue sorts by the format's order, so a lookup needs them whole; an image with thousands of tags takes many
// pages. Each upstream is read where it tells most per request:
//
//	| Upstream            | Read                                                                  | Per request          |
//	|---------------------|-----------------------------------------------------------------------|----------------------|
//	| Docker Hub          | its Hub API up to wholeTagPages, then the tags list for the rest      | 100, then 10,000     |
//	| Quay                | its API, whole                                                        | 100                  |
//	| ghcr.io, any other  | the tags list                                                         | 1,000 (asked)        |
//
// What is read is gathered through the catalogue's keeper (discover.Gather, Q-CUR-299): the next page of the tab and a retry cost no
// request, and a read the budget stopped reads on from where it stopped.

// tagsGatherKey is the key of an image's tags in the catalogue's keeper.
func tagsGatherKey(name string) string { return "oci-tags\x00" + name }

// tagsRead is what the catalogue read of an image's tags: the operator's API's rows with their facts, then the tags list's names. It is
// kept between calls and never changed once answered: a step reads on into a clone.
type tagsRead struct {
	// facts are the rows of Docker Hub's or Quay's API, newest first; platforms maps the digest of a platform's manifest, without its
	// algorithm, to the tags of its index (Docker Hub, Q-OCI-353).
	facts     []discover.VersionFacts
	platforms map[string][]string
	// apiPages are the API's pages read; apiWhole says they hold every tag of the image.
	apiPages int
	apiWhole bool
	// listed are the tags list's tags read, last where it goes on ("" before its first page).
	listed []string
	last   string
	// whole says that every tag is read.
	whole bool
}

// clone is r, whose slices and map a step may grow without touching r.
func (r *tagsRead) clone() *tagsRead {
	c := *r
	c.facts = slices.Clip(r.facts)
	c.listed = slices.Clip(r.listed)
	c.platforms = make(map[string][]string, len(r.platforms))
	for k, v := range r.platforms {
		c.platforms[k] = slices.Clip(v)
	}
	return &c
}

// empty says that nothing is read yet.
func (r *tagsRead) empty() bool { return r.apiPages == 0 && len(r.listed) == 0 && !r.whole }

// factBytes is what a row of facts counts beside its strings.
const factBytes = 160

// size is r's bytes as the keeper counts them: the rows, the names and the strings' headers.
func (r *tagsRead) size() int64 {
	n := int64(len(r.last)) + 64
	for _, f := range r.facts {
		n += factBytes + int64(len(f.Version)+len(f.Digest))
		for _, p := range f.Platforms {
			n += 16 + int64(len(p))
		}
	}
	for _, t := range r.listed {
		n += 16 + int64(len(t))
	}
	for k, v := range r.platforms {
		n += 16 + int64(len(k))
		for _, t := range v {
			n += 16 + int64(len(t))
		}
	}
	return n
}

// versions are the tags read, each once: the API's rows with their facts, then the tags list's tags the API did not answer, without facts
// (Q-OCI-354). A copy the caller may change.
func (r *tagsRead) versions() []discover.VersionFacts {
	all := make([]discover.VersionFacts, 0, len(r.facts)+len(r.listed))
	seen := make(map[string]bool, len(r.facts)+len(r.listed))
	for _, f := range r.facts {
		if !seen[f.Version] {
			seen[f.Version] = true
			f.Flags, f.Platforms = slices.Clone(f.Flags), slices.Clone(f.Platforms)
			all = append(all, f)
		}
	}
	for _, t := range r.listed {
		if !seen[t] {
			seen[t] = true
			all = append(all, discover.VersionFacts{Version: t})
		}
	}
	return all
}

// gatherTags is the step that reads an image's tags on from what an earlier call read (discover.GatherStep).
func (a remoteAdapter) gatherTags(u discover.Upstream, name string) discover.GatherStep {
	return func(ctx context.Context, from any) (discover.Gathered, error) {
		r := &tagsRead{platforms: map[string][]string{}}
		if prev, ok := from.(*tagsRead); ok {
			r = prev.clone()
		}
		found, err := a.readTagsOn(ctx, u, name, r)
		switch {
		case err == nil && !found:
			return discover.Gathered{}, nil
		case err != nil && (r.empty() || tooManyTags(err)):
			return discover.Gathered{}, err
		}
		return discover.Gathered{V: r, Size: r.size(), Whole: r.whole, Found: true}, err
	}
}

// readTagsOn reads r on until the image's tags are whole; found is false for an image the upstream does not have.
func (a remoteAdapter) readTagsOn(ctx context.Context, u discover.Upstream, name string, r *tagsRead) (found bool, err error) {
	switch presetOf(u.Base()) {
	case presetDockerHub:
		for !r.apiWhole && r.apiPages < wholeTagPages {
			if found, err := hubTagsPage(ctx, u, name, r); err != nil || !found {
				return found, err
			}
		}
	case presetQuay:
		for !r.apiWhole {
			if r.apiPages*quayPageMax >= MaxTaglistEntries {
				return false, errTooManyTags()
			}
			if found, err := quayTagsPage(ctx, u, name, r); err != nil || !found {
				return found, err
			}
		}
	}
	for !r.whole {
		if found, err := a.tagsListPage(ctx, u, name, r); err != nil || !found {
			return found, err
		}
	}
	return true, nil
}

// wholeTagPages bounds the pages of Docker Hub's tags API read to tell the tags' facts (Q-CUR-180, Q-OCI-354): at its page size of 100,
// the 500 newest tags; an image with more gets the rest from the tags list, at 10,000 a request, without facts.
const wholeTagPages = 5

// hubTagsPage reads the next page of an image's tags from Docker Hub's API into r, newest first; found is false for an image the API
// does not have.
func hubTagsPage(ctx context.Context, u discover.Upstream, name string, r *tagsRead) (found bool, err error) {
	ns, image, _ := strings.Cut(name, "/")
	target := &url.URL{Scheme: "https", Host: hubAPI, Path: "/v2/namespaces/" + ns + "/repositories/" + image + "/tags", RawQuery: url.Values{
		"page_size": {strconv.Itoa(hubPageMax)}, "page": {strconv.Itoa(r.apiPages + 1)},
	}.Encode()}
	var a struct {
		Next    *string `json:"next"`
		Results []struct {
			Name        string `json:"name"`
			FullSize    int64  `json:"full_size"`
			LastUpdated string `json:"last_updated"`
			Digest      string `json:"digest"`
			Images      []struct {
				Architecture string  `json:"architecture"`
				OS           string  `json:"os"`
				Variant      *string `json:"variant"`
				Digest       string  `json:"digest"`
			} `json:"images"`
		} `json:"results"`
	}
	if ok, _, err := getJSON(ctx, u, target, &a); err != nil || !ok {
		return false, err
	}
	for _, row := range a.Results {
		f := discover.VersionFacts{Version: row.Name, Published: parseTime(row.LastUpdated), Size: max(row.FullSize, 0), Digest: row.Digest}
		for _, im := range row.Images {
			if d, ok := strings.CutPrefix(im.Digest, "sha256:"); ok && d != strings.TrimPrefix(row.Digest, "sha256:") {
				r.platforms[d] = append(r.platforms[d], row.Name)
			}
			p := im.OS + "/" + im.Architecture
			if im.Variant != nil && *im.Variant != "" {
				p += "/" + *im.Variant
			}
			if im.OS != "" && im.Architecture != "" {
				f.Platforms = append(f.Platforms, p)
			}
		}
		r.facts = append(r.facts, f)
	}
	r.apiPages++
	if a.Next == nil || *a.Next == "" || len(a.Results) == 0 {
		r.apiWhole, r.whole = true, true
	}
	return true, nil
}

// quayTagsPage reads the next page of an image's active tags from Quay's API into r; found is false for an image the API does not have.
func quayTagsPage(ctx context.Context, u discover.Upstream, name string, r *tagsRead) (found bool, err error) {
	target := originURL(u.Base(), "/api/v1/repository/"+name+"/tag/", url.Values{
		"limit": {strconv.Itoa(quayPageMax)}, "page": {strconv.Itoa(r.apiPages + 1)}, "onlyActiveTags": {"true"},
	})
	var a struct {
		Tags []struct {
			Name           string `json:"name"`
			ManifestDigest string `json:"manifest_digest"`
			LastModified   string `json:"last_modified"`
			Size           int64  `json:"size"`
		} `json:"tags"`
		HasAdditional bool `json:"has_additional"`
	}
	if ok, _, err := getJSON(ctx, u, target, &a); err != nil || !ok {
		return false, err
	}
	for _, t := range a.Tags {
		f := discover.VersionFacts{Version: t.Name, Size: max(t.Size, 0), Digest: t.ManifestDigest}
		if ts, err := time.Parse("Mon, 02 Jan 2006 15:04:05 -0700", t.LastModified); err == nil {
			f.Published = ts.UTC()
		}
		r.facts = append(r.facts, f)
	}
	r.apiPages++
	if !a.HasAdditional || len(a.Tags) == 0 {
		r.apiWhole, r.whole = true, true
	}
	return true, nil
}

// tagsPageOf is the n a tags list is asked for (Q-OCI-355): Docker Hub answers 10,000 tags a page; ghcr.io answers at most 1,000 and Quay
// 100 whatever n asks (measured on 2026-12-19), and a registry without a preset is asked for the 1,000 the mirror asks for.
func tagsPageOf(base *url.URL) int {
	if presetOf(base) == presetDockerHub {
		return hubListPage
	}
	return tagsPage
}

// hubListPage is the n of a tags list on Docker Hub.
const hubListPage = 10_000

// tagsListPage reads the next page of an image's tags list into r, following the Link; found is false for an image the upstream does
// not have: a 404, or the 401 a registry answers to a valid token for an image that does not exist (Q-OCI-127). More than
// MaxTaglistEntries tags answer too_many_tags (R-OCI-020).
func (a remoteAdapter) tagsListPage(ctx context.Context, u discover.Upstream, name string, r *tagsRead) (found bool, err error) {
	resp, err := u.Get(ctx, tagsListURL(u.Base(), name, r.last), "application/json", MaxDocumentBytes)
	if err != nil {
		return false, err
	}
	switch {
	case resp.Status == http.StatusNotFound,
		resp.Status == http.StatusUnauthorized && a.StoodMissing(formats.Path{Path: TaglistPath(name)}, resp.Header):
		return false, nil
	case resp.Status != http.StatusOK:
		return false, errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, fmt.Sprintf("The upstream answered %d for the tags list of an image.", resp.Status))
	}
	doc, err := parseTaglist(resp.Body)
	if err != nil {
		return false, err
	}
	r.listed = append(r.listed, doc.Tags...)
	if len(r.listed) > MaxTaglistEntries {
		return false, errTooManyTags()
	}
	next, more := nextLast(resp.Header, "")
	if more && next == "" && len(doc.Tags) > 0 {
		next = doc.Tags[len(doc.Tags)-1]
	}
	if !more || len(doc.Tags) == 0 || next == r.last {
		r.whole = true
		return true, nil
	}
	r.last = next
	return true, nil
}

func errTooManyTags() error {
	return errs.E(errs.UpstreamFailed, errs.CodeUpstreamItemTooLarge, "too_many_tags: the image has more than 100,000 tags")
}

func tooManyTags(err error) bool {
	ee, ok := errs.As(err)
	return ok && ee.Code == errs.CodeUpstreamItemTooLarge
}

// readStopped says that err stopped a read the next call can go on with (Q-CUR-299): the catalogue's budget, the upstream's rate limit
// or the call's time.
func readStopped(err error) bool {
	if _, ok := discover.AsRateLimited(err); ok {
		return true
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	ee, ok := errs.As(err)
	return ok && ee.Code == errs.CodeCatalogueBudgetExhausted
}
