package v1

import (
	"net/http"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/packages/view"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// The prefixes of the packages a repository's local members hold (formats.SetupData.LocalPrefixes, formats/go.md R-GO-018): the go
// command's GONOSUMDB names the organizations' module paths, so that the public checksum database is never asked about them. The page
// reads them through the package view with the reader's scope, so a reader learns no path the reader may not read.

// localPrefixesField is the name a template reads the prefixes by; only a format whose templates name it has them read.
const localPrefixesField = ".LocalPrefixes"

// prefixPackages bounds the packages read for the prefixes: one page in name order, where the modules of one organization stand together.
const prefixPackages = 200

// readsLocalPrefixes reports whether a template names [localPrefixesField].
func readsLocalPrefixes(templates []formats.SetupTemplate) bool {
	for _, t := range templates {
		if strings.Contains(t.Template, localPrefixesField) {
			return true
		}
	}
	return false
}

// localMembers are the names of localRepositories.
func localMembers(repo repository.Repository) []qname.Repo {
	var out []qname.Repo
	for _, r := range localRepositories(repo) {
		out = append(out, r.Name)
	}
	return out
}

// localRepositories are the local repositories whose packages a repository's setup names: the repository itself when it is local, the
// local members of a virtual one (through a virtual member too, each once), none for a remote.
func localRepositories(repo repository.Repository) []repository.Repository {
	var out []repository.Repository
	seen := map[qname.Repo]bool{}
	var walk func(r repository.Repository)
	walk = func(r repository.Repository) {
		if seen[r.Name] {
			return
		}
		seen[r.Name] = true
		switch r.Class {
		case repository.Local:
			out = append(out, r)
		case repository.Virtual:
			for _, m := range r.Members() {
				walk(m)
			}
		}
	}
	walk(repo)
	return out
}

// distinctPrefixes cuts each name to its prefix and keeps each prefix once, in the names' order, at most the format's maximum.
func distinctPrefixes(pp formats.PackagePrefixer, names []string) []string {
	var out []string
	seen := map[string]bool{}
	for _, n := range names {
		p := pp.PackagePrefix(n)
		if p == "" || seen[p] {
			continue
		}
		seen[p] = true
		out = append(out, p)
		if len(out) == pp.MaxPackagePrefixes() {
			break
		}
	}
	return out
}

// setupLocalPrefixes reads the prefixes of a repository's setup: none for a format that cuts none or whose templates name none, for a
// repository without local members and when the read fails (the snippet then shows its example).
func (s *Server) setupLocalPrefixes(r *http.Request, ps PackageServices, f formats.Format, repo repository.Repository,
	templates []formats.SetupTemplate,
) []string {
	pp := formats.CapabilitiesOf(f).PackagePrefixer
	if pp == nil || !readsLocalPrefixes(templates) {
		return nil
	}
	locals := localMembers(repo)
	if len(locals) == 0 {
		return nil
	}
	ctx, sc, err := s.packageScope(r, ps, view.ScopeRequest{Formats: []string{repo.Format}})
	if err != nil {
		return nil
	}
	pkgs, err := ps.View.List(ctx, sc, view.Filter{Formats: []string{repo.Format}, Repositories: locals, HasRepositories: true},
		view.Order{Sort: "name"}, nil, prefixPackages)
	if err != nil {
		return nil
	}
	names := make([]string, len(pkgs))
	for i, p := range pkgs {
		names[i] = p.Key
	}
	return distinctPrefixes(pp, names)
}
