package v1

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/repository"
)

// setupFacts reads what a format's setup snippets depend on beyond the repository's address (formats/rpm.md R-RPM-025, ADR-707): the
// folders the repository offers and the facts of the one the request names (root, nil for none). ok is false for a format without the
// capability, whose snippets name no folder; a root it names is refused. The units of the repository's index are read through the
// format's index state (R-API-090) for a local and a virtual repository; a failed read offers none and renders the snippets without them.
func (s *Server) setupFacts(ctx context.Context, f formats.Format, repo repository.Repository, root *string) (facts formats.SetupFacts, ok bool, err error) {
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
	if rs, isRemote := repo.Remote(); isRemote {
		in.URL = rs.URL
	}
	if idx := s.o.IndexStates[repo.Format]; idx != nil && repo.Class != repository.Remote {
		if units, err := idx.State(ctx, repo.NumericID()); err == nil {
			for _, u := range units {
				in.Units = append(in.Units, u.Unit)
			}
		}
	}
	return sf.SetupFacts(in), true, nil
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
