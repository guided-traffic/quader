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
