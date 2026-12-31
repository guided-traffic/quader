package app

import (
	"context"
	"fmt"
	"net/http"
	"slices"

	"github.com/guided-traffic/quader/internal/agent"
	v1 "github.com/guided-traffic/quader/internal/api/v1"
	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/auth/oidc"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/blob/scrub"
	"github.com/guided-traffic/quader/internal/clientcerts"
	"github.com/guided-traffic/quader/internal/cluster"
	"github.com/guided-traffic/quader/internal/cluster/kv"
	"github.com/guided-traffic/quader/internal/filelinks"
	conandata "github.com/guided-traffic/quader/internal/formatdata/conan"
	mavendata "github.com/guided-traffic/quader/internal/formatdata/maven"
	ocidata "github.com/guided-traffic/quader/internal/formatdata/oci"
	ollamadata "github.com/guided-traffic/quader/internal/formatdata/ollama"
	terraformdata "github.com/guided-traffic/quader/internal/formatdata/terraform"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/listq"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/outboundproxies"
	"github.com/guided-traffic/quader/internal/repokeys"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/secrets"
	signingkey "github.com/guided-traffic/quader/internal/signing/key"
	"github.com/guided-traffic/quader/internal/vuln"
)

// The wiring of the API conventions (WP1.6): the start-up canary of the key ring
// (R-ARCH-021), the cluster-wide rate limits and the CORS and header stage that
// form the chain's stage 7 (R-API-016, R-API-017, R-API-018), and the services
// of the system operations (jobs, tasks, key-ring status).

// wireLimits is the limits area: the replica's cluster limiter set (R-ARCH-034)
// with the live-replica count its fallback divides by, and the two limiters of
// R-AUTH-038: the counter auth.credential_failures in the count-only form (burst
// = auth.rate_limit.failures_per_address in a one-minute window), which the
// authentication stage takes, and auth.flow_starts in the take form (burst =
// auth.rate_limit.starts_per_address per minute), which the login's start route
// and local login take, and auth.token_revocations and auth.flow_callbacks at the
// same rate for the revocation by value and the login's callback. Only a replica
// with a client listener has it.
func (a *App) wireLimits(ctx context.Context, in infra, dla downloadLimitsArea) (limitsArea, error) {
	count := &replicaCount{a: a}
	if err := a.startComponent(ctx, count); err != nil {
		return limitsArea{}, err
	}
	if dla.share != nil { // the download limits divide by the same n while Valkey is unavailable (R-LIM-019)
		get := count.Get
		dla.share.Store(&get)
	}
	ls, err := kv.NewLimiterSet(kv.LimiterOptions{Valkey: in.vk, Registry: a.tele.metrics.Registry(), LiveReplicas: count.Get})
	if err != nil {
		return limitsArea{}, err
	}
	if dla.engine != nil { // quader_ratelimit_fallback{limiter="limits"} (R-LIM-030)
		ls.AddFallback("limits", dla.engine.Fallback)
	}
	n := a.cfg.Auth.RateLimit.FailuresPerAddress
	s := a.cfg.Auth.RateLimit.StartsPerAddress
	d := a.cfg.Auth.RateLimit.DeviceCodeFailures
	ciAddress, ciSubject := ciLimiters(ls, a.ciRateLimit())
	dl := a.cfg.Bastions.Downloads
	return limitsArea{
		set: ls, replicas: count, ciAddress: ciAddress, ciSubject: ciSubject,
		bastionEvents: ls.NewLimiter(LimiterBastionDownloadEvents, kv.ScopeCluster, dl.LimiterRate(), dl.LimiterBurst()),
		failures:      ls.NewLimiter("auth.credential_failures", kv.ScopeCluster, float64(n)/60, n),
		flowStarts:    ls.NewLimiter("auth.flow_starts", kv.ScopeCluster, float64(s)/60, s),
		// the revocation by value counts at the same rate in a bucket of its own, so it never spends the sign-in's (R-AUTH-038)
		tokenRevocations: ls.NewLimiter("auth.token_revocations", kv.ScopeCluster, float64(s)/60, s),
		// the login's callback counts in a bucket of its own, so it never spends the count its start took (R-AUTH-038)
		flowCallbacks: ls.NewLimiter("auth.flow_callbacks", kv.ScopeCluster, float64(s)/60, s),
		// wrong user codes of the device grant per user, in a window of auth.cli_login.ttl (R-AUTH-036, R-AUTH-038)
		deviceCodes: ls.NewLimiter("auth.device_code_failures", kv.ScopeCluster,
			float64(d)/a.cfg.Auth.CLILogin.TTL.Seconds(), d),
		upstreamTests: ls.NewLimiter(v1.LimiterUpstreamTests, kv.ScopeCluster,
			float64(v1.UpstreamTestsPerHour)/3600, v1.UpstreamTestsBurst),
	}, nil
}

// wireAPI is the api area: the CORS and header stage, the request limits, the bound of a synchronous handler and the compression of
// its answer, which form the chain's stage 7 (R-API-016, R-API-017, R-API-018).
func (a *App) wireAPI(_ context.Context, lim limitsArea, az authzArea, dl downloadLimitsArea, fh formatHostArea) (apiArea, error) {
	if err := requireInputs(AreaAPI, given("limiter set", lim.set), given("authorizer", az.engine)); err != nil {
		return apiArea{}, err
	}
	cfg := a.cfg.API
	access := newManagedAccess(az.engine)
	// A question, not an operation: a request of a caller without the capability
	// is not a refusal and records no authz.denied (R-AUTHZ-029). It runs in a
	// chain stage before the shared step, so it asks the decision point on an
	// index of its own; the operation's decisions use the step's (Q-API-158).
	isAdmin := func(r *http.Request) bool {
		ok, err := v1.Holds(r.Context(), access, string(authz.ContentBypass))
		return err == nil && ok
	}
	// The installed index, as an interface that is nil while there is none.
	levels := func() v1.LevelReader {
		idx := az.engine.Index()
		if idx == nil {
			return nil // a nil *authz.Index in the interface would not be nil
		}
		return idx
	}
	// The dispatcher says which route is a step of an upload (R-LIM-005); a role without it serves no package protocol.
	var uploadStep func(*http.Request) bool
	if fh.disp != nil {
		uploadStep = fh.disp.UploadStepRoute
	}
	limit, err := v1.NewRateLimit(v1.RateLimitOptions{
		Config: cfg.RateLimits, Limiters: lim.set, IsAdmin: isAdmin, Registry: a.tele.metrics.Registry(),
		Challenged: v1.ChallengedByLevels(levels, v1.MatrixFormat), Limits: dl.engine, IsAdministrator: a.isAdministrator(az),
		Repo: a.limitsRepo, UploadStep: uploadStep,
	})
	if err != nil {
		return apiArea{}, err
	}
	doc, err := a.apiDocument()
	if err != nil {
		return apiArea{}, err
	}
	edge := v1.EdgeStage(v1.CORS(cfg.CORS.AllowedOrigins), limit, a.uiBuild())
	// Inside the limits, next to the router: the bound of a synchronous handler and the compression of its answer (R-API-017).
	answer := v1.AnswerStage(doc, cfg.HandlerTimeout)
	assistant, err := a.agentServices(lim.set)
	if err != nil {
		return apiArea{}, err
	}
	return apiArea{
		rateLimit: func(next http.Handler) http.Handler { return edge(answer(next)) },
		preflight: v1.Preflight(cfg.CORS.AllowedOrigins),
		agent:     assistant,
	}, nil
}

// wireKeyRing is the keyring area: the start-up canary of R-ARCH-021. It refuses to start
// when sealed rows reference a key ID the ring lacks ("key ring does not match
// database: missing key <id>"), seeds the canary of every key ID of the ring
// that has none, and refuses to start when the ring cannot open the canary of a
// key ID it holds (the same ID with other key material).
func (a *App) wireKeyRing(ctx context.Context, in infra) (keyRingArea, error) {
	if err := a.verifyKeyRingCanaries(ctx, in.db, in.ring); err != nil {
		return keyRingArea{}, err
	}
	a.reseal.set(resealDeps{db: in.db, ring: in.ring})
	return keyRingArea{}, nil
}

func (a *App) verifyKeyRingCanaries(ctx context.Context, db *postgres.DB, ring *secrets.KeyRing) error {
	st, err := ring.StatusWithCounts(ctx, listq.SealedCounter{DB: db.Main()})
	if err != nil {
		return fmt.Errorf("key ring: %w", err)
	}
	var referenced []string
	for _, k := range st.Keys {
		if k.SealedValues != nil && *k.SealedValues > 0 {
			referenced = append(referenced, k.KeyID)
		}
	}
	if err := ring.RequireKeys("database", referenced); err != nil {
		return err
	}
	return db.InTx(ctx, func(tx meta.Tx) error {
		ptx, ok := postgres.Unwrap(tx)
		if !ok {
			return fmt.Errorf("key ring canary: not a PostgreSQL transaction")
		}
		qs := q.New(ptx)
		rows, err := qs.ListSecretKeyCanaries(ctx)
		if err != nil {
			return err
		}
		have := map[string]string{}
		for _, r := range rows {
			have[r.KeyID] = r.Ciphertext
		}
		for _, id := range ring.KeyIDs() {
			if sealed, ok := have[id]; ok {
				if err := ring.CheckCanary(id, sealed); err != nil {
					return fmt.Errorf("key ring does not match database: %w", err)
				}
				continue
			}
			sealed, err := ring.SealCanary(id)
			if err != nil {
				return err
			}
			if err := qs.InsertSecretKeyCanary(ctx, q.InsertSecretKeyCanaryParams{KeyID: id, Ciphertext: sealed}); err != nil {
				return err
			}
		}
		// The time the active key became active is the first start of a replica that held it as active (R-API-049).
		if active := ring.ActiveKeyID(); active != "" {
			return qs.MarkSecretKeyActivated(ctx, active)
		}
		return nil
	})
}

// auditRecorder returns the audit recorder built at step 4, or a discarding one
// in a shell without infrastructure.
func (a *App) auditRecorder() audit.Recorder {
	if rec := part[infra](a.parts).rec; rec != nil {
		return rec
	}
	return audit.Nop{}
}

// apiServices builds the services of the system operations for the handlers of
// every endpoint of this replica.
func (a *App) apiServices() v1.Services {
	svc := v1.Services{
		Config: a.cfg.API, Maintenance: a.cfg.Maintenance, Paging: part[keysArea](a.parts).paging, KeyRing: part[keysArea](a.parts).ring, Audit: a.auditRecorder(),
		TaskArgs: map[string]func() any{
			"gc":      func() any { return &blob.GCJobArgs{} },
			"gc-full": func() any { return &blob.GCJobArgs{} },
			// The scrub takes {"connection": "<id>"} (R-STOR-027).
			TaskScrub: func() any { return &scrub.Args{} },
			// {"dryRun", "resume", "minAge", "connection"}; a minAge not above twice commit_deadline answers 422 (R-STOR-026)
			blob.SweepTask: func() any { return blob.NewSweepJobArgs(a.cfg.Storage) },
			// {"dryRun": true} counts what oci-sweep would mark and remove (formats/oci.md R-OCI-018, R-OCI-019).
			ocidata.SweepJobKind: func() any { return &ocidata.SweepArgs{} },
			// {"dryRun": true} counts what maven-sweep would remove (formats/maven.md R-MVN-009).
			mavendata.SweepJobKind: func() any { return &mavendata.SweepArgs{} },
			// {"dryRun": true} counts what conan-sweep would remove (formats/conan.md R-CONAN-014).
			conandata.SweepJobKind: func() any { return &conandata.SweepArgs{} },
			// {"dryRun": true} counts what ollama-sweep would remove (formats/ollama.md R-OLL-020).
			ollamadata.SweepJobKind: func() any { return &ollamadata.SweepArgs{} },
			// The manual run of the OSV sync takes {"acceptShrink": true} (R-VULN-004).
			vuln.TaskSyncOSV:     func() any { return &vuln.SyncArgs{} },
			vuln.TaskSyncOSVFull: func() any { return &vuln.SyncArgs{} },
		},
	}
	db := a.database()
	if db == nil {
		return svc
	}
	svc.Store = db
	svc.Sealed = listq.SealedCounter{DB: db.Main()}
	svc.Rings = ringSource{a: a}
	svc.Migrations = migrationReport{db: db}
	if reg, err := a.jobRegistry(); err == nil {
		svc.Jobs = reg
	}
	if queue := a.Queue(); queue != nil {
		svc.Queue = queue
	}
	return svc
}

// ringSource reads the key rings of the replicas from the registry (R-OPS-003).
type ringSource struct{ a *App }

func (s ringSource) Rings(ctx context.Context) ([]secrets.ReplicaRing, error) {
	var infos []cluster.ReplicaInfo
	err := s.a.database().Read(ctx, func(c q.DBTX) (err error) {
		infos, err = cluster.ListReplicas(ctx, c, s.a.cfg.System)
		return err
	})
	if err != nil {
		return nil, err
	}
	out := make([]secrets.ReplicaRing, 0, len(infos))
	for _, i := range infos {
		role := ""
		if len(i.Roles) > 0 {
			role = i.Roles[0]
		}
		out = append(out, secrets.ReplicaRing{Name: i.Name, Role: role, Lost: i.Lost, ActiveKeyID: i.ActiveSecretKeyID, KeyIDs: i.SecretKeyIDs})
	}
	return out, nil
}

// resealDeps are what the task secrets-reencrypt needs: the database and the ring
// whose active key the values are sealed under. The key-ring area sets them.
type resealDeps struct {
	db   *postgres.DB
	ring *secrets.KeyRing
}

// registerSecretsReencrypt registers the manual-only task secrets-reencrypt
// (R-ARCH-021, R-OPS-019): no schedule, and the trigger refuses it while the key
// rings of the live replicas are incompatible (internal/api/v1). The job reseals
// every value of the sealed-column registry that is not under the active key. The
// sealed columns are the repository secrets, the private keys of the Debian and the Terraform signing keys and of the Ollama remotes, the uploaded keys of the signing identity, the links to
// stored files (storage.md R-STOR-112), the keys of the break-glass password fingerprints (Q-AUTH-610) and of the declared accounts'
// fingerprints (Q-REPO-495), the passwords of the named outbound proxies (R-REPO-037), the keys of the client certificates (R-REPO-034), and the storage keys with the open upload sessions' data keys (wire_storage_keys.go): the job walks each in batches
// of one transaction each and fails when a value could not be opened (a key the
// ring lacks, a moved or damaged value); a column registered later without a walk
// of its own fails the job permanently and names it. The handler finds the
// database and the ring through a late value, because the registry is built before
// the key-ring area is wired.
func (a *App) registerSecretsReencrypt(r *jobs.Registry) {
	r.RegisterKind(v1.KindSecretsReencrypt, jobs.KindSpec{
		Queue: "maintenance", DedupMode: jobs.Exclusive, MaxAttempts: 3,
		Handler: a.reseal.handler("key ring", func(ctx context.Context, d resealDeps, run *jobs.Run) error {
			for _, col := range secrets.Columns() {
				if c := col.String(); c != repository.RepositorySecrets.String() && c != repokeys.SealedColumn.String() &&
					c != terraformdata.SigningKeys.String() && c != ollamadata.RemoteKeys.String() && c != signingkey.Column().String() &&
					c != filelinks.SealedColumn().String() && c != oidc.FingerprintKeyColumn().String() &&
					c != repository.FingerprintKeyColumn().String() && c != outboundproxies.PasswordColumn.String() &&
					c != clientcerts.KeyColumn.String() && c != agent.KeyColumn.String() &&
					!slices.Contains(storageKeyColumns(), c) {
					return jobs.Permanent(fmt.Errorf("re-encryption of %s is not implemented yet", col))
				}
			}
			res, err := repository.ResealSecrets(ctx, d.db, d.ring, 0)
			if err != nil {
				return err
			}
			keys, err := repokeys.Reseal(ctx, d.db, d.ring, 0)
			if err != nil {
				return err
			}
			res.Resealed += keys.Resealed
			res.Current += keys.Current
			res.Failed += keys.Failed
			// The signing keys of the Terraform repositories (formats/terraform.md R-TF-008).
			tfKeys, err := terraformdata.ResealSigningKeys(ctx, d.db, d.ring, 0)
			if err != nil {
				return err
			}
			res.Resealed += tfKeys.Resealed
			res.Current += tfKeys.Current
			res.Failed += tfKeys.Failed
			// The own keys of the Ollama remotes (formats/ollama.md R-OLL-011).
			olKeys, err := ollamadata.ResealRemoteKeys(ctx, d.db, d.ring, 0)
			if err != nil {
				return err
			}
			res.Resealed += olKeys.Resealed
			res.Current += olKeys.Current
			res.Failed += olKeys.Failed
			// The signing identity's uploaded keys (signatures.md R-SIG-047).
			ident, err := signingkey.Reseal(ctx, d.db, d.ring, 0)
			if err != nil {
				return err
			}
			res.Resealed += ident.Resealed
			res.Current += ident.Current
			res.Failed += ident.Failed
			// The live links to stored files (storage.md R-STOR-112, Q-STOR-535).
			links, err := filelinks.Reseal(ctx, d.db, d.ring, 0)
			if err != nil {
				return err
			}
			res.Resealed += links.Resealed
			res.Current += links.Current
			res.Failed += links.Failed
			// The key of the break-glass password fingerprints (identity-and-authentication.md Q-AUTH-610).
			fpKey, err := oidc.ResealFingerprintKey(ctx, d.db, d.ring)
			if err != nil {
				return err
			}
			res.Resealed += fpKey.Resealed
			res.Current += fpKey.Current
			res.Failed += fpKey.Failed
			// The key of the declared accounts' fingerprints (repositories-and-proxy.md Q-REPO-495).
			fp, err := repository.ResealFingerprintKey(ctx, d.db, d.ring)
			if err != nil {
				return err
			}
			res.Resealed += fp.Resealed
			res.Current += fp.Current
			res.Failed += fp.Failed
			// The passwords of the named outbound proxies (repositories-and-proxy.md R-REPO-037).
			proxies, err := outboundproxies.Reseal(ctx, d.db, d.ring, 0)
			if err != nil {
				return err
			}
			res.Resealed += proxies.Resealed
			res.Current += proxies.Current
			res.Failed += proxies.Failed
			// The private keys of the named client certificates (repositories-and-proxy.md R-REPO-034).
			certs, err := clientcerts.Reseal(ctx, d.db, d.ring, 0)
			if err != nil {
				return err
			}
			res.Resealed += certs.Resealed
			res.Current += certs.Current
			res.Failed += certs.Failed
			// The key of the assistant's model endpoint (agent.md R-AGENT-001).
			agentKey, err := agent.Reseal(ctx, d.db, d.ring)
			if err != nil {
				return err
			}
			res.Resealed += agentKey.Resealed
			res.Current += agentKey.Current
			res.Failed += agentKey.Failed
			// The storage keys and the open sessions' data keys (storage.md R-STOR-084 step 3).
			skeys, err := resealStorageKeys(ctx, d)
			if err != nil {
				return err
			}
			res.Resealed += skeys.Resealed
			res.Current += skeys.Current
			res.Failed += skeys.Failed
			if skeys.Resealed > 0 {
				a.log.Info("storage keys were resealed under the active root key; export the storage keys again (quader admin storage keys export): an older export opens only with the root keys it names",
					"resealed", skeys.Resealed)
			}
			if err := run.SetResult(reencryptResult(len(secrets.Columns()), res.Resealed, res.Current, res.Failed, skeys.Resealed)); err != nil {
				return err
			}
			if res.Failed > 0 {
				return jobs.Permanent(fmt.Errorf("%d sealed values could not be opened with the ring of this replica and were left as they are", res.Failed))
			}
			return nil
		}),
	})
	r.RegisterTask(v1.KindSecretsReencrypt, jobs.TaskSpec{ManualOnly: true})
}

// reencryptResult is the result of secrets-reencrypt. storageKeysResealed is set when storage keys moved to the active root
// key, the operator's cue to export them again (step 5 of R-STOR-084): an older export opens only with the root keys it names.
func reencryptResult(columns int, resealed, current, failed, storageResealed int64) map[string]int64 {
	out := map[string]int64{"columns": int64(columns), "resealed": resealed, "current": current, "failed": failed}
	if storageResealed > 0 {
		out["storageKeysResealed"] = storageResealed
	}
	return out
}
