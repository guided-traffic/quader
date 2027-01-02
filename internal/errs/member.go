package errs

import (
	"maps"
	"net/http"
	"strings"
)

// The two lists that let the walk of a virtual read go on past a member, the one rule of every format: the engine that npm, NuGet,
// Ansible Galaxy and generic files resolve through (internal/virtual), OCI's own walk (internal/formats/oci) and the files address of a
// virtual repository (internal/files, storage.md Q-STOR-21500) ask them (repositories-and-proxy.md R-REPO-019 steps 4 and 7,
// formats/oci.md Q-OCI-245). An answer neither names ends the walk with that answer: a block of the vulnerability scanning, the malware
// gate or the signature gate, a gate's pending answer, and any refusal or 503 written later. An item a member's format holds back is
// the third thing it goes on past ([IsHeldBack]). The lists live here because a format may import errs and not the engine (R-ARCH-008).

// IsMemberMiss reports whether a member's answer is a miss the walk names, "this member does not have it" for the caller: a 404 of
// any code (a 404 says that nothing exists for the caller, R-AUTHZ-016), a read the caller may not make in the member (403 forbidden:
// an unreadable member is skipped and never turns the answer into 403, R-AUTHZ-009 rules 2 and 8), or a fill of its cache the caller
// may not make (403 populate_not_permitted, R-AUTHZ-008), or a refusal of the member's delivery rules (403 not_allowed_in_repository,
// remote-curation.md R-CUR-004, Q-CUR-8): another member may deliver it under its own rules. The walk keeps the first such refusal as its
// answer when nothing serves the request and no member failed ([IsRuleRefusal]).
func IsMemberMiss(err error) bool {
	e, ok := As(err)
	if !ok {
		return false
	}
	switch e.Kind {
	case NotFound:
		return true
	case Forbidden:
		return e.Code == CodeForbidden || e.Code == CodePopulateNotPermitted || e.Code == CodeNotAllowedInRepository
	}
	return false
}

// IsRuleRefusal reports whether a member's answer is the refusal of its delivery rules (403 not_allowed_in_repository): a miss of the
// walk whose first one is the answer when nothing serves the request, before 404, because "not found" would hide the act that changes
// the answer (R-REPO-019 step 7, Q-CUR-8).
func IsRuleRefusal(err error) bool {
	e, ok := As(err)
	return ok && e.Kind == Forbidden && e.Code == CodeNotAllowedInRepository
}

// IsHeldBack reports whether a member's answer holds back an item it stores until its format's check of it was made, which this request
// may not have made: 403 populate_not_permitted for an item the member's cache holds (formats/go.md Q-GO-5321), or a refusal its format
// marked ([WithHeldBack], Q-GO-17100). The walk goes on past a remote member's, and the first such answer or refusal by delivery rules
// is the answer when nothing serves the request and no member failed (R-REPO-019 step 7).
func IsHeldBack(err error) bool {
	e, ok := As(err)
	return ok && (e.heldBack || e.Code == CodePopulateNotPermitted)
}

// IsMemberFailure reports whether a member's answer is a failure the walk names, "this member could not be asked": its upstream could
// not be used (502 and 504, every code of R-REPO-029), is assumed offline, asked for a pause or rate limits Quader, every fetch slot stayed busy, its pace has no turn, its
// stored object is lost (content_unavailable or blob_unreadable, Q-REPO-205), a dependency answers 503 unavailable, or the object store
// did not take the document that names the item ([WithMemberFailure], Q-REPO-15560). The walk goes on, and the first
// such failure is the answer when no member serves the item (R-REPO-019 step 7). Any other 503 ends the walk: a gate's pending answer
// (the member holds the item and decides, R-MAL-018, signatures.md R-SIG-065) and a 503 of the replica's own database, which is no
// statement about the member.
func IsMemberFailure(err error) bool {
	e, ok := As(err)
	if !ok {
		return false
	}
	if e.memberFailure {
		return true
	}
	switch e.Kind {
	case UpstreamFailed, UpstreamTimeout:
		return true
	}
	switch e.Code {
	case CodeUpstreamAssumedOffline, CodeUpstreamPause, CodeUpstreamRateLimited, CodeFetchQueueTimeout, CodeUpstreamPaced, CodeContentUnavailable, CodeBlobUnreadable, CodeUnavailable:
		return true
	}
	return false
}

// ContentLost reports whether err refuses a stored file because no stored copy of its blob can be read: content_unavailable (a
// missing copy, or a remote that could not fetch it again) or blob_unreadable (every copy damaged, storage.md Q-STOR-846). A remote
// repository treats such a file as a cache miss and fetches it again (repositories-and-proxy.md Q-REPO-202); a local one answers it.
func ContentLost(err error) bool {
	e, ok := As(err)
	return ok && (e.Code == CodeContentUnavailable || e.Code == CodeBlobUnreadable)
}

// LostUnfilled is the answer of a stored file that is lost, whose fetch could not be prepared for err: lost, the file's own, so that it is
// never answered as a file that does not exist, and err where that is the caller's limit (repositories-and-proxy.md R-REPO-025,
// usage-and-limits.md R-LIM-022). Where the upstream's documents do not name the file, the answer says so; asked is false for a request that
// reads the cache alone, whose 404 says nothing of the upstream.
func LostUnfilled(lost, err error, asked bool) error {
	if KindOf(err) == RateLimited {
		return err
	}
	e, ok := As(lost)
	if !ok || !asked || !IsUpstreamNotFound(err) {
		return lost
	}
	for _, damage := range []string{CopiesMissing, CopiesDamaged} {
		if strings.HasPrefix(e.Detail, damage) {
			return E(Unavailable, CodeContentUnavailable, damage+" and the upstream no longer lists it; retry later.",
				WithRequestRef(e.Ref), WithRetryAfter(ContentMissingRetryAfter), WithCause(lost))
		}
	}
	return lost
}

// AsAddressed words a member's refusal or failure as the answer of repo, the virtual repository the caller addressed, for an endpoint
// with exposure rules, where no answer names a member (endpoints.md R-EP-018, Q-EP-56). The kind, the code, Retry-After and the headers
// stay, and so do the extension members that name nothing of the installation (the advisory of a blocked download), so a client acts on it
// as before; the detail names repo and the code's title; err stays the cause, which the log and the record of a refusal read and no
// client does. A 404 is returned as it is, for the caller to put its own in its place, and so is an error that is no [Error], whose
// answer has no detail. Asked twice it gives the same answer.
func AsAddressed(err error, repo string) error {
	e, ok := As(err)
	if !ok || e.Kind == NotFound {
		return err
	}
	title := http.StatusText(e.Status())
	if info, found := Lookup(e.Code); found {
		title = info.Title
	}
	out := E(e.Kind, e.Code, repo+" could not answer the request: "+strings.ToLower(title)+".", WithCause(err), WithRetryAfter(e.RetryAfter))
	out.Headers = maps.Clone(e.Headers)
	out.Extensions = e.sharedExtensions()
	return out
}
