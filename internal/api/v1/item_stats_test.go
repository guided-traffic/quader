package v1

import (
	"context"
	"testing"

	"github.com/guided-traffic/quader/internal/api/edge"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/qname"
)

// fileRights answers the two questions of the statistics: the capabilities the caller holds and the one file it manages. A decision that
// would be audited (DecideOn, RequireOn) is not implemented and ends the test.
type fileRights struct {
	authz.Decider
	holds   authz.Capability
	manages string // "<project>/<repository> <path>"
}

func (fileRights) Begin(context.Context, authz.Subject, ...qname.Repo) (*authz.Index, error) {
	return nil, nil
}

func (fileRights) Know(_ context.Context, idx *authz.Index, _ authz.Subject, _ qname.Repo) (*authz.Index, error) {
	return idx, nil
}

func (d fileRights) HoldsOn(_ *authz.Index, _ authz.Subject, permission string) bool {
	return d.holds != "" && permission == string(d.holds)
}

func (d fileRights) CheckOn(_ *authz.Index, sub authz.Subject, in []authz.CheckItem) ([]bool, error) {
	if sub.Anonymous {
		return nil, authz.Unauthenticated()
	}
	out := make([]bool, len(in))
	for i, it := range in {
		out[i] = it.Action == authz.Manage && it.Repository.String()+" "+it.Path == d.manages
	}
	return out, nil
}

// TestR_STOR_015_TheLastDownloaderIsToldToWhoManagesTheFile: the name of who downloaded a file last goes to a holder of manage on the
// file, asked where the file lies (the member behind a virtual repository), and of identities:read; not to a plain reader, not to who
// manages another repository or another file, not to a caller without a credential. No answer writes a refusal. Unit, microseconds, no data.
func TestR_STOR_015_TheLastDownloaderIsToldToWhoManagesTheFile(t *testing.T) {
	file := items.Item{Repository: qname.Repo{Project: "web", Key: "assets"}, Path: "a/logo.svg", Kind: items.KindFile}
	for _, c := range []struct {
		name string
		sub  authz.Subject
		d    fileRights
		want bool
	}{
		{"a manager of the file", authz.Subject{}, fileRights{manages: "web/assets a/logo.svg"}, true},
		{"a holder of identities:read", authz.Subject{}, fileRights{holds: authz.IdentitiesRead}, true},
		{"a plain reader", authz.Subject{}, fileRights{}, false},
		{"a holder of another capability", authz.Subject{}, fileRights{holds: "policies:read"}, false},
		{"a manager of the virtual repository in front", authz.Subject{}, fileRights{manages: "web/all a/logo.svg"}, false},
		{"a manager of another file", authz.Subject{}, fileRights{manages: "web/assets b/logo.svg"}, false},
		{"a caller without a credential", authz.Subject{Anonymous: true}, fileRights{manages: "web/assets a/logo.svg"}, false},
	} {
		t.Run("R-STOR-015 "+c.name, func(t *testing.T) {
			acc, err := edge.Begin(context.Background(), c.d, c.sub)
			if err != nil {
				t.Fatal(err)
			}
			if got := New(Options{}).tellsDownloader(context.Background(), acc, file); got != c.want {
				t.Errorf("told = %v, want %v", got, c.want)
			}
		})
	}
}
