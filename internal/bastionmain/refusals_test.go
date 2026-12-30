package bastionmain

import (
	"errors"
	"maps"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/guided-traffic/quader/internal/bastion/forwardable"
	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/errs"
)

// refusals reads quader_bastion_refused_requests_total from reg: the count by registration and reason.
func refusals(t *testing.T, reg prometheus.Gatherer) map[string]float64 {
	t.Helper()
	families, err := reg.Gather()
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]float64{}
	for _, f := range families {
		if f.GetName() != MetricRefusedRequests {
			continue
		}
		for _, m := range f.GetMetric() {
			labels := map[string]string{}
			for _, l := range m.GetLabel() {
				labels[l.GetName()] = l.GetValue()
			}
			out[labels["bastion"]+" "+labels["reason"]] = m.GetCounter().GetValue()
		}
	}
	return out
}

// interfaceCall is a request on an interface route with a valid Bastion token of this version.
func interfaceCall(method, path string) *http.Request {
	r := aForward(method, path, nil)
	r.Header.Del(iface.HeaderAuthorization)
	r.Header.Set("Authorization", "Bearer "+tokValid)
	return r
}

// TestR_BAS_008_ARefusalIsCountedOnceByItsReason: a request of a recognized Bastion that the stage refuses is counted once under its
// registration and what it was refused for, a forward and an interface call alike. A forward of a family that is not served counts as
// what no Bastion sends where its path, its method or a credential says so, and answers the same 404. A request the stage serves is not, whatever a stage
// behind it answers, and neither is one whose token names no registration.
func TestR_BAS_008_ARefusalIsCountedOnceByItsReason(t *testing.T) {
	const id = "0192f1c4-0000-7000-8000-0000000000b1" // fakeTokens' registration
	disabled := disabledSource(map[string]iface.DisableMode{id: iface.DisableSoft})
	otherVersion := aForward(http.MethodGet, "/api/npm/web/npm-all/lodash", nil)
	otherVersion.Header.Set(iface.HeaderInterface, "1")
	otherCall := interfaceCall(http.MethodGet, iface.PathHandshake)
	otherCall.Header.Del(iface.HeaderInterface)
	revoked := interfaceCall(http.MethodGet, iface.PathHandshake)
	revoked.Header.Set("Authorization", "Bearer "+tokRevoked)
	cookie := http.Header{"Cookie": {forwardable.SessionCookie + "=x"}}
	noBinding := func(*http.Request) (forwardable.Binding, error) {
		return forwardable.Binding{}, errors.New("connection refused")
	}

	noFamily := func(string) bool { return false }

	// A hard disable that the snapshot takes between the stage's judgement and the tracking of the forward (R-BAS-133).
	asked := 0
	hardLater := func(string) iface.DisableMode {
		if asked++; asked == 1 {
			return ""
		}
		return iface.DisableHard
	}

	for name, c := range map[string]struct {
		o      RecognizeOptions
		r      *http.Request
		reason string // "" for a request that is not refused here
	}{
		"a forward's path":                       {RecognizeOptions{}, aForward(http.MethodGet, "/api/v1/projects", nil), "path"},
		"a forward's method":                     {RecognizeOptions{}, aForward(http.MethodPut, "/api/npm/web/npm-all/lodash", nil), "method"},
		"a forward's session cookie":             {RecognizeOptions{}, aForward(http.MethodGet, "/api/npm/web/npm-all/lodash", cookie), "credential"},
		"a forward's key without a binding":      {RecognizeOptions{Binding: noBinding}, aForward(http.MethodGet, "/v2/app/manifests/1", apiKey("x")), "credential"},
		"a forward of a family not served":       {RecognizeOptions{Serves: noFamily}, aForward(http.MethodGet, "/api/npm/web/npm-all/lodash", nil), "not_served"},
		"a path no Bastion sends, not served":    {RecognizeOptions{Serves: noFamily}, aForward(http.MethodGet, "/api/v1/projects", nil), "path"},
		"a write of a family not served":         {RecognizeOptions{Serves: noFamily}, aForward(http.MethodPut, "/api/npm/web/npm-all/lodash", nil), "method"},
		"a session cookie, not served":           {RecognizeOptions{Serves: noFamily}, aForward(http.MethodGet, "/api/npm/web/npm-all/lodash", cookie), "credential"},
		"a path the binding decides, not served": {RecognizeOptions{Serves: noFamily, Binding: noBinding}, aForward(http.MethodPut, "/v2/app/manifests/1", nil), "not_served"},
		"a forward of a disabled registration":   {RecognizeOptions{Disabled: disabled}, aForward(http.MethodGet, "/api/npm/web/npm-all/lodash", nil), "disabled"},
		"a forward as a hard disable comes":      {RecognizeOptions{Disabled: hardLater, InFlight: NewInFlight()}, aForward(http.MethodGet, "/api/npm/web/npm-all/lodash", nil), "disabled"},
		"a forward of another version":           {RecognizeOptions{}, otherVersion, "version"},
		"an interface call of another version":   {RecognizeOptions{}, otherCall, "version"},
		"an interface path that is no route":     {RecognizeOptions{}, interfaceCall(http.MethodGet, "/api/v1/bastion/unknown"), "path"},
		"another method of an interface route":   {RecognizeOptions{}, interfaceCall(http.MethodPost, iface.PathHandshake), "method"},
		"the check of a disabled registration":   {RecognizeOptions{Disabled: disabled}, interfaceCall(http.MethodPost, iface.PathCheck), "disabled"},
		"the handshake of a disabled one":        {RecognizeOptions{Disabled: disabled}, interfaceCall(http.MethodGet, iface.PathHandshake), ""},
		"a served forward":                       {RecognizeOptions{}, aForward(http.MethodGet, "/api/npm/web/npm-all/lodash", nil), ""},
		"a GET below a route that writes":        {RecognizeOptions{}, aForward(http.MethodGet, "/api/npm/web/npm-all/-/package/lodash/dist-tags/latest", nil), ""},
		"a token that names no registration":     {RecognizeOptions{}, revoked, ""},
		"a caller's request without a Bastion":   {RecognizeOptions{}, httptest.NewRequest(http.MethodPut, "/api/v1/projects", nil), ""},
		"a forward whose binding cannot be read": {RecognizeOptions{Binding: noBinding}, aForward(http.MethodGet, "/v2/app/manifests/1", nil), ""},
	} {
		t.Run(name, func(t *testing.T) {
			reg := prometheus.NewRegistry()
			m, err := NewMetrics(reg)
			if err != nil {
				t.Fatal(err)
			}
			c.o.Tokens, c.o.Metrics = &fakeTokens{}, m
			w, seen := run(t, c.o, c.r)
			if c.o.Serves != nil && (w.Code != http.StatusNotFound || problem(t, w)["code"] != string(errs.CodeNotFound)) {
				t.Errorf("answered %d %s, want the 404 of a path without a route", w.Code, w.Body)
			}
			want := map[string]float64{}
			if c.reason != "" {
				want["partners "+c.reason] = 1
			}
			if got := refusals(t, reg); !maps.Equal(got, want) || c.reason != "" && seen != nil {
				t.Errorf("counted %v, want %v; reached the stages behind it: %v", got, want, seen != nil)
			}
		})
	}
}
