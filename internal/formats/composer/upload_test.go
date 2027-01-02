package composer

import (
	"bytes"
	"net/http"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/composer/composertest"
	"github.com/guided-traffic/quader/internal/formats/composer/minify"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// TestR_COMPOSER_005_AStoredEntryKeepsTimeInUTC: the stored members of a version's entry are composer.json's without name, which the row
// holds, and with time rewritten as RFC 3339 in UTC to the second, as Packagist writes it (Q-COMPOSER-15); the members keep their order.
func TestR_COMPOSER_005_AStoredEntryKeepsTimeInUTC(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{`{"name":"acme/hello","time":"2026-01-02 03:04:05","type":"library"}`, `{"time":"2026-01-02T03:04:05+00:00","type":"library"}`},
		{`{"name":"acme/hello","time":"2026-01-02T05:04:05+02:00"}`, `{"time":"2026-01-02T03:04:05+00:00"}`},
		{`{"name":"acme/hello","time":"2026-01-02"}`, `{"time":"2026-01-02T00:00:00+00:00"}`},
		{`{"name":"acme/hello"}`, `{}`},
		{`{"description":"x","name":"acme/hello","license":"MIT"}`, `{"description":"x","license":"MIT"}`},
	} {
		ms, err := minify.ParseEntry([]byte(c.in), untrusted.DefaultLimits())
		if err != nil {
			t.Fatal(err)
		}
		got, err := keptMembers(ms)
		if err != nil || string(got) != c.want {
			t.Errorf("%s: %s %v, want %s", c.in, got, err, c.want)
		}
	}
}

// TestR_COMPOSER_009_ADeployAtAnotherPathThatHasNoRoomIsNoRefusal: a deploy through /files/ to a path that is no archive's is answered by the
// memory guard's 503 where the replica has no room to read the archive, and with the archive's own path where it has (Q-ARCH-169330). Unit,
// an archive of a few hundred bytes.
func TestR_COMPOSER_009_ADeployAtAnotherPathThatHasNoRoomIsNoRefusal(t *testing.T) {
	b := composertest.Archive(composertest.Spec{Name: kitPackage, Version: "1.0.0"})
	for refuse, want := range map[bool]string{true: errs.CodeServerBusy, false: errs.CodeContentRefused} {
		h := formattest.NewHost(New(), hostOptions())
		ctx := (&formattest.WorkLedger{Refuse: refuse}).In(t.Context())
		rq, err := h.NewRequest(ctx, http.MethodPut, composertest.Path(kitPackage, "1.0.0"), bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		rq.Path, rq.ContentLength = formats.Path{Path: "package.zip"}, int64(len(b))
		_, err = New().RawDeploy(ctx, rq, formats.Digests{})
		if e, ok := errs.As(err); !ok || e.Code != want {
			t.Errorf("the deploy, without room %v: %v, want %s", refuse, err, want)
		}
	}
}
