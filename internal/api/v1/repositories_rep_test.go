package v1

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// TestRepositoryRepKeepsTheServerMembers: the representation of a repository carries the members the server adds beside the document,
// whose own MarshalJSON leaves a remote's include and exclude patterns out (remote-curation.md R-CUR-002) and would otherwise be promoted
// to the representation and drop them.
func TestRepositoryRepKeepsTheServerMembers(t *testing.T) {
	for _, class := range []repository.Class{repository.Remote, repository.Local} {
		st := repository.Stored{
			Repository: repository.Repository{Name: qname.Repo{Project: "web", Key: "r"}, Lifecycle: repository.Active},
			Document: repository.Document{Project: "web", Key: "r", Class: class, Format: "npm", Settings: repository.Settings{
				IncludePatterns: []string{}, ExcludePatterns: []string{},
			}},
			Warnings: []repository.Warning{{Code: "member_inactive", Detail: "x"}},
		}
		raw, err := json.Marshal(toRep(oneBase("https://quader.example.com"), st, "", true, true))
		if err != nil {
			t.Fatal(err)
		}
		var m map[string]json.RawMessage
		if err := json.Unmarshal(raw, &m); err != nil {
			t.Fatalf("%s: %v\n%s", class, err, raw)
		}
		for _, k := range []string{"project", "key", "lifecycle", "createdAt", "updatedAt", "lastActivityAt", "warnings"} {
			if _, ok := m[k]; !ok {
				t.Errorf("%s: no member %s in %s", class, k, raw)
			}
		}
		_, patterns := m["includePatterns"]
		if patterns != (class != repository.Remote) {
			t.Errorf("%s: includePatterns present %v in %s", class, patterns, raw)
		}
		if string(m["project"]) != `"web"` {
			t.Errorf("%s: project %s", class, m["project"])
		}
	}
}

// TestR_REPO_062_WhoConfirmedTheTermsIsToldToAnInternalReaderOfTheConfiguration: the member termsConfirmation is for a reader of the
// configuration alone, and it names who confirmed to an internal caller while the account exists (Q-REPO-121420, Q-API-652). The name is
// part of the tag of a read, which it changes without a new revision.
func TestR_REPO_062_WhoConfirmedTheTermsIsToldToAnInternalReaderOfTheConfiguration(t *testing.T) {
	at := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	stored := func(by string) repository.Stored {
		return repository.Stored{Terms: &repository.TermsConfirmation{Preset: "anaconda-main", Version: "2025-07-15", URL: "https://example.com/terms", ConfirmedAt: at, ConfirmedBy: by}}
	}
	tags := map[string]bool{}
	for _, c := range []struct {
		what       string
		st         repository.Stored
		cfg, names bool
		want       string
	}{
		{"an internal reader of the configuration", stored("user:jane"), true, true, `{"confirmedAt":"2026-12-01T09:00:00Z","confirmedBy":"user:jane","preset":"anaconda-main","url":"https://example.com/terms","version":"2025-07-15"}`},
		{"an external reader of the configuration", stored("user:jane"), true, false, `{"confirmedAt":"2026-12-01T09:00:00Z","confirmedBy":null,"preset":"anaconda-main","url":"https://example.com/terms","version":"2025-07-15"}`},
		{"a deleted account", stored(""), true, true, `{"confirmedAt":"2026-12-01T09:00:00Z","confirmedBy":null,"preset":"anaconda-main","url":"https://example.com/terms","version":"2025-07-15"}`},
		{"no reader of the configuration", stored("user:jane"), false, true, `null`},
		{"no confirmation", repository.Stored{}, true, true, `null`},
	} {
		got := termsConfirmation(c.st, c.cfg, c.names)
		raw, err := json.Marshal(got)
		if err != nil || string(raw) != c.want {
			t.Errorf("%s reads %s (%v), want %s", c.what, raw, err, c.want)
		}
		tags[withConfirmer(`"4"`, got)] = true
	}
	if len(tags) != 2 || !tags[`"4"`] {
		t.Errorf("the tags are %v, want one with the name and one without", tags)
	}
}
