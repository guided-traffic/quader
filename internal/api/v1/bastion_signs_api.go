package v1

import (
	"context"
	"net/http"
	"time"

	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/bastionmain"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/httpserver"
)

// The signs of a Bastion's registration (R-BAS-9350). A holder of endpoints:read reads the open ones in the registration's member signs; a
// holder of endpoints:write acknowledges one, declared in the document.

// BastionSigns closes the signs; *bastionmain.Signs implements it.
type BastionSigns interface {
	Acknowledge(ctx context.Context, c principal.Caller, name string, rule bastionmain.SignRule, firstAt time.Time) error
}

// AcknowledgeBastionSign implements POST /api/v1/bastions/{name}/signs/{rule}/acknowledge.
func (s *Server) AcknowledgeBastionSign(w http.ResponseWriter, r *http.Request, name string, rule gen.BastionSignRule) {
	if s.o.BastionSigns == nil {
		httpserver.Problem(w, r, unavailable("The signs of the Bastions"))
		return
	}
	body, err := ReadBody(w, r, MediaJSON, s.bodyLimit())
	var in gen.BastionSignAcknowledgement
	if err == nil {
		err = StrictUnmarshal(body, &in)
	}
	if err == nil && in.FirstAt.IsZero() {
		err = errs.E(errs.Invalid, errs.CodeValidation, "The opening of the sign is required.", errs.WithFields(required("/firstAt")))
	}
	if err == nil {
		err = s.o.BastionSigns.Acknowledge(r.Context(), s.caller(r), name, bastionmain.SignRule(rule), in.FirstAt)
	}
	if err != nil {
		failIdentity(w, r, err)
		return
	}
	noContent(w)
}

// bastionSigns are the open signs as a holder of endpoints:read reads them, [] for none.
func bastionSigns(signs []bastionmain.Sign) *[]gen.BastionSign {
	out := make([]gen.BastionSign, 0, len(signs))
	for _, sg := range signs {
		rep := gen.BastionSign{
			Rule: gen.BastionSignRule(sg.Rule), Kind: gen.BastionSignKind(sg.Kind), FirstAt: utc(sg.FirstAt), LastAt: utc(sg.LastAt), Count: sg.Count,
			Replica: sg.Replica, Address: optString(sg.Address),
		}
		viaJSON(sg.Seen, &rep.Seen)
		viaJSON(sg.Expected, &rep.Expected)
		out = append(out, rep)
	}
	return &out
}
