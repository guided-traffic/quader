//go:build integration

package testenv

import (
	"bytes"
	"context"
	"net/http"

	"github.com/guided-traffic/quader/internal/formats"
)

// The answers of a format's shadowing check (repositories-and-proxy.md R-REPO-048).
const (
	NameServed    = "served"
	NameNotServed = "not served"
	NameUnknown   = "unknown"
	// NameFormer is an answer that is not known while the names parsed before are there: none of them is the name.
	NameFormer = "not among the names parsed before"
)

// NameAnswer asks the shadowing check of a remote's format on the replica about a name: NameServed, NameNotServed, NameFormer or NameUnknown.
func (s *Stack) NameAnswer(r *Replica, q formats.NameQuery) string {
	s.tb.Helper()
	ns := formats.RemoteCapabilities(q.Remote.Format).Names
	if ns == nil {
		s.tb.Fatalf("the format %s declares no NameServer", q.Remote.Format)
	}
	a, err := ns.ServesName(context.Background(), r.App.FormatHost(), q)
	switch {
	case err != nil:
		s.tb.Fatalf("the shadowing check of %s: %v", q.Name, err)
	case a.Served:
		return NameServed
	case a.Known:
		return NameNotServed
	case len(a.Former) > 0:
		return NameFormer
	}
	return NameUnknown
}

// NamesAfterHeader stores another description and then another header of a remote through the management API: what the upstream lacks
// (ask, NameNotServed) stays known after the first, and is NameUnknown after the second, which changes what the upstream is asked with
// (repositories-and-proxy.md R-REPO-048).
func (s *Stack) NamesAfterHeader(r *Replica, token, key string, ask func() string) {
	s.tb.Helper()
	project, k := splitName(key)
	for _, c := range []struct {
		change map[string]any
		want   string
	}{
		{map[string]any{"description": "changed"}, NameNotServed},
		{map[string]any{"remote": map[string]any{"headers": []map[string]any{{"name": "X-Team", "value": "red"}}}}, NameUnknown},
	} {
		if a := s.Do(r, http.MethodPatch, "/api/v1/projects/"+project+"/repositories/"+k, token, c.change,
			"Content-Type", "application/merge-patch+json", "If-Match", "*"); a.Status != http.StatusOK {
			s.tb.Fatalf("change %s: %d %.300s", key, a.Status, a.Body)
		}
		if got := ask(); got != c.want {
			s.tb.Errorf("a name of what the upstream lacks after the change %v: %s, want %s", c.change, got, c.want)
		}
	}
}

// MoveUpstream stores another upstream address of a remote through the management API.
func (s *Stack) MoveUpstream(r *Replica, token, key, address string) {
	s.tb.Helper()
	project, k := splitName(key)
	a := s.Do(r, http.MethodPatch, "/api/v1/projects/"+project+"/repositories/"+k, token, map[string]any{"remote": map[string]any{"url": address}},
		"Content-Type", "application/merge-patch+json", "If-Match", "*")
	if a.Status != http.StatusOK {
		s.tb.Fatalf("another address of %s: %d %s", key, a.Status, a.Body)
	}
}

// NamesAfterMove holds a remote of a format with a name server to R-REPO-048 (Q-REPO-85600): from the index it stored the check answers
// before for q.Name; once another address is stored, one nobody listens at, it says nothing of the name, and the remote stores no metadata
// document. A package file of another name, which file reads through the remote, is stored before and still served while the index is absent.
// Sub-second, one request to the API and two for the file.
func (s *Stack) NamesAfterMove(r *Replica, token, key string, q formats.NameQuery, before string, file func() Answer) {
	s.tb.Helper()
	stored := file()
	if stored.Status != http.StatusOK || len(stored.Body) == 0 {
		s.tb.Fatalf("a package file of %s: %d %.300s", key, stored.Status, stored.Body)
	}
	if got := s.NameAnswer(r, q); got != before {
		s.tb.Fatalf("%s from the stored index: %s, want %s", q.Name, got, before)
	}
	s.MoveUpstream(r, token, key, "https://moved.localhost/")
	if got := s.NameAnswer(r, q); got != NameUnknown {
		s.tb.Errorf("%s once another address is stored: %s, want %s", q.Name, got, NameUnknown)
	}
	if n := s.Number(`SELECT count(*) FROM remote_cache_entries WHERE repo_id = $1 AND kind = 'metadata'`, q.Remote.ID); n != 0 {
		s.tb.Errorf("%d metadata documents of the address before are stored, want none", n)
	}
	if a := file(); a.Status != http.StatusOK || !bytes.Equal(a.Body, stored.Body) {
		s.tb.Errorf("the stored package file of %s while the index is absent: %d %.300s", key, a.Status, a.Body)
	}
}
