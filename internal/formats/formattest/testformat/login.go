package testformat

import (
	"context"
	"io"
	"net/http"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
)

// LogsIn gives the format a client's own login, an identity route that answers with the addresses of the host's web login.
const LogsIn Option = "logs-in"

// TellsLoginNames lets that login answer 404 at an address the dispatcher handed over without a record: a caller without a credential
// learns which names exist, so check 37 fails it (Q-ARCH-14990).
const TellsLoginNames Defect = "tells-login-names"

// loginRoute is the route of LogsIn.
func (f Format) loginRoute() formats.Route {
	return formats.Route{
		Name: "tf.login", Method: http.MethodPost, Template: "/-/login", Examples: []string{"-/login"},
		Action: formats.ActionRead, Kind: formats.Volatile, Identity: true, Match: exact("-", "login"), Handler: f.login,
	}
}

func (f Format) login(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	if f.has(string(TellsLoginNames)) && rq.Repo.Class == "" {
		return errs.E(errs.NotFound, errs.CodeRepositoryNotFound, "No repository has the requested key.")
	}
	page, poll, err := rq.Host.Logins().StartWeb(ctx, rq)
	if err != nil {
		return err
	}
	w.Header().Set("Content-Type", "application/json")
	_, err = io.WriteString(w, `{"page":"`+page+`","poll":"`+poll+`"}`)
	return err
}
