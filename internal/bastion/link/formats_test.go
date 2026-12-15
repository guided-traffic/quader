package link_test

import (
	"net/http"
	"reflect"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/bastion/maintest"
)

// TestR_BAS_057_TheHandshakeCarriesTheFormatTable: the link keeps the handshake's format table, bound repository and its format
// until the next handshake, which the request flow reads (R-BAS-057, Q-BAS-170, Q-BAS-563), and a settings entry asks for at once
// (Q-BAS-579); a format the table does not name gets
// the defaults; a table or a binding the Bastion cannot rely on is a broken answer: the handshake fails and the replica is
// unreachable.
func TestR_BAS_057_TheHandshakeCarriesTheFormatTable(t *testing.T) {
	r := newRig(t, rigOpts{})
	r.main.SetBoundRepository("web/docker-hub", "oci")
	r.tickAfter(time.Second)
	st := r.l.State()
	if !st.Reachable || !reflect.DeepEqual(st.Formats, maintest.Formats()) || st.BoundRepository != "web/docker-hub" || st.BoundFormat != "oci" {
		t.Fatalf("the state after the handshake: reachable %v, formats %+v, bound %q", st.Reachable, st.Formats, st.BoundRepository)
	}
	if root, ok := st.Formats.RegistryRoot(); !ok || root.ID != "oci" || len(root.ReplayHeaders) != 4 {
		t.Fatalf("the registry root: %+v %v", root, ok)
	}
	if st.Formats.Lookup("clamav").RateLimitedStatus != http.StatusServiceUnavailable || st.Formats.Lookup("rubygems").RateLimitedStatus != http.StatusTooManyRequests {
		t.Fatal("the rate-limit statuses of the table and of a format it does not name")
	}

	// A binding moved or removed at the main installation reaches the Bastion with the settings entry the change writes (Q-BAS-579):
	// the poll reads it and the handshake it asks for brings the binding, well within the handshake interval.
	for _, b := range [][2]string{{"web/docker-local", "oci"}, {"", ""}} {
		hs := r.main.Calls("handshake")
		r.main.SetBoundRepository(b[0], b[1])
		r.main.AddEntry(iface.FeedEntry{Kind: iface.FeedSettings})
		r.tickAfter(2 * time.Second) // the poll reads the entry
		r.tickAfter(2 * time.Second) // the handshake it asked for
		if st := r.l.State(); st.BoundRepository != b[0] || st.BoundFormat != b[1] || r.main.Calls("handshake") != hs+1 {
			t.Fatalf("the binding after the settings entry: %q %q, %d handshakes", st.BoundRepository, st.BoundFormat, r.main.Calls("handshake")-hs)
		}
	}

	// A binding the Bastion cannot classify by is a broken answer: a repository without its format, and a format without a bound
	// prefix (Q-BAS-563).
	for _, b := range [][2]string{{"web/docker-hub", ""}, {"web/npm-local", "npm"}} {
		r.main.SetBoundRepository(b[0], b[1])
		r.l.RequestHandshake()
		r.tickAfter(time.Second)
		if st := r.l.State(); st.Reachable {
			t.Fatalf("the binding %q of %q was accepted", b[0], b[1])
		}
	}
	r.main.SetBoundRepository("", "")

	// Two formats with the registry root: the table is refused, and the replica is unreachable.
	bad := maintest.Formats()
	bad[0].RegistryRoot = true
	r.main.SetFormats(bad)
	r.l.RequestHandshake()
	r.tickAfter(time.Second)
	if st := r.l.State(); st.Reachable {
		t.Fatal("a table with two registry roots was accepted")
	}

	// A main installation that sends no table: an empty table, every format gets the defaults.
	r.main.SetFormats(nil)
	r.l.RequestHandshake()
	r.tickAfter(time.Second)
	st = r.l.State()
	if !st.Reachable || len(st.Formats) != 0 {
		t.Fatalf("no table: reachable %v, formats %+v", st.Reachable, st.Formats)
	}
	if _, ok := st.Formats.RegistryRoot(); ok || st.Formats.Lookup("oci").RateLimitedStatus != http.StatusTooManyRequests {
		t.Fatal("the defaults of an empty table")
	}
}
