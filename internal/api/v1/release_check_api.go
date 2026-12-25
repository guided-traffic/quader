package v1

import (
	"net/http"
	"time"

	gen "github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/buildinfo"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/releasecheck"
	"github.com/guided-traffic/quader/internal/sysstate"
)

// releaseNotesBase is where the release notes of a version are, by its tag. The address is made here and never read from the index.
const releaseNotesBase = "https://github.com/guided-traffic/quader/releases/tag/"

// GetReleaseCheck implements GET /api/v1/system/release-check (R-OPS-1080); settings:read was decided by the shared step.
func (s *Server) GetReleaseCheck(w http.ResponseWriter, r *http.Request) {
	store, err := s.systemState()
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	c, err := store.ReleaseCheck(r.Context())
	if err != nil {
		httpserver.Problem(w, r, errs.Wrap(err, "api.getReleaseCheck"))
		return
	}
	writeJSON(w, r, http.StatusOK, releaseCheckView(c, buildinfo.Get()))
}

// releaseCheckRequest tells an absent enabled from false.
type releaseCheckRequest struct {
	Enabled *bool `json:"enabled"`
}

// PutReleaseCheck implements PUT /api/v1/system/release-check (R-OPS-1080); settings:write was decided by the shared step. A switch the
// configuration declares answers 409 managed_by_config (R-API-037).
func (s *Server) PutReleaseCheck(w http.ResponseWriter, r *http.Request) {
	store, err := s.systemState()
	var in releaseCheckRequest
	if err == nil {
		err = DecodeJSON(w, r, &in, s.bodyLimit())
	}
	if err == nil && in.Enabled == nil {
		err = errs.E(errs.Invalid, errs.CodeValidation, "The request is invalid.",
			errs.WithFields(errs.Required("/enabled", "enabled is required.")))
	}
	var out sysstate.ReleaseCheck
	if err == nil {
		out, err = store.SetReleaseCheck(r.Context(), s.sysCaller(r), *in.Enabled)
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	writeJSON(w, r, http.StatusOK, releaseCheckView(out, buildinfo.Get()))
}

// releaseCheckView is the answer of both operations: the build that answers beside the stored outcome. While the check is off the
// stored outcome is not shown, because nothing keeps it current.
func releaseCheckView(c sysstate.ReleaseCheck, bi buildinfo.Info) gen.ReleaseCheck {
	out := gen.ReleaseCheck{Enabled: c.Enabled, Declared: c.Declared, State: gen.ReleaseCheckStateOff}
	out.Running.Version, out.Running.Revision = bi.Version, bi.Commit
	if t, err := time.Parse(time.RFC3339, bi.Date); err == nil {
		out.Running.BuiltAt = &t
	}
	if !c.Enabled {
		return out
	}
	res := c.Result
	if res.CheckedAt.IsZero() {
		out.State = gen.ReleaseCheckStatePending
		return out
	}
	out.CheckedAt = &res.CheckedAt
	if v := res.Newest.Version; v != "" {
		out.Newest = &gen.NewestRelease{Version: v, NotesUrl: releaseNotesBase + v}
		if !res.Newest.At.IsZero() {
			out.Newest.ReleasedAt = &res.Newest.At
		}
	}
	if res.Reason != "" {
		out.State, out.Reason = gen.ReleaseCheckStateFailed, &res.Reason
		if res.Status != 0 {
			out.HttpStatus = &res.Status
		}
		return out
	}
	switch releasecheck.Compare(bi.Version, res.Newest.Version) {
	case releasecheck.StandingNewest:
		out.State = gen.ReleaseCheckStateNewest
	case releasecheck.StandingBehind:
		out.State = gen.ReleaseCheckStateUpdateAvailable
	case releasecheck.StandingAhead:
		out.State = gen.ReleaseCheckStateAhead
	default:
		out.State = gen.ReleaseCheckStateDevelopment
	}
	return out
}
