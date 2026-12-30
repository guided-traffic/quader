package generic

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/qname"
	rc "github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
	"github.com/guided-traffic/quader/internal/repository"
)

// blocksV1 are the delivery rules of a remote that refuses the file v1/x and delivers its checksum file's path, so that the digest alone
// is in question.
var blocksV1 = formattest.DeliveryRules{Mode: rc.AllExceptBlocked, Rules: []rules.Rule{{Kind: rc.KindSection, Pattern: "v1/x", Effect: rc.Block}}}

// The members of a virtual repository are decided by their registered format (servable).
func init() { formats.Register(Format{}) }

// memberCaches is a fake engine whose caches are per member, by the member's key and the path: the bytes stored there.
type memberCaches struct {
	*formattest.MemRemote
	stored map[string]map[string]string
}

func (m *memberCaches) Cached(_ context.Context, rq *formats.Request, p formats.Path) (formats.Item, bool, error) {
	body, ok := m.stored[rq.Repo.Name.Key][p.Path]
	if !ok {
		return formats.Item{}, false, nil
	}
	sum := sha256.Sum256([]byte(body))
	return formats.Item{Ref: formats.ItemRef{Repo: rq.RepoRef(), Path: p.Path}, Size: int64(len(body)), Digests: formats.Digests{SHA256: sum[:]}}, true, nil
}

// remotesPlan is the plan of a virtual repository of remote members in order, none of which the caller may fill.
type remotesPlan struct {
	formattest.Resolver
	members []formats.RepoRef
}

func (r remotesPlan) Plan(context.Context, *formats.Request, formats.Path, formats.PathInfo) (*formats.VirtualPlan, error) {
	p := &formats.VirtualPlan{Admitted: true}
	for i, m := range r.members {
		p.Members = append(p.Members, formats.PlannedMember{Member: m, Tier: formats.TierRemote, Position: i})
	}
	return p, nil
}

// TestR_GENERIC_025_NoDigestOfAFileTheRulesRefuse: the checksum file of a stored file that the remote's delivery rules refuse, and that
// the upstream has no checksum file of, is the 404 of a file that is not stored; a delivered file's is Quader's digest. Unit, the kit's
// in-memory host, bytes of a dozen.
func TestR_GENERIC_025_NoDigestOfAFileTheRulesRefuse(t *testing.T) {
	for path, want := range map[string]int{"v1/x.sha256": http.StatusNotFound, "v2/x.sha256": http.StatusOK} {
		up := &memberCaches{MemRemote: &formattest.MemRemote{}, stored: map[string]map[string]string{"main": {"v1/x": "one", "v2/x": "two"}}}
		h := formattest.NewHost(Format{}, formattest.HostOptions{Class: formats.Remote, RemoteURL: releases, Remote: up, Delivery: &blocksV1})
		resp, err := h.Serve(context.Background(), http.MethodGet, path, nil, false)
		if err != nil || resp.Code != want {
			t.Errorf("GET %s = %d %s (%v), want %d", path, resp.Code, resp.Body.String(), err, want)
		}
	}
}

// TestR_GENERIC_025_TheChecksumFileOfTheLongestNameIsQuaders: a checksum file whose own name is too long to be stored is not asked of the
// upstream; Quader's digest of the stored file answers it, and 404 where the file is not stored (Q-GENERIC-21220). Unit, the kit's in-memory
// host, bytes of a dozen.
func TestR_GENERIC_025_TheChecksumFileOfTheLongestNameIsQuaders(t *testing.T) {
	name := strings.Repeat("x", repository.MaxSegmentBytes)
	sum := sha256.Sum256([]byte("one"))
	for stored, want := range map[string]int{name: http.StatusOK, "other": http.StatusNotFound} {
		up := &memberCaches{
			MemRemote: &formattest.MemRemote{Artifacts: map[string][]byte{name + ".sha256": []byte("the publisher's")}},
			stored:    map[string]map[string]string{"main": {stored: "one"}},
		}
		h := formattest.NewHost(Format{}, formattest.HostOptions{Class: formats.Remote, RemoteURL: releases, Remote: up})
		resp, err := h.Serve(context.Background(), http.MethodGet, name+".sha256", nil, false)
		if err != nil {
			t.Fatal(err)
		}
		if resp.Code != want || want == http.StatusOK && !strings.HasPrefix(resp.Body.String(), hex.EncodeToString(sum[:])) {
			t.Errorf("a stored file with a name of %d bytes: %d %q, want %d", len(stored), resp.Code, resp.Body.String(), want)
		}
	}
}

// TestR_GENERIC_030_AMemberWhoseRulesRefuseTheFileIsPassedOver: through a virtual repository a remote member that stores a file its
// delivery rules refuse gives no digest of it: the next member that serves the file answers, and without one the answer is 404. Unit,
// the kit's in-memory host, bytes of a dozen.
func TestR_GENERIC_030_AMemberWhoseRulesRefuseTheFileIsPassedOver(t *testing.T) {
	refs := []formats.RepoRef{
		{ID: 21, Name: qname.Repo{Project: "it", Key: "refusing"}, Class: formats.Remote, Format: ID},
		{ID: 22, Name: qname.Repo{Project: "it", Key: "serving"}, Class: formats.Remote, Format: ID},
	}
	members := make([]repository.Repository, 0, len(refs))
	for _, r := range refs {
		members = append(members, repository.Repository{
			ID: strconv.FormatInt(r.ID, 10), Name: r.Name, Class: r.Class, Format: string(ID), Lifecycle: repository.Active, Version: 1,
		})
	}
	var err error
	if members[0], err = repository.WithRules(members[0], blocksV1.Mode, blocksV1.Rules, rules.Canon{Paths: true}); err != nil {
		t.Fatal(err)
	}
	digest := func(body string) string {
		sum := sha256.Sum256([]byte(body))
		return hex.EncodeToString(sum[:])
	}
	for _, c := range []struct {
		name, path string
		stored     map[string]map[string]string
		code       int
		body       string
	}{
		{"refused by the one member that stores it", "v1/x.sha256", map[string]map[string]string{"refusing": {"v1/x": "refused"}}, http.StatusNotFound, ""},
		{
			"refused by the first member, served by the second", "v1/x.sha256",
			map[string]map[string]string{"refusing": {"v1/x": "refused"}, "serving": {"v1/x": "served"}},
			http.StatusOK, digest("served"),
		},
		{"delivered by the member with rules", "v2/x.sha256", map[string]map[string]string{"refusing": {"v2/x": "delivered"}}, http.StatusOK, digest("delivered")},
	} {
		t.Run(c.name, func(t *testing.T) {
			h := formattest.NewHost(Format{}, formattest.HostOptions{
				Class: formats.Virtual, RepoKey: "generic-all", Members: members, Resolver: remotesPlan{members: refs},
				Remote: &memberCaches{MemRemote: &formattest.MemRemote{}, stored: c.stored},
			})
			resp, err := h.Serve(context.Background(), http.MethodGet, c.path, nil, false)
			if err != nil || resp.Code != c.code {
				t.Fatalf("GET %s = %d %s (%v), want %d", c.path, resp.Code, resp.Body.String(), err, c.code)
			}
			if c.body != "" && resp.Body.String()[:len(c.body)] != c.body {
				t.Errorf("GET %s = %q, want the digest %s", c.path, resp.Body.String(), c.body)
			}
		})
	}
}
