package v1

import (
	"context"

	"github.com/guided-traffic/quader/internal/api/edge"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/items"
)

// Who is told an address of a remote's upstream (remote-curation.md Q-CUR-325, Q-CUR-344): the one rule of the failures of downloads
// (failureReader), of a file's description and of the origin of its signatures.

// readsAddresses reports whether the caller reads the addresses of the project's remotes without managing one: it reads their
// configuration (repositories:read-config or the Owner of the project, the full document of R-REPO-010). A decision that fails withholds
// them.
func (s *Server) readsAddresses(ctx context.Context, project string) bool {
	cfg, err := s.readsConfig(ctx, project)
	return err == nil && cfg
}

// manages reports whether the caller holds manage at the coordinate, a repository or a package or a path of it, whatever action at
// names. It is a question that chooses between two answers of a read, as [edge.Access.Holds] is for a capability: it records no
// authz.denied and counts no decision (R-AUTHZ-029). An operation that needs manage decides it (downloadManager). False where the
// question fails, as for a caller without a credential, and without a decision point.
func manages(ctx context.Context, acc *edge.Access, at authz.CheckItem) bool {
	if acc == nil || acc.Know(ctx, at.Repository) != nil {
		return false
	}
	at.Action = authz.Manage
	ok, err := acc.Check([]authz.CheckItem{at})
	return err == nil && len(ok) == 1 && ok[0]
}

// tellsUpstreamAddress reports whether the caller is told the address the item was fetched from. It is decided on the repository the
// item lies in, the member behind a virtual one: a manager of it and a reader of its configuration are told every address, any other
// reader only that of a remote whose upstream is a preset of its format, which the preset's name tells already. The remote's upstream
// decides and not the host of the address: a private path of ghcr.io or gitlab.com is no public registry. False for an item without an
// address, before anything is looked up, and wherever a lookup fails. Everything it asks is a question: an address withheld is no refusal
// in the audit log.
func (s *Server) tellsUpstreamAddress(ctx context.Context, it items.Item) bool {
	if it.UpstreamURL == "" {
		return false
	}
	if actx, acc, err := requestHolder(ctx, s.o.Repositories.Authz); err == nil && manages(actx, acc, authz.CheckItem{Repository: it.Repository}) {
		return true
	}
	if s.readsAddresses(ctx, it.Repository.Project) {
		return true
	}
	if s.o.Repositories.Reader == nil {
		return false
	}
	repo, err := s.o.Repositories.Reader.ByName(ctx, it.Repository)
	if err != nil {
		return false
	}
	remote, ok := repo.Remote()
	return ok && presetName(repo.Format, remote.URL) != ""
}

// audienceOf is what the caller is told of a stored item beyond the file: the address it was fetched from, and who uploaded it. An
// endpoint with exposure rules tells nobody the address, as it tells no cache state (R-EP-018, Q-EP-60): it names the upstream.
func (s *Server) audienceOf(ctx context.Context, it items.Item) edge.ItemAudience {
	return edge.ItemAudience{Address: !SubjectFrom(ctx).ExposureRules && s.tellsUpstreamAddress(ctx, it), Names: internalCaller(ctx)}
}

// describeItem is the description of a stored item for the caller (storage.md R-STOR-016).
func (s *Server) describeItem(ctx context.Context, it items.Item, l edge.Links) edge.ItemView {
	return edge.DescribeItem(it, l, s.o.ContentTypes, s.audienceOf(ctx, it))
}
