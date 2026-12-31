package v1

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/cluster/kv"
	"github.com/guided-traffic/quader/internal/limits"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// adminSource is queueSource with lead, a Maintainer of the project, as an administrator of the instance too, and pol as a second
// Maintainer.
type adminSource struct{ queueSource }

func (a adminSource) Snapshot(ctx context.Context) (*authz.Snapshot, error) {
	s, err := a.queueSource.Snapshot(ctx)
	if err != nil {
		return nil, err
	}
	s.Bindings = append(s.Bindings, q.AuthzBuildBindingsRow{Role: string(authz.RoleAdmin), PrincipalID: queueUsers["lead"]})
	s.ProjectMembers = append(s.ProjectMembers,
		q.AuthzBuildProjectMembersRow{ProjectID: "p1", PrincipalID: queueUsers["pol"], PrincipalKind: "user", PrincipalName: "pol", Role: "maintainer"})
	return s, nil
}

// builtinLimits is an engine over the built-in rules for people: an administrator is Unlimited, every other user Standard (R-LIM-012).
func builtinLimits() *limits.Engine {
	s := limits.Snapshot{Settings: limits.DefaultSettings()}
	for key, f := range limits.BuiltinProfiles() {
		s.Profiles = append(s.Profiles, limits.Profile{ID: "p-" + key, Key: key, Name: key, Builtin: true, Figures: f})
	}
	for who, profile := range map[string]string{limits.EveryAdministrator: limits.ProfileUnlimited, limits.EveryUser: limits.ProfileStandard} {
		s.Rules = append(s.Rules, limits.Rule{
			ID: "builtin-" + who, Place: limits.InstancePlace(), WhoKind: limits.WhoEvery, WhoRef: who, Profile: profile, Builtin: true,
		})
	}
	x := limits.NewIndex(s)
	return limits.NewEngine(limits.Options{
		Store: kv.NewMemoryLimits(), Index: func() *limits.Index { return x }, Replica: "r1", LeaseTTL: time.Minute,
		Share: func() int { return 1 },
	})
}

// TestR_LIM_037_AnAdministratorsDownloadIsChargedAsOneWhateverTheToken: the ticket of a download a person starts holds the figures of
// the person: an administrator's are the administrators' also with a token whose scope leaves the role out (Q-LIM-18), a Maintainer's
// the users'. The handler over the real decision point, the real engine on counters in memory and a queue in memory. Unit, milliseconds.
func TestR_LIM_037_AnAdministratorsDownloadIsChargedAsOneWhateverTheToken(t *testing.T) {
	profiles := limits.BuiltinProfiles()
	for _, tc := range []struct {
		name, who string
		narrowed  bool
		want      string
	}{
		{"an administrator's session", "lead", false, limits.ProfileUnlimited},
		{"an administrator's token without the role in its scope", "lead", true, limits.ProfileUnlimited},
		{"a Maintainer's session", "pol", false, limits.ProfileStandard},
		{"a Maintainer's token", "pol", true, limits.ProfileStandard},
	} {
		t.Run("R-LIM-037 "+tc.name, func(t *testing.T) {
			m := &memQueue{}
			s, _, _, _ := askedServer(t, m, adminSource{})
			s.o.RemoteDownloads.Limits = builtinLimits()
			a := askQueue(t, queueCaller(t, tc.who, tc.narrowed), http.MethodPost, `{"level":"version","name":"left-pad","version":"1.0.0"}`,
				func(w http.ResponseWriter, r *http.Request) {
					s.StartRemoteDownload(w, r, "it", "npm-remote", gen.StartRemoteDownloadParams{})
				})
			if a.status != http.StatusAccepted || len(m.rows) != 1 {
				t.Fatalf("the start: %d %v with %d rows, want 202 and one", a.status, a.doc, len(m.rows))
			}
			var ticket limits.Ticket
			if err := json.Unmarshal(m.rows[0].Ticket, &ticket); err != nil {
				t.Fatal(err)
			}
			if ticket.SubjectRef != queueUsers[tc.who] || ticket.Figures != profiles[tc.want] {
				t.Errorf("the ticket of %s holds %v, want the profile %s: %v", ticket.SubjectRef, ticket.Figures, tc.want, profiles[tc.want])
			}
		})
	}
}
