package maven

import (
	"context"
	"encoding/hex"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	rc "github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
	"github.com/guided-traffic/quader/internal/repository"
)

// blocks10 are the delivery rules of a remote that refuses the version 1.0 of org.acme:lib.
var blocks10 = formattest.DeliveryRules{Mode: rc.AllExceptBlocked, Rules: []rules.Rule{{Kind: rc.KindVersion, Name: mergeArtifact, Version: "1.0", Effect: rc.Block}}}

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
	return formats.Item{Ref: formats.ItemRef{Repo: rq.RepoRef(), Path: p.Path}, Size: int64(len(body)), Digests: digestsOf([]byte(body))}, true, nil
}

// TestR_MVN_012_NoDigestOfAFileTheRulesRefuse: the checksum file of a stored file whose version the remote's delivery rules refuse
// answers their refusal, as the file itself and as the checksum file of a file that is not stored; a delivered version's is Quader's
// digest. Unit, bytes of a dozen.
func TestR_MVN_012_NoDigestOfAFileTheRulesRefuse(t *testing.T) {
	stored := map[string]string{"org/acme/lib/1.0/lib-1.0.jar": "refused", "org/acme/lib/2.0/lib-2.0.jar": "delivered"}
	for _, c := range []struct {
		path string
		code int
	}{
		{"org/acme/lib/1.0/lib-1.0.jar.sha1", http.StatusForbidden},
		{"org/acme/lib/1.0/lib-1.0.pom.sha1", http.StatusForbidden}, // not stored
		{"org/acme/lib/2.0/lib-2.0.jar.sha1", http.StatusOK},
	} {
		o := hostOptions()
		o.Class, o.RemoteURL, o.Delivery = formats.Remote, kitUpstream, &blocks10
		o.Remote = &memberCaches{MemRemote: &formattest.MemRemote{}, stored: map[string]map[string]string{"main": stored}}
		resp, err := get(newHostOf(o), c.path)
		if err != nil || resp.Code != c.code {
			t.Errorf("GET %s = %d %s (%v), want %d", c.path, resp.Code, resp.Body.String(), err, c.code)
		}
	}
}

// remotesPlan is the plan of a virtual repository of the two remotes, neither of which the caller may fill.
type remotesPlan struct{ proceedResolver }

func (remotesPlan) Plan(context.Context, *formats.Request, formats.Path, formats.PathInfo) (*formats.VirtualPlan, error) {
	return &formats.VirtualPlan{Admitted: true, Members: []formats.PlannedMember{
		{Member: vRemote, Tier: formats.TierRemote, Position: 0}, {Member: vMirror, Tier: formats.TierRemote, Position: 1},
	}}, nil
}

// TestR_MVN_016_AMemberWhoseRulesRefuseTheFileIsPassedOver: through a virtual repository a remote member that stores a file its delivery
// rules refuse gives no digest of it: the next member that stores the file answers, and without one the answer is 404. Unit, bytes of a
// dozen.
func TestR_MVN_016_AMemberWhoseRulesRefuseTheFileIsPassedOver(t *testing.T) {
	members := make([]repository.Repository, 0, 2)
	for _, m := range []formats.RepoRef{vRemote, vMirror} {
		members = append(members, repository.Repository{
			ID: strconv.FormatInt(m.ID, 10), Name: m.Name, Class: m.Class, Format: string(ID), Lifecycle: repository.Active, Version: 1,
		})
	}
	d := New().Descriptor()
	var err error
	if members[0], err = repository.WithRules(members[0], blocks10.Mode, blocks10.Rules, rules.Canon{Name: d.Names.Normalize, Version: d.VersionCanon.Canonical}); err != nil {
		t.Fatal(err)
	}
	const jar = "org/acme/lib/1.0/lib-1.0.jar"
	for _, c := range []struct {
		name   string
		stored map[string]map[string]string
		code   int
		serves string
	}{
		{"refused by the one member that stores it", map[string]map[string]string{vRemote.Name.Key: {jar: "refused"}}, http.StatusNotFound, ""},
		{
			"refused by the first member, stored by the second",
			map[string]map[string]string{vRemote.Name.Key: {jar: "refused"}, vMirror.Name.Key: {jar: "served"}},
			http.StatusOK, "served",
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			o := hostOptions()
			o.Class, o.RepoKey, o.Members, o.Resolver = formats.Virtual, "maven-all", members, remotesPlan{}
			o.Remote = &memberCaches{MemRemote: &formattest.MemRemote{}, stored: c.stored}
			resp, err := get(newHostOf(o), jar+".sha1")
			if err != nil || resp.Code != c.code {
				t.Fatalf("GET %s.sha1 = %d %s (%v), want %d", jar, resp.Code, resp.Body.String(), err, c.code)
			}
			if want := hex.EncodeToString(digestsOf([]byte(c.serves)).SHA1); c.serves != "" && !strings.HasPrefix(resp.Body.String(), want) {
				t.Errorf("GET %s.sha1 = %q, want the digest %s of the second member's file", jar, resp.Body.String(), want)
			}
		})
	}
}
