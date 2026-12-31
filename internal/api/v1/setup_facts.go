package v1

import (
	"context"
	"encoding/json"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/api/edge"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// setupFacts reads what a format's setup snippets depend on beyond the repository's address (formats/rpm.md R-RPM-025, ADR-707): the
// folders the repository offers and the facts of the one the request names (root, nil for none). ok is false for a format without the
// capability, whose snippets name no folder; a root it names is refused. The units of the repository's index are read through the
// format's index state (R-API-090): of a virtual repository without an index of its own from its local members (setupUnits), of a remote
// with those whose stored signature no key checks (setupUpstream, Q-RPM-27620); a failed read offers none and renders the snippets without
// them. A remote's upstream and allowed sections and a virtual repository's readable members come from the snapshot (setupRemote,
// setupMembers).
func (s *Server) setupFacts(ctx context.Context, acc *edge.Access, f formats.Format, repo repository.Repository, root *string) (facts formats.SetupFacts, ok bool, err error) {
	sf := formats.CapabilitiesOf(f).SetupFacter
	if sf == nil {
		if root != nil {
			return formats.SetupFacts{}, false, refusedParam(errs.InvalidValue("root", errs.ReasonNotForKind, "is not offered for the format "+repo.Format))
		}
		return formats.SetupFacts{}, false, nil
	}
	in := formats.SetupRepo{Class: repo.Class, Config: json.RawMessage(repo.Config)}
	if root != nil {
		if !sf.SetupRoot(*root) {
			return formats.SetupFacts{}, false, refusedParam(errs.InvalidValue("root", errs.ReasonPath, "is not a folder of the repository the snippets can name"))
		}
		in.Root = strings.Trim(*root, "/")
	}
	setupRemote(repo, &in)
	in.Members = setupMembers(ctx, acc, repo)
	if repo.Class == repository.Remote {
		s.setupUpstream(ctx, repo, &in)
	} else {
		in.Units = s.setupUnits(ctx, acc, repo)
	}
	return sf.SetupFacts(in), true, nil
}

// setupRemote fills what a remote repository's snapshot says of its upstream: the address and the sections its delivery rules allow.
func setupRemote(repo repository.Repository, in *formats.SetupRepo) {
	if rs, isRemote := repo.Remote(); isRemote {
		in.URL, in.Allowed = rs.URL, repo.Delivery().AllowedSections()
	}
}

// setupMembers are the effective members of a virtual repository that a setup may read ([formats.SetupRepo]): those of its format that the
// caller may read, none for another class. A setup says nothing of any other member (R-AUTHZ-009).
func setupMembers(ctx context.Context, acc *edge.Access, repo repository.Repository) []formats.SetupRepo {
	var of []repository.Repository
	for _, m := range repo.Members() {
		if m.Format == repo.Format {
			of = append(of, m)
		}
	}
	var out []formats.SetupRepo
	for _, m := range readableOf(ctx, acc, of) {
		in := formats.SetupRepo{Class: m.Class, Config: json.RawMessage(m.Config)}
		setupRemote(m, &in)
		out = append(out, in)
	}
	return out
}

// setupUnits are the units of the index a repository's setup may name (R-API-090), each once. A virtual repository that keeps no index of
// its own, by the rule of its index state (keepsIndex, Q-REPO-682), has those of its local members the caller may read: the caller could
// read each at the member itself. None for a remote, whose units setupUpstream reads, and for a format without an index state.
func (s *Server) setupUnits(ctx context.Context, acc *edge.Access, repo repository.Repository) []string {
	idx := s.o.IndexStates[repo.Format]
	if idx == nil || repo.Class == repository.Remote {
		return nil
	}
	of := []repository.Repository{repo}
	if repo.Class == repository.Virtual && !keepsIndex(s.o.Reindexers[repo.Format], &repo) {
		of = readableOf(ctx, acc, localRepositories(repo))
	}
	var out []string
	for i := range of {
		units, err := idx.State(ctx, of[i].NumericID())
		if err != nil {
			continue
		}
		for _, u := range units {
			if !slices.Contains(out, u.Unit) {
				out = append(out, u.Unit)
			}
		}
	}
	return out
}

// readableOf filters repositories to those the caller may read; none without a decision point.
func readableOf(ctx context.Context, acc *edge.Access, repos []repository.Repository) []repository.Repository {
	if acc == nil || len(repos) == 0 {
		return nil
	}
	names := make([]qname.Repo, len(repos))
	for i := range repos {
		names[i] = repos[i].Name
	}
	readable, err := acc.Readable(ctx, names)
	if err != nil {
		return nil
	}
	return slices.DeleteFunc(repos, func(r repository.Repository) bool { return !slices.Contains(readable, r.Name) })
}

// setupUpstream reads what a remote repository holds of its upstream's index, and the units of it that sign while the repository holds no
// upstream keys. It asks no upstream.
func (s *Server) setupUpstream(ctx context.Context, repo repository.Repository, in *formats.SetupRepo) {
	if up, ok := s.o.IndexStates[repo.Format].(UpstreamIndexService); ok {
		if units, err := up.Upstream(ctx, repo.NumericID()); err == nil {
			for _, u := range units {
				in.Units = append(in.Units, u.Unit)
			}
		}
	}
	if sigs := s.o.UpstreamSignatures[repo.Format]; sigs != nil {
		if roots, err := sigs.Unchecked(ctx, repo.NumericID(), in.Config); err == nil {
			in.Unchecked = roots
		}
	}
}

// setupRoots is the answer's root and roots of a format with the capability: roots absent where clients read the repository at its
// address alone (SetupFacts.Roots nil), else the list, empty included.
func setupRoots(facts formats.SetupFacts) (root *string, roots *[]string) {
	root = &facts.Root
	if facts.Roots != nil {
		list := append([]string{}, facts.Roots...)
		roots = &list
	}
	return root, roots
}
