package nuget

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"strconv"

	"github.com/guided-traffic/quader/internal/qname"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/nuget/merge"
	"github.com/guided-traffic/quader/internal/formats/nuget/remote"
	"github.com/guided-traffic/quader/internal/workmem"
)

// The documents a remote member of a virtual repository hands to the merge (R-NUGET-017,
// Q-NUGET-82). The virtual engine asks the remote member for the document at the merged path
// and hands over what the remote stores there: the upstream's bytes as they came (R-NUGET-015),
// gzip-coded when the upstream's blob carries the coding, and for the registration the index
// alone. The merge needs every version of the member, so the adapter reads the member's
// registration the way the remote's own handler reads it: the stored index, inflated, and the
// pages the index does not inline, through the member's remote engine, converted with the
// remote's conversion. A version therefore shows the same entry through the remote repository and
// through the virtual repository, and an ID with 128 or more versions upstream is merged whole.

// remoteMemberPart reads the entries of a remote member d for a merge of kind: its version list or its registration, or for a member
// whose upstream speaks v2 the feed of the ID, whose first page the member hands over for either (v2MergedPage, R-NUGET-047).
func (f *Format) remoteMemberPart(ctx context.Context, rq *formats.Request, d formats.MemberDocument, kind merge.Kind, lowerID string, b *remote.Budget) ([]merge.Entry, error) {
	if remote.StoredXML(d.Doc) {
		return f.remoteV2MemberEntries(ctx, rq, d, kind, lowerID, b)
	}
	if kind == merge.Flat {
		return remoteFlatEntries(d.Doc, b.Meter())
	}
	return f.remoteMemberEntries(ctx, rq, d, lowerID, b)
}

// remoteV2MemberEntries reads the feed of lowerID that a remote member of a v2 upstream holds: the first page d carries and each page
// the one before names, read through the member as the request derived for it, so the member's populate right decides whether a page
// it has not stored may be fetched (R-AUTHZ-008); a member the caller may not fill contributes the pages it has stored. The pages are
// read within the merge's budget and the bounds of one ID's feed (Q-NUGET-237), and converted with the remote's conversion, so a
// version shows the same entry through the remote and through the virtual repository; an entry keeps the SHA-512 its upstream
// announced. The version list of the merge needs the versions alone. A feed read whole is the upstream's listing of the ID
// (recordV2Listing).
func (f *Format) remoteV2MemberEntries(ctx context.Context, rq *formats.Request, d formats.MemberDocument, kind merge.Kind, lowerID string, b *remote.Budget) ([]merge.Entry, error) {
	member, err := memberRequest(rq, d.Member.Name)
	if err != nil {
		return nil, err
	}
	origin, err := upstreamOf(member)
	if err != nil {
		return nil, err
	}
	c := remote.NewCollector(lowerID, b.Meter())
	hashes := map[string][]byte{}
	h := sha256.New()
	raw, whole, pages, size := d.Doc, true, 0, int64(0)
	for {
		if size += int64(len(raw)); size > remote.MaxV2FeedBytes {
			return nil, errs.E(errs.UpstreamFailed, errs.CodeUpstreamItemTooLarge,
				"The pages of the upstream's NuGet v2 feed of "+lowerID+" are together larger than the bound of one ID's feed.",
				errs.WithBound(errs.BoundUpstreamDocumentBytes, remote.MaxV2FeedBytes, size))
		}
		page, err := b.V2Page(raw, lowerID, origin)
		if err != nil {
			return nil, err
		}
		h.Write(raw)
		pages++
		if err := c.Add(page.Leaves); err != nil {
			return nil, err
		}
		for v, sum := range page.Hashes {
			if _, seen := hashes[v]; !seen {
				hashes[v] = sum
			}
		}
		if page.Next == nil {
			break
		}
		if pages >= remote.MaxV2Pages {
			return nil, errs.E(errs.UpstreamFailed, errs.CodeNuGetInvalidUpstreamDocument,
				"The upstream's NuGet v2 feed of "+lowerID+" has more than "+strconv.Itoa(remote.MaxV2Pages)+" pages; Quader reads at most that many of one ID.")
		}
		doc, err := storedDocument(ctx, member, V2PagePath(lowerID, pages))
		if e, ok := errs.As(err); ok && d.Restricted && e.Kind == errs.Forbidden && e.Code == errs.CodePopulateNotPermitted {
			whole = false // the pages the member has stored are what it contributes; the merge lists its cached versions only
			break
		}
		if errs.KindOf(err) == errs.NotFound {
			return nil, errs.E(errs.UpstreamFailed, errs.CodeNuGetInvalidUpstreamDocument,
				"A page of the upstream's NuGet v2 feed of "+lowerID+" names a next page the upstream does not have.")
		}
		if err != nil {
			return nil, err
		}
		if raw, err = doc.Bytes(ctx); err != nil {
			return nil, err
		}
	}
	vs := c.Versions()
	if whole {
		recordV2Listing(ctx, member, lowerID, "merge/"+hex.EncodeToString(h.Sum(nil)), pages, vs)
	}
	entries := merge.FromRemote(vs)
	for i := range entries {
		if kind == merge.Flat {
			entries[i] = merge.Entry{Version: entries[i].Version}
			continue
		}
		entries[i].SHA512 = hashes[entries[i].Version]
	}
	return entries, nil
}

// remoteFlatEntries reads a remote member's version list as the remote reads it, within its bounds
// (Q-NUGET-107).
func remoteFlatEntries(doc []byte, m *workmem.Meter) ([]merge.Entry, error) {
	list, err := remote.VersionListBounded(doc, MaxDocumentBytes, remote.MaxLeaves, m)
	if err != nil {
		return nil, err
	}
	return merge.FlatEntries(list), nil
}

// remoteMemberEntries reads the registration of the ID lowerID that the remote member d holds:
// the stored index d carries and the pages it lists by address, read through the member as the
// request derived for it (Request.Member), so the member's populate right decides whether a page
// the member has not stored may be fetched (R-AUTHZ-008). A member the caller may not fill
// contributes the leaves of the pages it has stored; the merge lists only its cached versions
// anyway. The budget is the merge's, shared by its remote members (Q-NUGET-83); a member failure
// a page or the budget meets leaves the member out of the merge (ADR-325).
func (f *Format) remoteMemberEntries(ctx context.Context, rq *formats.Request, d formats.MemberDocument, lowerID string, b *remote.Budget) ([]merge.Entry, error) {
	idx, err := b.Index(d.Doc)
	if err != nil {
		return nil, err
	}
	bounds, err := boundsOf(idx)
	if err != nil {
		return nil, err
	}
	var pages []*formats.RemoteDocument
	if len(bounds) > 0 {
		member, err := memberRequest(rq, d.Member.Name)
		if err != nil {
			return nil, err
		}
		if pages, err = storedPages(ctx, member, lowerID, bounds, d.Restricted); err != nil {
			return nil, err
		}
	}
	vs, err := registrationVersions(ctx, lowerID, idx, pages, b)
	if err != nil {
		return nil, err
	}
	return merge.FromRemote(vs), nil
}

// memberRequest is the request derived for the member key of the request's virtual repository,
// found by key among its members. The merge of the registration and the search of a remote
// member both use it; a key that is no member is an internal error, never an omission.
func memberRequest(rq *formats.Request, key qname.Repo) (*formats.Request, error) {
	for _, m := range rq.Repo.Members() {
		if m.Name == key {
			return rq.Member(&m)
		}
	}
	return nil, errs.E(errs.Internal, errs.CodeInternal, "A member the virtual repository does not have was asked for.")
}
