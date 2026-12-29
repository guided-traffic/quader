package view

import (
	"context"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// Referenced is the version of the installation a text of another format's document names (formats/helm.md R-HELM-022): an image a Helm
// chart uses.
type Referenced struct {
	ID        string
	Format    string
	Name      string
	Key       string
	Version   string
	VersionID int64
	Repo      qname.Repo
}

// ReferenceRequest asks which versions a document's texts name.
type ReferenceRequest struct {
	// Format is the format the texts name artifacts of; one without a reference grammar (ReferenceReader) answers nothing.
	Format string
	Texts  []string
	// Origins are the installation's own addresses, whose references name a repository themselves.
	Origins []string
	// Near are the projects whose remotes are looked at first: those of the document that names the texts.
	Near []string
}

// place is where a reference may be held: a physical repository and the name the package has in it.
type place struct {
	repo int64
	name string
}

// Referenced returns, for each text of the request, the version it names that the caller may read, nil for none (R-HELM-022, ADR-938).
// A text with an address of the installation names its repository: a local or a remote one itself, a virtual one the first of its members
// that holds the version. Any other text is looked for in the remotes of the registry it names, those of the near projects first, then
// by name: never in a repository that holds a package of the same name from elsewhere. A version that is not held and one the caller may
// not read are answered alike. Two statements whatever the number of texts, none when no repository comes into question.
func (s *Service) Referenced(ctx context.Context, sc Scope, req ReferenceRequest) ([]*Referenced, error) {
	out := make([]*Referenced, len(req.Texts))
	a, _ := s.adapters.For(req.Format)
	reader, ok := a.(ReferenceReader)
	if !ok {
		return out, nil
	}
	repos, _ := sc.dependentRepos(req.Format, "")
	remotes := sc.upstreams(repos)
	arg := q.PackageViewReferencedParams{
		Places: []int32{}, RepoIds: []int64{}, Names: []string{}, Versions: []string{}, Digests: [][]byte{},
		Whole: ids(sc.whole), Rows: keys(sc.rows), Readable: sc.readableArg(),
	}
	var textOf []int
	for i, text := range req.Texts {
		r, ok := reader.ReadReference(text)
		if !ok {
			continue
		}
		for _, p := range sc.places(reader, req, r, remotes) {
			if !slices.Contains(repos, p.repo) {
				continue
			}
			arg.Places = append(arg.Places, int32(len(textOf))) //nolint:gosec // at most 64 texts times the remotes of a registry
			arg.RepoIds, arg.Names = append(arg.RepoIds, p.repo), append(arg.Names, p.name)
			arg.Versions, arg.Digests = append(arg.Versions, r.Version), append(arg.Digests, append([]byte{}, r.Digest...))
			textOf = append(textOf, i)
		}
	}
	if len(textOf) == 0 {
		return out, nil
	}
	arg.Scope = slices.Compact(slices.Sorted(slices.Values(arg.RepoIds)))
	withheld, err := s.withheld(ctx, sc, []string{req.Format}, arg.Scope)
	if err != nil {
		return nil, err
	}
	arg.Withheld = ids(withheld)
	var rows []q.PackageViewReferencedRow
	if err := s.read(ctx, func(qs *q.Queries) (err error) {
		rows, err = qs.PackageViewReferenced(ctx, arg)
		return err
	}); err != nil {
		return nil, err
	}
	// The rows come in the order of the places, a text's best place first.
	for _, r := range rows {
		if i := textOf[r.Place]; out[i] == nil {
			out[i] = &Referenced{
				ID: ID(r.Format, r.Name), Format: r.Format, Name: r.DisplayName, Key: r.Name, Version: r.Version, VersionID: r.VersionID,
				Repo: sc.topo.Name(r.RepoID),
			}
		}
	}
	return out, nil
}

// upstreamOf is a remote repository and the upstream it reads.
type upstreamOf struct {
	repo int64
	name qname.Repo
	url  string
}

// upstreams returns the remote repositories among repos with their upstreams, in the order of repos.
func (sc Scope) upstreams(repos []int64) []upstreamOf {
	var out []upstreamOf
	for _, id := range repos {
		if r, ok := sc.topo.Repository(id); ok {
			if st, ok := r.Remote(); ok {
				out = append(out, upstreamOf{repo: id, name: r.Name, url: st.URL})
			}
		}
	}
	return out
}

// places returns where a reference may be held, the first place first.
func (sc Scope) places(reader ReferenceReader, req ReferenceRequest, r Reference, remotes []upstreamOf) []place {
	for _, origin := range req.Origins {
		if path, own := reader.ReferencedAt(origin, r); own {
			return sc.ownPlaces(reader, req.Format, path)
		}
	}
	var near, far []place
	for _, rm := range remotes {
		name, ok := reader.ReferencedAt(rm.url, r)
		switch {
		case !ok:
		case slices.Contains(req.Near, rm.name.Project):
			near = append(near, place{rm.repo, name})
		default:
			far = append(far, place{rm.repo, name})
		}
	}
	return append(near, far...)
}

// ownPlaces are the places of a reference at an address of the installation: "<project>/<repository>/<name>".
func (sc Scope) ownPlaces(reader ReferenceReader, format, path string) []place {
	parts := strings.SplitN(path, "/", 3)
	if len(parts) != 3 {
		return nil
	}
	id := sc.topo.ID(qname.Repo{Project: parts[0], Key: parts[1]})
	repo, ok := sc.topo.Repository(id)
	if !ok || repo.Format != format {
		return nil
	}
	if repo.Class != repository.Virtual {
		return []place{{id, storedName(reader, repo, parts[2])}}
	}
	if !sc.virtualReadable[id] {
		return nil
	}
	var out []place
	for _, m := range sc.topo.Members(id) {
		if member, ok := sc.topo.Repository(m); ok && sc.topo.AdmitsFor(id, m, parts[2]) {
			out = append(out, place{m, storedName(reader, member, parts[2])})
		}
	}
	return out
}

// storedName is the name a repository stores a package under: in a remote the format's canonical spelling of it.
func storedName(reader ReferenceReader, repo repository.Repository, name string) string {
	if st, ok := repo.Remote(); ok {
		return reader.StoredName(st.URL, name)
	}
	return name
}
