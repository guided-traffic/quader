package v1

import (
	"net/http"

	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/ci"
	"github.com/guided-traffic/quader/internal/httpserver"
)

// The every-job mapping of an issuer (R-CI-039): ci:read for the read, ci:write with recent authentication for the
// writes. The body of the PUT is a mapping (CiMappingInput) decoded as every mapping is (decodeMapping), so its condition
// goes through the claim engine's parser; the service holds the rules of the tier (the condition {"everyJob": true},
// read only, not on a public issuer). The PUT creates without If-Match and replaces with it (Q-API-354).

func everyJobHref(r *http.Request, issuer string) string {
	return location(r, "/api/v1/ci/issuers/"+issuer+"/every-job")
}

// GetCiEveryJob implements GET /api/v1/ci/issuers/{issuer}/every-job.
func (s *Server) GetCiEveryJob(w http.ResponseWriter, r *http.Request, issuer string) {
	svc, err := s.ciMappingService()
	var m ci.Mapping
	if err == nil {
		m, err = svc.GetEveryJob(r.Context(), issuer)
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	if NotModified(w, r, ETag(m.Version, "")) {
		return
	}
	SetETag(w, m.Version, "")
	writeJSON(w, r, http.StatusOK, mappingOut(m, nil, false))
}

// PutCiEveryJob implements PUT /api/v1/ci/issuers/{issuer}/every-job.
func (s *Server) PutCiEveryJob(w http.ResponseWriter, r *http.Request, issuer string, _ gen.PutCiEveryJobParams) {
	svc, err := s.ciMappingService()
	if err == nil {
		err = refuseExternalIssuer(r.Context())
	}
	var pre Precondition
	if err == nil {
		pre, err = ParseIfMatch(r)
	}
	var in ci.MappingInput
	if err == nil {
		in, err = s.decodeMapping(w, r)
	}
	if err == nil {
		err = s.refuseInlinePaths(r.Context(), caller(r), in, "")
	}
	var res ci.MappingResult
	var created bool
	if err == nil {
		res, created, err = svc.PutEveryJob(r.Context(), caller(r), issuer, pre.Present, expectedRevision(pre), in)
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
		w.Header().Set("Location", everyJobHref(r, issuer))
	}
	SetETag(w, res.Mapping.Version, "")
	writeJSON(w, r, status, s.savedMappingOut(r.Context(), caller(r), res))
}

// DeleteCiEveryJob implements DELETE /api/v1/ci/issuers/{issuer}/every-job.
func (s *Server) DeleteCiEveryJob(w http.ResponseWriter, r *http.Request, issuer string, _ gen.DeleteCiEveryJobParams) {
	svc, err := s.ciMappingService()
	var pre Precondition
	if err == nil {
		pre, err = ParseIfMatch(r)
	}
	if err == nil {
		err = svc.DeleteEveryJob(r.Context(), caller(r), issuer, expectedRevision(pre))
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
