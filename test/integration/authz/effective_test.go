//go:build integration

package authz

import (
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/repository"
)

// TestR_AUTHZ_024_EffectiveReadGate is the effective read of #113 on the stack's PostgreSQL, in process, over the team example: lead
// (manage on npm-internal) reserves @acme/* for group:team-web, and dave, granted deploy by a policy of his own, is a member of
// team-web in the database. The read of @acme/new names every holder with its verdict: team-web and dave (through his group) may
// publish as owners of the reservation, team-mobile and ci-bot hold deploy but not the name, lead publishes through manage, root
// through content:bypass. After dave's publish the name's owners decide; on the namespace @acme the reservation decides a new name
// and each holder's reach is said; in npm-loose ownership is not checked but for a CI mapping whose grant binds the project. The gate: policies:read or manage answer, a holder of
// deploy gets 403, a caller who may not read the repository 404, no credential 401; a disabled user is left out. Integration tier
// (authz), in process, no package bytes, about 2 s.
func TestR_AUTHZ_024_EffectiveReadGate(t *testing.T) {
	w := newOwnWorld(t)
	ctx := t.Context()
	repos, err := repository.NewService(repository.Options{Runner: w.a.db, Catalog: claimsFormats(), Recorder: w.a.rec, Notifier: w.a.changes})
	if err != nil {
		t.Fatal(err)
	}
	lead := repository.Caller{Actor: audit.Actor{Kind: "user", ID: w.lead.ID, Name: "lead"}}
	if _, err := repos.PutClaims(ctx, lead, qr("npm-internal"), repository.MatchAny(), repository.ClaimInput{
		Claims:       []repository.ClaimEntry{{Pattern: "@acme/*", Reservation: &repository.ReservationEntry{Owners: []string{"group:team-web"}}}},
		ResolveOwner: authz.ReservationOwners(true),
	}, nil); err != nil {
		t.Fatal(err)
	}
	_, ep, err := w.a.svc.Create(ctx, w.root, authz.PolicyInput{
		Name: "dave", Resources: authz.Resources{Repositories: []string{"it/npm-internal"}},
		Entries: []authz.Entry{{Principal: "user:dave", Actions: []string{"read", "deploy"}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	w.epoch = ep
	waitFor(t, "replica a applying the policy", 10*time.Second, func() bool { return w.a.engine.Epoch() >= w.epoch })
	w.e.exec("INSERT INTO group_membership (group_id, member_id, source) VALUES ($1::uuid, $2::uuid, 'manual')", w.web.ID, w.dave.ID)

	read := func(t *testing.T, who authz.Subject, eq authz.EffectiveQuery) (authz.Effective, error) {
		t.Helper()
		idx, err := w.beginIndex(t, w.a, who, eq.Repository.Key)
		if err != nil {
			return authz.Effective{}, err
		}
		return w.oa.Effective(ctx, idx, who, eq)
	}
	verdicts := func(e authz.Effective) map[string]string {
		out := map[string]string{}
		for _, p := range e.Principals {
			out[p.Ref] = p.Publish + "/" + p.Covers
		}
		return out
	}
	same := func(t *testing.T, got, want map[string]string) {
		t.Helper()
		if len(got) != len(want) {
			t.Fatalf("verdicts %v, want %v", got, want)
		}
		for k, v := range want {
			if got[k] != v {
				t.Fatalf("verdicts %v, want %v", got, want)
			}
		}
	}

	t.Run("R-AUTHZ-024 a new name under the reservation: its owners, directly and through a group, may publish", func(t *testing.T) {
		got, err := read(t, w.lead, authz.EffectiveQuery{Repository: qr("npm-internal"), Package: "@acme/new"})
		if err != nil {
			t.Fatal(err)
		}
		own := got.Ownership
		if !own.Checked || own.State != authz.StateUnclaimed || own.Versions || own.Reservation == nil ||
			own.Reservation.Pattern != "@acme/*" || len(own.Reservation.Owners) != 1 || own.Reservation.Owners[0].Owner != "group:team-web" {
			t.Fatalf("ownership %+v", own)
		}
		same(t, verdicts(got), map[string]string{
			"group:team-web": "owner/", "user:dave": "owner/", "group:team-mobile": "not-owner/", "sa:ci-bot": "not-owner/",
			"user:lead": "manage/", "user:root": "bypass/",
		})
		i := slices.IndexFunc(got.Principals, func(p authz.EffectivePrincipal) bool { return p.Ref == "group:team-web" })
		if src := got.Principals[i].Sources; len(src) != 1 || src[0].Kind != authz.HolderPolicy || src[0].Policy != "team-web-publish" {
			t.Fatalf("sources %+v", src)
		}
		if got.Principals[0].Kind != "user" || got.Visibility != authz.LevelPrivate || got.Epoch < w.epoch {
			t.Fatalf("answer %+v", got)
		}
	})

	t.Run("R-AUTHZ-024 after the first publish the name's owners decide", func(t *testing.T) {
		if err := w.publish(t, w.a, w.dave, "npm-internal", "@acme/new", firstVersion, nil); err != nil {
			t.Fatal(err)
		}
		got, err := read(t, w.root, authz.EffectiveQuery{Repository: qr("npm-internal"), Package: "@acme/new"})
		if err != nil {
			t.Fatal(err)
		}
		if got.Ownership.State != authz.StateClaimed || len(got.Ownership.Owners) != 1 || got.Ownership.Owners[0].Reason != authz.OwnerReserved {
			t.Fatalf("ownership %+v", got.Ownership)
		}
		if v := verdicts(got); v["user:dave"] != "owner/" || v["group:team-mobile"] != "not-owner/" {
			t.Fatalf("verdicts %v", v)
		}
	})

	t.Run("R-AUTHZ-024 a namespace: the reservation decides a new name, each holder's reach is said", func(t *testing.T) {
		got, err := read(t, w.lead, authz.EffectiveQuery{Repository: qr("npm-internal"), Namespace: "@acme"})
		if err != nil {
			t.Fatal(err)
		}
		if got.Ownership.Reservation == nil || got.Ownership.Reservation.Pattern != "@acme/*" || got.Ownership.State != "" {
			t.Fatalf("ownership %+v", got.Ownership)
		}
		same(t, verdicts(got), map[string]string{
			"group:team-web": "owner/all", "user:dave": "owner/all", "group:team-mobile": "not-owner/all", "sa:ci-bot": "not-owner/all",
			"user:lead": "manage/all", "user:root": "bypass/all",
		})
		if _, err := read(t, w.lead, authz.EffectiveQuery{Repository: qr("npm-internal"), Namespace: "acme"}); statusOf(err) != 404 {
			t.Fatalf("no namespace of the format: %v", err)
		}
	})

	t.Run("R-AUTHZ-024 where ownership is not checked a holder of deploy publishes freely", func(t *testing.T) {
		got, err := read(t, w.root, authz.EffectiveQuery{Repository: qr("npm-loose"), Package: "@acme/new"})
		if err != nil {
			t.Fatal(err)
		}
		if got.Ownership.Checked || got.Ownership.Reservation != nil {
			t.Fatalf("ownership %+v", got.Ownership)
		}
		if v := verdicts(got); v["group:team-mobile"] != "free/" || v["group:team-web"] != "free/" {
			t.Fatalf("verdicts %v", v)
		}
	})

	t.Run("R-AUTHZ-024 there the name's owners judge a CI mapping whose grant binds the project, and only it", func(t *testing.T) {
		w := w.at(t)
		m := w.e.ciMapping("gitlab-loose/publish")
		w.e.exec(`WITH issuer AS (
		            INSERT INTO ci_issuers (id, name, kind, issuer, allowed_audiences, required_claims, pin_claims, single_use_subject_tokens, public_issuer)
		            VALUES (gen_random_uuid(), 'gitlab-loose', 'gitlab', 'https://gitlab.example', '{https://quader.test}', '{}', '{project_id}', false, false) RETURNING id)
		          INSERT INTO ci_mappings (id, issuer_id, principal_id, name, priority, match, grants, created_by)
		          SELECT gen_random_uuid(), id, $1::uuid, 'publish', 1, '{"claim":"project_id","present":true}',
		                 '{"inline":[{"repositories":["it/npm-loose"],"actions":["deploy"],"ownership":"bind_project"}]}', 'test' FROM issuer`, m.ID)
		domain := "repo:" + strconv.FormatInt(w.e.number("SELECT id FROM repositories WHERE key = 'npm-loose'"), 10)
		w.e.exec("INSERT INTO package_ownership (domain, format, package_name, state) VALUES ($1, 'npm', '@acme/held', 'claimed')", domain)
		w.e.exec(`INSERT INTO package_owner (id, domain, format, package_name, owner_kind, principal_id, display, reason)
		          VALUES (gen_random_uuid(), $1, 'npm', '@acme/held', 'principal', $2::uuid, 'team-web', 'first-publish')`, domain, w.web.ID)
		for name, want := range map[string]string{"@acme/held": "not-owner/", "@acme/new": "free/"} {
			got, err := read(t, w.root, authz.EffectiveQuery{Repository: qr("npm-loose"), Package: name})
			if err != nil {
				t.Fatal(err)
			}
			if got.Ownership.Checked || got.Ownership.State != "" || got.Ownership.Owners != nil {
				t.Fatalf("%s: ownership %+v", name, got.Ownership)
			}
			if v := verdicts(got); v["ci:"+m.Name] != want || v["group:team-mobile"] != "free/" {
				t.Fatalf("%s: verdicts %v", name, v)
			}
		}
	})

	t.Run("R-AUTHZ-024 the gate: policies:read or manage; deploy 403, no read 404, no credential 401", func(t *testing.T) {
		q := authz.EffectiveQuery{Repository: qr("npm-internal"), Package: "@acme/new"}
		for _, c := range []struct {
			who  authz.Subject
			want int
		}{{w.mallory, 403}, {w.carol, 404}, {authz.Subject{Anonymous: true}, 401}} {
			if _, err := read(t, c.who, q); statusOf(err) != c.want {
				t.Fatalf("%s: %v, want %d", c.who.Name, err, c.want)
			}
		}
		if _, err := read(t, w.root, authz.EffectiveQuery{Repository: qr("npm-missing"), Package: "x"}); statusOf(err) != 404 {
			t.Fatalf("a missing repository: %v", err)
		}
	})

	t.Run("R-AUTHZ-024 a disabled user holds no working credential and is left out", func(t *testing.T) {
		w := w.at(t)
		w.e.exec("UPDATE principal SET status = 'disabled' WHERE id = $1::uuid", w.dave.ID)
		got, err := read(t, w.root, authz.EffectiveQuery{Repository: qr("npm-internal"), Package: "@acme/new"})
		if err != nil {
			t.Fatal(err)
		}
		if slices.ContainsFunc(got.Principals, func(p authz.EffectivePrincipal) bool { return p.Ref == "user:dave" }) {
			t.Fatalf("principals %+v", got.Principals)
		}
	})
}
