package bastionmain

import (
	"context"
	"net/netip"
	"time"

	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/limits"
)

// Recognition is the result of recognizing a request of a Bastion (R-BAS-008, Q-BAS-25): the request carried a
// valid `bst` token of a registration, in Quader-Bastion-Authorization on a forwarded request or in
// Authorization on an interface route. A request with Quader-Bastion-* headers and no valid token is served as
// an ordinary request and carries no Recognition; one with an invalid token is answered 401
// bastion_token_invalid before it gets this far.
//
// The recognition stage (work package 2) stores it with [WithRecognition]. Nothing else may: a Recognition in
// a context is the proof that the token was checked, which the shared authorization step of the interface
// routes and the marking rely on.
type Recognition struct {
	// Bastion is the registration's name and BastionID its principal ID.
	Bastion   string
	BastionID string
	// TokenID is the ID of the Bastion token that authenticated the request and TokenExpiresAt its expiry
	// (the handshake reports both, R-BAS-010).
	TokenID        string
	TokenExpiresAt time.Time
	// Interface is the interface version the request announced; recognition requires it to equal
	// iface.InterfaceVersion, so after recognition the two are the same number.
	Interface int
	// Replica is the Quader-Bastion-Replica header, empty when absent.
	Replica string
	// Route is true on a route of the interface (below iface.PathPrefix): the token was taken from
	// Authorization and the request is no forwarded read. False on a forwarded request, which the caller's
	// own credential decides (R-BAS-005).
	Route bool
	// Offer is the Bastion's offer to take a handover per blob instead of the bytes (R-BAS-072): the value of
	// Quader-Bastion-Handover on a forwarded GET, read by the recognition stage. Offered is false when the forward carried no
	// offer, more than one, or a value iface.ParseHandoverOffer refuses (no offer, R-BAS-073), and on every other request. The
	// header itself never reaches a stage behind the recognition: the serve point reads the offer from here alone
	// (storage.md R-STOR-095 step 1).
	Offer   iface.HandoverOffer
	Offered bool
	// ForHead is true on a forwarded GET that the Bastion sent to answer a caller's HEAD from what it keeps (R-BAS-021, Q-BAS-479):
	// Quader-Bastion-For-Head with its one value, read by the recognition stage like the offer and removed from the request. The
	// answer is the GET's, marking included; the download recording skips it ([ForHead]).
	ForHead bool
	// Source is the Bastion's ask for the stored file a route's answer is computed from (R-BAS-021, Q-BAS-570): the value of
	// Quader-Bastion-Source on a forwarded GET, read by the recognition stage like the offer and removed from the request. Sourced is
	// false when the forward carried none or a value iface.SourceAskFrom refuses. A format reads it through formats.Request's
	// SourceMaxBytes ([SourceMaxBytes]); the answer of the source is marked artifact and counts no download ([NoDownload]).
	Source  iface.SourceAsk
	Sourced bool
	// FromEgress is true when the request came from one of the networks its registration lists as the addresses its Bastion
	// connects from (R-BAS-017, Q-BAS-334): the address is the one stage 5 resolved with server.trusted_proxies, before anything
	// the Bastion forwards counts. Only then do the caller's address and host a forward carries count, and the client address of a
	// check (Q-BAS-430, Q-BAS-432); otherwise the request is the Bastion's own, from the address it came from.
	FromEgress bool
	// EgressListed is true when the registration lists a network at all: an address outside an empty list is no finding.
	EgressListed bool
	// From is the address the request came from, the one FromEgress was decided on: stage 5's, before anything the Bastion
	// forwards counts.
	From netip.Addr
}

// Egress says where the request came from: [EgressListed], [EgressUnlisted] or, of a registration that lists no network, [EgressNone].
func (r Recognition) Egress() string {
	switch {
	case r.FromEgress:
		return EgressListed
	case r.EgressListed:
		return EgressUnlisted
	}
	return EgressNone
}

// Caller is the address a Bastion's word about one of its callers counts for (R-BAS-017, Q-BAS-430, Q-BAS-432): named, the address
// the Bastion reports, when the request came from its registration's networks, and the address the request came from otherwise. The
// check's client address (Caller), the download events' client address (CallerAddress) and the address of an anonymous usage row
// (CallerPrefix) are decided here and nowhere else.
func (r Recognition) Caller(named netip.Addr) netip.Addr {
	if r.FromEgress {
		return named
	}
	return r.From
}

// CallerAddress is [Recognition.Caller] for the address in text form a download event names (R-BAS-016): the text as the Bastion
// wrote it, or the address the request came from ("" when it has none).
func (r Recognition) CallerAddress(named string) string {
	switch {
	case r.FromEgress:
		return named
	case r.From.IsValid():
		return r.From.String()
	}
	return ""
}

// CallerPrefix is [Recognition.Caller] for the address of an anonymous usage row, its subject anonymous:<prefix> (R-BAS-096): the
// prefix as the Bastion wrote it, or the prefix of the address the request came from (limits.AddressPrefix).
func (r Recognition) CallerPrefix(named string) string {
	if r.FromEgress {
		return named
	}
	return limits.AddressPrefix(r.From)
}

type recognitionKey struct{}

// WithRecognition returns ctx carrying rec. Only the recognition stage calls it.
func WithRecognition(ctx context.Context, rec Recognition) context.Context {
	return context.WithValue(ctx, recognitionKey{}, rec)
}

// RecognitionFrom returns the recognition of the request, if it is a Bastion request.
func RecognitionFrom(ctx context.Context) (Recognition, bool) {
	rec, ok := ctx.Value(recognitionKey{}).(Recognition)
	return rec, ok
}

// ForHead reports whether the request is a recognized forward that a Bastion sent as a GET to answer a caller's HEAD of a document
// (R-BAS-059, Q-BAS-479): its answer is no download, so the download statistics, the repository's activity, the event
// artifact.downloaded and the download figures of the limits leave it out, as they leave out a HEAD. The statement holds only once
// the request matched a route of a document (Q-BAS-482): a Bastion sends it for nothing else, and on a download route, or before the
// route is known, the GET counts as the download it is, so that a Bastion token never takes an artifact's download out of the
// count or out of the download figures. Nor does it hold once the host noted that it serves a stored file as a download ([NoteDownload],
// Q-BAS-96610), which a route of a document can do. Any other request, and a request with the header that is no recognized forward, reports
// false. It is read where a download is counted, never earlier, because the route is known only after the limits' stage.
func ForHead(ctx context.Context) bool {
	rec, ok := RecognitionFrom(ctx)
	a := absenceFrom(ctx)
	return ok && !rec.Route && rec.ForHead && a.documentRoute() && !a.Downloads()
}

// SourceMaxBytes is the largest stored file the request's Bastion takes as the source of a route's answer (R-BAS-021, Q-BAS-570):
// the size of the ask of a recognized forward that carried one, 0 on every other request. The dispatcher hands it to the format as
// formats.Request.SourceMaxBytes.
func SourceMaxBytes(ctx context.Context) int64 {
	rec, ok := RecognitionFrom(ctx)
	if !ok || rec.Route || !rec.Sourced {
		return 0
	}
	return rec.Source.MaxSize
}

// NoDownload reports whether the answer of a request is no download although it serves the content (items.Options.NoDownload): the
// GET a Bastion sends for a caller's HEAD of a document ([ForHead]), and the stored file a Bastion asked for as the source of a
// volatile route's answer (Q-BAS-570), a Xet xorb, whose download the main installation counts at the reconstruction
// (formats/huggingface.md Q-HF-101). The statement about a source holds only once the request matched a volatile route: a download
// route's answer counts as the download it is, whatever a Bastion asked.
func NoDownload(ctx context.Context) bool {
	if ForHead(ctx) {
		return true
	}
	rec, ok := RecognitionFrom(ctx)
	return ok && !rec.Route && rec.Sourced && absenceFrom(ctx).volatileRoute()
}

// StatesForHead reports whether the request is a recognized forward that carried the statement of a HEAD, whatever its route: the
// limits' stage, which runs before the route is known, asks it to decide whether to ask [ForHead] later at all.
func StatesForHead(ctx context.Context) bool {
	rec, ok := RecognitionFrom(ctx)
	return ok && !rec.Route && rec.ForHead
}
