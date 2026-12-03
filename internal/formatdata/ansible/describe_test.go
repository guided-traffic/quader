package ansible

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

type background struct {
	err   error
	asked []string
}

func (b *background) Upstream(_ context.Context, _ int64, jobID string) (discover.Upstream, error) {
	b.asked = append(b.asked, jobID)
	return nil, b.err
}

// TestR_ANS_060_TheDescribeJobHandsTheFormatTheUpstreamOfItsRepository: the handler builds the upstream of the job's repository for
// the run and hands it the format's work with the repository and the collection; a repository that is gone ends the job, any other
// failure of the upstream is the job's error, and arguments that do not read fail it for good. Unit, microseconds.
func TestR_ANS_060_TheDescribeJobHandsTheFormatTheUpstreamOfItsRepository(t *testing.T) {
	args, err := json.Marshal(DescribeArgs{RepoID: 7, Name: "acme.tools"})
	if err != nil {
		t.Fatal(err)
	}
	run := &jobs.Run{Job: jobs.Job{ID: "job-1", Args: args}}
	var got []string
	describe := func(_ context.Context, _ discover.Upstream, repoID int64, name string) error {
		got = append(got, DescribeKey(repoID, name))
		return nil
	}
	bg := &background{}
	if err := DescribeHandler(bg, describe)(context.Background(), run); err != nil || len(got) != 1 || got[0] != "ansible-describe:7:acme.tools" ||
		len(bg.asked) != 1 || bg.asked[0] != "job-1" {
		t.Errorf("a run: %v, described %v, upstreams of %v", err, got, bg.asked)
	}
	got = nil
	bg.err = errs.E(errs.NotFound, errs.CodeNotFound, "gone")
	if err := DescribeHandler(bg, describe)(context.Background(), run); err != nil || len(got) != 0 {
		t.Errorf("a repository that is gone: %v, described %v", err, got)
	}
	bg.err = errors.New("no engine")
	if err := DescribeHandler(bg, describe)(context.Background(), run); err == nil || len(got) != 0 {
		t.Errorf("an upstream that fails: %v, described %v", err, got)
	}
	bad := &jobs.Run{Job: jobs.Job{ID: "job-2", Args: []byte(`[`)}}
	if err := DescribeHandler(bg, describe)(context.Background(), bad); !jobs.IsPermanent(err) {
		t.Errorf("arguments that do not read: %v, want a permanent failure", err)
	}
}
