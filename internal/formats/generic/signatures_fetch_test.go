package generic

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// TestR_GENERIC_023_WhichFilesAGateAsksSignaturesFor: a file's target names its path and its digest; a signature file, a checksum file
// and a path the queue of the fetches would not take have none. Unit, no I/O.
func TestR_GENERIC_023_WhichFilesAGateAsksSignaturesFor(t *testing.T) {
	sum := [32]byte{0xab}
	digest := "@sha256:ab" + strings.Repeat("0", 62)
	long := strings.Repeat("a", maxFetchTarget-len(digest))
	for p, want := range map[string]string{
		"v1/tool.bin": "v1/tool.bin" + digest, long: long + digest, long + "a": "", "v1/tool.bin.asc": "", "v1/tool.bin.sigstore.json": "",
		"v1/tool.bin.sha256": "",
	} {
		got, ok := remoteAdapter{}.SignatureTarget(p, sum)
		if ok != (want != "") || ok && got != want {
			t.Errorf("the target of %.40s is %.40q, %v; want %.40q", p, got, ok, want)
		}
	}
}

// sibling answers the artifacts of a run by their paths.
type sibling struct {
	discover.Upstream
	answers map[string]error
	asked   []string
}

func (s *sibling) Artifact(_ context.Context, p string, _ int64) ([]byte, bool, error) {
	s.asked = append(s.asked, p)
	err := s.answers[p]
	return nil, err == nil, err
}

// TestR_GENERIC_023_TheFetchAsksForEverySignatureFile: a run asks for each name once and takes an answer that is no file as none; an
// upstream that does not answer ends it with the error, for the job to try again. Unit, no I/O.
func TestR_GENERIC_023_TheFetchAsksForEverySignatureFile(t *testing.T) {
	target, _ := remoteAdapter{}.SignatureTarget("a@b/x", [32]byte{1})
	names := []string{"a@b/x.sigstore.json", "a@b/x.jws.sig", "a@b/x.cose.sig", "a@b/x.asc", "a@b/x.sig"}
	u := &sibling{answers: map[string]error{
		names[0]: errs.E(errs.UpstreamFailed, errs.CodeUpstreamAuthFailed, ""),
		names[1]: errs.E(errs.UpstreamFailed, errs.CodeUpstreamContentTypeBlocked, ""),
		names[2]: movedAnswer(),
	}}
	if err := (remoteAdapter{}).FetchSignatures(context.Background(), u, target); err != nil || !slices.Equal(u.asked, names) {
		t.Errorf("the run asked for %q and ended with %v, want %q and no error", u.asked, err, names)
	}
	down := errs.E(errs.UpstreamFailed, errs.CodeUpstreamUnreachable, "")
	u = &sibling{answers: map[string]error{names[1]: down}}
	if err := (remoteAdapter{}).FetchSignatures(context.Background(), u, target); !errors.Is(err, down) || len(u.asked) != 2 {
		t.Errorf("a run without an answer asked %d times and ended with %v, want 2 and the error", len(u.asked), err)
	}
	u = &sibling{}
	if err := (remoteAdapter{}).FetchSignatures(context.Background(), u, "keys"); err != nil || len(u.asked) != 0 {
		t.Errorf("a target of another form asked for %q (%v)", u.asked, err)
	}
}
