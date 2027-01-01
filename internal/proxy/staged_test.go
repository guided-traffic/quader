package proxy

import (
	"cmp"
	"context"
	"io"
	"net/http"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/uploads"
)

// partStager is a stager whose part size is all the admission asks.
type partStager struct {
	Stager
	part int64
}

func (s partStager) PartSize() int64 { return s.part }

func (partStager) StageFill(context.Context, int64, io.Reader, uploads.FillOptions) (*uploads.Fill, error) {
	panic("not staged in this test")
}

// admitting accepts every response and has a fill hook when hook is set.
type admitting struct{ inspecting }

func (admitting) AcceptResponse(string, *http.Response) error { return nil }

// admittingStreamed has a fill hook that lets the artifact stream (StreamedFill) and reads its body.
type admittingStreamed struct{ admitting }

func (admittingStreamed) StreamsFill(string) bool { return true }

// admittingStaged has a fill hook that reads the size and the digests alone (StagedFill).
type admittingStaged struct{ admittingStreamed }

func (admittingStaged) InspectsStagedFill(string) bool { return true }

// unlistedHook has a fill hook that reads the body of an artifact the metadata do not list (UnlistedFill).
type unlistedHook struct{ admittingStreamed }

func (unlistedHook) InspectsUnlistedFill(string) bool { return true }

// TestR_STOR_118_AFillAboveOnePartIsAdmittedPastTheSpool: with a stager, an artifact above one part is admitted whatever the spool's
// budget, since the spool holds one part of it at a time, unless the format's fill hook reads its body; one of at most one part and every
// fill of a replica without a stager are still held to the spool. Sizes are declared lengths; no body is read.
func TestR_STOR_118_AFillAboveOnePartIsAdmittedPastTheSpool(t *testing.T) {
	const declared = 49_000_000_000
	rem := testRemote()
	lim := int64(50_000_000_000)
	rem.Settings.Limits.MaxArtifactBytes = &lim
	admit := func(st Stager, ad Adapter, length int64) error {
		f := &fetcher{
			e:  &Engine{o: Options{Config: hsProxyConfig(t), Spool: fillSpool(t, 1<<30), Stager: st}},
			rq: Request{Kind: Artifact, Remote: rem, Adapter: ad},
		}
		if res, ok := f.admitBody(context.Background(), &http.Response{StatusCode: http.StatusOK, ContentLength: length, Header: http.Header{}}); !ok {
			return res.err
		}
		return nil
	}
	refusedBySpool := func(err error) bool {
		ee, ok := errs.As(err)
		return ok && ee.Code == errs.CodeUpstreamItemTooLarge
	}
	accepting, hooked := admitting{}, admitting{inspecting{hook: true}}
	if err := admit(partStager{part: 5 << 20}, accepting, declared); err != nil {
		t.Fatalf("49 GB on a spool of 1 GiB with a stager: %v", err)
	}
	if err := admit(partStager{part: 5 << 20}, admittingStaged{admittingStreamed{hooked}}, declared); err != nil {
		t.Fatalf("49 GB whose hook reads its size and digests alone: %v", err)
	}
	if err := admit(partStager{part: 5 << 20}, admittingStreamed{hooked}, declared); !refusedBySpool(err) {
		t.Fatalf("49 GB whose hook reads the body while it streams: %v", err)
	}
	if err := admit(partStager{part: 5 << 20}, unlistedHook{admittingStreamed{hooked}}, declared); !refusedBySpool(err) {
		t.Fatalf("49 GB no metadata list, whose hook reads the body: %v", err)
	}
	if err := admit(partStager{part: 2 << 30}, accepting, 2<<30); !refusedBySpool(err) {
		t.Fatalf("one part of 2 GiB on a spool of 1 GiB: %v", err)
	}
	if err := admit(partStager{part: 5 << 20}, hooked, declared); !refusedBySpool(err) {
		t.Fatalf("49 GB whose hook reads the body before it streams: %v", err)
	}
	if err := admit(nil, accepting, declared); !refusedBySpool(err) {
		t.Fatalf("49 GB without a stager: %v", err)
	}
}

// TestR_RPM_016_AHookOfUnlistedArtifactsRunsForNoOther: the hook of a format that only learns what the metadata do not say runs for an
// artifact the remote stores whose bytes no announced digest holds, and any other hook for every artifact. Unit, microseconds, no body.
func TestR_RPM_016_AHookOfUnlistedArtifactsRunsForNoOther(t *testing.T) {
	hooked := admittingStreamed{admitting{inspecting{hook: true}}}
	listed := Digests{SHA256: make([]byte, 32)}
	for _, c := range []struct {
		name     string
		ad       Adapter
		expected Digests
		through  bool
		want     bool
		policy   string
	}{
		{"unlisted", unlistedHook{hooked}, Digests{}, false, true, ""},
		{"listed, a policy that compares nothing", unlistedHook{hooked}, listed, false, true, repository.ChecksumIgnore},
		{"listed, passed through by such a policy's remote", unlistedHook{hooked}, listed, true, false, repository.ChecksumIgnore},
		{"listed", unlistedHook{hooked}, listed, false, false, ""},
		{"unlisted, passed through", unlistedHook{hooked}, Digests{}, true, false, ""},
		{"another hook, listed", hooked, listed, false, true, ""},
		{"another hook, passed through", hooked, Digests{}, true, true, ""},
		{"no hook", unlistedHook{}, Digests{}, false, false, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			rem := testRemote()
			rem.Settings.Cache.StoreArtifacts = !c.through
			rem.Settings.Integrity.ChecksumPolicy = cmp.Or(c.policy, repository.ChecksumVerifyIfAvailable)
			if got := inspects(Request{Kind: Artifact, Remote: rem, Adapter: c.ad, Expected: c.expected}); got != c.want {
				t.Errorf("got %v, want %v", got, c.want)
			}
		})
	}
}
