package repository

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/observability"
	"github.com/guided-traffic/quader/internal/secrets"
)

// The rotation of a declared account's Secret in the audit trail (R-REPO-077, Q-REPO-495). A replica reads the files of a declared
// account when it builds the repository's client and again at most every 10 s (internal/proxy/upstream, newFileSecret); each value it
// reads goes to the CredentialLedger. The first replica of the cluster that reads a value inserts its keyed fingerprint and records
// repository.upstream_account.credential_changed in the same transaction; every later read of the same value, by any replica and after
// any restart, inserts nothing. The event carries the file and the Secret's name, never the value or its fingerprint.

// The files of a declared account, the values of upstream_account_credential.file.
const (
	AccountFileUsername = "username"
	AccountFilePassword = "password"
)

// credentialRecordTimeout bounds one record: a database that does not answer delays no fetch, and the next read tries again.
const credentialRecordTimeout = 10 * time.Second

// fingerprintKeyColumn holds the key of the fingerprints, sealed by the key ring (R-ARCH-021). The key itself is random and only sealed,
// so a rotation of the ring reseals it and keeps every fingerprint: a new active key writes no event.
var fingerprintKeyColumn = secrets.Register("upstream_account_fingerprint_key", "singleton", "sealed_key")

// fingerprintKeyRow is the row key of the one row of upstream_account_fingerprint_key.
var fingerprintKeyRow = secrets.Row("true")

// FingerprintKeyColumn is the sealed column of the fingerprint key, for the walk of secrets-reencrypt.
func FingerprintKeyColumn() secrets.Column { return fingerprintKeyColumn }

// AccountFile names one file of a declared account: the repository of the project upstream, the file, and the Secret the chart mounts
// it from.
type AccountFile struct {
	RepoID     int64
	Repository Repository
	File       string
	SecretName string
}

type accountFileKey struct {
	repo int64
	file string
}

// CredentialLedger records the values of declared accounts' files the replica reads. It is safe for concurrent use.
type CredentialLedger struct {
	run  meta.Runner
	ring *secrets.KeyRing
	rec  audit.Recorder
	log  *slog.Logger

	mu sync.Mutex
	// recorded is the SHA-256 of the value each file last had in the ledger, as this replica knows it: an unchanged read costs no
	// statement. The replica holds the value itself in memory anyway.
	recorded map[accountFileKey][32]byte
	// pending marks a file whose record is running: reads meanwhile start no second one, and the first read after it brings a newer value.
	pending map[accountFileKey]bool
	key     []byte
	wg      sync.WaitGroup
	// record is Record; a unit test replaces it.
	record func(context.Context, AccountFile, observability.Secret) (bool, error)
}

// NewCredentialLedger returns the ledger of a replica; a nil log discards.
func NewCredentialLedger(run meta.Runner, ring *secrets.KeyRing, rec audit.Recorder, log *slog.Logger) *CredentialLedger {
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	l := &CredentialLedger{
		run: run, ring: ring, rec: rec, log: log,
		recorded: map[accountFileKey][32]byte{}, pending: map[accountFileKey]bool{},
	}
	l.record = l.Record
	return l
}

// Seen takes a value the replica read from a file of a declared account. A value the ledger holds for the file returns at once; another
// one is recorded in the background, so the fetch that read it waits for no statement. A record that fails is logged without the value
// and tried again at the next read.
func (l *CredentialLedger) Seen(f AccountFile, value observability.Secret) {
	k := accountFileKey{f.RepoID, f.File}
	sum := sha256.Sum256([]byte(value.Reveal()))
	l.mu.Lock()
	if last, ok := l.recorded[k]; (ok && last == sum) || l.pending[k] {
		l.mu.Unlock()
		return
	}
	l.pending[k] = true
	l.wg.Add(1)
	l.mu.Unlock()
	go func() {
		defer l.wg.Done()
		ctx, cancel := context.WithTimeout(context.Background(), credentialRecordTimeout)
		defer cancel()
		_, err := l.record(ctx, f, value)
		l.mu.Lock()
		delete(l.pending, k)
		if err == nil {
			l.recorded[k] = sum
		}
		l.mu.Unlock()
		if err != nil {
			l.log.Warn("upstream: the read credential of a declared account could not be recorded in the audit trail; the next read tries again",
				"repo", f.Repository.Name.String(), "file", f.File, "error", err)
		}
	}()
}

// Wait waits for the records Seen started.
func (l *CredentialLedger) Wait() { l.wg.Wait() }

// Record inserts the keyed fingerprint of value for the file and, when no replica had inserted it before, records
// repository.upstream_account.credential_changed in the same transaction. It answers whether this call wrote the event.
func (l *CredentialLedger) Record(ctx context.Context, f AccountFile, value observability.Secret) (bool, error) {
	if f.File != AccountFileUsername && f.File != AccountFilePassword {
		return false, fmt.Errorf("upstream account credential: unknown file %q", f.File)
	}
	var wrote bool
	var key []byte
	err := l.run.InTx(ctx, func(tx meta.Tx) error {
		wrote = false
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		if key, err = l.fingerprintKey(ctx, qs); err != nil {
			return err
		}
		m := hmac.New(sha256.New, key)
		m.Write([]byte(value.Reveal()))
		rows, err := qs.InsertUpstreamAccountCredential(ctx, q.InsertUpstreamAccountCredentialParams{
			RepositoryID: f.RepoID, File: f.File, Fingerprint: m.Sum(nil),
		})
		if err != nil || len(rows) == 0 {
			return err
		}
		raw, err := json.Marshal(credentialChanged{File: f.File, SecretName: f.SecretName, Replaced: rows[0]})
		if err != nil {
			return err
		}
		name := f.Repository.Name.String()
		if err := l.rec.RecordTx(ctx, tx, audit.Event{
			Type: audit.EventRepositoryUpstreamAccountCredentialChanged, Actor: credentialActor, Outcome: audit.Success,
			Subject:    audit.Subject{Kind: "repository", ID: f.Repository.ID, Name: name},
			Repository: name, Project: f.Repository.Name.Project, Details: raw,
		}); err != nil {
			return err
		}
		wrote = true
		return nil
	})
	if err == nil {
		// The key is kept once its transaction committed: a key a rolled-back attempt created is no other replica's.
		l.mu.Lock()
		if l.key == nil {
			l.key = key
		}
		l.mu.Unlock()
	}
	return wrote, err
}

// credentialActor is the actor of the event: the installation's configuration, whose Secret changed (R-AUTHZ-041's system:configuration).
var credentialActor = audit.Actor{Kind: "system", Name: "configuration"}

// credentialChanged is the data of repository.upstream_account.credential_changed: the file whose value is new, the Secret it is mounted
// from, and whether the file had a value in the ledger before (false for the first value Quader read). Never the value or a digest of it.
type credentialChanged struct {
	File       string `json:"file"`
	SecretName string `json:"secretName,omitempty"`
	Replaced   bool   `json:"replaced"`
}

// fingerprintKey returns the key of the fingerprints; the first record of the cluster creates it.
func (l *CredentialLedger) fingerprintKey(ctx context.Context, qs *q.Queries) ([]byte, error) {
	l.mu.Lock()
	key := l.key
	l.mu.Unlock()
	if key != nil {
		return key, nil
	}
	rows, err := qs.UpstreamAccountFingerprintKey(ctx)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		k := make([]byte, sha256.Size)
		if _, err := rand.Read(k); err != nil {
			return nil, err
		}
		sealed, err := l.ring.Seal(fingerprintKeyColumn, fingerprintKeyRow, k)
		if err != nil {
			return nil, err
		}
		if err := qs.InsertUpstreamAccountFingerprintKey(ctx, sealed); err != nil {
			return nil, err
		}
		if rows, err = qs.UpstreamAccountFingerprintKey(ctx); err != nil {
			return nil, err
		}
		if len(rows) == 0 {
			return nil, errors.New("upstream account credential: the fingerprint key was not written")
		}
	}
	key, err = l.ring.Open(fingerprintKeyColumn, fingerprintKeyRow, rows[0])
	if err != nil {
		return nil, fmt.Errorf("opening the fingerprint key of the declared accounts with the key ring: %w", err)
	}
	return key, nil
}

// ResealFingerprintKey seals the fingerprint key under the active key of the ring (R-ARCH-021 rotation step 3): the walk of the task
// secrets-reencrypt over upstream_account_fingerprint_key.sealed_key. The key itself stays, so every fingerprint stays valid.
func ResealFingerprintKey(ctx context.Context, run meta.Runner, ring *secrets.KeyRing) (ResealResult, error) {
	var res ResealResult
	err := run.InTx(ctx, func(tx meta.Tx) error {
		res = ResealResult{}
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		rows, err := qs.UpstreamAccountFingerprintKey(ctx)
		if err != nil || len(rows) == 0 {
			return err
		}
		sealed, changed, err := ring.Reseal(fingerprintKeyColumn, fingerprintKeyRow, rows[0])
		switch {
		case err != nil:
			res.Failed++
		case !changed:
			res.Current++
		default:
			if err := qs.UpdateUpstreamAccountFingerprintKey(ctx, sealed); err != nil {
				return err
			}
			res.Resealed++
		}
		return nil
	})
	return res, err
}
