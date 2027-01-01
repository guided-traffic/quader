package repository

import (
	"context"
	"encoding/json"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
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

// TestR_SIG_006_AnUpdateSaysWhetherTheUpstreamKeysChanged (Q-SIG-80720): the hook of changed upstream keys runs for a change of
// upstreamKeys of the remote's format alone and learns whether the change left none. Unit tier, milliseconds, documents of some bytes.
func TestR_SIG_006_AnUpdateSaysWhetherTheUpstreamKeysChanged(t *testing.T) {
	type call struct{ emptied bool }
	for name, c := range map[string]struct {
		format, before, after string
		want                  *call
	}{
		"a first key":              {"rpm", ``, `"rpm":{"upstreamKeys":"a"}`, &call{}},
		"another key":              {"apk", `"apk":{"upstreamKeys":"a"}`, `"apk":{"upstreamKeys":"b"}`, &call{}},
		"the last key out":         {"vsx", `"vsx":{"upstreamKeys":"a"}`, `"vsx":{}`, &call{emptied: true}},
		"an empty text":            {"deb", `"deb":{"upstreamKeys":"a"}`, `"deb":{"upstreamKeys":""}`, &call{emptied: true}},
		"another setting":          {"rpm", `"rpm":{"upstreamKeys":"a"}`, `"rpm":{"upstreamKeys":"a","depth":1}`, nil},
		"the address":              {"rpm", `"remote":{"url":"https://a.test/"}`, `"remote":{"url":"https://b.test/"}`, nil},
		"keys of the documents":    {"hex", `"hex":{"upstreamRootKeys":"a"}`, `"hex":{"upstreamRootKeys":"b"}`, nil},
		"a format without the key": {"npm", `"npm":{}`, `"npm":{"latestStrategy":"semver"}`, nil},
	} {
		s := &Service{cat: remoteCatalog()}
		var got *call
		s.Bind(RemoteDeps{OnUpstreamKeysChanged: func(_ context.Context, _ meta.Tx, id int64, emptied bool) error {
			if id != 9 {
				t.Errorf("%s: called for repository %d, want 9", name, id)
			}
			got = &call{emptied: emptied}
			return nil
		}})
		if err := s.upstreamKeysChanged(t.Context(), nil, 9, *docOf(t, Remote, c.format, c.before), *docOf(t, Remote, c.format, c.after)); err != nil {
			t.Fatal(err)
		}
		if (got == nil) != (c.want == nil) || got != nil && *got != *c.want {
			t.Errorf("%s: the hook learned %+v, want %+v", name, got, c.want)
		}
	}
}

// TestR_SIG_016_ASaveSaysWhichUpstreamMembersItAdds (Q-SIG-95520): the hook of further members learns the repositories of the project
// upstream a save lists and the stored document did not, and runs for nothing else. Unit tier, milliseconds.
func TestR_SIG_016_ASaveSaysWhichUpstreamMembersItAdds(t *testing.T) {
	list := func(refs ...relRef) *virtualRel { return &virtualRel{members: refs} }
	local, hub, quay := relRef{1, "files"}, relRef{2, "upstream/hub"}, relRef{3, "upstream/quay"}
	for name, c := range map[string]struct {
		rel, old *virtualRel
		want     []int64
	}{
		"a new virtual repository":      {list(local, hub, quay), nil, []int64{2, 3}},
		"one more member":               {list(quay, hub), list(hub), []int64{3}},
		"another order":                 {list(quay, hub), list(hub, quay), nil},
		"a member taken out":            {list(hub), list(hub, quay), nil},
		"a member of the project":       {list(hub, local), list(hub), nil},
		"no virtual repository":         {nil, nil, nil},
		"a member another one replaces": {list(quay), list(hub), []int64{3}},
	} {
		s := &Service{}
		var got []int64
		s.Bind(RemoteDeps{OnUpstreamMembersAdded: func(_ context.Context, _ meta.Tx, _ string, virtualID int64, members []int64) error {
			if virtualID != 9 || len(members) == 0 {
				t.Errorf("%s: the hook ran for %d with %v", name, virtualID, members)
			}
			got = members
			return nil
		}})
		if err := s.upstreamMembersAdded(t.Context(), nil, q.Repository{ID: 9}, c.rel, c.old); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: the hook learned %v, want %v", name, got, c.want)
		}
	}
}
