//go:build integration

package authz

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/journal"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/repository"
)

// claimsFormats is integrationFormats with npm as a format whose local repositories hold claims (PinsAndClaims), which the
// claims service asks before it writes one; the decision point reads only the name rule, the same in both.
func claimsFormats() *catalog.Registry {
	r := catalog.NewRegistry()
	all := []catalog.Class{catalog.Local, catalog.Remote, catalog.Virtual}
	for _, e := range integrationFormats().List() {
		if e.ID == "npm" {
			e = catalog.Entry{
				Facts: catalog.Facts{ID: "npm", Classes: all, Layout: "npm", PatternSubject: catalog.SubjectName, PackageNames: true, PinsAndClaims: true},
				Names: exactNames{},
			}
		}
		r.Register(e)
	}
	return r
}

// TestR_AUTHZ_018_AReservationRefusesAndAdmits is the owner's #32-D1 end to end on the stack's PostgreSQL, in process: lead
// (manage on npm-internal) reserves @acme/* for group:team-web through the claims service, whose owner references authz resolves
// in the write's transaction. Then team-mobile and the service account, which hold deploy on @acme/*, get 403 name_reserved on a
// new name, directly and through npm-all; a member of team-web publishes it and the name is claimed for the reservation's owner
// with the reason reserved; manage and content:bypass start names that belong to the reservation's owners too. A reservation
// whose last owner was deleted stays closed. The claims write refuses an unknown owner, a new reservation without one and a
// repository that does not check ownership, warns about names that have other owners, and switching ownership off warns that
// the reservations stop deciding. Integration tier (authz), no package bytes, about 2 s.
func TestR_AUTHZ_018_AReservationRefusesAndAdmits(t *testing.T) {
	w := newOwnWorld(t)
	ctx := t.Context()
	repos, err := repository.NewService(repository.Options{Runner: w.a.db, Catalog: claimsFormats(), Recorder: w.a.rec, Notifier: w.a.changes})
	if err != nil {
		t.Fatal(err)
	}
	lead := repository.Caller{Actor: audit.Actor{Kind: "user", ID: w.lead.ID, Name: "lead"}}
	reserve := func(repo string, claims ...repository.ClaimEntry) (repository.ClaimSet, error) {
		return repos.PutClaims(ctx, lead, qr(repo), repository.MatchAny(),
			repository.ClaimInput{Claims: claims, ResolveOwner: authz.ReservationOwners(true)}, nil)
	}
	reserved := func(pattern string, owners ...string) repository.ClaimEntry {
		return repository.ClaimEntry{Pattern: pattern, Reservation: &repository.ReservationEntry{Owners: owners}}
	}

	set, err := reserve("npm-internal", reserved("@acme/*", "group:team-web"))
	if err != nil {
		t.Fatal(err)
	}
	if len(set.Claims) != 1 || set.Claims[0].Reservation == nil || len(set.Claims[0].Reservation.Owners) != 1 ||
		set.Claims[0].Reservation.Owners[0].Owner != "group:team-web" || set.Claims[0].Reservation.Owners[0].AddedBy != "user:lead" {
		t.Fatalf("claims after the write: %+v", set.Claims)
	}
	if ev := w.a.rec.ofType(repository.EventClaimsChanged); len(ev) != 1 || !json.Valid(ev[0].Journal) ||
		!jsonHasReserved(ev[0].Journal, "@acme/*") {
		t.Fatalf("R-AUTHZ-031 the reservation is journaled: %+v", ev)
	}

	t.Run("R-AUTHZ-018 a holder of deploy outside the reservation gets 403 name_reserved, directly and through the virtual repository", func(t *testing.T) {
		w := w.at(t)
		for _, tc := range []struct {
			who  authz.Subject
			repo string
		}{{w.mallory, "npm-internal"}, {w.mallory, "npm-all"}, {w.bot, "npm-internal"}} {
			err := w.publish(t, w.a, tc.who, tc.repo, "@acme/new", firstVersion, nil)
			if codeOf(err) != errs.CodeNameReserved || statusOf(err) != 403 {
				t.Fatalf("%s through %s: %v", tc.who.Name, tc.repo, err)
			}
		}
		denied := w.a.rec.ofType(authz.EventDenied)
		if len(denied) == 0 || !jsonHas(denied[len(denied)-1].Details, "reservation", "@acme/*") {
			t.Fatalf("the refusal's audit event names no reservation: %+v", denied)
		}
		if n := w.e.number("SELECT count(*) FROM package_ownership WHERE package_name = '@acme/new'"); n != 0 {
			t.Fatal("a refused publish claimed the name")
		}
	})

	t.Run("R-AUTHZ-018 an owner of the reservation publishes and the name belongs to the reservation's owners", func(t *testing.T) {
		if err := w.publish(t, w.a, w.dave, "npm-internal", "@acme/new", firstVersion, nil); err != nil {
			t.Fatal(err)
		}
		got := w.owners(t, "npm-internal", "@acme/new")
		if !slices.Equal(ownerRefs(got), []string{"group:team-web"}) || got.Owners[0].Reason != authz.OwnerReserved || got.Reservation != "@acme/*" {
			t.Fatalf("owners %+v", got)
		}
		// R-API-048: the answer says the owners decide here, and that they do not where package ownership is off.
		if !got.Checked || w.owners(t, "npm-loose", "@acme/new").Checked {
			t.Fatalf("checked: npm-internal %v, npm-loose true", got.Checked)
		}
		if err := w.publish(t, w.b, w.alice, "npm-internal", "@acme/new", nextVersion, nil); err != nil {
			t.Fatalf("another member of the owning group publishes the next version: %v", err)
		}
		if err := w.publish(t, w.a, w.mallory, "npm-internal", "@web/free", firstVersion, nil); err != nil {
			t.Fatalf("a name under no reservation is free: %v", err)
		}
	})

	t.Run("R-AUTHZ-018 manage and content:bypass start names that belong to the reservation's owners", func(t *testing.T) {
		for name, who := range map[string]authz.Subject{"@acme/by-lead": w.lead, "@acme/by-root": w.root} {
			if err := w.publish(t, w.a, who, "npm-internal", name, firstVersion, nil); err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			if got := w.owners(t, "npm-internal", name); !slices.Equal(ownerRefs(got), []string{"group:team-web"}) {
				t.Fatalf("%s owners %v", name, ownerRefs(got))
			}
		}
	})

	t.Run("R-AUTHZ-018 rule 6 a reservation whose last owner was deleted stays closed", func(t *testing.T) {
		w := w.at(t)
		erin := w.e.user("erin")
		if _, err := reserve("npm-internal", reserved("@acme/*", "group:team-web"), reserved("@web/erin-*", "user:erin")); err != nil {
			t.Fatal(err)
		}
		w.e.exec("DELETE FROM principal WHERE id = $1::uuid", erin.ID)
		set, err := repos.Claims(ctx, qr("npm-internal"), true)
		if err != nil {
			t.Fatal(err)
		}
		i := slices.IndexFunc(set.Claims, func(c repository.Claim) bool { return c.Pattern == "@web/erin-*" })
		if i < 0 || set.Claims[i].Reservation == nil || len(set.Claims[i].Reservation.Owners) != 0 {
			t.Fatalf("claims %+v", set.Claims)
		}
		if err := w.publish(t, w.a, w.alice, "npm-internal", "@web/erin-lib", firstVersion, nil); codeOf(err) != errs.CodeNameReserved {
			t.Fatalf("a holder of deploy under a reservation without owners: %v", err)
		}
		if err := w.publish(t, w.a, w.lead, "npm-internal", "@web/erin-lib", firstVersion, nil); err != nil {
			t.Fatalf("manage: %v", err)
		}
		if got := w.owners(t, "npm-internal", "@web/erin-lib"); !slices.Equal(ownerRefs(got), []string{"user:lead"}) {
			t.Fatalf("a claim under a reservation without owners is rule 2's: %v", ownerRefs(got))
		}
		if _, err := reserve("npm-internal", reserved("@acme/*", "group:team-web"), reserved("@web/erin-*")); err != nil {
			t.Fatalf("a stored reservation is written back with no owners: %v", err)
		}
	})

	t.Run("R-REPO-023 the claims write refuses what cannot be a reservation", func(t *testing.T) {
		for name, tc := range map[string]struct {
			repo    string
			entry   repository.ClaimEntry
			pointer string
			code    string
		}{
			"an unknown owner":                           {"npm-internal", reserved("@new/*", "user:ghost"), "/claims/0/reservation/owners/0", errs.ReasonUnknown.String()},
			"anonymous as an owner":                      {"npm-internal", reserved("@new/*", "anonymous"), "/claims/0/reservation/owners/0", errs.CodePrincipalNotAllowed},
			"a new reservation without owners":           {"npm-internal", reserved("@new/*"), "/claims/0/reservation/owners", "required"},
			"a repository that does not check ownership": {"npm-loose", reserved("@new/*", "group:team-web"), "/claims/0/reservation", errs.ReasonNotForKind.String()},
		} {
			_, err := reserve(tc.repo, tc.entry)
			e, ok := errs.As(err)
			if !ok || e.Status() != 422 || !slices.ContainsFunc(e.Fields, func(f errs.FieldError) bool { return f.Pointer == tc.pointer && f.Rule() == tc.code }) {
				t.Errorf("R-REPO-023 %s: %v (%+v)", name, err, e)
			}
		}
	})

	t.Run("R-REPO-023 a reservation over names with other owners keeps them and warns with their count", func(t *testing.T) {
		set, err := reserve("npm-internal", reserved("@acme/*", "group:team-web"), reserved("@web/erin-*"), reserved("@web/*", "group:team-web"))
		if err != nil {
			t.Fatal(err)
		}
		// @web/free belongs to team-mobile and @web/erin-lib to lead; the names team-web owns already are not counted.
		if !slices.ContainsFunc(set.Warnings, func(w repository.Warning) bool {
			return w.Code == repository.WarningReservationNamesOwned && w.Pointer == "/claims/2/reservation" && strings.HasPrefix(w.Detail, "2 names")
		}) {
			t.Fatalf("warnings %+v", set.Warnings)
		}
		if got := w.owners(t, "npm-internal", "@web/free"); !slices.Equal(ownerRefs(got), []string{"group:team-mobile"}) {
			t.Fatalf("owners %v", ownerRefs(got))
		}
	})

	t.Run("R-AUTHZ-031 a restore brings back a reservation and takes a removed owner away again", func(t *testing.T) {
		w := w.at(t)
		if _, err := reserve("npm-internal", reserved("@acme/*", "group:team-web"), reserved("@web/erin-*"), reserved("@web/*", "group:team-web"),
			reserved("@team/*", "group:team-web", "group:team-mobile")); err != nil {
			t.Fatal(err)
		}
		created := lastJournal(t, w.a.rec)
		if _, err := reserve("npm-internal", reserved("@acme/*", "group:team-web"), reserved("@web/erin-*"), reserved("@web/*", "group:team-web"),
			reserved("@team/*", "group:team-web")); err != nil {
			t.Fatal(err)
		}
		removed := lastJournal(t, w.a.rec)
		// The restored database: the claim of a point before the reservation, and an owner the reservation lost since.
		w.e.exec(`DELETE FROM namespace_claim_owners WHERE pattern = '@team/*'`)
		w.e.exec(`UPDATE namespace_claims SET reserved = false WHERE pattern = '@team/*'`)
		h, ok := journal.HandlerFor(repository.EventClaimsChanged)
		if !ok {
			t.Fatal("no replay handler")
		}
		replay := func(entry []byte) journal.Outcome {
			var res journal.Result
			if err := w.a.db.InTx(ctx, func(tx meta.Tx) error {
				var err error
				res, err = h.Apply(ctx, tx, journal.Env{}, journal.Object{Event: repository.EventClaimsChanged, Entry: entry})
				return err
			}); err != nil {
				t.Fatal(err)
			}
			return res.Outcome
		}
		owners := func() string {
			return w.e.text(`SELECT coalesce(string_agg(display, ',' ORDER BY display), '') FROM namespace_claim_owners WHERE pattern = '@team/*'`)
		}
		if got := replay(created); got != journal.Applied || owners() != "team-mobile,team-web" ||
			w.e.number(`SELECT count(*) FROM namespace_claims WHERE pattern = '@team/*' AND reserved`) != 1 {
			t.Fatalf("the creation's entry: %s, owners %q", got, owners())
		}
		if got := replay(removed); got != journal.Applied || owners() != "team-web" {
			t.Fatalf("the removal's entry: %s, owners %q", got, owners())
		}
		if got := replay(created); got != journal.AlreadyInEffect || owners() != "team-web" {
			t.Fatalf("a reservation the restored database holds is not widened: %s, owners %q", got, owners())
		}
	})

	t.Run("R-REPO-023 switching package ownership off warns that the reservations stop deciding", func(t *testing.T) {
		out, err := repos.Patch(ctx, lead, qr("npm-internal"), repository.MatchAny(), func(cur []byte) ([]byte, error) {
			var doc map[string]any
			if err := json.Unmarshal(cur, &doc); err != nil {
				return nil, err
			}
			doc["local"] = map[string]any{"packageOwnership": "off"}
			return json.Marshal(doc)
		})
		if err != nil {
			t.Fatal(err)
		}
		if !slices.ContainsFunc(out.Warnings, func(w repository.Warning) bool { return w.Code == repository.WarningReservationsInert }) {
			t.Fatalf("warnings %+v", out.Warnings)
		}
		// The stored reservations stay writable with the other claims; a new one is refused while ownership is off.
		if _, err := reserve("npm-internal", reserved("@acme/*", "group:team-web"), reserved("@web/erin-*"), reserved("@web/*", "group:team-web"),
			reserved("@team/*", "group:team-web"), repository.ClaimEntry{Pattern: "@plain/*"}); err != nil {
			t.Fatalf("keeping the stored reservations: %v", err)
		}
		_, err = reserve("npm-internal", reserved("@acme/*", "group:team-web"), reserved("@new/*", "group:team-web"))
		if e, ok := errs.As(err); !ok || e.Status() != 422 || e.Fields[0].Pointer != "/claims/1/reservation" {
			t.Fatalf("a new reservation with ownership off: %v", err)
		}
	})
}

// lastJournal is the journal entry of the last repository.claims_changed the recorder holds.
func lastJournal(t *testing.T, rec *recorder) []byte {
	t.Helper()
	evs := rec.ofType(repository.EventClaimsChanged)
	if len(evs) == 0 {
		t.Fatal("no claims event")
	}
	return evs[len(evs)-1].Journal
}

// jsonHasReserved reports whether a claims journal entry brings back a reservation of the pattern.
func jsonHasReserved(raw []byte, pattern string) bool {
	type reservation struct {
		Pattern string `json:"pattern"`
	}
	var e struct {
		Reserved []reservation `json:"reserved"`
	}
	return json.Unmarshal(raw, &e) == nil && slices.ContainsFunc(e.Reserved, func(r reservation) bool { return r.Pattern == pattern })
}
