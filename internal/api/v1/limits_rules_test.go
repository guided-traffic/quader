package v1

import (
	"context"
	"strconv"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/ci/claims"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/limits"
	"github.com/guided-traffic/quader/internal/qname"
)

// oneIssuer is a CI issuer list of one name.
type oneIssuer struct{ name, id string }

func (o oneIssuer) IssuerID(_ context.Context, name string) (string, bool, error) {
	return o.id, name == o.name, nil
}

func (o oneIssuer) IssuerName(_ context.Context, id string) (string, bool, error) {
	return o.name, id == o.id, nil
}

// R-LIM-011: a project and its repositories hold at most 1,000 rules together, whichever of them a rule is at; the rules of another
// project, of the instance and of a Bastion do not count, and those places have no bound. A generated snapshot, under a millisecond.
func TestR_LIM_011_AProjectAndItsRepositoriesHoldAThousandRules(t *testing.T) {
	project := limits.Place{Kind: limits.PlaceProject, ProjectID: "p-web", ProjectKey: "web"}
	repo := func(id int64) limits.Place {
		return limits.Place{Kind: limits.PlaceRepository, RepoID: id, Repo: qname.Repo{Project: "web", Key: "r" + strconv.FormatInt(id, 10)}, ProjectID: "p-web", ProjectKey: "web"}
	}
	other := limits.Place{Kind: limits.PlaceProject, ProjectID: "p-shop", ProjectKey: "shop"}
	bastion := limits.BastionPlace("b-1", "edge")
	var snap limits.Snapshot
	add := func(p limits.Place, n int) {
		for range n {
			snap.Rules = append(snap.Rules, limits.Rule{Place: p})
		}
	}
	add(limits.InstancePlace(), maxProjectRules+1)
	add(bastion, maxProjectRules+1)
	add(other, maxProjectRules)
	add(project, 400)
	add(repo(1), 300)
	add(repo(2), 300)
	for _, p := range []limits.Place{project, repo(1), repo(3), other, limits.InstancePlace(), bastion} {
		if err := projectRulesBound(snap, p); err != nil {
			t.Fatalf("a create that brings the place %+v to its bound is refused: %v", p, err)
		}
	}
	add(repo(2), 1)
	for _, p := range []limits.Place{project, repo(1), repo(3)} {
		wantRefusal(t, projectRulesBound(snap, p), 409, errs.CodeAssignmentLimit)
	}
	if err := projectRulesBound(snap, other); err != nil {
		t.Fatalf("another project's bound counts the rules of this one: %v", err)
	}
}

// R-LIM-011: the project ID of a CI project in a rule has the form a CI token's has: 1 to 1,024 visible ASCII characters. A number, a
// UUID in braces and a URL are what CI systems send; anything else is 422 invalid_who before the issuer is looked up. Microseconds.
func TestR_LIM_011_ACIProjectsIDInARuleHasTheFormOfACITokens(t *testing.T) {
	l := LimitsServices{CI: oneIssuer{"gitlab-main", "i-1"}}
	who := func(issuer, id string) (string, error) {
		_, ref, err := (&Server{}).whoOf(context.Background(), l, limits.InstancePlace(), map[string]any{"kind": "ciProject", "issuer": issuer, "projectId": id})
		return ref, err
	}
	for _, id := range []string{"4711", "{8f7c3f0e-3c0b-4a55-9d3e-0c5c3a1d2b4f}", "https://ci.example.com/job/acme/job/web/", strings.Repeat("9", claims.MaxIDBytes)} {
		if ref, err := who("gitlab-main", id); err != nil || ref != "i-1:"+id {
			t.Errorf("%q: %q %v", id, ref, err)
		}
	}
	for _, id := range []string{"", strings.Repeat("9", claims.MaxIDBytes+1), "47\x0011", "47 11", "47\x7f11", "47\n", "4711é"} {
		for _, issuer := range []string{"gitlab-main", "nobody"} {
			_, err := who(issuer, id)
			wantRefusal(t, err, 422, errs.CodeInvalidWho)
		}
	}
}

// R-LIM-011: the ID of a technical token in a rule, and in the subject of an explanation or a usage page, is the one its caller is
// counted under, however it is typed: a rule stored with the ID in upper case never applied. Anything but a UUID is 422 invalid_who.
// Microseconds.
func TestR_LIM_011_ATechnicalTokensIDIsTheOneItsCallerIsCountedUnder(t *testing.T) {
	const id = "0198a000-0000-7000-8000-00000000abcd"
	s, l := &Server{}, LimitsServices{}
	for _, typed := range []string{id, strings.ToUpper(id), "0198A000-0000-7000-8000-00000000abcd"} {
		kind, ref, err := s.whoOf(context.Background(), l, limits.InstancePlace(), map[string]any{"kind": "technicalToken", "technicalToken": typed})
		if err != nil || kind != limits.WhoTechnicalToken || ref != id {
			t.Errorf("a rule for %q names %q %q, %v", typed, kind, ref, err)
		}
		if subj, err := s.subjectOfParam(context.Background(), l, "technicalToken", typed); err != nil || subj.Ref != id {
			t.Errorf("the subject of %q is %q, %v", typed, subj.Ref, err)
		}
	}
	for _, typed := range []string{"", "nightly-mirror", id + "0"} {
		_, _, err := s.whoOf(context.Background(), l, limits.InstancePlace(), map[string]any{"kind": "technicalToken", "technicalToken": typed})
		wantRefusal(t, err, 422, errs.CodeInvalidWho)
	}
}
