package v1

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/signatures"
	sgate "github.com/guided-traffic/quader/internal/signatures/gate"
)

// TestR_SIG_037_AProjectsListKeepsTheInstallationsCountsToItself: an anchor of the installation as a project's page lists it says nothing
// of how many signatures of the whole installation it knows, nor that a restore suspended it; the members are null, never a number that
// could be taken for one. The lists of the administration and of a project's own anchors carry both. Unit, microseconds, no payload.
func TestR_SIG_037_AProjectsListKeepsTheInstallationsCountsToItself(t *testing.T) {
	a := signatures.AnchorRecord{ID: 1, Scope: "installation", Key: "release-key", Title: "Release key", Kind: "ca", Signatures: 7, SuspendedAt: time.Date(2026, 12, 31, 8, 0, 0, 0, time.UTC)}
	for _, c := range []struct {
		full      bool
		want      any
		suspended any
	}{{true, float64(7), "2026-12-31T08:00:00Z"}, {false, nil, nil}} {
		var got map[string]any
		raw, err := json.Marshal(signatureAnchorRep(a, c.full, true))
		if err != nil || json.Unmarshal(raw, &got) != nil {
			t.Fatal(err, string(raw))
		}
		if n, has := got["signatures"]; !has || n != c.want {
			t.Errorf("full %v: signatures %v (present %v), want %v", c.full, n, has, c.want)
		}
		if at, has := got["suspendedAt"]; !has || at != c.suspended {
			t.Errorf("full %v: suspendedAt %v (present %v), want %v", c.full, at, has, c.suspended)
		}
	}
}

// TestR_SIG_037_AProjectsListNamesASigstoreIdentityWithoutItsRoot: an anchor of the installation as a project's page lists it carries the
// issuer and the identity of a Sigstore identity, by which the table names it as on the administrator's page, and never the document of an
// own trust root, nor the material of another kind. Unit, microseconds, no payload.
func TestR_SIG_037_AProjectsListNamesASigstoreIdentityWithoutItsRoot(t *testing.T) {
	const own = `{"sigstore":{"issuer":"https://gitlab.example","identityPattern":"ci@.+","trustRoot":"own","trustedRoot":{"tlogs":[]}}}`
	for _, c := range []struct {
		kind, material string
		full           bool
		want           string
	}{
		{"sigstore", own, true, `{"issuer":"https://gitlab.example","identityPattern":"ci@.+","trustRoot":"own","trustedRoot":{"tlogs":[]}}`},
		{"sigstore", own, false, `{"issuer":"https://gitlab.example","identityPattern":"ci@.+","trustRoot":"own"}`},
		{"sigstore", `{"sigstore":{"identityPattern":".*","trustRoot":"public"}}`, false, `{"issuer":"","identityPattern":".*","trustRoot":"public"}`},
		{"ca", `{"ca":{"certificates":"PEM"}}`, false, ``},
	} {
		rep := signatureAnchorRep(signatures.AnchorRecord{ID: 1, Scope: "installation", Kind: c.kind, Material: []byte(c.material)}, c.full, true)
		var want, got any
		raw, err := json.Marshal(rep.Sigstore)
		if err != nil || json.Unmarshal(raw, &got) != nil || c.want != "" && json.Unmarshal([]byte(c.want), &want) != nil {
			t.Fatal(err, string(raw))
		}
		if !reflect.DeepEqual(got, want) || !c.full && (rep.Ca != nil || rep.Openpgp != nil || rep.PublicKey != nil) {
			t.Errorf("full %v, %s: %s, want %s", c.full, c.kind, raw, c.want)
		}
	}
}

// refusingGate is the gate's store without a signature and without a release: the gate refuses every artifact as unsigned.
type refusingGate struct{ sgate.Store }

func (refusingGate) GateRows(context.Context, string, []int64, [][32]byte) ([]sgate.Row, error) {
	return nil, nil
}

func (refusingGate) GateSnapshot(context.Context) (*sgate.Snapshot, error) {
	return &sgate.Snapshot{}, nil
}

func (refusingGate) GateReleased(context.Context, int64, [][32]byte) (map[[32]byte]bool, error) {
	return nil, nil
}

// anchorsUnread fails a test's read of the anchors that no answer needs.
type anchorsUnread struct {
	*fakeSigStore
	t *testing.T
}

func (a anchorsUnread) Anchors(context.Context, signatures.AnchorQuery) ([]signatures.AnchorRecord, error) {
	a.t.Error("the anchors are read for a caller who is not told them")
	return nil, nil
}

// TestR_SIG_073_TheAcceptedAnchorsFollowTheConfigurationsView: which trust anchors a repository's gate accepts is told to who manages the
// repository or reads its configuration. Every other reader gets null, which is no empty list (any anchor), and no reference and no title
// anywhere in the answer; what the gate decides and why is the same for both, and so is it where the question itself fails. A repository
// without a gate asks nothing. Unit, milliseconds, no payload.
func TestR_SIG_073_TheAcceptedAnchorsFollowTheConfigurationsView(t *testing.T) {
	name := qr("npm-local")
	build := func(config string) packagesReader {
		repo, err := repository.Build(5, 1, name, repository.Local, "generic", []byte(config), catalog.Default())
		if err != nil {
			t.Fatal(err)
		}
		return packagesReader{repos: map[string]repository.Repository{name.Key: repo}}
	}
	chosen, open, ungated := build(`{"signatures":{"onlyVerified":true,"anchors":["installation/release-key"]}}`), build(`{"signatures":{"onlyVerified":true}}`), build(`{}`)
	report := func(t *testing.T, s *Server, st SignatureStore, repos packagesReader) (gate map[string]any, raw string) {
		t.Helper()
		out, err := s.fileSignatureReport(t.Context(), SignatureServices{Store: st, Enabled: true, Repos: repos, Gate: sgate.New(sgate.Options{Store: refusingGate{}, Enabled: true})},
			name, items.Item{ID: 71, Repository: name, Kind: items.KindFile, Digest: [32]byte{0xaa}, Path: "a.bin", CreatedBy: "user:alice", CreatedAt: sigT0()})
		if err != nil {
			t.Fatal(err)
		}
		b, err := json.Marshal(out)
		if err != nil {
			t.Fatal(err)
		}
		var m struct{ Gate map[string]any }
		if err := json.Unmarshal(b, &m); err != nil {
			t.Fatal(err)
		}
		return m.Gate, string(b)
	}
	for who, c := range map[string]struct {
		access Access
		dec    authz.Decider
		told   bool
	}{
		"a manager of the repository":   {readOnlyCaller, ownersDecider{manage: true}, true},
		"a reader of the configuration": {readConfigCaller, ownersDecider{}, true},
		"an Owner of the project":       {webAdmin, ownersDecider{}, true},
		"an Owner of another project":   {shopAdmin, ownersDecider{}, false},
		"a plain reader":                {readOnlyCaller, ownersDecider{}, false},
		"an anonymous reader":           {projectCaller{anonymous: true}, ownersDecider{ask: authz.Unauthenticated()}, false},
		"no answer to the question":     {failingHolds{}, ownersDecider{ask: errors.New("unavailable")}, false},
	} {
		s := &Server{o: Options{Access: c.access, Repositories: RepositoryServices{Authz: c.dec}}}
		t.Run("R-SIG-073 "+who, func(t *testing.T) {
			var st SignatureStore = anchorsUnread{newFakeSigStore(), t}
			if c.told {
				full := newFakeSigStore()
				full.anchors[3] = signatures.AnchorRecord{ID: 3, Scope: "installation", Key: "release-key", Title: "Release key of ops", Kind: "ca", Enabled: true, Applied: true}
				st = full
			}
			gate, raw := report(t, s, st, chosen)
			if gate["onlyVerified"] != true || gate["decision"] != "refused" || gate["reason"] != "missing" {
				t.Errorf("the decision %v, want refused as missing for every reader", gate)
			}
			list, isList := gate["anchors"].([]any)
			if _, has := gate["anchors"]; !has || isList != c.told || c.told && len(list) != 1 {
				t.Errorf("the accepted anchors %v (present %v), told %v", gate["anchors"], has, c.told)
			}
			if named := strings.Contains(raw, "release-key") || strings.Contains(raw, "Release key"); named != c.told {
				t.Errorf("the answer names the anchor: %v, want %v: %s", named, c.told, raw)
			}
			gate, _ = report(t, s, newFakeSigStore(), open)
			if list, isList := gate["anchors"].([]any); isList != c.told || len(list) != 0 {
				t.Errorf("a gate of any anchor: %v, want an empty list for who is told and null for the others", gate["anchors"])
			}
		})
	}
	t.Run("R-SIG-073 a repository without a gate asks nothing", func(t *testing.T) {
		asked := 0
		s := &Server{o: Options{Repositories: RepositoryServices{Authz: countedRights{manage: true, asked: &asked}}}}
		if gate, _ := report(t, s, newFakeSigStore(), ungated); gate != nil || asked != 0 {
			t.Errorf("gate %v after %d questions", gate, asked)
		}
	})
}
