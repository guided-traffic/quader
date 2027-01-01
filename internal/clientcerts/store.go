package clientcerts

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/cluster"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/observability"
	"github.com/guided-traffic/quader/internal/secrets"
)

// KeyColumn is the sealed column of a certificate's private key (R-ARCH-021). The row key is the name, which never changes, so a
// sealed key copied to another certificate's row does not open.
var KeyColumn = secrets.Register("client_certificates", "name", "private_key")

// Notifier announces a change area in a transaction; *cluster.Changes implements it.
type Notifier interface {
	Notify(tx meta.Tx, area string, version int, payload any) error
}

// Database is what the store reads and writes; *postgres.DB implements it.
type Database interface {
	meta.Runner
	Read(ctx context.Context, fn func(q.DBTX) error) error
}

// Options configure [New].
type Options struct {
	DB      Database
	Ring    *secrets.KeyRing
	Changes Notifier
	Audit   audit.Recorder
}

// Certificate is a stored certificate as the API reads it: never its key.
type Certificate struct {
	Name string
	Facts
	// Hosts are the host patterns the certificate may be presented to (Q-REPO-593), in lower case, in the order given.
	Hosts []string
	// Repositories are the remote repositories that name the certificate, as qualified names in byte order.
	Repositories []string
	CreatedAt    time.Time
}

// Input is a create: the name, the PEM bundle of the chain and its key, and the hosts it may be presented to.
type Input struct {
	Name  string
	PEM   observability.Secret
	Hosts []string
}

// Store reads and writes the certificates. Every write records its event and notifies the change area client_certificates in its
// transaction, so every replica's snapshot follows within the propagation bound of R-ARCH-018.
type Store struct{ o Options }

// New creates the store.
func New(o Options) *Store {
	if o.Audit == nil {
		o.Audit = audit.Nop{}
	}
	return &Store{o: o}
}

func queries(tx meta.Tx) (*q.Queries, error) {
	ptx, ok := postgres.Unwrap(tx)
	if !ok {
		return nil, errors.New("clientcerts: not a PostgreSQL transaction")
	}
	return q.New(ptx), nil
}

// List returns every certificate, by name.
func (s *Store) List(ctx context.Context) ([]Certificate, error) {
	var out []Certificate
	err := s.o.DB.Read(ctx, func(db q.DBTX) (err error) {
		out, err = listOn(ctx, q.New(db), "")
		return err
	})
	return out, err
}

func listOn(ctx context.Context, qs *q.Queries, name string) ([]Certificate, error) {
	rows, err := qs.ListClientCertificates(ctx, name)
	if err != nil {
		return nil, err
	}
	out := make([]Certificate, 0, len(rows))
	for _, r := range rows {
		repos := r.Repositories
		if repos == nil {
			repos = []string{}
		}
		out = append(out, Certificate{
			Name: r.Name, Hosts: r.Hosts, Repositories: repos, CreatedAt: r.CreatedAt.Time.UTC(),
			Facts: Facts{
				Subject: r.Subject, Issuer: r.Issuer, NotBefore: r.NotBefore.Time.UTC(), NotAfter: r.NotAfter.Time.UTC(),
				Fingerprint: r.Sha256Fingerprint,
			},
		})
	}
	return out, nil
}

// CreateTx stores a new certificate in the caller's transaction (the idempotent create of R-API-014): the bundle is parsed, the key
// sealed under the name, the hosts kept in lower case. A name a certificate has is the 409 already_exists.
func (s *Store) CreateTx(ctx context.Context, tx meta.Tx, actor audit.Actor, in Input) (Certificate, error) {
	if err := validateName(in.Name); err != nil {
		return Certificate{}, err
	}
	hosts, err := checkHosts(in.Hosts)
	if err != nil {
		return Certificate{}, err
	}
	b, err := ParseBundle([]byte(in.PEM.Reveal()), "/pem/value")
	if err != nil {
		return Certificate{}, err
	}
	if s.o.Ring == nil {
		return Certificate{}, errs.E(errs.Unavailable, errs.CodeUnavailable, "The key ring is not available on this replica; retry on another one.",
			errs.WithRetryAfter(time.Second))
	}
	sealed, err := s.o.Ring.Seal(KeyColumn, secrets.Row(in.Name), b.KeyPEM)
	if err != nil {
		return Certificate{}, fmt.Errorf("clientcerts: seal the key of %s: %w", in.Name, err)
	}
	qs, err := queries(tx)
	if err != nil {
		return Certificate{}, err
	}
	n, err := qs.InsertClientCertificate(ctx, q.InsertClientCertificateParams{
		Name: in.Name, CertificatePem: string(b.ChainPEM), PrivateKey: sealed, Subject: b.Leaf.Subject, Issuer: b.Leaf.Issuer,
		NotBefore: ts(b.Leaf.NotBefore), NotAfter: ts(b.Leaf.NotAfter), Sha256Fingerprint: b.Leaf.Fingerprint, Hosts: hosts, Actor: actor.ID,
	})
	if err != nil {
		return Certificate{}, err
	}
	if n == 0 {
		return Certificate{}, errs.E(errs.Conflict, errs.CodeAlreadyExists,
			fmt.Sprintf("A client certificate named %q exists; choose another name, or delete that certificate first.", in.Name))
	}
	if err := s.changed(ctx, tx, actor, audit.EventClientCertificateCreated, in.Name, map[string]any{"fingerprint": b.Leaf.Fingerprint, "hosts": hosts}); err != nil {
		return Certificate{}, err
	}
	created, err := listOn(ctx, qs, in.Name)
	if err != nil {
		return Certificate{}, err
	}
	if len(created) == 0 {
		return Certificate{}, notFound(in.Name)
	}
	return created[0], nil
}

// Delete removes a certificate. One a remote repository names is the 409 certificate_in_use, which names them: the row is locked
// first, so a repository write that names it either committed before (and is listed) or waits for the delete and then finds no
// certificate of the name (422 unknown_reference).
func (s *Store) Delete(ctx context.Context, actor audit.Actor, name string) error {
	return s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		rows, err := postgres.TakeRows(ctx, postgres.ChangeWait(postgres.WaitedForClientCertificate, "The client certificate is being changed, or a repository that names it is being saved"), func() ([]string, error) {
			return qs.ClientCertificateForUpdate(ctx, name)
		})
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			return notFound(name)
		}
		repos, err := qs.ClientCertificateReferences(ctx, name)
		if err != nil {
			return err
		}
		if len(repos) > 0 {
			return errs.E(errs.Conflict, errs.CodeCertificateInUse,
				fmt.Sprintf("The client certificate %q is named by %d remote repositories; choose another certificate in their settings first.", name, len(repos)),
				errs.WithExtension("repositories", repos))
		}
		if _, err := qs.DeleteClientCertificate(ctx, name); err != nil {
			return err
		}
		return s.changed(ctx, tx, actor, audit.EventClientCertificateDeleted, name, nil)
	})
}

// changed records the event of a write with the name and the further data, and notifies the change area, in the write's transaction.
func (s *Store) changed(ctx context.Context, tx meta.Tx, actor audit.Actor, event, name string, more map[string]any) error {
	if s.o.Changes != nil {
		if err := s.o.Changes.Notify(tx, cluster.AreaClientCertificates, 1, map[string]string{"name": name}); err != nil {
			return err
		}
	}
	data := map[string]any{"name": name}
	maps.Copy(data, more)
	raw, err := json.Marshal(data)
	if err != nil {
		return err
	}
	return s.o.Audit.RecordTx(ctx, tx, audit.Event{
		Type: event, Outcome: audit.Success, Actor: actor, Subject: audit.Subject{Kind: "client_certificate", Name: name}, Details: raw,
	})
}

func notFound(name string) error {
	return errs.E(errs.NotFound, errs.CodeNotFound, fmt.Sprintf("No client certificate is named %q.", name))
}

// ts is the text form of a time the query casts to timestamptz.
func ts(t time.Time) string { return t.UTC().Format(time.RFC3339Nano) }
