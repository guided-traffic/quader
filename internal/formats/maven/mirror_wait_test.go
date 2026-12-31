package maven

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// waitingUpstream is a planUpstream whose artifacts fail with err while it is set.
type waitingUpstream struct {
	*planUpstream
	err error
}

func (u *waitingUpstream) Artifact(ctx context.Context, p string, max int64) ([]byte, bool, error) {
	if u.err != nil {
		return nil, false, u.err
	}
	return u.planUpstream.Artifact(ctx, p, max)
}

// TestR_MVN_015_AVersionWhosePOMHadToWaitIsPlannedAgain: a POM that could not be read for now (no room in the replica's memory, a wait
// before the upstream, an upstream that failed) ends the plan with that error, so that the engine asks for the plan again and the main
// file is not missing from the mirror; the plan asked again holds it. An answer about the POM itself, which every attempt is told, plans
// the POM alone, whose fill counts it, and the other versions go on. Unit tier, microseconds; a POM of a few hundred bytes.
func TestR_MVN_015_AVersionWhosePOMHadToWaitIsPlannedAgain(t *testing.T) {
	pom, jar := kitFile("1.0", "pom"), kitFile("1.0", "jar")
	u := &waitingUpstream{planUpstream: &planUpstream{files: map[string][]byte{pom: pomWith("1.0", "")}}}
	plan := func(err error) ([]discover.Item, error) {
		u.err = err
		return New().Remote().ProbeContent(context.Background(), u, formats.Probe{Name: kitPackage, Version: "1.0", Files: []formats.Path{{Path: pom}}})
	}
	for name, err := range map[string]error{
		"no room in the memory":      errs.E(errs.Unavailable, errs.CodeServerBusy, "The replica is at the limit of what its memory holds; retry."),
		"a wait of the engine":       errors.New("mirror: background request deferred: circuit_open"),
		"an upstream that failed":    errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The upstream answered 503."),
		"an upstream out of reach":   errs.E(errs.UpstreamFailed, errs.CodeUpstreamUnreachable, "The upstream did not answer."),
		"a repository taken offline": errs.E(errs.NotFound, errs.CodeNotCachedOffline, "The repository is offline."),
	} {
		if items, got := plan(err); !errors.Is(got, err) || items != nil {
			t.Errorf("%s: planned %v with %v, want the error alone", name, paths(items), got)
		}
	}
	for name, err := range map[string]error{
		"refused by a gate":      errs.E(errs.Forbidden, errs.CodeForbidden, "The version is marked."),
		"blocked by a scan":      errs.E(errs.Unavailable, errs.CodeVulnerabilityDataMissing, "The version has no verdict yet."),
		"of another digest":      errs.E(errs.UpstreamFailed, errs.CodeUpstreamIntegrityMismatch, "The file is not the one its checksum names."),
		"too large":              errs.E(errs.UpstreamFailed, errs.CodeUpstreamItemTooLarge, "The file is larger than the repository takes."),
		"refused by its reader":  errs.E(errs.Unprocessable, errs.CodeContentRefused, "The POM is not read."),
		"refused by the account": errs.E(errs.UpstreamFailed, errs.CodeUpstreamAuthFailed, "The upstream refuses the account."),
	} {
		if items, got := plan(err); got != nil || !slices.Equal(paths(items), []string{pom}) {
			t.Errorf("%s: planned %v with %v, want the POM alone", name, paths(items), got)
		}
	}
	if items, err := plan(nil); err != nil || !slices.Equal(paths(items), []string{pom, jar}) {
		t.Errorf("asked again: planned %v with %v, want the POM and its main file", paths(items), err)
	}
}
