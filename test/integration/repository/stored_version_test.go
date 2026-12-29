//go:build integration

package repository

import (
	"context"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/repository"
)

// TestR_REPO_033_TheVersionIsReadWithTheSecrets: SecretStore.Secrets answers the configuration version that Repository.Version carries
// together with the secrets of that version, after a creation, after another value and once a deletion began; a repository without a
// secret has its version and no row, an unknown id is not found. A run on a replica that has not taken a change reads the stored row with
// repository.ReadStored (Q-REPO-8400). Integration tier: PostgreSQL, two replicas in process, five writes of a few hundred bytes.
func TestR_REPO_033_TheVersionIsReadWithTheSecrets(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	r := e.newRemoteReplica("writer", writeKeyring(t, "k1", "k1"))
	late := e.newReplica("late", replicaOpts{poll: time.Hour}) // takes a change only when it is asked to
	store := repository.NewSecretStore(late.db)

	// secret reads the version and the one secret's plaintext, "" for none.
	secret := func(id int64) (int64, string) {
		t.Helper()
		version, rows, err := store.Secrets(ctx, id)
		if err != nil || len(rows) > 1 {
			t.Fatalf("%d rows, %v", len(rows), err)
		}
		if len(rows) == 0 {
			return version, ""
		}
		v, err := repository.OpenSecret(r.ring, id, rows[0].Field, rows[0].Sealed)
		if err != nil {
			t.Fatal(err)
		}
		return version, v.Reveal()
	}
	want := func(step string, id int64, repo repository.Repository, value string) {
		t.Helper()
		if version, got := secret(id); version != repo.Version || got != value {
			t.Fatalf("%s: version %d with %q, want %d with %q", step, version, got, repo.Version, value)
		}
	}

	created := r.create(t, "npm-versioned", `{"url":"https://registry.example.org/","authMode":"bearer","password":{"value":"first-value"}}`)
	id := r.repoID(t, e, "npm-versioned")
	want("created", id, created.Repository, "first-value")
	held, err := late.reader.ByID(ctx, id)
	if err != nil || held.Version != created.Repository.Version {
		t.Fatalf("the late replica reads %d, %v", held.Version, err)
	}

	changed, err := r.svc.Patch(ctx, caller, qr("npm-versioned"), repository.MatchAny(), mergePatch(`{"remote":{"password":{"value":"second-value"}}}`))
	if err != nil {
		t.Fatal(err)
	}
	if changed.Repository.Version <= created.Repository.Version {
		t.Fatalf("another value left the version at %d", changed.Repository.Version)
	}
	want("changed", id, changed.Repository, "second-value")

	if again, err := late.reader.ByID(ctx, id); err != nil || again.Version != held.Version {
		t.Fatalf("the late replica took the change unasked: %d, %v", again.Version, err)
	}
	if stored, err := repository.ReadStored(ctx, late.reader, id, held.Version); err != nil || stored.Version != changed.Repository.Version {
		t.Fatalf("the stored row is of version %d, %v; want %d", stored.Version, err, changed.Repository.Version)
	}

	if _, err := r.replica.svc.Delete(ctx, caller, qr("npm-versioned"), false); err != nil {
		t.Fatal(err)
	}
	if version, _ := secret(id); version <= changed.Repository.Version {
		t.Fatalf("the start of the deletion left the version at %d", version)
	}
	if stored, err := repository.ReadStored(ctx, late.reader, id, changed.Repository.Version); err != nil || stored.Lifecycle != repository.Deleting {
		t.Fatalf("the stored row is %q, %v; want %q", stored.Lifecycle, err, repository.Deleting)
	}

	plain := r.create(t, "npm-plain", `{"url":"https://registry.example.org/"}`)
	want("without a secret", r.repoID(t, e, "npm-plain"), plain.Repository, "")
	if _, _, err := store.Secrets(ctx, id+1_000_000); errs.KindOf(err) != errs.NotFound {
		t.Fatalf("an unknown id: %v", err)
	}
}
