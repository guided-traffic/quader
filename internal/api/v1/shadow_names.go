package v1

import (
	"context"

	"github.com/guided-traffic/quader/internal/api/edge"
	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/ci/claims"
	httpcaller "github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// shadowNames decides which packages the refusal of a change that shadows names to the caller of a request (repository.Caller.Told,
// R-REPO-048, Q-REPO-15350). It asks the decision point questions alone, on the index the request holds: nothing is audited, counted or
// read from the database. What records a refusal is refused. One request asks it at a time.
type shadowNames struct {
	// acc is nil where the request has no holder: nothing is told.
	acc *edge.Access
	// prov is what a provisioning choice of a CI token administers, nil for every other caller.
	prov *claims.Provisioning
	// administers holds the answer for each project asked about.
	administers map[string]bool
}

// shadowNames is the decision for the caller of the request in ctx. A holder that cannot be had withholds every name.
func (s *Server) shadowNames(ctx context.Context) *shadowNames {
	n := &shadowNames{administers: map[string]bool{}}
	if _, acc, err := requestHolder(ctx, s.o.Repositories.Authz); err == nil {
		n.acc = acc
	}
	if prov, ok := provisioningOf(httpcaller.PrincipalFrom(ctx)); ok {
		n.prov = &prov
	}
	return n
}

// told implements repository.Caller.Told: who administers the local repository is told every name it holds, everybody else the packages
// they read there.
func (n *shadowNames) told(ctx context.Context, local qname.Repo, name string) bool {
	if n.acc == nil {
		return false
	}
	all, asked := n.administers[local.Project]
	if !asked {
		all = n.administersProject(local.Project)
		n.administers[local.Project] = all
	}
	read := versionRead(local, name, "")
	read.Class = repository.Local
	return all || n.acc.MayRead(ctx, read)
}

// administersProject reports whether the caller administers the repositories of the project: its Owner, or a holder of
// repositories:write-config, which a provisioning choice narrowed to projects holds in those alone (Q-AUTHZ-445).
func (n *shadowNames) administersProject(project string) bool {
	if n.acc.Owns(project) {
		return true
	}
	return n.acc.Holds(capabilityWriteConfig) && (n.prov == nil || n.prov.Covers(project))
}

// learn implements repository.Caller.Learn: the request's index is brought up to the repositories. One that fails stays unknown to it,
// and its names withheld.
func (n *shadowNames) learn(ctx context.Context, locals []qname.Repo) {
	if n.acc == nil {
		return
	}
	for _, local := range locals {
		_ = n.acc.Know(ctx, local) //nolint:errcheck // the names of a repository the index does not learn are withheld
	}
}

// refused implements repository.Caller.Refused (recordRefused).
func (n *shadowNames) refused(ctx context.Context, change audit.RefusedChange) {
	if n.acc != nil {
		n.acc.RecordRefused(ctx, change)
	}
}
