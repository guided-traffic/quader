package authz

import (
	"encoding/json"
	"testing"

	"github.com/guided-traffic/quader/internal/qname"
)

// R-OPS-056: an allowed write and an allowed read name the unit the audit log joins one act's decisions by: its package, else the folder
// of its path; a refusal names none. Unit tier, microseconds.
func TestR_OPS_056_AnAllowedWriteAndReadNameTheirUnit(t *testing.T) {
	repo := qname.Repo{Project: "platform", Key: "images"}
	for _, c := range []struct {
		c    Coordinate
		want string
	}{
		{Coordinate{Repository: repo, Package: "acme/app", Path: "acme/app/_blobs/sha256:ab"}, "acme/app"},
		{Coordinate{Repository: repo, Path: "releases/1.0/app.zip"}, "releases/1.0/"},
		{Coordinate{Repository: repo, Path: "app.zip"}, "/"},
		{Coordinate{Repository: repo}, ""},
	} {
		if got := decisionUnit(c.c); got != c.want {
			t.Errorf("%+v: %q, want %q", c.c, got, c.want)
		}
	}
	e := &Engine{}
	unitOf := func(name string) any {
		ev := e.decisionEvent(name, Subject{Name: "priya"}, Coordinate{Repository: repo, Package: "acme/app"}, Decision{Outcome: Allow})
		var d map[string]any
		_ = json.Unmarshal(ev.Details, &d)
		return d["unit"]
	}
	if unitOf(EventWriteAllowed) != "acme/app" || unitOf(EventReadAllowed) != "acme/app" || unitOf(EventDenied) != nil {
		t.Errorf("the unit of a write %v, of a read %v, of a refusal %v", unitOf(EventWriteAllowed), unitOf(EventReadAllowed), unitOf(EventDenied))
	}
}

// TestR_AUTHZ_008_AFillForSomebodysActNamesThem: the event of an index the system has a remote store for the shadowing check has the system
// as its actor and names the principal of the upload or the change, by the reference and the ID, and the trace of its request; every other
// event names nobody beside its actor. Microseconds, no data.
func TestR_AUTHZ_008_AFillForSomebodysActNamesThem(t *testing.T) {
	e := &Engine{}
	for _, c := range []struct {
		by            AskedBy
		askedBy, byID any
		trace         string
	}{
		{Subject{Kind: "user", ID: "u-1", Name: "alice"}.AskedBy("trace-1"), "user:alice", "u-1", "trace-1"},
		{Subject{Kind: "service_account", ID: "s-1", Name: "web/ci-bot"}.AskedBy(""), "sa:web/ci-bot", "s-1", ""},
		{Subject{Anonymous: true}.AskedBy("trace-2"), "anonymous", nil, "trace-2"},
		{AskedBy{}, nil, nil, ""},
	} {
		ev := e.decisionEvent(EventWriteAllowed, MirrorSubject(), Coordinate{}, Decision{Outcome: Allow, Reason: ReasonShadowCheck, AskedBy: c.by})
		var d map[string]any
		if err := json.Unmarshal(ev.Details, &d); err != nil {
			t.Fatal(err)
		}
		if ev.Actor.Kind != "system" || ev.Source.TraceID != c.trace || d["askedBy"] != c.askedBy || d["askedById"] != c.byID || d["reason"] != "shadow-check" {
			t.Errorf("%+v: actor %+v, trace %q, details %v", c.by, ev.Actor, ev.Source.TraceID, d)
		}
	}
}
