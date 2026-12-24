package generic

import (
	"cmp"
	"context"
	"net/http"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/sidecar"
)

// The virtual class (R-GENERIC-010, R-GENERIC-027 to R-GENERIC-030). A generic virtual repository takes local and remote members of
// every format (repositories-and-proxy.md Q-REPO-543) and serves a file as the first hit of R-REPO-019's artifact tiers, each member
// decided by its own format: the platform's resolver walks them (formathost's tiers), and a remote member whose format's protocol is
// /files/ is filled by that format's own route, so a generic remote member's names and probes are its own (Q-GENERIC-46). Nothing is
// merged and nothing is rewritten.
//
//	file          local members ─▶ the remote members' stored files ─▶ the upstreams of the generic remote members the caller may fill
//	<file>.sha256 the member that serves <file> answers it (stored first, then the upstreams), never the first member with that name
//
// A folder, a write and the item information are the files service's (R-GENERIC-028, R-GENERIC-029, storage.md R-STOR-016).

// Virtual returns the format's virtual adapter.
func (Format) Virtual() formats.VirtualAdapter { return virtualAdapter{} }

// virtualAdapter declares that nothing is merged: every path is a file one member serves (Q-GENERIC-33).
type virtualAdapter struct{}

var _ formats.VirtualAdapter = virtualAdapter{}

// Strategy: every path is a file, which one member serves.
func (virtualAdapter) Strategy(formats.Path) formats.Strategy { return formats.FirstMatch }

// Merge is never asked: no path is merged (Strategy), and the handler never asks Resolver.Metadata.
func (virtualAdapter) Merge(context.Context, *formats.Request, formats.Path, []formats.MemberDocument) (formats.MergeResult, error) {
	return formats.MergeResult{}, errNoMerge()
}

// LocalDocument is never asked: the format has no documents.
func (virtualAdapter) LocalDocument(context.Context, *formats.Request, formats.RepoRef, formats.Path, string) ([]byte, formats.RevSeq, bool, error) {
	return nil, 0, false, errNoMerge()
}

// ArtifactPrefix: no merge lists the versions a member has cached.
func (virtualAdapter) ArtifactPrefix(string) string { return "" }

func errNoMerge() error {
	return errs.E(errs.Internal, errs.CodeInternal, "The generic format merges no document of its members.")
}

// resolvedFromHeader names the member that answered (R-REPO-019); it is never sent on an endpoint with exposure rules (R-EP-018).
const resolvedFromHeader = "Quader-Resolved-From"

// serveVirtual serves a file of a virtual repository: the resolver's artifact tiers, or a checksum file beside a file from the member
// that serves the file (virtualChecksum). A HEAD that a generic remote member answers from its upstream is that member's probe, made by
// its route (R-GENERIC-023); a stored file starts no download, so the virtual repository reports no probe of its own.
func serveVirtual(ctx context.Context, rq *formats.Request, w http.ResponseWriter, p string) error {
	if file, alg, ok := sidecar.Split(p); ok {
		return virtualChecksum(ctx, rq, w, p, file, alg)
	}
	fp := formats.Path{Path: p}
	return rq.Host.Resolver().Artifact(ctx, rq, fp, Format{}.Classify(fp), w)
}

// vmember is a member of a plan with the request made for it.
type vmember struct {
	pm formats.PlannedMember
	rq *formats.Request
}

// generic reports whether the member is a generic repository: its checksum files are its route's (R-GENERIC-025).
func (m vmember) generic() bool { return m.rq.Repo.Format == string(ID) }

// planned plans the read of a file through the virtual repository: the members that take part, each decided by its own format, the
// local ones and the remote ones each in member order (R-REPO-019 steps 1 to 5).
func planned(ctx context.Context, rq *formats.Request, file string) (locals, remotes []vmember, plan *formats.VirtualPlan, err error) {
	fp := formats.Path{Path: file}
	if plan, err = rq.Host.Resolver().Plan(ctx, rq, fp, Format{}.Classify(fp)); err != nil || !plan.Admitted {
		return nil, nil, plan, err
	}
	all := rq.Repo.Members()
	for _, pm := range plan.Members {
		for i := range all {
			if all[i].Name != pm.Member.Name {
				continue
			}
			mrq, err := rq.Member(&all[i])
			if err != nil {
				return nil, nil, nil, err
			}
			if pm.Tier == formats.TierLocal {
				locals = append(locals, vmember{pm, mrq})
			} else {
				remotes = append(remotes, vmember{pm, mrq})
			}
			break
		}
	}
	return locals, remotes, plan, nil
}

// virtualChecksum answers <file>.sha256 (.sha512, .sha1, .md5) through a virtual repository (R-GENERIC-030, Q-GENERIC-32): the member
// that serves <file> answers it. A member that stores <file> is found by the stored tiers, local members first; a generic remote member
// answers as R-GENERIC-025 says, any other member as storage.md R-STOR-010 says for a stored file (an item at the checksum file's own
// path, else the file's digest). Where no member stores <file>, the generic remote members the caller may fill are asked in member order
// as R-GENERIC-025 says, without fetching <file> to learn which of them would serve it (Q-GENERIC-47). A checksum file whose file no
// member serves answers 404.
func virtualChecksum(ctx context.Context, rq *formats.Request, w http.ResponseWriter, p, file string, alg sidecar.Algorithm) error {
	if err := authorizeRead(ctx, rq, file); err != nil {
		return err
	}
	locals, remotes, plan, err := planned(ctx, rq, file)
	if err != nil {
		return err
	}
	m, it, found, err := storedBy(ctx, append(locals, remotes...), file)
	switch {
	case err != nil:
		return err
	case found && m.pm.Tier != formats.TierLocal && m.generic():
		return answered(rq, m, w, func(w http.ResponseWriter) error { return checksumFile(ctx, m.rq, w, p, file, alg) })
	case found:
		return answered(rq, m, w, func(w http.ResponseWriter) error { return storedChecksum(ctx, m, w, p, alg, it) })
	}
	var failure error
	for _, m := range remotes {
		if !m.pm.MayFill || !m.generic() {
			continue
		}
		rw := &resolvedWriter{ResponseWriter: w, from: from(rq, m)}
		err := checksumFile(ctx, m.rq, rw, p, file, alg)
		switch {
		case err == nil:
			return nil
		case rw.wrote || ctx.Err() != nil:
			return err
		case errs.IsMemberMiss(err):
		case errs.IsMemberFailure(err):
			failure = cmp.Or(failure, err)
		default:
			return err
		}
	}
	if failure != nil {
		return failure
	}
	return plan.Unknown(notFound())
}

// storedBy is the first member in the order given (the local members, then the remote ones) that stores the file and whose format serves
// it, with the stored item; a remote member's file whose object is lost is passed over, as the resolver's walk passes it.
func storedBy(ctx context.Context, members []vmember, file string) (vmember, formats.Item, bool, error) {
	fp := formats.Path{Path: file}
	for _, m := range members {
		var (
			it  formats.Item
			ok  bool
			err error
		)
		if m.pm.Tier == formats.TierLocal {
			it, ok, err = m.rq.Host.Items().Stat(ctx, m.pm.Member, fp)
		} else if it, ok, err = m.rq.Host.Remote().Cached(ctx, m.rq, fp); lost(err) {
			continue
		}
		if err != nil {
			return vmember{}, formats.Item{}, false, err
		}
		if !ok || it.Folder {
			continue
		}
		if ok, err = servable(ctx, m, it); err != nil || ok {
			return m, it, ok, err
		}
	}
	return vmember{}, formats.Item{}, false, nil
}

// servable asks the member's format whether it serves its stored item, as the resolver's tiers ask it: a refusal that is a missing
// resource (a withheld or tombstoned version) is a miss of the member (R-GENERIC-027), any other ends the answer. A file a remote
// member's delivery rules refuse is a miss as well, so that its digest is not told (Q-CUR-440). A member of a format the replica does
// not know serves nothing.
func servable(ctx context.Context, m vmember, it formats.Item) (bool, error) {
	f, ok := formats.Lookup(m.rq.Repo.Format)
	if !ok {
		return false, nil
	}
	if undelivered(m.rq, f, it) {
		return false, nil
	}
	err := f.ServeCheck(ctx, m.rq.Host, it.Ref.Repo, it.Ref, formats.ServeStored)
	if errs.KindOf(err) == errs.NotFound {
		return false, nil
	}
	return err == nil, err
}

// storedChecksum answers the checksum file of a member's stored file as storage.md R-STOR-010 does: an item stored at the checksum file's
// own path is served as itself, else the stored file's digest.
func storedChecksum(ctx context.Context, m vmember, w http.ResponseWriter, p string, alg sidecar.Algorithm, file formats.Item) error {
	var (
		own formats.Item
		ok  bool
		err error
	)
	if m.pm.Tier == formats.TierLocal {
		own, ok, err = m.rq.Host.Items().Stat(ctx, m.pm.Member, formats.Path{Path: p})
	} else {
		own, ok, err = m.rq.Host.Remote().Cached(ctx, m.rq, formats.Path{Path: p})
	}
	if err != nil && !lost(err) {
		return err
	}
	if err == nil && ok && !own.Folder {
		return m.rq.Host.Items().Serve(ctx, m.rq, w, own, formats.ServeStored)
	}
	writeDigest(m.rq, w, alg, file.Digests)
	return nil
}

// answered runs a member's answer with Quader-Resolved-From naming the member.
func answered(rq *formats.Request, m vmember, w http.ResponseWriter, run func(http.ResponseWriter) error) error {
	return run(&resolvedWriter{ResponseWriter: w, from: from(rq, m)})
}

// from is the member as Quader-Resolved-From names it, "" on an endpoint with exposure rules (R-EP-018).
func from(rq *formats.Request, m vmember) string {
	if rq.Endpoint.Rules {
		return ""
	}
	if member := m.rq.Repo.Name; member.Project != rq.Repo.Name.Project {
		return member.String() // a member of the project upstream: upstream/<key>, as the platform's tiers name it
	}
	return m.rq.Repo.Name.Key
}

// notFound is the 404 of a checksum file whose file no member serves: the one answer of a missing or hidden resource (R-AUTHZ-016),
// the cause in the log.
func notFound() error {
	return errs.NotFoundBecause("no member of the virtual repository serves the file the checksum is of", errs.WithAbsent())
}

// resolvedWriter puts Quader-Resolved-From on the answer of the member that serves it when its status line goes out, so a member that
// answers with an error leaves no header behind; wrote says the answer has started.
type resolvedWriter struct {
	http.ResponseWriter
	from  string
	wrote bool
}

func (w *resolvedWriter) start() {
	if w.wrote {
		return
	}
	w.wrote = true
	if w.from != "" {
		w.Header().Set(resolvedFromHeader, w.from)
	}
}

func (w *resolvedWriter) WriteHeader(code int) {
	w.start()
	w.ResponseWriter.WriteHeader(code)
}

func (w *resolvedWriter) Write(b []byte) (int, error) {
	w.start()
	return w.ResponseWriter.Write(b)
}

func (w *resolvedWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }
