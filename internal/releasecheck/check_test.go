package releasecheck

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/outbound"
)

type fakeStore struct {
	on     bool
	stored []Result
}

func (f *fakeStore) ReleaseCheckEnabled(context.Context) (bool, error) { return f.on, nil }
func (f *fakeStore) StoreReleaseCheck(_ context.Context, r Result) error {
	f.stored = append(f.stored, r)
	return nil
}

var checkTime = time.Date(2026, 12, 25, 8, 38, 2, 0, time.UTC)

// check runs one check of a server that answers with h.
func check(t *testing.T, on bool, h http.HandlerFunc) (*fakeStore, Result, bool) {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	st := &fakeStore{on: on}
	c := Checker{
		Store: st, Client: srv.Client(), URL: srv.URL + "/index.yaml", Running: "v0.399.10",
		Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Now: func() time.Time { return checkTime },
	}
	r, ran, err := c.Run(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return st, r, ran
}

// TestR_OPS_1080_TheRequestNamesNothingOfTheInstallation reads the whole request: the address, no body, and the headers a client of Go
// sends with the product's name alone.
func TestR_OPS_1080_TheRequestNamesNothingOfTheInstallation(t *testing.T) {
	var got *http.Request
	st, r, ran := check(t, true, func(w http.ResponseWriter, q *http.Request) {
		got = q
		_, _ = io.WriteString(w, index(entry("0.400.0", "2026-12-25T07:42:26Z")))
	})
	if !ran || r.Reason != "" || r.Newest.Version != "v0.400.0" || r.By != "v0.399.10" || !r.CheckedAt.Equal(checkTime) {
		t.Errorf("%+v, ran %v", r, ran)
	}
	if len(st.stored) != 1 || st.stored[0] != r {
		t.Errorf("stored %+v", st.stored)
	}
	if got.Method != http.MethodGet || got.RequestURI != "/index.yaml" || got.ContentLength != 0 {
		t.Errorf("%s %s, %d bytes", got.Method, got.RequestURI, got.ContentLength)
	}
	for k, v := range got.Header {
		switch {
		case k == "User-Agent" && len(v) == 1 && v[0] == "quader":
		case k == "Accept-Encoding" && len(v) == 1 && v[0] == "gzip":
		default:
			t.Errorf("the request carries %s: %v", k, v)
		}
	}
}

func TestR_OPS_1080_AFailedCheckIsAnOutcome(t *testing.T) {
	for name, c := range map[string]struct {
		h      http.HandlerFunc
		reason string
		status int
	}{
		"the repository answers an error": {func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNotFound) }, ReasonStatus, 404},
		"the answer is no index":          {func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "<html></html>") }, ReasonUnreadable, 0},
		"the answer is too large": {func(w http.ResponseWriter, _ *http.Request) {
			_, _ = io.WriteString(w, strings.Repeat("#", MaxIndexBytes+1))
		}, ReasonTooLarge, 0},
		"the connection breaks": {func(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) }, outbound.ReasonRequestFailed, 0},
	} {
		t.Run(name, func(t *testing.T) {
			st, r, ran := check(t, true, c.h)
			if !ran || r.Reason != c.reason || r.Status != c.status || r.Newest != (Release{}) || len(st.stored) != 1 {
				t.Errorf("%+v, ran %v, stored %d", r, ran, len(st.stored))
			}
		})
	}
}

func TestR_OPS_1080_OffFetchesNothing(t *testing.T) {
	asked := false
	st, _, ran := check(t, false, func(http.ResponseWriter, *http.Request) { asked = true })
	if ran || asked || len(st.stored) != 0 {
		t.Errorf("ran %v, asked %v, stored %d", ran, asked, len(st.stored))
	}
}

// TestR_OPS_1080_AStoppedReplicaLeavesNoOutcome: a check cut by the shutdown says nothing about the repository.
func TestR_OPS_1080_AStoppedReplicaLeavesNoOutcome(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		cancel()
		<-r.Context().Done()
	}))
	defer srv.Close()
	st := &fakeStore{on: true}
	c := Checker{Store: st, Client: srv.Client(), URL: srv.URL, Log: slog.New(slog.DiscardHandler), Now: time.Now}
	if _, ran, err := c.Run(ctx); ran || !errors.Is(err, context.Canceled) || len(st.stored) != 0 {
		t.Errorf("ran %v, %v, stored %d", ran, err, len(st.stored))
	}
}
