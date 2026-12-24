package repository

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	rc "github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
)

// oneByID is a snapshot that answers every ID with one repository or one error.
type oneByID struct {
	Reader
	repo Repository
	err  error
}

func (o oneByID) ByID(context.Context, int64) (Repository, error) { return o.repo, o.err }

// TestR_CUR_003_ADeciderAnswersThatItCannotReadTheRules: a snapshot that cannot be read is an error, never "every version is delivered"
// (Q-CUR-110); a repository that is gone and one that is no remote deliver everything, and a remote decides by its rules. Unit, a reader in
// memory, microseconds, no data.
func TestR_CUR_003_ADeciderAnswersThatItCannotReadTheRules(t *testing.T) {
	f := newRouteFixture(t)
	remote, err := WithRules(f.repo("remote", Remote, "npmlike"), rc.AllExceptBlocked,
		[]rules.Rule{{Kind: rc.KindVersion, Name: "left-pad", Version: "1.0.0", Effect: rc.Block}}, DeliveryCanon(f.cat, "npmlike"))
	if err != nil {
		t.Fatal(err)
	}
	down := errs.E(errs.Unavailable, errs.CodeUnavailable, "retry", errs.WithRetryAfter(time.Second))
	for _, tc := range []struct {
		name, id  string
		reader    Reader
		fails     error
		delivered bool
	}{
		{"the snapshot cannot be read", "7", oneByID{err: down}, down, false},
		{"an ID that is none", "seven", oneByID{repo: remote}, errAny, false},
		{"a repository that is gone", "7", oneByID{err: errs.E(errs.NotFound, errs.CodeRepositoryNotFound, "no such repository")}, nil, true},
		{"a local repository", "7", oneByID{repo: f.repo("local", Local, "npmlike")}, nil, true},
		{"a remote whose rules block the version", "7", oneByID{repo: remote}, nil, false},
		{"no snapshot wired", "7", nil, nil, true},
	} {
		t.Run("R-CUR-003 "+tc.name, func(t *testing.T) {
			got, err := Decider{Reader: tc.reader}.Rules(t.Context(), tc.id)
			if tc.fails != nil {
				if got != nil || err == nil || (!errors.Is(tc.fails, errAny) && !errors.Is(err, tc.fails)) {
					t.Fatalf("the rules %v, %v; want none and %v", got, err, tc.fails)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if d := got.Decide("left-pad", "1.0.0"); d.Delivered != tc.delivered {
				t.Errorf("left-pad 1.0.0: %+v, want delivered %v", d, tc.delivered)
			}
			if d := got.Package("right-pad"); !d.Delivered {
				t.Errorf("a package no rule names: %+v, want it delivered", d)
			}
		})
	}
}

// errAny stands for an error whose kind the case leaves open.
var errAny = errors.New("any error")
