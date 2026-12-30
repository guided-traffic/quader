package rpm

import (
	"context"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
)

// The virtual class (R-RPM-019 to R-RPM-022): a virtual repository serves its local members' roots and the roots its rpm.paths lists
// of its remote members, each merged by the job rpm-index into one root of its own, signed with its own key and stored as generated
// items (formatdata/rpm virtual_build.go). A client reads those items on the routes of the local class after the gate of
// handlers_virtual.go, downloads each package from the member whose entry it read by the path <root>/members/<member tag>/<href>, and
// any other file from the first member that has it. An upload goes to the deploy target: the write routes serve the class local, so
// the dispatcher sends it there (R-REPO-021, R-RPM-022).
func init() { registerClass(formats.Virtual, func(f *Format) { f.virtual = virtualAdapter{f: f} }) }

// virtualAdapter is the part of virtual resolution the format contributes: the first member that has a file answers it (any other path
// and an attached document, R-RPM-014). A virtual repository's metadata are the job's stored items, so no request merges documents.
type virtualAdapter struct{ f *Format }

var _ formats.VirtualAdapter = virtualAdapter{}

func (virtualAdapter) Strategy(formats.Path) formats.Strategy { return formats.FirstMatch }

// Merge is never asked: every path a request resolves through the members is FirstMatch.
func (virtualAdapter) Merge(context.Context, *formats.Request, formats.Path, []formats.MemberDocument) (formats.MergeResult, error) {
	return formats.MergeResult{}, errs.E(errs.Internal, errs.CodeInternal, "An RPM repository merges no document per request.")
}

// LocalDocument reads a local member's attached document of a root (R-RPM-011); a local member holds no other file a virtual repository
// passes on.
func (a virtualAdapter) LocalDocument(ctx context.Context, rq *formats.Request, member formats.RepoRef, p formats.Path, _ string) ([]byte, formats.RevSeq, bool, error) {
	root, name, ok := documentOf(p.Path)
	if !ok {
		return nil, 0, false, nil
	}
	st, err := hostPort(rq.Host)
	if err != nil {
		return nil, 0, false, err
	}
	d, found, err := st.Document(ctx, member.ID, root, name)
	if err != nil || !found {
		return nil, 0, false, err
	}
	return d.Body, formats.RevSeq(d.UploadedAt.UnixMicro()), true, nil
}

// ArtifactPrefix is empty: a package's files are not below one prefix per package.
func (virtualAdapter) ArtifactPrefix(string) string { return "" }
