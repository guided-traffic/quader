package formathost

import (
	"net/http"
	"sync"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/deb"
	"github.com/guided-traffic/quader/internal/formats/rpm"
	"github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
	"github.com/guided-traffic/quader/internal/repository"
)

var registerListed = sync.OnceFunc(func() {
	formats.Register(deb.New())
	formats.Register(rpm.New())
})

// TestR_CUR_003_AListedFileNothingHoldsToItsRowIsDecidedStoredOnly: where the checksum policy compares nothing, the rules decide a file an
// index lists by what it says itself once it is stored, so its fill is held and a body the engine does not store is refused. A file whose
// bytes are compared with the announced digest waits for nothing, nor does a source package's file, which no rule names. Unit,
// microseconds, no data.
func TestR_CUR_003_AListedFileNothingHoldsToItsRowIsDecidedStoredOnly(t *testing.T) {
	registerListed()
	byFormat := map[string]formats.Format{"deb": deb.New(), "rpm": rpm.New()}
	listed := formats.Digests{SHA256: make([]byte, 32)}
	for _, c := range []struct {
		name, format, path, policy string
		waits                      bool
	}{
		{"an RPM package", "rpm", "Packages/tool-1.0-1.noarch.rpm", repository.ChecksumIgnore, true},
		{"an RPM package whose name names none", "rpm", "Packages/current.rpm", repository.ChecksumIgnore, true},
		{"a Debian package", "deb", "pool/main/t/tool/tool_1.0_amd64.deb", repository.ChecksumIgnore, true},
		{"a Debian package whose name names none", "deb", "pool/tool-1.0-amd64.deb", repository.ChecksumIgnore, true},
		{"a source package's file", "deb", "pool/main/t/tool/tool_1.0.orig.tar.gz", repository.ChecksumIgnore, false},
		{"an RPM package held to its row", "rpm", "Packages/tool-1.0-1.noarch.rpm", repository.ChecksumVerifyIfAvailable, false},
		{"a Debian package held to its row", "deb", "pool/main/t/tool/tool_1.0_amd64.deb", repository.ChecksumVerifyIfAvailable, false},
	} {
		doc := `{"remote":{"url":"https://upstream.example.org/","integrity":{"checksumPolicy":"` + c.policy + `"}}}`
		repo, err := repository.Build(7, 1, qr(c.format+"-remote"), repository.Remote, c.format, []byte(doc), nil)
		if err != nil {
			t.Fatal(err)
		}
		rule := rules.Rule{Kind: remotecuration.KindPackage, Name: "other", Effect: remotecuration.Block}
		if repo, err = repository.WithRules(repo, remotecuration.AllExceptBlocked, []rules.Rule{rule}, rules.Canon{}); err != nil {
			t.Fatal(err)
		}
		e := &fillingEngine{status: http.StatusOK}
		h := backgroundTestHost(t, e, byIDReader{repo: repo})
		h.o.Decider, h.o.Formats = &fakeDecider{}, func(id string) (formats.Format, bool) { f, ok := byFormat[id]; return f, ok }
		rq := testRequest(formats.Download)
		rq.Repo = &repo
		h.Begin(rq)
		if err := (&remote{h: h, e: e}).Artifact(rq.Context(), rq, formats.Path{Path: c.path}, listed, &ownBody{h: http.Header{}}); err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		refused := e.got.BodyGate != nil && rules.IsPackageUnknown(e.got.BodyGate(rq.Context(), [32]byte{}))
		if e.got.HoldFill != c.waits || refused != c.waits {
			t.Errorf("%s: the fill is held %v, an unstored body refused %v; want %v for both", c.name, e.got.HoldFill, refused, c.waits)
		}
	}
}
