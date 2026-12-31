package ansible

import (
	"bytes"
	"encoding/json"
	"net/http"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/ansible/galaxydoc"
)

// HintAPIRootExpected is the code of the upstream test's hint for an address that is not a Galaxy's API root (ADR-329).
const HintAPIRootExpected = "ansible_api_root_expected"

// ProbeHint reads the answer to the upstream test's probe, which is the API root itself (R-ANS-016, ADR-329): an address that answers
// 2xx, 400 or 404 with anything but an API root is not the API root of a Galaxy. The common case is a Galaxy's site
// (https://galaxy.ansible.com/ answers a page with 200), an address the ansible-galaxy client accepts because it tries /api/ below it
// by itself; a remote's URL is the API root. An API root is a few hundred bytes, so an answer longer than the bound the test reads is
// no API root either.
func (remoteAdapter) ProbeHint(a formats.ProbeAnswer) (formats.ProbeHint, bool) {
	if !judged(a.Status) || isAPIRoot(a.Body) {
		return formats.ProbeHint{}, false
	}
	return formats.ProbeHint{
		Code: HintAPIRootExpected,
		Message: a.Address + " answered, but not with the API root of a Galaxy server (a JSON object with available_versions); " +
			"the API root of a Galaxy server usually ends in /api/.",
	}, true
}

// judged reports whether an answer of this status says what the address is: a success, or the 400 and 404 of a server that has
// nothing there. A refusal of the credential, a limit and a server's failure say nothing of the address.
func judged(status int) bool {
	return (status >= http.StatusOK && status < http.StatusMultipleChoices) || status == http.StatusBadRequest || status == http.StatusNotFound
}

// isAPIRoot reports whether a body is the document of an API root: a JSON object with available_versions, which is what the test
// looks for (parseDiscovery judges the rest when a request needs it, and its 502 names what is wrong).
func isAPIRoot(body []byte) bool {
	if t := bytes.TrimLeft(body, " \t\r\n"); len(t) == 0 || t[0] != '{' {
		return false
	}
	var d struct {
		Available map[string]json.RawMessage `json:"available_versions"`
	}
	return galaxydoc.Decode(body, "an API root", &d) == nil && d.Available != nil
}
