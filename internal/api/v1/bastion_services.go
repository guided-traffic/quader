package v1

import (
	"context"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/bastionmain"
	"github.com/guided-traffic/quader/internal/bastionmain/catalogue"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/httpserver"
	httpcaller "github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/qname"
)

// BastionServices are what the operations of the Bastion interface need (R-BAS-010, R-BAS-011, R-BAS-015,
// R-BAS-016). The composition root fills it; a member that is nil answers the operations that need it with
// 503 unavailable instead of a panic.
type BastionServices struct {
	// Config is the bastions section: the bounds of the feed and the intake.
	Config config.Bastions
	// Release is the release of this installation and BaseURL its server.base_url (the handshake's
	// installation member).
	Release string
	BaseURL string
	// AnonymousReads reports whether an anonymous request reads anything through the Bastion registration (its principal ID):
	// the registration distributes some repository whose artifacts are `public`, and the default endpoint's own rule admits requests
	// without a credential (R-AUTH-037, R-BAS-010, Q-BAS-522).
	AnonymousReads func(ctx context.Context, bastionID string) bool
	// Authenticate is the authentication stage of the default endpoint without the Bastion short-circuit:
	// the check runs the caller's credential through it exactly as a direct request is (R-AUTH-023,
	// R-AUTH-038). The request it gets carries the caller's address in its context.
	Authenticate func(*http.Request) (httpcaller.Principal, error)
	// Shapes computes the read shapes (work package 3).
	Shapes bastionmain.ShapeResolver
	// Feed, Contacts and Downloads are the revocation feed (*bastionmain.Feed), the last-contact recorder and the download
	// intake.
	Feed      BastionFeedSource
	Contacts  *bastionmain.Contacts
	Downloads *bastionmain.Intake
	// Formats is the handshake's format table (R-BAS-057), [BastionFormatTable] of the registered formats; nil answers an
	// empty table.
	Formats iface.HandshakeFormats
	// BoundRepository is the dispatcher's reading of the binding of the request's host root: the repository host_roots binds the
	// host to and its format's ID, when the repository exists and its format declares a bound prefix (the registry root, BoundRegistry
	// or bound paths); false for an unbound host and every other binding (R-EP-006, R-BAS-057, Q-BAS-188, Q-BAS-563). Nil binds
	// nothing.
	BoundRepository func(*http.Request) (repo qname.Repo, format string, bound bool, err error)
	// Configuration answers the configuration of the recognized registration (R-BAS-093): from the replica's snapshot of the
	// registrations, read from the database for a registration the snapshot does not hold yet; nil answers 503.
	Configuration func(ctx context.Context, rec bastionmain.Recognition) (iface.Configuration, error)
	// Deployments counts the registration's deployments heard within iface.DeploymentWindow ((*bastionmain.Contacts).Deployments),
	// the handshake's member deployments (R-BAS-138); nil leaves the member as Configuration answers it.
	Deployments func(ctx context.Context, bastionID string) (int, error)
	// Catalogue reads the public catalogue the builder keeps (R-BAS-101, *catalogue.DB); nil answers the catalogue routes with 503.
	Catalogue catalogue.Reader
	// SwitchedOff is told of a request of the recognized registration that a handler refuses because sw is off (R-BAS-102), so that it is
	// counted beside the recognition's own refusals and watched (R-BAS-9350); nil tells nobody.
	SwitchedOff func(rec bastionmain.Recognition, sw bastionmain.OffSwitch)
	// CheckCredential is told of a check of a value no Bastion lets leave (R-BAS-9350); the check answers as before. Nil tells nobody.
	CheckCredential func(rec bastionmain.Recognition)
	// AnonymousCheck is told of a check about the anonymous caller (R-BAS-9350, rule over_limits). Nil tells nobody.
	AnonymousCheck func(rec bastionmain.Recognition)
	// Checked is told of every check that was answered, but for a caller that is held back, and whether this installation does not know its
	// credential (bastionmain.ErrCredentialUnknown; R-BAS-9350, rule checks_refused). Nil tells nobody.
	Checked func(rec bastionmain.Recognition, unknown bool)
	// SubjectLimits names what the Bastion of the registration bastionID charges a signed-in caller against (R-BAS-096, Q-BAS-328):
	// the subject's key and the rule of the Bastion's place; nil names nothing, and the check answer carries no member limits.
	SubjectLimits func(ctx context.Context, p httpcaller.Principal, bastionID string) *iface.SubjectLimits
	// Holds reports whether the main installation's stage 7 would refuse the signed-in caller p's next request to one of repos now,
	// by its block (R-LIM-025) or a request figure, and the longest wait; the check then answers throttled and renews no answer
	// (Q-BAS-554). It counts nothing. nil holds no caller.
	Holds func(ctx context.Context, p httpcaller.Principal, repos []qname.Repo) (time.Duration, bool)
}

// BastionFeedSource is what the handshake and the feed operation read of the revocation feed (R-BAS-010, R-BAS-015):
// *bastionmain.Feed implements it over PostgreSQL.
type BastionFeedSource interface {
	// Position is the feed position of a handshake.
	Position(ctx context.Context) (string, error)
	// Read answers one feed request.
	Read(ctx context.Context, after string, limit int) (iface.FeedAnswer, error)
}

// writeInterface answers an operation of the interface: the body is the wire form of the type
// (iface.Marshal), never cached, and the answer names the interface version. The recognition stage has set the
// version header already; setting it again keeps the handler correct without the stage.
func writeInterface(w http.ResponseWriter, r *http.Request, status int, v any) {
	b, err := iface.Marshal(v)
	if err != nil {
		httpserver.Problem(w, r, errs.Wrap(err, "api.writeInterface"))
		return
	}
	h := w.Header()
	h.Set("Content-Type", iface.MediaType)
	h.Set("Cache-Control", "no-store")
	h.Set(iface.HeaderInterface, strconv.Itoa(iface.InterfaceVersion))
	w.WriteHeader(status)
	_, _ = w.Write(append(b, '\n'))
}

// bastionLog is the request's logger.
func bastionLog(r *http.Request) *slog.Logger { return httpserver.Logger(r.Context()) }

// BastionPrincipal is the principal of a request on an interface route: the registration whose token the
// recognition stage checked. It holds no grant and decides nothing; the request log and the rate limits name it.
func BastionPrincipal(rec bastionmain.Recognition) httpcaller.Principal {
	return httpcaller.Principal{
		Kind: httpcaller.KindBastion, ID: rec.BastionID, Name: rec.Bastion,
		Credential: httpcaller.Credential{Method: httpcaller.MethodBearer, TokenID: rec.TokenID, TokenType: httpcaller.TokenType(iface.TokenTypeBST)},
	}
}

// BastionRouteAuth wraps the authentication stage of an endpoint's chain: a request on an interface route
// carries the proof of the recognition stage and no credential of a caller, so it is admitted as the
// registration whatever the anonymous switches say (R-BAS-008, Q-BAS-52); the authentication stage is where an
// anonymous request of an endpoint that admits none is refused, and it must not refuse the Bastion.
//
// Every other request is the stage's, a forward of a Bastion included: it carries the caller's own credential, and a Bastion
// sends no write (R-BAS-095), so nothing is admitted for routing alone. admitted, when set, is told of the registration on an
// interface route (the request log names it).
func BastionRouteAuth(stage func(*http.Request) (httpcaller.Principal, error), admitted func(*http.Request, httpcaller.Principal)) func(*http.Request) (httpcaller.Principal, error) {
	return func(r *http.Request) (httpcaller.Principal, error) {
		if rec, ok := bastionmain.RecognitionFrom(r.Context()); ok && rec.Route {
			p := BastionPrincipal(rec)
			if admitted != nil {
				admitted(r, p)
			}
			return p, nil
		}
		return stage(r)
	}
}
