package terraform

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/terraform/version"
	"github.com/guided-traffic/quader/internal/qname"
)

// The network mirror of a virtual repository (R-TF-020): mirror/v1/<hostname>/<ns>/<type>/ serves the provider <hostname>/<ns>/<type>
// from the members whose upstream's host it is, and a local member's provider <ns>/<type> only for a host the request's endpoint binds
// to that member or to this virtual repository (host_roots, R-EP-006): only there does the provider's address name the local provider.
// A remote member answers by its own handlers, which answer only for its upstream's host, so the dispatch by host is theirs; the local
// members are decided here. Local members come first, as everywhere in the resolution order.

// mirrorMembers are the members that serve a mirror request: the local members bound to the host, planned by the local provider's name,
// then the remote members, planned by the origin address.
func mirrorMembers(ctx context.Context, rq *formats.Request, mp MirrorProvider) (locals, remotes []vmember, plan *formats.VirtualPlan, err error) {
	if locals, err = boundLocals(ctx, rq, mp); err != nil {
		return nil, nil, nil, err
	}
	rms, plan, err := planMembers(ctx, rq, MirrorVersionsPath(mp.Package()))
	if err != nil {
		return nil, nil, nil, err
	}
	for _, m := range rms {
		if m.pm.Tier != formats.TierLocal {
			remotes = append(remotes, m)
		}
	}
	return locals, remotes, plan, nil
}

// boundLocals are the local members whose provider the mirror serves for the host: all of them for a host bound to this virtual
// repository, the one bound to it otherwise, none for a host the endpoint does not bind. They are planned by the local provider's name.
func boundLocals(ctx context.Context, rq *formats.Request, mp MirrorProvider) ([]vmember, error) {
	root := boundRoot(rq, mp.Hostname)
	if root.IsZero() {
		return nil, nil
	}
	ms, _, err := planMembers(ctx, rq, ProviderVersionsPath(mp.Provider.Package()))
	if err != nil {
		return nil, err
	}
	var out []vmember
	for _, m := range ms {
		if m.pm.Tier == formats.TierLocal && (root == rq.Repo.Name || root == m.pm.Member.Name) {
			out = append(out, m)
		}
	}
	return out, nil
}

// boundRoot is the repository the request's endpoint binds the host to, the zero value for a host it does not bind. The mirror's
// hostname may carry a port; a binding names the host alone.
func boundRoot(rq *formats.Request, hostname string) qname.Repo {
	if rq.Endpoint.HostRoot == nil {
		return qname.Repo{}
	}
	host := hostname
	if h, _, err := net.SplitHostPort(hostname); err == nil {
		host = h
	}
	return rq.Endpoint.HostRoot(host)
}

// virtualMirrorIndex is index.json on a virtual repository: the versions of the bound local members and of the remote members of the
// host, together. A remote member that fails leaves its versions out; the answer is then marked partial, or is the failure when no
// member lists a version.
func (f Format) virtualMirrorIndex(ctx context.Context, rq *formats.Request, w http.ResponseWriter, mp MirrorProvider) error {
	locals, remotes, plan, err := mirrorMembers(ctx, rq, mp)
	if err != nil {
		return err
	}
	var list []string
	seen := map[string]bool{}
	add := func(v string) {
		if !seen[v] {
			seen[v] = true
			list = append(list, v)
		}
	}
	for _, m := range locals {
		live, _, err := m.rq.Host.Packages().Versions(ctx, m.rq.RepoRef(), mp.Provider.Package())
		if err != nil {
			return err
		}
		for _, v := range live {
			if _, ok := providerAttributesOf(v.Attributes); ok {
				add(v.Version)
			}
		}
	}
	var failure error
	for _, m := range remotes {
		c := newCaptured()
		err := f.mirrorIndex(ctx, m.rq, c)
		switch {
		case err == nil:
			var d mirrorIndexJSON
			if json.Unmarshal(c.body, &d) != nil {
				failure = unreadableList(nil)
				continue
			}
			for v := range d.Versions {
				add(v)
			}
		case ctx.Err() != nil:
			return err
		case errs.IsMemberMiss(err):
		case errs.IsMemberFailure(err):
			if failure == nil {
				failure = err
			}
		default:
			return err
		}
	}
	if len(list) == 0 {
		if failure != nil {
			return failure
		}
		return plan.Unknown(errs.NotFoundBecause("no member of this repository has a version of " + mp.Display()))
	}
	slices.SortFunc(list, func(a, b string) int { return version.Compare(b, a) })
	body, err := renderMirrorIndex(list)
	if err != nil {
		return err
	}
	if failure != nil {
		w.Header().Set("Cache-Status", "quader; detail=partial")
	}
	return writeDocument(rq, w, http.StatusOK, body)
}

// virtualMirrorVersion is <version>.json on a virtual repository: the first member that holds the version answers, a bound local member
// from its rows, a remote member by its own handler; the zips' URLs name the virtual repository's addresses with the grant of the
// request's token.
func (f Format) virtualMirrorVersion(ctx context.Context, rq *formats.Request, w http.ResponseWriter, mp MirrorProvider, ver string) error {
	locals, remotes, plan, err := mirrorMembers(ctx, rq, mp)
	if err != nil {
		return err
	}
	if win, a, err := localWinner(ctx, locals, mp.Provider.Package(), ver); err != nil || win != nil {
		if err != nil {
			return err
		}
		rq.Host.Resolver().Resolved(rq, formats.ResolvedLocal)
		return writeMirrorVersion(rq, w, mp, ver, localMirrorPlatforms(a))
	}
	var answer *captured
	res, err := walkMembers(ctx, rq, remotes, func(m vmember) error {
		c := newCaptured()
		if err := f.mirrorVersion(ctx, m.rq, c); err != nil {
			return err
		}
		answer = c
		return nil
	})
	if err != nil {
		return err
	}
	if res.served == nil {
		return res.unserved(plan, errs.NotFoundBecause("no member of this repository has the version "+ver+" of "+mp.Display()))
	}
	var d mirrorVersionJSON
	if err := json.Unmarshal(answer.body, &d); err != nil {
		return errs.E(errs.Internal, errs.CodeInternal, "terraform: a member's version document does not decode", errs.WithCause(err))
	}
	for k, arch := range d.Archives {
		file := arch.URL
		if i := strings.IndexByte(file, '?'); i >= 0 {
			file = file[:i]
		}
		file, _ = url.PathUnescape(file[strings.LastIndexByte(file, '/')+1:])
		if arch.URL, err = relativeGrantURL(rq, mp, ver, file); err != nil {
			return err
		}
		d.Archives[k] = arch
	}
	body, err := marshalProviderDoc(d)
	if err != nil {
		return err
	}
	return writeDocument(rq, w, http.StatusOK, body)
}

// localMirrorPlatforms are the platforms of a local provider version as the mirror's version document names them: the zip, its SHA-256
// and its h1: hash.
func localMirrorPlatforms(a providerAttributes) []mirrorPlatform {
	out := make([]mirrorPlatform, 0, len(a.Platforms))
	for _, p := range a.Platforms {
		sum, _ := hex.DecodeString(p.SHA256)
		out = append(out, mirrorPlatform{OS: p.OS, Arch: p.Arch, File: p.File, SHA256: sum, H1: p.H1})
	}
	return sortedMirrorPlatforms(out)
}

// writeMirrorVersion answers a version document with the zips' URLs relative to it.
func writeMirrorVersion(rq *formats.Request, w http.ResponseWriter, mp MirrorProvider, ver string, platforms []mirrorPlatform) error {
	urls := map[string]string{}
	for _, p := range platforms {
		u, err := relativeGrantURL(rq, mp, ver, p.File)
		if err != nil {
			return err
		}
		urls[p.File] = u
	}
	body, err := renderMirrorVersion(platforms, func(file string) string { return urls[file] })
	if err != nil {
		return err
	}
	return writeDocument(rq, w, http.StatusOK, body)
}

// virtualMirrorArchive serves a zip on a virtual repository from the member that holds the version: a bound local member's stored zip,
// or the first remote member of the host that has it.
func (f Format) virtualMirrorArchive(ctx context.Context, rq *formats.Request, w http.ResponseWriter, mp MirrorProvider, ver, file string) error {
	locals, err := boundLocals(ctx, rq, mp)
	if err != nil {
		return err
	}
	if win, _, err := localWinner(ctx, locals, mp.Provider.Package(), ver); err != nil || win != nil {
		if err != nil {
			return err
		}
		rq.Host.Resolver().Resolved(rq, formats.ResolvedLocal)
		mrq := *win.rq
		mrq.Params = formats.Params{paramNamespace: mp.Namespace, paramType: mp.Type, paramVersion: ver, paramFile: file}
		return f.serveProviderFile(ctx, &mrq, w)
	}
	// The remote members' zips go through the engine's tiers, by the path a remote stores the zip at: a member whose upstream is
	// another host has no such path (upstreamURL), so the zip comes from a member of the provider's host. A HEAD is a probe of the
	// virtual repository, which the core resolves to the member that serves it (R-REPO-065).
	path := MirrorFilePath(mp.Package(), ver, file)
	if err := rq.Host.Resolver().Artifact(ctx, rq, formats.Path{Path: path}, f.Classify(formats.Path{Path: path}), w); err != nil {
		return err
	}
	if rq.Method == http.MethodHead {
		rq.Host.Remote().Probed(ctx, rq, formats.Probe{Name: mp.Package(), Version: ver, Files: []formats.Path{{Path: path}}})
	}
	return nil
}
