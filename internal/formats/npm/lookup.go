package npm

import (
	"cmp"
	"context"
	"encoding/base64"
	"encoding/hex"
	"slices"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/npm/name"
	"github.com/guided-traffic/quader/internal/formats/npm/rows"
	"github.com/guided-traffic/quader/internal/formats/searchguard"
	"github.com/guided-traffic/quader/internal/qname"
)

// The build tool's lookup of one version (R-NPM-039, Q-NPM-104), a management operation the API hands to the format. It answers from
// what the repositories store and never asks an upstream: a local repository's version, a version a remote cached, and through a virtual
// repository the member that tier resolution would serve the version's tarball from among those that store it (R-REPO-019 step 6, the
// per-version source rule of R-NPM-030), decided for the caller as the tarball's download is.

// Lookup is the answer of [LookupVersion]: the repository that stores the version and what it stores.
type Lookup struct {
	// Repo is the repository the version is read from: the addressed one, or the winning member of a virtual repository.
	Repo qname.Repo
	// Name is the package's name as the format writes it.
	Name string
	// Integrity is the SHA-512 of the tarball as npm writes it (`sha512-<base64>`), Shasum its SHA-1 and SHA256 its SHA-256, both
	// lower-case hexadecimal.
	Integrity, Shasum, SHA256 string
	// Size is the tarball's length in bytes.
	Size int64
	// PublishedAt is the time the version was published (for a cached version the upstream's); PublishedBy the name its manifest's
	// _npmUser carries, "" for none and for a local version whose publisher the caller is not told.
	PublishedAt time.Time
	PublishedBy string
}

// lookupMember is one repository the lookup may answer from, in resolution order.
type lookupMember struct {
	ref formats.RepoRef
	// delivers is a remote's delivery rules (R-NPM-049); nil when it delivers everything.
	delivers tagView
}

// LookupVersion answers the lookup of version of the package pkg in the request's repository. The route's read of the repository ran;
// the caller's read of each member, the endpoint's exposure, a remote's delivery rules, the repository's patterns and, on a repository
// addressed directly, what keeps the name away from it are decided here. A version none of them lets the caller read is the same 404
// as one that does not exist (R-AUTHZ-016).
func LookupVersion(ctx context.Context, rq *formats.Request, pkg, version string) (Lookup, error) {
	n, err := name.Parse(pkg)
	if err != nil {
		return Lookup{}, noStoredVersion(pkg, version)
	}
	st, err := storeOf(rq.Host.FormatData(ID))
	if err != nil {
		return Lookup{}, err
	}
	if v := viewOf(rq); v != nil && (!v.Package(n.String()) || !v.Version(n.String(), version)) {
		return Lookup{}, noStoredVersion(n.String(), version)
	}
	members, plan, err := lookupMembers(ctx, rq, n, version)
	if err != nil {
		return Lookup{}, err
	}
	kept, err := readableMembers(ctx, rq, members, n.String(), version)
	if err != nil || len(kept) == 0 {
		return Lookup{}, cmp.Or(err, plan.Unknown(noStoredVersion(n.String(), version)))
	}
	ids := make([]int64, len(kept))
	for i, m := range kept {
		ids[i] = m.ref.ID
	}
	stored, err := st.StoredVersions(ctx, ids, n.String(), version)
	if err != nil {
		return Lookup{}, err
	}
	for _, m := range kept {
		for _, s := range stored {
			if s.RepoID == m.ref.ID {
				if m.ref.Class == formats.Local && !rq.Uploaders {
					s.PublishedBy = "" // an account of the installation, told to some callers only (Q-NPM-1830)
				}
				return lookupOf(m.ref.Name, n, s), nil
			}
		}
	}
	return Lookup{}, plan.Unknown(noStoredVersion(n.String(), version))
}

// lookupMembers returns the repositories the lookup may answer from, in resolution order: the addressed repository, or the members of
// the virtual repository's plan for the version's tarball (its patterns, claims and pin rules, the members the caller may read), local
// members before remote ones and each tier in member order, as the tarball's walk tries them (R-REPO-019 step 6).
func lookupMembers(ctx context.Context, rq *formats.Request, n name.Name, version string) ([]lookupMember, *formats.VirtualPlan, error) {
	if rq.Repo.Class != formats.Virtual {
		if !rq.Repo.Admits(n.String(), false) { // npm's patterns match names (R-REPO-005)
			return nil, nil, nil
		}
		away, err := searchguard.KeepsPackage(ctx, rq, rq.RepoRef(), n.String())
		if err != nil || away {
			return nil, nil, err
		}
		return []lookupMember{{ref: rq.RepoRef(), delivers: rulesViewOf(rq)}}, nil, nil
	}
	p := formats.Path{Path: TarballPath(n, version)}
	plan, err := rq.Host.Resolver().Plan(ctx, rq, p, (&Format{}).Classify(p))
	if err != nil || !plan.Admitted {
		return nil, plan, err
	}
	planned := slices.Clone(plan.Members)
	slices.SortStableFunc(planned, func(a, b formats.PlannedMember) int {
		return cmp.Or(cmp.Compare(a.Tier, b.Tier), cmp.Compare(a.Position, b.Position))
	})
	out := make([]lookupMember, 0, len(planned))
	for _, pm := range planned {
		m := lookupMember{ref: pm.Member}
		if mr := memberWithRules(rq, pm.Member); mr != nil {
			m.delivers = setView{mr.Set}
		}
		out = append(out, m)
	}
	return out, plan, nil
}

// readableMembers keeps the members whose copy of the version the caller may read: the read scope of the request (the caller's read of
// the package and the version in that member, R-AUTHZ-005) and the member's delivery rules.
func readableMembers(ctx context.Context, rq *formats.Request, members []lookupMember, pkg, version string) ([]lookupMember, error) {
	if len(members) == 0 {
		return nil, nil
	}
	keys := make([]qname.Repo, len(members))
	for i, m := range members {
		keys[i] = m.ref.Name
	}
	scope, err := rq.Host.Resolver().ReadScope(ctx, rq, keys)
	if err != nil {
		return nil, err
	}
	kept := members[:0:0]
	for _, m := range members {
		switch scope.Shape(m.ref.Name) {
		case formats.ReadNone:
			continue
		case formats.ReadRows:
			if !scope.MayRead(m.ref.Name, pkg, version) {
				continue
			}
		}
		if m.delivers != nil && (!m.delivers.Package(pkg) || !m.delivers.Version(pkg, version)) {
			continue
		}
		kept = append(kept, m)
	}
	return kept, nil
}

// lookupOf renders a stored version as the lookup answers it.
func lookupOf(repo qname.Repo, n name.Name, s rows.StoredVersion) Lookup {
	return Lookup{
		Repo:        repo,
		Name:        n.String(),
		Integrity:   "sha512-" + base64.StdEncoding.EncodeToString(s.SHA512),
		Shasum:      hex.EncodeToString(s.SHA1),
		SHA256:      hex.EncodeToString(s.SHA256),
		Size:        s.Size,
		PublishedAt: s.PublishedAt.UTC(),
		PublishedBy: s.PublishedBy,
	}
}

// noStoredVersion is the 404 of a lookup: the same for a version that does not exist, one the repository has not stored (a remote that
// has not cached it) and one the caller may not read.
func noStoredVersion(pkg, version string) error {
	return errs.E(errs.NotFound, errs.CodeNotFound, "The repository stores no version "+version+" of "+pkg+" that you may read.")
}
