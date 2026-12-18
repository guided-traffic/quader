package nuget

import (
	"bytes"
	"encoding/json"
	"net/http"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/nuget/odata"
	"github.com/guided-traffic/quader/internal/formats/nuget/remote"
)

// The codes of the upstream test's hints (ADR-329).
const (
	// HintServiceIndexExpected: the address answered, but with neither a v3 service index nor a v2 service document.
	HintServiceIndexExpected = "nuget_service_index_expected"
	// HintServiceIndexIncomplete: the address answered a service index that lacks a resource Quader needs (R-NUGET-014, Q-NUGET-14).
	HintServiceIndexIncomplete = "nuget_service_index_incomplete"
)

// ProbeHint reads the answer to the upstream test's probe, which is the feed's address itself (R-NUGET-014, R-NUGET-045, ADR-329): a
// v3 service index or a v2 service document listing the collection Packages passes, whichever the address answers (Q-NUGET-219). An
// address that answers 2xx, 400 or 404 with something else is neither: nuget.org's site answers 200 with a page, api.nuget.org/
// answers 400. A service index that lacks a required resource is named as the first request through the repository names it
// (Q-NUGET-14). A service index is a few KiB, so an answer longer than the bound the test reads is judged only when it does not start
// as a JSON object.
func (remoteAdapter) ProbeHint(a formats.ProbeAnswer) (formats.ProbeHint, bool) {
	success := a.Status >= http.StatusOK && a.Status < http.StatusMultipleChoices
	switch {
	case !success && a.Status != http.StatusBadRequest && a.Status != http.StatusNotFound:
		return formats.ProbeHint{}, false
	case success && a.Cut && startsObject(a.Body):
		// A JSON object longer than the bound is not judged from its start.
		return formats.ProbeHint{}, false
	case success && !a.Cut && servesV2(a.Body):
		return formats.ProbeHint{}, false
	case !success || !listsResources(a.Body):
		return formats.ProbeHint{
			Code: HintServiceIndexExpected,
			Message: a.Address + " answered, but with neither a NuGet v3 service index nor a NuGet v2 service document; " +
				"the address of a NuGet feed is its service index, which usually ends in /v3/index.json, or a v2 feed's root, which usually ends in /api/v2/.",
		}, true
	}
	_, err := remote.ParseDiscovery(a.Body)
	if err == nil {
		return formats.ProbeHint{}, false
	}
	msg := "The service index cannot be used."
	if e, isErr := errs.As(err); isErr && e.Detail != "" {
		msg = e.Detail
	}
	return formats.ProbeHint{Code: HintServiceIndexIncomplete, Message: msg}, true
}

// listsResources reports whether a body is a service index: a JSON object with a non-empty resources list.
func listsResources(body []byte) bool {
	if !startsObject(body) {
		return false
	}
	var idx struct {
		Resources []json.RawMessage `json:"resources"`
	}
	return json.Unmarshal(body, &idx) == nil && len(idx.Resources) > 0
}

// servesV2 reports whether a body is a v2 feed's service document listing the collection Packages.
func servesV2(body []byte) bool {
	if !remote.IsXML(body) {
		return false
	}
	_, err := odata.ReadService(body, remote.MaxServiceDocumentBytes)
	return err == nil
}

func startsObject(body []byte) bool {
	t := bytes.TrimLeft(body, " \t\r\n")
	return len(t) > 0 && t[0] == '{'
}
