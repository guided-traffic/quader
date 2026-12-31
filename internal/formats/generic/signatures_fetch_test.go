package generic

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/signatures/fetch"
)

// TestR_GENERIC_023_WhichFilesAGateAsksSignaturesFor: a file's target names its path and its digest, up to the longest path a repository
// holds, and the queue of the fetches takes it; a signature file and a checksum file have none. Unit, no I/O.
func TestR_GENERIC_023_WhichFilesAGateAsksSignaturesFor(t *testing.T) {
	sum := [32]byte{0xab}
	digest := "@sha256:ab" + strings.Repeat("0", 62)
	long := pathOf(repository.MaxPathBytes)
	for p, want := range map[string]string{
		"v1/tool.bin": "v1/tool.bin" + digest, long: long + digest, "v1/tool.bin.asc": "", "v1/tool.bin.sigstore.json": "",
		"v1/tool.bin.sha256": "",
	} {
		got, ok := remoteAdapter{}.SignatureTarget(p, sum)
		if ok != (want != "") || ok && got != want {
			t.Errorf("the target of %.40s is %.40q, %v; want %.40q", p, got, ok, want)
		}
		if len(got) > fetch.MaxTargetBytes {
			t.Errorf("the target of %.40s has %d bytes, the queue takes %d", p, len(got), fetch.MaxTargetBytes)
		}
	}
}

// pathOf is a path of n bytes in folders of 200.
func pathOf(n int) string {
	return strings.Repeat(strings.Repeat("d", 200)+"/", n/201) + strings.Repeat("f", n%201)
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
// upstream that does not answer ends it with the error, for the job to try again. A name that no repository can store is not asked for: one
// longer than a path, or whose last segment is. Unit, no I/O.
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
	for _, c := range []struct {
		file string
		want []string
	}{
		{pathOf(repository.MaxPathBytes - 4), []string{".asc", ".sig"}},
		{pathOf(repository.MaxPathBytes), nil},
		{"v1/" + strings.Repeat("f", repository.MaxSegmentBytes-9), []string{".jws.sig", ".cose.sig", ".asc", ".sig"}},
	} {
		target, _ := remoteAdapter{}.SignatureTarget(c.file, [32]byte{1})
		u := &sibling{}
		err := remoteAdapter{}.FetchSignatures(context.Background(), u, target)
		var asked []string
		for _, p := range u.asked {
			asked = append(asked, strings.TrimPrefix(p, c.file))
		}
		if err != nil || !slices.Equal(asked, c.want) {
			t.Errorf("beside a path of %d bytes the run asked for %q (%v), want %q", len(c.file), asked, err, c.want)
		}
	}
}
