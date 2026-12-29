package repository

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/guided-traffic/quader/internal/meta"
)

// TestR_REPO_011_AnUpdateSaysWhetherTheAddressChanged (Q-REPO-85600): the hook of a changed upstream learns whether remote.url is another
// one, from a member's update and from a write of the product alike; a stored section that does not read counts as changed. Unit tier,
// milliseconds, documents of some bytes.
func TestR_REPO_011_AnUpdateSaysWhetherTheAddressChanged(t *testing.T) {
	doc := func(remote string) Document {
		d := Document{Remote: json.RawMessage(remote)}
		d.Format = "helm"
		return d
	}
	const here, there = `{"url":"https://a.example.com/"}`, `{"url":"https://b.example.com/"}`
	member, product := Caller{}, Caller{product: productWrite{on: true, account: &accountChange{}}}
	for name, c := range map[string]struct {
		caller          Caller
		before, after   string
		called, address bool
	}{
		"another address":                           {member, here, there, true, true},
		"another address the product writes":        {product, here, there, true, true},
		"another user name":                         {member, here, `{"url":"https://a.example.com/","username":"bot"}`, true, false},
		"the product's account at the same address": {product, here, here, true, false},
		"nothing of the upstream":                   {member, here, here, false, false},
		"a section that does not read":              {member, `{"url":7}`, here, true, true},
	} {
		s := &Service{cat: remoteCatalog()}
		var got *UpstreamChange
		s.Bind(RemoteDeps{OnUpstreamChanged: func(_ context.Context, _ meta.Tx, _ Caller, _ Repository, change UpstreamChange) error {
			got = &change
			return nil
		}})
		if err := s.upstreamChanged(t.Context(), nil, c.caller, doc(c.before), doc(c.after), Repository{}); err != nil {
			t.Fatal(err)
		}
		if (got != nil) != c.called || got != nil && (got.Address != c.address || got.Evidence) {
			t.Errorf("%s: the hook learned %+v, want it called %v with the address changed %v", name, got, c.called, c.address)
		}
	}
}
