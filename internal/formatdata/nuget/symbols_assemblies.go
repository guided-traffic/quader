package nuget

import (
	"context"
	"fmt"

	"github.com/guided-traffic/quader/internal/formats/nuget/nupkg"
	"github.com/guided-traffic/quader/internal/formats/nuget/symbols"
)

// maxNamedPDBs bounds the PDBs a run keeps of what the assemblies of one package name: two for every entry an archive may hold by default,
// where a build writes one per assembly.
const maxNamedPDBs = 2 * nupkg.DefaultMaxEntries

// assemblies are the assemblies of a version's .nupkg as one indexing run reads them (R-NUGET-021, Q-NUGET-34920): each at most once, and
// only while a .pdb of the symbol package is not named by one read before.
type assemblies struct {
	pkg *nupkg.Archive
	// read is what one assembly names, as symbols.Identity.Index spells it.
	read  func(ctx context.Context, e nupkg.Entry) ([]string, error)
	named map[string]struct{}
	done  map[string]struct{} // the paths read
	next  int                 // the entry find goes on from
	max   int                 // maxNamedPDBs
}

func newAssemblies(pkg *nupkg.Archive, read func(context.Context, nupkg.Entry) ([]string, error)) *assemblies {
	return &assemblies{pkg: pkg, read: read, named: map[string]struct{}{}, done: map[string]struct{}{}, max: maxNamedPDBs}
}

// names reports whether an assembly read so far names the PDB of this index.
func (s *assemblies) names(index string) bool { _, ok := s.named[index]; return ok }

// beside reads the assemblies at the .pdb's own path, where a build puts them.
func (s *assemblies) beside(ctx context.Context, pdb string) error {
	for _, p := range symbols.AssembliesBeside(pdb) {
		if e, ok := s.pkg.Lookup(p); ok {
			if err := s.take(ctx, e); err != nil {
				return err
			}
		}
	}
	return nil
}

// find reads further assemblies, in the archive's order, until one names the PDB of this index or none is left.
func (s *assemblies) find(ctx context.Context, index string) (bool, error) {
	for entries := s.pkg.Entries(); !s.names(index) && s.next < len(entries); s.next++ {
		if err := s.take(ctx, entries[s.next]); err != nil {
			return false, err
		}
	}
	return s.names(index), nil
}

// take reads one entry, if it is an assembly that was not read yet.
func (s *assemblies) take(ctx context.Context, e nupkg.Entry) error {
	if _, ok := s.done[e.Path]; ok || e.Dir || !symbols.IsAssembly(e.Path) {
		return nil
	}
	indexes, err := s.read(ctx, e)
	if err != nil {
		return err
	}
	s.done[e.Path] = struct{}{}
	for _, index := range indexes {
		s.named[index] = struct{}{}
	}
	if len(s.named) > s.max {
		return failed(ReasonTooLarge, fmt.Errorf("the assemblies of the package name more than %d PDBs", s.max))
	}
	return nil
}
