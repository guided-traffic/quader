package formathost

import (
	"context"
	"testing"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest/testformat"
)

// kindDecider keeps the coordinates of the decisions, and allows.
type kindDecider struct {
	authz.Decider
	got []authz.Coordinate
}

func (d *kindDecider) DecideOn(_ context.Context, _ *authz.Index, _ authz.Subject, c authz.Coordinate) authz.Decision {
	d.got = append(d.got, c)
	return authz.Decision{Outcome: authz.Allow}
}

func (d *kindDecider) WikiReadableOn(_ *authz.Index, _ authz.Subject, c authz.Coordinate) bool {
	d.got = append(d.got, c)
	return true
}

func (d *kindDecider) PathsAllowedOn(_ context.Context, _ *authz.Index, _ authz.Subject, c authz.Coordinate, _ authz.Action, paths []string, _ authz.Classifier) ([]bool, error) {
	d.got = append(d.got, c)
	return make([]bool, len(paths)), nil
}

// TestR_ARCH_008_AReadDecisionIsAskedByWhatItNames: a read whose target the format classifies as content is decided as an artifact on a
// route of any reading kind; a document's path, no path, the wiki part, a target that asks no read, a listing and a route that declares
// that it reads content as a document keep the route's kind (Q-ARCH-140600). Unit tier, milliseconds, no data.
func TestR_ARCH_008_AReadDecisionIsAskedByWhatItNames(t *testing.T) {
	const content, document = "left-pad/-/left-pad-1.0.0.tgz", "left-pad"
	read, deploy := []formats.Action{formats.ActionRead}, []formats.Action{formats.ActionDeploy}
	declared := formats.ContentAsDocument{What: "the file as a document", Decided: "Q-ARCH-140600"}
	d := &kindDecider{}
	h := newTestHost(t, d)
	h.o.Formats = func(string) (formats.Format, bool) { return testformat.New(), true }
	for _, own := range []struct {
		route formats.RouteKind
		kind  authz.RequestKind
	}{
		{formats.Download, authz.KindArtifact},
		{formats.Metadata, authz.KindMetadata},
		{formats.Computed, authz.KindMetadata},
		{formats.Volatile, authz.KindSearch},
		{formats.Upload, authz.KindWrite},
	} {
		raised := authz.KindArtifact
		if own.route == formats.Upload {
			raised = authz.KindWrite
		}
		for _, c := range []struct {
			name     string
			target   formats.Target
			declared formats.ContentAsDocument
			want     authz.RequestKind
		}{
			{"content", formats.Target{Path: content, Actions: read}, formats.ContentAsDocument{}, raised},
			{"content without an action", formats.Target{Path: content}, formats.ContentAsDocument{}, raised},
			{"a document", formats.Target{Path: document, Actions: read}, formats.ContentAsDocument{}, own.kind},
			{"no path", formats.Target{Package: "left-pad", Actions: read}, formats.ContentAsDocument{}, own.kind},
			{"the wiki part", formats.Target{Path: content, Actions: read, Part: authz.PartWiki}, formats.ContentAsDocument{}, own.kind},
			{"no read", formats.Target{Path: content, Actions: deploy}, formats.ContentAsDocument{}, own.kind},
			{"content on a declaring route", formats.Target{Path: content, Actions: read}, declared, own.kind},
		} {
			rq := testRequest(own.route)
			rq.Route.ContentAsDocument = c.declared
			d.got = nil
			if err := h.Authorize(t.Context(), rq, c.target); err != nil {
				t.Fatal(err)
			}
			if len(d.got) != 1 || d.got[0].Kind != c.want {
				t.Errorf("%s route, %s: asked %+v, want one decision of the kind %s", own.route, c.name, d.got, c.want)
			}
		}
		d.got = nil
		rq := testRequest(own.route)
		h.WikiReadable(t.Context(), rq, formats.Target{Path: content})
		if _, err := h.PathsAllowed(t.Context(), rq, formats.ActionRead, []string{content}); err != nil {
			t.Fatal(err)
		}
		if len(d.got) != 2 || d.got[0].Kind != own.kind || d.got[1].Kind != own.kind {
			t.Errorf("%s route: the wiki's question and the listing asked %+v, want the kind %s", own.route, d.got, own.kind)
		}
	}
}
