# End-to-end tests on the dev cluster

The suite proves the exit criteria of M0 that need Kubernetes: E0.3, E0.4 (chart part), E0.6, E0.7,
E0.11, E0.12 (dev-profile parts), E0.13, E0.14, E0.15 and E0.16 of the [roadmap](../coverage/roadmap.md), and the
end-to-end criteria of the access core of M1: E1.1, E1.8, E1.11 (the API part and the browser journeys), E1.13 and E1.14, and of
npm in M2: E2.1 to E2.12 and E2.11's drain and failovers under npm load, and of the vulnerability scanning in M4b: E4b.1's drain, E4b.4 to E4b.6 and E4b.8
([the vulnerability tests](#the-vulnerability-tests)), and of the remote full mirror in phase 6b: E6b.6 ([the mirror tests](#the-mirror-tests)). The Debian (APT) registry of phase T-17 has its own set with the real APT of four images ([the Debian tests](#the-debian-tests)). It runs
the real release image on the [dev profile](local-profile.md), over TLS on every connection, and injects the failures of
[R-HA-051 and R-HA-052](../spec/ha-and-helm.md). This is work package WP0.11 (and its TLS part, WP0.12); the M1 tests are
[described below](#m1-tests), the npm tests [further down](#the-npm-tests), and WP2.8's harness, which runs the drain and the
failovers under npm load, in [Drain and failover under npm load](#drain-and-failover-under-npm-load).

## What has to be in your head first

- **The release image is what is tested.** The tests start nothing test-only inside the replicas. The
  one thing the release image needed for E0.14 is a diagnostic job kind (below).
- **M0 has no API that writes a change or enqueues a job.** A *driver* pod does what a serving replica would
  do, with the same packages and the same configuration: it writes a change through `internal/cluster`
  and enqueues a job through `internal/jobs`. The workers of the release run the jobs.
- **A failed request is counted by the client.** k6 runs at 100 requests/s through the Ingress, and every
  response becomes a line the Go test parses. Nothing is inferred from server metrics.
- **The harness's own stop is not a failure.** The tests end k6 with SIGINT, which cancels the requests in flight at
  that moment (measured: one run in four at 100 requests/s, k6 error text `context canceled`; it caused the single
  `status 0` of a CI run of E0.11). `parseK6` sets aside exactly those: status 0, text `context canceled`, started in
  the last two seconds of the run, and reports their number in the log line. A connection error, a reset or any other
  status 0 stays a failure, wherever it happens. A request without a response is logged as `<code>:<text>` in the
  replica column.
- **The M1 tests start from a fresh installation's own tools.** The administrator they seed with is made the way
  [identity.md](identity.md#bootstrap-commands) says (`quader admin service-account create --admin`, `quader admin token
  create` through `kubectl exec` into a worker pod); everything else is the management API. They run in the `scatter`
  profile (three `api` and three `packages` replicas, every request to another one) and `TestMain` returns the cluster to the default profile at
  the end.
- **Every repository of the suite is in the project `e2e`** (`e2eProject` in [m1_env_test.go](../../test/e2e/m1_env_test.go)).
  `adminAPI` creates the project once per run (`POST /api/v1/projects`, 409 is fine), so a repository is created with
  `POST /api/v1/projects/e2e/repositories`, addressed as `/api/<format>/e2e/<key>/` and `/files/e2e/<key>/`, and named in
  instance-wide policies, exposure rules, findings filters and authorization checks by its qualified name `e2e/<key>`
  (`qn`, `ensurePolicy` qualifies bare keys). The partner project tests below use projects of their own. The upgrade tests
  build their fixtures (`buildUpgradeFixture`) on the release the upgrade starts from, which has projects (every release
  named Quader has them).
- **A failing test here is a finding.** When a criterion fails because of the product, the test stays red
  and [Findings of the suite](#findings-of-the-suite) says what was measured. No threshold is moved to make it pass.

## Layout

```
deploy/dev/e2e.sh           what `make e2e` calls: builds the driver, starts its pod, runs go test
deploy/dev/drain.sh         E0.14 as a script (`make dev-drain`), the drain alone for the test, and with `--also valkey|postgres|pooler` the drain of variants B, C and D (below)
deploy/dev/pg-kill.sh       force-delete the PostgreSQL primary, wait for the recovery
deploy/dev/pg-stop.sh       stop PostgreSQL for a time by fencing the CloudNativePG cluster
deploy/dev/sentinel-scale.sh  scale the Valkey Sentinels to a number with the operator stopped (TestHAFaults_ValkeySentinelQuorumLoss); valkey-start.sh ends it
deploy/dev/valkey-slow.sh   repeat a CLIENT PAUSE on the Valkey primary for a time (TestHAFaults_ValkeySlow)
deploy/dev/valkey-credential.sh  break|fix: change the default user's password on the Valkey pods (TestHAFaults_ValkeyCredentialMismatch)
deploy/dev/valkey-stop.sh   stop Valkey and the Sentinels until valkey-start.sh (the M1 tests hold the outage themselves)
deploy/dev/s3-stop.sh       scale the object store to 0 until s3-start.sh (its objects stay on the volume); s3-outage.sh is stop, sleep, start (TestHASuite_ObjectStoreOutage)
deploy/dev/valkey-cli.sh    valkey-cli against the current primary (FLUSHALL of E1.11, CLIENT PAUSE of E1.8)
deploy/dev/bastion.sh       the e2e Bastions of R-BAS-049 and the one of the set oci (R-BAS-060): infra [oci], install <volume|bucket|oci>, status, down (the Bastion tests and the Bastion case of the set oci, below)
deploy/dev/bastion*.yaml    their manifests and chart values; values-bastion.yaml is the main installation's `bastion` profile and, after values-scatter.yaml, its profile `oci`
deploy/dev/oci-bastion.yaml, oci-bastion-chart.yaml  the edge certificate and the chart values of the Bastion of the set oci (one replica, the volume backend on an emptyDir)
deploy/dev/restore-ns.sh    the second installation of the restore drill (namespace quader-restore): infra, install <backup id>, serve, down; restore-ns.yaml and values-restore.yaml are its manifests and chart values, values-restore-vuln.yaml the overlay of `QUADER_RESTORE_PROFILE=vuln` (the backup tests and the vulnerability tests, below)
deploy/dev/pitr.sh, pitr.yaml, pitr-restore.yaml  the platform layer of R-HA-023 and the new cluster of the point-in-time drill (QUADER_PITR=1, below)
deploy/dev/values-backup.yaml  the profile `backup`: garbage collection without a grace period (QUADER_PROFILE=backup)
deploy/dev/gateway.yaml, values-edge.yaml  the profile `edge`: the Gateway `shared` of Envoy Gateway with its policies, and the chart values for the HTTPRoute and the 6 GiB transfers (QUADER_PROFILE=edge)
deploy/dev/values-alerts.yaml  the profile `alerts`: the ServiceMonitor and the PrometheusRule of the chart, read by the Prometheus up.sh installs (QUADER_PROFILE=alerts)
test/e2e/                   the Go tests, build tag `e2e`, package e2e
  env_test.go               kubectl, the API-server proxy to :8081, the driver and k6 helpers
  e03_cluster_test.go       E0.3, E0.7 (Pod Security, NetworkPolicy enforcement)
  e03_roles_test.go         E6a.5: the roles' Deployments, Services, path split, access logs and 404s (TestE03Roles)
  e04_migration_test.go     E0.4 chart part
  e06_lease_test.go         E0.6, P-13 and P-14 with Valkey
  e12_valkey_test.go        E0.12
  e13_failover_test.go      E0.13
  e14_drain_test.go         E0.14
  e14_drain_roles_test.go   E6a.6: the drain per role (TestDrainRoles)
  e15_tls_test.go           E0.15: plaintext refused, the listener certificate renewed under load
  e16_endpoint_test.go      E0.16: the second endpoint `customers`
  m1_env_test.go            the M1 harness: edge client with a cookie jar, bootstrap administrator, browser login
                            against the test IdP, port-forwards to single pods, the Valkey outage, the scatter profile
  e1_01_login_test.go       E1.1: sign-in with Keycloak, JIT user, groups, logout, break-glass
  e1_08_ratelimit_test.go   E1.8: R-AUTH-038 thresholds, R-API-016 classes, R-ARCH-034 cluster-wide counting
  e1_11_scatter_test.go     E1.11: list walks, Idempotency-Key, read after write, R-AUTH-042 (TestE1_11Scatter), and
                            TestE1_11Journeys, which runs the Playwright journeys of R-UI-047 (web/e2e, below)
  e1_13_transfer_test.go    E1.13: curl -T during a rollout, downloads during a rollout and a pod deletion, GC on a worker
  e1_14_exposure_test.go    E1.14: exposure rules on the endpoint `customers`, bound tokens, R-EP-015
  e99_scatter_test.go       E0.11, last because it switches the profile
  monitor_test.go           /healthz and /readyz of every replica, once a second
  k6/load.js                the load: 100 requests/s on /system/ping and /system/replicas; an open loop (arrivals on a clock) by default, a closed loop of 100 clients with LOOP=closed (Q-HA-288)
  k6/transfer.js            the transfer loop of E1.13: PUT, GET and SHA-256 of 256 KiB bodies on generic-local, a closed loop of RATE clients (Q-HA-230)
  cmd/driver/               the driver (main.go: connections, probe and job commands; load.go: the load loop; links.go: the switch of the
                            signed links and an object overwritten in the bucket)
  Dockerfile                the driver image: a static binary on the release image's base
  npm_clients_test.go       the smoke test of the npm client pods (R-NPM-045), and npmClientExec, the helper the matrix builds on
  npm_env_test.go           the npm harness: fixture (repositories, publisher, token), the control API of the test upstream,
                            npmClient (a gate row in a pod: exec, files, pseudo-terminal), pinning to a replica, the matrix report
  npm_matrix_test.go        E2.1: the scenario table and the eight rows (TestNPMMatrix); the snippets are rendered from SetupTemplates
  npm_replicas_test.go      E2.3 and E2.10: publish on A, view on B; validators; unpublish across replicas; FLUSHALL and Sentinel failover
  npm_upstream_test.go      E2.2, E2.4, E2.5, E2.9: what the counting upstream recorded (TestNPMCollapse, TestNPMUpstream)
  npm_endpoint_test.go      E2.12: npm on the endpoint `customers`
  npm_trusted_publishing_test.go  R-NPM-022: npm 11, pnpm 11 and Yarn 4 publish a package of about 1 KiB with NPM_ID_TOKEN alone, an ID token
                            of the OIDC double (TestNPMTrustedPublishing; set npm, which deploys the double)
  npm_closing_test.go       the closing run: the matrix and the cold install with Valkey stopped, the public-registry subset
  npm_load_test.go          E2.11's load: the fixture (tokens, the lockfile of 475 packages, k6's tarballs of 128 to 640 KiB), the paced npm ci
                            and publish loops detached in the client pods, the k6 npm requests and their conditions
  npm_ha_test.go            E2.11: drain variant A, PostgreSQL switchover, Valkey failover, the Valkey outage with a replaced
                            packages pod (TestNPMHA, the nightly's npm-ha); pod crash (TestNPMHACrash)
  ha_suite_test.go          R-HA-052 under the npm load, the rest of it: the object-store outage, node loss, PostgreSQL and Valkey primary loss,
                            the audit forward cut by a pod deletion (TestHASuite_..., set ha-suite)
  ha_faults_test.go         E5.10 under the npm load: the database at 0 instances, Sentinel quorum loss, FLUSHALL, a slow Valkey, a Valkey credential
                            mismatch (TestHAFaults_..., set ha-faults); ha_faults_failover_test.go: the planned failover's 10 s bound
  ha_pooler_switchover_test.go  R-HA-058 under the npm load: a PostgreSQL switchover behind both poolers (TestHAPooler_Switchover, set ha-pooler)
  ha_pooler_test.go         R-HA-058 under the npm load: a pooler instance deleted, gracefully and forced (TestHAPooler_..., set ha-pooler)
  npm_perf_test.go          R-ARCH-027: perf/k6/npm.js against one web replica from inside the cluster, reported (TestNPMPerf)
  k6/npm.js                 the k6 npm requests of R-HA-059: documents and 128 to 640 KiB tarballs of npm-all, 120 requests/s
  nuget_load_test.go        the NuGet load of R-HA-059: the fixture (nuget-ha-local, -remote, -all, 61 packages per restore), the dotnet restore and
                            push loops detached in the client pods, the k6 NuGet requests and their conditions
  nuget_ha_test.go          drain variant A under the npm and NuGet load, R-ARCH-024's drain (TestNuGetHA)
  k6/nuget.js               the k6 NuGet requests of R-HA-059: registrations, version lists and packages of nuget-all, 30 requests/s
  oci_clients_test.go       the OCI client pods (R-OCI-035): the pod helpers, pinning to a replica, the smoke test (TestOCIClients), Model Runner's case (TestOCI_R_OCI_052_...)
  oci_env_test.go           the OCI harness: fixture (oci-e2e, oci-e2e-open, publisher), ociClient (docker or podman in a pod), the control API of the OCI test upstream, upstreamRepos
  oci_local_test.go         login, push, pull, anonymous pull, Buildx, docker manifest, Podman manifests (TestOCILocal)
  oci_remote_test.go        pull-through, six concurrent pulls on three replicas, the mirror with the upstream stopped (TestOCIRemote, TestOCIRemoteMirror)
  oci_virtual_test.go       pull and push through a virtual repository, Podman's mirror with a path (TestOCIVirtual)
  oci_engine_test.go        the Docker Engine mirror of a bound host (TestOCIEngineMirror), a Kubernetes pod with an image pull secret (TestOCIKubernetes)
  oci_bastion_test.go       the client case of R-BAS-060: an image pulled through a Bastion by docker, podman and the kubelet (TestOCI_R_BAS_051_ThroughABastion)
  oci_snippets_test.go      the rendered setup snippets run by the clients (TestOCISnippets)
  oci_closing_test.go       the closing run: Valkey stopped, the read-only subset against Docker Hub (TestOCIClosing, TestOCIClosingPublic, TestOCIClosingModels)
  oci_long_test.go          the long set oci-long: the drain of the pod that receives a 300 MiB push (TestOCILong_R_OCI_011_...)
  oci_mirror_test.go        R-REPO-055 with an OCI pass while docker and podman pull (set oci); oci_long_mirror_test.go: the drain of the node of an OCI pass (set oci-long)
  ociclients/               the OCI client images (below): Dockerfile.docker, .podman, .cosign, .dmr, entrypoints, build.sh, check-pins.mjs
  mirror_env_test.go        the mirror harness (R-REPO-059): the worker pool `mirror` added to the scatter profile (Q-REPO-306), the repositories in mode mirror, the status and the run, the
                            pool's counters, the CoreDNS rewrite of the public registry's name, the sampler of the job table, the clients
  npm_mirror_test.go        set npm: R-REPO-055 npm ci while a pass runs (TestNPMMirror_R_REPO_055_ClientsFirst; its install-time ratio is enforced in npm-ha-soak), E6b.3 a restore with the npm test upstream stopped
  nuget_mirror_test.go      set nuget: the same for dotnet restore (TestNuGetMirror_...)
  npm_ha_worker_pool_test.go       set npm-ha: R-REPO-058 the status from every replica, two claimants of the queue, a pass with Valkey stopped
  nuget_ha_worker_pool_test.go     set nuget-ha: R-REPO-058 the status of a NuGet mirror from every replica
  npm_ha_worker_pool_long_test.go  set npm-ha: the drain of the node of the process that runs a pass
  npm_ha_worker_pool_fault_test.go set npm-ha: the failure suite of R-HA-052 on a pass: the process lost three ways, the upstream throttling across a drain and a kill, a PostgreSQL switchover and a Valkey failover
  vuln_failures_test.go     the vulnerability scanning under the failure suite (E5.13): a switchover during an evaluation, the block through a drain and the primaries' failovers, a killed worker
  vuln_scanner_test.go      set vuln: R-VULN-041, R-VULN-048, R-VULN-049, R-HA-065, R-HA-066, R-HA-070: the fixture database pushed to e2e/scanner-db
                            (values-vuln.yaml) and loaded by every scanner pod's container database; an image pushed through the registry API is
                            analysed and detected by a scanner pod over the chart's links with the analyser its init container copied; the
                            scanner pod's init container, containers, mounts and secret files
  vuln_malware_test.go      set vuln: R-MAL-030: the real clamd of the malware scanners with a database of a few signatures finds the tests' marker through /files/ and npm; a held fill under the switch
  drain_variants_test.go    the harness of drain variants A to E of R-HA-059: the node pick, `drain.sh --also`, each variant's condition (Drain variants B to E, below)
  drain_load_test.go        E5.9: the drain flow of every variant under the full load (drainUnderLoad), TestDrainLoad (B, C, E), TestDrainLoadPooler (D) (The drain under the full load, below)
  drain_transfers_test.go   E5.9: the long-transfer probes (downloads held on the evicted pod, repeated uploads)
  drain_storage_test.go     E5.9: R-STOR-046's gc-full running on the evicted worker
  drain_variants_hold_test.go  the hold of variant B: the evicted Valkey primary stays lost until the Sentinels name another primary (Q-HA-181)
  vuln_drain_variants_test.go  E5.13: the blocks through drain variants B, C and E (set vuln-long)
  vuln_pooler_test.go       E5.13: the block through drain variant D on the cluster without the poolerss (set vuln-pooler)
  vuln_restore_test.go      E5.13, R-VULN-026: the restore drill of the vulnerability data (set vuln-long)
  backup_env_test.go        the backup harness (R-BAK-029): the profile, the repositories, the load, Jobs made from the CronJob, the port-forwards to the restored installation, the timings artifact
  backup_drill_test.go      the restore drill: a backup during the load, the restore Job into the second namespace, the restored installation judged by its bytes, npm view and verify --deep, two overlapping Jobs
  backup_drain_test.go      a node drain and a kill -9 of a backup and of a restore (R-BAK-012, R-BAK-010, R-BAK-021)
  backup_journal_test.go    E5.12: the revocation journal across a restore
  backup_pitr_test.go       E5.1: the point-in-time restore drill of R-HA-025 (set backup-pitr)
  edge_test.go              E5.5: R-HA-039 and R-HA-038 through the Ingress and through an HTTPRoute on a Gateway (set edge, profile edge)
  alerts_test.go            E5.5: the alerts of R-HA-045 in their R-HA-052 scenarios and "Maintenance stays quiet" against a Prometheus (set alerts, profile alerts)
  backup_ci_test.go         E5.12's CI bullets: the issuer, the mappings and the exchange against the source and the restored installation
  limits_clients_env_test.go  what each format's case of the download limits shares: limitRule (a rule at the case's repository),
                            noteRefusal (a row of .out/e2e/limits-clients.json); the cases are npm_limits_test.go, nuget_limits_test.go,
                            oci_limits_test.go (with the registry's handshake from one address, the push of 40 tiny layers and W-25's probe
                            through a virtual repository), deb_limits_test.go, ansible_limits_test.go and terraform_limits_test.go,
                            each in its format's set
  curation_clients_env_test.go  what each format's case of the curation of a remote shares (R-CUR-022): onlyAllowed, allowRule,
                            downloadAhead (a row of the download queue to its end), awaitOnEveryPackagesReplica, noteCuration (a row of
                            .out/e2e/curation-clients.json); the cases are npm_curation_test.go, nuget_curation_test.go, oci_curation_test.go,
                            deb_curation_test.go and ansible_curation_test.go, each in its format's set
  clients/                  the npm client matrix image (below): package.json + package-lock.json, bin/ wrappers, shim/npm, fwd/ forwarder,
                            Dockerfile, build.sh, check-pins.mjs
  poolerlog/                without the build tag: the reading of a PgBouncer log after a switchover (Q-HA-370), unit-tested
                            without a cluster (go test ./test/e2e/poolerlog/); TestHAPooler_Switchover uses it
  journeylog/               without the build tag: what the upgrade's browser journey prints, and which failure is the runner's network,
                            unit-tested without a cluster (go test ./test/e2e/journeylog/); the browser loop uses it
  clientstatus/             without the build tag: how terraform, dotnet, npm and ansible-galaxy word the status of a refusal; a test counts
                            these words, never the three digits, which a signed address, a duration or a path can hold too; unit-tested
                            without a cluster (go test ./test/e2e/clientstatus/)
web/e2e/                    the Playwright journeys of R-UI-047 (TypeScript, in the web workspace's lockfile)
  playwright.config.ts      Chromium, one worker, no retries, the edge URL and the IdP mapping from the environment
  global-setup.ts           verifies the TLS chains against the dev CA, removes alice and bob (JIT users of an earlier run)
  trail.ts                  what a failed journey leaves: its traces, its pictures and requests.txt
  redact.ts                 the first reporter: no password and no token in what the others write
  artifacts/                fixture journeys that fail, for renders/journey-artifacts.spec.ts
  support.ts                the `page`, `admin` and `replicas` fixtures, the CSP watch, `expectAccessible` (axe), `openSection` (a fold), the sign-ins
  tests/01-...07-*.spec.ts  the journeys, in the order of their names (Browser journeys, below)
perf/k6/npm.js              the npm load scripts of R-ARCH-027 (P-1, P-3, P-5, P-7, P-8); TestNPMPerf runs them
```

## Running it

```shell
make image-e2e VERSION=dev      # the image of the end-to-end legs (below); IMAGE defaults to guidedtraffic/quader:dev (dev-<worktree> in a worktree, local-profile.md)
make dev-up                  # QUADER_DEV_HTTP_PORT=28080 make dev-up when 8080 is taken
make e2e SET=push            # E0.3, E0.4, E0.6, E0.7, E0.12, E0.14, E0.15, E0.16, E1.14, then E0.11 (CI, every change)
make e2e SET=failover        # the E0.13 failovers and the E1.8 limits (CI: nightly and on dispatch, since 2026-11-01)
make e2e SET=access-long     # E1.1, E1.11 with the browser journeys, E1.13 (CI, every change)
make e2e SET=access          # the M1 tests alone: E1.1, E1.8, E1.11, E1.13, E1.14
make e2e SET=full            # everything, in the order of the milestone
make e2e SET=drain           # E0.14 only (with the transfer loop of E1.13)
make e2e SET=drain-roles     # the drain per role of R-HA-059 (E6a.6): api, packages, the worker and the pool vuln pod by pod under load, the npm load of npm-ha among it; three client pods, the scatter profile (CI: nightly and on dispatch)
make e2e SET='^TestE06'      # any go test -run expression
make e2e SET=clients         # build the npm clients image, start the client pods, run the smoke test (the pods stay up)
make e2e SET=clients-down    # remove the client pods
make e2e SET=npm             # the npm acceptance matrix and E2.2 to E2.12 but E2.11, TestNPMProjectPartner and TestNPMTrustedPublishing (CI job e2e-npm: a push that changes npm's own paths or shared code, the reference set; nightly job format-npm); three client pods
make e2e SET=npm-closing     # the additions of the closing run (below); fails unless QUADER_E2E_NPM_CLOSING=1, which the set exports
make e2e SET=npm-ha          # E2.11: drain variant A and the failovers under the npm load, and the mirror's worker pool under failure (TestNPMHA_R_REPO_...; R-REPO-053, R-REPO-054, R-REPO-058); CI leg npm-ha: nightly and on dispatch, since 2026-11-01
make e2e SET=npm-ha-crash    # E2.11: the pod crash under the npm load, three force-deletes (no CI leg since 2026-11-01; run by hand)
make e2e SET=npm-ha-soak     # the pod crash with ten force-deletes over 20 minutes, then perf/k6/npm.js, and a mirror's clients-first measurement of R-REPO-055, its install-time ratio enforced with QUADER_PERF_GATE=1 in the nightly job (nightly)
make e2e SET=cold-crash      # E5.2: a packages replica force-deleted during a cold npm ci and a cold dotnet restore of three clients each, then quader admin storage verify (nightly, lane 1, job e2e-nuget)
make e2e SET=npm-ha-closing  # npm-ha, npm-ha-soak and the 5-minute Valkey outage under the npm load (the closing run's leg)
make e2e SET=ha-faults       # E5.10: the database at 0 instances for 2 minutes, Sentinel quorum loss, FLUSHALL, a slow Valkey, the planned failover with its 10 s bound, a Valkey credential mismatch (about 45 minutes; nightly and by hand)
make e2e SET=ha-pooler       # E5.10, R-HA-058: a pooler instance deleted, gracefully and forced, and a PostgreSQL switchover behind the poolers, in the pooler profile (QUADER_POOLER=1; about 25 minutes; nightly and by hand)
make e2e SET=ha-suite        # the failure scenarios of R-HA-052 that npm-ha leaves out, under the same npm load: the audit forward cut by a pod deletion, the object-store outage, PostgreSQL and Valkey primary loss, node loss (about 50 minutes; nightly and by hand)
make npm-clients-image       # only build the image into the local Docker
make e2e SET=nuget-clients   # build the NuGet clients image, start the client pods, run the smoke test (the pods stay up)
make e2e SET=nuget-clients-down  # remove the NuGet client pods
make e2e SET=nuget           # every TestNuGet... but TestNuGetClosing... and TestNuGetHA...: local, remote and virtual repositories, a project's partner (TestNuGetProjectPartner), E3.2, E3.6 and E3.7 with the real clients, the v2 cases of PowerShell and Chocolatey (R-NUGET-052); the test upstream, three client pods and the Chocolatey pod (Q-NUGET-34, Q-NUGET-70, Q-NUGET-231); CI job e2e-nuget when the push changes NuGet's own paths, nightly job format-nuget
make e2e SET=nuget-closing   # the additions of the closing run (TestNuGetClosing: R-NUGET-030 and R-NUGET-031 with Valkey stopped; TestNuGetClosingPublic: the read-only subset against nuget.org; exports QUADER_E2E_NUGET_CLOSING=1); CI leg of a closing dispatch
make e2e SET=nuget-ha        # TestNuGetHA: drain variant A under the npm and NuGet load together (R-HA-059, R-ARCH-024), and the status of a NuGet mirror from every replica (R-REPO-058); CI job e2e-nuget in the nightly workflow; starts both client pods and both test upstreams
make e2e SET=drain-load      # E5.9: TestDrainLoad, drain variants B, C and E under the full load, the long-transfer probes and R-STOR-046's gc-full; both client pods; profile `drain`; all three variants in one cluster, for local runs; CI runs the legs drain-load-b, -c and -e (one variant each; needs about 12 cores and 10 GiB)
make e2e SET=drain-load-pooler  # E5.9: TestDrainLoadPooler, drain variant D (an instance of the request pooler) under the same load, in the pooler profile (QUADER_POOLER=1, set by the set); CI job e2e-drain-pooler, nightly
make nuget-clients-image     # only build the NuGet clients image into the local Docker
make nuget-clients-smoke     # the image like a pod against the counting NuGet test upstream, without a cluster
make nuget-reference-check   # perf/nuget/reference against a regeneration (no cluster, no Docker)
make e2e SET=oci-clients     # build the OCI clients images, start the Docker Engine and Podman pods of the namespace quader-e2e-clients, run the smoke test (the pods stay up)
make e2e SET=oci             # every TestOCI... but the closing and long names: login, push and pull through local, remote, mirror, virtual and bound-host repositories with docker and podman, Buildx, the Kubernetes pull, the setup snippets, an image through a Bastion, a chart with helm (CI job e2e-oci, when the push changes OCI's own paths; nightly job format-oci); three client pods, the counting OCI test upstream and the profile oci
make e2e SET=oci-closing     # the additions of the closing run (TestOCIClosing: Valkey stopped; TestOCIClosingPublic and TestOCIClosingModels: the read-only subset against Docker Hub; exports QUADER_E2E_OCI_CLOSING=1); CI leg of a closing dispatch
make e2e SET=oci-long        # TestOCILong: the drain of the pod that receives a push of a 300 MiB layer (CI: job e2e-oci of the nightly workflow)
make oci-clients-image       # only build the two OCI clients images into the local Docker
make e2e SET=bastion         # the short scenarios of R-BAS-049 with npm, pnpm, Yarn 4 and dotnet restore (CI job e2e-bastion, when the push changes the Bastion's paths; nightly)
make e2e SET=bastion-long    # the drain, the failure suite under client load (replica lost, main installation failing over, rolling upgrade of either side) and the anonymous miss flood (CI: nightly and on dispatch; a red long leg is a finding, not a blocker)
make e2e SET=upgrade         # the rolling upgrade of the commit from its second UI bundle to the image under test (R-HA-020), under npm, NuGet and browser loops; replaces the installation and puts the current dev release back (CI: nightly and on dispatch; a red long leg is a finding, not a blocker)
make e2e SET=upgrade-release # the upgrade and rollback from the newest published release before the commit (R-HA-020, R-HA-052), under the same loops (CI: on dispatch until the first stable release)
make e2e SET=vuln-pooler     # E5.13: the block through drain variant D on the cluster without the poolerss of R-HA-058 (QUADER_POOLER=1, set by the set); no client pods; about 6 minutes of `make e2e` (the variant takes 2.5 to 3.5 minutes: the pooler pod stops after its 90 s `preStop` sleep); the cluster stays in the pooler overlay until the next `make dev-up` (CI: job e2e-vuln, nightly)
make e2e SET=backup-pitr      # the point-in-time restore drill of R-HA-025 (QUADER_PITR=1: the Barman Cloud plugin; CI: a step of the job e2e-backup; about 15 minutes)
make e2e SET=backup          # the backup and restore suite (R-BAK-029): the drill into the namespace quader-restore, the drain and the kill -9 of a backup and a restore, the journal across a restore with E5.12's CI bullets (starts the issuer double); the profile backup, one npm client pod (CI: job e2e-backup of the nightly workflow, on dispatch; about 25 minutes)
make e2e SET=edge            # E5.5: R-HA-039's 6 GiB upload, 17-minute download at 2 MiB/s and 1 GiB NuGet push, and R-HA-038, through the Ingress and through an HTTPRoute on Envoy Gateway (CI: job e2e-edge, nightly and on dispatch; about 90 minutes)
make e2e SET=alerts          # E5.5: the alerts of R-HA-045 in their R-HA-052 scenarios and "Maintenance stays quiet" against the Prometheus of the profile alerts, on the cluster without the poolerss (CI: job e2e-alerts, nightly and on dispatch)
make fuzz-npm FUZZ=FuzzMatch FUZZTIME=1m   # npm's fuzz targets (CI: 30 minutes, closing run; nightly in make fuzz-readers)
```

Needs Docker, kind, kubectl, Helm (pinned, checked by `up.sh`), `jq` and Go. k6 is a container: `K6_IMAGE`
in [tools/versions.env](../../tools/versions.env), pinned by digest, run on the Docker network `kind`, so
no host install and no host port is involved. `e2e.sh` refuses a `K6_IMAGE` whose tag differs from
`K6_VERSION`.

`VERSION` defaults to `dev`, or to a `v0.*` tag on `HEAD`. The binary refuses a version that is
neither `v<major>.<minor>.<patch>` nor `dev`: with a commit hash the replicas would wait for the schema forever and never
become ready, and it now logs an ERROR at start saying so ([Findings of the suite](#findings-of-the-suite)).

Output: the machine-readable report is `.out/test-e2e.json` (`QUADER_E2E_REPORT=<file below .out/>` names another one; the nightly job `e2e-backup` writes the drill of `backup-pitr` to `.out/test-e2e-backup-pitr.json`) (`go test -json`, test names carry the
requirement IDs), the artifacts are in `.out/e2e/`: per k6 run the console log (one line per request:
`R <unix ms> <status> <replica> <ms> <path>`) and k6's own `summary.json`, the driver's JSON per run, the
pod watch and the events of the drain, the logs of the drained pods, and the result files `e13-*.json`,
`e14-drain.json`, `e06-*.json`; `evidence/` holds the pressure samples, the Secrets, the events and the logs of lost pods of every set
([Reading a stall](#reading-a-stall)).
A load's tokens are no artifact: k6 reads them from `/secrets/token`, a folder of its own under `.dev/` that the test removes at its
end (`k6TokenMount`), because the jobs upload `.out/e2e/` whole. Of a pooler's configuration the two timing parameters are kept.

| Variable | Default | Effect |
|---|---|---|
| `QUADER_DEV_SCHEME` | `https` | scheme of the edge for the host client and k6 |
| `QUADER_DEV_OPS_SCHEME` | `https` | scheme of the pods' `:8081` as the API server proxy reaches it |
| `QUADER_DEV_CA_FILE` | `.dev/pki/ca.crt` (written by `up.sh`) | PEM bundle that signs the edge's certificate: used by the Go client and mounted into the k6 container (`SSL_CERT_FILE`) |
| `QUADER_E2E_K6_TARGET` | `https://localhost:30443` | what k6 requests: the edge's HTTPS NodePort, by the name its certificate carries |
| `QUADER_E2E_K6_HOSTS_ADDR` | `<control-plane node address on the Docker network kind>:30443` | `host:port` that name resolves to inside the k6 container (so the certificate is verified for `localhost` while k6 reaches the node's address) |
| `QUADER_E2E_OUT` | `.out/e2e` | artifact directory |
| `QUADER_E2E_TIMEOUT` | `90m` | go test timeout |
| `QUADER_E2E_DRIVER_BIN` | unset | a prebuilt linux driver binary instead of `go build`; the CI job `e2e` builds it in the background of `make dev-up` |
| `QUADER_E2E_PROFILE` | `default` | the profile `make dev-up` installed (its `QUADER_PROFILE`): the suite starts from it, `useScatter` does not install a cluster that is in `scatter` already, and `TestMain` returns to it at the end |
| `QUADER_E2E_SCATTER_RETURN` | `1` | `0` leaves the cluster in the profile the tests switched it to last (`scatter` after E0.11 and the M1 tests); the CI job `e2e`, whose cluster is deleted after the set, sets it |
| `QUADER_E2E_RUN` | unset | replaces the `go test -run` expression of any set (`QUADER_E2E_RUN='TestNPMMatrix/rows/E2.1_npm11' deploy/dev/e2e.sh npm`) |
| `QUADER_E2E_NPM_CRASH_SOAK` | unset | `1` makes `TestNPMHACrash` force-delete ten pods over 20 minutes instead of three; the sets `npm-ha-soak` and `npm-ha-closing` export it |
| `QUADER_E2E_EVIDENCE` | `1` | `0` records no [stall evidence](#reading-a-stall) |
| `QUADER_E2E_EVIDENCE_INTERVAL` | `1` | seconds between two samples of the host, of each node and of the machine's cgroups |
| `QUADER_E2E_EVIDENCE_EDGE_INTERVAL` | `2` | seconds between two samples of the edge |
| `QUADER_E2E_EVIDENCE_POD_INTERVAL` | `5` | seconds between two samples of the pods (`pods.csv`), of the Docker daemons' containers (`cgd:` rows) and of the runner pod's memory (`pod-memory.csv`) |
| `QUADER_E2E_EVIDENCE_LOG_CAP_MIB` | `32` | most that is copied of one container's log |
| `QUADER_E2E_EVIDENCE_MAX_SECONDS` | `21600` | a recorder's own end, should a run be killed before it can stop them |

The suite runs over TLS by default: the scheme, the CA and the probe scheme are parameters (the defaults above),
and nothing in the suite hard-codes `http`. What the move to TLS changed is listed in
[TLS in the suite](#tls-in-the-suite).

### The images of a CI leg

Locally `make e2e` builds what a set needs. A CI leg builds none of the images that do not change with it
([releasing.md](releasing.md#what-the-jobs-fetch-and-what-is-cached)):

- **The Quader image** is the one the job `image` of the same run built: the leg needs that job and loads the artifact `quader-image`
  through [quader-image](../../.github/actions/quader-image/action.yml) ([Q-ARCH-522](../spec/architecture.md#q-arch-522--the-kind-legs-load-the-quader-image-the-job-image-of-their-run-built-and-need-that-job)).
  Only the set `upgrade` still builds its second image, `make image-marked`.
- **The Bastion's image** (`guidedtraffic/quader-bastion:dev`, R-BAS-001) comes from the same job as the artifact `quader-bastion-image`;
  only the legs whose sets install a Bastion (`bastion`, `bastion-long`, `oci`) load it, through the same action with `bastion: 'true'`, and
  name it as `QUADER_BASTION_IMAGE` (`TestTheBastionLegsLoadTheBastionImageOfTheRun`).

### The image of the end-to-end legs

Every kind leg runs one Quader image, which the job `image` of release.yml and of performance.yml builds from the commit with
`make image-e2e`, saves as the artifact `quader-image` for one day and never pushes; the release image is built by build.yml from the
Containerfile without it. `make image-e2e` is `make image` with the build tag `e2etestkeys`
([keys_e2etestkeys.go](../../internal/malware/database/keys_e2etestkeys.go)): the database task trusts the public parts of the tests'
fixed keys (`cvdtest.Key`, `cvdtest.IndexKey`) in place of ClamAV's. The reason: the `vuln` case's database of a few signatures must pass
the check every release build makes of an installation's repository (malware-scanning.md R-MAL-033), and only ClamAV can sign for
ClamAV's keys; the case signs it with the tests' key (`dbtest.Signed`). The tag goes into the one shared image, not a second build, so
no leg pays for another image; no other profile turns the malware scanning on, so the other legs never meet the keys. The image carries
its tags as the label `quader.go-tags`; `deploy/dev/up.sh` builds the checkout's own image with `make image-e2e` for the profile `vuln`
when its label lacks the tag, and refuses any other image without it. `TestR_MAL_033_TheReleaseBuildsTrustOnlyClamAVsKeys` keeps the tag
out of build.yml, make build, the default of make image and the image Trivy scans.
- **The clients images** of every set that starts client pods (`<SET>_CLIENTS=1` in [deploy/dev/e2e.sh](../../deploy/dev/e2e.sh); the
  sets are the rows of [client-images.sets](../../.github/scripts/client-images.sets)) are built at most once per run, by the job
  `client-images` (one row per set and runner kind), and loaded by every leg that needs them
  ([Q-ARCH-638](../spec/architecture.md#q-arch-638--a-run-builds-each-set-of-clients-images-once-in-a-job-of-its-own-and-the-legs-only-load-it)).
  Both go through [client-images](../../.github/actions/client-images/action.yml), a leg with one step per set before the set runs:

  | The cache has the tar of `docker save` under the key of the set's inputs | The job `client-images` | A leg |
  |---|---|---|
  | yes | looks it up | restores and loads it |
  | no, an input changed | builds the set once and saves it | restores and loads it |
  | no, and the job's build failed | leaves the reason as the artifact `client-images-<set>-<runner kind>-failure` | fails with one sentence: the images, the fetch that failed, its attempts |
  | no more: other runs filled the 10 GB since | – | builds the set for itself, with a warning, and saves nothing ([Q-ARCH-1529](../spec/architecture.md#q-arch-1529--a-leg-builds-a-set-the-cache-has-lost-since-the-runs-job-found-or-built-it)) |

  The key takes the set's own rows, build context, pins and fetch scripts, the forwarder and the code that writes the tar
  ([Q-ARCH-1528](../spec/architecture.md#q-arch-1528--a-clients-images-key-takes-its-sets-own-rows-and-the-code-of-the-tar-and-nothing-of-another-set)):
  a change for one format rebuilds that format's images. A leg sets `QUADER_E2E_CLIENTS_IMAGE_BUILD=0`, so `e2e.sh` loads the images into
  kind and builds nothing. `TestEveryLegThatUsesAClientsImageGetsItFromTheCache` reads the sets of each leg from `e2e.sh` and fails when a
  leg lacks a step, the switch, the need of `client-images` or a row of that job for its set on its runner kind.
- **Every fetch of an image build is bounded and retried**
  ([Q-ARCH-639](../spec/architecture.md#q-arch-639--every-fetch-of-an-image-build-has-a-bound-and-a-retry-of-its-own-and-a-failure-names-it)):
  the clients images' Dockerfiles install OS packages through [apt-install.sh](../../.github/scripts/apt-install.sh) and run every
  other fetch (`npm ci`, `pip install`, nuget.exe) through [fetch.sh](../../.github/scripts/fetch.sh), both mounted from the build
  context `ci` that the set's `build.sh` fills; `client-images.sh build` pulls the base images through `fetch.sh` first. A
  Dockerfile that runs such a tool itself fails `TestEveryFetchOfAClientsImageBuildIsBounded`.
- **The stub upstreams, the driver and the issuer double** are built by `e2e.sh` in every leg, from the commit's Go code on the
  distroless base; each build (whose one fetch is that base) runs through `fetch.sh`, 120 s per attempt, three attempts.
- **What the nodes pull themselves** (the operators' images of the profile's dependencies, which are on Docker Hub) is pulled with
  the account the host's Docker is logged in with: after the nodes are ready, `up.sh` pipes the host's Docker Hub entry, and only
  that one, into `/var/lib/kubelet/config.json` of every node and restarts the kubelet of each node whose file changed
  (`node_registry_credentials`), so a profile switch restarts none. It does so where the host's `config.json` stores the secret itself, as
  after the pipeline's step "Log in to Docker Hub"; a developer's credential store keeps none in the file, and the nodes then take the
  account of the owner's file of the main checkout, or pull without one
  ([Q-ARCH-1068](../spec/architecture.md#q-arch-1068--the-kind-nodes-take-docker-hubs-account-from-the-hosts-docker-first-and-from-the-profiles-file-second),
  [local-profile.md](local-profile.md#the-docker-hub-account)). A leg has no such file. Without it the pulls count
  against Docker Hub's limit of the host's public address, 100 an hour, which anything else on that address can use up: on
  2026-11-25 a bulk download of 315 tags on a development machine of the same site did, and `e2e (push)` ended after 25 minutes at
  "Deployment/valkey-operator-system/valkey-operator not ready" with `ImagePullBackOff` and "429 Too Many Requests" in the cluster
  state (Test and Release 45559612705). The entry lives in the nodes until `make dev-down`; the artifacts of a leg hold no file
  of a node.
- **The analyser's and ClamAV's images** are loaded only by the legs of the profile `vuln` (`up.sh` pulls `TRIVY_IMAGE` and `CLAMAV_IMAGE`
  with the host's Docker, logged in to Docker Hub, and loads them under the tags `quader-e2e-trivy:dev` and `quader-e2e-clamav:dev`, the
  latter the test image of [test/e2e/clamav](../../test/e2e/clamav/Dockerfile) built on the pin, whose `clamd` reads the case's unsigned
  containers (Q-MAL-82): both pins
  name a multi-platform index, so `up.sh` saves the nodes' platform alone, `docker save --platform linux/<arch>`, and loads that archive with
  `kind load image-archive`; with Docker's containerd image store `kind load docker-image` imported the whole index with `--all-platforms` and
  failed on the platform the host never pulled, `ctr: content digest ...: not found`, nightlies 45008950010 and 45393443385). Every
  other profile switches both scannings off ([Q-HA-382](../spec/ha-and-helm.md#q-ha-382--the-image-scanning-is-on-in-the-charts-defaults-and-off-in-every-test-profile-but-vuln-and-the-platform-matrix)),
  so its leg starts no scanner pod and loads the Quader image alone, which carries no analyser (83 MB instead of 246 MB on arm64).

The same path runs locally, without the GitHub cache: `.github/scripts/client-images.sh key npm` prints the key and its inputs,
`.github/scripts/client-images.sh build npm .out/client-images/npm.tar` builds the image (the base pulls bounded) and writes the tar,
`.github/scripts/client-images.sh load npm .out/client-images/npm.tar` loads it. Both use the image names `e2e.sh` loads, so they
replace another checkout's images of the same names in the machine's Docker.

## What a new format adds to the tests

Quader will have many more formats; the suites have to stay runnable on the runners as they come (the owner, 2026-11-20: "Es kann nicht
einfach alles immer fetter werden und mehr und mehr Daten schieben"). The rule, for a builder of the next format and of every feature
that touches every format:

- **A behaviour is tested once, at the cheapest tier that can show it.** What the core decides alike for every format (the download
  limits, authorization, the remote engine's collapsing, the member search of a virtual repository) is tested once, in a unit or an
  integration test without a format's client. The integration set `limits` ([test/integration/limits](../../test/integration/limits))
  holds every figure, subject, block, ceiling and the switch of the mode, in seconds ([Q-LIM-55](../spec/usage-and-limits.md#q-lim-55--the-limits-are-tested-once-in-the-integration-set-a-format-adds-one-case-of-its-client)).
- **A format contributes only what its client does differently**, as one small case in its own set, with the client image its leg has
  loaded already. No set of a cross-cutting feature starts the clients of every format.
- **Shared sets keep npm and NuGet as their carriers.** A set that is no format's own (`ci`, `bastion`, `vuln`, `edge`, `upgrade`,
  `backup`, the HA and drain sets) loads no client but npm's and NuGet's. What a new format's client shows of such a
  feature (its vulnerabilities, a curated remote, a Bastion) is a case in the format's own set, as the table below says.
- **Adding a format adds a constant, small amount of test time to its own leg, and nothing to any other leg.** A case finishes in well
  under a minute; the cases a feature adds to one leg stay under two minutes together.
- **No test moves more data than its assertion needs.** Payloads are bytes to kilobytes, unless size is what is tested (the 6 GiB of
  the set `edge`). A measurement (how many requests a push sends) is taken once and written into the decision it informs; it stays as a
  test only if it runs in seconds and asserts something that can regress.

What a new format adds, in its own set (`e2e (<format>)`):

| Topic | The format's case | Not in the format's set |
|---|---|---|
| Download limits | `Test<Format>Limits_R_LIM_020_…`: its client against a repository of the case whose rule (`limitRule` in [limits_clients_env_test.go](../../test/e2e/limits_clients_env_test.go), which waits until every serving replica's `quader_limits_index_epoch` reaches the epoch of the area `limits` in the database, Q-LIM-111) refuses the client's next request (`requestsPerSecond` 1, burst 1) and, where it downloads, its next download (`cachedBytesPerHour` 1 after a document, whose bytes `awaitFlush` waits for: two rounds of every serving replica's charge buffer by `quader_limits_flushes_total`, Q-LIM-112); in Enforce; what it prints, whether it retries, its exit status (`noteRefusal`, the artifact `limits-clients.json`), which is a row of the manual's table | the figures, Audit, the subjects, the block, the ceiling: the integration set |
| A probe starts the download (W-25) | only if a command of its real client sends a probe without fetching the content itself; one case with the smallest artifact | the path through a virtual repository (once, in the OCI set), the charge, the switch, the budget |
| Curation of a remote (R-CUR-022) | `Test<Format>Curation_R_CUR_004_…`: a remote of its counting test upstream in mode `onlyAllowed` ([curation_clients_env_test.go](../../test/e2e/curation_clients_env_test.go)); what its client prints at the rules' refusal (`noteCuration`, the artifact `curation-clients.json`, a row of the manual's table), the client after an allow of one version through the API (where it resolves a range, the newest allowed version), and a version downloaded ahead through the queue and then allowed that the client takes from the cache, read off the stub's count | the rules' decision, the documents' filter (kit check 23), the virtual walk, the queue's failures and retries, the requests, the examination, the mirror's scope: unit tests, the kit and one integration case per format |
| A Bastion (R-BAS-060) | only if its client meets a Bastion differently from the integration replays (a token flow, a node's runtime, a bound host): one case in its own set with a Bastion release of its own, as OCI's ([The Bastion case of the set oci](#the-bastion-case-of-the-set-oci), about 17 s with the release) | the families, the marking, the cache and the format's facts: unit tests, kit check 19 and the integration replays of `test/integration/bastion` |

The cases of the download limits today, all in Enforce, measured locally on `linux/arm64` on 2026-11-20, each set run with only its
new cases (`QUADER_E2E_RUN`), so the seconds include the fixture the full set builds anyway:

| Set | Case | Client | Seconds the leg gains | Bytes moved |
|---|---|---|---|---|
| `npm` | `TestNPMLimits_R_LIM_020_R_LIM_039_WhatNpmShowsAtARefusal` | npm 11 | 33 | one tarball of a few hundred bytes |
| `nuget` | `TestNuGetLimits_R_LIM_020_R_LIM_039_WhatDotnetShowsAtARefusal` | dotnet restore | 59 | one package of about a kilobyte |
| `oci` | `TestOCILimits_R_LIM_020_R_LIM_039_WhatDockerAndPodmanShowAtARefusal`, `TestOCILimits_F161_SignInsAndPullsFromOneAddressMeetNoAnonymousBudget`, `TestOCILimits_R_API_016_APushOfManyTinyLayersMeetsTheWriteClass`, `TestOCIProbe_R_REPO_065_ManifestInspectThroughAVirtualRepositoryDownloadsTheImage` | docker, podman | 63 (37, 12, 13 and 1) | images of a few hundred bytes; the push 40 layers of a few bytes |
| `deb` | `TestDebLimits_R_LIM_020_R_LIM_039_WhatAptShowsAtARefusal` | APT 3.0 (Debian 13) | 40 | one package of about a kilobyte |
| `ansible` | `TestAnsibleLimits_R_LIM_020_R_LIM_039_WhatAnsibleGalaxyShowsAtARefusal` | ansible-galaxy 2.21 | 36 | one collection of a few KB |

The cases of the curation of a remote (R-CUR-022, [Q-CUR-161](../spec/remote-curation.md#q-cur-161--each-formats-end-to-end-case-is-the-remotes-own-refusal-an-allow-and-a-download-ahead-what-the-clients-print-is-measured)),
measured locally on `linux/arm64` on 2026-11-24, each set run with only its case (`QUADER_E2E_RUN`); the seconds are the case's own after
the fixture its set builds anyway (`caseClock` logs them), each a remote in mode `onlyAllowed` of the set's counting test upstream:

| Set | Case | Client | Seconds the leg gains | Bytes moved |
|---|---|---|---|---|
| `npm` | `TestNPMCuration_R_CUR_004_WhatNpmShowsOfARemoteThatDeliversOnlyWhatIsAllowed` | npm 11 | 3.9 | a package of the run with two versions of a few hundred bytes |
| `nuget` | `TestNuGetCuration_R_CUR_004_WhatDotnetShowsOfARemoteThatDeliversOnlyWhatIsAllowed` | dotnet restore | 11.4 (6 s of it dotnet's retry of the refused list) | the stub's `Contoso.Util` 2.0.0 and 2.1.0, about a kilobyte each |
| `oci` | `TestOCICuration_R_CUR_004_WhatDockerShowsOfARemoteThatDeliversOnlyWhatIsAllowed` | docker | 3.8 | the stub's `library/alpine:3` and `library/nginx:1`, two platforms of 12 KiB of layers each |
| `deb` | `TestDebCuration_R_CUR_004_WhatAptShowsOfARemoteThatDeliversOnlyWhatIsAllowed` | APT 3.0 (Debian 13) | 2.7 | two packages of the stub, under a kilobyte each |
| `ansible` | `TestAnsibleCuration_R_CUR_004_WhatAnsibleGalaxyShowsOfARemoteThatDeliversOnlyWhatIsAllowed` | ansible-galaxy 2.21 | 5.0 | the stub's `acme.tools` 1.1.0 and 2.0.0 and `acme.base`, a few KB each |

The cases found three defects that every test below the client had passed: a manifest by digest under version rules answered 500, Docker's
referrers tag under version rules failed the pull of an allowed tag
([Q-CUR-160](../spec/remote-curation.md#q-cur-160--an-oci-referrers-tag-is-no-version-it-follows-its-subject)), and a Debian remote
that APT read by hash parsed no index ([Q-CUR-162](../spec/remote-curation.md#q-cur-162--a-debian-index-apt-fetched-by-its-hash-is-parsed));
each is held at its cheapest tier now (the areas `ociremote` and `debremote`).

**Its leg and when it runs.** A push or a pull request runs a format's leg only when it changed that format's own paths; a change of shared code runs the
reference leg npm and not the other formats' legs, and every format's set runs in the nightly (owner, 2026-11-20,
[Q-ARCH-540](../spec/architecture.md#q-arch-540--a-formats-e2e-leg-runs-on-a-push-only-when-that-formats-own-code-changed);
[releasing.md](releasing.md#which-e2e-legs-a-change-runs)). What a new format `<f>` brings for its leg (its set, its paths, its jobs in both
workflows, and what holds each) is step 7 of [How to add a format](formats.md#how-to-add-a-format); its job in each workflow is one call of the [leg template](releasing.md#a-formats-e2e-leg).

What it costs: the leg adds its own minutes to a push that changes the format and nothing to any other push; the nightly adds the same
minutes once a day (about 18 for a format of the mean size today), without lengthening the night while lanes 2 and 3 have room below lane 1.
A path a new format adds that is on no list is shared code: it starts npm on every change of it until the format's list names it.
`web/` starts no format leg; a browser journey of the format goes into `web/e2e/formats/<f>/` and runs in its leg
([A format's browser journeys](#a-formats-browser-journeys)), never in `access-long`.

## Reading a stall

Every set, green or red, leaves `evidence/` in its artifact (`.out/e2e/evidence/`, uploaded with the rest of `.out/e2e/` as `e2e-artifacts-<set>`). `e2e.sh`
starts [e2e-evidence.sh](../../deploy/dev/e2e-evidence.sh) before the first step of a set and stops it from its `EXIT` trap, so the stub builds, the image
loads and the client pods are inside the window; the sets whose name ends in `-down` record nothing. A green run is the baseline to hold a red one against.
It exists because five findings (the `502` bursts of the first failure-suite runs, F-119, F-124, F-127 and the stall of the set `push`) ended in "we do not know what starved the nodes"
([Q-HA-300](../spec/ha-and-helm.md#q-ha-300--every-e2e-set-records-what-starved-the-kind-nodes-inside-the-nodes-whether-it-passes-or-fails)),
and since [Q-HA-305](../spec/ha-and-helm.md#q-ha-305--a-stall-of-the-kind-nodes-is-told-apart-from-a-neighbours-load-and-a-fault-test-does-not-start-on-a-sick-cluster)
it also records who used the CPU: the leg's own nodes, the runner's other pods or another leg's kind nodes.

**The stalls before 2026-11-18 are closed, and what opens one again** (2026-11-23). The runs those findings and their kin named (the
stalls of the drain, fault and `push` sets, all of 2026-11-11 or earlier) were closed without a reading of who used the CPU: each
of them predates the first recorder (d209c2802, 2026-11-11), and every run before 2026-11-18 predates the CPU time per cgroup
(68b0d7af0), so no artifact of theirs can tell the leg from its neighbours. The family's cause was found in the first stall the
recorder caught (nightly 44186978088, Q-HA-305): every kind cluster of a runner machine shared one cgroup of weight 100 beside the
runner pods' 1250, so beside the small jobs of a Test and Release run a leg kept about two CPUs. The runner definitions were changed
outside this repository on 2026-11-18 (the `large` class in the table below), and on 2026-11-19 the legs on `large` of the second full
nightly (44453781574), run beside two Test and Release runs, kept about nine tenths of their CPUs and were green. A stall is a finding
again only when step 2 below shows **no neighbour**: in the window where a leg failed (a latency bound, a `502` or `503` of the edge,
a request held at the edge, or a fault test that stopped with "the cluster was not healthy before the fault"), the leg's own CPU rose
to what the machine gave it while the neighbours' did not rise. That stall is the leg's own, of the product or of the profile, and is
entered as a finding with its set, run, window and readings; it gets a line in [open.md](../projektplan/open.md). The artifact is kept 14 days, so the reading is made within them.

On the CI runner the job's Docker daemon (the privileged `dind` container) sees the cgroup root of the whole machine. The runner pods, and the steps
of the small jobs (compilers, linters, test binaries), are under `kubepods` (`cpu.weight` 1250). Where the daemon puts the containers it starts (the
kind nodes, k6, the image builders, the integration jobs' service containers) depends on the runner class:

| Class | The daemon's cgroup parent | What it means for a leg |
|---|---|---|
| `self-hosted` | the top-level `/docker` (`cpu.weight` 100), shared by every such daemon on the machine | when the machine's 32 CPUs are all asked for, every kind cluster in `/docker` together keeps a small share beside `kubepods`; no pod's memory limit counts the containers |
| `large` (since 2026-11-18) | `/kubepods/burstable/pod<uid>/docker` inside the job's own runner pod (kubelet cgroup driver cgroupfs) | the leg's containers share the pod's CPU request and its memory limit (28 GiB): an OOM kill at that limit is possible, and `cg:kubepods` now contains the `large` legs' kind nodes |

The recorder does not assume either: at the start it looks for the cgroup of the first kind node in the daemon's cgroup tree (a one-off helper
container, down to six levels) and takes its parent, and says in the log what it found:

```text
evidence: the job's Docker daemon puts its containers under /kubepods/burstable/pod<uid>/docker of the machine's cgroups, inside the pod /kubepods/burstable/pod<uid> (memory.max 28.0 GiB): daemon:parent and daemon:pod rows, the pod's memory in pod-memory.csv
evidence: the job's Docker daemon puts its containers under /docker of the machine's cgroups, not inside a pod
evidence: the cgroup of <node> was not found in its Docker daemon's cgroup tree (six levels): cgd: rows of the top-level docker only, no pod memory
```

The same sentence heads `README.txt` of the evidence, followed on `large` by the pod's memory at the end (peak, limit, OOM counts).
`/proc/self/cgroup` of a container would not answer it: on cgroup v2 a container has its own cgroup namespace and reads `0::/`. The search and the
sampler run in the unit tests against fabricated cgroup trees of both classes ([cgroups_test.go](../../internal/tools/e2eevidence/cgroups_test.go)).

| File | What it is |
|---|---|
| `samples.csv` | One row per source and sample, by time. `ts_ms` is the epoch in milliseconds (whole seconds for the edge). Sources: `host` (the machine the nodes share: `/proc/pressure`, the load average and `/proc/stat`; on Docker Desktop read inside a node, where it is the VM's), `node:<name>` (the pressure files and `cpu.stat` of that node's cgroup, which differ per node), `cg:<name>` (each top-level cgroup of the machine as the job's Docker daemon sees it: `kubepods`, `docker`, `system.slice`, …), `daemon:parent` (the same columns for the daemon's cgroup parent where it is not a top-level cgroup: on `large` the pod's `docker`, which holds the leg's containers and nothing else), `daemon:pod` (the same for the pod that parent lies in: the leg's containers, the `runner` and the `dind` container), `cgd:<id12>` (each container of the machine's top-level `docker` cgroup and of the daemon's parent, every 5 s; `containers.tsv` says which are the leg's), `edge:<pod>` (HAProxy's counters from its admin socket). Columns: `cpu_`, `mem_` and `io_` `some`/`full` `avg10` (percent) and `total_us` (microseconds stalled since boot), `load1/5/15` (host), `edge_curr_conns`, `edge_curr_ssl_conns`, `edge_conn_rate`, `edge_idle_pct` (edge), `cpu_usage_us` (CPU time since boot: of the whole machine for `host`, of the cgroup otherwise), `cpu_steal_us` (host: time the hypervisor gave to another machine), `cpus` (host), `cpu_weight` and `members` (`cg:` and `daemon:`: the cgroup's `cpu.weight`, and the pods and containers in it and one level below). Empty where a source has no such value. Before 2026-11-18 the edge's four values were one column to the right of their names |
| `pods.csv` | One row per pod of each kind node every 5 s: `node`, `pod_uid`, `cpu_usage_us`, `mem_current`, `mem_anon` (the heap and stacks of the process), `mem_file` (page cache), `mem_sock` (the kernel's socket buffers, charged to the pod), `mem_kernel`, `oom_kill` (the OOM kills of the pod's cgroup so far). `pod-names.tsv` gives the namespace and name of each uid |
| `pod-memory.csv` | Only where the daemon's cgroup parent lies inside a pod (`large`): every 5 s and once at the end, the pod's `mem_current`, `mem_peak` (`memory.peak`, the highest since the pod started), `mem_max` (its limit), `oom` and `oom_kill` (`memory.events`: every OOM event and kill below the pod, so a kind pod killed at its own limit counts here too), `oom_local` (the `oom` count of `memory.events.local`: the pod's own limit was hit), `docker_mem_current` (the daemon's parent: the leg's containers alone), then from the pod's `memory.stat`: `mem_anon` (anonymous memory: heaps and stacks), `mem_file` (page cache, `shmem` included), `mem_kernel` (all kernel memory: slab, stacks, page tables, percpu, vmalloc), `mem_shmem` (tmpfs and shared memory, part of `mem_file` but not reclaimable without swap), `mem_slab_reclaimable` (the part of `mem_kernel` the kernel can free: dentries, inodes), `mem_sock` (socket buffers, not part of `mem_kernel`). A field the kernel does not have stays empty (`kernel` is the youngest of the six; an older kernel lists only its parts). The last row heads `README.txt`, with the peak over all rows of `mem_anon` and of what cannot be given back, `mem_anon + mem_shmem + mem_sock + mem_kernel - mem_slab_reclaimable` |
| `containers.tsv` | The containers of the job's own Docker daemon (the kind nodes, k6, the helpers) by their 12-character id, as seen every 10 s: every other `cgd:` row is a neighbour's |
| `db-connections.csv` | The connections of the primary of `quader-db` by client and state, every `QUADER_E2E_EVIDENCE_POD_INTERVAL` seconds (5): `unix_ms,pod,application_name,state,count,anon_kib` from `pg_stat_activity` (client backends only), with the sum of `RssAnon` of each backend's `/proc/<pid>/status` (what a backend holds privately: its caches, sorts and plans; `shared_buffers` are shared memory and not in it), read with one `kubectl exec ... sh` per sample in the postgres container and the primary looked up each time, so a switchover shows as another pod. Whether a pool ran out (against `db-pools.csv`), a pooler held its connections across a drain (F-169), and what a connection costs the primary's memory. PostgreSQL itself tells a backend's memory only to that backend (`pg_backend_memory_contexts`) or into its log (`pg_log_backend_memory_contexts`), neither cheap for every connection every 5 s, so the kernel's line is read |
| `db-pools.csv` | Each pool's size of each replica (`api`, `packages`, `worker`): `unix_ms,pod,db_pool,max_connections` from its metric `quader_db_pool_max_connections`, read through the API server's proxy to the pod's ops port once, when the pod is first seen (a pool's size is configuration, fixed for a pod's life); a pod whose metrics cannot be read yet is asked again in the next sample. Held by `TestEvidenceRecordsEachPoolsSizeAndTheMemoryOfTheConnections` ([evidencedb_test.go](../../internal/tools/ciworkflows/evidencedb_test.go); stand-ins for `kubectl` and `psql`, no cluster); the first file of a cluster comes from the next kind leg that records evidence |
| `secrets.tsv` | Every Secret of every namespace at the start (`start`) and at the end (`end`): `resourceVersion`, creation time, `uid` and the managers that wrote it. Names and metadata only; no value is read |
| `secrets-watch.log` | The watch of the Secrets: first the list at the start, then one line per change with the time it was seen |
| `events.tsv` | The Kubernetes events of every namespace (time, namespace, object, type, reason, count, message), from the watch, so events older than the cluster's hour of retention are in it |
| `pods-final.txt` | `kubectl get pods -A -o wide` at the end |
| `kept-pod-logs/` | Gzipped logs, one per container instance, `<namespace>_<pod>_<uid>__<container>__<n>.log.gz`: of the pods that were deleted or evicted during the run (their uid is no running pod's at the end) and of every pod of the secrets operator (`internal-secrets-operator-system`) and of cert-manager. Lines are the kubelet's own format (time, stream, flag, text) |

How to read one:

0. **Who of Test and Release ran beside it?** A leg of the nightly on `large` carries `neighbours.md` beside `evidence/` (and in its job
   summary): the jobs of every push's run whose time on a `large` or `self-hosted` runner overlapped its test step, with the minutes
   inside the window ([A code push during a nightly](releasing.md#a-code-push-during-a-nightly), Q-ARCH-1062). Kind legs there are the
   first neighbours to look for in step 2; with none, a stall is more likely the leg's own.
1. **Was the machine starved?** The `total_us` columns count stall microseconds, so the difference of two rows is the stall inside that window, whatever
   the ten-second average smooths. A second of `some` close to 1,000,000 microseconds means a runnable task waited the whole second.
   ```shell
   awk -F, '$2=="host" { if (p != "") printf "%s cpu some %6.0f ms in %.1f s  load1 %s\n", $1, ($4-p)/1000, ($1-t)/1000, $11; p=$4; t=$1 }' samples.csv
   ```
   Replace `host` by `node:quader-worker` to see which node carried it (a node's cgroup has pressure of its own: look for the node that is far above the others). `mem_`, `io_` and `cpu_full` are the same arithmetic with columns 8, 19 and 6.
   A node's `cpu_full` (every task of the node waiting at once) far above a tenth of its `some` means the node as a whole got no CPU, which a busy pod inside it does not cause.
2. **Who used the CPU?** The difference of two `cpu_usage_us` over the time between them is the number of CPUs in use. `host` is the whole machine, the sum of the
   `node:` rows is the leg's kind cluster. The rest depends on the class (the first line of `README.txt` says which):
   - `self-hosted`: `cg:kubepods` is the runner pods (the small jobs' compilers and tests, and the `large` legs), `cg:docker` every `self-hosted` job's container
     on the machine, and `cg:docker` minus the leg's containers (the `node:` rows, and the `cgd:` rows that `containers.tsv` names) another leg's kind nodes and builders.
   - `large`: `daemon:parent` is the leg's containers (kind nodes, k6, helpers) and nothing else, `daemon:pod` that plus the `runner` and `dind` containers,
     `cg:kubepods` minus `daemon:pod` the other runner pods (small jobs and the other `large` legs), `cg:docker` the `self-hosted` jobs' containers and image builds.
   ```shell
   awk -F, 'NR > 1 && $22 != "" && $2 ~ /^(host|cg:kubepods|cg:docker|daemon:|node:)/ { k = int($1/10000)*10 " " $2; if (!(k in t0)) { t0[k] = $1; u0[k] = $22 }; t1[k] = $1; u1[k] = $22 }
     END { for (k in t0) if (t1[k] > t0[k]) printf "%s %5.1f\n", k, (u1[k]-u0[k])/(t1[k]-t0[k])/1000 }' samples.csv | sort -k1,1n -k2,2
   ```
   (per 10 s and source, the epoch second and the CPUs in use; the `node:` rows together are the leg's cluster). A stall in which `cg:kubepods` or the
   neighbours' share rose while the leg's own fell is a neighbour's; one in which the leg's own CPU rose to what the machine had is the leg's. `members` of `cg:kubepods`
   and `cg:docker` counts the neighbours, `cpu_steal_us` of `host` the hypervisor's share.
3. **Did a pod run out of memory?** `pods.csv`: a rising `oom_kill` names the pod and the 5 s in which it was killed; the columns before it say what filled the
   limit (`mem_anon` the process, `mem_sock` the socket buffers of its connections, `mem_file` page cache, which the kernel reclaims first).
   On `large` the whole leg also has a limit, its runner pod's: `README.txt` gives the pod's `memory.peak` against its `memory.max`, `pod-memory.csv` the series.
   `oom_local` above 0 means that limit was hit; `oom_kill` counts every kill below the pod, those at a kind pod's own limit included (which `pods.csv`
   also shows). `docker_mem_current` against `mem_current` is the leg's containers' part of the pod. A pod at its limit is not yet in danger: page cache
   (`mem_file` less `mem_shmem`) is given back when something needs the room. What the kernel cannot give back without swap is `mem_anon`, `mem_shmem`,
   `mem_sock` and `mem_kernel` less `mem_slab_reclaimable`; `README.txt` gives its peak and the anonymous peak, and that sum against `mem_max` is how near
   the leg came to an OOM at the pod's limit. The two peaks need not fall into the same sample, and the sum still counts dirty page cache as reclaimable.
4. **Did the edge hold connections?** `grep edge: samples.csv`: `edge_curr_conns` is the process's current connections (about 800 per edge pod under the k6 load of the
   npm HA tests, about 50 while k6 runs at 100 requests/s on kind), `edge_idle_pct` falls when HAProxy itself is busy or gets no CPU. About 1,800 connections open as in F-124 reads here as a column, with the minute it began.
5. **Was a Secret written again?** Compare `start` and `end` in `secrets.tsv`: the same name with another `uid` or a changed `resourceVersion` was written during the run;
   `secrets-watch.log` gives the second, and `writtenBy` the manager (the secrets operator or cert-manager). Then read the operator's log in `kept-pod-logs/` for the
   same second, and `events.tsv` for its restarts, leader elections and the Certificate events around it (F-127).
6. **Which pod was lost and what did it say?** `events.tsv` names the pod (`Killing`, `Evicted`, `Unhealthy`) and its file in `kept-pod-logs/` has the last lines. A pod that is still
   there at the end is in the failure step's `e2e-cluster-state-<set>` artifact instead (`deploy/dev/cluster-logs.sh`).

What it does not show: a stall inside a single pod that the nodes' cgroups do not see (the pods have no CPU limits on kind, so throttling is not part of it), beyond
its CPU time in `pods.csv`; which runner pods or jobs the neighbours were (the cgroups carry pod uids and container ids only: the job list of the runs in the window, with
`started_at`, `completed_at` and `runner_name`, names them, and the runner cluster's `Scheduled` events give their node for an hour);
on Docker Desktop the `cg:` rows are the VM's and have no neighbours; on `self-hosted` the daemon's parent is shared, so `containers.tsv` is the only
way to tell the leg's `cgd:` rows from a neighbour's and there is no pod memory to record; the search for the daemon's parent stops at six levels below
the root (the `large` layout is five); 
the edge's timestamps have whole seconds because its image's `date` has no more; the log copy polls every 2 seconds, so a log that the kubelet removes within
2 seconds of its last write, or past the 32 MiB cap or after a rotation, is incomplete; a node on cgroup v1 or a kernel without pressure information leaves those columns empty;
a replaced edge pod ends its series and the next one starts a new `edge:<pod>`.

## The driver

[test/e2e/cmd/driver](../../test/e2e/cmd/driver) runs in the pod `quader-e2e-driver`, which `e2e.sh`
creates from the worker Deployment's pod template: the same ConfigMap (`/etc/quader/quader.yaml`), the same
Secrets, the same security contexts, no probes, no ports. It carries `app.kubernetes.io/name=quader` and
`quader/serve=true` because the Valkey NetworkPolicy admits those pods, and the component label `e2e-driver`, which that
policy names beside `api`, `packages` and `worker` and which no Service, PodDisruptionBudget or spread constraint selects. It runs on the control-plane node, so a
drain of a worker node never evicts it. Its connections are named `quader:e2e-writer-…`, `…e2e-follower-…`
and `…e2e-probe-…` with role `web`: it claims no job and holds no lease.

| Command | What it does |
|---|---|
| `driver load -duration d` | each second: write a change to the area `cache` through peer A and enqueue a `system.probe` job (one step). Peer B follows the change log like a second `web` replica and measures when a cached value that the change names is evicted (**P-13**). The pick-up of the jobs (**P-14**) is the database's `started_at` minus `created_at`. The summary splits the samples by whether Valkey was up at the start and at the end |
| `driver stop` | ends a running `load` after its tick |
| `driver probe -steps n -interval-ms m` | enqueues one long `system.probe` job and prints its id |
| `driver job <id>` | prints the job row: state, attempt, checkpoint, result |
| `driver info` | prints `cluster.epoch_poll_interval`, `jobs.poll_interval` and `database.retry.max_elapsed` |
| `driver links on\|off` | writes the switch of the delivery by signed links of the object store through the store the management API's operations will write through ([internal/downloadlinks](../../internal/downloadlinks/store.go)): on with `minSize` 0, or off; the change area reaches every replica within 2 s ([storage.md](../spec/storage.md) Q-STOR-353) |
| `driver overwrite <sha256>` | writes other bytes of the same length over the blob's object on the first connection, as a principal who can write the bucket could ([the signed links' cases](#the-signed-links-cases)) |

### The `system.probe` job kind

A job that persists its cursor every second has to exist in the release image: workers only run kinds
they know. [internal/jobs/probe.go](../../internal/jobs/probe.go) registers `system.probe` (default queue,
three attempts): it counts `steps` steps of `interval_ms`, saves a checkpoint and the progress after every
step, and records in the checkpoint which workers carried it (`hops`) and the step each later worker
resumed from (`resumes`). It touches no table but its own job row. Nothing enqueues it except a caller
with write access to the job table. The driver declares the same kind and args on its side of the wire,
without importing the handler.

## The tests

Each subtest name carries the requirement IDs (the coverage generator reads them from `go test -json`) and
the exit criterion.

| Criterion | Test | What it checks |
|---|---|---|
| E0.3 | `TestE03DevProfile` | two `api`, three `packages`, two `worker` and two pool `vuln` pods Ready, every pod's `:8081/readyz` 200 (through the API-server proxy), `/system/replicas` lists each pod under its `roles` entry (the pool's with `pool` `vuln`), `/system/ping` is `OK` through the Ingress; two PostgreSQL instances, two Valkey pods, three Sentinels. The 15-minute budget is measured by `make dev-up` itself (below) |
| E0.4 | `TestE04MigrationFailure` | `helm upgrade` with a migration credential whose password is wrong. The Job fails for that real reason (SASL authentication, `28P01`); `helm upgrade` fails naming the Job; ping answers 200 throughout; no pod is replaced and no Deployment's generation changes; the release is `failed`; the repairing upgrade succeeds and the checks of E0.3 pass again |
| E0.6 | `TestE06Lease` | the scheduler lease is read from `pg_locks` (class 1, object 1) joined to `pg_stat_activity` (`quader:<pod>:lease`), sampled every 200 ms from one psql session. One holder, a worker; no lease connection and no job lock of an `api` or `packages` replica. Then two faults: force-delete, and SIGKILL of the process |
| E0.7 | `TestE07PodSecurity`, `TestE07NetworkPolicy` | the namespace enforces `restricted`, the pods run, a privileged pod is refused; from another namespace `:8080` of an `api` pod answers and `:8081` does not |
| E0.11 | `TestE99Scatter` | switches to `scatter`, runs the E0.3 checks and the Valkey connection check, 60 sequential requests reach three replicas 20 times each, k6 at 100 requests/s records only 200 spread evenly over the three |
| E0.12 | `TestE12Valkey` | `CLIENT LIST` on the primary; three new replicas started from the packages template with a wrong `primary_name`, a wrong password and an unreachable Sentinel (a replica holds its first readiness for Valkey's first answer for `valkey.startup_answer_timeout`, [Q-HA-293](../spec/ha-and-helm.md#q-ha-293--a-replica-waits-for-valkeys-first-answer-before-its-first-readiness-for-a-bounded-time); one that becomes ready with the Valkey check `timeout`, `connecting` or `no_sentinel` got no answer for that long and could not see its fault, and the wrong-primary and wrong-password cases then run again with a new replica, up to three times; the unreachable-Sentinel replica runs with the bound at 5 s, so the case keeps its time, and carries the component label `vuln-scanner-trivy` without the release's instance label, so the profile's Valkey policy drops it and the case shows that a scanner pod reaches no Sentinel, Q-HA-344; the other replicas carry the component `e2e-replica`, which that policy admits); each is deleted with its normal grace period and the test waits until the registry no longer lists it, because a row of a serving role left to go stale counts towards the `n` that every fallback rate-limit share divides by (R-ARCH-034) and refused the transfer loop of E0.14 in the test that follows |
| E0.13 | `TestE13Failover` | `faultRun`: k6 + driver `load` + a monitor of `/healthz` and `/readyz` of every replica run while the fault is injected: `failover.sh`, `pg-kill.sh`, `pg-stop.sh 30s`, `valkey-failover.sh`, `valkey-kill.sh`, `valkey-outage.sh 60s` |
| E0.14 | `TestE14Drain` | see below |
| E0.15 | `TestE15TLS` | see below |
| E0.16 | `TestE16Endpoint` | see below |
| E1.1 | `TestE1_01Login` | see [M1 tests](#m1-tests) |
| E1.8 | `TestE1_08RateLimits` | see [M1 tests](#m1-tests) |
| E1.11 | `TestE1_11Scatter`, `TestE1_11Journeys` | see [M1 tests](#m1-tests) |
| E1.13 | `TestE1_13Transfers`, and the loop in `TestE14Drain` | see [M1 tests](#m1-tests) |
| E1.14 | `TestE1_14Exposure` | see [M1 tests](#m1-tests) |

### E0.6: the two faults

`kubectl delete pod --grace-period=0 --force` does not crash the process: the kubelet still delivers
SIGTERM, the replica shuts down cleanly and **deletes its own row** ([R-OPS-003](../spec/operations-and-observability.md):
"on a clean shutdown the replica deletes its own row"). The roadmap's wording, that the registry shows
the deleted pod `"lost": true`, can therefore only be observed after a process dies without cleanup. The
test runs both: the force-delete (the lease moves, the row is gone, the replacement is listed) and a
SIGKILL of the container's process through the container runtime of the node (`crictl inspect`, `kill -9`),
after which the kubelet restarts the container in the same pod. The registry then shows the dead
instance `lost` once its heartbeat is older than `system.heartbeat_stale_after` (30 s), and the new
instance beside it. The lease goes to whoever asks first: the other worker, or the restarted or
replacement pod. The test asserts that it moves, to a live worker, with never two holders in 200 ms
samples, and logs who took it.

### E0.13: pass and fail

The criterion counts the client's view. `only200` fails on any non-200, on fewer than 95 % of the
expected requests, and on `dropped_iterations` (k6 could not keep its rate). k6 waits 45 s for an answer, longer than
`database.retry.max_elapsed` (30 s), so a request the server holds ends as the server's answer and not as
a client timeout. For the PostgreSQL cases the test checks the status set (503 only), the time of the
last failure against `retry.max_elapsed` and that no failure follows the recovery. For Valkey it checks
that `/readyz` is 200 on every replica at every sample, that every change reached the follower and every
job ran, and that the p99 of the propagation and of the pick-up stay under `epoch_poll_interval + 1 s` and
`jobs.poll_interval + 1 s`, which are the bounds without Valkey.

The monitor reads the replicas through the API server (`/api/v1/namespaces/quader/pods/<pod>:8081/proxy/…`),
so the answer is the pod's own, not a Service's. The first four non-200 answers of each pod (status and body, so the failing
check or the transport error) go to the test log, and `runLoadFault` keeps the pod's log (`kubectl logs --timestamps`, since a
minute before the load) on its first failing sample, then every fifteenth, and at the end, with the previous instance of a
restarted pod, under `.out/e2e/podlogs-<fault>/` ([monitor_test.go](../../test/e2e/monitor_test.go)): a later fault deletes
or replaces pods, and a container killed by its liveness probe takes its log with it.

Before it injects the fault, `runLoadFault` reads what k6 has written in the warm-up. A request that already broke the load's own
condition (a status other than `2xx` and `304`, a connection error, other bytes than were published) means the cluster was not
healthy before the fault: the test stops the load and fails there with `the cluster was not healthy before the fault, which was not
injected`, the count, the statuses and the warm-up's p99, and the fault is not injected
([Q-HA-305](../spec/ha-and-helm.md#q-ha-305--a-stall-of-the-kind-nodes-is-told-apart-from-a-neighbours-load-and-a-fault-test-does-not-start-on-a-sick-cluster)).
The verdict is the one the end of the run would give, since the warm-up is part of the run; what changes is the cause in the
message, and a fault's conditions are never judged against a baseline that is itself the failure. The one exception is the node loss of
`ha-suite`, which tolerated k6 failures until 10 s after the replacements were ready, the warm-up included: a failure before the node is
lost now fails it. Then read the window in
the evidence ([Reading a stall](#reading-a-stall)).

### E0.14

1. Pick the node ([drain.sh --pick](../../deploy/dev/drain.sh)): a worker node with an `api`, a `packages` and a `worker`
   pod, not the PostgreSQL primary's: CloudNativePG switches the primary over as soon as its node is cordoned, which ends
   every connection and job lease (Test and Release run 42406831768: every probe job ran a second attempt). When the only
   such node is the primary's, `failover.sh` moves the primary first. The drain evicts only the release's pods
   (`--pod-selector`), so the standby that then stays on the node, Valkey and the object store keep running, as
   R-HA-059's acceptance test has them on other nodes: an evicted synchronous standby held every commit about 6 s until
   CloudNativePG dropped it (`dataDurability: preferred`), and five uploads queued on one row lock met the lock timeout
   (`503 database_timeout`, run 42402849059).
2. Start a watch on the Quader pods (every transition with its arrival time), stream the logs of the pods
   that will be drained, start the driver `load` and k6.
3. Enqueue six `system.probe` jobs of 150 steps at 1 s, so that both workers run some.
4. `drain.sh <node>`: `kubectl drain --ignore-daemonsets --delete-emptydir-data`, wait for the rollouts,
   uncordon.
5. Every job must end `succeeded` with `attempt` 1 and 150 steps. A job that has more than one hop must
   have resumed at a step strictly inside the run. At least one job must have moved.
6. k6: only 200, no connection error, no dropped iteration. No container with exit code 137 or
   `OOMKilled` since the watch started. The kubelet's events for the drained pods hold no SIGKILL, no
   `FailedKillPod`. No Quader pod Pending longer than 60 s.
7. The registry after the drain (`checkRegistryAfterDrain`, R-OPS-003, R-UI-038, Q-OPS-210): the rows are followed by instance UID,
   taken from the live rows of the drained pods before the drain, because a pod restarted in place keeps its name and the row of
   its killed process stays lost under it for 24 h (F-146: the `SIGKILL` case of `TestE06Lease` had killed the worker this drain
   evicted). A drained process's row is deleted or, if left, in the state `draining`; within 60 s no drained process is listed,
   no row is lost that was not lost before the drain, and `api`, `packages` and `worker` each have a ready replica, so the status
   screen's header is not red. A row left in another state fails the test with one of two messages: the database answered during
   the shutdown (a defect), or the drained pod's own log says that the database answered neither the mark nor the deletion during
   its whole shutdown (Q-HA-310, an outage of the test cluster).
8. The endpoint-removal time of the edge, measured and held to the drain delay ([below](#the-endpoint-removal-time-of-the-edge)).

The dev profile gives the worker a `terminationGracePeriodSeconds` of 60 (the chart default is 300), so a
worker whose job outlasts the shutdown budget releases it 29 s after the signal (the drain delay of 15 s makes the shutdown
timeout 40 s, and the release comes 15 s before the close deadline at 44 s) and stops right after, and the test does not wait 5
minutes. The edge is not part of the system under test: HAProxy Ingress runs two replicas on the control-plane node, which
no test drains. With one replica on a worker node, the drain reset the client connections of the evicted
edge pod (25 connection errors in the first measured run, with the previous controller).

### The endpoint-removal time of the edge

R-HA-059 rule 4: `health.shutdown_drain_delay` must exceed the time the edge needs to stop sending requests to a pod whose readiness
flipped. All three drain tests measure it with the helpers in [drain_measure_test.go](../../test/e2e/drain_measure_test.go)
([Q-HA-110](../spec/ha-and-helm.md#q-ha-110--how-the-drain-test-measures-the-edges-endpoint-removal-time)):
`TestE14Drain` (set `push`, `drain`; prefix `drain-`), `TestDrainRoles` (set `drain-roles`; prefix `drain-roles-`, a stream per pod
of the role before its first eviction) and the drain of `TestNPMHA` (prefix `npm-drain-`).

1. `streamPodLogs` starts a `kubectl logs -f --since=10m` per pod that will be evicted, into `<prefix><pod>.log` of the artifacts,
   so that the log outlives the pod.
2. After the drain, `checkEndpointRemoval` reads each log with one clock, the pod's own: the line `shutting down` is the readiness
   flip (the process sets the drain state right after it), the line `draining` carries the delay it waits, and every
   `"log":"request"` line of a client listener (not `ops`, the kubelet's probes) is a request whose arrival is its stamp minus its
   `duration_ms`. The sample of a pod is the arrival of the last request after the flip, counted from the flip. A pod with no
   request after the flip whose flow was steady up to its last request (one in each of the four half seconds before it) and whose
   last request came at most 1 s before the flip gives a negative sample, that request's distance before the flip: the edge had
   stopped before the pod's `SIGTERM`. The rule is [test/e2e/drainsample](../../test/e2e/drainsample/drainsample.go), without the
   build tag, so `go test ./test/e2e/drainsample/` checks it on the logs of the runs below without a cluster.
3. The samples go to the test log (`endpoint removal of <pod> (<role>): the last of N requests after the readiness flip arrived
   X after it, drain delay Y`, or `…: -X, no request after the readiness flip, a steady flow until the last request X before it`)
   and to `<name>-endpoint-removal.json` (`e14-drain`, `e14-drain-roles`, `npm-ha-drain`) with the samples, the pods without one
   and why (no flip, no client request, a flow that was not steady, or one that ended more than 1 s before the flip) and the
   longest time.
4. The test fails when `delay < longest + 1 s` ([Q-HA-113](../spec/ha-and-helm.md#q-ha-113--what-the-drain-test-fails-on)): the
   listener accepts until the delay ends, so a delay that is too short shows as requests until its last moment, and the second of
   silence is what tells "the edge had stopped" from "the listener closed first". A pod without a sample (workers, which have no
   client listener; `packages` in `TestE14Drain`, which gets 4 requests/s) is no failure; a run in which no pod has one fails,
   because then the rule was not tested.

Measured (the longest time from the readiness flip to the last request that reached the pod, the dev profile's HAProxy Ingress):

| Run | api | packages |
|---|---|---|
| Actions `e2e-artifacts-push`, `TestE14Drain`, the runs 42057547730, 42116230650, 42121742101, 42131510743 | 0.15, 0.15, 0.18, 0.16 s | 1.79 s (9 requests after the flip), no request after it in the other three |
| Actions nightly dispatch 42126196109, drain variant A of `TestNPMHA` under 150 requests/s | no request after the flip | 0.98 s (54 requests) |
| Local, idle host, `make e2e SET=drain` 2026-11-06 | 0.14 s (7 requests) | no request after the flip |
| Local, CPU-starved host (load average 16 to 27 on 20 CPUs, kubectl answering `TLS handshake timeout`), `make e2e SET=drain-roles` 2026-11-06 | 13.4 s (the first pod: about 100 requests/s for 10 s, then 9 queued requests at 13.4 s), 1.3 s (the second) | not reached |
| Actions 2026-11-29: `e2e (push)` of run 46312963994 and `e2e (drain-load-e)` of the nightly 46251758976, the two runs of that day that failed on it | no request after the flip: 52 requests/s until 118 ms before it; HAProxy disabled the pod 206 ms after its deletion, the kubelet's `SIGTERM` came 321 ms after it | no request after the flip: 225 requests/s until 30 ms before it |

The first two Actions rows come from the logs of the pods that the tests kept before this measurement existed (`--tail=-1`), read with the same
rule. The chart default of 5 s ([Q-HA-111](../spec/ha-and-helm.md#q-ha-111--the-default-of-healthshutdown_drain_delay)) is 2.8
times the longest time on the runners; the dev profile keeps 15 s for hosts like the CPU-starved one
([Q-HA-112](../spec/ha-and-helm.md#q-ha-112--whether-the-dev-profile-keeps-its-drain-delay-of-15-s)). The two local `drain-roles`
runs of 2026-11-06 ended on the host's load before the measurement (`TestDrainRoles` calls `kubectl` for the pods of a role and a
`TLS handshake timeout` ends it with `t.Fatal`), so `e14-drain-roles-endpoint-removal.json` has not been written by a green run yet; the
nightly run is its first.

HAProxy Ingress takes a pod out when its deletion marks the endpoint terminating, not when the pod flips its readiness at `SIGTERM`.
Where the kubelet signals later than the edge reacts, the edge has stopped before the flip, the case rule 4 guards against cannot
occur, and the pod's sample is negative. Until the revision of Q-HA-113 on 2026-11-30 such a pod gave no sample, and the two runs of
the last row failed as "measured nothing"; with the rule of step 2 they measure -118 ms and -29 ms.

### E0.15

`TestE15TLS` has two subtests.

1. **Plaintext is refused.** A pod of the namespace `default` sends a plaintext `GET` to `:8080` and `:8081` of a packages
   pod and to the object store (`http://quader-s3.quader.svc:9000/`). The listeners answer `400` (net/http's "Client sent
   an HTTP request to an HTTPS server") or nothing; any `200` fails the test. (Valkey's plaintext port is 0, checked by
   E0.12. PostgreSQL's plaintext refusal is a CloudNativePG default that this suite does not probe.)
2. **The listener certificate is renewed under load.**
   - Per Quader pod (two api, three packages, four worker) an *ephemeral container* with the pinned openssl image
     (`OPENSSL_IMAGE`, same user as Quader, `--target=quader`) looks at the certificate file every 100 ms with shell builtins
     and, from a change of the file until both listeners serve it, reads every 100 ms ([Q-HA-292](../spec/ha-and-helm.md#q-ha-292--the-502-bursts-at-the-edge-are-not-dropped-syns-the-certificate-probe-of-e015-no-longer-spends-the-nodes-cpu): a probe that started five `openssl` processes every 100 ms took more CPU than the installation). It reads the serial of
     `/var/run/secrets/quader/tls/tls.crt` as the kubelet mounts it into the Quader container (read through
     `/proc/1/root`), and the serial `openssl s_client` receives from `127.0.0.1:8080` and `:8081` of that pod. It logs
     a line with the kernel uptime whenever one of the three changes, so *file arrival* and *served* are timed by the
     same clock inside one pod, which is what `reload_interval` bounds. (A worker serves `:8081` only.)
   - k6 runs through the edge with 100 clients that each start their next request a second after the last one
     started (`startK6Closed`, `LOOP=closed` in [load.js](../../test/e2e/k6/load.js), Q-HA-288): at most 100 requests and
     connections are open, so a stall of the cluster slows the load down and does not pile it up (the open loop held
     about 1,000 connections at the edge). After 20 s the test triggers the renewal the way `cmctl renew`
     does on each kind's `Certificate` (`quader-tls-api`, `-packages`, `-worker`, the chart's): it adds the `Issuing` condition to
     its status (a JSON patch on the status subresource; `privateKey.rotationPolicy: Always` makes it a new key too), and each pod
     is compared with the new serial of its own kind's Secret.
   - Asserted: k6 only `200`, with all 100 clients accounted for at every instant from the trigger until the last pod served the
     new certificate and every api pod answering in that window (`clientsRanThrough`, `replicasServed`; the number of requests
     of a closed loop follows the speed of the answers and is not asserted, Q-HA-291); on every pod the new serial is served within
     `server.tls.reload_interval + 1 s` (2 s + 1 s from the dev values) of the file changing, on both listeners;
     `quader_tls_reloads_total{kind="listener"}` rose and `quader_tls_reload_errors_total` did not; pod UID, restart
     count and `process_start_time_seconds` of every pod are unchanged.
   - A request that k6 has not been answered when the test stops it ends as `context canceled` with status 0. Only
     those started in the last two seconds are set aside (the harness's own doing); an older one was unanswered for more
     than two seconds and fails the row. In run 42839263211 that was a stall of the whole cluster for the last 10 s of
     the load (Q-HA-288).
   - The kubelet needs up to about a minute to refresh a Secret volume; that part is not bounded by Quader and not
     asserted, only logged (`everywhere_after_s`).

### E0.16

`TestE16Endpoint`: the second endpoint `customers` (listener `:8443`, host `packages.quader.localhost`, wildcard
`*.packages.quader.localhost`, surface `packages`, own certificate and wildcard pair, own Ingress; see
[local-profile.md](local-profile.md#the-second-endpoint)).

- Through the edge (`TLS` to the published port, name resolution bypassed, verified against the dev CA for the real
  name): `packages.quader.localhost` and a host under the wildcard get the endpoint's edge certificate by SNI, and
  `localhost` the default one; `/ui/`, `/`, `/files/…`, `/api/v1/system/ping`, `/api/v1/system/replicas` and an unknown
  `/api/v1/` path answer, on both hosts, one identical `401` `credentials_required` (an endpoint admits no anonymous
  request, R-EP-010, Q-EP-10; the authentication stage runs before the routing, so the surface is not visible without a
  credential); the default endpoint's ping still answers `200`.
- On the endpoint's Service, from a pod in `default` (no trusted proxy): `Host: localhost` answers `421`, also with
  `X-Forwarded-Host: packages.quader.localhost`, and an IP literal as host answers `421`; the endpoint's own hosts
  answer the same `401` `credentials_required` with identical bodies on `/ui/` and a management API path; the TLS listener of the pod hands out the exact pair for the exact host and the
  wildcard pair for a host under the wildcard (serials compared with the two Secrets).
  The `421` is tested here and not through the Ingress because HAProxy Ingress routes by `Host`: a request with the
  default endpoint's host goes to the default backend.
- `quader_http_requests_total` carries both `endpoint` values and `quader_endpoint_listener_up{endpoint="customers"}` is 1.

## The cut into roles (phase 6a)

The dev profile runs every role ([values-dev.yaml](../../deploy/dev/values-dev.yaml)): `api` 2 replicas, `packages` 3, `worker` 2 and a
worker pool `vuln` of 2 (the Deployments `quader-api`, `quader-packages`, `quader-worker`, `quader-worker-vuln`; the Services `quader-api` and
`quader-packages`; the endpoint `customers` has `quader-ep-customers` for the packages pods and `quader-api-ep-customers` for the api pods). The scatter
profile makes `api` 3 as well. The chart renders no Deployment `quader-web` and no Service `quader`
([Q-HA-315](../spec/ha-and-helm.md#q-ha-315--the-charts-upgrade-bridge-across-the-cut-is-removed-the-binary-keeps-the-role-web-for-development-and-tests)).
The sizing and the PostgreSQL `max_connections` of 400 (the chart's budget is 303, 323 in the scatter profile) are
[Q-HA-87](../spec/ha-and-helm.md#q-ha-87--the-dev-profiles-sizing-of-the-roles-and-its-postgresql-connection-budget).

**How a test names a role** ([Q-HA-89](../spec/ha-and-helm.md#q-ha-89--how-the-end-to-end-harness-addresses-the-roles)). A request of the other role's
family answers the `404` of an unknown path at the pod, so a helper over both roles would send half of its requests to the wrong pods.

| Helper ([env_test.go](../../test/e2e/env_test.go), [m1_env_test.go](../../test/e2e/m1_env_test.go)) | What it is |
|---|---|
| `selAPI`, `selPackages`, `selWorker` | label selectors of the role's pods; `selWorker` holds the main worker and the pool `vuln`; add `quader/pool=` (empty) or `quader/pool=vuln` for one Deployment |
| `selServing`, `selQuader` | `api` and `packages` (the pods that open `:8080`); all three roles |
| `readyAPIPods`, `readyPackagesPods`, `readyServingPods` | the names of the ready pods |
| `apiForwards`, `packagesForwards`, `podForwardsOf(selector, port)` | port-forwards to the pods' listeners; the management API, sign-in and rate-limit tests use `apiForwards`, the package tests `packagesForwards`, the endpoint `customers` `podForwardsOf(selPackages, 8443)` |
| `waitServingSettled` | waits for the rollouts of `api` and `packages` |
| `awaitTokenRefusedOnPackagesPods` | a revocation reaches the packages pods within the bound of R-AUTHZ-028; the `revoke` helpers wait for `api` through the edge and call this for `packages` |
| `checkReleaseServes(api, packages, worker)` | E0.3's checks per role; the registry names each pod under `roles` and, for the pool, `pool` |

The npm and NuGet clients of the client pods reach the cluster through the edge (the in-cluster HAProxy Ingress, `QUADER_E2E_NPM_CLIENTS_TARGET`
and its NuGet twin), so the edge's path split between `api` and `packages` is exercised by every package test; `pinClient` and `nugetPin` pin a
client to one `packages` pod.

| Test | Criterion | What it checks |
|---|---|---|
| `TestE03Roles` (in the sets `default`, `push` and `full`) | E6a.5, R-HA-002, R-HA-037, R-ARCH-001 | every Deployment has its replicas ready; the registry lists each pod with its `roles` entry and the vuln pods with `pool` `vuln`; each role Service's EndpointSlices name the pods of its role alone and `sessionAffinity` is `None`; 90 requests of each family through the edge reach every pod of the role that serves the family and no other; with markers in the paths, package and raw-file requests appear in the access logs of the packages pods only and UI, sign-in and management requests in those of the api pods only (the logs are read since the start of the test, so a probe of another test does not count); at every pod, with an administrator token, a route of the other role's family answers the `404` of `/does-not-exist` with the same problem body |
| `TestE14Drain` (set `push`, `drain`) | R-HA-059 variant A | the node hosts an `api`, a `packages` and a `worker` pod; the E0.14 steps below |
| `TestDrainRoles` (set `drain-roles`, nightly) | E6a.6, R-HA-059 "A drain per role", [Q-HA-94](../spec/ha-and-helm.md#q-ha-94--the-load-of-the-drain-per-role) | in the scatter profile of the npm tests (three `api`, three `packages`, two `worker`, two of the pool `vuln`), each of `api`, `packages`, the main worker and the pool `vuln` is evicted pod by pod through the eviction API (repeated while the PodDisruptionBudget answers `429`), each after the replacement is ready, under k6 ping, the upload and download loop, a management call with a token every 250 ms, the driver's jobs and the npm load of `TestNPMHA` ([below](#drain-and-failover-under-npm-load): eight `npm ci` loops, a publish every 10 s, k6 at 120 requests/s of npm documents and tarballs, `npmHAFx` and `startNPMLoad` reused) paced as every HA leg's (each loop starts a command at most every 32 s, so the loops' rate does not follow the server's speed, [Q-HA-563](../spec/ha-and-helm.md#q-ha-563--the-npm-load-of-the-ha-legs-is-paced-and-its-k6-tarballs-are-small), which followed [Q-HA-512](../spec/ha-and-helm.md#q-ha-512--the-npm-ci-loops-of-the-drain-per-role-start-a-command-at-most-every-11-s)) and `npmLoadOpts.allDocuments`: k6 asks for the document of every package the fixture's lockfile locks (406: the 405 names of its 475 entries and the blob, against the 22 of `TestNPMHA`), because `npm ci` asks for tarballs only and a replaced `packages` replica has to render them again; the load runs 90 s to fill the replicas' caches, a warm-up of 2 minutes, the evictions, and 3 minutes after the last replacement is ready. k6 ping only `200`, no failed transfer or call; every `npm` command exits `0`, k6's npm requests only `2xx` and `304`, their p99 from the first eviction until 2 minutes after the last replacement is ready at most twice the larger of the warm-up's and the post-drain window's (from there until the load ends), and the p99 of the document requests on their own held the same way against the same windows' documents, but to at least 1 s ([Q-HA-542](../spec/ha-and-helm.md#q-ha-542--the-documents-bound-of-the-drain-per-role-is-at-least-1-s)) (the tarballs set the p99 of the mix; the rule is [test/e2e/drainp99](../../test/e2e/drainp99), without the build tag, so `go test ./test/e2e/drainp99/` checks it without a cluster, [Q-HA-497](../spec/ha-and-helm.md#q-ha-497--the-drain-per-role-holds-its-p99-to-the-larger-of-the-warm-ups-and-the-post-drain-windows)); every replacement `packages` replica answered at least half of the documents with `200`; every acknowledged publish installs; the log has the p99 per kind (all, document, tarball) for the warm-up, the drain window, the post-drain window and the phase of each role (its first eviction to its last replacement's readiness); the pods of the other roles keep names, UIDs and restart counts, no SIGKILL, nothing `Pending` for 60 s, four probe jobs of the main worker finish with `attempt` 1 and at least one resumed from its cursor on another worker. Not part of it: the `dotnet` loops and NuGet's share of k6, the long-transfer probes, a browser journey loop and an advisory sync per pod (Q-HA-94). Artifacts: `e14-drain-roles.json` (the numbers of the conditions), `npm-load-drain-roles.json`, `k6-npm-drain-roles/`, `k6-drain-roles/`, `k6-drain-roles-xfer/` |

**`TestDrainRoles` measured** (2026-11-05, `make e2e SET=drain-roles` on a kind cluster of an Apple-silicon laptop, arm64, 20 CPUs and
15.8 GiB for Docker, the release image built from the tree of the change, k6 asking for all 406 documents): the test 799 s, the set
14 minutes with the Docker build cache warm; ten evictions in 3 min 18 s; 1,130 `npm ci` and 73 publishes, all exit `0`, the
slowest 9.4 s, the 73 publishes installed; k6's npm requests 87,370 (`document 200` 53,477, `document 304` 1,134, `tarball 200`
32,759, nothing else, none dropped), 406 distinct documents. `npm ci` asks for no document: samples of 10 s every 30 s of the
`packages` pods' access logs during the run before it counted 52,707 tarball requests and 17 document requests with npm's user agent,
the latter during the fixture's build and at about the publish loop's rate.

| k6's npm p99 | warm-up (2 min after the 90 s of filling) | first eviction until 2 min after the last replacement | first eviction of `packages` until 2 min after its last replacement |
|---|---|---|---|
| all | 826 ms (14,252) | 842 ms (38,181) | 832 ms (20,489) |
| documents | 365 ms (8,907) | 397 ms (23,864) | 390 ms (12,806) |
| tarballs | 1,093 ms (5,345) | 1,091 ms (14,317) | 1,081 ms (7,683) |

Each of the three replacement `packages` replicas answered all 406 documents with `200` and counted 434 to 440 misses of
`format_renditions`, 812 to 818 of `merged_metadata` and 402 of `proxy_metadata_bytes`. A replacement's documents in its first 20 s
of serving had a p99 of 356 to 481 ms (p50 72 to 86 ms), against 373 to 377 ms (p50 67 to 70 ms) one to three minutes later: the
corpus documents are small, and a cold rendering costs little on this cluster. k6 ping 72,378 requests, all `200`; 2,884 uploads and
downloads, no failure; 2,069 management calls, none failed; the four probe jobs all moved and resumed (at step 45 or 83) with
`attempt` 1; the longest `Pending` 0.9 s; no SIGKILL. The host's load average was 21 to 29 during the run, which the test itself puts
there. The run before it, with the same test, ended 35 s into the evictions when the kind control plane stalled: etcd logged a
`slow fdatasync` of 6.8 s, the scheduler and the controller manager lost their leases, k6 got 1,482 request timeouts (45 s each) for documents and tarballs alike
and the harness's `kubectl` a TLS handshake timeout; the host's load average over 5 minutes was 33 at its end. Which process added
the load beyond the test's is not known.

With `TestNPMHA`'s 22 documents (the first run of the day, before `allDocuments`): mix 834 and 838 ms, documents 402 and 400 ms,
tarballs 1,063 and 1,108 ms in the warm-up and the drain window, which is why the documents are held to their bound on their own
([Q-HA-94](../spec/ha-and-helm.md#q-ha-94--the-load-of-the-drain-per-role)).

**The PostgreSQL primary's memory** (nightly of 2026-11-20, run 44828435420): the primary `quader-db-1` was OOM-killed at its limit of
1Gi when the drain of `packages` ran a fourth `packages` pod beside the three (the replacement's pool beside the evicted pod's). Every
request that needed the database waited about 16 s, on every replica at once: 2 s for the restart and crash recovery, then until the
startup probe let the pod back into `quader-db-rw` and the standby streamed again, because a commit waits for the synchronous standby.
The failure reads as a k6 p99 of 14 s against 197 ms and 168 tarballs answered `429 too_many_parallel_transfers` after 10 to 26 s: k6's
open arrival rate held about 200 tarball downloads per token in that window, the built-in profile Technical admitted 50 at a time then (1,000
since [Q-LIM-294](../spec/usage-and-limits.md#q-lim-294--the-built-in-parallel-transfers-are-set-from-a-measurement-of-the-clients)), and a
download beyond it waits `limits.parallel.wait` (10 s) and is then refused (R-LIM-024), which is the limit working as specified. The
`/api/v1/system/ping` of the ping load stayed below 40 ms throughout, and the host used 15 to 19 of its 32 CPUs before the wait and 2 to
5 during it: the runner did not stall, the pods waited. The run before (2026-11-19, run 44625277245) had come within 8 MiB of the
limit at the same step. When a drain leg shows a stall on every replica at the same second, `describe-quader.txt` of the cluster state
says whether a PostgreSQL pod was `OOMKilled`, and `evidence/pods.csv` holds its memory every 5 s. The limit is now 3Gi
([local-profile.md](local-profile.md), [postgres.yaml](../../deploy/dev/postgres.yaml)).

**Why a switchover does not meet the parallel transfers' limit** (read in the code on 2026-11-23, when the profile Technical held 50; 1,000
since Q-LIM-294). The reading that any hold of the
database longer than about 3.3 s puts a k6 token over its 50 parallel downloads (50 at 15 tarballs a second per token) assumes that a
held request holds a place; it does not. The place is a lease taken at the admission just before the status line
(`Engine.Admit` in [engine.go](../../internal/limits/engine.go), called by `edge.ServeItem` in
[content.go](../../internal/api/edge/content.go)), after every read of the database the download needs (the token, when its cache entry
expired; the item; the format's check and the checks of R-SIG-069, `itemStore.Serve` in
[ingest.go](../../internal/formathost/ingest.go)); after it the download reads the object store only, and its statistics and audit
event are buffered. A hold of the database therefore piles requests up in front of the admission, holding no place, while the downloads
already admitted finish. At the release the pile reaches the admission together: 50 per token are admitted, and the rest wait for a
place, asking once a second, up to `limits.parallel.wait` (10 s, `Engine.parallel`), before they answer `429`. So what refuses is not the
length of the hold but whether the pile streams within those 10 s: the hold times the load's 45 tarballs a second (of 1 to 5 MiB then, 128 to 640 KiB since [Q-HA-563](../spec/ha-and-helm.md#q-ha-563--the-npm-load-of-the-ha-legs-is-paced-and-its-k6-tarballs-are-small)), against
what the cluster streams. A switchover held the requests 6 to 9 s (270 to 405 tarballs, about 0.8 to 1.2 GiB over the three tokens),
which the cluster streams in 6 to 9 s at the rate it sustains under the load (45 tarballs of 3 MiB on average a second, about
135 MiB/s): inside the wait, the longest barely. The OOM kill above held them 16 s (720 tarballs, about 2.1 GiB, 16 s at that rate) on a
primary that was still recovering: beyond the wait, and the refusals came 10 to 26 s after the requests arrived, the hold plus the wait.
A longer switchover, or one under a load with larger tarballs, would be refused the same way. Not measured: how fast the cluster streamed in either window; the evidence of
those runs was not read. The limit behaves as R-LIM-024 specifies; nothing was changed.

The measured values further down this page were taken on the profile before the cut (one `web` Deployment) and are not re-measured; a
line that says `web` there names that profile.

## M1 tests

The tests of the access core run in the `scatter` profile. `useScatter` switches to it once per process (`up.sh` with
`QUADER_PROFILE=scatter`, three ready `api` and three ready `packages` pods), unless the cluster came up in it (`QUADER_E2E_PROFILE=scatter`,
the leg `access-long`), and `TestMain` returns to the profile the suite started from at the end, as `TestE99Scatter` does.
Subtest names carry the requirement IDs and the criterion, as the M0 tests do.

**The harness** ([m1_env_test.go](../../test/e2e/m1_env_test.go)):

| Piece | What it does |
|---|---|
| `api` | an HTTP client of the edge that sends a new connection per request (so the scatter profile's round robin shows in `X-Quader-Replica`), with a Bearer token or a cookie jar and the CSRF header; `rt` routes names to the edge's published port, to a port-forward for the test IdP's Service name and, for the per-address tests, to the `api` pods in turn. A first publish answered `503 shadow_check_unavailable` is sent again after its `Retry-After` (at most 10 s), twice at most, as npm's fetch layer retries a 503 (`sendDecided`); nothing was stored |
| `adminToken` | `quader admin service-account create e2e-admin --admin` and `quader admin token create` through `kubectl exec` into a worker pod: the bootstrap of a fresh installation. The account stays between runs, every run mints a token with `--replace`, which revokes the one of the run before (a second set on the same cluster, a restored database) |
| `adminAPI`, `withPacedWrites` | the client of that token, which every set's setup and most tests share. It waits out the token's write class of R-API-016 (burst 50, then 10 a second): a `429` whose `RateLimit-Policy` names `"write"` is sent again after its `Retry-After`, five times at most; any other `429` is returned. A setup sends its writes as fast as the host runs, and on an idle host of 20 cores the set `vuln` met the class (`create service account e2e-nuget: 429 rate_limited`, 2026-11-20); no test asserts that token's `429` (the write class is tested with tokens of their own, E1.8, E1.11). The set `vuln` waited a fixed 6 s after its setup for an empty window, and `pacedSATokens` had its own loop; both are gone |
| `browser.oidcLogin` | the authorization code flow with PKCE: GET `/auth/oidc/keycloak/start`, the redirects followed by hand, the IdP's login form (found by its form id) posted with the user's password from the Secret `quader-keycloak`, the callback, the redirect into the UI. The trace records every hop and the answers of the start and the callback, so a test sees on which replicas they ran. It is an HTTP client, not a browser ([Q-AUTH-79](../spec/identity-and-authentication.md#q-auth-79--how-the-end-to-end-tests-drive-the-browser-login-of-e11-and-disable-the-local-administrator)) |
| `apiForwards`, `packagesForwards` | a `kubectl port-forward` to every ready `api` or `packages` pod; a client that sends its requests to them in turn reaches the three replicas without the edge, from the address 127.0.0.1, a bucket of its own for the per-address limits of R-AUTH-038. Every test that exceeds such a limit uses it, so the edge address (the host, which every other test shares) keeps its budget. A forward is supervised: `kubectl port-forward` ends for good on the first connection through it that fails upstream (`lost connection to pod`) or when its stream to the kubelet breaks, (measured: a client that resets a connection through the forward, or a refused connection inside the pod, makes `kubectl` print `error: lost connection to pod` and exit; the listener is then gone for the next client), so the harness starts it again on the same local port, writes the end and its stderr to `.out/e2e/portforward-*.log`, and a client that finds the port closed in between (connection refused, nothing of its request sent) waits up to 30 s for the new process, then fails with that stderr. A request through one pod's forward that ends in a transport error is repeated over a new forward, twice at most, each repeat logged: a read by `getOverForward` or `safeOverForward` (GET, HEAD, conditional, Range), an idempotent write by `writeOverForward` (a PATCH with a JSON merge patch, R-API-013, or a PUT). The first attempt of a write may have been applied before the reset, so after a repeat `writeOverForward` reads the resource back and fails unless it shows the state the write sets (`ctlretry.StateShown`); a repeat answered 412 because the first attempt changed the ETag is accepted when the state is shown, and the resource read back is the answer. POST and DELETE are never repeated by these helpers, and a test that counts requests (the rate limits) sends once. A client bound to the parent test fails the parent when a subtest uses it: rebind it with `api.as(t)` (`replicaClients.as`) |
| `withValkeyStopped` | `valkey-stop.sh`, the criterion, `valkey-start.sh` (also after a failure) |
| `walkRetry` | a list read page by page; a 429 is waited out, because a walk with `limit=1` is more requests than the read class admits in a burst |
| `withWriteBudget` | a copy of a client whose writes are counted against the write class of its token: it reads `q` and `w` of the member `"write"` of `RateLimit-Policy` from the answers and fails the write that would exceed `q` before it is sent, with a message that names the budget ([Q-AUTH-188](../spec/identity-and-authentication.md#q-auth-188--the-write-cases-of-e111-each-get-a-token-of-their-own-and-a-guard-holds-them-to-the-write-budget)). It counts every write of the token, not those of one window, so it needs a token that no other client uses (`freshAdmin`) |

**The control clients and a broken forward.** The control client of a test upstream (`stubControl` in
[npm_env_test.go](../../test/e2e/npm_env_test.go): the npm, NuGet and advisory-source stubs) keeps one supervised
forward for the whole process, so a drain or a busy API server that breaks the forward's stream resets a call that is
in flight (the cleanup of `TestVulnLong_R_VULN_004_FullSyncDrainedMidRun` hit it), and a single connection through a
forward can end without an answer on a quiet cluster too (the setup of the `vuln` set lost a publish to the npm stub with
`EOF` in the nightly run 42002617340, and a readiness ping through a packages pod's forward with `connection reset by peer`
in run 42035411725, each failing every test of the set). The commonest way a forward ended was the clients' own TLS close:
a close_notify that reached a server's socket before the server closed it made the socket end in a reset, and kubectl
ends the whole forward on a reset of any one connection. Every harness client that may go through a forward therefore
closes its connections without close_notify (`quietTLS`, item 16 of the [findings](#findings-of-the-suite)). A call that failed on the transport (a reset, an end of
stream, a refused connection; never an HTTP status) therefore goes to a new forward, at most twice per call
(`overForward` in [m1_env_test.go](../../test/e2e/m1_env_test.go)): `forward.renew` ends a kubectl process that is
still the one the call started on, waits up to 30 s for the next one to listen on the same port, and the call goes out
again. Every repeat is logged (`t.Logf`) with the transport error and the start of the kubectl process it failed on, so
a run's log shows how often a forward broke. What is repeated:

- the idempotent control calls (`idempotentControl`: every GET and PUT and the POSTs to `reset`, `mode` and
  `records`);
- a publish to the npm or NuGet stub (`publish`, `nugetPublish`, through `publishVersion`). It is not idempotent: once
  the stub has the version, a repeat answers 409. A 409 of a repeat is a success only when the stub then lists exactly
  the version that was sent (`GET /-/stub/version`, uncounted; npm: name, version, dependencies, the integrity of the
  tarball the stub builds for them and every tag sent; NuGet: ID in its case, version, dependencies, listed, no
  deprecation or advisory), which means the attempt that broke had reached the stub. A 409 of the first attempt, or of
  a repeat when the stub lists other content, fails;
- the readiness waits of new repositories on every packages replica (`awaitReadableOnEveryReplica`,
  `nugetReadableOnEveryReplica`), whose GETs go through a forward per pod (`getOverForward`); the clock of the
  R-AUTHZ-028 bound keeps running across a repeat.

The rule itself is [test/e2e/ctlretry](../../test/e2e/ctlretry), without the build tag, so
`go test ./test/e2e/ctlretry/` checks it without a cluster; the read-back and its comparison are unit-tested with the stubs
(`TestServedVersionReadsBackAPublish`, `TestR_NUGET_027_ServedVersionReadsBackAPublish`), and
`TestVuln_SetupSurvivesABrokenForward` of the `vuln` set ([vuln_harness_test.go](../../test/e2e/vuln_harness_test.go))
kills the kubectl process of forwards of its own: after the connection to it was accepted (a control call, a publish and
a ping through a packages pod's forward are repeated on the new forward) and after the stub answered a publish (the 409
of the repeat is accepted with the npm and the NuGet stub, and refused when the stub lists other dependencies). Nothing
else through a forward is repeated: the requests of the tests themselves (an assertion or a measured load) and the one
to the test IdP are not known to be idempotent. The requests of the setup through the edge (repository creation,
policies, tokens, the task API) are not either: the edge is the kind port mapping, not a kubectl port-forward, and has
no forward to renew.

**Pacing.** The limits are the product's defaults (`api.rate_limits` read 50/s burst 200 and write 10/s burst 50,
`auth.rate_limit` 300 failures and 30 flow starts per minute and address). The classes of the API are sliding windows per
token (R-API-016: the read class admits 200 requests per 4 s, the write class 50 per 5 s, and a refused request counts too);
the answers name them in `RateLimit-Policy`. The dev profile raises only the anonymous class,
which no M1 test uses: the read and write classes are tested with tokens, the anonymous class has its bound in
`test/integration/api`. A test that spends a budget mints its own tokens and keeps each token within one window's budget. A
sleep between requests is a poor substitute: the 150 ms that R-API-052 slept covered only its patches, so on a fast cluster its
writes and those of R-API-014 (59 on one token) fit into one window, and two of five runs got a 429. The write cases of E1.11
(R-API-014 with 18 writes, R-API-052 with 41) therefore each have a token of their own under `withWriteBudget`; run on the dev
cluster on 2026-11-02 after the fix wave of phase 4, `make e2e SET=access-long` is green, 56 tests and subtests in 14 min 27 s
(E1.1 153 s, E1.11 310 s and its journeys 77 s, E1.13 295 s), with no write refused. The 100 browser
logins of R-AUTH-042 stay under the flow-start limit of the host's address, which counts per address and minute, not per token:
one starts every 66 s / `auth.rate_limit.starts_per_address` at most, the value read from the release's ConfigMap
(`startsPerAddress` of [e1_11_scatter_test.go](../../test/e2e/e1_11_scatter_test.go), the product's default where the release sets
none). At the default of 30 that is 2.2 s a login; the leg `access-long` installs with 120 (`helm_extra` of its matrix line), 0.55 s.

| Criterion | Test | What it checks |
|---|---|---|
| E1.1 | `TestE1_01Login` | alice signs in through the Ingress with the code flow and PKCE (the authorization request carries `code_challenge_method=S256`, `state`, `nonce` and the redirect URI of the edge; the realm enforces S256, so a completed exchange proves the verifier); created just in time (`origin: jit`, deleted before the test so the creation is observable); groups `team-web` and `platform-admins` from the claim `groups` through the rule `quader-(.+)`, bob only `team-web`. Logout: the answer names the IdP's end-session endpoint with `id_token_hint`, `client_id` and the post-logout URI; the browser follows it; the cookie of the ended session is refused on every replica within `auth.revocation_bound`; a second sign-in in the same browser needs no password before the logout (the control) and asks for it again after (R-AUTH-013: the IdP session ended). Local administrator: wrong password `401`, the generated password `204`, `isAdmin` via `break-glass`; `QUADER_AUTH_BREAK_GLASS_ENABLED=false` on the `quader-api` Deployment (R-AUTH-014: disabled): nine attempts over the three replicas get `403 local_login_disabled`, the earlier session `401 session_expired`; enabled again, the login works |
| E1.8 | `TestE1_08RateLimits` | R-API-016: 400 reads with one token get `429` with `Retry-After`, `rate_limited` and the `RateLimit` fields of class `read` after the burst of 200, a second token is not slowed; the write class likewise at 50, and a token whose write budget is gone still reads. R-ARCH-034: 1000 requests with one token round robin over three replicas are admitted 200 times, not three bursts, by all three, and the same on one replica (the burst starts once the edge reaches all three, and is repeated once with a new token when the edge lost one during it); with Valkey stopped the same bound holds (each replica's share, `quader_ratelimit_fallback{limiter="api_read"}` is 1 on all three), and sequential reads add no delay with the circuit open. The latency injection: `CLIENT PAUSE 4000 ALL` on the primary holds every check for `valkey.command_timeout`; exactly the 15 checks of `failure_threshold` 5 times three replicas are held, then thousands of fast requests. R-AUTH-038: 400 random well-formed tokens, Bearer and Basic alternating, are validated (401) 300 times and answer 429 after that, both kinds; a PAT used once before still works on all three replicas during the burst; 40 starts of the login flow get 429 from the 31st on; with Valkey stopped at most 300 validations and the 40 starts admit about 30 (each replica's share of 10), and `quader_ratelimit_fallback{limiter="auth.credential_failures"}` is 1 on each replica |
| E1.11 | `TestE1_11Scatter` | every list operation (repositories, users, groups, service accounts, tokens, policies, role bindings, audit events, exposure rules, jobs) walked with `limit=1` returns what one page of 500 returns (read before and after, no duplicate, served by at least two replicas); an `Idempotency-Key` replayed 15 times is `201` with `Idempotency-Replayed: true`, the stored body and `Location`, from all three replicas, the same key with another body is `422 idempotency_key_reused` (R-API-051); a write on one replica is read back at once on the others, 24 times, and a new repository takes uploads on all three replicas at once (R-API-052); each of these two cases writes with a token of its own under `withWriteBudget` (18 and 41 writes, [Q-AUTH-188](../spec/identity-and-authentication.md#q-auth-188--the-write-cases-of-e111-each-get-a-token-of-their-own-and-a-guard-holds-them-to-the-write-budget)). R-AUTH-042, in three modes (Valkey up with 50 browser logins, Valkey stopped for its whole duration with 25 and every pod `degraded: valkey`, and `FLUSHALL` at the lockout, after the revocation and in the middle of 25 logins): local administrator lockout (five wrong passwords one after another over the three replicas, the correct one `429 break_glass_locked` with `Retry-After` on each, still locked after `FLUSHALL`, unlock through the API; five at once lock it as well), PAT revocation (the token worked on all three replicas, then 401 on all three within the 2 s of `auth.revocation_bound`, and after `FLUSHALL` too), re-authentication (the session's `authenticated_at` set back two hours: `401 reauthentication_required` on any replica, the silent round trip `purpose=reauth` needs no password and rotates the session, the old cookie is dead), logout, and the browser logins on varying replicas |
| E1.11 journeys | `TestE1_11Journeys` | runs `npx playwright test` in `web/e2e` against the scatter profile and fails on any failure of any journey, including an axe violation of impact serious or critical on a visited screen; one subtest per journey, named by its title. A missing `npm ci` or browser is a failure that names the command to run, not a skip. See [Browser journeys](#browser-journeys) |
| E1.13 | `TestE1_13Transfers` | R-HA-011 and R-ARCH-024's download 1 share one `kubectl rollout restart deploy/quader-packages`: two loops of `curl -T` of 500 MB at 50 MB/s run through it, none fails, uploads overlapped the rollout, and what arrived has the SHA-256 that was sent; download 1, a 400 MiB file of `generic-local`, is downloaded during the same rollout and matches ([Q-ARCH-76](../spec/architecture.md#q-arch-76--the-pace-of-the-download-that-a-rollout-restart-must-not-break): at 6 MB/s, so that the serving pod is drained while it transfers, which the test asserts). Download 2: at 2 MB/s (200 s, longer than the grace period) with the serving pod deleted after 3 s: the bytes stop arriving about 110 s later (the shutdown timeout; the pod's log says `requests cut at the shutdown deadline`), curl ends with an error, `curl -C -` resumes with `206` from another replica and the SHA-256 matches. Download 1 was red in about half of the runs until [finding 5](#findings-of-the-suite) was fixed; the cut download must end for curl within 15 s of its last bytes. R-HA-002: `POST /api/v1/system/tasks/gc/run` through an `api` pod is executed by a worker (the job's `replica`, and `job.ran_by` resolved through the replica table), and no job was ever run by an `api` or `packages` replica. E0.14: `TestE14Drain` runs `k6/transfer.js` next to the ping load (4 iterations/s: PUT, GET, SHA-256 compared) and fails on any transfer that is not 200/201, a wrong checksum or a dropped iteration |
| E1.14 | `TestE1_14Exposure` | on `customers` (through its own Ingress): without a rule nothing is exposed (`404`) and a write is `403 endpoint_read_only`, a rule with `packages` on a generic repository is `422` with the reason `not_for_kind`; a rule `paths.include: ["releases/**"]` makes `releases/1.0/app.zip` downloadable with a service-account token bound to `customers` while `internal/x.bin` and several missing paths answer the same 404 (problem body without `instance` and `requestId`, same content type and cache control); the same token is `401 invalid_token` on the default endpoint; a PAT is `401 invalid_token` on `customers` with no query of the token table (`api_token` is locked `ACCESS EXCLUSIVE` for 14 s: 41 PATs are answered in milliseconds, while an unknown PAT on the default endpoint, the control, waits for the lock and ends `503` after the statement timeout; the statistics views are no evidence, an idle backend flushes its counters up to a minute late) and `quader_endpoint_credentials_refused_total{reason="token_type"}` +41; an unbound SAT is refused with `reason="token_binding"`; no credential and a valid session cookie are `401 credentials_required`; an administrator token bound to `customers` reads the exposed file, gets the 404 for the internal one, lists only `generic-local` among the repositories and no `internal` folder. The rule lifecycle (created, narrowed with a merge patch, deleted) is read on every replica through a port-forward to its endpoint listener within the bound of R-AUTHZ-028 (Valkey up and stopped), and each change is one audit event (`endpoint.exposure.created`, `.updated`, `.deleted`). R-EP-015: 400 reads with one token get `429` after the burst with `Retry-After` and the policy `endpoint:external`, a second bound token is not slowed, the same token is not held on the default endpoint; 1000 requests with one token over the three replicas are admitted at most burst plus decay, with Valkey stopped too, where `quader_ratelimit_fallback{limiter="endpoint_external"}` is 1 on every replica |

### The time of the leg `access-long`

`e2e (access-long)` took 29 minutes in Test and Release 49110947331 (26.5 in 49097373643): 2.8 minutes of the job's setup steps,
3.3 of `make dev-up`, 1.5 of `e2e.sh`'s own setup (the driver's build 55 s), 1 to compile the suite, 19.4 of tests and 26 s back to the
default profile. The tests, and what changed:

| Part | Seconds then | Where the time goes | What changed | Seconds less (derived) |
|---|---|---|---|---|
| `TestE1_01Login` | 195 | the switch to the scatter profile 69; the break-glass switch 121, two rollouts of three `api` pods (one surge pod, `minReadySeconds` 10) | the cluster comes up in the scatter profile (`QUADER_E2E_PROFILE`), so `useScatter` only waits for the six pods | about 69, less what `make dev-up` takes longer for four more pods (not measured) |
| `TestE1_11Scatter` | 303 (304 in 49115068446) | 100 browser logins paced at 2.2 s, 220 s (223 in 49115068446: 110, 55 and 58), below `auth.rate_limit.starts_per_address` (30 a minute) of the host's address; a login itself 0.38 s | the leg installs with 120 a minute and the test paces from the release's value, 0.55 s a login | about 165 (the three loops about 57 s) |
| `TestE1_11Journeys` | 379 | 33 journeys in one worker; the slowest `13-ci` 72 s | nothing | 0 |
| `TestE1_13Transfers` | 284 (311 in 49115068446) | two rollouts of `quader-packages` under transfers, 70 and 75 s (the uploads' case 79 s, download 1's 83 s in 49115068446); the cut download's shutdown timeout of 110 s, which it asserts | the uploads of R-HA-011 run through download 1's rollout, one rollout for both cases, each asserting what it did alone | about 60 (one case of about 100 s for the two of 162) |
| The driver and the suite | 116 | `go build` of the driver and `go test`'s compile, both cold, in a row | built in the background of `make dev-up` (`QUADER_E2E_DRIVER_BIN`, the suite's packages in the build cache) | about 105: the link and the vet are left |
| The return to the default profile | 26 | `up.sh` of the default profile | `QUADER_E2E_SCATTER_RETURN=0` in the job, whose cluster is deleted after the set | 26 |

About 3.3 minutes less, a leg of about 25.7 minutes; `e2e (push)` gets the build (58 and 51 s there) and leaves out the return of
`TestE99Scatter` to the default profile (65 s), about 2.8 minutes of its 21.8, derived from those runs' logs. On the runners
access-long's median went from 26.3 to 22.0 minutes (this and the sign-in limit below together) and push's from 19.1 to 18.6, only after
the runners changed ([test-cost.md](test-cost.md#51-what-ut-1-ut-2-and-ut-8-to-ut-10-gained-in-ci-measured-2026-12-16) §51). What
is left is mostly what the tests assert or pace: the rollouts under transfers and the cut download, the login budget, the journeys.
The sign-in limit of the leg and the shared rollout take about 3.7 minutes more off it (derived from 49115068446's log, not run on
a runner): what a login at 0.55 s or uploads beside download 1 would do on a runner is the gap. A pace too fast for the limit fails a
login (its flow start answers 429), and a download 1 slowed below about 2.7 MB/s by the uploads is cut by the shutdown timeout and
fails the case.

## Browser journeys

`TestE1_11Journeys` is the second half of E1.11: the Playwright journeys of [R-UI-047](../spec/api-and-ui.md) in
[web/e2e](../../web/e2e), run in Chromium against the chart-installed build in the `scatter` profile (three `api` and three `packages`
replicas, every request to another one). The unit and component tiers stay in `make web-test`
([web-ui.md](web-ui.md#test-tiers-r-ui-047)); this is the tier that sees the real layout, the real CSP, the real IdP page
and, with `@axe-core/playwright`, `color-contrast` and the document-level rules (Q-UI-11, Q-UI-66).

### What a journey is

| File | Journey | Requirements | What it does |
|---|---|---|---|
| `01-sign-in.spec.ts` | sign-in through the IdP, and the local form | R-UI-004, R-AUTH-009, R-AUTH-013, R-AUTH-022 | alice signs in at the test IdP (the dev profile sets `autoRedirect`), the session survives reloads on other replicas, sign-out ends the IdP session too (the next protected route asks for the password); the local administrator signs in with `?auto_sign_in=false`, axe on the local form |
| `02-repository-and-files.spec.ts` | the format chooser and the creation form, upload on the repository's page, the file's page, download | R-UI-010 to R-UI-012, R-UI-080 | the administrator creates a repository from the format chooser (a page of tiles under a search field; Enter opens the one format left) and its form **New generic repository** (the class local preset, the others unavailable with the reason; the key suggested and nothing red; [Q-UI-340](../spec/api-and-ui.md#q-ui-340--a-new-repository-is-a-format-chooser-and-one-form-as-the-references-new-project)), lands on the new repository's page, uploads `hello.txt` with **Upload files** of its toolbar, sees it in the list, opens the file's page (`…/files/hello.txt`) by its name, downloads it and compares the bytes |
| `03-access.spec.ts` | group, membership, policy editor, the effect for bob | R-UI-025, R-UI-026 | bob signs in (JIT) and sees no repository; the administrator creates a group, adds bob, writes a policy in the editor (the preview reports problems while the draft is empty, then the covered repository, and "Try it" explains the draft); bob finds the repository in the project's list, opens its folder `docs` on the repository's page and sees the file, without Upload files or Delete folder, on several requests; removing the membership takes it away again |
| `04-tokens.spec.ts` | personal token create and revoke | R-UI-029 | alice creates a token, sees the value once, uses it six times (every replica), revokes it, and the token is refused six times after the bound of R-AUTH-042 |
| `05-exposure.spec.ts` | exposure rule with the preview | R-UI-039, R-EP-017 | on the endpoint `customers`: the preview's verdict per path as the rule is typed, create, read back on another replica |
| `06-audit-and-system.spec.ts` | audit log, system status | R-UI-036 to R-UI-038 | one entry for each action the journeys before it did (repository, group, membership, policy, token created and revoked, exposure rule), an event opened; the status screen shows three ready `api`, three `packages` and four `worker` replicas and "Answered by" names one of the `api` ones |
| `07-german-dark.spec.ts` | German, dark theme | R-UI-044, R-UI-045, R-UI-080 | the local administrator sign-in at `/ui/de/...`, six screens in German (the format chooser **Neues Repository** and the form **Neues npm-Repository** among them) with axe in the dark theme, the language menu back to English, sign-out |
| `09-guides.spec.ts` | Guides and the page Set up client (E2.13) | R-UI-049, R-UI-120 to R-UI-125, R-API-053, R-API-070 | `beforeAll` creates a local npm repository and a virtual one over it with the local one as deployment target. The user menu's "Guides" shows the formats as tiles and no control; the npm tile lists the npm repositories, the virtual one with its class, and links the class guides; the row's **Set up client** opens `…/repositories/<key>/setup`, whose control **Client** offers the four npm clients, whose credential line names the variable, whose configure snippet carries `${QUADER_TOKEN}`, and whose explanation below the steps is the virtual class's under the heading **Guide**, every section a closed row, the deployment target in the opened **What a virtual repository is** (Q-UI-805); the configure snippet equals, character for character, the configure snippet of the guide's answer (`GET …/guide?client=npm`); axe on the three pages. Changed with the walk of 2026-11-18 and not run since: the journeys run on a kind cluster |
| `12-projects.spec.ts` | projects and delegated administration | R-UI-041, R-AUTHZ-026 | `beforeAll` creates a local generic repository and a group through the API; bob signs in first (JIT) and is added to the group. The administrator creates the project in the dialog of **New project** on the start page (key, display name, the group chosen in the principal field **First Owners**, R-UI-150) and lands on the project's settings (`/projects/<key>/settings`); the repository is created through the API and listed on the project's Repositories screen, and "Delete project" is disabled. bob, without any system role, has no Admin button and no project filter, finds the project on the start page (`/projects`), opens it, sees the project's side bar (Packages, Repositories, Members, Permission policies, Service accounts, Settings, none of the global entries) and the project in the breadcrumb, opens the project switcher (`aria-expanded`, axe, Escape returns the focus to its button), sees "Create repository" and "Edit project" but no "Delete project", sees the group as Owner on Members with the last Owner's **Remove** available (Q-AUTHZ-360), creates a project policy (through the header's **Create policy**: the empty list offers the same link under its sentence once it has loaded, Q-UI-309) with the lookup of principals and the project's repository as selector (`/projects/<key>/policies/<name>`), creates a project service account (`/projects/<key>/service-accounts/<name>`), issues a token (no "Never expires", the cap said, `qdr_sat_` value shown once) and revokes it. The administrator then sees the policy and the account on the project's screens and the Project column of the admin list of service accounts. axe runs on every screen |
| `18-virtual-members.spec.ts` | the member editor of a virtual repository | R-UI-022 | `beforeAll` creates two local npm repositories and an empty virtual one through the API. With the keyboard only (focus, arrow keys, Space, Enter): two members are added, one moved to the top (the live region says where), the deployment target chosen, **Save changes** of the open section Members; the API then shows that order and target; the effective order and the explanation of a path follow; a removal and Discard changes |
| `19-general-settings.spec.ts` | banner, maintenance mode and the default visibility level | R-UI-033, R-UI-053, R-OPS-024, R-OPS-025 | the default level is saved in its own section and read back from the API; the banner is saved and shows on another screen and on the sign-in page of an anonymous browser, its javascript link is text; the read-only mode asks first, a write through the API answers 503 with the message and a `Retry-After`, reads work, switching it off lifts the refusal. `afterEach` puts the settings back through the API |
| `21-visibility.spec.ts` | visibility levels and the external flag | R-UI-053 to R-UI-057, R-AUTHZ-030, R-AUTHZ-034 | `beforeAll` creates a public and an internal project, two npm repositories in the public one and a package with a README. An administrator saves the default level and lowers the public project after the confirmation that names the repository; bob, made Owner of the public project, sets the visibility level of a repository to Public, which its wiki follows, and in the fold **Wiki visibility** its wiki to Internal; an anonymous browser finds the public project and a package page without a README tab and makes no README request; bob flagged external no longer finds the internal project. `afterAll` puts the default level and the flag back and deletes what it made |
| `22-repository-setup.spec.ts` | a repository set up on one form, its settings as sections | R-UI-080 to R-UI-088 | `beforeAll` creates a local and a remote npm repository through the API. The chooser's search opens **New OCI (Docker) repository** (the breadcrumb names it); the suggested key shows no error, a wrong key shows its sentence only once left; class Remote offers Docker Hub, Quay, GitHub (ghcr.io) and GitLab, GitLab sets its URL and the further host `gitlab.com`, the create sends the URL alone and the API stores the host receiving the credential (no upstream is contacted); a virtual npm repository is created with both npm repositories as members and the deployment target preset to the local one; the settings page of the OCI remote has no tab, the key read-only, Visibility and Upstream open and every other section closed, and a changed description is saved as `{"description": …}` alone; axe in both schemes |
| `23-search.spec.ts` | the search field of the top bar and its results page | R-UI-095 to R-UI-099 | `beforeAll` creates a project with an npm local repository and publishes a package through the npm route. Journey 1: bob, made a reader, types a part of the repository key and sees the repository and the package with the text bold, axe with the list open in both schemes; Down until the repository is the active entry and Enter opens its page (each Down waits until the field's `aria-activedescendant` has moved on, since the attribute follows the key one render later: read at once it named the entry before, the loop pressed once too often and Enter opened the package below, Test and Release 43571234014 and 44157579247); Enter without a pick opens `/search` with the repository and no link under `/admin`. Journey 2: the local administrator administrator's empty list ends with the **Admin area** group; `users` shows **Users, Admin area**; Enter without a pick opens `/search?q=users`; Down to the marked entry and Enter opens `/admin/users`. Journey 3: `/` focuses the field with the shortcut preference of Preferences on, not with it off, Ctrl+K either way; each change of the preference waits for **Preferences saved.**, which the UI shows after it has taken over the saved preference (the checked box alone comes before the server's answer). Journey 4: at 390 px the button opens the sheet, two Escapes close the list and the sheet, the focus is on the button. The repository and the package share the typed part (one found by its key, the other by the start of its name). Run on the kind cluster on 2026-11-12 (`SET=access-long`): the runs found the package named apart from the typed part, the admin entries' names spoken as "Users , Admin area" in Chrome, and a project's letter mark as visible text missing from its entry's name (axe `label-content-name-mismatch`); all three fixed, journeys 2 to 4 and `12-projects` green on the cluster, the last fix proven by CI |
| `24-upstream.spec.ts` | the tab Upstream of a remote: look up, ask, allow, delivered | R-CUR-018, R-CUR-015, R-CUR-005 | needs the npm test upstream (`QUADER_E2E_NPMSTUB_HOST`) and the package `TestE1_11Journeys` publishes there for the run (`QUADER_E2E_UPSTREAM_PACKAGE`, one version of a few hundred bytes). `beforeAll` creates a project with an npm remote of the stub in mode `onlyAllowed`; alice and bob sign in and become a Reader and a Maintainer of it. alice reads the mode's line, types the package into **Search the upstream**, **Look up by exact name** opens it with the version **Not allowed**, **Request** opens the dialog, a note, **Send request**, and **Your requests** lists it open; bob's tab shows **Requests** with the note, the entry's menu **Allow…**, **This version** checked, **Allow**, and the panel is gone; the package document then lists the version and its tarball answers 200, bob's lookup reads **Allowed** and **Stored**, alice's request reads **Allowed**, and **Documentation** on the tab links `/docs/security/remote-curation`; axe on the reader's lookup, the dialog and the Maintainer's requests. Run on the kind cluster on 2026-11-24 (`SET=access-long`, 5.9 s): its first run found every catalogue call of the role `api` answering 500 ([Q-CUR-163](../spec/remote-curation.md#q-cur-163--the-background-engine-of-the-role-api-shares-the-caches-of-its-read-only-view)), fixed and green on the second |
| `14-mirror.spec.ts` | the mirror panel and the upstream settings of a remote (F-54) | R-REPO-059, R-UI-021, R-REPO-024, R-REPO-033 | needs the npm test upstream: `QUADER_E2E_NPMSTUB_HOST` (`deploy/dev/e2e.sh` sets `QUADER_E2E_NPMSTUB=1` for `full`, `access` and `access-long`), whose address `https://npmstub.<ns>.svc/` the journeys type into the creation form; the browser never contacts it, Quader does. Journey 1: the creation form creates an npm remote in mode mirror (the Mirror group of **Advanced settings**) against the stub with a storage limit and a pass interval (the notice that an unbounded mirror of another upstream is saved with a warning goes when the limit is typed); the API shows `mode: mirror`; the settings page's section Mirror shows the status above the settings with a state word, the headings of the last pass, the next pass, the last error, the rate-limit waits and the bound; **Pause** sends `{"remote":{"mirror":{"paused":true}}}` with `If-Match` and the state reads Paused, **Run a pass now** on a paused mirror says so, **Resume** reverts it (the API shows `paused` true and false); **Run a pass now** and, from the menu, **Run a full pass** answer with a queued or the running job and a link that opens the jobs filtered by `mirror-pass`; axe in both schemes and in the paused state. It asserts neither the end of a pass nor a count, which depend on a process that claims the queue `mirror` and on the stub's dataset, and it needs a build whose npm remote adapter can discover packages (otherwise the server refuses the create with `not_applicable`). Journey 2 (F-54): the creation form shows the preset URL of npm with its button pressed, authentication none, the periods in **Upstream details** with their defaults as values and no **Offline**; the stub's address, basic authentication, a username, a password and a metadata period are entered and **Test connection** shows that the upstream answered with the credentials accepted; **Show as API request** shows `<the password>` and never the value; the create stores `url`, `authMode`, `username`, `password: {set: true}` and the period, and no read of the repository holds the password; the settings page's open section Upstream shows the stored values with an empty password field and the sentence that one is stored, **Test connection** with **Offline** ticked says the upstream could not be reached with the reason `offline`, a save of the section keeps the stored password and the switch off again restores `online`. Not run against a backend yet |
| `16-backups.spec.ts` | the backups screen | R-UI-048, R-API-050 | the administrator opens Backups from the System status, finds the status, the filtered run list, the stored backups and the panel with the `kubectl` command, copies the command (at most 63 characters in the Job name), and the requests of the visit are all `GET`; it holds whether or not a run exists yet |
| `vuln/15-vulnerabilities.spec.ts` | the vulnerability report, triage and package tab | R-VULN-022, R-VULN-023, R-VULN-029 | own config `playwright.vuln.config.ts` (it needs the scanning against the test advisory source, `QUADER_E2E_VULN=1`, the `scatter` profile); not part of `TestE1_11Journeys` yet, the e2e wave of the scanning starts it. Each journey creates a local npm repository and publishes the fixture packages through the API (`web/e2e/npm-publish.ts`), waits for the findings the commit hook wrote, and does through the UI only what it tests. Journey 1: the count of the finding's severity filters the list (URL), sort by detected, open the finding, dismiss it with `not_exploitable`, go back: the filter is kept and the count is 0; axe in both schemes; at least two replicas answered. Journey 2: three findings (`quader-test-vuln`, `quader-test-alias`, `left-pad`) selected and confirmed in one bulk change (three rows show Confirmed), "Export CSV" holds the three rows, no horizontal overflow at 390 px, and bob (read on the repository only) sees the rows and no selection column. Journey 3: the package tab shows one finding on `1.0.0` and "No known vulnerabilities." on `1.0.1`, the badge on `1.0.0` only; confirm and block the finding: the row is *Blocked*, the blocked count is 1, the page reads "Blocked in <repository>" and names *blocked in triage*, the tarball answers 403; lift the block and all of it reverts, the tarball answers 200. Journey 4: the sources screen shows the test source's state and the advisory page lists where it is used. They have not run against a backend yet |

The files run in the order of their names, in one worker: the audit journey reads what the journeys before it did. No file sets an option of
the worker (`screenshot`, `trace`, `video`, `launchOptions`) with `test.use`: Playwright runs such a file after the others (`make web-lint`
holds this). A journey prepares
its data through the API with the administrator token (INV-17: `beforeAll` creates repositories and files, `afterAll`
deletes them) and does through the UI only what it tests. Every name carries a base-36 timestamp, so a rerun needs no
cleanup first.

**A journey takes a page's words from where the page takes them** ([Q-UI-1046](../spec/api-and-ui.md#q-ui-1046--a-journey-takes-a-pages-words-by-their-message-id-and-the-lint-holds-the-id-and-the-words)):
`ui('<message ID>')` of [texts.ts](../../web/e2e/texts.ts) (re-exported by `support.ts`; the renders' walks import it from there, without the journeys' accounts) is the source of that unit of `messages.xlf`, `ui('<ID>', 'de')` its
German target, and a format's name is `formatName`, the answer of `GET /api/v1/formats`. `npm run lint` fails an ID the
translation files do not hold as a plain text and one whose words in the code differ from `messages.xlf`
([journey-texts-rule.mjs](../../web/scripts/journey-texts-rule.mjs)), so a change of the words is followed by the journeys, and a
change that was not extracted is named before a cluster runs. A text with a placeholder, and a value the journey made itself (a
repository's key, an advisory's ID), stays written out. Converted so far: the security dashboard's journey, the one a change of
words broke on 2026-11-23, and the bulk revoke of `13-ci`, broken by the singular of one token on 2026-12-03; every other journey still writes its words, and its texts move to `ui()` when it is next changed.

### A format's browser journeys

A journey that reads back what only one format's screens show (its settings, its creation form, its setup snippets, its own panels) lives in
`web/e2e/formats/<format>/` and runs in that format's leg, not in `access-long`
([Q-ARCH-1095](../spec/architecture.md#q-arch-1095--a-formats-browser-journeys-run-in-its-own-leg-and-the-harness-starts-none)).
It uses the harness of the other journeys (global setup, `support.ts`, the base config) through
[playwright.formats.config.ts](../../web/e2e/playwright.formats.config.ts); a Go test of the format's set starts it with
`runFormatJourney(t, "<format>", "<file>")` ([format_journeys_test.go](../../test/e2e/format_journeys_test.go)), which puts the cluster in
the `scatter` profile, runs the one file and makes each of its journeys a subtest. The leg starts the install of the web workspace and
Chromium before `make dev-up` (`.github/scripts/journeys-install.sh start`) and waits for it before `make e2e`; the Playwright report is
uploaded as `e2e-<format>-playwright-<set>`.

| File | Go test (set) | Journey | Requirements | What it does |
|---|---|---|---|---|
| [npm/packages.spec.ts](../../web/e2e/formats/npm/packages.spec.ts) | `TestNPMJourneys_R_UI_047_PackagesSettingsAndMirror` (npm) | packages and client setup (E2.8); npm settings | R-UI-006, R-UI-008, R-UI-016, R-UI-021 | `beforeAll` creates an npm local repository and publishes a version to it with the npm protocol (`PUT /api/npm/<projectKey>/<key>/<name>`, a tarball built in the journey whose README carries a `<script>`, an `onerror` image, a `javascript:` link and an `<iframe>`). The version is found in the packages list through the repository filter; its README tab shows the Markdown (a heading with its `user-content-` anchor, the code block) and none of the hostile elements, and none of them ran; the version page's install panel has **Set up client**, which opens the repository's page Set up client (R-UI-120), where the configure snippet of npm, pnpm, Yarn Berry and Yarn Classic, each chosen in the one control **Client**, with the environment-variable credential, equals character for character what `setupSnippet` of the npm matrix writes for that repository, with the same file name ([Q-UI-82](../spec/api-and-ui.md#q-ui-82--the-packages-journey-compares-the-setup-page-with-the-matrixs-snippet-written-out)). The second journey creates a local npm repository with the creation form, **Guard the latest tag** off in **Advanced settings** (the API shows `{"npm": {"latestGuard": false}}`), reads it back in the settings page's closed section "npm settings" and turns it on again with that section's save (the API shows no `npm` member). The third journey creates a remote npm repository with the form and asserts the Mirror group of **Advanced settings** (mode pull-through with no members; mode mirror with the members empty at their defaults and the notice that the well-known upstream needs a bound; axe in both schemes), creates it in the default mode (the API fills the mirror defaults) and reads the mode back in the settings page's closed section "Mirror"; the mirror mode itself is refused by the server until the npm lister is built, so no `mode: mirror` is saved ([Q-UI-117](../spec/api-and-ui.md#q-ui-117--the-mirror-section-where-it-sits-what-it-writes-who-may-change-it)) |
| [nuget/repository.spec.ts](../../web/e2e/formats/nuget/repository.spec.ts) | `TestNuGetJourneys_R_UI_047_SetupAndSettings` (nuget) | NuGet clients, snippets, guide and settings | R-UI-018, R-UI-019, R-UI-021 | `beforeAll` creates a local NuGet repository and a virtual one over it with the local one as deployment target. Test 1: the page Set up client of the virtual repository offers `.NET CLI (dotnet)`, `nuget.exe` and `Visual Studio 2022` in its control **Client** (changed with the walk of 2026-11-18 and not run since); the .NET CLI's source command carries the repository's `index.json` URL and `--store-password-in-clear-text`, its PowerShell form and its `nuget.config` stand behind the folds **In PowerShell** and **As a nuget.config file**, which the journey opens (Q-UI-804), the `nuget.config` has `<clear />` and `%QUADER_TOKEN%`, its publish snippet names the local member; nuget.exe and Visual Studio show their source instructions; axe runs on the page with its guide in the light and in the dark scheme (`page.emulateMedia`). Test 2: the creation form creates a local NuGet repository with **Delete mode** **Delete for good** in **Advanced settings** (the API shows `{"nuget": {"deleteMode": "delete"}}`; **Forward search** is not offered for a local repository), the settings page's section "NuGet settings" reads it back and the default removes the member. No package is published ([Q-UI-95](../spec/api-and-ui.md#q-ui-95--what-the-nuget-browser-journey-covers)); run on the dev cluster 2026-11-02 (`SET=access-long`): the first run corrected two assertions of the journey (the nuget.exe snippet is rendered in the shell and in the PowerShell form, so the locator takes the first; the `deleteMode` select carries the option index as value, so the test reads the text of the selected option, which is the value's label from the schema since R-UI-088) |
| [deb/repository.spec.ts](../../web/e2e/formats/deb/repository.spec.ts) | `TestDebJourneys_R_UI_047_KeysIndexesSettingsAndSetup` (deb) | the signing key, the section Indexes, the creation form and settings, the setup page | R-DEB-014, R-DEB-015, R-DEB-017, R-DEB-029, R-UI-021, R-UI-120 | `beforeAll` creates a local Debian repository. The key panel lists the generated primary key, creates a next key, promotes it and shows the old one retired, never a private key; the section Indexes lists the suites or says none has packages; the creation form offers Debian and the settings read back, the architectures as lines; Set up client renders the source with the key file named after project and repository. Every screen passes axe in both schemes |
| [ansible/repository.spec.ts](../../web/e2e/formats/ansible/repository.spec.ts) | `TestAnsibleJourneys_R_UI_047_SetupAndSettings` (ansible) | the setup page and the settings | R-ANS-025, R-ANS-026, R-ANS-012, R-UI-049, R-UI-120 | `beforeAll` creates a local Ansible repository. Set up client renders the `ansible.cfg` with the repository's address and no token, the netrc line of the roles behind its fold and the guide below; the edit form has the tabs of the import tasks and the tombstones, each with its empty line. Every screen passes axe in both schemes |
| [ansible/docs.spec.ts](../../web/e2e/formats/ansible/docs.spec.ts), [ansible/remote-docs.spec.ts](../../web/e2e/formats/ansible/remote-docs.spec.ts) | `TestAnsibleDocsJourney`, `TestAnsibleDocsRemoteScreens` (ansible) | the collection documentation of a local and a remote | R-ANS-033 to R-ANS-046 | see [The Ansible tests](#the-ansible-tests) |

`TestAFormatsBrowserJourneysRunInItsOwnLeg` ([formatjourneys_test.go](../../internal/tools/ciworkflows/formatjourneys_test.go), about
0.6 CPU seconds with the race detector and coverage) fails for a spec that names a format outside `formats/<format>/`, a spec in `tests/` that opens another format's repository than
npm's (the shared journeys' carrier), a format journey no test of its set runs, and a leg that does not install the journeys before
`make e2e`.

### The local administrator rotation

The dev cluster is long-lived, and the internal-secrets-operator rotates `quader-break-glass` every 24 h
([local-profile.md](local-profile.md#secrets)). Until its kubelet delivers the new file, a pod that still holds the replaced
password answers the local login `503 break_glass_rotating` with a `Retry-After` (R-AUTH-014, Q-AUTH-610). A fresh cluster in CI
never meets that window; a run on the dev cluster can. Every local administrator sign-in of the suite therefore goes through one of two
shared helpers, which wait for the `Retry-After` and ask again, at most 3 m in total, and fail with a message that names the
cause beyond that ([Q-AUTH-194](../spec/identity-and-authentication.md#q-auth-194--the-e2e-sign-ins-wait-out-the-local-administrator-rotation-hold)):

| Where | Helper | Used by |
|---|---|---|
| Go tests | `rotationwait.Wait` in [test/e2e/rotationwait](../../test/e2e/rotationwait/rotationwait.go), called by `browser.localLogin` | E1.1, the local administrator lockout of R-AUTH-042 |
| Playwright journeys | `submitLocalForm` in [web/e2e/support.ts](../../web/e2e/support.ts), called by `signInLocal` and by the form journey of `01-sign-in.spec.ts` | every journey that signs in as the administrator |

Only 503 with the code `break_glass_rotating` is waited for; a 401, a 429 `break_glass_locked` and a 503 `server_busy` reach
the test's own assertion at once. The Go helper is unit-tested without a cluster (`go test ./test/e2e/rotationwait/`); the two
journeys at the end of `01-sign-in.spec.ts` stub the answer (two refusals with `Retry-After: 1`, then the real login; and a
`server_busy` that is not waited for). The Playwright helper grows the test's timeout by the time it waits, so the wait is not
charged to the journey's 120 s. A wait is printed (`break-glass rotation (R-AUTH-014): waiting ...`) in `playwright.log`
and in the Go test's log. To see it for real, rotate by hand and start the run at once
([local-profile.md](local-profile.md#secrets)).

### Every journey is scattered, and every page is checked

- **Replicas.** The `replicas` fixture collects the `X-Quader-Replica` of every response the page received; a journey
  asserts at least two. (The status screen's "Answered by" is checked to name one of the three, not to change: a screen
  makes a fixed number of API calls, and with the round robin of the edge pod that holds the browser's connection a
  given call can reach the same replica on every load; 8 reloads in a row did.) The scatter profile's
  round robin is per request, so a journey that signs in, writes and reads back has used the session, the change log
  and the caches across replicas (R-ARCH-032, R-API-052).
- **Accessibility.** `expectAccessible(page, screen)` waits for finite animations (a dialog still fading in has a
  blended colour), runs axe on the page and fails on a violation of impact serious or critical. It runs on each screen
  a journey visits, in English with the light theme and, in the German journey, in the dark theme.
- **CSP.** Every page of every journey is watched for `securitypolicyviolation` events; one fails the test (the
  security tier of R-UI-047).
- **Act on a settled page.** A journey acts only after the state its action depends on is on the page, never right after
  the action that starts it. A section it acts in is opened with `openSection(toggle)`, which waits until the section has unfolded.
  A section the page remembers ([R-UI-067](../spec/api-and-ui.md#r-ui-067--three-kinds-of-user-the-plain-user-the-power-user-and-the-administrator),
  `remember` of `quader-disclosure`) is open again after a reload: the journey expects it open and does not click it.
  The repository creation form's key is the exception it once was not: a suggestion that arrives
  while the key has the focus waits until the field is left
  ([Q-UI-702](../spec/api-and-ui.md#q-ui-702--a-default-that-arrives-while-its-field-has-the-focus-waits-until-the-field-is-left)),
  so the journeys fill `#f-key` right after choosing the project or the class; before, a fill that met the answer of the class's
  defaults ended as the suggestion followed by the typed key, and the journeys waited for the suggestion first. A list page that takes its filter over from the address
  after a navigation (the backups runs) sets its fields back when it does, so the journey waits for the request of the new
  filter before it changes a field again.
- **TLS.** Chromium does not read `NODE_EXTRA_CA_CERTS`, and the dev CA is in no system store, so the browser contexts
  ignore certificate errors. `global-setup.ts` makes up for it: before any journey it opens a verified TLS connection
  (dev CA, name checked) to the edge and to the IdP and fails the run on a wrong or expired certificate.

### How the browser reaches the IdP

The issuer is the Service name `quader-keycloak.quader.svc` ([local-profile.md](local-profile.md#the-test-idp)), which
no resolver on the host knows. `TestE1_11Journeys` opens a `kubectl port-forward` to the Service (the one the Go
tests use, `keycloakAddr`) and passes its address as `QUADER_E2E_KEYCLOAK_ADDR`; `playwright.config.ts` adds
`--host-resolver-rules=MAP quader-keycloak.quader.svc <address>` to Chromium, so the page keeps the issuer's name (and its
certificate check) and no hosts entry is needed. Without that variable the name must resolve on its own.

### Environment

| Variable | Set by | Meaning |
|---|---|---|
| `QUADER_E2E_EDGE_URL` | `e2e.sh` | the edge, `https://localhost:<port>` |
| `NODE_EXTRA_CA_CERTS` | `TestE1_11Journeys`, `runFormatJourney` (from `QUADER_E2E_CA_FILE`) | the dev CA for `global-setup.ts` and the Node side of the suite |
| `QUADER_E2E_KEYCLOAK_ADDR` | `TestE1_11Journeys`, `runFormatJourney` | `host:port` of the port-forward to the test IdP |
| `QUADER_E2E_ALICE_PASSWORD`, `QUADER_E2E_BOB_PASSWORD`, `QUADER_E2E_BREAKGLASS_PASSWORD` | `TestE1_11Journeys`, `runFormatJourney` | read from the Secrets `quader-keycloak` and `quader-break-glass` |
| `QUADER_E2E_ADMIN_TOKEN` | `TestE1_11Journeys`, `runFormatJourney` | the token of the account `e2e-admin` (`adminToken`) |
| `PLAYWRIGHT_JSON_OUTPUT_NAME` | `TestE1_11Journeys`, `runFormatJourney` | `.out/playwright/results.json` (a format's: `journeys-<format>-<file>.json`), which the test turns into one subtest per journey |
| `QUADER_E2E_OIDCSTUB_ISSUER`, `QUADER_E2E_CI_TOKEN_PASTE`, `QUADER_E2E_CI_TOKEN_EXCHANGE` | `TestE1_11Journeys` | the issuer URL of the [double](#the-oidc-issuer-double) and two ID tokens it minted with the claim set of a protected tag of the example project: the journey `13-ci` registers the issuer, pastes the first token into the claim tester and exchanges the second (`e2e.sh` deploys the double for the sets that run the journeys) |
| `QUADER_E2E_PLAYWRIGHT_ARGS` | by hand | arguments for `npx playwright test`, to run one journey while it is written (`QUADER_E2E_PLAYWRIGHT_ARGS=tests/13-ci.spec.ts QUADER_E2E_RUN='^TestE1_11Journeys$' make e2e SET=access-long`) |

`TestE1_11Journeys` also unlocks the local administrator user first (a lockout left by `TestE1_11Scatter` would fail the first
sign-in for a reason that is not the UI). `global-setup.ts` deletes the users `alice` and `bob`, as `TestE1_01Login`
does: a user left by an earlier run is bound to the subject of an IdP that may since have been rebuilt, and the sign-in
refuses it with `username_taken`.

### Installing and running

```shell
cd web && npm ci                                   # @playwright/test and @axe-core/playwright, pinned exactly in package-lock.json
npx playwright install --with-deps chromium       # the browser build of the locked Playwright version (--with-deps: apt on Linux)
make e2e SET=access                                # or: make e2e SET='^TestE1_11Journeys$'
```

The browser binaries live outside the repository (`~/.cache/ms-playwright`, on macOS `~/Library/Caches/ms-playwright`)
and are named by the Playwright version, so they follow the lockfile: after a Playwright bump run the install again.

**CI.** The `e2e` job of [release.yml](../../.github/workflows/release.yml) sets up Node from `web/.nvmrc`, runs `npm ci` in
`web/` and [.github/scripts/playwright-install.sh](../../.github/scripts/playwright-install.sh) `chromium` before the dev profile comes up, and uploads
`.out/playwright/` as `e2e-playwright-<set>`. `.out/playwright/` holds the HTML report, and of a failed journey its trace, its
pictures and `requests.txt` (time, method, path, status, duration and replica of every answer). The trace begins after the sign-in
and records no request, so it holds no password, no session and no token ([What a failed journey leaves](#what-a-failed-journey-leaves)). The script fetches
the browser alone when the runner has its system libraries, and installs them with it (`--with-deps`, through `sudo apt-get`)
when it does not ([releasing.md](releasing.md#os-packages-in-the-jobs)); a self-hosted runner that is not a Debian
derivative needs the libraries Playwright lists installed by hand. On a GitHub-hosted runner (`ubuntu-24.04`) the install
and the journeys passed in the `access-long` leg of Test and Release run 41864646902; locally the same commands ran on
macOS (the browser download without `--with-deps`).

**After a new image** the deployment does not restart on its own (the chart does not change, the tag is `dev`):
`kubectl -n quader rollout restart deploy/quader-api deploy/quader-packages deploy/quader-worker deploy/quader-worker-vuln`, then wait for the rollout.

By hand against a running profile (after `QUADER_PROFILE=scatter deploy/dev/up.sh`): export the variables above, forward
the IdP and run `npx playwright test` in `web/e2e` (`--ui` or `--headed` to watch). The HTML report is
`.out/playwright/report/index.html`; `npx playwright show-report .out/playwright/report` opens it.

### What a failed journey leaves

A passed journey leaves its steps in the HTML report and no file. A failed one leaves, in its folder below `.out/playwright/results/` and as
attachments of the report:

| File | What it holds |
|---|---|
| `trace-<n>.zip` | one browser context from the moment its session shows until the next sign-in, the sign-out or a token on the screen: the actions, the page's outline and its pictures. Its requests are not in it |
| `test-failed-<n>.png` | the page at the failure, one per open page |
| `requests.txt` | one line per request of every context, the sign-in's too: time, method, path without its query, status, duration, `X-Quader-Replica` |
| `error-context.md` | the error, the page's outline and the journey's lines around the failure |

[trail.ts](../../web/e2e/trail.ts) records the trace, the pictures and the requests; `signInLocal`, `signInWithKeycloak` and `signOut` of
[support.ts](../../web/e2e/support.ts) begin and end the trace. [redact.ts](../../web/e2e/redact.ts) is the first reporter of every configuration of
journeys: it puts `***` in the place of a password, a token and a request's credential header in the steps, the errors and the
outline, before the list, the HTML report and the JSON get them. What a journey prints itself is printed as it is, so it prints an address
without its query. The upload leaves out the folders in which Playwright keeps what it is still writing (`.playwright-artifacts-<n>`). The password that journey 14 types for its test upstream is made up by
the journey and opens nothing.

A new journey needs nothing of its own, with two exceptions:

- A page that never signs in, or signs in by hand, calls `traceFrom(page)`.
- A journey that shows or types a token, or types a password after its sign-in, calls `noPictures()` before it. It leaves no
  picture and no trace of what follows; `requests.txt` and the error stay.

The project rule [journey-artifacts-rule.mjs](../../web/scripts/journey-artifacts-rule.mjs) (`make web-lint`) holds both the configurations
and the journeys to this, and [journey-artifacts.spec.ts](../../web/e2e/renders/journey-artifacts.spec.ts) (`make ui-layout-test`) runs the fixture
journeys of `web/e2e/artifacts/` with the journeys' configuration, lets them fail and searches every file they leave, the archives
included, for each credential.

### What the browser tier found

Both are fixed in the same change; the journeys fail without the fix (axe, serious or critical).

1. **The label of every `mat-form-field` was `display: none`.** The density of -2 sets
   `--mat-form-field-filled-label-display: none`, so the sign-in form, the filters of the identity screens and the
   fields of the policy and token forms showed empty boxes, and axe reported `label` and `select-name` as critical (the
   label is hidden). jsdom has no layout and could not see it. Fix at the time: `--mat-form-field-filled-label-display: block`
   in `main.scss` (Q-UI-67). Since Q-UI-126 was finished there is no Material field: the label of `quader-text-field` is a
   visible `<label for>` above the control.
2. **The user menu button's accessible name ("User menu") did not contain its visible text (the user's name).**
   WCAG 2.5.3, axe `label-content-name-mismatch`, on every screen. Fix: no `aria-label`; the name is the visible user
   name followed by a visually hidden "User menu" ([app.html](../../web/src/app/app.html), Q-UI-67).

## Measured on the dev cluster

Apple-silicon laptop (arm64), 20 CPUs, 16 GB for Docker, kind v0.32.0, edge on `https://localhost:28080`, the operators'
amd64 images under qemu. Release image built from the working tree of 2026-10-29 (`make image VERSION=dev`), TLS on
every connection.

| What | Result |
|---|---|
| `make dev-down`, then `make dev-up` (images pulled by the new nodes, the Quader image built beforehand) | 156 s for both; `dev-up` itself 2 min 33 s (E0.3 budget: 15 min). Per task: HAProxy Ingress 57 s, PKI and secrets 64 s, Valkey operator 64 s, PostgreSQL, Valkey and SeaweedFS 2 min 22 s |
| `make e2e SET=push` | 561 s: E0.14 171 s, E0.15 107 s, E0.12 98 s, E0.11 87 s, E0.6 68 s, E0.7 11 s, E0.4 9 s, E0.16 5 s |
| `make e2e SET=failover` | 453 s: E0.13 364 s, E0.6 68 s, E0.4 9 s |
| E0.15, certificate renewal under load (10 K requests) | k6 only `200` (9694 requests, 0 dropped); cert-manager issued 0.1 s after the trigger; on the four pods the new certificate was served 0.0 to 1.8 s after the mounted file changed (bound 3 s); the kubelet needed up to 65 s to refresh the Secret volume of the last pod; `quader_tls_reloads_total` +2 on a web pod (client and ops listener), +1 on a worker; reload errors 0; no restart, process start time unchanged |
| E0.14, drain of `quader-worker2` | k6 16994 requests, only `200`, 0 dropped; drain 46.5 s; 2 jobs moved to the other worker, all `succeeded` with `attempt` 1 |
| E0.13, PostgreSQL switchover | 4890 requests, only `200`, 0 dropped, slowest request 9.5 s (held in the retry) |
| E0.13, PostgreSQL primary force-deleted | 6290 requests, only `200`, 0 dropped, slowest 17.9 s |
| E0.13, PostgreSQL stopped 30 s | 6991 requests, `200` 6145 and `503` 846 (503 only), 0 dropped; `/readyz` 503 on 10 to 15 one-second samples per pod; `/healthz` never; no restart |
| E0.13, Valkey failover / kill / outage 60 s | only `200` (3391 / 4294 / 10495 requests), slowest request 21 ms, `/readyz` 200 on every replica throughout; the faults took 2 s / 10 s / 72 s |
| E0.11 scatter | 60 sequential requests reached the three web replicas 20 times each; 100 requests/s through the edge, only `200` |

The M1 tests, same machine, measured in `make e2e SET=access` and the re-runs that followed it: E1.1 128 s, E1.8 69 s, E1.11 343 s
(with the 50 browser logins at 2.2 s, then 25 and 25 in the Valkey-stopped and FLUSHALL modes), E1.13 about 400 s (upload
under a restart 65 s, download under a restart 80 to 170 s, cut download and resume 220 s), E1.14 80 s; `TestE14Drain` with
the transfer loop 174 s. Numbers the tests print:

| What | Result |
|---|---|
| E1.8, 1000 requests with one token over three replicas | `read` class: 200 admitted (burst 200) in 0.9 s, 66 to 73 per replica; one replica alone: 200; Valkey stopped: 325 in 2.7 s (each replica's share plus the decay), `quader_ratelimit_fallback{limiter="api_read"}` 1 on all three |
| E1.8, `CLIENT PAUSE 4000 ALL` on the Valkey primary | 15 of 2975 requests held (400 ms or more), the first at +0.4 s and the last at +2.5 s: `failure_threshold` 5 times three replicas; 2847 fast requests after the last held one |
| E1.8, 400 random well-formed tokens, Bearer and Basic alternating | 300 validated (401), 100 throttled (429), 50 of each kind; with Valkey stopped 300 validations in all and 40 starts of the login flow admit 30 |
| E1.11, revocation of a PAT | last `200` 0 s (Valkey up) and 0.2 s (stopped) after the revocation answered, `401` on all three replicas |
| E1.13, 500 MB at 50 MB/s during `kubectl rollout restart deploy/quader-web` | 8 uploads, 0 failed, 8 overlapped the rollout (48 s) |
| E1.13, 400 MiB download | 6 MB/s during a rollout restart: the serving pod drained 25 s in, curl exit 0, SHA-256 matches. 2 MB/s with the serving pod deleted: the pod logs the cut and stops after 1 min 55 s, the resume is `206` from another replica, SHA-256 matches |
| E1.14, rule lifecycle on each replica | created, narrowed and deleted rule visible on every replica within 10 ms to 1 s with Valkey, 0.1 to 1 s without (bounds 1 s and 2 s) |
| E1.14, 1000 requests with one token on `customers` | 200 admitted with Valkey; 264 to 280 with Valkey stopped, `quader_ratelimit_fallback{limiter="endpoint_external"}` 1 on all three |
| E0.14 with the transfer loop | 1362 transfer requests (681 PUT, 681 GET), 0 failures, 0 wrong checksums, 0 dropped iterations; k6 17190 pings, only `200` |

The k6 load pre-allocates 2000 virtual users. A request that the server holds while it retries the database occupies
one for up to `database.retry.max_elapsed`, and a user started on demand is slow (with TLS it includes a handshake),
so with the earlier 100 pre-allocated users k6 dropped 177 to 540 iterations in the PostgreSQL cases and
`only200` rightly failed on "the load fell behind its rate". The check is unchanged; the load generator now holds
its rate.

The measured numbers of each criterion are in the files under `.out/e2e/` after a run and in the test
log. The tests print them with `t.Logf`.

## Findings of the suite

What the suite found in the product, and what fixed each. Every one has a regression test that fails without the
fix. The numbers stay, because commits and test output refer to them. The suite was re-run on the kind
profile after the fixes (`SET=push` and `SET=failover`, above): the measurements below no longer occur.

1. **Fixed: `GET /api/v1/system/replicas` was not retried and answered 500 during a PostgreSQL failover**
   (`TestE13Failover`, switchover, primary kill and stop). `replicaSource.Replicas`
   ([internal/app/facts.go](../../internal/app/facts.go)) called `cluster.ListReplicas` with the raw pool
   `db.Main()`: it bypassed the retry and the mapping to `database_unavailable`/503 that `postgres.InTx` has.
   Measured: switchover, 40 of 4555 requests `500` (`FATAL: terminating connection due to administrator
   command (SQLSTATE 57P01)`), and `failed to connect … dial error: timeout` after 5 s; primary kill, 2 `500`;
   30 s stop, 575 `500` next to 2667 `503`. Fix: `DB.Read(ctx, func(q.DBTX) error)` in
   [internal/meta/postgres/tx.go](../../internal/meta/postgres/tx.go), with the retry, the bound and the error
   mapping of `InTx`; `replicaSource.Replicas`, `SystemFacts`, `ServerVersion` and `SchemaState` use it
   ([database.md](database.md)). Regression: `TestRead` in
   [test/integration/postgres/read_test.go](../../test/integration/postgres/read_test.go), subtests
   "Read repeats a read that a failover ended", "reads that run while every backend is terminated all succeed"
   (150 reads, backends terminated every 120 ms, none fails), "a read that keeps failing ends as
   database_unavailable within retry.max_elapsed" and "the system facts reads go through Read".
2. **Fixed: `GET /api/v1/system/ping` answered 503 as soon as a `web` replica drained**, intermittently
   (`TestE14Drain`): 1 of 16938 requests in one run, 3 of 16502 in the next, always from the drained replica,
   100 to 240 ms after the drain started. Ping followed readiness, readiness flips at SIGTERM (R-ARCH-024), and the
   edge keeps routing to the pod until its endpoint is removed; the drain delay exists to cover that window and
   only helps if the replica serves in it. Decision Q-OPS-30: ping answers from `Health.Serving()` (`200` while the
   replica is ready or draining after it was ready; `503` when a gating check other than `draining` fails, or it
   never was ready). Regression: `TestGracefulShutdown` in
   [internal/app/lifecycle_test.go](../../internal/app/lifecycle_test.go) (ping during the drain delay is 200),
   `TestServeProcess` in [cmd/quader/serve_process_test.go](../../cmd/quader/serve_process_test.go) (the process,
   SIGTERM, ping five times in the drain delay), `TestServing` in
   [internal/observability/health](../../internal/observability/health/health_test.go).
3. **Fixed: readiness could flip during a short PostgreSQL outage** (first switchover run: 75 `503`, about 4 s on
   both replicas; the second run: none). `health.check_interval` 5 s times `failure_threshold` 2 is shorter than a
   switchover (10 to 15 s), while queries retry for `database.retry.max_elapsed` (30 s). Decision Q-OPS-31: the
   `database` and `schema` checks have an outage grace, `health.database_outage_grace` (20 s, validated below
   `database.retry.max_elapsed`). Once a replica has been ready, a connectivity failure keeps the check `degraded` and
   `/readyz` at 200 for that long; then it fails. Regression: `TestOutageGrace` (fake clock) in
   [internal/observability/health](../../internal/observability/health/health_test.go), `TestMarkOutage` and
   `TestDatabaseOutageGrace` in
   [test/integration/server/outage_test.go](../../test/integration/server/outage_test.go) (a TCP proxy in front of
   PostgreSQL, grace 12 s: down until `/readyz` lists `database` as degraded, then back, and `/readyz` stays 200 until
   neither `database` nor `schema` is listed (other checks may be degraded for their own reasons); down past the grace,
   503 not earlier than the grace and not later than the grace plus three rounds of interval and timeout, and 200 again
   when the proxy is back. The first case does not time the outage. Every replica of the server area runs with
   `health.check_interval` and `health.check_timeout` of 2 s (`checkInterval`, `checkTimeout` in
   [env_test.go](../../test/integration/server/env_test.go)); with 200 ms the five-statement schema check timed out
   every round on a starved CPU, replicas did not become ready, and the grace, which runs from the first failed check to
   the first passing one, ran out. `TestOutageGrace` also asserts that a check which runs past `health.check_timeout`
   earns the grace, and `TestCheckTimeoutClassification` that an answer of `ctx.Err()` at the check's own deadline counts as
   that timeout (`timedOut`), whichever branch of `runCheck`'s select delivered it). The 30 s stop of E0.13 still turns
   `/readyz` 503, now 20 to 25 s into the outage instead of 10.
4. **Fixed: `make image` produced a binary that never became ready in a checkout without tags.** `VERSION` fell back
   to `git describe --tags --always --dirty`, a commit hash, which `parseVersion`
   ([internal/meta/postgres/version.go](../../internal/meta/postgres/version.go)) refuses, so the replicas logged
   `waiting for the schema … is not major.minor.patch` for ever. Now the Makefile's `VERSION` is a
   `v0.*` tag on `HEAD` and `dev` otherwise; an explicit `VERSION=` (CI) still wins. The binary
   also logs one ERROR at start when its own version cannot be compared with the schema (`TestCheckBinaryVersion`
   in [internal/app/version_check_test.go](../../internal/app/version_check_test.go)): the message names the version
   and the way out. CI and this page still pass `VERSION=dev`, which is now the default and no longer needed.

5. **Fixed in Quader: the end of a download was lost when the replica that served it exited right after its last response**
   (`TestE1_13Transfers`, the download under a rollout restart; red in 4 of 8 runs, 2 of 2 on the day of the fix). The 400 MiB
   file is downloaded at 6 MB/s through the edge while `kubectl rollout restart` replaces the pods. Quader logged the
   request as `200` with `response_bytes` 419430400 and stopped 0.2 to 0.5 s later; curl had 396 to 399 MiB, got nothing more
   and ended after 2 min 33 s with `HTTP/2 stream 1 was not closed cleanly: PROTOCOL_ERROR` (exit 92). Cause: when the
   handler returned, the last 2 to 4 MiB were in the replica's kernel send queue, because the reader (curl at 6 MB/s through
   HAProxy) had not taken them. `net/http` closed the connection and the process exited; the pod's network namespace went
   with its containers, and a socket that `close()` leaves behind with unsent bytes dies there without a `FIN` or an `RST`.
   The edge lost the tail and was never told. The same silence was the cut download's 77 s: the replica stopped at the shutdown
   deadline and curl heard of it when the edge's own timeout fired. It was not the edge: HAProxy relayed what it received
   and had no way to learn of bytes that were never sent. Fix ([Q-ARCH-187](../spec/architecture.md#q-arch-187--a-connection-is-held-until-the-peer-has-taken-its-last-bytes-and-a-cut-is-a-reset),
   [internal/httpserver/linger.go](../../internal/httpserver/linger.go)): during the shutdown a connection that closes with
   unacknowledged bytes (`SIOCOUTQ`) is held open until the peer has acknowledged them, at most until the commit bound of
   `planShutdown`; a connection that is cut at the deadline or still unacknowledged at that bound is closed with `SO_LINGER 0`,
   so the peer receives an `RST`. The pod's log says what was held: `connections held open until the peer acknowledged their
   last bytes` with `unacknowledged_bytes` (2.0 to 4.1 MB in each of the 11 runs after the fix) and `waited` (up to 0.84 s).
   After the fix: the download under a rollout restart ran 10 times in a row green (curl exit 0, SHA-256 matches, the serving
   pod drained 13 to 37 s in), and the cut download ends for curl 1 s after the last bytes (exit 92), not 77 s; the test now
   asserts that bound (15 s). Off Linux (a developer's `go test` on macOS) the hold and the reset are off (no `SIOCOUTQ`; a streaming connection's `RST` was observed not to reach the peer on macOS loopback), so the tests of `TestLingerShutdown` run on Linux only (CI, or a Linux container); `TestLingerHoldEnds` reads a fake queue and runs everywhere. Since 2026-12-01 the hold also ends when the peer reset the connection or nothing moved for 5 s ([Q-ARCH-187](../spec/architecture.md#q-arch-187--a-connection-is-held-until-the-peer-has-taken-its-last-bytes-and-a-cut-is-a-reset), refined). The `h2` stream the edge opens to curl is unchanged; no edge setting was touched.
6. **Open: the access log's `principal`, `principal_type` and `auth_method` stay `anonymous` and `none` for authenticated
   requests.** Seen in the `"log":"request"` line of a `GET /api/v1/auth/whoami` with a valid service-account token
   (`status` 200, `principal":"anonymous"`) and of every `PUT /files/…` of E1.13. The stage authenticates (the answer
   names the service account); the field is not filled. Not asserted by the suite, which reads the answers and the audit
   events; the access log is a finding for E1.5's "appears in the log stream".
7. **Fixed in the profile: the object store did not survive E1.13.** Two 500 MB uploads at once were OOM-killed at the
   1 GiB limit of SeaweedFS (`OOMKilled`, exit 137; Quader answered `504` and `500`), and the drain of E0.14 with the
   transfer loop evicted the node that hosted it: every blob lives on its `emptyDir`, so every download after that was
   `503 content_unavailable`. `deploy/dev/s3.yaml` now has a 4 GiB limit and runs on the control-plane node, like the
   edge. A consequence for tests: the metadata of a blob outlives the store's data (an upload of bytes that already have
   a blob row writes no object), so the bytes the M1 tests upload depend on the store instance (`storeNonce`, the UID of
   its pod).
8. **Fixed in the profile: the Keycloak client's redirect URI was `https://localhost:8080/…` whatever port the cluster
   was created with.** `up.sh` now sets `KC_QUADER_BASE_URL` from the edge port.
9. **Fixed in Quader: a PostgreSQL switchover made a client below its rate limit receive `429`** (`TestNPMHA`, the switchover;
   red in one run of three). k6 sent 120 requests/s on one token, below its `package_read` budget of 1,000 per 5 s, at exactly 120
   arrivals per second throughout; the switchover held the requests for 6 s; 4 to 5 s after the release, 153 requests were answered
   `429` on all three replicas. A window of 600 arrivals can exceed 1,000 only if it is charged requests that arrived before it: the
   limiter, which runs after the authentication because its bucket is the token, counted each request in the window of its check, and
   a token lookup whose cache entry had expired (`auth.tokens.cache_ttl`, 15 s) waited for the database, so every request of that token
   on that replica reached the limiter at the release. Fix
   ([Q-HA-66](../spec/ha-and-helm.md#q-ha-66--the-rate-limit-window-of-a-request-that-a-database-outage-held)): step 5 of the chain
   records `RequestInfo.Received`, and the API and endpoint limits call `Limiter.TakeAt` with it, which counts and decides the request in
   the window it arrived in ([valkey.md](valkey.md)). Regression: `TestLimiterCluster` in
   [internal/cluster/kv/limiter_test.go](../../internal/cluster/kv/limiter_test.go) ("requests a stage held are charged to the windows they
   arrived in": 24 held requests of a client at 8/s are all admitted by arrival, 10 by the time of the check, and a client at twice its
   rate is still held to its burst) and `TestAuthenticationStage` in [internal/httpserver/chain_test.go](../../internal/httpserver/chain_test.go)
   (`Received` lies before the authentication). After the fix the switchover ran three times in a row with k6 only `2xx` and `304`.
   Not run by this change: the integration tier's rate-limit tests (`test/integration`), whose stack was in use.
10. **Fixed in Quader: one replica lost its cached forwarded search right after the remote was created, and the claim's search
   asked the upstream again** (`TestNuGetSearchClaimTiming`, `the upstream saw 1 new searches`; Test and Release run 41441061809
   on 17f0e54, and on the dev cluster 4 of 4 targeted runs with the same cache code). The test warms the three replicas within
   about one second of creating its remote (CI: 0.97, 1.01 and 1.05 s after the creation; locally 0.75, 0.78 and 0.84 s). A
   replica applies every `repo_config` change twice, at once and again with its change-log poll up to
   `cluster.epoch_poll_interval` (1 s) later (R-ARCH-018), and
   `proxy_query_results` dropped every copy of the repository on each application; its fill (`Cache.Load`) also stored nothing
   while the area's epoch moved. A replica whose poll applied the creation after its warm-up search lost the copy and fetched
   again for the claim's search: in CI the one replica that had searched within the second, locally the same one of three in
   every run; by the times of its searches its poll ticked between 0.59 and 0.65 s into each second, right after its warm-up
   (the replica logs no poll, so this is inferred, not measured). Fix
   ([Q-NUGET-94](../spec/formats/nuget.md#q-nuget-94--a-forwarded-answer-fetched-under-the-remotes-current-configuration-outlives-both-applications-of-a-change)):
   the `repo_config` payload carries the `config_version` the write left, the cache drops only the copies of older versions
   (every copy on a deletion; a payload that carries no version is unreadable and flushes the cache), and a fetched answer is stored with `Cache.Set`, because the key
   holds the version. Regression: `TestR_ARCH_013_ACopyOfTheCurrentConfigurationOutlivesTheChange` in
   [test/integration/proxy/query_test.go](../../test/integration/proxy/query_test.go) (the creation, an update, another
   repository's change during a fill: all three fail on 17f0e54), `TestQueryEviction` (since F-31
   `TestChangeEviction` in [internal/repository/change_test.go](../../internal/repository/change_test.go)) and the payload's version in `TestCreateReadUpdate`.
   After the fix, on the dev cluster: `TestNuGetSearchClaimTiming` alone 5 of 5 green, with the warm-ups still 0.76 to 0.90 s
   after the creation and no upstream search after the claim, then `make e2e SET=nuget` twice in a row green (79 tests and
   subtests, 274 s and 275 s).
11. **Fixed in the harness: one `kubectl get pods` that did not reach the API server ended a drain test** (`TestDrainRoles`, twice
   on the dev cluster on 2026-11-06 at a load average of 16 to 27 on 20 CPUs: `Unable to connect to the server: net/http: TLS
   handshake timeout` in `livePods`, once before the first eviction and once during it). The listing is a read of the kind API
   server, not of Quader, so `podsOfIn` ([env_test.go](../../test/e2e/env_test.go)) repeats a call whose error says it never reached
   the server up to three times, 2 s apart; any other error, and a fourth unreachable answer, still fail the test.
12. **Fixed in the harness: two requests through a broken `kubectl port-forward` failed the set `vuln`** (Test and Release run
   42160309458: `EOF` in the warm-up of `TestVuln_R_VULN_017_NPMAuditThroughEveryRepository` and in a refusal check of
   `TestVuln_R_VULN_027_AcrossReplicasAndWithoutValkey`, both through `apiAtPod`; neither edge pod logged them, and the edge logs
   every connection, empty ones included, so they never reached it). A setup request through one replica's forward already renews
   the forward and repeats itself (`getOverForward`, `overForward`); the warm-up now uses it, and the refusal checks of
   `wantRefused` send their GET, HEAD, conditional and Range requests through `safeOverForward`, which does the same for a request
   that is safe to repeat. An HTTP status is still an answer, and every repeat is logged with the transport error.
13. **Fixed in the harness: `TestNPMHA_R_REPO_058_ValkeyStoppedForAWholeMirrorPass` compared a status read at the pass's end with one read
   later** (Test and Release run 42167251206): the two differed only in `bound.usedBytes` (0, then 209,896), which the storage usage fold
   (F-55) writes after the pass ended. The test takes its reference after the fold now (`awaitFolded`: `usedBytes` counts the bytes of the
   last complete pass), so the comparison checks what it means to, that every replica answers the same settled status.
14. **Fixed in the harness: a scheduled KEV sync fell into the window of an audit test** (Test and Release run 42173973459,
   `TestVuln_R_VULN_017_NPMAuditThroughEveryRepository/no_request_to_an_upstream_during_the_audits`: the test advisory source saw 1 request
   at 06:41 UTC; `vuln-sync-kev` is scheduled `41 */6 * * *`, so it fires at 06:41 UTC, and the OSV sync every 15 minutes is the same hazard).
   The request is the scheduler's (inferred from the time and the schedule; the run kept only the stub's counts), not an audit path's: the audits are answered from Quader's data (the package documents are warmed
   and the npm test upstream saw none). The test could not tell the two apart, and it did not print the request. The profile
   [values-vuln.yaml](../../deploy/dev/values-vuln.yaml) switches the three scheduled syncs off (no test relies on one: each
   starts its sync through the task API), and the two tests that assert on the source print its request log when they fail.
15. **Fixed in the harness: the finding of `blockMalicious` was read on another process than the one waited for**
   (run 42173973459, `TestVuln_R_VULN_027_AcrossReplicasAndWithoutValkey/R-VULN-027_with_Valkey_stopped_as_well`: B answered 200 after
   570 ms, the finding read straight after said `Blocked:true`). The download runs on the `packages` replica B, the finding is read on
   the `api` replica B; both decide from the policy of their own repository snapshot, which a replica applies at its own change-log
   poll (`cluster.epoch_poll_interval`, 1 s; R-VULN-027, R-ARCH-018), and with Valkey stopped there is no early eviction. The
   product follows the spec; the test now waits for the finding to stop blocking on the `api` replica within the same 2 s.
16. **Fixed in the harness: the clients' own TLS close ended their `kubectl port-forward`** (nightly 43698804297, `e2e (vuln)`:
   `TestVuln_R_VULN_011_R_VULN_018_AnAdvisoryAppearsLate/R-VULN-018_with_Valkey_stopped_as_well`, `GET …/vulnerabilities/trove.json: EOF`;
   nightly 44067104691, `e2e (vuln-long)`: `TestVulnLong_R_VULN_026_RestoreKeepsBlocksAndTriage`, five probes of one restored packages
   pod cut by EOF or a reset). Each time the forward's kubectl process had ended with `An error occurred forwarding … read tcp4
   127.0.0.1:…->127.0.0.1:8080: read: connection reset by peer` and `error: lost connection to pod` (the `portforward-*.log` of the
   artifacts; four ends of the same forward within one second in the restore), and in the first run the pod logged the two requests
   before the cut one and never the cut one. The reset came from the pod's own socket after an answer: the server writes the
   answer of a `Connection: close` request and closes; the client's TLS close_notify, sent as soon as it has read the answer, can
   reach the server's socket before that close, and Linux then closes with a reset because data was left unread. The kubelet's copy
   reads the reset and kubectl ends the whole forward. Stubs of the test do it too (the forwards to `svc/osvstub` and `svc/npmstub`
   of the green nightly 44186978088 ended the same way). Reproduced on Linux with a Go server, a copying proxy in the kubelet's
   place and the e2e client's transport: 3 of 200 connections ended in the reset with an immediate close, all 200 with the
   server's close 20 ms late (a busy node), none of either when the client closes without close_notify. The harness clients
   (`api`, the stub control clients, the CI issuer double) now close that way (`quietTLS` in
   [m1_env_test.go](../../test/e2e/m1_env_test.go), [Q-HA-303](../spec/ha-and-helm.md#q-ha-303--the-harness-clients-close-their-tls-connections-without-close_notify-so-a-closing-connection-does-not-end-a-kubectl-port-forward)).
   It is not a request Quader dropped: a client of the edge gets its answer in full whatever the teardown does, and the cut
   request never reached the pod.
17. **Explained in the setup: `make dev-up` failed on a runner that was slow in every step** (nightly 44067104691, `e2e (ci-ha)`:
   `quader-db has 1 ready instances, want 2`, then Keycloak `exceeded its progress deadline`). The steps without network were slow too
   (freeing disk space 368 s against 85 to 155 s on the other hosted legs, `make image` 847 s against 111 to 173 s, `make dev-down` 116 s
   against 2 to 29 s); image pulls took up to 156 s each, and no pull failed. The machine, not the profile or a registry. `up.sh` now
   prints what the cluster says when a dependency fails (pull failures as a cause outside the repository, the slowest pulls, the probe
   restarts, the pods that are not ready, the machine's pressure), and Keycloak's startup probe no longer restarts a slow start inside
   up.sh's 10-minute wait ([Q-HA-304](../spec/ha-and-helm.md#q-ha-304--a-setup-that-fails-says-whether-a-registry-or-the-machine-was-the-cause-and-the-test-idp-is-not-restarted-inside-the-wait)).
   A runner this slow still fails the leg; re-run it.

## TLS in the suite

The suite and the profile are TLS on every connection ([local-profile.md](local-profile.md)). What that meant for the
harness:

- `deploy/dev/e2e.sh` defaults to `QUADER_DEV_SCHEME=https`, `QUADER_DEV_OPS_SCHEME=https` and
  `QUADER_DEV_CA_FILE=.dev/pki/ca.crt`. k6 requests `https://localhost:30443` (the edge's HTTPS NodePort; the
  certificate names `localhost`) and resolves that name to the control-plane node's address on the Docker network
  (`QUADER_E2E_K6_HOSTS_ADDR`); the CA is mounted into the k6 container as `SSL_CERT_FILE`. The edge URL for the host
  stays `https://localhost:<port>`.
- The API-server proxy to `:8081` is addressed as `https:<pod>:8081`; it does not verify the pod's certificate. The
  checks that matter for the certificate (E0.15, E0.16) connect differently, as described above.
- `TestE07NetworkPolicy` completes a TLS handshake with `openssl s_client` from a pod in `default` and reads the status
  line; the `Host` is the default endpoint's (`localhost`), because the chart gives the default endpoint a host check
  once a further endpoint exists.
- `TestE12Valkey` uses the Valkey operator's names: port 16379, password from `$VALKEY_PASSWORD` in the pod, user
  `default`. The wrong-password case creates a Secret with a `password` key only, because the profile's chart values
  use the `default` user.
- The Valkey outage cannot scale the StatefulSets alone (the operator restores them), see
  [local-profile.md](local-profile.md#valkey-and-sentinel).

## The npm client matrix

The npm acceptance matrix of [R-NPM-045](../spec/formats/npm.md#r-npm-045--client-acceptance-matrix) runs eight real
clients against the `scatter` profile: npm 10, 11, 12, pnpm 10, 11, 12, Yarn 4 (Berry) and Yarn 1.22 (Classic). This page
describes how the suite gets them; the scenarios are described with the tests that use them. The decisions are
[Q-NPM-44](../spec/formats/npm.md#q-npm-44--how-the-end-to-end-suite-gets-the-eight-clients) and
[Q-NPM-45](../spec/formats/npm.md#q-npm-45--the-nodejs-the-clients-run-on).

```
test/e2e/clients/
  package.json         one npm alias per row, exact version ("npm12": "npm:npm@12.2.1", "yarn4": "npm:@yarnpkg/cli-dist@4.18.1", ...)
  package-lock.json    the integrity of every package; generated by npm, not edited
  bin/<row>            the wrapper of a row: npm10 npm11 npm12 pnpm10 pnpm11 pnpm12 yarn4 yarn1
  fwd/                 the TCP forwarder (Go, unit-tested without a build tag)
  Dockerfile           FROM the pinned Node image, npm ci --ignore-scripts, then the install script of pnpm 12 only
  build.sh             builds fwd for linux/<arch> and the image (make npm-clients-image, deploy/dev/e2e.sh)
  check-pins.mjs       what make versions-check verifies about all of the above
```

- **The pins live once.** The versions are `package.json` and its lockfile. The clients' image is built on the Node.js image that builds
  the user interface (`NODE_BUILD_IMAGE` in [tools/versions.env](../../tools/versions.env)), whose tag `make versions-check` holds to
  `web/.nvmrc`. The same target runs `check-pins.mjs`: every alias is
  `npm:<package>@x.y.z` (no range), the lockfile resolves each alias to exactly that package and version, and every
  alias has a wrapper and every wrapper a pin. Renovate groups the aliases as "npm clients" and opens no major for them
  ([renovate.json](../../renovate.json)); changing the rows is an edit of the spec table and of `package.json`.
- **No second client in the image.** The `npm`, `npx` and `corepack` of the Node image are removed, so a test that
  types `npm` fails instead of running an unpinned npm; Corepack would download clients at run time and is not used.
  Yarn 4 is `@yarnpkg/cli-dist`, the package that carries the Yarn 4 CLI itself, which needs no `yarnPath` and no download.
- **One Node.js for all rows.** The image runs the Node.js of `web/.nvmrc`. The `engines` ranges (read from the
  clients' lockfile on 2026-12-09, the pnpm rows again on 2026-12-16) accept it for every row: npm 12.2.1 needs `^22.22.2 || ^24.15.0 || >=26.0.0`, npm 11.21.1
  `^20.17.0 || >=22.9.0`, npm 10.9.9 `^18.17.0 || >=20.5.0`, pnpm 11.29.1 `>=22.13`, pnpm 10.34.9 `>=18.12`, Yarn 4.18.1
  `>=18.12.0`, Yarn 1.22.22 `>=4.0.0`. pnpm 12.29.0 (`>=18`) does not run on Node.js at all: its install script replaces the
  launcher with the native binary of its platform package, so the Dockerfile runs `npm rebuild pnpm12` (all other scripts
  stay off); with the script skipped the launcher falls back to Node.js and may download a binary at first use.
  Verified: `<row> --version` prints the pinned version for all eight rows in the built image (2026-12-09, the pnpm 11 and 12 rows again on 2026-12-16, Node.js 26.14.0),
  and `pnpm12` also runs with no `node` on `PATH`. The scenario list of every row runs on it ([the matrix](#the-matrix-and-what-is-not-applicable)); pnpm 10 runs an
  `npm` from its `PATH` for `whoami`, `view` and the upload of `publish`, which the image does not have, so `bin/pnpm10`
  puts `shim/npm` (the npm11 row) in front.
- **The base URL is the real one.** Each client pod runs `fwd -listen 127.0.0.1:<edge port> -to <target>` as its only
  process. The clients therefore use `https://localhost:<edge port>` exactly as the setup snippets
  ([R-NPM-041](../spec/formats/npm.md#r-npm-041--client-setup-instructions)) print it, and TLS verifies `localhost`
  against the dev CA (the certificates of the edge and the listener both carry `localhost`,
  [deploy/dev/pki.yaml](../../deploy/dev/pki.yaml)). `fwd` relays bytes and terminates nothing. Its default target is
  the in-cluster HAProxy Ingress HTTPS port, `haproxy-ingress.ingress-controller.svc.cluster.local:443`
  (`QUADER_E2E_NPM_CLIENTS_TARGET`; verified on the 0.16.3 chart: the smoke test and the matrix reach the cluster through it).
  `fwd -target-file /tmp/target` makes a test pin the client to one `packages` pod
  ([Pinning a client to a replica](#pinning-a-client-to-a-replica)).
  `fwd` logs one line, `target closed the connection first`, for a connection that the target ended before the client did, with
  `age`, `idle_at_close` and `client_bytes_met_closed_connection` (the client sent bytes after the close). It is the witness for a keep-alive
  connection that lost a request to the edge's idle limit: the client sees `ECONNRESET` / `socket hang up`, and the edge has no line for
  the request. The dev edge keeps an idle connection for 90 s (`timeout-keep-alive` in
  [haproxy-values.yaml](../../deploy/dev/haproxy-values.yaml)), longer than npm's last retry delay of 60 s
  ([Q-HA-136](../spec/ha-and-helm.md#q-ha-136--the-dev-edge-keeps-an-idle-client-connection-longer-than-npms-longest-retry-delay)).
  The lines are in the cluster-state artifact, `log-quader-quader-e2e-npm-<n>`.
- **The CA is mounted, not baked.** `deploy/dev/e2e.sh` writes the dev CA into the ConfigMap `quader-e2e-npm-ca`, the pod
  mounts it at `/etc/quader-ca/ca.crt` and sets `NODE_EXTRA_CA_CERTS`, which Node.js itself reads (npm, pnpm 10 and 11,
  both Yarn lines). Verified: the native pnpm 12 verifies the dev CA's certificate with that variable alone; none of its
  scenarios needs pnpm's `ca`/`cafile` setting. The pod follows the restricted Pod Security profile
  (non-root, read-only root filesystem, `/work` as `HOME`, `/tmp`, both emptyDir, no service account token) and runs on
  the control-plane node like the driver.
- **Running a client.** `kubectl -n quader exec quader-e2e-npm-0 -- npm12 --version`. The Go side is
  `npmClientExec(t, pod, argv...)` in `npm_clients_test.go`; `QUADER_E2E_NPM_CLIENTS_PODS` (default 1) sets how many pods
  `e2e.sh clients` starts, `quader-e2e-npm-0` to `-<n-1>`.
- **The smoke test.** `TestNPMClients` has two subtests: `R-NPM-045 every gate row runs --version` compares every
  wrapper's output with the version in `package.json`, and `R-NPM-045 the base URL reaches the cluster with a verified
  certificate` requests `/api/v1/system/ping` from the pod through the forwarder with a plain Node.js `https.get`.

## The npm tests

`make e2e SET=npm` (CI job `e2e-npm` on a push that changes npm's own paths or shared code, the reference leg; nightly job `format-npm`) runs the eight clients and the criteria E2.1 to E2.12 of the
[roadmap](../coverage/roadmap.md) that need a cluster, but E2.11, which is the legs `npm-ha` and `npm-ha-crash` ([below](#drain-and-failover-under-npm-load)); `make e2e SET=npm-closing` adds what the run that closes a phase adds
([Q-NPM-46](../spec/formats/npm.md#q-npm-46--what-marks-the-run-that-closes-the-phase), [releasing.md](releasing.md#the-run-that-closes-a-phase)).
`e2e.sh` builds the clients image, starts three client pods and the counting upstream, and the tests switch the cluster to the
`scatter` profile once ([useScatter](../../test/e2e/m1_env_test.go)). Decisions: Q-NPM-46 to Q-NPM-49 in [npm.md](../spec/formats/npm.md).

| Test | Criterion | What it does |
|---|---|---|
| `TestNPMClients` | R-NPM-045 | the smoke test: every wrapper prints its pinned version, the base URL reaches the cluster with a verified certificate |
| `TestNPMMatrix` | E2.1, E2.7, E2.8, R-NPM-040, R-NPM-042, R-NPM-043 | the scenario table below for each of the eight rows, rows side by side |
| `TestNPMReplicas` | E2.3, E2.10 | publish on replica A and `npm view` on replica B (20 rounds); a validator answered 304 by every replica and invalid after a publish elsewhere, for `npm-local` and for a remote after an upstream change; `npm unpublish` whose requests reach different replicas (read from each replica's `quader_npm_requests_total`); the scenario list of one row during `FLUSHALL` every 1.5 s, and during a Sentinel failover; an unpublish whose answer the edge drops; a cache invalidation in force on every replica within `epoch_poll_interval` plus 1 s |
| `TestNPMCollapse` | E2.2, E2.9 | three `npm ci` at once against three replicas from the reference lockfile of [perf/npm](../../perf/npm) through a fresh virtual repository over `npm-local` and a fresh remote on the counting upstream (the lockfile's registry key is the only thing rewritten): exactly one tarball request each, at most one document request each; 100 concurrent misses on two replicas with `pg_stat_activity` and `pg_locks` sampled; Valkey stopped (bursts from client pods pinned to two replicas); a flight lock lost with `FLUSHALL` (at most one duplicate fetch, one cache entry); a killed holder |
| `TestNPMUpstream` | E2.4, E2.5 | an install on a warm cache with the upstream down and the metadata expired; the negative cache; a claimed namespace never requested from the upstream; the shadowing check of R-REPO-048 with a `deploy` holder, a `manage` holder and the upstream down |
| `TestNPMEndpoint` | E2.12 | every row lists and installs only the exposed versions of `@acme<run>/sdk` through the endpoint `customers` with a bound token, the hidden version is a 404, tarball URLs and bodies name only the endpoint, a narrowed rule invalidates the ETag on every replica, an uncached remote version is a 404 with no upstream request and the same install through `default` fills the cache |
| `TestNPMProjectPartner` | R-AUTHZ-026, R-AUTH-020 | a project service account with npm ([The project tests](#the-project-tests)): publish into the project's local repository, `npm` and `pnpm` installs through the project's virtual repository (the local member's package and one from the remote member), a package outside the project is `E404`, the revoked token is a `401` |
| `TestNPMSignatures_R_SIG_050_…` | R-SIG-050 | a signing identity imported by the test (and removed at its end), the counting upstream announcing registry.npmjs.org's key of left-pad's recorded signatures (`POST /-/stub/keys`), a remote and a virtual repository of the case's own over `npm-local`: npm 12 publishes through the virtual repository, the document carries Quader's signature, a project installs the package and left-pad, and `npm audit signatures` exits 0 with "2 packages have verified registry signatures"; npm reads the keys from the public Sigstore TUF repository first, so the client pod reaches it ([R-SIG-050](../spec/signatures.md#r-sig-050--npm-registry-signatures-of-local-packages-and-the-keys-endpoint)) |
| `TestNPMSignatures_R_SIG_028_…` | R-SIG-028 | abbrev@3.0.1 of registry.npmjs.org with its provenance bundle ([testdata/npm-provenance](../../test/e2e/testdata/npm-provenance), 2.4 KB and 10 KB; npm verifies a provenance only against the public Sigstore, so the tests' virtual one cannot stand in) published to `npm-local` by a PUT of the test (409 on a rerun); once `npm-local`'s document names `dist.attestations`, npm 12 installs it from `npm-local` and `npm audit signatures` exits 0 with "1 package has a verified attestation" |
| `TestNPMClosing` | E2.1, E2.2, R-NPM-045 | closing run only: the matrix and the cold install with Valkey stopped (every replica ready and degraded), and a read-only subset against `https://registry.npmjs.org` for every row |

### The matrix and what is not applicable

[npm_matrix_test.go](../../test/e2e/npm_matrix_test.go) holds one table of scenarios (`npmScenarios`); the rows are `npmGateRows`. A cell has one of
three outcomes, in the log line of the subtest, in the table of counts that `TestNPMMatrix` logs per row, and in `.out/e2e/npm-matrix.json`:
**passed**, **failed** and **not applicable** (the client cannot run the scenario; the reason is in the log and below). Nothing is skipped silently.

The client sees nothing but the snippet: [setupSnippet](../../test/e2e/npm_matrix_test.go) renders the `configure` template of npm's
`SetupTemplates` with the data the setup API gives it (the edge's registry URL, the keyed credential line, always-auth because `npm-local` requires
authentication) and writes it to the file the template names. Everything else the clients need goes through the environment of the command
(`npmClient.environment`): `HOME`, the caches, no telemetry, `YARN_NPM_MINIMAL_AGE_GATE=0` ([Q-NPM-47](../spec/formats/npm.md#q-npm-47--where-the-matrix-puts-the-snippets-and-what-it-adds-through-the-environment)).
The registry is `npm-all` when the build serves the virtual class and `npm-local` until then (`npmFixture.registry`); the scenarios do not change.

| Scenario | npm 10, 11, 12 | pnpm 10, 11, 12 | Yarn 4 | Yarn 1.22 |
|---|---|---|---|---|
| `configure` (E2.8) | `npm config get registry` | `pnpm config get registry` | `yarn config get npmRegistryServer` | `yarn config list` |
| `whoami` | `npm whoami` | `pnpm whoami` | `yarn npm whoami` | n/a: no such command |
| `ping` (E2.7) | `npm ping` | `pnpm ping` | n/a: no such command | n/a: no such command |
| `publish`, scoped and unscoped | `npm publish` | `pnpm publish --no-git-checks` | `yarn npm publish` | `yarn publish --new-version` |
| `install-local` | `npm install` | `pnpm add` | `yarn add` | `yarn add` |
| `install-remote` (`@cobalt/dusky-gauge` and `left-pad` from the counting upstream through `npm-all`) | `npm install` | `pnpm add` | `yarn add` | `yarn add` |
| `dist-tag` add, list, remove | `npm dist-tag` | `pnpm dist-tag` | `yarn npm tag` | `yarn tag` |
| `deprecate` set and clear | `npm deprecate` | `pnpm deprecate` | n/a: no such command | n/a: no such command |
| `unpublish` | `npm unpublish` | `pnpm unpublish --force` | n/a: no such command | n/a: no such command |
| `login` (R-NPM-021), in a home of its own, a token as password, npm's beside a token line that no longer authenticates; the web login is `test/integration/login`'s | `npm login --auth-type=legacy` under a pseudo-terminal | `pnpm login --auth-type=legacy` (pnpm 10, which hands it to npm); n/a for pnpm 11 and 12, which log in through the browser only | `yarn npm login` under a pseudo-terminal | n/a: `yarn login` only stores the name and e-mail locally and sends no request |
| `audit` (R-NPM-038): `left-pad` and `@cobalt/dusky-gauge` from the counting upstream and the row's own package through `npm-all`; the report lists the advisories 1900001 and 1900003, the provider's log never the row's package | `npm audit`, which prints the `npm-notice` of the withheld name; then `npm audit` at `npm-local`: 501 and the text of R-NPM-038 | `pnpm audit` (pnpm 10: n/a, it speaks only npm 6's audit endpoints, which answer 501; Q-NPM-65) | `yarn npm audit` | n/a: `yarn audit` goes to registry.yarnpkg.com whatever `.npmrc` says |
| `search` (R-NPM-037): the row's two packages by its tag, then only the scoped one with `scope:e2e` | `npm search --json` | `pnpm search --json` | n/a: no such command | n/a: no such command |
| `deferred-endpoints` (R-NPM-043) | `token list`, `profile get`, `org ls`, `access get status`, `owner add` | n/a: npm's commands | n/a | n/a |
| `lockfile-reinstall` | `npm ci` | `pnpm install --frozen-lockfile` | `yarn install --immutable` | `yarn install --frozen-lockfile` |
| `yarn4-lockfile` (R-NPM-042) | n/a | n/a | `yarn.lock` holds no URL of the registry | n/a |
| `yarn4-switch-registry` (R-NPM-042) | n/a | n/a | install through `npm-all`, point `npmRegistryServer` at `npm-remote`, `yarn install --immutable` | n/a |
| `pnpm-workspace` (R-NPM-040) | n/a | 3 internal and 300 corpus packages: install, install `--frozen-lockfile`, delete `node_modules`, install again | n/a | n/a |

The logins ask for a user name and a password only at a terminal; `npmClient.execPTY` runs them under `script` and types each answer
once the client has printed its prompt (`Username:`, `Password:` for npm 10 to 12, pnpm 10 and Yarn 4;
[typeahead](../../test/e2e/typeahead/typeahead.go), without the build tag, checked by `go test ./test/e2e/typeahead/`). An answer
typed before its prompt is lost: npm's prompt (Node's readline) reads everything typed so far at the first prompt, keeps one line and drops the
rest, so a client that started slowly waited at `Password:` until its context ended (run 50418944804, during the Valkey flushes,
and the request never reached the edge). Stdin stays open until the client ends, the 2-minute context ends one that does not, and
the output ends with the transcript of which prompt was answered when, never with an answer.

### Repositories of a test

The fixture ([npmFx](../../test/e2e/npm_env_test.go)) creates `npm-local`, `npm-remote` (the counting upstream) and `npm-all` (the virtual repository over both, deployment
target `npm-local`) once per run. A virtual repository accepts only `read` and `manage` in a policy (R-AUTHZ-009) and is read through the members the caller can read, so the
publisher holds `read`, `deploy` and `delete` on `npm-local` and `read` on the other two. A test that changes the upstream, stops it, or needs an empty cache makes a remote and a
virtual repository of its own (`upstreamRepos`) and deletes them when it ends. That is not only tidiness: the shadowing check of R-REPO-048 asks every remote of every virtual
repository that contains the target, so a remote left behind whose upstream was stopped keeps its circuit open for five minutes and answers every first publish into `npm-local`
with `503 shadow_check_unavailable`; a document that a test made the upstream publish a future version of stays in the cache, because an older copy never marks a version
removed (R-NPM-026). Tokens: `freshSAToken` revokes the earlier tokens of the account first (`token_limit_reached`).

### Pinning a client to a replica

`fwd -target-file /tmp/target` ([test/e2e/clients/fwd](../../test/e2e/clients/fwd)) relays to the address in the file while the file holds one, to the edge otherwise.
`pinClient(t, pod, webPodIP)` writes `<pod IP>:8080` and `unpinClient` empties it. The client still connects to `https://localhost:<port>` and verifies the
certificate for `localhost`, which the web pods' listener carries. `pinnedClient` checks the file after writing it. The tests that pin (E2.2, E2.3, validators, E2.12)
restore the edge target with a `defer`.

### The closing run

`SET=npm-closing` exports `QUADER_E2E_NPM_CLOSING=1` and runs `TestNPMClosing`; without the variable the test fails, so it cannot be absent from the closing run. The
workflow adds this leg, and the three 30-minute fuzz legs of `make fuzz-npm`, when it is dispatched with `closing=true`.

### Findings of the npm tests

Found while building the matrix and running it through `npm-all`, in the order they were found; the first is fixed, the rest are recorded in the spec (Q-NPM-47, Q-NPM-49).

- **`npm deprecate` waited 70 seconds.** The metadata `PUT` of a deprecation answered 501, npm retries a `PUT` on any 5xx. The answer is now the 404 of R-NPM-043
  (`TestR_NPM_043_DeprecateIsRefusedWithoutRetries`).
- **pnpm 11 and 12 ignore a credential with an environment variable in a project `.npmrc`.** The pnpm snippet now names `~/.npmrc`.
- **pnpm 10 shells out to `npm`** for `whoami`, `view` and the upload of `publish`; the image has no npm, so it has a shim (the npm11 row) on pnpm 10's `PATH` only.
- **Yarn 4 quarantines a version younger than `npmMinimalAgeGate`**; the matrix sets the gate to 0 in the environment, not in the snippet.
- **`yarn npm publish` needs an installed project**: the package directory is installed once (no dependencies, no request) before it publishes.
- **`pnpm audit` retries a 501 `POST`** (10 seconds, then a minute) on pnpm 10, 11 and 12, which contradicts the premise of R-NPM-001 that a 501 on a `POST` costs nothing. Since audit
  is built (R-NPM-038), pnpm 11 and 12 get the provider's answer through `npm-all`. **pnpm 10 speaks npm 6's audit protocol**: it posts to `-/npm/v1/security/audits/quick` and then to
  `-/npm/v1/security/audits`, never to the bulk endpoint, and both answer 501 (2 min 20 s with its retries, measured locally with 10.34.9). The owner kept pnpm 10 as a gate row with its audit scenario not applicable (Q-NPM-65).
- **Only npm prints the `npm-notice` of a partial audit** on a successful answer; pnpm 11 and 12 and Yarn 4 do not, so their users do not see that names were withheld
  ([H-302](../security/data-and-secret-flow.md#h-302--pnpm-and-yarn-do-not-show-that-an-audit-was-partial)).
- **`yarn audit` ignores `.npmrc` and goes to registry.yarnpkg.com**; **`yarn login` sends no request**; **Yarn 4 has no unpublish, deprecate or search**. All are `not applicable` with those reasons.
- **`npm owner ls` succeeds** (it reads the maintainers); the criterion of R-NPM-043 names `npm owner add`.
- **pnpm before 11.28.12 and 12.20.0 cannot unpublish or deprecate through a virtual repository.** It reads the package with a plain `GET`, whose `_rev` on `npm-all` is the merge's synthetic one, and sends
  it back; the write answers 400 `npm_virtual_rev` at once with the deployment target's address (the owner's (d) of Q-NPM-68). npm, pnpm 10 and the later pnpm 11 and 12 use `?write=true` (measured, Q-NPM-68).
  The pinned pnpm 11.29.1 and 12.29.0 are such later ones: since 2026-12-16 every row unpublishes and deprecates through `npm-all`, and the scenarios
  no longer send the pnpm rows to `npm-local` (Q-NPM-49 point 5 had them do so).
- **A virtual repository needs `read` on its members.** A token that reads `npm-all` and not its members gets 404 for everything (R-AUTHZ-009 rule 2); the customer endpoint's token and every fixture grant the members.
- **The shadowing check couples unrelated repositories** (above): one remote with an open circuit anywhere in a virtual repository that contains `npm-local` blocks first publishes for holders of `deploy`.
- **`kubectl exec -i` with an empty standard input never ends.** An empty file is made without stdin (`npmClient.write`); every write is bounded to two minutes. It cost one run 45 minutes.
- **`kubectl port-forward` loses connections under 50 at once**, so the collapse tests start their bursts inside the cluster, from the client pods pinned to a replica (`burstGet`).
- **The replicas' pollers hold short transactions** (`ListClusterEpochs`, a few milliseconds each) that a sample of `pg_stat_activity` catches as `idle in transaction`; the E2.9 check counts only a session idle in a transaction for more than 700 ms, against an upstream delay of 1.5 s.
- **A CPU-starved `web` pod was OOM-killed by P-8** (CI run 41206031404: 587/s served at a p50 of 3.7 s, then 1,998 unexpected ends and 761 refused
  connections). Reproduced locally with `--set web.resources.limits.cpu=250m` on the dev profile: P-7 served 865/s at a p50 of 4.5 s (k6 dropped 51,931
  iterations for want of free virtual users), P-8 289/s, then the pod was `OOMKilled`; P-8 counted 1,354 `connection_refused`, 1,995 `eof` and 102 `reset`.
  With the memory guard ([Q-ARCH-240](../spec/architecture.md#q-arch-240--a-replica-admits-what-its-memory-holds-memory-slots-and-a-heap-gate-in-step-4))
  the same run ended without a restart and without a failure: P-8 served 270/s and shed 20,501 requests, P-7 served 256/s and shed 50,577. P-7 serves
  fewer than before because the requests k6 no longer has to hold are sent and refused: a shed answer costs the starved pod CPU too, and k6 does not
  honour `Retry-After` (the dropped iterations fell to 3,171).

### Not covered by the npm tests

- A test build of the plug-in with a higher `npmRenderVersion` next to the current one (R-NPM-046): `document.RenderVersion` is a constant hashed into the validator (`Inputs.ETag`), so the criterion needs a second image with another constant next to the first; this suite builds one image and has no test for it. Open: a build-tag or ldflags variant of the constant in WP2.8's harness.
- The pooler profile (R-HA-058, from M5) and the slow upload (R-NPM-007, covered by a 64 MiB publish over several seconds in `test/integration/npm/big_test.go`).
- E2.8's package list, the sanitized README and the comparison of the setup page with `setupSnippet` are no client test: they are the
  browser journey `formats/npm/packages.spec.ts` ([A format's browser journeys](#a-formats-browser-journeys)), which this set runs as
  `TestNPMJourneys_R_UI_047_PackagesSettingsAndMirror`. Its repository is its own local npm repository, not `npm-all`.
- E2.11 (drain and failover under npm load) is in [its own section](#drain-and-failover-under-npm-load). The second build with another
  `npmRenderVersion` is still open after WP2.8: the constant lives in `internal/formats/npm/document`, which has no build-time variant yet,
  and that package was another work package's while WP2.8 was built.

## Drain and failover under npm load

`make e2e SET=npm-ha` (CI leg `e2e-npm (npm-ha)`, nightly and on dispatch since 2026-11-01, owner) and `SET=npm-ha-crash` (no CI leg; run by hand) are exit criterion
E2.11 of the [roadmap](../coverage/roadmap.md) and the M2 part of work package WP2.8: variant A of
[R-HA-059](../spec/ha-and-helm.md#r-ha-059--node-drain-without-outage)'s drain test and the PostgreSQL-switchover and Valkey-failover
scenarios of [R-HA-052](../spec/ha-and-helm.md#r-ha-052--failure-injection-test-suite) in the first leg, its pod crash with three
force-deletes in the second, each under the npm part of R-HA-059's load. The drain per role (`TestDrainRoles`, set `drain-roles`, [above](#the-cut-into-roles-phase-6a)) runs the same load
beside its own ([Q-HA-94](../spec/ha-and-helm.md#q-ha-94--the-load-of-the-drain-per-role)). `SET=npm-ha-soak` (job `npm-ha-soak` of the nightly Performance
workflow) runs the pod crash with ten force-deletes over 20 minutes and then the npm load scripts of R-ARCH-027 as a report.
`SET=npm-ha-closing`, the one leg a closing dispatch runs instead, runs all of it and adds the 5-minute Valkey outage, which R-HA-052 keeps
for the full suite ([Q-HA-67](../spec/ha-and-helm.md#q-ha-67--where-and-how-often-the-scenarios-under-npm-load-run)). The harness of the npm tests is the base
(three client pods, the counting test upstream, the scatter profile with three `api`, three `packages` and four `worker` replicas); the M0 drain harness
(`startPodWatch`, `checkEvents`, the driver's probe jobs, `startMonitor`) is reused. Decisions:
[Q-HA-65 to Q-HA-69](../spec/ha-and-helm.md#q-ha-65--the-npm-part-of-r-ha-059s-load-before-nuget-exists-and-how-its-commands-are-counted) and
[Q-ROAD-9](../coverage/roadmap.md#q-road-9--what-wp28-builds-of-r-arch-027s-load-scripts-and-where-they-run).

### The load

| Source | What it runs | Where |
|---|---|---|
| eight `npm ci` loops | `npm11 ci --cache <new directory>` of the fixture's lockfile through `npm-all`, at most every 32 s per loop and the loops 4 s apart in the HA legs (`haCIEvery`, [Q-HA-563](../spec/ha-and-helm.md#q-ha-563--the-npm-load-of-the-ha-legs-is-paced-and-its-k6-tarballs-are-small)), as fast as they run elsewhere; npm's default retries; update notifier, fund and audit off as in the matrix | the three client pods, loops spread over them |
| one publish loop | `npm11 publish` of `@e2e/ha-<run>-<scenario>-pub@1.0.<n>` to `npm-local` every 10 s, counted from the start of the previous publish | client pod 0 |
| k6, [k6/npm.js](../../test/e2e/k6/npm.js) | 120 requests/s through the edge to `npm-all`: five in eight a package document with `npm install`'s `Accept` (every second round of a VU with the `ETag` it saw, so `304`s are part of it), three in eight a tarball of 128 to 640 KiB (versions 1.0.0 to 1.0.8 of the blob; 2.0.0 of 1 MiB is `npm_perf`'s and the S3 prober's), compared with its length and `sha512` | a container on the Docker network `kind` |

The fixture ([npm_load_test.go](../../test/e2e/npm_load_test.go), `npmHAFx`, once per process, about 10 s):

- the service account `e2e-npm-ha` with `read`, `deploy`, `delete` on `npm-local` and `read` on `npm-remote` and `npm-all`, and 17
  tokens: two per `npm ci` loop, which alternates them per command, and one for the publisher; the service account `e2e-npm-ha-k6`
  with `read` on the three and 20 tokens for k6, which takes them in turn per request: k6 does not slow down when answers stop, so
  while the database holds every request its downloads pile up in flight, and a token held at most the 50 parallel transfers of a
  technical token's built-in profile then (R-LIM-024, 1,000 since Q-LIM-294; on three tokens a hold of 16 s refused 168 tarballs, 2026-11-20); on 20 a hold of
  20 s leaves a token about 45 (decision 17 of the reading of 2026-11-23: the load spreads, the limit stays). The `package_read` class of
  R-API-016 budgets 200 requests/s per token with a burst of 1,000 in 5 s, and one loop asks for 475 tarballs every 2.5 s (finding 1 below);
- three packages `@e2e/ha-<run>-lib0..2` in `npm-local`, nine versions of `@e2e/ha-<run>-blob` with 1 MiB to 5 MiB of random bytes (k6's
  tarballs), one `@e2e/ha-<run>-small` of 50 KiB (P-8 below);
- the lockfile project: the corpus roots of `corpus.Reference(397)` plus the three local packages, resolved with `npm install` through
  `npm-all`. Its lockfile locks 475 packages (472 through `npm-remote`, 3 from `npm-local`; R-HA-059 asks for 400), and the install
  fills Quader's cache, so every loop runs with the cache warm. An `npm ci` of it takes 2.5 s on a quiet cluster.

**How a command is counted** ([Q-HA-65](../spec/ha-and-helm.md#q-ha-65--the-npm-part-of-r-ha-059s-load-before-nuget-exists-and-how-its-commands-are-counted)). Each loop is a shell
script (`ciLoopScript`, `publishLoopScript`) started once in its pod with `setsid`, detached from the `kubectl exec` that started it. It
writes `R <ci|publish> <start ms> <end ms> <exit status> <n> [version]` per command to `records` and keeps the output of a failed command
in `out/<n>.log`; the test ends it with a file `stop`, waits for `finished` and reads the records. A `kubectl exec` that breaks during a
fault is therefore never a failed client command, and a loop that dies leaves no records, which fails `loopsSpan`.

### The scenarios

| Test | Injection | Load | Pass conditions |
|---|---|---|---|
| `TestNPMHA` drain | `drain.sh <node>`, 2 minutes after the load started; the load runs 3 more minutes after the drain returns; six `system.probe` jobs of 330 steps | all three | R-HA-059's: every `npm` command exits `0`; k6 only `2xx` and `304`, no connection error, no wrong tarball, no dropped iteration and 95 % of the rate; the p99 of the k6 requests from the first eviction until 2 minutes after the drain at most twice the p99 of the warm-up; every acknowledged publish installs afterwards; every probe job `succeeded` with `attempt` 1, at least one moved and resumed from its cursor; no container exit 137 or `OOMKilled`, no SIGKILL or `FailedKillPod` event; no Quader pod `Pending` for more than 60 s; `drain.sh` returns within 10 minutes and the node is uncordoned |
| `TestNPMHA` switchover | `failover.sh` (`dev-failover`) after 1 minute; 1 minute after | all three | every `npm` command exits `0`, every `npm ci` loop ran a command during the switchover; k6 as above; every acknowledged publish installs; `/healthz` 200 on every pod, no restart |
| `TestNPMHA` Valkey failover | `valkey-failover.sh` (`dev-valkey-failover`) after 1 minute; 1 minute after | all three | as the switchover, and `/readyz` 200 on every pod throughout, and `quader_valkey_primary_changes_total` rises by exactly one on every `api`, `packages` and `worker` replica (R-HA-057) |
| `TestNPMHACrash` | `kubectl delete pod --grace-period=0 --force` of a random `api`, `packages` or `worker` pod (the seed is logged), every 2 minutes: three times, ten with `QUADER_E2E_NPM_CRASH_SOAK=1` (`npm-ha-soak`, `npm-ha-closing`) | `npm ci` and publish loops (R-HA-052 adds k6 only to the drain and Valkey rows) | every `npm` command exits `0`; `quader admin storage verify`, run in the worker pod, exits `0` and reports no blob without its object (`requireStorageVerified`, [Q-HA-69](../spec/ha-and-helm.md#q-ha-69--the-storage-check-of-the-pod-crash-before-quader-admin-storage-verify-exists) revisited); every acknowledged publish installs; `/healthz` 200 on every pod that was not deleted; three `api`, three `packages` and four `worker` pods ready at the end |
| `TestNPMHA` Valkey outage (the nightly's `npm-ha`; until 2026-11-23 the closing run's `TestNPMHAClosing`, which nothing had run since 2026-11-18) | `valkey-stop.sh` after 1 minute; 2 minutes in, one `packages` pod deleted with its grace period; `valkey-start.sh` 5 minutes after the stop | all three | every `npm` command exits `0`; k6 as above; the replacement pod becomes ready with `valkey` degraded; `/readyz` 200 throughout on every pod but the deleted one and its replacement; after the return, `degraded` clears on every replica within `open_duration` plus `health_check_interval` plus 5 s (15 s in the dev profile, read through `driver info`). Both ends are read from the processes' own records, not from a poll: the return is the line `Ready to accept connections` of the primary a Sentinel names (a Sentinel names it from its configuration before the process runs: 2 to 3 s before in nightly 48331244665, whose polled reading of 16.1 s failed the bound), and each replica cleared at its first line `readiness check passing` for `valkey` after that; the last replica's line ends the interval. `valkeyClearWatch` polls (the Sentinels, then every replica's `/readyz`) only to know whom to read and when, while `valkey-start.sh` still waits for the StatefulSets and the operator |
| `TestNPMPerf` | none | [perf/k6/npm.js](../../perf/k6/npm.js) | every request answered `200` or shed with the replica's `503 server_busy`; no restart of the target pod; the numbers are reported, not gated (below) |

The drain picks its node with `drainNodeVariantA`: a worker node with an `api`, a `packages` and a `worker` pod and neither the PostgreSQL primary nor
the Valkey primary, which it asks the Sentinels for. A primary in the way is moved first, before the load starts. On the three-node
profile the node still carries a Sentinel and often the PostgreSQL standby or a Valkey replica; their own disruption budgets drain them
([Q-HA-68](../spec/ha-and-helm.md#q-ha-68--the-node-variant-a-drains-on-the-three-node-local-profile)). The first eviction is the first pod
the pod watch sees with a deletion timestamp; the warm-up is every k6 request before it.

**Left out of M2 and built since, each where it runs now:** the NuGet rows of the load (`dotnet restore`, `dotnet nuget push`, k6's
20 %) in [Drain and failover under NuGet load](#drain-and-failover-under-nuget-load); the long-transfer probes of R-HA-059 and variants B
to E in [The drain under the full load](#the-drain-under-the-full-load); R-HA-057's "every replica writes to the new primary within 10 s",
the other Valkey rows of E5.10 in [The failure suite ha-faults](#the-failure-suite-ha-faults), whose profile runs no Prometheus: the
alerts fire in [The alerts set](#the-alerts-set);
the cold install with a replica killed, with `quader admin storage verify` after it, in
[A replica killed during a cold install](#a-replica-killed-during-a-cold-install); and the Valkey-primary-loss row of R-HA-052, which was
E0.13's `valkey-kill.sh` under the ping load alone, under the full npm load in `TestHASuite_ValkeyPrimaryLoss`
([ha_suite_test.go](../../test/e2e/ha_suite_test.go)).

### The load scripts of R-ARCH-027

`TestNPMPerf` ([npm_perf_test.go](../../test/e2e/npm_perf_test.go)) runs [perf/k6/npm.js](../../perf/k6/npm.js) against one `packages` pod: the
k6 container joins the network namespace of the control-plane node (`--network container:<cluster>-control-plane`), which routes the
pod network, and resolves `localhost` to the pod's address, so the requests reach the pod's listener without the edge and the certificate
is checked for `localhost`. Twenty tokens of the service account `e2e-npm-perf` carry the 2,000 requests/s of P-7 (the per-token budget
again). The tokens have no rule of their own: they run under the profile Technical in Enforce, as a CI system's tokens would. Until
2026-11-20 they were given the profile Unlimited, because under overload the downloads that waited for a parallel slot held the
replica's request slots and every further request was shed (F-163); since the waiting downloads hold at most a quarter of the slots
([R-LIM-024](../spec/usage-and-limits.md#r-lim-024--parallel-transfers)), and since a flush drops any number of ended downloads' leases
(a batch of the limits was bounded to 255 operations, and the flush of a busy replica failed and left the leases for a minute), the
exemption is gone. Run once on 2026-11-20 on `linux/arm64`: P-8 25,376 answers 200 and 3,399 shed, no 429. The scenarios run one after
the other for 30 s each:

| Scenario | Target of R-ARCH-027 | Request | Rate |
|---|---|---|---|
| `p1` | P-1, time to first byte | the 1 MiB tarball of `npm-local` | 50/s |
| `p3` | P-3 | a document of `npm-local`, gzip | 50/s |
| `p5` | P-5 | a document of `npm-all` (whether the replica merged is not visible to a client) | 50/s |
| `p7` | P-7 | documents of `npm-local` | 2,000/s |
| `p8` | P-8 | the 50 KiB tarball | 1,000/s |

The dev profile is not the reference environment, so the test does not gate the targets and logs the numbers; with `GATE=1` the
script makes the targets k6 thresholds, which is the run of roadmap E5.3
([Q-ROAD-9](../coverage/roadmap.md#q-road-9--what-wp28-builds-of-r-arch-027s-load-scripts-and-where-they-run)). The result is
`.out/e2e/perf-npm/perf-npm.json`.

A runner's CPU may not serve P-7 or P-8 on one pod (request 250m, `GOMAXPROCS` 1). The pod then answers the excess with
`503 server_busy` and `Retry-After: 1` from its memory guard (R-ARCH-005) instead of being OOM-killed, so the script counts every
answer by its outcome
([Q-ROAD-10](../coverage/roadmap.md#q-road-10--what-testnpmperf-fails-on-when-the-replica-sheds-load)):

| Outcome in `perf-npm.json` (`scenarios.<id>.outcomes`) | Counts as |
|---|---|
| `200` | served (`served_per_s`, the latency trend) |
| `shed`: a `503` with `Retry-After` whose npm error body has the code `server_busy` | shed (`shed`); fails only with `GATE=1`, for P-7 and P-8 |
| `304`, `401`, `403`, `404`, `429`, `500`, `502`, `503`, `504`, then `4xx`, `5xx`, `other_status` | failed |
| no answer: `connection_refused`, `eof` (unexpected end of the connection), `reset`, `timeout`, `tls`, `http2`, `other_error` (k6's `error_code` and message) | failed |

`TestNPMPerf` fails on any failed count, on a scenario without a `200`, and when the target pod's restart count or UID changed
during the run (an OOM kill restarts the container in place).

### Artifacts

`.out/e2e/npm-load-<scenario>.json` (every command with its times and exit status, the output of a failed one),
`npm-ha-<scenario>.json` and `npm-ha-drain.json` (the conditions' numbers), `k6-npm-<scenario>/` (one line per request:
`N <unix ms> <status> <replica> <ms> <document|tarball> <ok|bad> <path>`, and k6's summary), `drain-pod-watch.jsonl`, `drain-events.json`,
`drain-variant-A-<pod>.log` (the drained pods' logs), `npm-ha-drain-latency.csv` (the latency per second, [below](#the-drain-under-the-full-load)),
`perf-npm/`. The loops' own files stay in the client pods below `/work/ha-<run>-<scenario>-*`.

### Measured on the dev cluster

Apple-silicon laptop (arm64), 18 CPUs and 24 GB for Docker, kind v0.33.0, edge on `https://localhost:8080`, the release image built from
the working tree of 2026-10-31 with the fix of finding 9. One run of `make e2e SET=npm-ha-closing` (the scenarios of `npm-ha` and the
Valkey outage): 2,651 s in all, 44 minutes of tests; `npm-ha` alone is about 36 minutes of tests.

| Scenario | Result |
|---|---|
| fixture | 475 locked packages (3 from `npm-local`), tarballs of 1,049,373 to 5,244,966 bytes, 18 tokens (20 since k6 has three), 10 s |
| drain variant A (`quader-worker2`: a `web` and a `worker` pod, a Sentinel, the Valkey replica and the PostgreSQL standby) | `drain.sh` 48 s; 939 `npm ci` and 35 publishes, all exit `0`, slowest command 4.3 s, every loop ran 15 to 17 commands between the first eviction and the end of the drain; k6 41,563 requests in 5 min 46 s, `document 200` 21,341, `document 304` 4,641, `tarball 200` 15,581, nothing else, no wrong tarball, 0 dropped; p99 292 ms in the warm-up (14,304 requests) and 255 ms from the first eviction until 2 minutes after the drain (20,070); the 35 publishes installed; 4 of 6 probe jobs moved and resumed at step 162 with `attempt` 1; longest `Pending` 0.7 s; no SIGKILL |
| PostgreSQL switchover | 9 s; 354 `npm ci` and 14 publishes, all exit `0`, every loop ran 2 or 3 commands during the switchover, slowest 8.8 s; k6 15,728 requests, only `2xx` and `304`; `/healthz` and `/readyz` 200 throughout. Before the fix of finding 9 one run of three had 153 `429`; after it, four runs of four had none |
| Valkey failover | 2 s; 342 `npm ci` and 13 publishes, all exit `0`; k6 14,797 requests, only `2xx` and `304`, p99 236 ms; `/readyz` 200 on every pod throughout; `quader_valkey_primary_changes_total` +1 on each of the five replicas |
| pod crash, 10 force-deletes in 20 minutes (8 `web`, 2 `worker`) | 4,231 `npm ci` and 131 publishes, all exit `0`, slowest command 3.8 s; 131 versions listed, every tarball read with its integrity |
| Valkey outage, 5 minutes, a `web` pod deleted at minute 2 | 1,193 `npm ci` and 44 publishes, all exit `0`; k6 52,426 requests, only `2xx` and `304`; the replacement ready with `valkey` degraded; `degraded` cleared on every replica 6.6 s after a Sentinel named a primary again (bound 15 s) |
| R-ARCH-027, one `web` pod (reported, not gated) | p1 p50 2.5 ms / p99 4.5 ms; p3 0.8 / 1.8 ms; p5 0.8 / 1.7 ms; p7 2,000/s held, p99 3.7 ms; p8 1,000/s held, p99 10.7 ms; every request `200` |

Not verified here: a run of the leg on a CI runner (the runners were queued), and the timings there.

### Findings of the scenarios under npm load

1. **Fixed in Quader: a PostgreSQL switchover made a client below its rate limit receive `429`** (finding 9 of
   [the suite](#findings-of-the-suite)).
2. **The harness: one token per `npm ci` loop met the `package_read` budget.** A loop asks for 475 tarballs every 2.5 s, and the budget
   is 1,000 per 5 s per token: four in ten commands got a `429` and waited 10 s for npm's retry (45,709 refusals on one replica over one
   run; the p90 of a command 11.4 s instead of 3 s). The commands still exited `0`, but the load measured the limiter more than the
   drain. Each loop now alternates two tokens of its own
   ([Q-HA-65](../spec/ha-and-helm.md#q-ha-65--the-npm-part-of-r-ha-059s-load-before-nuget-exists-and-how-its-commands-are-counted)).
   The loops still meet the budget now and then at the peak of a command (314 refusals on the three replicas over three switchover
   runs, 0.04 % of the loops' requests), which npm retries within the command: no command of the final run took more than 10 s. k6, on
   its own token, received none.
3. **The harness: right after a Valkey failover both Valkey pods report `role` `master` for a moment** (the promoted replica answers
   before the old primary is demoted). The node choice of the drain, which asked the pods (`valkeyPrimaryPod` of E0.12), failed the
   primary over three times in a row and gave up. It asks the Sentinels now (`valkeyPrimaryBySentinel`); E0.12 keeps its helper, which
   it calls without a failover before it.
4. **The harness: the administrator's write budget.** Revoking an earlier run's 18 tokens and minting 18 after the fixture's other writes
   exceeds the burst of 50 of `api.rate_limits.write`; `pacedSATokens` waits out each `429` for its `Retry-After`.
5. **The harness: a fault of one second can fall between two publishes** of the publish loop (one command of half a second every 10 s).
   `loopsSpan` requires the overlap of the `npm ci` loops, which is the criterion's "during an `npm ci` loop", and reports the publish
   loop's.
6. **Observed, not a failure:** in the pod crash with one token per loop, commands took up to 2 minutes 15 seconds (689 of 1,854 above
   10 s, 8 above 60 s), all exiting `0`. With two tokens per loop the slowest of 4,231 commands took 3.8 s with the same ten
   force-deletes, so the long commands were the limiter's `429`s and npm's waits between retries (finding 2), not the killed pods. No
   command of that run took long enough for an npm retry of a cut request (npm's first wait is 10 s); whether the edge resent a
   refused connection to another pod was not measured.
7. **Observed on the dev profile, not gated:** `p8` of the R-ARCH-027 report held 1,000 requests/s with a p99 of 16.5 ms in one run and
   dropped 126 iterations with a p99 of 649 ms in the run before, on the same cluster; a kind cluster on a laptop is no reference
   environment.

### Drain variants B to E

[R-HA-059](../spec/ha-and-helm.md#r-ha-059--node-drain-without-outage) names five drains; variant A is the node drain of the sections above. B, C and D add one dependency to the
node that is drained, E a running backup pod. Decisions: [Q-HA-170 to Q-HA-174](../spec/ha-and-helm.md#q-ha-170--a-variant-drain-evicts-the-releases-pods-and-the-variants-dependency-by-their-own-selectors-in-parallel-drains-and-nothing-else-on-the-node).

`deploy/dev/drain.sh --also valkey|postgres|pooler… <node>` starts one `kubectl drain --pod-selector` per set of pods together: the release's (`app.kubernetes.io/name=quader,app.kubernetes.io/instance=quader`) and, for each
`--also`, the dependency's. Nothing else on the node is evicted. The script logs when each run started and ended, fails if one failed, waits for the release's rollouts, uncordons, and then waits for the dependency to be
whole again (its volume, where it has one, is bound to the node, so it cannot return before the uncordon):

| `--also` | Selector (`--pod-selector`) | Whole again |
|---|---|---|
| `valkey` | `app.kubernetes.io/instance=quader-valkey`: the Valkey data pods (`component=valkey`) and the Sentinels (`component=sentinel`) | `sts_wait_ready` of `quader-valkey` (2) and `quader-valkey-sentinel` (3) |
| `postgres` | `cnpg.io/cluster=quader-db,cnpg.io/podRole=instance` | `readyInstances` 2 and the `Ready` condition of `cluster/quader-db` |
| `pooler` | `cnpg.io/poolerName` (every pod of the two poolers) | `rollout status` of `quader-db-pooler-rw` and `quader-db-pooler-control` |

`kubectl drain --pod-selector` selects the pods of every namespace, so the restore installation of `quader-restore` (its release is named `quader` and its PostgreSQL cluster `quader-db`) must not exist while a
variant drains; `TestVulnLong_R_VULN_026_RestoreKeepsBlocksAndTriage` removes it when it ends. The labels of the Valkey and CloudNativePG pods were read from the cluster (`kubectl get pods --show-labels`); the pooler label
is `cnpg.io/poolerName`, the CloudNativePG operator's own, and `Verify` fails if a pod of the dependency that was on the node is still the same pod afterwards, so a selector that matched nothing cannot pass.

The harness, [drain_variants_test.go](../../test/e2e/drain_variants_test.go), brings no load: the caller's probes or load run between `prepareVariantDrain` and `Verify`. The blocks of the vulnerability scanning (E5.13) run it under their probes, E5.9 under the full load ([below](#the-drain-under-the-full-load)); `variantA` (nothing else on the node, `drainNodeVariantA`) is the fifth value, so one flow serves A to E.

`Run` streams the log of every Quader pod on the node into `drain-variant-<variant>-<pod>.log` of the artifacts directory before it starts `drain.sh`, so the shutdown record of an evicted pod (`shutting down`, `draining`, `stopped`, or the lines of an overrun with the goroutines, [Q-ARCH-456](../spec/architecture.md#q-arch-456--the-steps-after-the-close-phase-each-wait-at-most-the-ops-reserve-and-log-what-they-abandon-with-the-goroutines)) outlives the pod ([Q-HA-280](../spec/ha-and-helm.md#q-ha-280--the-drain-variants-keep-the-logs-of-the-evicted-pods-in-the-artifacts)).

```go
d := prepareVariantDrain(t, variantB)  // picks the node (moving a primary in the way), records the pods on it, starts the pod watch and the variant's monitors
// ... start the probes or the load ...
d.Run(t)                               // the fault: drain.sh [--also ...] <node>; never fails the test itself, Verify reports it
// ... stop the probes or the load ...
d.Verify(t)                            // the variant's condition and the shared ones
d.Settle(t)                            // the release has its pods again, the evicted dependency is whole
```

| Variant | The node | Its own condition | How it is judged |
|---|---|---|---|
| B | the node of the Valkey primary (`valkeyPrimaryBySentinel`) that hosts an `api`, a `packages` and a main `worker` pod and not the PostgreSQL primary; a primary in the way is moved first with `failover.sh` or `valkey-failover.sh` (at most four attempts) | `quader_valkey_primary_changes_total` rises by at least 1 on every replica that existed before and is not on the node, and none of them answers `/readyz` other than 200 (`startMonitor` and the counter snapshot start in `Run`, right before `drain.sh`, so the monitor does not see the preparation's own recovery); a replacement's counter is logged | the primary is evicted without a planned failover first (Q-HA-171); the node must also host a Sentinel. `Run` puts a finalizer on the primary's pod, so the StatefulSet cannot start a pod of that name while the Sentinels decide, and removes it when a Sentinel names another primary; when none has done so 25 s after the eviction, the test sends `SENTINEL FAILOVER` (at most twice, never during a running failover) and logs it with a `::warning::` line, and 90 s without a failover fails the variant (Q-HA-181, [the hold](#variant-b-the-hold)); the log carries the failover events of the Sentinels that run afterwards |
| C | the node of the PostgreSQL primary under the same conditions, not the Valkey primary | CloudNativePG has requested the switchover before the eviction: a poll every 250 ms of `.status.targetPrimary` of the cluster with its `targetPrimaryTimestamp` and of the time the old primary pod's deletion was requested (`deletionTimestamp` minus the grace period; the server's own, a second of resolution allowed) from before the drain; the target must name another instance when the pod is marked for deletion (Q-HA-172; the operator admits the eviction from the request, the promotion follows a few seconds later) | the switchover is never asked for once the node is picked (F-65) |
| D | a node with an instance of the request pooler (`quader-db-pooler-rw`), the same hosting condition, neither primary | none of its own | needs the pooler profile (`QUADER_POOLER=1`, set `vuln-pooler`) |
| E | `drainNodeVariantA`; 16 files of 1 MiB go into a generic repository of the run first, and a backup Job is made from the CronJob with `backoffLimit: 0`, a fresh `QUADER_BACKUP_TARGET_PREFIX`, `QUADER_BACKUP_COPY_BYTES_PER_SECOND=512KiB` and `QUADER_BACKUP_COPY_CONCURRENCY=1` and a preferred node affinity (weight 100) for the node (`bakJob.preferNode`, Q-HA-174); if its pod landed elsewhere the Job is deleted and made once more | the Job ends `Complete` within 15 minutes and ran at least two pods | the replacement pod is scheduled wherever it fits, so it is not `Pending` for the length of the drain |

#### Variant B: the hold

Why the variant holds the primary ([Q-HA-181](../spec/ha-and-helm.md#q-ha-181--variant-b-keeps-the-evicted-valkey-primary-lost-until-the-sentinels-name-another-one-and-asks-for-the-failover-when-they-do-not)):
the failover of an evicted primary depends on two races of the platform, and the Valkey pods of the dev cluster have no volume
claim. The Valkey operator's sidecar asks a Sentinel for a failover only when its `SIGTERM` finds Valkey still answering: in 2 of
14 drains of the Valkey pods alone it did not (Valkey had exited, or reset the connection during its shutdown, before the
sidecar's `INFO`; in one of them the sidecar's signal came 6.5 s after Valkey's), and the Sentinels needed 1.2 to 6.2 s to name the
other pod when it did. Without that request the Sentinels fail over
after `down-after-milliseconds`, which worked in one of the two. In the other the Sentinel on the drained node was evicted too,
the two that remained both started the election, and it ended with `-failover-abort-not-elected` 10 s later; Sentinel then starts no
automatic failover again before two `failover-timeout` (120 s) have passed. The primary was down for 55 s there and came back empty
with no Sentinel having named another one, so the replicas' counter stayed at 0. It is not a return within the 5 s of
`down-after-milliseconds`, which F-78 had suspected.

`primaryHold` ([drain_variants_hold_test.go](../../test/e2e/drain_variants_hold_test.go)) puts the finalizer
`e2e.quader.guided-traffic.com/hold-valkey-primary` on the primary's pod before `drain.sh` runs and removes it when the Sentinels name
another pod, at the latest after 90 s. Every kubectl call of the hold has a 15 s bound, and the release is retried for 30 s (only
`NotFound` and `Precondition failed` count as done). A test that cannot clean up (SIGKILL, a CI cancel) leaves the finalizer;
`sweepHeldPods`, called by `TestMain`, removes it from every pod of the namespace at the start of the next run.

When no Sentinel has named another primary 25 s after the eviction, the hold sends `SENTINEL FAILOVER`: never while a reachable
Sentinel lists `failover_in_progress` in `SENTINEL MASTER quader-valkey` (the `-INPROG` answer is per Sentinel, and one that is not
leading would start a new epoch, and not when no Sentinel's flags could be read), to the first Sentinel that answers, at most once every
3 s whatever the answer (a refusal included), and at most twice accepted (the second 10 s after an accepted first one, the election
timeout). The rules are in [valkeyhold](../../test/e2e/valkeyhold/valkeyhold.go), which runs without a cluster
(`go test ./test/e2e/valkeyhold/`, also in `make test`). Reading the log of a run: "was held in Terminating" gives the eviction, the Sentinels' answer and the release
with their times, "assist:" lines every attempt, and a `::warning::` line (also appended to `$GITHUB_STEP_SUMMARY` when it is set) says the Sentinels did not manage by themselves, which is
the platform's race and not Quader's; the Sentinel events printed after it show which. `kubectl logs --timestamps` of the surviving
Sentinels and `kubectl get pods -w` are the evidence to keep when it happens in CI. The pass condition is the one of the table; only
the disturbance is fixed.

Every variant also requires, as R-HA-059: no Quader container killed (`SIGKILL`, exit 137 or OOM, from the pod watch of `selQuader`), no Quader pod `Pending` for more than 60 s, `drain.sh` within 10 minutes, the node
uncordoned, no `Killing` event with `SIGKILL` for the pods on the node (`checkEvents`).

Measured on the dev cluster (kind with three worker nodes, the profile `vuln`, 2026-11-08, `TestVulnLong_R_VULN_015_BlockHoldsThroughDrainVariants`, 824 s in all): B 112 s (`drain.sh` 28 s), C 101 s (`drain.sh` 42 s; the cluster named
the new primary 2.2 s before the old primary's pod was marked for deletion), E 515 s (`drain.sh` 22 s, the Job `Complete` with two pods; at 256 KiB/s the second pod's copy of the whole installation took 16 minutes, so the rate is 512 KiB/s).
`TestVulnLong_R_VULN_015_BlockHoldsDuringFailures` (variant A and the failovers) 258 s. Not yet run on a CI runner.

## The failure suite under npm load

`make e2e SET=ha-suite` runs the scenarios of [R-HA-052](../spec/ha-and-helm.md#r-ha-052--failure-injection-test-suite) that `npm-ha`
leaves out, under the same load ([The load](#the-load): eight `npm ci` loops, a publish loop, k6 at 120 requests/s, npm's default retries), in the
scatter profile with the counting npm test upstream and three client pods: [test/e2e/ha_suite_test.go](../../test/e2e/ha_suite_test.go). A long set
(about 50 minutes), for the nightly workflow, a dispatch and by hand. The decisions are
[Q-STOR-147 to Q-STOR-149](../spec/storage.md#q-stor-147--the-dev-profiles-object-store-keeps-its-objects-over-an-outage),
[Q-HA-103 to Q-HA-105](../spec/ha-and-helm.md#q-ha-103--the-node-loss-bound-is-counted-from-the-moment-the-cluster-declares-the-node-lost) and
[Q-NPM-76 and Q-NPM-77](../spec/formats/npm.md#q-npm-76--how-the-drain-criterion-of-the-audit-forward-is-run).

| Test | Injection | Load | Pass conditions |
|---|---|---|---|
| `TestHASuite_AuditDrain` | the counting upstream answers an audit after 20 s (`delay_ms.audit`); the `packages` pod with a client request in flight (`quader_http_requests_in_flight`) is deleted 1 s after the request reached the provider | one `npm audit` of a package without an advisory | R-NPM-038: the audit exits 0 ("found 0 vulnerabilities") after the 20 s; the provider logged one request; no SIGKILL event and no container exit 137 |
| `TestHASuite_ObjectStoreOutage`, 30 s | `s3-stop.sh`; `s3-start.sh` 30 s after the stop returned | all three, plus a prober (below) | R-HA-052, R-HA-010, R-STOR-036: documents and the management API answer 200 throughout; tarballs answer `503` with `Retry-After` = `open_duration` rounded up, at least 5 (10 s in the dev profile), once the circuit is open; `curl -T` of 64 MiB with `Expect: 100-continue` is `503` with `Retry-After`, three in five before the body; no pod turns unready or restarts; a tarball and an upload succeed again within `open_duration` + 10 s of the return (`s3-start.sh` returns when the store stores a file); k6: every failure a tarball `503` inside the outage and the recovery bound; an `npm` command that overlaps the outage may fail (with the `503`), every other one exits 0 and every `npm ci` loop completes one after it ([Q-STOR-148](../spec/storage.md#q-stor-148--what-the-npm-loops-may-see-of-an-object-store-outage)); every acknowledged publish installs |
| `TestHASuite_ObjectStoreOutage`, 5 min | as above; a `packages` pod deleted 60 s into the outage | as above | as above, and: the replacement pod is not ready at any of the samples taken every 2 s while the store is down (at least 20) and its restart count stays 0 (R-STOR-035); it is ready within 60 s of the return |
| `TestHASuite_NodeLoss` | `docker stop` of the node `nodeLossNode` picks, 1 min into the load; the node comes back after the replacements and the scheduler lease are settled | all three | replacement pods ready (3 `api`, 3 `packages`, 4 `worker` outside the node) within `nodeFailureTolerationSeconds` + 60 s of the `unreachable` taint; the scheduler lease held by one live worker again, never by two connections (a 200 ms sample of `pg_locks`), within the server keepalive's `idle + interval x count` + 30 s of the stop when the holder was on the node; no `(task, scheduled_for)` slot twice; no job locked by an `api` or `packages` replica; the pods outside the node stay ready and are not restarted; k6 fails no request more than 10 s after the replacements are ready; a command running at the stop may fail with a network error, every later one exits 0 ([Q-HA-105](../spec/ha-and-helm.md#q-ha-105--what-the-npm-loops-may-see-of-a-lost-node)); the node, PostgreSQL (2 instances), Valkey and the Sentinels are whole again at the end |
| `TestHASuite_PostgresPrimaryLoss` | `pg-kill.sh` after 1 minute | all three | R-HA-052: every k6 failure is a `503` within `retry.max_elapsed` (30 s) of the kill and none after the cluster reports healthy; every `npm` command exits 0 (after their retries); no restart; `ping` answers after the recovery; every acknowledged publish installs |
| `TestHASuite_ValkeyPrimaryLoss` | `valkey-kill.sh` after 1 minute | all three | R-HA-057: every `npm` command exits 0, k6 only `2xx` and `304`, `/readyz` 200 on every pod throughout, `valkey` degraded on a replica for at most `down-after-milliseconds` + 15 s |

`nodeLossNode` picks the node without a PostgreSQL instance that hosts an `api` and a `packages` pod (three workers hold two instances, so there is one; else the
node with the fewest of the primaries and operators), makes sure a main `worker` pod runs there (`ensureMainWorkerOn`: the other workers are cordoned while one worker pod is
replaced), and `clearNode` ([node_loss_test.go](../../test/e2e/node_loss_test.go)) clears it before the load starts
([Q-HA-106](../spec/ha-and-helm.md#q-ha-106--the-node-of-the-node-loss-scenario-is-chosen-first-and-cleared-not-searched-for)). The earlier search for a clean node
(Q-HA-104) moved one blocker per attempt and gave up after four; with four blockers on three workers it did so in the nightly run 42192042297.

**The clearance and its waits** ([Q-HA-126](../spec/ha-and-helm.md#q-ha-126--the-node-clearance-moves-the-primaries-before-the-cordon-and-failoversh-waits-for-what-a-switchover-needs)), in this order:

1. The primaries first, while the node is schedulable and the operators that follow a switchover run: `valkey-failover.sh` when the Valkey
   primary is on the node, `failover.sh` when the PostgreSQL primary is. A cordon of the primary's node would make CloudNativePG switch the
   primary away by itself, and a switchover asked for in that moment races it (F-65).
2. Only when an operator's pod is on the node: `kubectl cordon`, the operators' pods deleted, and `replaceOperators` waits up to 3 minutes until
   each operator has a ready pod on another node that holds its leader lease (`db9c8771.cnpg.io` in `cnpg-system`,
   `valkey-operator.vko.gtrfc.com` in `valkey-operator-system`). It fails naming what it did not see: a pod still on the node, no
   holder of the lease, or a holder that is not a ready pod off the node. `kubectl rollout status` is not used: it reads the Deployment's
   status, which can still count the deleted pod.
3. `dependentsOn` again: none of the primaries and operators may be left on the node; then the node is uncordoned.

[failover.sh](../../deploy/dev/failover.sh) itself, for every caller, waits up to 180 s before it asks, and fails naming the precondition it did
not see met: a ready pod of the CloudNativePG operator, not being deleted, holds the operator's lease; the cluster is settled (target
primary = current primary, every instance ready, phase "Cluster in healthy state"). It takes a ready standby on a schedulable node (a
standby on a cordoned node is refused: the operator would switch the primary off it again), asks with a JSON patch that tests the primary
it read (a switchover that started in between refuses the request), and returns when the new primary is current, every instance ready and
the pod carries `cnpg.io/instanceRole=primary`, the label `quader-db-rw` selects.

**The prober of the outage test** asks once a second for a document of `npm-all` and `GET /api/v1/repositories` (metadata), for the 1 MiB tarball of the fixture (a blob),
and every fifth second for an upload of a 64 MiB file to `generic-local` with `curl -T -H 'Expect: 100-continue'`, which records the bytes curl sent.

**Dev scripts.** [s3-stop.sh](../../deploy/dev/s3-stop.sh) scales the Deployment `quader-s3` to 0 and waits for its pod; [s3-start.sh](../../deploy/dev/s3-start.sh) scales it to 1,
waits for the pod and then until the filer stores and returns a file (the pod's readiness is a TCP check that the S3 gateway passes before the volume server has registered);
[s3-outage.sh](../../deploy/dev/s3-outage.sh) (`make dev-s3-outage DURATION=60s`) is stop, sleep, start. The store's data directory is a PersistentVolumeClaim, so the
objects survive a scale to 0 ([Q-STOR-147](../spec/storage.md#q-stor-147--the-dev-profiles-object-store-keeps-its-objects-over-an-outage)).
The counting upstream's `delay_ms.audit` switch ([Failure switches](#failure-switches)) needed no change.

### Artifacts

`.out/e2e/ha-suite-<scenario>.json` (the numbers of the conditions), `npm-ha-<scenario>.json`, `npm-load-<scenario>.json` and `k6-npm-<scenario>/` as in
[Artifacts](#artifacts) above (`s3-outage-30s`, `s3-outage-300s`, `node-loss`, `pg-primary-loss`, `valkey-primary-loss`), `ha-audit-<pod>.log` (the followed log of the pod that
forwarded the audit, which ends with the pod), `drain-pod-watch.jsonl` and `drain-events.json`.

### Measured on the dev cluster

Apple-silicon laptop (arm64), kind v1.37, edge on `https://localhost:8080`, the working tree of 2026-11-06. Each test ran at least once; the table gives the
last run of each unless it says otherwise.

| Scenario | Result |
|---|---|
| audit forward | the audit ended after 20.3 s with exit 0; the pod was deleted 1,002 ms after the request reached the provider, drained its 15 s and answered after the delay; 1 `Killing` event (SIGTERM) |
| object store, 30 s (after the fixes below) | `s3-stop.sh` took 26 s (the store terminates slowly), the outage 65 s from the first second of the scale-down to the end of `s3-start.sh`; a tarball was served again 30 ms and an upload accepted 1.8 s after the return (bound 20 s); 273 `npm` commands, 1 failed (a publish, see finding 3), 18 publishes installed; k6 29,925 requests: `document 200` 16,409, `document 304` 2,296, `tarball 200` 9,011, `tarball 503` 2,209, nothing else; no pod unready, no restart |
| object store, 5 min with a `packages` pod deleted (the run before the fixes) | 547 `npm` commands, 36 failed, each with the `503`; 27 publishes installed; the replacement was sampled 116 times while the store was down, never ready, 0 restarts, ready 5 s after the return; `/readyz` non-200 only on the deleted pod (16) and on the replacement before its first readiness (267); k6 73,166 requests, `tarball 503` 15,571 and `tarball 500` 39 (finding 1) |
| PostgreSQL primary loss | the fault took 31 s; 301 `npm` commands, all exit 0, 15 publishes installed; k6 18,146 requests, `document 200` 10,537, `document 304` 807, `tarball 200` 6,802, no failure, 345 dropped iterations (the requests that waited for the new primary); no pod unready, no restart |
| Valkey primary loss | 145 s test; all `npm` commands exit 0; k6 only `2xx` and `304`; `/readyz` 200 throughout; three `packages` replicas reported `valkey` degraded for 4 to 5 samples (about a second apart; bound 20 s) |
| node loss, a node with the operators (the first run, finding 4) | the node was declared lost 53 s after the stop, the replacements were ready 321 s after that (bound 120 s), the scheduler lease moved 374 s after the stop; every replica's `/readyz` answered `503` for about 5 minutes; 34 of 458 `npm` commands failed with the `503` |
| node loss, `quader-worker` (an `api`, two `packages`, a `worker` and a `worker-vuln` pod, no operator or primary; standby elsewhere) | `docker stop` returned after 10 s; declared lost 44 s after the stop; the replacements were ready 65 s after the declaration and 109 s after the stop (bound 120 s); the scheduler lease, held by a worker on the node, moved to a live worker 109 s after the stop, never two holders in 1,711 samples; the pods outside the node were ready throughout and did not restart; 477 `npm` commands, 3 `npm ci` failed with `ECONNRESET` after 37 to 40 s (finding 5), 32 publishes installed; k6 39,642 requests, 781 without answer or `502`, none after the replacements were ready |

Not verified here: a run of the whole set in one go (the scenarios ran separately, in three groups, because the kind cluster is shared); the 5-minute outage after the fixes
of findings 1 to 3 (the 30 s one ran after them); the node-loss test with the command rule of Q-HA-105 (the run above used `allExitZero` and failed on the three
commands); a run on a CI runner.

### Findings of the failure suite

1. **Fixed in Quader: a download that timed out in the transport answered `500`.** The first requests that met a store that was gone (the dial timed out after
   5 s) became `500 internal` instead of `503 object_store_unavailable`: `mapStoreErr` returned any error that wraps `context.DeadlineExceeded` as it was, before it looked at
   the transient `StoreError` around it (8 of 3,379 failures in the 30 s run, 39 of 15,610 in the 5 minute run). Unit test `TestMapStoreErrTransportTimeout`.
2. **Fixed in Quader: `Retry-After` of an open circuit was always 5 s and uploads with `Expect: 100-continue` sent their whole body.** R-HA-010 states `open_duration` rounded up
   (at least 5) and a refusal before the body; the dev profile's 10 s showed `Retry-After: 5`, and `Guard.Open` had no caller, so `curl -T` of 64 MiB sent 64 MiB and then received the `503`.
   Now the failure that opens the circuit, a call on the open circuit and a failing probe carry the circuit's `Retry-After`, and a write with `Expect: 100-continue` is refused
   by `Store.Ingest` before its body (the chain only marks the request; the first version refused in the chain before authorization and was corrected after the code review) ([Q-STOR-149](../spec/storage.md#q-stor-149--an-upload-that-waits-for-100-continue-is-refused-before-its-body-while-the-circuit-is-open)).
   Unit tests `TestGuardRejecting`, `TestExpectMark`, `TestIngestRefusesAnAwaitedBodyWhileTheCircuitIsOpen`.
3. **Open: one `npm publish` of 273 commands in the 30 s run ended with `ECONNRESET` ("socket hang up") instead of the `503`** at 05:42:55, 8 s into the outage. The edge's log
   has two `503` for that package's `PUT` (04:42:55 and 04:43:05, UTC) and no third line, so the third attempt never reached the edge (it logs every connection, empty ones
   included): the class of F-50. The check requires the `503` (Q-STOR-148) and fails on a network error, so the next one stays visible with its artifact.
4. **The dev profile: the loss of a node with the CloudNativePG operator stalls PostgreSQL for the operator's toleration of 300 s.** With `dataDurability: preferred` the primary's commits wait
   for the synchronous standby until the operator drops it from the set; the operator pod was on the lost node, so the replicas could not write for about 5 minutes, turned unready and the
   replacements could not become ready. `nodeLossNode` keeps the operators and the primaries off the node ([Q-HA-104](../spec/ha-and-helm.md#q-ha-104--the-node-of-the-node-loss-scenario)).
   A node with the standby alone was not run; the commits would wait for the detection time and the operator's reaction.
5. **Observed, decided: `npm ci` commands that were running when a node stopped fail with `ECONNRESET`** ([Q-HA-105](../spec/ha-and-helm.md#q-ha-105--what-the-npm-loops-may-see-of-a-lost-node)).
6. **Fixed in Quader: the audit forward gave up after the remote's `readTimeoutMs` (15 s), not `npm.audit.timeout` (30 s).** The first run of `TestHASuite_AuditDrain` ended with `502 upstream_timeout` 15 s after
   the provider got the request, whatever the replica did ([Q-NPM-77](../spec/formats/npm.md#q-npm-77--the-wait-for-the-advisory-providers-answer-is-bounded-by-npmaudittimeout-alone)).
   Unit test `TestExchangeClientIsBoundByTheCallersContext`.
7. **The dev profile: the object store lost its objects over a scale to 0** (`emptyDir`), after which the metadata named blobs the store did not have: every download of earlier
   content answered `503 content_unavailable`, and a stored upstream document whose object was gone answered `500` on `npm-all` until the cluster was recreated (the comment of `storeNonce` in
   [e1_13_transfer_test.go](../../test/e2e/e1_13_transfer_test.go) says why a fill of identical content does not repair it: the blob row says the object exists). A PersistentVolumeClaim ([Q-STOR-147](../spec/storage.md#q-stor-147--the-dev-profiles-object-store-keeps-its-objects-over-an-outage)) keeps the objects;
   the existing cluster was recreated once. The `500` of the document was finding F-62, fixed: the first read of a missing object marks its blob `missing`, and a remote
   fills the document, tarball or package again from its upstream (`503 content_unavailable` while it cannot); an upload of identical content after that read repairs the object
   ([Q-REPO-202](../spec/repositories-and-proxy.md#q-repo-202--a-cached-item-whose-object-is-lost-is-a-cache-miss-filled-again-from-the-upstream-or-503-content_unavailable),
   [Q-STOR-151](../spec/storage.md#q-stor-151--a-read-that-finds-no-object-marks-the-blob-missing-and-looks-once-more-after-the-mark), `TestR_STOR_027_*` in
   [test/integration/npm](../../test/integration/npm/remote_lost_test.go) and [test/integration/nuget](../../test/integration/nuget/remote_lost_test.go)). An upload of content
   whose lost object no read has found yet still deduplicates onto it, which is why `storeNonce` stays.
8. **The dev profile: a CloudNativePG instance can sit in a smart shutdown for its `stopDelay` of 30 minutes** while sessions stay open (seen at the start of the work on this set: the primary had been in a smart shutdown since 03:19 UTC; the cause was not found,
   and the cluster was healthy when the 30 minutes were over).
9. **Fixed in the harness: the 30 s case counted its 30 s from before `s3-stop.sh`, and a k6 failure by its start.** Nightly run 42177273488 (runner class `large`) failed the case twice and passed the 5 min case,
   `TestHASuite_AuditDrain`, `NodeLoss`, `PostgresPrimaryLoss` and `ValkeyPrimaryLoss`. (a) `s3-stop.sh` took 26 s, so the store was stopped for 4 s after it returned and the prober (uploads from then on, every fifth second)
   made one upload probe (refused before its body, 1 of 1) where the test wants at least three. (b) Two k6 `tarball 503` of 2,043 and 1,955 ms started 55 ms and 87 ms before the scale-down: the transport timeout of
   requests that met the store's leaving pod, answered by the registry with its replica header, counted as outside the outage because a k6 line carries the start. No product defect: 19 of 19 commands
   that overlapped the outage exited 0, documents and the API answered 200 throughout, no replica turned unready or restarted, blobs were served 50 ms and uploads accepted 1.02 s after the return.
   The store is now held stopped for the duration from the return of `s3-stop.sh`, and a request counts as inside the window when it overlapped it ([Q-STOR-150](../spec/storage.md#q-stor-150--how-long-the-outage-test-keeps-the-store-stopped-and-what-a-k6-failure-inside-it-is)).
   Not verified: the pods' logs of that minute are not in the artifacts (they hold the end of the run), so the 503 of finding (b) is read from the k6 line alone.
10. **Fixed in the harness: `TestHASuite_NodeLoss` ran out of attempts to find a node.** In the nightly run 42192042297 (runner class `large`, three workers) the
    test moved the Valkey primary, switched PostgreSQL over, deleted the operators' pods (the scheduler put them on the same two nodes again) and switched PostgreSQL over a second
    time, and was then at its fourth attempt: "no node hosts an api, a packages and a worker pod without the PostgreSQL and Valkey primaries and the operators" (42 s). Four
    blockers on three workers leave a clean node only by luck. The node is now chosen first and cleared with a cordon
    ([Q-HA-106](../spec/ha-and-helm.md#q-ha-106--the-node-of-the-node-loss-scenario-is-chosen-first-and-cleared-not-searched-for)). The same helper clears the node of the mirror's node-loss subtest (finding in
    [the mirror failure suite](#findings-of-the-mirror-tests)). A first fix that cleared the node of the standby still failed (R-HA-008, `/readyz` of the survivors non-200 two or three times, 4,771 k6 failures): the primary's log shows `canceling wait for synchronous replication` for every commit from 10 s after the stop; the node is now one without a PostgreSQL instance. Passed locally after that (replacements ready 1 min 48 s after the stop, one `npm ci` that was running failed with a network error, 395 k6 failures none after the replacements were ready). Not exercised: `ensureMainWorkerOn` (the node chosen already hosted a worker pod in the passing run); not verified on the CI runner class.

## A replica killed during a cold install

`make e2e SET=cold-crash` (`TestColdCrash`, [cold_crash_test.go](../../test/e2e/cold_crash_test.go); CI: leg `cold-crash` of the job `e2e-nuget` in the nightly
workflow, edge port 8110, lane 1 after `nuget-ha`) is exit criterion E5.2 of the [roadmap](../coverage/roadmap.md): the cold-cache install with a replica
killed mid-run, and `quader admin storage verify` after it. Decision: [Q-HA-220](../spec/ha-and-helm.md#q-ha-220--the-cold-install-crash-of-exit-criterion-e52-kills-one-packages-replica-once-the-upstream-has-served-a-share-of-the-packages-and-the-clients-go-through-the-edge).
The set needs both clients images and both counting test upstreams (the scatter profile, three `packages` replicas).

| Subtest | What it does | Pass condition |
|---|---|---|
| `npm ci` | A fresh remote and virtual repository on the npm test upstream, whose tarballs answer 300 ms late; three clients (one per client pod, through the edge, not pinned) run `npm ci` of the reference lockfile (at least 500 packages) from an empty client cache; the test polls the upstream's counters and force-deletes a random ready `packages` pod once 100 tarballs were requested | No client had finished at the kill (otherwise the test fails and says the delay is too short); the three `npm ci` exit `0` with npm's default retries; the release settles to three `api`, three `packages` and four `worker` pods; `quader admin storage verify` exits `0` |
| `dotnet restore` | The same with the NuGet test upstream (`.nupkg` files 400 ms late), `dotnet restore Reference.sln --no-cache`, the kill at 20 `.nupkg` requests | The three restores succeed and extract the same number of packages (at least 100); the release settles; `quader admin storage verify` exits `0` |

`requireStorageVerified` runs `quader admin storage verify` in the worker pod through `quaderAdmin`, as an operator would, and requires exit status `0` and a last line with
no blob without its object, of another size or unchecked. The pod crash of `TestNPMHACrash` ends with it too. The test asserts no number of upstream requests: a
replica killed while it fetches leaves a flight whose waiters fetch again, which the collapse tests (E2.2, E3.2) do not allow and this one does.
## The failure suite ha-faults

`make e2e SET=ha-faults` and `make e2e SET=ha-pooler` run the scenarios that E5.10 adds to [R-HA-052](../spec/ha-and-helm.md#r-ha-052--failure-injection-test-suite), and the rows of
[R-HA-007](../spec/ha-and-helm.md#r-ha-007--failure-mode-contract) that had no scenario, under the same load as `ha-suite` ([The load](#the-load): eight `npm ci` loops, a publish loop,
k6 at 120 requests/s, npm's default retries): [test/e2e/ha_faults_test.go](../../test/e2e/ha_faults_test.go),
[ha_faults_failover_test.go](../../test/e2e/ha_faults_failover_test.go) and [ha_pooler_test.go](../../test/e2e/ha_pooler_test.go). Both are long sets (about 45 and 25 minutes) for the
nightly workflow (legs of the job `e2e-npm`, lane 1, [Q-HA-250](../spec/ha-and-helm.md#q-ha-250--where-the-scenarios-of-e510-run-and-in-which-lane)), a dispatch and by hand. The decisions are
Q-HA-250 to Q-HA-258 on the same page.

| Test | Injection | Pass conditions |
|---|---|---|
| `TestHAFaults_PostgresOutage` | [pg-stop.sh](../../deploy/dev/pg-stop.sh) `2m`: every instance of the CloudNativePG cluster fenced for 2 minutes, then unfenced | R-HA-052: no Quader container restarts, `/healthz` 200 throughout; every replica turns unready and ready again; every pod ready and the edge answering within 30 s of the cluster reporting two ready instances; every k6 failure a `503` inside [start of the fence, healthy + 30 s]; an `npm` command that overlaps that window may fail, with the `503` in its output, every other one exits 0 and every `npm ci` loop completes a command afterwards ([Q-HA-251](../spec/ha-and-helm.md#q-ha-251--what-the-clients-may-see-of-the-database-at-0-instances-for-2-minutes)); every acknowledged publish installs |
| `TestHAFaults_ValkeySentinelQuorumLoss` | [sentinel-scale.sh](../../deploy/dev/sentinel-scale.sh) `1`, 45 s, then `0`, 45 s, then `valkey-start.sh` | R-HA-057: `quader_valkey_sentinels_reachable` is 3 on every serving replica before, then 1 and 0 within `valkey.sentinel.refresh_interval` + 1 s of the scale returning (polled every 250 ms); every `npm` command exits 0, k6 only `2xx` and `304`, `/readyz` 200 and no replica reporting `valkey` degraded; `quader_valkey_primary_changes_total` unchanged (no failover) |
| `TestHAFaults_ValkeyFlushAll` | three documents requested through two `packages` replicas while the upstream holds its answer for 4 s; `FLUSHALL` on the primary ([valkey-cli.sh](../../deploy/dev/valkey-cli.sh)) 2 s in | R-HA-057: every command exits 0, k6 only `2xx` and `304`, `/readyz` 200; every request for the documents answers 200 and the counting upstream recorded 1 or 2 requests for each ([Q-HA-255](../spec/ha-and-helm.md#q-ha-255--the-flushall-criterion-is-run-on-documents-that-are-in-flight)) |
| `TestHAFaults_ValkeySlow` | [valkey-slow.sh](../../deploy/dev/valkey-slow.sh) `3m 2000`: `CLIENT PAUSE 2000 ALL` renewed after a 300 ms gap ([Q-HA-252](../spec/ha-and-helm.md#q-ha-252--the-slow-valkey-is-a-repeated-client-pause-on-the-primary-not-a-fault-proxy)) | R-HA-057: every command exits 0, k6 only `2xx` and `304`, `/readyz` 200; `quader_valkey_circuit_open` reached 1 on every `packages` replica; the k6 p99 during the fault at most the p99 before it + 2 x `valkey.command_timeout`; `degraded` cleared within `open_duration` + `health_check_interval` + 5 s of the end |
| `TestHAFaults_ValkeyPlannedFailover` | `valkey-failover.sh` | R-HA-057: as `TestNPMHA`'s failover, and `quader_valkey_primary_changes_total` rose by one on every replica within 10 s of the request |
| `TestHAFaults_ValkeyCredentialMismatch` | [valkey-credential.sh](../../deploy/dev/valkey-credential.sh) `break`: the default user's password changed on the Valkey pods and the Quader pods' connections closed; a `packages` pod deleted; `fix` ([Q-HA-253](../spec/ha-and-helm.md#q-ha-253--the-valkey-credential-mismatch-is-injected-on-the-server-not-by-editing-the-secret)) | R-HA-007: `valkey` degraded on every serving replica, every command exits 0, k6 only `2xx` and `304`, `/readyz` 200 on the running pods; the replacement pod not ready at any of 15 samples 2 s apart; it turns ready and `degraded` clears after the fix |
| `TestHAPooler_InstanceLoss` (set `ha-pooler`, `QUADER_POOLER=1`) | an instance of `quader-db-pooler-rw` and of `quader-db-pooler-control` deleted, gracefully and with `--grace-period=0 --force`, each time until the pooler has two ready instances on two nodes | R-HA-058: every command exits 0 and no Quader container restarts; graceful: k6 only `2xx` and `304`, `/readyz` 200 throughout; forced: every k6 failure a `503` within `retry.max_elapsed` of the kill |
| `TestHAPooler_Switchover` (set `ha-pooler`) | [failover.sh](../../deploy/dev/failover.sh): a PostgreSQL switchover behind both poolers, every time ([Q-HA-302](../spec/ha-and-helm.md#q-ha-302--the-poolers-retry-a-failed-server-login-after-1-s-so-a-switchover-behind-them-stays-inside-the-retry-budget)) | R-HA-058, R-HA-007: every command exits 0 and no Quader container restarts; k6 only `2xx` and `304`, none of them the edge's own `503`; `/readyz` 200 on every replica throughout; the failure window each pooler instance logs shorter than `health.database_outage_grace`, which the driver reads from the configuration. The window runs from the instance's first failure line (crashed server connections, failed connects and logins, clients refused under `server_login_retry`) to its last failed server attempt plus its `server_login_retry` ([poolerlog](../../test/e2e/poolerlog/poolerlog.go), [Q-HA-370](../spec/ha-and-helm.md#q-ha-370--a-pooler-instances-failure-window-ends-a-server_login_retry-after-its-last-failed-server-attempt)): a client refused later started the instance's next attempt, typically the first client after the instance had none, and is logged, not counted. The test log gives each instance's window and its late refusals; the rendered `pgbouncer.ini` of every instance (`pooler-config-<pod>.ini`, with its `server_login_retry` and `server_connect_timeout` in the log of `requirePoolerProfile`) and the instances' logs (`pooler-<pod>.log`, `pooler-switchover-<pod>.log`) are in the artifacts of every pooler leg, green or red |

Spool exhaustion (R-HA-007, R-HA-052) is not an e2e run: `TestR_HA_052_SpoolExhaustionAnswers503AndEvictsNothing`
([test/integration/files](../../test/integration/files/spool_exhaustion_test.go)) runs a replica with a 6 MiB spool budget against the integration stack: an upload that declares 5 MiB while another holds
the budget answers `503` with `Retry-After` and leaves no spool file, one above `storage.upload.max_size` answers `413`, the holder commits (no eviction), and the refused upload succeeds afterwards.
The dev profile's budget is 2 GiB per replica ([Q-HA-257](../spec/ha-and-helm.md#q-ha-257--where-each-remaining-row-of-r-ha-007-is-proven)). The backup and restore pod rows are `TestBackupDrain`'s subtests, whose
names carry R-HA-007 and R-HA-052.

**Not built.** An e2e run of the object store that rejects the credential (R-HA-007; unit tests prove the circuit, the log line and that a replaced secret key signs the next requests). A backup or restore pod cut off from the network ([Q-HA-257](../spec/ha-and-helm.md#q-ha-257--where-each-remaining-row-of-r-ha-007-is-proven)). R-HA-058's other criteria in the pooler profile (the growth criterion of R-HA-016, the saturation run) are not part of `ha-pooler`.

**Evidence.** Every test of `ha-faults` and `ha-pooler` passed in the nightlies 46134820500, 46251758976 and 46340142915. The slow Valkey's p99 in
46340142915: 753 ms against a bound of 1.483 s (baseline 483 ms); the bound is relative to the run's own baseline, so a starved run passes it too
(46134820500: baseline 6.432 s). The first runs (2026-11-09) found two product defects, the wait for a pooled connection that the retry budget did not bound
([Q-HA-259](../spec/ha-and-helm.md#q-ha-259--the-retry-budget-bounds-the-wait-for-a-pooled-connection)) and the stopping PgBouncer's `FATAL: server shutting down`
answered `500` ([Q-HA-258](../spec/ha-and-helm.md#q-ha-258--a-lost-pooler-instance-is-deleted-gracefully-and-forced-for-both-poolers-under-the-full-npm-load)),
and saw in every test bursts of `502`s that the edge answered after 11 to 15 s at times unrelated to the fault. The bursts did not come back in the three nightlies; their cause
was never shown.

**Dev scripts.** [pg-stop.sh](../../deploy/dev/pg-stop.sh) fences every instance (an `EXIT` trap removes the fence on any failure);
[sentinel-scale.sh](../../deploy/dev/sentinel-scale.sh) stops the Valkey operator and scales the Sentinel StatefulSet (`valkey-start.sh` ends the fault);
[valkey-slow.sh](../../deploy/dev/valkey-slow.sh) renews `CLIENT PAUSE` with a 300 ms gap from one connection inside the primary's pod;
[valkey-credential.sh](../../deploy/dev/valkey-credential.sh) `break|fix` changes the default user's password on both Valkey pods and closes the Quader pods' connections on the primary.

### Artifacts

`.out/e2e/npm-ha-<scenario>.json`, `npm-load-<scenario>.json` and `k6-npm-<scenario>/` as in [Artifacts](#artifacts) above, with the scenarios `pg-outage`, `sentinel-quorum-loss`, `valkey-flushall`,
`valkey-slow`, `valkey-planned-failover`, `valkey-credential-mismatch`, `s3-credential-rejected` and `pooler-<pooler>-<graceful|forced>`.

## Drain and failover under NuGet load

`make e2e SET=nuget-ha` (CI leg `e2e-nuget (nuget-ha)` of the nightly workflow, on dispatch and locally) runs `TestNuGetHA`: variant A of
[R-HA-059](../spec/ha-and-helm.md#r-ha-059--node-drain-without-outage)'s drain test under the whole load of R-HA-059's table that the two
clients make: the [npm part](#drain-and-failover-under-npm-load) and the NuGet part together. It is the phase-7 item "Node drain under npm and NuGet
load with zero failed requests" ([Q-NUGET-73](../spec/formats/nuget.md#q-nuget-73--the-nuget-part-of-the-drain-test-moves-to-phase-7-with-the-other-long-legs)),
and its drain scenario is the first acceptance criterion of R-ARCH-024. The PostgreSQL switchover and the Valkey failover of
[R-HA-052](../spec/ha-and-helm.md#r-ha-052--failure-injection-test-suite) ran here too until 2026-11-23; they test the server, which
`TestNPMHA` holds under the npm load in the same night, so the set keeps what NuGet's client adds, its restore and push across the
connections a drain cuts ([Q-HA-488](../spec/ha-and-helm.md#q-ha-488--nuget-ha-keeps-the-drain-under-the-nuget-load-and-leaves-the-switchover-and-the-valkey-failover-to-npm-ha)). Decisions:
[Q-HA-100](../spec/ha-and-helm.md#q-ha-100--the-nuget-part-of-r-ha-059s-load-and-how-it-runs-beside-npms),
[Q-HA-101](../spec/ha-and-helm.md#q-ha-101--how-r-arch-024s-drain-criterion-is-counted),
[Q-HA-102](../spec/ha-and-helm.md#q-ha-102--the-cpu-of-the-nuget-drain-and-where-its-leg-runs),
[Q-NUGET-111](../spec/formats/nuget.md#q-nuget-111--the-fixture-of-the-nuget-drain-load-repositories-restore-project-and-pushed-archives).

The set starts the npm and the NuGet client pods (three each) and both counting test upstreams, and switches to the scatter profile (three `api`,
three `packages`, four `worker` replicas). The drain, the pod watch, the probe jobs, `checkEvents` and the monitor are those of the npm tests
(`drainVariantA` and `runLoadFault` in [npm_ha_test.go](../../test/e2e/npm_ha_test.go), which `TestNPMHA` uses as well); the NuGet load is
[nuget_load_test.go](../../test/e2e/nuget_load_test.go), the scenarios [nuget_ha_test.go](../../test/e2e/nuget_ha_test.go).

### The NuGet load

| Source | What it runs | Where |
|---|---|---|
| four `dotnet restore` loops | `dotnet restore fixture.csproj --no-cache --force` of the 61-package project through `nuget-ha-all`, at most every 12 s per loop and the loops 3 s apart (`haRestoreEvery`, [Q-HA-572](../spec/ha-and-helm.md#q-ha-572--the-drain-under-load-holds-its-p99-to-twice-the-larger-of-the-warm-ups-and-the-post-drain-windows)), with a new empty `NUGET_PACKAGES`, `NUGET_HTTP_CACHE_PATH` and `NUGET_PLUGINS_CACHE_PATH` per iteration; dotnet's default retries; `loopsMet` holds them to every drain window as it holds the `npm ci` loops | the three NuGet client pods, loops spread over them |
| one push loop | `dotnet nuget push` of `E2e.NugetHa<run>.<scenario>.Pub` 1.0.`<n>` to `nuget-ha-local` every 10 s, counted from the start of the previous push, from archives built beforehand | NuGet client pod 0 |
| k6, [k6/nuget.js](../../test/e2e/k6/nuget.js) | 30 requests/s through the edge to `nuget-ha-all`: four in ten a registration index, three in ten a flat-container version list (every second round conditional with the weak ETag the test read, so `304`s are part of it), three in ten a `.nupkg` from the flat container, compared with its length and `sha512` | a container on the Docker network `kind`, beside the npm k6 container (120 requests/s) |

The fixture (`nugetHAFx`, once per process):

- three repositories that stay on the cluster: `nuget-ha-local`, `nuget-ha-remote` over the counting NuGet test upstream and `nuget-ha-all`
  (both as members, `nuget-ha-local` the deployment target), and the service account `e2e-nuget-ha` with `read`, `deploy`, `delete` on the
  local and `read` on the other two; 9 tokens: two per restore loop (alternated per command) and one for the publisher; the service
  account `e2e-nuget-ha-k6` with `read` on the three and 20 tokens for k6, the bound per principal, for the reason of the npm
  fixture's k6 account;
- three packages `E2e.NugetHa<run>.Lib0..2` 1.0.0 in `nuget-ha-local`, pushed with `dotnet nuget push`;
- the restore project: `Contoso.Text.Hosting` of the test upstream's corpus (a closure of 58 packages) and the three local packages, 61
  packages in all (R-HA-059 asks for 60). One restore through `nuget-ha-all` fills Quader's cache, so every loop runs with the cache warm
  and the test knows the number a restore extracts;
- k6's input: the registration index and the version list of the three local packages and 17 remote ones, the `.nupkg` of 1.0.0 of about
  half of them, and the ETags and hashes read through the edge once.

**How a command is counted** ([Q-HA-100](../spec/ha-and-helm.md#q-ha-100--the-nuget-part-of-r-ha-059s-load-and-how-it-runs-beside-npms)). As for npm:
`restoreLoopScript` and `pushLoopScript` are started once per pod with `setsid` and write `R <restore|push> <start ms> <end ms> <exit status> <n> [version]`
per command, and keep the output of a failed one. `dotnet` exits `0` on some failures, so two checks turn a silent failure into a record
that fails the test: a restore that exits `0` but extracted other than the fixture's number of `.nupkg` files (exit status 96), and a push
that exits `0` without "Your package was pushed." in its output (97); a missing archive is 95. A push whose acknowledgement is lost
and which the client repeats answers `201` on the replay ([E3.6](../spec/formats/nuget.md), `quader_nuget_push_replayed_total`) and counts as one acknowledged push.
"Every acknowledged push installs afterwards" is one `dotnet restore` of a project of `PackageDownload` items with the exact version of each
acknowledged push, through `nuget-ha-all`; the `.nupkg.sha512` the client writes for each version equals the hash of the archive the loop pushed.

### The scenarios

`TestNuGetHA` has one subtest, with the injection and the pass conditions of `TestNPMHA`'s drain ([above](#the-scenarios)), for both
clients:

| Subtest | Injection | Load | Pass conditions |
|---|---|---|---|
| drain variant A (R-HA-059, R-ARCH-024) | `drain.sh <node>`, 2 minutes after the load started; 3 more minutes after it returns; six `system.probe` jobs of 330 steps | npm and NuGet | every `npm` and `dotnet` command exits `0`; every restore loop and `npm ci` loop ran a command during the drain; k6 (both scripts) only `2xx` and `304`, no connection error, no wrong tarball or package, no dropped iteration and 95 % of each rate; the p99 of all k6 requests from the first eviction until 2 minutes after the drain at most twice the larger of the warm-up's and the post-drain window's (the NuGet requests' own p99 is logged next to it); every acknowledged `npm publish` and `dotnet nuget push` installs; every probe job `succeeded` with `attempt` 1, at least one moved and resumed; no SIGKILL; no Quader pod `Pending` for more than 60 s; `drain.sh` within 10 minutes and the node uncordoned; **R-ARCH-024**: the run reached 100 `npm ci`, 20 `npm publish`, 100 `dotnet restore` and 20 `dotnet nuget push` |

### Artifacts

Those of the npm tests, for both clients: `.out/e2e/nuget-load-<scenario>.json` (every command with its times and exit status, the output of
a failed one), `nuget-ha-drain.json` (the conditions' numbers, both
clients), `k6-nuget-<scenario>/` (one line per request: `G <unix ms> <status> <replica> <ms> <registration|flat|nupkg> <ok|bad> <path>`, and k6's summary),
next to the npm load's `npm-load-<scenario>.json` and `k6-npm-<scenario>/`; `drain-pod-watch.jsonl`, `drain-events.json`,
`drain-variant-A-<pod>.log` (the drained pods' logs), `nuget-ha-drain-latency.csv` (the latency per second). The loops' own files stay in the client pods below `/work/ha-<scenario>-restore<i>-<run>` and `/work/ha-<scenario>-push-<run>`.

### Measured on the dev cluster

Apple-silicon laptop (arm64), Docker with 20 CPUs and 16 GB, kind v0.33.0, edge on `https://localhost:8080`, a fresh cluster (`make dev-down`,
`make dev-up`), the release image built from the working tree of 2026-11-06. One run of `make e2e SET=nuget-ha` (the fifth, the first green one;
the four before it found the harness findings below): 772 s of tests, 13 minutes with the fixtures; the first run on a cluster adds about 5
minutes for loading the NuGet clients image (2.3 GB).

| Scenario | Result |
|---|---|
| fixtures | npm: 475 locked packages, 20 tokens, 23 s; NuGet: 61 packages per restore (58 from the upstream's corpus, 3 local), 12 tokens, 4 s |
| drain variant A (`quader-worker3`: an `api`, a `packages`, a `worker` and a `worker-vuln` pod, a Sentinel) | `drain.sh` 38 s. npm: 543 `npm ci` and 34 publishes, all exit `0`, slowest 8.1 s. NuGet: 305 `dotnet restore` and 36 `dotnet nuget push`, all exit `0`, slowest 11.7 s; **R-ARCH-024: 543, 34, 305 and 36, against 100, 20, 100 and 20**. Every loop ran 6 to 8 commands (the push loop 4) during the drain. k6 npm 40,370 requests in 5 min 37 s (`document 200` 21,193, `document 304` 4,041, `tarball 200` 15,136), k6 NuGet 10,765 in 5 min 59 s (`registration` 2,156 and 2,152, `flat` 1,615 and 1,614 as `200` and `304`, `nupkg 200` 3,228); nothing else, no wrong tarball or package, 0 dropped. p99 of all k6 requests 741 ms in the warm-up (17,825 requests) and 789 ms from the first eviction until 2 minutes after the drain (23,649); alone: npm 771 and 845 ms, NuGet 358 and 400 ms. The 34 publishes and 36 pushes installed with their content. Six probe jobs, all `succeeded` with `attempt` 1, three moved and resumed at step 150 or 151. Longest `Pending` 1.4 s, four `Killing` events, no SIGKILL |
| PostgreSQL switchover | `failover.sh` 17 s. npm 219 `npm ci` and 15 publishes, NuGet 167 restores and 17 pushes, all exit `0`, slowest 15.7 s; every loop ran 2 or 3 commands during the switchover; k6 npm 16,776 and NuGet 4,865 requests, only `2xx` and `304`, p99 7.3 s and 7.2 s (requests held by the database retry); `/healthz` and `/readyz` 200 on every pod, no restart; every acknowledged publish and push installed |
| Valkey failover | 2 s. npm 214 `npm ci` and 13 publishes, NuGet 159 restores and 15 pushes, all exit `0`, slowest 6.6 s; k6 npm 14,964 requests (p99 776 ms) and NuGet 4,409 (p99 354 ms), only `2xx` and `304`; `/readyz` 200 on every pod; `quader_valkey_primary_changes_total` +1 on each of the ten replicas |
| the same drain in two runs before | 474 `npm ci`, 34 publishes, 283 restores, 37 pushes (drain.sh 39 s, p99 874 and 897 ms); 482, 34, 278, 36 |

**CPU the scenario uses** (a sample of `docker stats` every few seconds over the 5 minutes of the drain's load, a mean over 64 samples):

| Where | Mean | Peak |
|---|---|---|
| `quader-control-plane` (the six client pods with their forwarders, the driver pod, both HAProxy Ingress pods, the API server) | 10.3 cores | 12.8 |
| the three worker nodes together (the `api`, `packages`, `worker` pods, PostgreSQL, Valkey, S3, the test upstreams) | 5.0 cores | |
| the two k6 containers | 0.8 cores | 1.3 |
| **all** | **16.1 cores** (median 16.1) | 17.1 |

The clients are the larger part: eight `npm ci` loops and four `dotnet restore` loops of a 61-package project, each restore with a cold
runtime. A runner with 4 vCPUs (GitHub-hosted `ubuntu-24.04`) offers a quarter of that, and `large` (limit 16 CPUs) is at the edge
([Q-HA-102](../spec/ha-and-helm.md#q-ha-102--the-cpu-of-the-nuget-drain-and-where-its-leg-runs)). On the laptop, with 20 CPUs for Docker
and the macOS host, the scenario leaves little room (finding 3).

### Findings of the scenarios under NuGet load

1. **The harness: `PackageDownload` of several versions.** The first verification of "every acknowledged push installs" wrote one
   `PackageDownload` item per version. NuGet restores the first of several items of one ID and no other; the versions go into one item,
   `Version="[1.0.1];[1.0.2];..."`. Fixed in `installPublished`.
2. **The harness: a loop that outlives its test meets the rate limit of rejected credentials.** In one run the pod listing of the
   switchover scenario failed (finding 3) after its loops had started, and `touch stop` of one npm loop failed on the same slow API server.
   The next run revoked that run's tokens when it built its fixture; the stray loop sent the revoked token again and again, and the
   limiter of rejected credentials (`429 Too many rejected credentials from this address`) refused the three loops that share its client
   pod, 1 minute 14 seconds a command. `touchStop` now tries six times, five seconds apart. It is not a product defect: the limiter
   answered a client that sent a revoked credential ten times a second.
3. **Observed, host capacity: the scenario starves a 20-CPU Docker VM.** The switchover scenario, the second of the three, failed in
   three of the four runs that reached it (the third is finding 2). Once the whole cluster stalled 1.5 minutes into its load, before
   `failover.sh` had started: every pod, idle `api` pods too, logged I/O timeouts and failed readiness checks within the same
   seconds, and 8,594 npm and 2,593 NuGet k6 requests, three `dotnet restore` and one `npm ci` and a push failed after connection
   resets and `503`s of the database retry running out. Once the harness's `kubectl get pods` got `TLS handshake timeout` from the API
   server (the control-plane node then ran 10 cores of clients). The drain and the Valkey failover passed in every run that reached
   them. The passing run used 16 of the 20 CPUs. No product defect was found: with the cluster not starved, no request failed and the
   switchover took 17 s (9 s under the npm load alone). Whether the stall was the VM or the host (other work on the laptop ran at the time)
   is not established.
4. **The dev profile loses blobs when the S3 pod is replaced.** The S3 Deployment of the dev profile keeps its data in `emptyDir`; PostgreSQL
   persists. A `make dev-up` over a cluster that already holds data replaced the S3 pod, and `npm-all` documents of cached remote
   packages then answered `500` with `object not found` until the cluster was recreated. The production chart's object store is the operator's, so this is a trap for a reused local cluster, not a verified defect: recreate it (`make dev-down`) before this
   set. Whether a cached document whose blob is gone should be fetched again instead of answered `500` is not decided here.
5. **`kind load` copied the NuGet clients image (2.3 GB) into all four nodes** although the pods run on the control-plane node only, which is the
   disk the hosted runners lacked (releasing.md#ci). `deploy/dev/e2e.sh` loads both client images into the control-plane node
   (`--nodes`): 43 s instead of 4.5 minutes for `make e2e SET=nuget-clients`.

**Not covered here:** the long-transfer probes and variants B to E of R-HA-059; the pod crash and the Valkey outage under the NuGet load
(R-HA-052's other rows); a run on a CI runner.


## The counting npm test upstream

[test/npmstub](../../test/npmstub) is the upstream registry of the npm tests (M2, R-NPM-045): exit criteria E2.2, E2.4,
E2.5 and E2.9 are read off what it counted. Decisions: Q-NPM-41 to Q-NPM-43 in [npm.md](../spec/formats/npm.md).
It is a Go package (used in-process by integration tests), a container and a pod of the dev cluster; all three
are the same code. It reaches no network, and it answers TLS only.

| File | Responsibility |
|---|---|
| [stub.go](../../test/npmstub/stub.go) | `Server`: state under one mutex (counters, mode, published and dropped versions), `Publish`, `PublishPadded` (a version whose tarball carries a pad of the given size, for the byte bound of R-REPO-052), `Drop`, `Restore`, `SetMode`, `Reset`, `ResetAll` |
| [serve.go](../../test/npmstub/serve.go) | the registry: documents (full, and `application/vnd.npm.install-v1+json` when the `Accept` header names it), tarballs, `-/ping`, `ETag`/`Last-Modified` and 304, gzip on request, the failure gate in front of every route |
| [route.go](../../test/npmstub/route.go) | path to package name: `@scope%2fname` and `@scope/name` are one package |
| [counts.go](../../test/npmstub/counts.go) | the counters and their readers: `Documents`, `ConditionalDocuments`, `Tarballs`, `Tarball`, `Requests`, `Violations(maxDocuments, maxTarballs)` |
| [mode.go](../../test/npmstub/mode.go) | the failure switches |
| [replication.go](../../test/npmstub/replication.go) | the replication paths of the public registry under a second host name: `GET /`, `registry/_changes`, `registry/_all_docs`; the change feed (`Change`, `UpdateSeq`), a package the listing leaves out although the registry serves it (`Unlist`, a name a feed missed), the log of the replication host's requests (`Replications`) |
| [throttle.go](../../test/npmstub/throttle.go) | the throttle of the mirror's tests (R-REPO-054, R-REPO-059): [test/stubkit](../../test/stubkit/throttle.go)'s `Throttle`, set in `Mode`, with the stub's classes and error body |
| [inflight.go](../../test/npmstub/inflight.go) | the requests being served at once and their maximum since the last reset (`Inflight`, R-REPO-055): the registry host's requests, the delay included; the control API and the replication host are not counted |
| [requestlog.go](../../test/npmstub/requestlog.go) | the log of the registry host's requests with arrival and completion times, status and `Retry-After` (`Requests`, `GET /-/stub/requests`, R-REPO-054): the witness of the waits in `mirror-long`; bounded at 50,000 requests, emptied by `reset` |
| [audit.go](../../test/npmstub/audit.go) | the advisory endpoint: the recorded advisories of [testdata/advisories.json](../../test/npmstub/testdata/advisories.json), the log of the requests (`Audits`, `Asked`) |
| [control.go](../../test/npmstub/control.go) | the control API below `/-/stub/` |
| [served.go](../../test/npmstub/served.go) | `Served`: a version as the document lists it now (`GET /-/stub/version`), and `ServedVersion.Matches`, whether it is what a publish of a name, version, dependencies and tags makes (the tarball's integrity included) |
| [tls.go](../../test/npmstub/tls.go) | `Start` (TLS or nothing), a throwaway CA and certificate, a certificate reloaded when its files change |
| [recorded.go](../../test/npmstub/recorded.go) | the recorded set, embedded from `testdata/recorded` |
| [corpus/](../../test/npmstub/corpus) | the synthetic corpus: generator, documents, tarballs, SemVer order, the reference project |
| [cmd/npmstub](../../test/npmstub/cmd/npmstub) | `serve` (default), `reference` (writes the reference `package.json`), `record` (by hand) |
| [Containerfile](../../test/npmstub/Containerfile) | the image: a static binary on the release base image |

### Use in a Go test

```go
stub, _ := npmstub.New(npmstub.Config{})                        // the default corpus and the recorded set
ss, _ := npmstub.NewSelfSigned("localhost", "127.0.0.1")        // or the stack's certificate (test/integration/testenv)
run, _ := stub.Start("127.0.0.1:0", ss.ServerConfig())          // run.URL is https://127.0.0.1:<port>
defer run.Close()
// point the repository's remote at run.URL; trust ss.CAPEM (proxy.outbound.tls.ca_files) and allow 127.0.0.1/32
// ... clients install ...
c := stub.Counts()
c.Violations(1, 1)                                              // E2.2: at most one document and one tarball request each
stub.SetMode(npmstub.Mode{Down: npmstub.DownUnavailable})       // E2.4
stub.Publish("@acme/ui", "99.0.0", nil)                         // E2.5: a higher version of a claimed name
```

### What it serves

| Request | Answer |
|---|---|
| `GET /{name}`, `GET /@scope%2fname`, `GET /@scope/name` | the package document; the install document when `Accept` contains `application/vnd.npm.install-v1+json`; `Vary: Accept, Accept-Encoding`; a weak `ETag` over the body and `Last-Modified`; 304 for a matching `If-None-Match`, else for an `If-Modified-Since` at or after the modification time (only when no `If-None-Match` is present); gzip when asked |
| `GET /{name}/-/{file}.tgz` | the tarball; `ETag` and 304 |
| `GET /-/ping` | `{}` |
| `GET /`, `GET /registry/_changes?since=&limit=`, `GET /registry/_all_docs?startkey=&endkey=&limit=` **with the `Host` of a replication host** (`Config.ReplicationHosts`, flag `-replication-hosts`, default `replicate.npmjs.com`; the certificate has to carry the name) | the replication service (R-REPO-059): `{"db_name","doc_count","update_seq"}`; the changes after `since` (one entry per id, the last change; `deleted: true` for a deleted package) with `last_seq`; the ids in byte order from `startkey` to `endkey` inclusive (both JSON strings); `limit` 1 to 10,000 (default 1,000); `include_docs` and `skip` answer 400. The registry host answers none of these paths |
| `POST /-/npm/v1/security/advisories/bulk` | the bulk advisory request (plain or gzip): every recorded advisory of every name it was asked about, in the public registry's shape (`id`, `url`, `title`, `severity`, `vulnerable_versions`, `cwe`, `cvss`); the clients match the versions. The names, the credential scheme and the coding go to the log of `GET /-/stub/audits`. The advisories are synthetic (ids from 1900001, addresses on `advisories.example.org`): `left-pad` `<=1.3.0`, `lodash` `<4.17.21`, `@cobalt/dusky-gauge` `>=1.0.0 <3.0.0` |
| any other method on a package | 405 (counted) |
| anything else | 404 |

`dist.tarball` in a document is `Config.PublicURL` (flag `-public-url`) plus `/{name}/-/{file}.tgz`, or `https://` and the
request's `Host`. The recorded packages are the exception to "synthetic": `left-pad`, `JSONStream` (a capitalised legacy
name), `lodash`, `react` and `sigstore` (`_npmUser.trustedPublisher`, `dist.attestations`, `dist.signatures`), each trimmed to
two versions plus `latest`, with the real tarballs. They are served as recorded, only the tarball addresses change, and
`Publish` refuses them. `npmstub record -package NAME -versions A,B` rewrites one (network, by hand, the integrity of
every downloaded tarball is checked against the document).

### Counting

Every request except the control API is counted by method, escaped path as sent, conditionality (`If-None-Match` or
`If-Modified-Since` present) and credential scheme (`none`, `bearer`, `basic`, `other`; never the credential). A request
the failure gate refuses is counted too; a connection that fails its TLS handshake never reaches the counters. The
readers add the spellings of a scoped name. `Violations(1, 1)` is the E2.2 check: it lists every document requested more
than once and every tarball file requested more than once.

### Failure switches

`Mode` replaces the previous mode as a whole; `{}` clears it. Over the control API it is the JSON below.

| Field | Effect |
|---|---|
| `down` | `503`: every request answers 503; `reset`: the connection is cut without an answer; `hang`: the request is held until the client gives up (at most two minutes) |
| `delay_ms` | `{"document": 200}` delays by class: `document`, `tarball`, `replication`, `audit`, `other` |
| `throttle` | answers as a registry that rate-limits (R-REPO-054): `{"mode": "429", "class": "tarball", "nth": 11, "count": 1, "retry_after_seconds": 7}`, the throttle of the NuGet stub ([below](#the-counting-nuget-test-upstream), [test/stubkit](../../test/stubkit/throttle.go)); `class` limits it to one kind of request (`document`, `tarball`, `replication`, `audit`, `ping`, `other`), empty is every request; an empty `mode` with `delay_ms` holds every response of the class and refuses none. Setting a mode starts the counters afresh; `Server.Throttled()` is the number of throttled answers |
| `not_found`, `gone` | names whose documents and tarballs answer 404 / 410 |
| `bad_integrity` | names whose documents promise an integrity the tarballs do not have |
| `wrong_name` | names whose documents carry another `name` than the one requested |
| `drop_tarballs` | the tarballs of dropped versions answer 404 (by default only the document loses the version) |
| `require_authorization` | the exact `Authorization` value every request must carry, else 401 |
| `stale_copy`, `stale_copy_skip`, `stale_copy_delay_ms` | names whose document is answered once with an older copy (without the newest version, `time.modified` an hour earlier), after `skip` normal answers, held `delay` before the status line; no validators apply to it (R-NPM-024) |
| `html_content_type` | names whose documents and tarballs answer 200 with an HTML page (R-REPO-042) |
| `redirect_to` | every tarball request answers 302 to this base URL and the same path (R-REPO-039) |
| `foreign_tarball_host` | the base URL the `dist.tarball` addresses of documents name instead of the stub's own (R-REPO-043) |

Changes to the packages are separate from modes: `Publish(name, version, deps, tags...)` offers a version (creating the
package if the stub does not know the name; it becomes `latest` when it is a release above the current one),
`Drop(name, version)` removes it from the document, `Restore` lists it again, `ResetAll` undoes all of it. Each changes the
document and therefore its `ETag`. The change feed of the replication host starts with one change per package of the corpus
and the recorded set; `Publish` adds a change for its package, `Change(name, deleted)` adds one without touching a version, and
with `deleted` the package's document and tarballs answer 404 and `_all_docs` no longer lists it (a later `Publish` brings it
back).

### Control API

Below `/-/stub/`, with `Authorization: Bearer <token>` (`-control-token-file`; without a token the API does not exist).
Control requests are not counted.

| Request | Effect |
|---|---|
| `GET /-/stub/counts` | `{"entries": [{method, path, conditional, auth, host, kind, name, file, accept, count}]}`; `host` is set for the requests to a replication host (kind `replication`) |
| `GET /-/stub/inflight` | `{"open","max","requests"}`: the registry requests being served now, the most that were served at once and their number, since the last `reset` (Q-REPO-175) |
| `GET /-/stub/requests` | `{"requests":[{at,done,method,path,kind,name,status,retry_after_seconds}],"dropped"}`: the registry host's requests in order of arrival since the last `reset`, with the time each arrived and was answered on the stub's clock, the status and the `Retry-After` it carried (Q-REPO-198) |
| `GET /-/stub/audits` | `{"requests": [{names, auth, encoding}]}`: the advisory requests, oldest first |
| `POST /-/stub/reset[?all=true]` | zero the counters and the logs of advisory and replication requests; with `all` also modes, package changes and the change feed |
| `GET`/`POST /-/stub/mode` | read / replace the failure switches |
| `POST /-/stub/publish` | `{"name","version","dependencies","tags"}` (409 if the version exists) |
| `GET /-/stub/version?name=&version=` | the version as the document lists it now: `{"name","version","dependencies","integrity","tags"}` (`tags` are the dist-tags that point at it); `404` when the document does not list it (unknown, dropped). A client that lost the answer of a publish reads it back ([the control clients and a broken forward](#m1-tests)) |
| `POST /-/stub/drop`, `POST /-/stub/restore` | `{"name","version"}` |
| `POST /-/stub/change` | `{"name","deleted"}`: a change of the replication feed for the package; `deleted` removes the package |
| `GET /-/stub/replication` | `{"update_seq","requests":[{host, method, path, query, auth}]}`: what the replication host received, oldest first; `auth` is the credential scheme, so anything but `none` means an `Authorization` header arrived |
| `POST /-/stub/keys` | a keys document `{"keys":[…]}` the registry answers at `/-/npm/v1/keys`; `null` or no body answers 404 again, as a registry without keys does. `TestNPMSignatures_R_SIG_050_…` announces the key of registry.npmjs.org that signed the recorded left-pad's versions |

### The corpus

[corpus.Default()](../../test/npmstub/corpus/generate.go) is 700 packages and about 5,100 versions from `DefaultConfig()`
(seed 20261030): a quarter scoped (`@lattice`, `@quartz`, ...), versions that mix patch, minor and major steps, `-beta.N`
and `-rc.1` prereleases ahead of some majors, a pending `-beta.1` above the last release for some (tag `next`), a `legacy`
tag for some with several majors, a few deprecated versions, two packages with 1,000 versions each, and dependencies only on
earlier packages (a DAG; the first 45 packages are the hubs, the middle ones have up to four dependencies, the last 400
two to nine, ranges `^`, `~`, `>= <`, exact). No manifest has a `scripts` entry.

Byte stability: the generator uses its own splitmix64 stream; maps are written with sorted keys; tarball entries are
sorted with the mtime of npm's own packer and owners zero, wrapped in gzip stored blocks (no deflate implementation in
the bytes). `TestCorpusIsByteStable` generates twice, compares, and compares with
[corpus/testdata/corpus.sha256](../../test/npmstub/corpus/testdata/corpus.sha256). When the generator changes on purpose,
write the new digest there and run `make npm-reference`; the same commit carries both.

### In the cluster

[deploy/dev/npmstub.yaml](../../deploy/dev/npmstub.yaml): Service `npmstub` on 443, one replica (the counters are in
memory), a certificate of the dev CA for `npmstub.<ns>.svc` and, for the mirror's feed, `registry.npmjs.org` and `replicate.npmjs.com` ([the mirror tests](#the-mirror-tests)), the control token in Secret `quader-npmstub` (key
`control-token`, generated by the secret operator), TCP probes (an HTTP probe would be counted). `e2e.sh` builds
(`make npm-stub-image`), loads and applies it when `QUADER_E2E_NPMSTUB=1` and exports `QUADER_E2E_NPMSTUB_HOST`. Quader
trusts the dev CA for upstreams through `proxy.outbound.tls.ca_files` (values-dev.yaml sets it to the `ca.crt` of Secret
`quader-keycloak-tls`, which cert-manager fills with the dev CA that also signs the stub's certificate). Not verified in this change: that the default egress policy admits the pod address of the
stub (the cluster was in use by another agent), and the pod itself (only the image was run locally).

### The reference lockfile

`make npm-reference` writes [perf/npm/reference](../../perf/npm/reference); [perf/README.md](../../perf/README.md) says
how and why; it needs Docker, not the cluster. `TestReferenceLockfileMatchesTheCorpus` holds the committed files against the
corpus in `make test`; there is no regeneration check
([Q-ARCH-1107](../spec/architecture.md#q-arch-1107--the-reference-lockfile-is-held-by-a-unit-test-not-by-a-regeneration-in-docker)).

## The drain under the full load

E5.9 ([R-HA-059](../spec/ha-and-helm.md#r-ha-059--node-drain-without-outage), [R-STOR-046](../spec/storage.md#r-stor-046--storage-work-per-role-and-across-replicas)'s
drain criterion): variants A to E of the drain test under the whole load of R-HA-059's table. Every variant is the same flow,
`drainUnderLoad` in [drain_load_test.go](../../test/e2e/drain_load_test.go) (the body that was `drainVariantA`; `TestNPMHA` still calls
`drainVariantA`, which now calls it with `variantA`), with the node, the fault and the variant's own condition from the harness of
[Drain variants B to E](#drain-variants-b-to-e). Decisions:
[Q-HA-240](../spec/ha-and-helm.md#q-ha-240--the-variants-b-to-e-under-the-full-load-run-as-long-as-variant-a-and-judge-attempt-unchanged-on-the-jobs-that-moved)
(lengths, the attempt check),
[Q-HA-241](../spec/ha-and-helm.md#q-ha-241--the-long-transfer-probes-hold-one-download-on-the-evicted-pod-and-the-uploads-are-repeated-by-the-client)
(the probes),
[Q-HA-242](../spec/ha-and-helm.md#q-ha-242--the-variants-under-the-full-load-run-in-the-nightly-in-five-legs) (the legs),
[Q-STOR-211](../spec/storage.md#q-stor-211--r-stor-046s-drain-criterion-runs-a-real-full-collection-run-on-the-evicted-worker-and-judges-the-retention-half-on-the-probe-jobs-until-retention-runs-exist)
(R-STOR-046).

| Set | Test | Variants | Cluster | CI leg (nightly and dispatch) |
|---|---|---|---|---|
| `nuget-ha` | `TestNuGetHA` | A, and the PostgreSQL switchover and Valkey failover of R-HA-052 | profile `drain`, both client pods | job `e2e-nuget`, lane 1 |
| `drain-load` | `TestDrainLoad` | B, C, E in one cluster (local) | profile `drain`, both client pods | none: CI runs the three legs below |
| `drain-load-b`, `-c`, `-e` | `TestDrainLoad`, one subtest each | B, C, E | as `drain-load`, a cluster per variant | job `e2e-nuget`, legs after `nuget-ha` (`max-parallel: 1`), lane 1, ports 8113, 8114, 8115 |
| `drain-load-pooler` | `TestDrainLoadPooler` | D | profile `drain` and `QUADER_POOLER=1` | job `e2e-drain-pooler`, lane 2 after `e2e-edge`, port 8116 |

The profile `drain` ([values-drain.yaml](../../deploy/dev/values-drain.yaml), `up.sh`, `lib.sh`) is the scatter profile with
`storage.gc.grace_period: 0s`; the sets export `QUADER_E2E_SCATTER_PROFILE=drain`, which `useScatter` ([m1_env_test.go](../../test/e2e/m1_env_test.go))
passes to `up.sh` in place of `scatter`.

**The flow of one drain**, in `drainUnderLoad`:

1. `prepare` of every extra (below): files made and the source of the downloads uploaded once per process. Variant E then writes a base backup of the installation (the 1 GiB file included) at full speed into the target prefix of its Job, puts 200 MiB of its own (10 files of 20 MiB) and starts the Job at 512 KiB/s: each pod of the Job is a run with a snapshot of its own, so the base is what keeps the 1 GiB file out of the copy of the pod that replaces the evicted one ([Q-HA-301](../spec/ha-and-helm.md#q-ha-301--variant-e-writes-a-base-backup-into-its-jobs-target-first-so-that-every-pod-of-the-slowed-job-copies-only-the-jobs-own-files)). The log of every pod of both Jobs goes to `drain-variant-E-<pod>.log` in the artifacts, and `verifyE` logs the Job's run rows (state, progress, pins left and their bytes), also when its wait times out. Variant C judges its p99 outside the window of the switchover ([Q-HA-243](../spec/ha-and-helm.md#q-ha-243--variant-c-judges-its-latency-outside-the-switchover-window-and-bounds-the-requests-inside-it)); the job writes of a handler ride out the switchover ([Q-HA-244](../spec/ha-and-helm.md#q-ha-244--a-jobs-checkpoint-and-progress-writes-ride-out-a-postgresql-switchover)).
2. `prepareVariantDrain`: the node of the variant (B, C and D may move a primary first), the pod watch, the log streams of the pods on the node.
3. The load starts (`startFullLoad`: eight `npm ci` loops at most every 32 s each, four `dotnet restore` loops at most every 12 s each,
   the two publish loops, both k6 scripts). The restore loops ran unpaced until 2026-12-16, 1.65 restores a second, and the leg took
   about 15 cores against the 10 a large runner is guaranteed; paced, it is derived to take about 10
   ([Q-HA-572](../spec/ha-and-helm.md#q-ha-572--the-drain-under-load-holds-its-p99-to-twice-the-larger-of-the-warm-ups-and-the-post-drain-windows)).
4. Extras `begin` (the download probes start), then the warm-up: 2 minutes from the start of the load.
5. Six `system.probe` jobs of 450 steps start, and the test waits until both main workers run one (they start after the warm-up: forcing the
   collection run took 3 minutes in the first run, and probe jobs started with the load had ended by the eviction). Extras `beforeDrain`: the full
   collection run is started until the evicted worker holds it (a run the other worker claims is cancelled), then the upload probes start,
   each with a token of a service account of its own (`e2e-xfer-up0` to `e2e-xfer-up3`): one caller's uploads hold at most its share of a
   replica's spool (R-STOR-004, H-14; 1 GiB in the profiles), so three 400 MiB probes of one caller on one replica are refused.
6. `d.Run`: `drain.sh [--also ...] <node>`. Then 3 minutes of load, the load stops, every probe job ends.
7. `d.Verify` (the variant's own condition and the shared ones), then the load's conditions (every command exits `0`, k6 only `2xx` and
   `304`, the p99 from the first eviction until 2 minutes after the drain at most twice the larger of the warm-up's and the post-drain
   window's, from there until the load stopped, about a minute ([Q-HA-572](../spec/ha-and-helm.md#q-ha-572--the-drain-under-load-holds-its-p99-to-twice-the-larger-of-the-warm-ups-and-the-post-drain-windows),
   the rule of `drainp99`), every acknowledged publish installs, the minimum counts of R-ARCH-024), the latency table (below), the probe jobs (state, steps, resume from a cursor inside the run, `attempt` 1 for a job that
   moved, and for every job in variant A), `checkEndpointRemoval`, the extras' `verify`, `noteResult` (`<kind>-ha-drain[-<variant>].json`), `d.Settle`.

**The long-transfer probes** ([drain_transfers_test.go](../../test/e2e/drain_transfers_test.go)). Download source: a 1 GiB file of pseudo-random
bytes (`dataFile`, as E1.13) in `generic-local/drain-load/1gib.bin`, uploaded once per process at full speed with the administrator's token.

| Probe | Command | Started | Conditions |
|---|---|---|---|
| download 0 | `curl --limit-rate 2M -C - -D <dump> -o <file> .../1gib.bin`, started again (the partial file removed) until the first response's `X-Quader-Replica` names the `packages` pod on the drained node; after a cut the client runs the same command again (2 s later, at most six invocations, a dump per invocation) | with the load | exit `0` of the last invocation, SHA-256 of the file, exactly one cut and it by that pod, the next invocation answered `206`; no response other than `200` and `206` |
| download 1 | the same, whichever replica answers | with the load | exit `0`, SHA-256; at most one cut per pod, and only by a pod the pod watch saw evicted |

| upload 0 to 3 | `curl -T` of 400 MiB (`dataFile`) at `--limit-rate 2M` to `drain-load/up-<run>-<variant>-<i>.bin`, repeated from the start after a failure, at most three attempts | right before the fault | the last attempt answers `200`/`201`; at most one failed attempt, ending after the first eviction and after at least 30 s (a faster failure is a refusal, F-119, and fails the test); the file downloads with the SHA-256 of the source |

A cut is an invocation of curl that received a body (`200`, `206`) and ended with an error; the pod named in its last response (`X-Quader-Replica`) cut it
(`responseBlocks` reads the dump). The command of the table has `--retry 5 --retry-all-errors`; curl's retry starts at byte 0 and does not resume
(the first run: the answer to the retry was `200` and the probe took 15m52s), so the probe has no `--retry` and the next invocation is the client's resume
([Q-HA-241](../spec/ha-and-helm.md#q-ha-241--the-long-transfer-probes-hold-one-download-on-the-evicted-pod-and-the-uploads-are-repeated-by-the-client)). An evicted pod keeps serving a
transfer for `server.shutdown_timeout` (110 s) and then resets it (R-HA-011), so a 512 s download held on it is cut about 115 s after
the fault; the held probe makes that a condition and not a chance. The probes run in the test process on the host and reach the cluster through the
edge, like the E1.13 transfers.

**R-STOR-046's collection run** ([drain_storage_test.go](../../test/e2e/drain_storage_test.go)). Just before the fault the test uploads six
files of 64 KiB and deletes them (their blobs are unreferenced and, with no grace period, collectable), starts `gc-full`
(`POST /api/v1/system/tasks/gc-full/run`) and reads the job: when the replica that claimed it is a main `worker` pod on the drained node, the fault
follows at once; when it is the other worker, the run is cancelled and started again with new garbage (at most 16 rounds; in the first run the claim went five times of six to the same worker, and waiting out each run cost 3 minutes). A run that deleted
rows ends by waiting `storage.gc.delete_settle` (30 s), so it is in flight when the eviction comes. After the drain the job must be
`succeeded`, on `attempt` 1, finished on a replica other than the first, and finished after the eviction of the worker that held it. The
retention run of the criterion is not built (R-STOR-040, the lifecycle work of the full scope): the jobs of the queue `default` the criterion
stands for are the probe jobs of step 3, and the retention run joins `storageJobs` when it exists.

**Artifacts.** `full-ha-drain-b.json`, `-c.json`, `-e.json`, `-d.json` and `nuget-ha-drain.json` (the conditions' numbers), the logs of the
evicted pods (`drain-variant-<variant>-<pod>.log`, one stream per pod), `<kind>-ha-drain[-<variant>]-latency.csv`, the header dumps of the download probes (`.out/e2e-data/drain-dl-<i>.hdr`, overwritten by
the next variant), `drain-pod-watch.jsonl`, `drain-events.json`, the load's own files (`npm-load-drain-<variant>.json`, `nuget-load-drain-<variant>.json`, `k6-npm-drain-<variant>/`, `k6-nuget-drain-<variant>/`);
in variant E the whole log of every pod of the base and the slowed backup Job (`drain-variant-E-var-e-<run>-<base|1|2>-<pod>.log`), the evicted one's SIGTERM line included.

**The latency table** ([drain_latency_test.go](../../test/e2e/drain_latency_test.go), [drainlatency](../../test/e2e/drainlatency/drainlatency.go),
[Q-HA-573](../spec/ha-and-helm.md#q-ha-573--the-drain-under-load-keeps-the-latency-per-second-of-k6-and-of-each-replica)) is what a red latency
condition is read with: one row per second and `packages` replica, and one for all of them (`*`), from the start of the warm-up until the load
stopped, with the count, p50, p99 and maximum of what k6 measured (by the start of its request) beside what the replica measured itself (the
`duration_ms` of its `request completed` lines, by their start, the ops listener left out); a row of the package's test, for example:

```
unix_s,utc,replica,k6_n,k6_p50_ms,k6_p99_ms,k6_max_ms,pod_n,pod_p50_ms,pod_p99_ms,pod_max_ms
1797392529,03:42:09,*,3,40,4500,4500,4,3,4,4
```

A second whose k6 view is slow and whose replica view is not waited outside the replica (the edge, the client pods, the runner's CPU); one
slow in both waited in the replica. The evicted pods are read from their streams, the others with `kubectl logs --since-time` right after the
load: the evidence recorder copies only the first 32 MiB of a container's log (`QUADER_E2E_EVIDENCE_LOG_CAP_MIB`), about 2 minutes of a
`packages` replica under this load (19 to 20 MB a minute in the nightly below), so `kept-pod-logs/` ends before the drain; a log the kubelet
rotated (`containerLogMaxSize` 200 MiB, [kind.yaml](../../deploy/dev/kind.yaml)) is read from the rotation on. The test log names the p99 of
each window in both views and the replicas it could not read. It costs the leg the reading of three to four `packages` logs of about 8 minutes
each (0.23 s to parse 57 MB on a laptop) and a file of about 2,500 rows (150 KB).

**Measured** (nightly 49678236850 of 2026-12-16 on `d64c096df`, `e2e (drain-load-b)`): the drain window's p99 was 4.47 s against the
warm-up's 68 ms, the post-drain window's 3.87 s. The requests were fast until 03:44:00 (p99 125 ms from the first eviction, 03:42:10, until
then) and slow on all three remaining replicas from there to the end of the load, when the 33 jobs of a push's `Test and Release` run had started
on the same host at 03:42:06: the host's 32 CPUs at 29.8 to 31.9 cores, its CPU pressure (`some` avg10) at 54 to 95 %, the leg's pod down
from about 15 cores in the warm-up to about 8 and then 7 ([Q-HA-572](../spec/ha-and-helm.md#q-ha-572--the-drain-under-load-holds-its-p99-to-twice-the-larger-of-the-warm-ups-and-the-post-drain-windows)).
`e2e (drain-load-c)` of the same night ran on a full host from its start, beside nine kind legs of three pushes: warm-up 449 ms, drain
window 2.28 s outside the switchover, post-drain window 525 ms, red under either rule; where the replicas' own logs were kept they
measured their k6 requests at a fraction of what k6 measured of them (warm-up p99 113 to 131 ms against 437 to 457 ms).

**Not built.** The 5 minutes before and 10 minutes after of the table (the variants run 2 and 3, Q-HA-240); the retention run of R-STOR-046
(not built in the product); a cut upload is repeated from its start, because no resumable generic upload exists.

## The counting NuGet test upstream

[test/nugetstub](../../test/nugetstub) is the upstream of the NuGet tests (M3, R-NUGET-027): exit criterion E3.2 and the
upstream criteria of R-NUGET-014 to R-NUGET-016 are read off what it counted. Decisions: Q-NUGET-26 and Q-NUGET-27 in
[nuget.md](../spec/formats/nuget.md). Like the npm stub it is a Go package (used in-process), a container and a pod of
the dev cluster, all the same code; it reaches no network and answers TLS only. Its package set is generated in code, so
nothing of nuget.org is recorded.

| File | Responsibility |
|---|---|
| [stub.go](../../test/nugetstub/stub.go) | `Server`: state under one mutex (counters, mode, published, dropped and unlisted versions), `Publish`, `Drop`, `Restore`, `SetListed`, `SetMode`, `Reset`, `ResetAll` |
| [serve.go](../../test/nugetstub/serve.go) | the request path: count, failure gate, dispatch; documents with a weak `ETag`, `Last-Modified`, 304 and gzip; the files with a strong `ETag` |
| [docs.go](../../test/nugetstub/docs.go) | the documents: the two hosts of a request (`bases`), service index, version list, registration index, page and leaf, search |
| [route.go](../../test/nugetstub/route.go) | path to resource kind, package ID and version |
| [corpus.go](../../test/nugetstub/corpus.go) | the package set (`Default`), version order, the closure of a root set, the roots of the reference solution |
| [catalog.go](../../test/nugetstub/catalog.go) | the catalog (`Catalog/3.0.0`): the log of commits (the corpus's versions, then every `Publish`, `Drop`, `Restore` and `SetListed`), its index, pages and leaves; `NewCorpus`, `Corpus.Add`, `Package.AddVersion` for a test's own package set |
| [throttle.go](../../test/nugetstub/throttle.go) | the throttle of R-REPO-059 from [test/stubkit](../../test/stubkit/throttle.go): `SetThrottle`, `ThrottleState`, the gate in front of every route |
| [inflight.go](../../test/nugetstub/inflight.go) | the requests being served at once and their maximum since the last reset (`Inflight`, R-REPO-055), on both hosts; the control API is not counted |
| [nupkg.go](../../test/nugetstub/nupkg.go) | `.nuspec` and `.nupkg` generation: the same inputs give the same bytes; `PackageHash` |
| [counts.go](../../test/nugetstub/counts.go) | the counters and their readers: `Nupkgs`, `Nupkg`, `VersionLists`, `Registrations`, `ConditionalRequests`, `Searches`, `CatalogIndexes`, `CatalogPages`, `CatalogLeaves`, `Requests`, `Hosts`, `Violations(maxDocuments, maxNupkgs)` |
| [mode.go](../../test/nugetstub/mode.go) | the failure switches |
| [v2.go](../../test/nugetstub/v2.go) | the v2 face below `/api/v2/` (R-NUGET-045): the service document, `FindPackagesById` as Chocolatey writes it (`V2PageSize` 40 entries a page, `$skiptoken` next links, no `d:Id`, the SHA-512 of the package, a wrong one under `BadDigest`), `/api/v2/package/<id>/<version>` answering 302 to the content host; `V2Feeds`, `V2Packages` |
| [control.go](../../test/nugetstub/control.go) | the control API below `/-/stub/` |
| [served.go](../../test/nugetstub/served.go) | `Served`: a version as the documents list it now (`GET /-/stub/version`), and `ServedVersion.Matches`, whether it is what a publish of an ID, version and dependencies makes |
| [tls.go](../../test/nugetstub/tls.go) | `Start` (TLS or nothing), a throwaway CA, a certificate reloaded when its files change |
| [reference.go](../../test/nugetstub/reference.go) | the files of the reference solution of [perf/nuget](../../perf/README.md) |
| [cmd/nugetstub](../../test/nugetstub/cmd/nugetstub) | `serve` (default) and `reference` (`-out` writes, `-check` compares) |
| [Containerfile](../../test/nugetstub/Containerfile) | the image: a static binary on the release base image |

### What it serves

The service index (`/v3/index.json`) names two hosts: the **API host** serves the index and the registrations, the **content
host** the flat container and the search. One listener answers both. With `-public-url` and `-content-url` the bases are
fixed. Without them, a request under a loopback name gets API host `127.0.0.1` and content host `localhost` on the same
port (two hosts without a resolver; a test certificate needs both names), and any other `Host` is used for both.

| Resource | Path | Host | Notes |
|---|---|---|---|
| Registrations, identity | `/v3/registration/{id}/…` | API | `RegistrationsBaseUrl` and the `3.0.0-beta`/`3.0.0-rc` aliases |
| Registrations, gzip | `/v3/registration-gz/{id}/…` | API | `RegistrationsBaseUrl/3.4.0` and `/3.6.0`; compressed when `Accept-Encoding` allows; the weak `ETag` is the same with and without coding |
| Package content | `/v3-flatcontainer/{id}/index.json`, `/{version}/{id}.{version}.nupkg`, `/{version}/{id}.nuspec` | content | `PackageBaseAddress/3.0.0`; a dropped version keeps its files |
| Catalog | `/v3/catalog/index.json`, `/v3/catalog/page{n}.json`, `/v3/catalog/data/{commit}/{id}.{version}.json` | API | `Catalog/3.0.0`, listed and served only while `Mode.Catalog` is set (404 otherwise). See below |
| Search | `/query?q=&skip=&take=&prerelease=` | content | `SearchQueryService` and aliases; `q=packageid:x` is an exact ID; unlisted versions are left out; every result names the owner `SearchOwner` and is `verified`, version i (from 0, unlisted ones included) has `VersionDownloads(i)` downloads and `totalDownloads` sums every version, so a test sees whether a forwarded search keeps the upstream's members (R-NUGET-016) |

A registration index has pages of 64 leaves. Below 128 versions the pages are inlined (`items`, `@id` `…/index.json#page/lo/hi`);
from 128 they are listed without `items` and fetched at `…/page/{lower}/{upper}.json`, which is what the package
`Contoso.Versions` (200 versions, four pages) is for. The other packages: 180 `Contoso.<Area>.<Name>` packages in a
dependency graph (each depends on two or three earlier ones, with minimum-version ranges of `1.0.0`; every version of a
package has the same dependencies), `Newtonsoft.Json` 13.0.1 and 13.0.3, `Contoso.Util` 2.0.0 and 2.1.0, `Other.Pkg` 1.0.0 and `Fabrikam.Legacy` 1.0.0.
Catalog entries carry `packageHash` (SHA-512, base64), `packageHashAlgorithm` and `packageSize`.

The **catalog** is a log of commits. It starts with one `nuget:PackageDetails` record per version of the corpus at the time the
version was published (versions published at the same time are one commit), cut into pages of `Config.CatalogPageSize`
records (`DefaultCatalogPageSize`, 550) at commit boundaries, so that a commit never spans two pages. Every runtime change adds a
commit on a page of its own: `Publish`, `Restore` and `SetListed` a `PackageDetails`, `Drop` a `nuget:PackageDelete`. A commit's
`commitTimeStamp` is the time of the change, and always later than the last commit's. The index lists the pages with the stamp of their
last commit; a page lists items with `@type`, `commitTimeStamp`, `nuget:id` and `nuget:version`; a leaf has the `@type`s of
nuget.org's (`PackageDetails` with `packageContent`, `packageSize` and `listed`, or `PackageDelete`). A leaf request counts under the ID
and version of its record. A test that needs a catalog of its own builds a corpus with `NewCorpus`, `Corpus.Add` and `Package.AddVersion`.

### Counting and switches

Every request except the control API is counted by method, `Host`, escaped path as sent, conditionality and credential
scheme (never the credential); a request a mode refuses is counted too. `Violations(2, 1)` is the E3.2 check: no document
path more than twice and no `.nupkg` path more than once, over every host.

`Mode` replaces the previous mode as a whole; `{}` clears it.

| Field | Effect |
|---|---|
| `down` | `503`, `reset` (connection cut) or `hang` (held until the client gives up, at most two minutes) |
| `delay_ms` | by class `index`, `registration`, `flat`, `nupkg`, `search`, `catalog`, `other`, and `all` (added to the class's): `{"all": 2000}` is the upstream that delays every response by 2 s |
| `not_found`, `gone` | package IDs whose version list, registrations, `.nuspec` and `.nupkg` answer 404 / 410 |
| `bad_digest` | IDs whose catalog entries announce a `packageHash` the bytes do not have |
| `wrong_content` | IDs whose `.nupkg` URLs serve `Other.Pkg` instead |
| `readme_host` | the host the service index's `ReadmeUriTemplate/6.13.0` names in place of the content host: a README on a host the remote does not reach (R-CUR-028) |
| `readme_status` | the status every README of `…/v3-flatcontainer/{id}/{version}/readme` answers: a README that fails (R-CUR-028) |
| `strict_hosts` | a resource asked from the wrong host answers 404 (only with two distinct hosts) |
| `require_authorization` | 401 unless `Authorization` equals this value |
| `gzip_always` | the version lists and the documents of both registration hives answer gzip-coded whatever `Accept-Encoding` asks, as nuget.org's gzip hive does (Q-NUGET-82) |
| `catalog` | the service index lists `Catalog/3.0.0` and the catalog is served; off (the default) the index does not list it and every catalog path answers 404 |
| `search_skip_cap` | the search answers 400 to a `skip` of this many rows or more, the hit count staying the real one (`2000` with 2,500 packages is the capped upstream of Q-NUGET-98) |

`Throttle` is a switch of its own, replaced as a whole (`{}` clears it, `ResetAll` too), that makes the stub an upstream that limits the
request rate (R-REPO-059, R-REPO-054). Its `mode` is the answer of a throttled request:

| `mode` | Answer |
|---|---|
| `429` | 429, `Retry-After` in seconds (`retry_after_seconds`) |
| `429-date` | 429, `Retry-After` as an HTTP date that far from now |
| `503` | 503, `Retry-After` in seconds |
| `503-slowdown` | 503 with the body `<Error><Code>SlowDown</Code><Message>Please reduce your request rate.</Message></Error>` and no `Retry-After` |
| `403-quota`, `429-quota` | 403 / 429 with `X-RateLimit-Remaining: 0` and `X-RateLimit-Reset` (epoch seconds, that far from now; left out for 0) and no `Retry-After` |
| `200-quota-low` | the stub's own answer with `RateLimit-Limit: 100`, `RateLimit-Remaining: 5` and `RateLimit-Reset` in seconds (left out for 0): a limit that is almost used up |

Which requests are throttled: `nth` (the n-th request counted from the moment the switch was set; `count` of them in a row, a
negative `count` from there on, or with `for_ms` every request for that period from the n-th) or `for_ms` alone (every request for a period
from the moment it was set); with neither, every request until it is cleared. The throttle and its tests are
[test/stubkit](../../test/stubkit/throttle.go)'s, shared by the five counting stubs
([Q-ARCH-1098](../spec/architecture.md#q-arch-1098--the-counting-stubs-share-one-throttle-and-one-open-request-counter-in-teststubkit)). `delay_ms` holds every response, throttled or not, while the switch is set. A throttled request is counted like any other;
`GET /-/stub/throttle` reads the switch with the requests it saw and throttled.

The corpus marks `Newtonsoft.Json` 13.0.1 deprecated (reasons, message, `Newtonsoft.Json` `[13.0.3, )` as the alternate)
and records an advisory against it (`advisoryUrl` on github.com, severity 2), in the JSON-LD form nuget.org writes, with
an `@id` and `@type` on the upstream for each, so the pass-through of Q-NUGET-85 is in every run. `Fabrikam.Legacy` 1.0.0, the
latest version of its ID, is deprecated in the same form and carries two advisories, one of them a `file://` address; a search
result carries the deprecation and the advisories of the version it names, as nuget.org's do, so the forwarded search cleans
them in every run as well.

The control API (`-control-token-file`, bearer token) has `GET /-/stub/counts`, `GET /-/stub/inflight` (`{"open","max","requests"}`: the requests being served now and the most at once since the last reset), `POST /-/stub/reset[?all=true]`,
`GET`/`POST /-/stub/mode`, `GET`/`POST /-/stub/throttle`, `POST /-/stub/publish|drop|restore|unlist|relist` with `{"name","version"}`
(`dependencies` for publish), and `GET /-/stub/version?name=&version=`: the version as the documents list it now,
`{"name","version","dependencies","listed","deprecated","vulnerabilities"}` (`404` when they do not list it), which a
client that lost the answer of a publish reads back ([the control clients and a broken forward](#m1-tests)). Control
requests are not counted.

### Use in a Go test

```go
stub, _ := nugetstub.New(nugetstub.Config{})
ss, _ := nugetstub.NewSelfSigned("localhost", "127.0.0.1")
run, _ := stub.Start("127.0.0.1:0", ss.ServerConfig())   // the index is at run.URL + "/v3/index.json"
defer run.Close()
// point the remote at run.URL + "/v3/index.json", trust ss.CAPEM, allow 127.0.0.1 and localhost as extra hosts
c := stub.Counts()
c.Violations(2, 1)                                         // E3.2: one request per .nupkg
stub.SetMode(nugetstub.Mode{DelayMS: map[string]int{"all": 2000}})
stub.Publish("Contoso.Util", "2.2.0", nil)
```

### In the cluster

[deploy/dev/nugetstub.yaml](../../deploy/dev/nugetstub.yaml): the Services `nugetstub` (API host: index, registrations) and
`nugetstub-content` (content host: flat container, search) on 443 in front of one pod (the counters are in memory), a certificate
of the dev CA for both names, the control token in Secret `quader-nugetstub` (key `control-token`), TCP probes (an HTTP probe would
be counted). `deploy/dev/e2e.sh` (marker `M3 nuget-stub`) builds the image (`make nuget-stub-image`), loads it, applies the
manifest and restarts the Deployment when `QUADER_E2E_NUGETSTUB=1` (the sets `nuget`, `nuget-closing` and `nuget-ha` export it), and
exports `QUADER_E2E_NUGETSTUB_HOST` (`nugetstub.<ns>.svc`) and `QUADER_E2E_NUGETSTUB_CONTENT_HOST` (`nugetstub-content.<ns>.svc`).

- The upstream URL of a remote repository under test is `https://$QUADER_E2E_NUGETSTUB_HOST/v3/index.json`; its `extraHosts`
  name `$QUADER_E2E_NUGETSTUB_CONTENT_HOST` (R-NUGET-014), because the index names that second host for the files and the search.
- Quader trusts the dev CA for upstreams through `proxy.outbound.tls.ca_files` ([values-dev.yaml](../../deploy/dev/values-dev.yaml): the
  `ca.crt` of Secret `quader-keycloak-tls`, which cert-manager fills with the dev CA that signs the stub's certificate). Nothing was
  added for NuGet.
- Verified on the dev cluster (2026-11-01): the stub starts, a client pod of the NuGet image restores and installs `Contoso.Util`
  from `https://nugetstub.quader.svc/v3/index.json` with both clients (so the CA, the two Services and the name in the documents
  work from inside the cluster), and the `ca.crt` of Secret `quader-keycloak-tls` is the dev CA. Not verified: a fetch by a Quader
  replica (the cluster ran a release without the NuGet format).

The CI jobs for the stub's reference check are added with the CI work package.

## The NuGet clients

The Linux rows of [R-NUGET-027](../spec/formats/nuget.md#r-nuget-027--acceptance-test-suite) run the .NET 10 SDK (`dotnet`) and
nuget.exe against the `scatter` profile, from pods built like the npm client pods. Decisions:
[Q-NUGET-33](../spec/formats/nuget.md#q-nuget-33--the-clients-image-one-net-sdk-and-nugetexe-on-mono) (what is in the image),
[Q-NUGET-34](../spec/formats/nuget.md#q-nuget-34--the-e2e-sets-of-the-nuget-tests) (the sets),
[Q-NUGET-35](../spec/formats/nuget.md#q-nuget-35--how-the-clients-pod-gets-the-dev-ca-and-what-a-test-must-set-per-run) (trust and state).

```
test/e2e/nugetclients/
  Dockerfile       FROM the pinned .NET SDK image; Mono at an exact apt version; nuget.exe by version and SHA-256 (a build stage);
                   dotnet-symbol, its package by version and SHA-256, installed with no network (a build stage)
  bin/nuget        the nuget.exe row: `mono /opt/nuget/nuget.exe "$@"` (`dotnet` is the SDK's own)
  entrypoint.sh    PID 1: builds the trust of .NET and Mono from the mounted dev CA, writes the ready file, becomes fwd
  build.sh         builds fwd (the forwarder of the npm clients, test/e2e/clients/fwd) and the image (make nuget-clients-image, e2e.sh)
  smoke.sh         the image as a pod against the counting test upstream, no cluster (make nuget-clients-smoke)
  check-pins.mjs   what make versions-check verifies about the pins and the Dockerfile
```

- **The pins live once** in [tools/versions.env](../../tools/versions.env): `E2E_NUGETCLIENTS_SDK_IMAGE` (the same value as
  `NUGETVECTORS_SDK_IMAGE`: one .NET SDK), `E2E_NUGETCLIENTS_MONO_VERSION` (exact apt version, `6.8.0.105+dfsg-3.6ubuntu2`),
  `E2E_NUGETCLIENTS_NUGET_EXE_VERSION` and `_SHA256`, `E2E_NUGETCLIENTS_DOTNET_SYMBOL_VERSION` and `_SHA256`. `make versions-check` runs `check-pins.mjs`: the SDK tag is a .NET 10
  tag and equals the vectors' pin, the Mono version and the digest have their shapes, the Dockerfile takes every pin as a build
  argument without a default and has no `FROM` but the pinned image, and `bin/nuget` runs the file the Dockerfile installs.
  A new nuget.exe is a new version and its SHA-256 in one edit (`curl -L https://dist.nuget.org/win-x86-commandline/v<ver>/nuget.exe | shasum -a 256`);
  the build fails on a digest that does not match.
- **dotnet-symbol** (R-NUGET-021) is the .NET tool's package from nuget.org, fetched through `fetch.sh` and checked by its SHA-256 in
  one stage, then installed by `dotnet tool install --tool-path /opt/dotnet-symbol` from a source of that one file in a
  `RUN --network=none`, so what runs is the package the digest names (`TestEveryFetchOfAClientsImageBuildIsBounded` passes such a RUN:
  it reaches no host). `/opt/dotnet-symbol` is on `PATH`. A new version is its version and the SHA-256 of
  `https://api.nuget.org/v3-flatcontainer/dotnet-symbol/<ver>/dotnet-symbol.<ver>.nupkg` in one edit; `smoke.sh` checks that the
  pinned version is installed and runs. It adds about 5 MB to the image.
- **Mono is the Ubuntu package** of the SDK image (24.04: 6.8.0.105), `mono-complete` plus `ca-certificates-mono` for `cert-sync`.
  The apt version is exact, so a superseded package fails the build. Mono's TLS stack ends at TLS 1.2: a listener with
  `min_version: "1.3"` is not reachable by nuget.exe here (the defaults are 1.2). Verified: nuget.exe 7.9.0.83 starts, installs from
  the test upstream and reaches the dev edge through the forwarder (linux/arm64); push, install, search and delete by nuget.exe on Mono
  pass against the local repositories ([The NuGet tests](#the-nuget-tests)). Not verified: linux/amd64 and the symbol push
  by nuget.exe on Mono.
- **Trust.** `entrypoint.sh` writes `$SSL_CERT_FILE` (`/tmp/quader-ca/bundle.crt`: the system roots plus the CA mounted at
  `/etc/quader-ca/ca.crt`), runs `cert-sync --user` on it (the Mono store below `$HOME/.config/.mono/certs`, `HOME=/work`), then writes
  `/tmp/quader-ca/ready`, which the readiness probe checks, and executes `fwd`. The pod sets `SSL_CERT_FILE` in its environment,
  so every `kubectl exec` has it. `smoke.sh` checks both runtimes both ways: with the CA a restore and an install succeed over
  TLS, without it (system roots only; an empty Mono store) both fail on the certificate.
- **State per test.** `NUGET_PACKAGES` (the global packages folder) and `NUGET_HTTP_CACHE_PATH` default to folders in `HOME`
  that all tests of a pod share; a package or document found there never reaches the server. A test sets both to a new directory
  below `/work` (and uses `-NoCache` / `--no-cache` where it must also bypass the in-process cache) before it counts requests.
  `DOTNET_CLI_TELEMETRY_OPTOUT`, `DOTNET_NOLOGO`, `DOTNET_SKIP_FIRST_TIME_EXPERIENCE`, `DOTNET_SKIP_WORKLOAD_INTEGRITY_CHECK`
  (without it `dotnet` prints a workload warning on a read-only install) and `NUGET_XMLDOC_MODE=skip` are set in the image.
- **The base URL is the real one**, as for npm: `fwd -listen 127.0.0.1:<edge port> -to <target>` is the only process; the clients
  use `https://localhost:<port>/api/nuget/<projectKey>/<repoKey>/v3/index.json` and verify `localhost` against the dev CA. The pod also maps
  `packages.quader.localhost` to the forwarder (the customers endpoint of the dev profile). `QUADER_E2E_NUGET_CLIENTS_PODS` (default 1;
  3 for the sets `nuget*`), `QUADER_E2E_NUGET_CLIENTS_TARGET` and `QUADER_E2E_CLIENTS_IMAGE_BUILD=0` act as their npm
  counterparts. The pods are `quader-e2e-nuget-<i>`, the ConfigMap with the CA `quader-e2e-nuget-ca`; the tests read
  `QUADER_E2E_NUGET_CLIENTS_POD_PREFIX` and `QUADER_E2E_NUGET_CLIENTS_PODS`.
- **Running a client.** `kubectl -n quader exec quader-e2e-nuget-0 -- dotnet --version`, `... -- nuget help`. The Go side is
  `nugetClientExec` (output, fails the test on a non-zero exit) and `nugetClientTry` (output of both streams plus the error, for a
  command expected to fail) in [nuget_clients_test.go](../../test/e2e/nuget_clients_test.go). `dotnet package search` hides the
  HTTP status of a failing source; `dotnet restore` prints it (`NU1301 ... 401 (Unauthorized)`), and `dotnet` exits 0 on some
  failures, so a test reads the output as well as the exit code.
- **The smoke test.** `TestNuGetClients` has three subtests: `dotnet --version` equals the tag of `E2E_NUGETCLIENTS_SDK_IMAGE`,
  `nuget help` starts with `NuGet Version: <pinned>.`, and both clients, asked for a source on the dev edge, get an HTTP status of
  Quader (401 or 404) and no certificate error. Without the change (no pod, wrong CA) the third subtest fails with the certificate error
  of the clients: seen on 2026-11-01 when `.dev/pki/ca.crt` was the CA of a cluster that had been recreated.
- **A stale CA looks like a client bug.** `.dev/pki/ca.crt` is written by `up.sh` and is not refreshed when the cluster is
  recreated another way; compare with `kubectl -n quader get secret quader-dev-ca -o jsonpath='{.data.ca\.crt}' | base64 -d`, or set
  `QUADER_DEV_CA_FILE`.
- **CI.** The job `e2e-nuget` of [releasing.md](releasing.md#ci) runs the set `nuget` on a push or a pull request that changes NuGet's own
  paths and on every dispatch (edge port 8088, cluster `quader-nuget-<run id>`), the set `nuget-closing` on a closing dispatch (port
  8089); in [performance.yml](../../.github/workflows/performance.yml) the job `format-nuget` runs the set `nuget` nightly (port 8099) and
  the job `e2e-nuget` the set `nuget-ha` (port 8090). The job loads the clients image the job `client-images` of its run built
  or found in the cache ([The images of a CI leg](#the-images-of-a-ci-leg)) and sets `QUADER_E2E_CLIENTS_IMAGE_BUILD=0`, so the
  set loads it instead of building it again. The fuzz targets of the closing run
  are in [releasing.md](releasing.md#ci) too.
- **Sets that name no test yet.** `nuget-closing` is declared `empty_ok` in [deploy/dev/e2e.sh](../../deploy/dev/e2e.sh) and names `TestNuGetClosing` since phase 4; `nuget-ha` was one too until `TestNuGetHA` landed ([Drain and failover under NuGet load](#drain-and-failover-under-nuget-load)).
  While no `func Test...` in `test/e2e/*_test.go` matches the expression of an `empty_ok` set, the script logs a notice and exits 0 before it looks for a cluster
  ([Q-ARCH-276](../spec/architecture.md#q-arch-276--how-does-an-e2e-set-that-names-no-test-pass-and-when-does-it-fail)). Every other
  set still fails when its expression matches no test, and once a test of the name exists, a run that ran nothing still fails.
- **Not built.** The Windows row (nuget.exe and the SDK on a Windows runner) and Visual Studio (manual). The run against nuget.org of the
  closing run (R-NUGET-027) is not in CI.

## The NuGet tests

`make e2e SET=nuget` runs the acceptance tests of the NuGet format with the real clients (R-NUGET-027; exit criteria E3.1 Linux part,
E3.2, E3.5, E3.6 without the drain part, E3.7). Everything runs in the `scatter` profile, so consecutive requests of one client reach
different web replicas. Verified on the dev cluster (linux/arm64, .NET SDK of `E2E_NUGETCLIENTS_SDK_IMAGE`, nuget.exe 7.9.0 on Mono,
2026-11-02, after the fix wave of phase 4): the set is green, 79 tests and subtests, 226 s of test time (5 min 39 s with the image loads). Not verified: linux/amd64, and the time on the CI runner.
With the v2 cases (2026-12-19): green, 122 tests and subtests, 664 s of test time, the step 11 min 44 s with the images loaded.
`make e2e SET=nuget-closing` adds what stops Valkey ([Q-NUGET-70](../spec/formats/nuget.md#q-nuget-70--which-of-the-remaining-e3-cases-run-on-every-change-and-which-in-the-closing-run)).

| File | Content |
|---|---|
| [nuget_env_test.go](../../test/e2e/nuget_env_test.go) | the fixture (four local repositories, the publisher `e2e-nuget` and its token), `nugetClient` (a scenario in a pod: directory, `NUGET_PACKAGES`, `NUGET_HTTP_CACHE_PATH`, `nuget.config`, consumer project), `nugetPack` and `nugetPackSymbols` (a package with its `.snupkg`) |
| [nuget_upstream_test.go](../../test/e2e/nuget_upstream_test.go) | the control client of the counting test upstream (`nugetStub`, `nugetCounts`, `nugetMode`), `upstreamRepos` (a remote and a virtual repository per test), `nugetPin` (a clients pod to one packages replica), `runTogether` |
| [nuget_local_test.go](../../test/e2e/nuget_local_test.go) | `TestNuGetPush`, `TestNuGetRestore`, `TestNuGetExe`, `TestNuGetUnlistRelistDelete` |
| [nuget_replicas_test.go](../../test/e2e/nuget_replicas_test.go) | `TestNuGetReplicas` (`sameOnEveryReplica`, `documentsOnEveryReplica`: body and ETag of every document on all three replicas, 304 from any), `TestNuGetPushRetry` (E3.6, the dropped answer) |
| [nuget_remote_test.go](../../test/e2e/nuget_remote_test.go) | `TestNuGetRemote`: `dotnet restore` and `nuget install` through a remote of the test upstream, the cache filled once, a stopped upstream |
| [nuget_virtual_test.go](../../test/e2e/nuget_virtual_test.go) | `TestNuGetVirtual`: push through the virtual repository into its deployment target, restores and installs of local and uncached remote packages, search (the local package, and the counting upstream's package through the remote's forwarded search and the virtual repository's merge), the documents on every replica, no deployment target |
| [nuget_collapse_test.go](../../test/e2e/nuget_collapse_test.go) | `TestNuGetCollapse` (E3.2), `coldRestoreOfReference` (shared with the closing run) |
| [nuget_endpoint_test.go](../../test/e2e/nuget_endpoint_test.go) | `TestNuGetEndpoint` (E3.7) |
| [nuget_symbols_test.go](../../test/e2e/nuget_symbols_test.go) | `TestNuGetSymbolsDotnetSymbol`: a library packed with its `.snupkg`, pushed, and its PDB fetched by dotnet-symbol with the token as PAT (the SHA-256 of the build's PDB) and refused without it (R-NUGET-021) |
| [nuget_search_claims_test.go](../../test/e2e/nuget_search_claims_test.go) | `TestNuGetSearchClaimTiming`: R-NUGET-016's claim criterion with Valkey (no replica lists a package of the upstream for a cached forwarded query within 1 s of a claim, plus one second for the poll; no new upstream search); `claimTiming`, shared with `TestNuGetClosing` for the case with Valkey stopped |
| [nuget_v2_test.go](../../test/e2e/nuget_v2_test.go) | `TestNuGetV2PSResourceGet`, `TestNuGetV2PowerShellGet`, `TestNuGetV2Chocolatey`: the v2 feed with its clients ([The v2 cases](#the-v2-cases-powershell-and-chocolatey)) |
| [nuget_project_test.go](../../test/e2e/nuget_project_test.go) | `TestNuGetProjectPartner`: a project service account with `dotnet nuget push` and `dotnet restore` ([The project tests](#the-project-tests)) |
| [nuget_closing_test.go](../../test/e2e/nuget_closing_test.go) | `TestNuGetClosing`: the closing run's additions |
| [nuget_public_test.go](../../test/e2e/nuget_public_test.go) | `TestNuGetClosingPublic`: the closing run's read-only subset against nuget.org; `foreignAddresses` (the address check of R-NUGET-015), `registrationLeaves` (a registration with every page followed) |

- **Repositories** (created idempotently): `nuget-e2e` (private), `nuget-e2e-open` (public artifacts and wiki in the public project `e2e`,
  [visibility_env_test.go](../../test/e2e/visibility_env_test.go) `createPublicRepo`), `nuget-e2e-hard` (`nuget.deleteMode: delete`), `nuget-customers` (the repository the endpoint
  `customers` exposes). IDs are `E2e.Nuget<run>.<Group>`, so a rerun on the same cluster never meets a stored version or a tombstone.
- **Packages** are packed by the pod's SDK from a template ([Q-NUGET-64](../spec/formats/nuget.md#q-nuget-64--where-the-fixture-packages-of-the-e2e-tests-come-from)); the same
  arguments return the same bytes for the whole run, another description makes other bytes of one version. `nugetPackSymbols` adds
  `IncludeSymbols` and the `snupkg` format; `dotnet nuget push` pushes the `.snupkg` that lies next to the `.nupkg` by itself.
- **Credentials** come from a `nuget.config` that is written the way the setup snippets print it (`<clear />`, user name `token`,
  `ClearTextPassword` = `%QUADER_TOKEN%`, which both clients expand from the environment, on Mono too). A scenario never touches the
  user's `NuGet.Config` in `HOME`, which all scenarios of a pod share.
- **The push without credentials** needs an anonymously readable feed, because the client reads the service index first
  ([Q-NUGET-65](../spec/formats/nuget.md#q-nuget-65--how-the-push-criteria-of-r-nuget-012-get-an-anonymously-readable-feed)).
  `nuget-e2e-open` has public artifacts, so `withAnonymousRead` only waits until all three replicas answer an anonymous read; no switch is
  turned and nothing is put back. The repositories of every suite stay private, the default level, unless a test creates them with
  `createRepoAt` ([visibility_env_test.go](../../test/e2e/visibility_env_test.go): it makes the project `e2e` public, so no level is above
  the project's). The rows of T-18 are `TestNPMVisibility_R_AUTHZ_034` and `TestNPMExternalUser_R_AUTHZ_030` (set `npm`),
  `TestNuGetVisibility_R_AUTHZ_034` (set `nuget`), `TestBastion_R_BAS_008_ReadsByInternalAsTheMainInstallationDoes` (set `bastion`),
  `TestExternalUser_R_AUTHZ_030_SeesNothingInternal` (sets `access-long` and `access`) and `TestAnsibleDocsWiki_R_ANS_046` (set `ansible`).
- **A revoked token** is revoked through `DELETE /api/v1/tokens/{id}`, then refused by all three replicas (nine requests, three replicas seen)
  before the client runs; the revocation bound of R-AUTHZ-028 would otherwise make the scenario flaky.

- **What the clients showed** (kept here because a test author meets them again):
  - `dotnet nuget push` sends `PUT <feed>/v3/package/`, with a trailing slash the index does not have ([Q-NUGET-66](../spec/formats/nuget.md#q-nuget-66--the-publish-resources-accept-a-trailing-slash)).
  - `dotnet nuget push` and `nuget push` print the status as `Response status code does not indicate success: 409 (Conflict)`; a
    test matches these words ([clientstatus](../../test/e2e/clientstatus/clientstatus.go)), not the number: an error of MSBuild can
    name the path of its SDK, and the one of SDK 10.0.403 holds a `403`.
  - nuget.exe 7.9 cannot `list` a v3 source (it prints "does not support listing packages" and `No packages found`, exit 0); use
    `nuget search`, which takes the `nuget.config` of the working directory and has no `-ConfigFile`. `install` and `push` take `-ConfigFile`.
  - `dotnet package search --exact-match` shows the newest listed version only; a prerelease needs `--prerelease`.
  - A stored file (the `.nuspec`) carries the strong ETag of its blob; only the rendered documents carry weak ETags (Q-NUGET-9).
  - `dotnet pack` with a description that contains `<` fails on the XML; the template escapes it.
  - nuget.exe restores only a file named `packages.config` or `packages.*.config`; a scenario that needs two puts them in two directories.
  - `dotnet package search --exact-match` reads the registration, not the search service; a test of the search uses the API or no `--exact-match`. The
    table it prints wraps a long ID over two lines; use `--format json` to match an ID.
  - `dotnet add package --version 1.9.0` is the range `>= 1.9.0` and resolves upwards; a test that needs one exact version writes `[1.9.0]`.
  - A push with an answer lost at the edge prints "The response ended prematurely (ResponseEnded)" and is repeated up to three times.
  - A push to a feed whose index lists no publish resource stops in the client; the 403 of the server is reached with a raw request.

### Remote and virtual repositories, E3.2

- **The pair per test** ([Q-NUGET-68](../spec/formats/nuget.md#q-nuget-68--the-repositories-of-the-remote-and-virtual-e2e-tests-a-fresh-pair-per-test-and-a-short-circuit-period-where-the-test-stops-the-upstream)).
  `upstreamRepos(t, purpose, settings)` creates `nuget-<purpose>-<run>-remote` (the URL `https://$QUADER_E2E_NUGETSTUB_HOST/v3/index.json`, the content
  host in `extraHosts`) and `…-all` (members `nuget-e2e` and the remote, deployment target `nuget-e2e`), a read policy for the publisher, and waits until
  every replica reads both. The repositories go with `t.Cleanup`. The circuit of a remote opens after 5 failures for 300 s: the stopped-upstream
  test creates its remote with threshold 3 and 5 s, or the repository would stay refused for five minutes after the upstream is back.
- **What the upstream recorded is the evidence.** `nugetCounts` returns the stub's counters; `Nupkg(id, version)` is the number of `.nupkg` requests,
  `Hosts()` the Host headers it saw (both hosts of the service index must appear), `Searches()` the searches. `TestNuGetRemote` fills a package and its
  dependency once (`Contoso.Core.Extensions` 1.0.0 needs `Contoso.Core.Abstractions` 1.0.0) and shows a second client on another replica causes no further
  `.nupkg` request; nuget.exe installs `Newtonsoft.Json` 13.0.1; with the upstream down (`nugetstub.Mode{Down: "503"}`) a cached package still restores, an
  uncached one fails, and it restores once the upstream is back.
- **E3.2** (`TestNuGetCollapse`). Three client pods are pinned to the three web pods (`nugetPin`: the forwarder of the pod relays to the pod's listener, the
  base URL and the verified certificate stay those of the edge), each gets the files of [perf/nuget/reference](../../perf/nuget/reference) with the
  `nuget.config` of the test, and `dotnet restore Reference.sln --no-cache` runs on all three at once through a fresh virtual repository. All succeed; each
  extracted the same number of packages (at least 100); the upstream served exactly one `.nupkg` request per distinct path. On the dev cluster the three
  restores of 120 packages took 11 s.
- **The documents of a virtual repository** are compared on the three replicas as those of a local one (`documentsOnEveryReplica`). The `.nuspec` of a remote package
  is fetched once before the comparison: the answer that fills the cache is streamed from the upstream and carries neither an `ETag` nor `Accept-Ranges`, the stored
  file's answer does.
- **Search.** The remote forwards the query to the upstream's search resource (R-NUGET-016,
  [search_remote.go](../../internal/formats/nuget/search_remote.go)), and a virtual repository asks its remote members the same way and merges their
  results after the local ones (`searchRemote` in [search_virtual.go](../../internal/formats/nuget/search_virtual.go), Q-NUGET-81). `TestNuGetVirtual` asserts
  that the remote and `nuget-all` list a package of the test upstream. The criterion "forwarded search cached per replica" is `TestNuGetSearchClaimTiming`
  ([nuget_search_claims_test.go](../../test/e2e/nuget_search_claims_test.go)): every replica lists the upstream's package, a claim of the local member then
  removes it on every replica within the bound, and the upstream sees no further search, so each replica filtered the copy it held
  ([finding 10](#findings-of-the-suite)). `dotnet package search --exact-match` does not call the search service: it reads the registration, so it finds
  remote packages and is no evidence for the search.

### The v2 cases (PowerShell and Chocolatey)

[nuget_v2_test.go](../../test/e2e/nuget_v2_test.go) runs the clients of the v2 feed
([R-NUGET-052](../spec/formats/nuget.md#r-nuget-052--the-v2-cases-of-the-end-to-end-set)). Every behaviour of the feed is tested in
unit and integration tests; these cases show only what the clients do with it. Each case reads the setup snippets from
`GET …/client-setup?client=<powershell|chocolatey>&credentials=env` and runs them as the setup screen shows them.

| Case | Client, pod | Repositories | Packages |
|---|---|---|---|
| `TestNuGetV2PSResourceGet` | PSResourceGet 1.2.0 on pwsh 7.6.8, a NuGet clients pod | `upstreamRepos(t, "v2ps", …)` with the remote's URL `https://<stub>/api/v2/` | a module of one function (`psModule`, about 2 KiB), 1.0.0 and 1.1.0; a module the stub publishes (`"module": true`) |
| `TestNuGetV2PowerShellGet` | PowerShellGet 2.2.5, the same pod | `nuget-e2e-open` (read without a credential) | a module as above |
| `TestNuGetV2Chocolatey` | Chocolatey CLI 2.8.0, the pod `quader-e2e-chocolatey` | `upstreamRepos(t, "v2choco", …)` | a tool and its library (`chocoPackage`: a `.nuspec` and a one-line `chocolateyInstall.ps1`, about 1 KiB each), the tool again as 1.1.0 |

- **The Chocolatey pod** ([chocolatey-client.yaml](../../deploy/dev/chocolatey-client.yaml), `chocolatey_client_up` in
  [e2e.sh](../../deploy/dev/e2e.sh)) runs the official image by digest (`E2E_NUGETCLIENTS_CHOCOLATEY_IMAGE` in
  [versions.env](../../tools/versions.env); Renovate moves only the digest). The set `nuget` pulls it through `fetch.sh` (342 MB
  compressed, amd64 only) and loads it into the control-plane node; it is not part of the `nuget` tar of `client-images.sh`, which the
  legs `e2e (ci)`, bastion and vuln load as well. Beside it runs the forwarder `fwd`, as in the NuGet pods, so the base URL is the real one.
- **On arm64** the image runs under emulation and Mono aborts in its JIT; the pod sets `MONO_ENV_OPTIONS=--interpreter` there and nothing
  on amd64.
- **The pod runs as uid 1000** with a read-only root. A case copies `/opt/chocolatey` (18 MB) into its directory and sets
  `ChocolateyInstall` to it, so its sources, packages and configuration are its own.
- **A Chocolatey snippet** is read by `psNativeCommands`: the lines of the PowerShell snippet (backtick continuation, `'…'`, `"…"` with
  `$env:NAME`) become argument lists for `choco`; anything else in a snippet fails the case, so a snippet that changes shape is noticed.

What the clients showed:
- The snippet IDs of the API are `<client>.<section>.<variant>` (`powershell.configure.psresource`, `chocolatey.install.package`).
- `choco` sends a configured source's stored credential to a `--source` that names the same address, so the 401 case runs before
  `choco source add`.
- `choco search` asks `Search()` with `$top=30`, after a `$metadata` that may answer 404.
- `Find-PSResource -Tag` sends `substringof('<tag>', Tags)` in `$filter` and runs one search for modules and one for scripts; the stub's
  `Search()` reads those conditions ([v2.go](../../test/nugetstub/v2.go) `v2HasTags`), or the remote would answer its whole catalogue.

### The dropped answer (E3.6)

`TestNuGetPushRetry` makes the Ingress drop the answer of one push. [dropOneAnswerOf](../../test/e2e/npm_replicas_test.go) puts HAProxy rules into the
`config-backend` annotation of Quader's Ingress (`http-response silent-drop` for the first answer of a `PUT` whose path ends in `/v3/package` or `/v3/package/`
with status 201, counted in a stick table; [Q-NUGET-69](../spec/formats/nuget.md#q-nuget-69--how-the-edge-drops-the-answer-of-a-push-the-ingress-rule-of-the-npm-test-with-a-path-and-a-status)).
The 201 matters: a push first draws the 401 of the credential challenge, and that answer is not the one to lose. The client prints "The response ended
prematurely", repeats the push, and the repeat finds the version stored; `dotnet nuget push` exits 0. The evidence that it was repeated is
`quader_nuget_push_replayed_total`, summed over the `api` and `packages` pods, rising. The edge has two HAProxy pods with a stick table each, so two answers are lost and
the third attempt is the one that succeeds (the client tries three times, R-NUGET-032). The test restores the annotation at its end.

### The customer endpoint (E3.7)

`TestNuGetEndpoint` ([Q-NUGET-71](../spec/formats/nuget.md#q-nuget-71--the-customer-endpoint-test-a-package-id-of-the-run-an-exact-range-for-the-hidden-version-and-what-the-clients-can-and-cannot-show))
pushes four versions of `E2e.Nuget<run>.Sdk` and one of another package to `nuget-customers`, creates the exposure rule (from 2.0, no pre-releases), a service
account `e2e-nuget-cust` with `read` and a token bound to `customers`, waits until all three replicas serve only the exposed versions on their `:8443` listener,
and then checks, through the edge and the host `packages.quader.localhost` (the pods resolve it to their forwarder): the version list, the three registration
hives and the search list exactly 2.0.0 and 2.1.0; the `.nupkg` of 1.9.0 is a 404; the service index has no `PackagePublish` and the index of the default endpoint has;
`PUT <feed>/v3/package` answers 403 `endpoint_read_only`, and `dotnet nuget push` fails in the client. `dotnet restore` of `*` takes 2.1.0; `dotnet add package`
of `[1.9.0]` and of `[9.9.9]` both fail with `NU1102`; nuget.exe restores a `packages.config` with 2.1.0 and fails on one with 1.9.0.

### The closing run

`make e2e SET=nuget-closing` runs `TestNuGetClosing` (it fails, never skips, without `QUADER_E2E_NUGET_CLOSING=1`, which the set exports). With Valkey and the Sentinels
stopped (`withValkeyStopped`, every web pod ready with `valkey` degraded): the documents of a package on all three replicas; 51 iterations of `dotnet nuget push` of a
`.nupkg` with its `.snupkg` through a virtual repository, each followed by `dotnet restore --no-http-cache` of the package, 17 on each of three clients at once
(also once with Valkey running); the cold restore of the reference solution with at most three requests per `.nupkg` (one per replica); twelve concurrent restores
of one uncached package on two replicas cost one or two upstream requests; and R-NUGET-016's claim criterion with Valkey stopped (`claimTiming`: a forwarded answer cached
on every replica, then a claim; no replica lists the package within `cluster.epoch_poll_interval` plus 1 s, plus one second for the poll). The drain part of E3.6 moved
to phase 7 (owner, 2026-11-01); `FLUSHALL` and the Sentinel failover under the NuGet load of R-NUGET-031 go with it. Verified on the dev cluster (2026-11-02, after
the fix wave of phase 4): the set is green with `TestNuGetClosingPublic`, 23 tests and subtests, 7 min 01 s; the claim was in force on every replica after 860 ms.

**The subset against nuget.org** (`TestNuGetClosingPublic` in [nuget_public_test.go](../../test/e2e/nuget_public_test.go),
[Q-NUGET-91](../spec/formats/nuget.md#q-nuget-91--the-run-against-nugetorg-is-a-read-only-subset-of-the-closing-set-with-the-search-first-and-an-id-of-more-than-128-versions)).
It runs in the same set and is read-only. It needs the cluster to reach `api.nuget.org` and the hosts its service index names. The
run creates two repositories and removes them at its end:
- `nuget-public-<run>-remote`, a remote of `https://api.nuget.org/v3/index.json` with no `extraHosts`: the default `*.nuget.org`
  admits the hosts of nuget.org's search and package content;
- `nuget-public-<run>-all`, a virtual repository with `nuget-e2e` and that remote.

The cases run in this order:
1. `dotnet package search Newtonsoft --format json` through the remote, before it has cached anything, lists `Newtonsoft.Json`
   with nuget.org's download count (at least 1,000,000). A search of the remote's cache would list nothing there. Every address
   in the answer of `GET v3/search` is the remote's.
2. nuget.exe installs Newtonsoft.Json 13.0.3 through the remote.
3. `dotnet restore` of Newtonsoft.Json 13.0.3 and Serilog 4.3.0 (602 versions upstream, in pages nuget.org does not inline)
   through the virtual repository.
4. The SemVer 2.0.0 registration of `newtonsoft.json` and of `serilog`, through the remote and through the virtual repository,
   found the way a client finds it (`RegistrationsBaseUrl/3.6.0`), answers 200, and every page listed by address is followed.
   Every address in every document starts with `<base>/api/nuget/<projectKey>/<repoKey>/v3/`, except `projectUrl`, `licenseUrl`, `iconUrl`,
   `advisoryUrl` and the JSON-LD `@context` (`foreignAddresses`,
   [Q-NUGET-92](../spec/formats/nuget.md#q-nuget-92--what-the-address-check-of-the-run-against-nugetorg-counts-as-an-address)).
   Serilog lists more than 128 versions. The test logs how many addresses each document had and how many web links were left
   out.

Run on the dev cluster on 2026-11-02 after the fix wave of phase 4 (`make e2e SET=nuget-closing`): all seven cases pass, 9.7 s.
- The search through the fresh remote lists Newtonsoft.Json with nuget.org's download count; its answer has 1,054 addresses, all
  the remote's, and 60 web links left out.
- nuget.exe installs through the remote; the restore through the virtual repository extracts both packages.
- The registration of `newtonsoft.json` through the remote and through the virtual repository: 86 versions in 2 inlined pages,
  978 addresses, 287 web links left out.
- The registration of `serilog` through both: 602 versions in 10 pages of Quader's own, all listed by address, every address the
  serving repository's.

At e0c2cfa, before the fix wave, three of the cases failed: the search listed nothing (the forwarded search was not built), and
both registrations through the virtual repository answered `502 upstream_failed` (the merge did not inflate nuget.org's gzip-coded
index and refused pages listed by address).

**Not covered here:** the digest check of a cached package against the upstream (R-NUGET-029, P1; not built, so a
`packageHash` mismatch is not tested), the symbol server against nuget.org's (a measurement of R-NUGET-022, run once), the Windows row
and Visual Studio (H-2855 for the symbol server), and the drain and failover part of E3.6 (phase 7).

## The OIDC issuer double

[test/oidcstub](../../test/oidcstub) plays a GitLab instance as an OpenID Connect issuer for the tests of GitLab CI OIDC (M4, WP4.6;
[R-CI-003](../spec/ci-federation.md#r-ci-003--discovery-signing-keys-caching-and-rotation) to
[R-CI-006](../spec/ci-federation.md#r-ci-006--gitlab-job-configuration-contract), R-CI-018, R-CI-021). It signs GitLab-shaped ID
tokens with keys that rotate, serves them over TLS with its own CA, fails on command, and counts what it was asked. It depends on the
standard library only (it must not import `internal/ci`: a test of the validation must not share code with it).

| File | Responsibility |
|---|---|
| [server.go](../../test/oidcstub/server.go) | `Server` (keys, fault set, caching, counters under one mutex), the request path (count, fault gate, document, `Cache-Control`/`ETag`/304), `Start`, `StartSelfSigned`, `StartControl` |
| [keys.go](../../test/oidcstub/keys.go) | `KeyOptions`/`Key`: RSA-2048, RSA-1024, ES256, EdDSA; the JWK with its `kid` (RFC 7638 thumbprint by default), `use`, `key_ops`, `alg` |
| [mint.go](../../test/oidcstub/mint.go) | `DefaultClaims`, `MintOptions`, `Server.Mint`: the token and the malformed variants |
| [fault.go](../../test/oidcstub/fault.go) | `Fault`, `Cache`, `Counts` |
| [control.go](../../test/oidcstub/control.go) | the control API |
| [tls.go](../../test/oidcstub/tls.go) | a throwaway CA and certificate (`NewSelfSigned`, `CAPEM`), a certificate reloaded when its files change |
| [cmd/oidcstub](../../test/oidcstub/cmd/oidcstub) | `serve`: both listeners and the control API in one process |
| [Containerfile](../../test/oidcstub/Containerfile) | the image: a static binary on the release base image (`make oidc-stub-image`) |
| [testdata](../../test/oidcstub/testdata) | what a real GitLab issued, anonymized: one `id-token-<case>.json` per case, `issuer.json` (discovery, key set, caching, the verified signature), `job-token.json` |
| [fixture_test.go](../../test/oidcstub/fixture_test.go) | the double against the fixtures (see [Validating the double against a real GitLab](#validating-the-double-against-a-real-gitlab)) |
| [cmd/record-gitlab](../../test/oidcstub/cmd/record-gitlab) | the recorder of the fixtures (`make oidc-fixtures`): setup, pipelines, job logs, signature check, anonymization |

### What it serves

What GitLab 19.0.1 serves, as recorded in [testdata/issuer.json](../../test/oidcstub/testdata/issuer.json):

- `GET /.well-known/openid-configuration`: GitLab's members and fixed lists. `issuer` is its base URL (`Config.PublicURL`, else the
  address it was started on), `jwks_uri` is `<base>/oauth/discovery/keys` (the path GitLab uses), the `*_endpoint` members are below the
  base, and `id_token_signing_alg_values_supported` lists the algorithms of the published keys (RS256 with the default keys).
  `Cache-Control: max-age=0, private, must-revalidate`, a weak `ETag` and 304 on `If-None-Match`, as GitLab.
- `GET /oauth/discovery/keys`: the key set. `DefaultCache` is GitLab's: `Cache-Control: max-age=86400, public, must-revalidate,
  no-transform=true`, a weak `ETag` over the key set and 304 on `If-None-Match`. `SetCache` changes `MaxAge`; `OnlyMaxAge` drops GitLab's
  other directives, `NoETag` the ETag, and `NoHeader` the `Cache-Control` header.
- Both answer `Content-Type: application/json; charset=utf-8`. Anything else is 404; other methods than GET and HEAD are 405. TLS 1.2 or
  later, HTTP/1.1 only (so a connection can be cut), and a second listener on plain HTTP that exists to be the target of the
  redirect-out-of-TLS fault.

### Keys

The default key set has GitLab's layout: two RSA-2048 keys. The first is the instance's OpenID Connect key, which never signs a CI job's
token; the second is the CI signing key (`ci_jwt_signing_key`), which does. `Mint` signs with the newest, so with the second. A fresh GitLab EE
installation also lists its Cloud Connector keys after the two, and its OpenID Connect key has 4096 bits (`AddKey` with `rsa-4096` for that
shape). `AddKey(KeyOptions)` adds a key and keeps the old ones (`Rotate()` is `AddKey` with the defaults). GitLab itself publishes only its
current CI key: when an administrator replaces it, the old key leaves the set at once, which is `RemoveKey` of the old key followed by
`AddKey`. `RemoveKey(kid)` takes keys out of the JWKS (an empty `kid` removes the keys published without one) but keeps them able to sign, so
a test can still mint a token of a revoked key. `Mint` signs with the newest published key of the algorithm's family; only `KID` or `SignWith`
chooses the RSA-1024 or RSA-4096 key, an unpublished key or an older one.

| `KeyOptions` | Publishes |
|---|---|
| `Type` `rsa-2048` (default), `rsa-4096`, `rsa-1024`, `es256`, `eddsa` | the key family; the RSA-1024 key is for the "at least 2048 bits" rule; an RSA-4096 key takes a second or more to generate |
| `KID`, `NoKID` | the `kid` (default: the key's thumbprint), or none |
| `Use` (default `sig`), `OmitUse` | `use`; `enc` makes a key that must be ignored |
| `KeyOps` | `key_ops`, for example `["sign"]` without `verify`; an empty list publishes `[]` |
| `Alg`, `OmitAlg` | the key's own `alg` (default RS256, ES256, EdDSA), for the case where it differs from the token's |
| `Unpublished` | keeps the key out of the JWKS: it signs, but no verifier can find it |

### Tokens

`DefaultClaims` holds exactly the claims GitLab 19.0.1 issued to a job with environment `production` (action `start`) on a protected tag
([id-token-push-protected-tag-environment.json](../../test/oidcstub/testdata/id-token-push-protected-tag-environment.json)), filled with the
example job of R-CI-006:

- issuer = the double's base URL, `aud` = `https://packages.example.com` (`Config.Audience`);
- project `acme/billing/invoice-api` (`project_id` `"1234"`), namespace `acme/billing` (`"4711"`), the same in `job_project_*` and
  `job_namespace_*`;
- `ref_type` `tag`, `ref` `v1.4.0`, `ref_path` `refs/tags/v1.4.0`, `ref_protected` `"true"`;
- `pipeline_source` and `job_source` `push`, the environment claims;
- `user_id`, `user_login` `jdoe`, `user_email`, `user_access_level` `maintainer`;
- `sha`, `ci_config_ref_uri` (`<host>/acme/billing/invoice-api//.gitlab-ci.yml@refs/tags/v1.4.0`), `ci_config_sha`, `runner_id`,
  `runner_environment`, `project_visibility`;
- `jti` a random UUID per token, `iat` = now, `nbf` = `iat - 5`, `exp` = `iat + 3600` (`DefaultLifetime`: GitLab's `exp` is `iat` plus the job
  timeout, 60 minutes by default).

IDs and booleans are JSON strings, as GitLab writes them; `runner_id` and the NumericDates are numbers. GitLab 19.0.1 sends no
`source_project_*` (GitLab documents them from 19.5); a test of the fork guard adds them with `Claims`. `MintOptions{JobToken: true}`
returns a value in the shape of GitLab's `CI_JOB_TOKEN` (`JobTokenPrefix` `glcbt-` and a JWT signed by a key the JWKS does not list), for
R-CI-004 step 2.

`MintOptions` changes it: `Claims` overrides by name (a `nil` value is a JSON `null`; `aud` may be a string or a list; a fractional `exp` is a
non-integer NumericDate), `Remove` drops claims. For the negative cases of R-CI-004:

| Option | Case |
|---|---|
| `Alg` `RS256`/`RS384`/`RS512`/`PS256`/`ES256`/`EdDSA` | the algorithm (the key family follows) |
| `Alg` `HS256`/`HS384`/`HS512` | the algorithm-confusion token: the HMAC secret is the PEM of the newest RSA public key ([Q-CI-24](../spec/ci-federation.md#q-ci-24--the-secret-of-the-algorithm-confusion-token)), or `HMACSecret` |
| `Alg` `none` | an unsecured JWT (`header.payload.` with an empty signature) |
| `JWE` | a five-part value in the shape of a compact JWE |
| `KID`, `NoKID`, `HeaderKID` | the signing key, no `kid` in the header, a `kid` of your choice (unknown, or 300 characters) |
| `Typ`, `NoTyp` | the header `typ` (default `JWT`), or none |
| `Headers` | extra header members: `jku`, `x5u`, `jwk`, `x5c`, `crit` |
| `Duplicate` | members appended to the payload after the regular ones; a name already present becomes a duplicate member name |
| `InvalidUTF8` | a payload member whose value holds bytes that are not UTF-8 (the signature is valid) |
| `RawPayload` | the payload bytes, for anything else |
| `PadTo` | a token of at least that many bytes (the oversized token), validly signed |
| `ForeignSignature` | signed by a fresh key under the `kid` of a published one |

### Faults and counters

`SetFault(Fault)` replaces the whole fault set (`Fault{}` heals); each field is one case of R-CI-003. `Target` (`discovery` or `jwks`; empty is
both) limits the response faults.

| Field | What the issuer does |
|---|---|
| `Delay` | holds every answer back (a client that times out is still counted); a hold that the client cuts short ends with an aborted connection (`http.ErrAbortHandler`), never with an empty 200 that a closing client could still read |
| `Unreachable` | closes connections before the TLS handshake and cuts kept-alive ones |
| `Status` | answers that status (500) |
| `NotJSON` | 200 with an HTML body that contains `NonJSONMarker`, for "no byte of the body in `last_error`" |
| `OversizeBytes` | a valid JSON document of at least that size |
| `Redirect{Hops, ToHTTP}` | `Hops` 302 answers on https, then the content; with `ToHTTP` the last answer is a redirect to the plain listener |
| `IssuerMismatch` | discovery names another `issuer` |
| `JWKSURI` | discovery names that `jwks_uri` (for example `https://169.254.169.254/keys`: egress denied) |
| `NoJWKSURI` | discovery has no `jwks_uri` member |
| `Algorithms`, `NoCommonAlgorithm` | the offered algorithm list, or only `HS256` (`algorithms_not_offered`) |

`Counts()` (reset with `Reset()`) counts `Discovery` and `JWKS` requests, one per fetch whatever the length of a redirect chain (`Hops` counts the
requests that arrived through a redirect), `NotModified` (304 answers of either endpoint, counted there too), `Plain` (a client that arrived on the plain listener followed a redirect out of TLS),
`Other` and `Refused` (connections cut by `Unreachable`). Minting and the control API are not counted. "Exactly one on-demand fetch" is
`Counts().JWKS == 1`; "no request" is the zero value of `Counts`.

### Use in a Go test

```go
stub, _ := oidcstub.New(oidcstub.Config{})
run, ca, _ := stub.StartSelfSigned()                         // https://127.0.0.1:<port>, its own CA
defer run.Close()
// ca.CAPEM is the ca_bundle_ref of the CI issuer; stub.DiscoveryURL() its discovery_url, stub.Issuer() its issuer

tok, _ := stub.Mint(oidcstub.MintOptions{Claims: map[string]any{"ref": "main", "ref_type": "branch"}})
stub.Rotate()                                                // a new key; the old stays published
tok2, _ := stub.Mint(oidcstub.MintOptions{})                 // signed by the new key: an unknown kid for quader
_ = stub.RemoveKey(oldKID)                                   // revoke
_ = stub.SetFault(oidcstub.Fault{Delay: oidcstub.Duration(4 * time.Second), Target: oidcstub.TargetJWKS})
fetches := stub.Counts().JWKS
```

`Start(addr, tlsConfig, plainAddr)` takes the stack's own certificate instead of a throwaway one. The package's own tests
([stub_test.go](../../test/oidcstub/stub_test.go), [control_test.go](../../test/oidcstub/control_test.go)) verify what it mints with the standard
library against its JWKS, and show each fault doing what it says.

### Control API

For the tests on kind. A second TLS listener (`-control-listen`, 8444; why it is separate:
[Q-CI-23](../spec/ci-federation.md#q-ci-23--where-the-issuer-doubles-control-api-listens)) that needs `Authorization: Bearer <token>`; the token is
read from the environment variable `OIDCSTUB_CONTROL_TOKEN` (or `-control-token-file`), and without one the listener is off. All bodies are JSON;
the requests are never counted and no fault touches them.

| Request | Effect |
|---|---|
| `GET /counts`, `POST /reset[?all=true]` | the counters; reset (with `all`: also heal faults, restore the caching, replace the keys by a fresh default key set) |
| `GET /info` | `issuer`, `discovery_url`, `jwks_url`, `keys` |
| `GET /keys`, `POST /keys` | list; add a key (`KeyOptions` as JSON, `{}` is a default RSA-2048 key: the rotation) |
| `POST /keys/remove` | `{"kid": "..."}`: out of the JWKS; 404 when there is none |
| `POST /mint` | `MintOptions` as JSON in, `{"token": "..."}` out; for example `{"claims":{"jti":null},"remove":["nbf"],"alg":"ES256"}`, or `{"job_token":true}` |
| `GET/POST /fault`, `GET/POST /cache` | the fault set (durations as `"4s"`); `{"max_age":"30s"}` (GitLab's directives and ETag), `{"max_age":"30s","only_max_age":true,"no_etag":true}` |

The control API under load (`TestControlAPICarriesConcurrentMints`: 200 clients, each on a new TLS connection, all answered; it listens with the
defaults of `net/http`, no connection limit, `ReadHeaderTimeout` 10 s, `IdleTimeout` 2 min for kept-alive clients). The tests reach it through a
`kubectl port-forward` to the Service, and that path is what a burst of new connections stresses: every new TLS connection is a new forwarded
stream. So a test that needs many tokens at once does not mint from every job at the same moment: `oidcDouble.mintAll`
([ci_env_test.go](../../test/e2e/ci_env_test.go)) mints them before the measured window, `mintWorkers` (6) at a time over a pooled keep-alive
client, and fails the test if one mint is refused; `TestCIHAPodDelete` uses it, so its window holds Quader's exchanges only.

### In the cluster

[deploy/dev/oidcstub.yaml](../../deploy/dev/oidcstub.yaml): Service `${STUB}` with port 443 (issuer), 8444 (control) and 8080 (plain HTTP,
the target of the redirect-out-of-TLS fault), one replica (keys and counters are in memory), a certificate of the dev CA for
`${STUB}.<ns>.svc`, the control token in Secret `quader-${STUB}` (key `control-token`, generated by the secret operator, handed to the container
as `OIDCSTUB_CONTROL_TOKEN`), TCP probes. The issuer it announces is `https://${STUB}.<ns>.svc` (`-public-url`). `deploy/dev/e2e.sh` (marker
`M4 oidc-stub`) builds the image (`make oidc-stub-image`), loads it, applies the manifest once per double and restarts the Deployment when
`QUADER_E2E_OIDCSTUB=1`: `STUB=oidcstub` always, and `STUB=oidcstub-single` as well when `QUADER_E2E_OIDCSTUB_SINGLE=1` (the second issuer of the
single-use tests, with keys, counters and control token of its own). It exports `QUADER_E2E_OIDCSTUB_HOST` (`oidcstub.<ns>.svc`),
`QUADER_E2E_OIDCSTUB_CONTROL_URL` (`https://oidcstub.<ns>.svc:8444`) and `QUADER_E2E_OIDCSTUB_SINGLE_HOST`. The sets `ci`, `ci-ha`, `access-long`,
`access` and `full` set the switch. Quader trusts the dev CA through `trustedCA` ([values-dev.yaml](../../deploy/dev/values-dev.yaml), R-HA-043, mounted at `/etc/quader/ca/ca.crt`),
and the CI issuer names the same file as its `ca_bundle_ref` (`file:/etc/quader/ca/ca.crt`), as an instance behind a private CA is
registered (R-CI-001, Q-CI-31).

Verified on kind (2026-11-03): the manifest applies and the pod serves; the certificate of the dev CA takes about 15 s to be issued on the first start;
the default egress policy admits the pod address of the double (Quader fetched discovery and keys from it in every run of the sets `ci` and `ci-ha`).

### Validating the double against a real GitLab

The CI tests run against the double only, never against a real GitLab or gitlab.com
([Q-CI-25](../spec/ci-federation.md#q-ci-25--gitlabs-behaviour-is-validated-against-a-real-instance-the-tests-run-against-the-double), owner
2026-11-02). What keeps the double honest is a recording of what a real instance issues. `make oidc-fixtures` makes that recording, and
[fixture_test.go](../../test/oidcstub/fixture_test.go) checks the double against it in every `go test` run.

**Recorded on GitLab 19.0.1-ee on 2026-11-02.** The recording ran on a throwaway installation without a licence (`gitlab/gitlab-ee:19.0.1-ee.0`
in Docker, with a `gitlab-runner` 18.11.3 shell runner). The instance offered for the validation, also 19.0.1-ee but licensed, could not
create a repository at the time (its Gitaly certificate lacks the name the web service dials), so no pipeline could run there. Its discovery
document and key set were fetched by hand: the same members and the same caching headers, but two RSA-2048 keys.

| Case (fixture `id-token-<case>.json`) | Pipeline | What it shows |
|---|---|---|
| `push-protected-branch`, `-aud-array` | push on `main` (protected) | the 33 claims of a job without an environment; `aud` a string, or the array the job listed |
| `push-unprotected-branch` | push on a new branch | `ref_protected` `"false"` |
| `push-protected-tag`, `-environment` | push of a tag protected by `v*` | `ref_type` `tag`, `ref_path` `refs/tags/...`; with an environment the shape of `DefaultClaims` |
| `environment-start`, `-prepare`, `-unprotected` | `main` | `environment`, `environment_action`, `deployment_tier`, `environment_protected` (`"false"` without a licence, even for the protected `production`) |
| `job-timeout` | `main`, `timeout: 15m` | `exp - iat` = 900; everywhere else 3600, the project's default timeout |
| `default-id-tokens` | `main` | a job without `id_tokens` gets those of `default:`; a job with its own gets only its own |
| `merge-request-same-project` | merge request from a branch | `ref` is the source branch, `pipeline_source` and `job_source` `merge_request_event` |
| `merge-request-fork-in-fork` | merge request from the fork, opened by a Reporter of the parent | runs in the fork; every project claim, `job_*` included, names the fork |
| `merge-request-fork-in-parent` | the same merge request, run in the parent by its owner | `project_*`/`namespace_*` name the fork, `job_project_*`/`job_namespace_*` the parent; no `source_project_*` |
| `merge-request-fork-by-parent-member` | merge request from the fork, opened by the parent's owner | GitLab runs it in the parent by itself, with the claims of the previous row |
| `schedule`, `api` | a played schedule, `POST /projects/:id/pipeline` | `pipeline_source` `schedule`, `api` |

In every case: all claims are strings except `aud`, `exp`, `iat`, `nbf` and `runner_id`; `jti` is a UUID; `nbf = iat - 5`; the header is
`{"kid","typ":"JWT","alg":"RS256"}`. No claim names an ancestor group by ID
([H-27](../spec/ci-federation.md#h-27--group-hierarchies-cannot-be-pinned-by-immutable-id)). The other two files hold the instance-wide facts:

- `issuer.json`: the discovery document, GitLab's caching headers, and three keys. Those are the OpenID Connect key (4096 bits), the CI key
  (2048 bits), which signed the token that was checked (RS256, RSASSA-PKCS1-v1_5), and a Cloud Connector key. Every `kid` is the key's RFC 7638
  thumbprint.
- `job-token.json`: `CI_JOB_TOKEN` is `glcbt-` and three dot-separated parts, 758 characters, in every pipeline.

**Re-run it** against an instance on which you are an administrator (with Admin Mode on, the token also needs the scope `admin_mode`) and whose
instance runners take untagged jobs:

```sh
export QUADER_GITLAB_URL=https://gitlab.example.com        # example: the instance's external URL, which is its issuer
export QUADER_GITLAB_TOKEN=...                             # example: a personal access token of an administrator, scope api
export QUADER_GITLAB_CA_FILE=/path/to/internal-ca.pem      # example, only for an instance behind an internal CA
make oidc-fixtures                                        # about 5 minutes; then the double's fixture tests run
git diff test/oidcstub/testdata                           # IDs, times and SHAs change on every run; a changed claim name or type is the finding
```

The recorder ([cmd/record-gitlab](../../test/oidcstub/cmd/record-gitlab)) creates the group `quader-oidc-validation` on the first run and reuses
it afterwards. The group holds the subgroups `billing` and `partner`, the project `billing/invoice-api` with the protected tag rule `v*`, the
environments `production` (protected) and `staging`, an inactive pipeline schedule, and the fork `partner/invoice-api`. It also creates the
user `quader-oidcv-partner`, a Reporter of the parent and a Maintainer of `partner`, whose merge request GitLab cannot move into the parent. It
commits `.gitlab-ci.yml` to `main`, starts one pipeline per case, closes its merge requests and writes the fixtures. The jobs print only the
base64url-decoded header and payload of their ID tokens and the length, prefix and dot count of `CI_JOB_TOKEN`, never a raw token or a
signature. One job, `signature-check`, leaves one ID token as an artifact: its audience is `https://signature-check.invalid` and its job
timeout 10 minutes. The recorder verifies that token in memory against the key set and deletes the artifact. It acts as the partner user
through an impersonation token that it revokes right after. It deletes nothing else.

The fixtures are anonymized before they are written:

- the instance's host becomes `gitlab.example.com`;
- the users' logins, names and e-mail addresses become `jdoe`/`jroe`;
- the `kid` values become placeholders of the same length;
- claim names, JSON types and time relations stay.

The recorder refuses to write a file that still contains the host, its domain or a user's e-mail address.

**What the double is checked against** ([fixture_test.go](../../test/oidcstub/fixture_test.go); the tests carry no requirement ID in their
names, they are no evidence for Quader's requirements):

| Test | Checks |
|---|---|
| `TestDoubleReproducesTheRecordedIDTokens` | for every fixture, `Mint` with the claims the fixture lacks removed gives the same claim names, JSON types and value shapes (decimal and boolean strings, UUID, SHA-1, https URL), the same header members, `alg` and `typ`, the `sub` components, `ref_path` and `ci_config_ref_uri` shapes, `nbf - iat`, and `exp - iat` under the default timeout; `DefaultClaims` has exactly the claims of the release job |
| `TestDoubleServesTheRecordedIssuer` | discovery members, types and fixed lists; `Content-Type`, `Cache-Control`, ETag kind and 304 of both endpoints; the members of the first two keys; the signing key at GitLab's index, with GitLab's size and RS256 |
| `TestDoubleJobTokenHasTheRecordedShape` | the job token's prefix and three parts |
| `TestRecordedIDTokensOfDefaultAreReplaced` | the `default:` replacement stays as recorded |

Known differences, not mirrored: a fresh EE installation's OpenID Connect key has 4096 bits and its Cloud Connector keys follow the CI key
(the double's two default keys are 2048 bits; add an `rsa-4096` key for that shape); the double's `Rotate` keeps the old key, where GitLab
replaces its CI key; the payload of the double's job token is not GitLab's (it is not recorded); the double's `scopes_supported` is the
recorded instance's list, which depends on the instance's features. Not recorded: `environment_protected` `"true"` (needs a licensed instance),
`user_identities` (only when a project turns it on), and GitLab releases after 19.0.1.

<details>
<summary>A throwaway instance on the development machine, as used for the first recording</summary>

```sh
# A CA and a certificate for localhost, 127.0.0.1 and the container name (any tool; openssl shown), in $PWD/ssl.
docker network create quader-oidcv
docker run -d --name quader-oidcv-gl --hostname quader-oidcv-gl --network quader-oidcv -p 127.0.0.1:8929:8929 --shm-size 256m \
  --env-file gitlab.env -v "$PWD/ssl:/etc/gitlab/ssl-local:ro" gitlab/gitlab-ee:19.0.1-ee.0
# gitlab.env: GITLAB_ROOT_PASSWORD=<generated> and GITLAB_OMNIBUS_CONFIG=external_url 'https://localhost:8929';
#   nginx['ssl_certificate'] = '/etc/gitlab/ssl-local/tls.crt'; nginx['ssl_certificate_key'] = '/etc/gitlab/ssl-local/tls.key';
#   letsencrypt['enable'] = false   (about 4 minutes to the sign-in page)
# Create an instance runner (POST /api/v4/user/runners, runner_type instance_type, run_untagged true) and start
# gitlab/gitlab-runner:v18.11.3 on the same network with executor "shell", url https://quader-oidcv-gl:8929 and the CA as tls-ca-file.
QUADER_GITLAB_URL=https://localhost:8929 QUADER_GITLAB_CA_FILE=ssl/ca.crt QUADER_GITLAB_TOKEN=... make oidc-fixtures
```

</details>

## The counting OCI test upstream

[test/ocistub](../../test/ocistub) is the upstream of the OCI tests (T-16, R-OCI-035): a registry, a token realm and a blob CDN on three hosts, with a
generated image set (single-platform images and indexes in Docker and OCI media types, BuildKit attestation manifests, referrers, a repository with
2,500 tags in four pages), the token handshake in an anonymous and a credentialed mode, counters per host, method, path, repository and reference, and
the switches of R-OCI-035 (down, delay, failure status, a tag moved, a manifest or blob whose bytes do not match the digest, the throttling modes of
R-REPO-059 with Docker Hub's answer). It is a Go package for in-process tests, a container and a pod, all the same code, and
answers TLS only. Its files, the set, the switches and the control API are in [oci.md](oci.md#the-counting-stub-registry); the other stubs' rows are in the
sections above.

| What | Where |
|---|---|
| image | `make oci-stub-image` (`OCI_STUB_IMAGE`, default `quader-e2e-ocistub:dev`), built from [test/ocistub/Containerfile](../../test/ocistub/Containerfile) on the release base image |
| manifest | [deploy/dev/ocistub.yaml](../../deploy/dev/ocistub.yaml): Services `ocistub`, `ocistub-auth`, `ocistub-cdn`, one pod, a certificate of the dev CA for the three names, the control token in Secret `quader-ocistub` |
| wiring in `deploy/dev/e2e.sh` | marker `T16 oci-stub`: `QUADER_E2E_OCISTUB=1` (the sets `oci*`) builds the image, loads it into kind, applies the manifest, restarts the pod and exports `QUADER_E2E_OCISTUB_HOST`, `QUADER_E2E_OCISTUB_REALM_HOST` and `QUADER_E2E_OCISTUB_CDN_HOST` (`ocistub.<ns>.svc`, `ocistub-auth.<ns>.svc`, `ocistub-cdn.<ns>.svc`). A remote repository names the registry as its URL and the other two in `extraHosts` (`ociRemoteBody`) |

## The OCI clients

The real clients of the OCI tests ([R-OCI-035](../spec/formats/oci.md#r-oci-035--test-suites), Q-OCI-21): the Docker Engine with the Docker CLI and Buildx, and Podman, both pinned by digest in
[tools/versions.env](../../tools/versions.env) (`E2E_OCICLIENTS_DOCKER_IMAGE`, the `dind` variant of the official image, and `E2E_OCICLIENTS_PODMAN_IMAGE`; Renovate moves tag and digest together,
`make versions-check` runs [check-pins.mjs](../../test/e2e/ociclients/check-pins.mjs)). `TestOCIClients` compares `docker version`, `docker buildx version` and `podman --version` with the tags of
the pins.

Two clients of the set `oci` alone are binaries in images of their own, on `scratch`, never containers:

| Binary | Image | Pin | Its cases in `e2e (oci)` |
|---|---|---|---|
| cosign, `/ko-app/cosign` of the official image, about 136 MB | `quader-e2e-ociclients-cosign:dev` ([Dockerfile.cosign](../../test/e2e/ociclients/Dockerfile.cosign)) | `E2E_OCICLIENTS_COSIGN_IMAGE` | Quader's receipt attestation verified (`TestOCIAttestation_R_SIG_052_…`, [oci_attestation_test.go](../../test/e2e/oci_attestation_test.go)); the pusher's signature in a gated repository (`TestOCIGate_R_SIG_064_…`, [oci_gate_test.go](../../test/e2e/oci_gate_test.go), Q-SIG-211) |
| Docker Model Runner's standalone `dmr`, about 28 MB, built by build.sh from `./cmd/dmr` of the module `github.com/docker/model-runner` (no release carries a binary of v1.2.11) | `quader-e2e-ociclients-dmr:dev` ([Dockerfile.dmr](../../test/e2e/ociclients/Dockerfile.dmr)) | `E2E_OCICLIENTS_DMR_VERSION` and `E2E_OCICLIENTS_DMR_SUM`, the module's Go checksum, which build.sh compares | a Docker model and a ModelPack pushed, pulled and listed (`TestOCI_R_OCI_052_…`, [oci_clients_test.go](../../test/e2e/oci_clients_test.go), formats/oci.md R-OCI-052) |

`oci_tools_node` of deploy/dev/e2e.sh (`OCI_TOOLS=1`, the set `oci` only) copies both to `/opt/quader-e2e-oci-tools` on the
control-plane node before the pods start, the pod mounts that directory (a `hostPath` of [oci-clients.yaml](../../deploy/dev/oci-clients.yaml))
and [entrypoint-docker.sh](../../test/e2e/ociclients/entrypoint-docker.sh) links them as `cosign` and `dmr` in the Docker container. Each case
compares the binary's version with its pin. The sets `oci-closing` and `oci-long` load neither into kind. A second checkout that builds the
images under names of its own sets `QUADER_E2E_OCI_DOCKER_IMAGE`, `QUADER_E2E_OCI_PODMAN_IMAGE`, `QUADER_E2E_OCI_COSIGN_IMAGE` and
`QUADER_E2E_OCI_DMR_IMAGE` (deploy/dev/e2e.sh).

Model Runner's case runs `dmr serve` in the Docker container of one pod, on a port of the run, with the scenario's directory as its home:
Model Runner reads `$HOME/.docker/config.json` and not `DOCKER_CONFIG`, so the configure snippet's `docker login` signs in the pusher
and the daemon alike. The rendered snippets of the client `docker-model` run with `dmr` for `docker model` (the same command tree); the case
stops the daemon by the PID it wrote.

```mermaid
flowchart LR
  subgraph clients["namespace quader-e2e-clients (Pod Security level privileged)"]
    subgraph pod["pod quader-e2e-oci-i (x3), one network namespace"]
      d["container docker<br/>dockerd + CLI + Buildx<br/>fwd on 127.0.0.1:edge port"]
      p["container podman"]
    end
  end
  d -- "https, localhost:edge port" --> h["HAProxy Ingress<br/>round robin per request"]
  p --> d
  h --> r["packages x3 (scatter)"]
  r --> s["ocistub (quader namespace)<br/>registry, realm, CDN"]
  n["control-plane node<br/>containerd + fwd + certs.d"] -- "kubelet pull of the Kubernetes row" --> h
```

| What | Where |
|---|---|
| images | `make oci-clients-image` runs [test/e2e/ociclients/build.sh](../../test/e2e/ociclients/build.sh): the forwarder of the npm clients (`test/e2e/clients/fwd`) for `linux/<arch>`, [Dockerfile.docker](../../test/e2e/ociclients/Dockerfile.docker) on the pinned dind image (`quader-e2e-ociclients-docker:dev`), [Dockerfile.podman](../../test/e2e/ociclients/Dockerfile.podman) on the pinned Podman image (`quader-e2e-ociclients-podman:dev`), [Dockerfile.cosign](../../test/e2e/ociclients/Dockerfile.cosign), the pinned cosign binary alone (`quader-e2e-ociclients-cosign:dev`), and [Dockerfile.dmr](../../test/e2e/ociclients/Dockerfile.dmr), the `dmr` it builds from the pinned module, alone (`quader-e2e-ociclients-dmr:dev`). All four are test images, never pushed; the pins are build arguments without a default, or for `dmr` the module's version and sum |
| pod | [deploy/dev/oci-clients.yaml](../../deploy/dev/oci-clients.yaml): the Namespace `quader-e2e-clients` with Pod Security `privileged` (dockerd and Podman need a privileged container, root and a writable root file system, which the level `restricted` of the namespace `quader` refuses) and the Pod, rendered once per client with `sed` by [deploy/dev/e2e.sh](../../deploy/dev/e2e.sh) (marker T16 oci-clients). The pods run on the control-plane node like the npm and NuGet clients, mount no ServiceAccount token and hold no credential. Their volumes are emptyDirs (`/var/lib/docker`, `/var/lib/containers`, `/work`) |
| trust | the dev CA is a ConfigMap (`quader-e2e-oci-ca`), never in an image. [entrypoint-docker.sh](../../test/e2e/ociclients/entrypoint-docker.sh) puts it into `/etc/docker/certs.d/<host>/ca.crt` for `localhost:<edge port>` and `oci-mirror.quader.localhost:<edge port>` and into the system trust (BuildKit inside dockerd fetches the token of `buildx build --push` with a client that reads the system trust, not `certs.d`); [entrypoint-podman.sh](../../test/e2e/ociclients/entrypoint-podman.sh) puts it into `/etc/containers/certs.d/<host>/ca.crt` |
| address | the forwarder in the Docker container listens on `127.0.0.1:<edge port>` and relays to `haproxy-ingress.ingress-controller.svc.cluster.local:443`; the pod shares one network namespace, so both clients reach it as `localhost:<edge port>`, the host of the setup snippets, and verify the edge's certificate for `localhost`. `ociPin` writes a packages pod's address into the forwarder's target file (`/tmp/target`), which pins a pod to one replica until `ociUnpin` |
| daemon | dockerd starts through the image's own entrypoint with `--host=unix:///var/run/docker.sock` only (without arguments the image opens an unauthenticated TCP listener, which every pod of the cluster could reach). `daemon.json` names `https://oci-mirror.quader.localhost:<edge port>` in `registry-mirrors` (the Docker Engine row) |
| the bound host | the endpoint `ocimirror` of [values-dev.yaml](../../deploy/dev/values-dev.yaml) (port 8444, host `oci-mirror.quader.localhost`, `hostRoots` to the repository `e2e/oci-engine-mirror`, anonymous requests admitted, the certificates `quader-ocimirror-tls` and `quader-ocimirror-edge-tls` in [pki.yaml](../../deploy/dev/pki.yaml)). `lib.sh` sets its `baseUrl` to the edge port the cluster was created with. A binding to a repository that does not exist is no binding (R-EP-006), so the endpoint is inert until `TestOCIEngineMirror` creates the repository |
| node setup | the kubelet pulls the image of the Kubernetes row, and the containerd of a kind node reaches neither the pod's forwarder nor the edge's host port. `oci_node_setup` of e2e.sh copies a forwarder to the control-plane node (`/usr/local/bin/quader-fwd`, `127.0.0.1:<edge port>` to the edge's NodePort on the node's address) and the dev CA with a `hosts.toml` into `/etc/containerd/certs.d/localhost:<edge port>`. [deploy/dev/kind.yaml](../../deploy/dev/kind.yaml) sets `config_path` of the node's containerd (its default configuration has none); a cluster created before that is refused with the command to create it again |

How a command runs: `ociClient` ([oci_env_test.go](../../test/e2e/oci_env_test.go)) is one scenario with one tool in one pod. Everything it writes lives below `/work/<tool>-<scenario>-<run>`; every command gets a
`DOCKER_CONFIG` and a `REGISTRY_AUTH_FILE` of its own below it, so no scenario meets the login of another, and the token as `$QUADER_TOKEN`, the variable of the setup snippets. Test images are
`FROM scratch` plus one file (`ociClient.build`): no client needs a base image from a public registry, and the payload makes the digest the test's own.

What the real clients do that a unit test would not guess:

- **Docker treats `localhost` as a registry that may be plain HTTP.** After a refusal over TLS (a login with a wrong token: `unauthorized`) it tries HTTP and reports that last failure, an `EOF`, so the
  refusal over TLS is read from the daemon's log (`TestOCIClients`).
- **The kind of `docker manifest push` follows its members.** Members that are OCI manifests (what `docker build` writes with the containerd image store of Docker 29) give an OCI image index; Docker
  manifests (`buildx build --output type=image,oci-mediatypes=false`) give a Docker manifest list. The test builds Docker manifests, as R-OCI-014 says.
- **`docker build` of a `FROM scratch` image pushes an image index with an attestation manifest** unless `--provenance=false` is given. The registry stores both as ordinary entries (R-OCI-014).
- **Docker with the containerd image store asks for the referrers of every image it pulls**, also of an image a mirror holds completely, and fails the pull when the answer is an error. With the
  upstream of a mirror down, the referrers were `502`, and so was the tag `sha256-<hex>` of the referrers tag schema that Docker then asks for; both are `404` now (Q-OCI-204, `upstreamFailed` and `referrersTag` in `remote_handlers.go`). A stub that cannot be reached because its Service has no endpoint is
  another case: a kind node drops those connections and each request waits for the connect timeout, once since the retry no longer
  repeats a connect timeout ([Q-REPO-499](../spec/repositories-and-proxy.md#q-repo-499--a-connect-timeout-gets-no-retry-and-a-code-of-its-own)),
  so the test cuts the stub's connections with its own switch instead of scaling it to zero.
- **A client that holds a layer does not pull it again.** The tests that count what the upstream delivered empty the image stores of the clients first (`pruneClients`), so that a second run on the same pods
  counts the same.

## The OCI tests

The e2e tier of [R-OCI-035](../spec/formats/oci.md#r-oci-035--test-suites), T-16 WP11. The suite's own fixture is `ociFx` ([oci_env_test.go](../../test/e2e/oci_env_test.go)): it switches to the profile
`oci`, which is the `scatter` profile (three `packages` replicas, every request to another one, R-OCI-032) with the main installation's side of the set's Bastion
([below](#the-bastion-case-of-the-set-oci); the set exports `QUADER_E2E_SCATTER_PROFILE=oci`), creates `oci-e2e` (authentication required) and `oci-e2e-open` (anonymous `read`), a publisher service account and its
token. A test that needs a remote, a virtual repository or a local repository of its own creates it (`upstreamRepos`: local, remote over the counting OCI test upstream and virtual with the local as
deployment target; deleted with the test), so the cache a test starts with is empty and no tag of an earlier run is in the way (a moved tag is refused without `overwrite`). Image names and tags carry the run.

| Test | Criterion | What it does |
|---|---|---|
| `TestOCIClients` | R-OCI-035 | the pinned versions of dockerd, the CLI, Buildx and Podman; both clients verify the edge's certificate and are refused by the registry for a wrong token |
| `TestOCI_R_OCI_052_ModelRunnerPushesAndPullsAModel` | R-OCI-052, R-OCI-050 | `dmr` of the pin with the setup API's `docker-model` snippets: `docker login`, a Docker model and a ModelPack (`--format cncf`) of the 112-byte GGUF of `internal/formats/oci/testdata/models` pushed to a private repository, both pulled through `dmr serve` and named by `dmr list` |
| `TestOCI_R_OCI_060_HelmPushesAndInstallsAChartThroughAVirtualRepository` | R-OCI-060 | the runner's pinned helm on the host, in a home of its own ([oci_helm_test.go](../../test/e2e/oci_helm_test.go)): `helm registry login` with the token on standard input (helm's OAuth2 password grant), `helm push` of a chart of about 340 bytes at 0.1.0 and, with its `.prov`, at 0.2.0+b.1 through a virtual repository of `upstreamRepos`; both land in the deploy target, the second as the tag `0.2.0_b.1` with its provenance layer; `helm install --dry-run=client --verify` without `--version` takes 0.2.0+b.1 from the virtual repository's tags list and verifies it with the key made for the test |
| `TestOCILocal` | R-OCI-001, R-OCI-004, R-OCI-014, R-OCI-032 | login with both clients; `docker push` and `docker pull` by another pod; `podman push`, `docker pull` and `podman pull` on other pods; a push without a login refused; anonymous pull from `oci-e2e-open` with `docker` and `podman`, anonymous push refused; `docker buildx build --platform linux/amd64,linux/arm64 --push`, `docker pull --platform linux/arm64`, `podman manifest inspect`; `docker manifest create` and `push` (a Docker manifest list); `podman build --manifest` and `podman manifest push --all` (an OCI index) |
| `TestOCIRemote` | R-OCI-021 to R-OCI-023, R-OCI-032 | a pull through a remote of the counting test upstream, its `downloadOnProbe` off so that only the clients fetch ([Q-OCI-361](../spec/formats/oci.md#q-oci-361--the-layers-of-a-pull-are-counted-at-a-remote-without-the-probes-download)): one manifest `GET`, each layer of the platform once, the CDN host sees no credential; the same image pulled by `docker` and `podman` on two other pods costs no upstream request; six concurrent pulls (three pods pinned to the three replicas, `docker` and `podman` each, the upstream holding each blob 1 s) fetch each layer once; a missing tag is not pulled |
| `TestOCIRemoteMirror` | R-OCI-026, R-REPO-050 | a mirror (`includePatterns: ["acme/*"]`, `oci.mirror.tags` `["1.*", "latest"]`, the catalog switch of the upstream) runs a pass on the main worker; the upstream's connections are cut (`down: reset` of the stub); the referrers of a mirrored image answer 404 (Q-OCI-204: found by this row, fixed in the product); `docker` and `podman` pull the mirrored tags, and `acme/a:2.0` cannot be pulled |
| `TestOCIVirtual` | R-OCI-027, R-OCI-028, R-OCI-029 | a virtual repository over a local member (the deployment target) and a remote: a tag the local member has is served from it and the upstream is not asked; a tag only the remote has is pulled through the virtual repository; `podman pull registry.quader.invalid/library/alpine:3`, a registry that does not exist, is served by the mirror `localhost:<port>/e2e/<virtual>` of a `registries.conf` of its own, with the login at `localhost:<port>`; `docker push` through it stores the image in the target; an image built on a base layer the remote's cache holds is pushed without uploading the base (`Layer already exists`); the tags list is the union; a delete answers 405 `UNSUPPORTED` |
| `TestOCIEngineMirror` | R-OCI-029, R-EP-007 | the Docker Engine of the pod, with `registry-mirrors` naming the bound host, pulls `app:1` (Docker Hub's `library/app`) through the repository `oci-engine-mirror`; the upstream records one manifest `GET`; `GET /v2/e2e/oci-engine-mirror/library/app/manifests/1` on the bound host is `404 NAME_UNKNOWN` |
| `TestOCIKubernetes` | R-OCI-004, R-OCI-030 | a pod whose image is in a virtual repository: without an image pull secret the kubelet reports `ErrImagePull` or `ImagePullBackOff`; with the secret that the unchanged snippet `docker.kubernetes.configure` of the setup API creates, the pod runs the image, and its `imageID` carries the digest of the push |
| `TestOCI_R_BAS_051_ThroughABastion` | R-BAS-050 to R-BAS-053, R-BAS-060 | an image of two files of 3 and 5 KiB pushed to `oci-e2e`, pulled through the set's Bastion with the snippets the setup API renders for it (`bastion=partners-oci`): `docker login` and a cold `docker pull` for which the main installation sends each artifact once, a warm `docker pull`, a `podman pull` and a Kubernetes pod with the image pull secret of the snippet, each warm pull without an artifact's bytes from the main installation ([below](#the-bastion-case-of-the-set-oci)) |
| `TestOCISnippets` | R-OCI-030 | the `configure`, the `publish` (`docker.publish`, `docker.publish.buildx`, `podman.publish`) and the `install` snippet the setup API renders for a local repository (`credentials=env`), run unchanged by `sh -c`: login, push, and on a second pod login and pull; the pulled digest is the pushed one |
| `TestOCIMirror_R_REPO_055_APassRunsWhileClientsPull` | R-REPO-055, R-OCI-026 | set `oci`: a pass of an OCI mirror (catalog, `library/*` and 1,000 tags of `bulk/tags`, each manifest held 100 ms) runs in a process of the pool while `docker` and `podman` on three pods pull `library/alpine:3`, `library/busybox:latest` and `library/nginx:1` through the same remote; every pull succeeds, the upstream never holds more than 8 + 3 − 1 + 2 requests open, the pass ends `complete` |
| `TestOCILong_R_REPO_058_DrainOfTheNodeOfAMirrorPass` | R-REPO-058, R-OCI-026 | set `oci-long`: the node of the pool process that runs a pass of 400 tags (each manifest held 300 ms) is drained while `docker` pulls through the remote; the pass ends `complete` in the other process, and at most `concurrency` manifests were served twice |
| `TestOCILong_R_OCI_011_DrainOfThePodThatReceivesAPush` | R-OCI-011, R-HA-052 | set `oci-long`: `docker push` of an image with a 300 MiB layer, the client pod's forwarder pinned to one packages pod; once the session has received 48 MiB the pod's node is drained and the forwarder released to the edge; the push exits 0, the pulled image has the pushed digest, and after the abandoned session is aged past `session_ttl` and a collection run (`POST /api/v1/system/tasks/gc/run`) the bucket holds no multipart upload (`aws s3api list-multipart-uploads`, a Job) |
| `TestOCIClosing` | R-OCI-032 | set `oci-closing`, the closing run (`QUADER_E2E_OCI_CLOSING=1`): with Valkey stopped, `docker push` and `docker pull` through local, remote and virtual repositories, and six concurrent pulls on three replicas that cost at most one upstream request per layer and replica: the three `packages` replicas and the worker of each run of the pulls' probe's background download (R-REPO-065), whose fill joins no other replica's flight without Valkey |
| `TestOCIClosingPublic` | R-OCI-025, R-OCI-026, R-OCI-035 | the read-only subset against Docker Hub: a pull-through remote of `https://registry-1.docker.io/` pulls `library/busybox:latest` anonymously (as `busybox` and `library/busybox`, one cached copy), and a mirror with `tags: ["latest"]` of `library/busybox` stores it. Docker Hub's request count is not observable from outside, and the test does not assert the six manifest `GET` requests of R-OCI-035 |
| `TestOCIClosingModels` | R-OCI-052, R-OCI-047 | the manifests and configs of Docker Hub's `ai/smollm2:latest` (a Docker model) and `:360m` (a ModelPack) through a remote with `downloadOnProbe` off, four anonymous requests of a few KB and no layer; each version reads as a model of its packaging |

### The Bastion case of the set oci

[R-BAS-060](../spec/bastion.md#r-bas-060--tests-of-the-feature-and-what-they-cost)'s client case: the clients the set has already pull an image through a Bastion,
the way the integration replays of `test/integration/bastion` cannot show it (Docker's sign-in through the token service at the Bastion's host, a pod's image pull
secret, the node's containerd). Decisions [Q-BAS-204](../spec/bastion.md#q-bas-204--the-set-oci-runs-in-a-profile-of-its-own-that-carries-the-main-installations-side-of-its-bastion)
to [Q-BAS-207](../spec/bastion.md#q-bas-207--the-case-runs-on-a-push-that-changes-ocis-own-paths-and-in-the-nightly).

| Piece | Where | What it does |
|---|---|---|
| The profile `oci` | `release_values` in [lib.sh](../../deploy/dev/lib.sh), [up.sh](../../deploy/dev/up.sh), [values-bastion.yaml](../../deploy/dev/values-bastion.yaml) | the `scatter` profile with `server.additional_base_urls` the two Service names the Bastion calls and `https://bastion-oci.quader.localhost:<edge port>`; the set's one profile switch (`ociFx`) installs it, so the case adds none |
| The namespace's parts | `bastion.sh infra oci`, [oci-bastion.yaml](../../deploy/dev/oci-bastion.yaml) | the namespace `quader-bastion`, the dev CA and its trust bundle, the Issuer and the edge certificate of `bastion-oci.quader.localhost`, and the signing key `bastion-oci-signing-key` (internal-secrets-operator; the script waits for it); no Valkey, no bucket |
| The release | `bastion.sh install oci`, [bastion-chart-common.yaml](../../deploy/dev/bastion-chart-common.yaml) and [oci-bastion-chart.yaml](../../deploy/dev/oci-bastion-chart.yaml) | `bastion-oci`, registration `partners-oci`, token Secret `bastion-token-oci`: one replica, the volume backend on an emptyDir, no Valkey, no PodDisruptionBudget, no minimum ready time; installed by the case beside the build and push of its image, removed with `helm uninstall` at its end (`QUADER_E2E_BASTION_KEEP=1` keeps it) |
| The Bastion's host | marker `T16 oci-clients` of [e2e.sh](../../deploy/dev/e2e.sh), [oci-clients.yaml](../../deploy/dev/oci-clients.yaml) | the client pods name the host in their host aliases (their forwarder) and trust the dev CA for `<host>:<edge port>`; the control-plane node resolves it to its forwarder (a line of `/etc/hosts`) and trusts the dev CA for it in `/etc/containerd/certs.d` |
| The case | [oci_bastion_test.go](../../test/e2e/oci_bastion_test.go) | the registration and the token through the management API (`registerBastion` of the Bastion harness), the wait for the replica, its contact and the edge, the snippets of `client-setup?bastion=partners-oci`, what the main installation was asked (`mainLog`, by the Bastion pod's address) |

What it asserts, in four subtests on one image (two files of 3 and 5 KiB `FROM scratch`, pushed by `docker` to `oci-e2e`):

| Subtest | What it asserts |
|---|---|
| before the subtests | the replica is ready and has made contact, and `GET /v2/` at the Bastion's host through the edge is the Bastion's own `401` with `Bearer realm="https://bastion-oci.quader.localhost:<edge port>/v2/_token"` and `Docker-Distribution-API-Version`. HAProxy Ingress routes a new Ingress a moment after its pod is ready; a run that did not wait met the edge's default certificate (`docker login` reported `EOF` on its plain-HTTP retry). The snippets of `docker` and `podman` for the Bastion name its image prefix `bastion-oci.quader.localhost:<edge port>/e2e/oci-e2e`, its registry URL, and no publish snippet |
| R-BAS-060 R-BAS-052 cold | `docker.configure.shell` signs in through the Bastion (the version check, the token service with Basic), `docker.install` pulls; the client holds the digest of the push; the main installation sent each artifact (a blob or a manifest by digest) once, at least three |
| R-BAS-060 R-BAS-053 warm | after `docker system prune`, `docker.install` again: no artifact answered `200`, `206` or with bytes by the main installation and no request about an artifact at all (`noArtifactRequest`: Docker's first read with its new registry token is the tag, whose request's marking gives the package answer that serves the manifests and the blobs from the cache, R-BAS-085, Q-BAS-271, Q-BAS-544); the Bastion refused no caller about an artifact with the artifact's bytes (`refusalsCarryNoArtifact`, from the Bastion's request log), and `quader_bastion_bytes_served_total{source="cache"}` rose by at least the bytes of the blobs the cold pull filled. The case waits before the cold pull 16 s after the push or the Bastion's readiness, whichever is later (`ociFeedQuiet`): a feed entry the replica received less than the skew margin of R-BAS-020 before an entry was validated (the push's claim, which a starting replica reads from the feed's lookback when it starts) makes that entry stale |
| R-BAS-060 podman | `podman.configure.shell` and `podman.install`: the digest of the push, no artifact's bytes from the main installation, no request about an artifact, no refusal with an artifact's bytes |
| R-BAS-060 Kubernetes | the unchanged snippet `docker.configure.kubernetes` creates the image pull secret for the Bastion's prefix; a pod on the control-plane node names the image on the Bastion's host; the kubelet's event `Pulled`, the node's containerd holds the digest of the push (`crictl inspecti`), no artifact's bytes from the main installation, and no request about an artifact beyond its new credentials' first reads (`firstReadsOnly`, Q-BAS-544): each of containerd's resolvers tries without a credential, is refused and takes a registry token, which is a credential of its own, so per token at most one conditional request answered `304` and one refusal of the anonymous attempt; every refusal of the main installation is a refusal of the Bastion for the same path, none with an artifact's bytes (`refusalsCarryNoArtifact`, from both request logs). The image holds no program, so the container does not start, which is not the case's question (Q-BAS-206) |

**Measured** (local kind cluster `bas-d`, Docker Desktop on an arm64 workstation with 20 CPUs, 2026-11-22, `QUADER_E2E_RUN='^TestOCI_R_BAS_051_ThroughABastion$'`, the
seconds after the set's fixture): two runs in a row took 16.7 s and 16.4 s (the release ready, its image built and pushed beside it, after 5.6 s and 5.5 s;
the cold pull 2.5 s and 2.6 s, the warm pull 2.8 s and 2.4 s, Podman 2.5 s, the kubelet 3.2 s); the whole test with the fixture, whose profile switch the set makes anyway,
33.4 s and 34.1 s. In a run of the whole set, where an earlier test had built the fixture, the test took 16.7 s. The main installation answered the warm `docker pull` 12 requests (7 of them the artifacts' conditional requests, `304`), the `podman pull` 8 (4) and
the kubelet's pull 15 (5). The planner's estimate was about 100 s, 60 of them the release; the release is ready in about 5 s because the image is on the nodes already,
the emptyDir needs no claim and nothing waits for a minimum ready time. With the answers per package and the wait for the feed (Q-BAS-271,
local kind cluster `baspkg4`, 2026-11-23, a release that existed from an earlier run and was restarted): the case took 54.4 s, the release
ready after 17.9 s, the wait 15.9 s, the cold pull 7.5 s on a loaded host; the warm `docker pull` cost the main installation 5 requests and
none about an artifact, the `podman pull` 4, the kubelet's pull 6. In CI the release is new and ready after about 6 s, so the wait adds about
16 s to the case. Since Q-BAS-544 (a worktree's kind cluster, 2026-12-03, two runs): the case took 41.6 s and 34.6 s; the kubelet's pull cost
the main installation 9 requests, three registry tokens among them, and about an artifact one conditional request answered `304` and one
refused anonymous read, both of the manifest by digest. Reading the Bastion's request log too left the subtests at 2.6 to 3.5 s, as long as in CI before.

**What the leg gains:** the seconds above, about 17, and since 2026-11-23 about 16 more for the wait for the feed, in `e2e (oci)` alone, on a push that changes OCI's own paths and in the nightly job `format-oci`; the profile
switch, the client pods and the node's setup are the set's own and grow by nothing measurable. No other leg gains anything: the sets `bastion` and `bastion-long` load
no further client and install no further Bastion, and the sets `deb`, `ansible`, `npm` and `nuget` hold no Bastion case. With 25 formats it stays one case, unless
another format's client meets a Bastion differently from the replays (R-BAS-060).

**Not covered by the case:**

- Debian through a Bastion on kind. The apt leg holds no Bastion release, and APT meets a Bastion with nothing the replay `TestR_BAS_055_DebianThroughABastion` does not
  show (signed files passed unchanged, by-hash files, `If-Modified-Since`; no token flow, no node runtime); APT 3.0.4 and 2.8.3 were measured once through a Bastion
  ([bastion.md](bastion.md#the-real-clients-through-a-bastion)). A case there would add a second leg that installs a Bastion and a second profile.
- The bucket backend, Valkey and several replicas for images: the wait for another replica's fill and a second caller following a running fill are unit tests
  (R-BAS-054); routing by path is the set `bastion`'s.
- A pod that runs an image pulled through a Bastion, and the Docker Engine mirror through a Bastion (the bound host, R-BAS-057, an integration test).
- The audit of the downloads a Bastion served from its cache for an image (R-BAS-059, an integration test).

### Running it

```shell
make image VERSION=dev && make dev-up            # a cluster created before deploy/dev/kind.yaml set config_path of containerd: deploy/dev/down.sh, then make dev-up
make e2e SET=oci-clients     # build the clients images, start the three pods, run TestOCIClients (the pods stay up)
make e2e SET=oci             # every TestOCI... but the closing and long names; the counting OCI test upstream and three client pods (CI: job e2e-oci of Test and Release, when the push changes OCI's own paths; nightly job format-oci)
make e2e SET=oci-closing     # TestOCIClosing, TestOCIClosingPublic and TestOCIClosingModels (CI: job e2e-oci of a closing=true dispatch)
make e2e SET=oci-long        # TestOCILong... (CI: job e2e-oci of the nightly workflow)
make e2e SET=oci-clients-down  # remove the pods and their namespace
make oci-clients-image       # only build the two images into the local Docker
```

`QUADER_E2E_OCI_CLIENTS_PODS` (default 3), `QUADER_E2E_OCI_CLIENTS_TARGET` and `QUADER_E2E_CLIENTS_IMAGE_BUILD=0` act as for the npm clients; `QUADER_E2E_REUSE_CLIENTS=1` keeps pods that already run.

### Measured on the dev cluster

On a laptop (Apple silicon, 20 cores, kind with one control-plane and three worker nodes, `linux/arm64` clients): `make e2e SET=oci` ran 40 tests and subtests in about 100 s of `go test` once the pods and the
test upstream were up (starting the three client pods and the stub takes about 3 minutes with the images built; the first `docker pull` of a run is the slowest); `oci-long` took 551 s (the 300 MiB push, the drain of
the node, the wait for the pod to be replaced and the collection run with the multipart check); the OCI pass beside six clients (the test `TestOCIMirror_R_REPO_055_APassRunsWhileClientsPull`) 165 s and its drain (`TestOCILong_R_REPO_058_DrainOfTheNodeOfAMirrorPass`) 213 s. The host's numbers, not the CI runners':
the amd64 images were not run.

### Not covered by the OCI tests

- The six manifest `GET` requests at Docker Hub of the closing run are not asserted (`TestOCIClosingPublic`). Counted once from the upstream request log of the packages and worker pods (`registry-1.docker.io/v2/library/busybox/manifests/...`, answered 200): 4 for the pull-through remote and the mirror of one platform together.
- The OCI distribution conformance suite and the protocol criteria that need no client are the integration tier (`test/integration/oci*`, `make oci-conformance`).
- No client of another version than the pins: `docker` 29 and `podman` 5 are the two rows.
- No browser journey walks the OCI package screens (R-OCI-031): what it would show is held by the component tests, the renders and the integration tier ([web-ui.md](web-ui.md), the OCI paragraph of the package screens).

## The counting Debian test upstream in the cluster

[test/debstub](../../test/debstub) is the upstream of the Debian tests (T-17, R-DEB-035): a deterministic APT archive that counts every request and fails on command. Its files, the suites, the keys, the switches and the control API are in [deb.md](deb.md#testdebstub-the-counting-stub-archive); this section is how the e2e harness runs it.

| What | Where |
|---|---|
| image | `make deb-stub-image` (`DEB_STUB_IMAGE`, default `quader-e2e-debstub:dev`), built from [test/debstub/Containerfile](../../test/debstub/Containerfile) on the release base image |
| manifest | [deploy/dev/debstub.yaml](../../deploy/dev/debstub.yaml): Service `debstub` on 443, one pod on the control-plane node, a certificate of the dev CA for `debstub.<ns>.svc`, the control token in Secret `quader-debstub` |
| wiring in `deploy/dev/e2e.sh` | marker `T17 deb-stub`: `QUADER_E2E_DEBSTUB=1` (the set `deb`) builds the image, loads it into kind, applies the manifest, restarts the pod and exports `QUADER_E2E_DEBSTUB_HOST` (`debstub.<ns>.svc`). A remote repository names `https://<host>/debian/` (or `/flatroot/`) as its URL and the stub's key `a`, read from the control API (`GET /-/stub/keyring?names=a`), as `deb.upstreamKeys` (`debFixture.remoteRepo`) |

## The APT clients

The real clients of the Debian tests ([R-DEB-035](../spec/formats/debian.md#r-deb-035--test-suites), Q-DEB-27): the APT of Debian 13, Debian 12, Ubuntu 24.04 and Ubuntu 22.04, each in a pod of its own, each with the verifier of its release. Each image is pinned by the digest of its multi-architecture index in [tools/versions.env](../../tools/versions.env), so that the arm64 laptop and the amd64 runner run the same release.

| Pin | Image | APT | Verifier |
|---|---|---|---|
| `E2E_APTCLIENTS_DEBIAN13_IMAGE` | `docker.io/library/debian:13` | 3.0 | `sqv` |
| `E2E_APTCLIENTS_DEBIAN12_IMAGE` | `docker.io/library/debian:12` | 2.6 | `gpgv` 2.2 |
| `E2E_APTCLIENTS_UBUNTU2404_IMAGE` | `docker.io/library/ubuntu:24.04` | 2.8 | `gpgv` 2.4 |
| `E2E_APTCLIENTS_UBUNTU2204_IMAGE` | `docker.io/library/ubuntu:22.04` | 2.4 | `gpgv` 2.2 |

The tag of a pin is the release the client stands for and never moves: [renovate.json](../../renovate.json) takes the digest only, `make versions-check` runs [check-pins.mjs](../../test/e2e/aptclients/check-pins.mjs), and `TestAPTClients` compares `/etc/os-release`, `apt --version` and the verifier with the pin.

```mermaid
flowchart LR
  subgraph clients["namespace quader-e2e-apt (Pod Security level baseline)"]
    subgraph pod["pod quader-e2e-apt-debian13 (and debian12, ubuntu2404, ubuntu2204)"]
      a["apt, apt-get, curl, sqv or gpgv<br/>fwd on 127.0.0.1:edge port"]
    end
  end
  a -- "https, localhost:edge port" --> h["HAProxy Ingress<br/>round robin per request"]
  h --> r["packages x3 (scatter)"]
  r --> s["debstub (quader namespace)"]
  w["worker x2<br/>deb-index builds"] --- r
```

| What | Where |
|---|---|
| images | `make apt-clients-image` runs [test/e2e/aptclients/build.sh](../../test/e2e/aptclients/build.sh): the forwarder of the npm clients (`test/e2e/clients/fwd`) for `linux/<arch>`, then the one [Dockerfile](../../test/e2e/aptclients/Dockerfile) on each pinned base image (`quader-e2e-aptclients-<debian13\|debian12\|ubuntu2404\|ubuntu2204>:dev`). Test images, never pushed; the base is a build argument without a default |
| what the image adds | `curl` (the upload of the publish snippet and the key fetch of the configure snippet), a `sudo` that runs its arguments (the snippets write below `/etc/apt` with `sudo` and the pod is root), the forwarder, and an [entrypoint](../../test/e2e/aptclients/entrypoint.sh) that removes the image's own sources (the client talks to Quader only) and writes `Acquire::https::CAInfo` and the `cacert` of curl. `apt` and the verifiers are put on hold before curl is installed, so a dependency of curl that would upgrade them fails the build; curl itself is the image's archive version (Q-DEB-105) |
| pods | [deploy/dev/apt-clients.yaml](../../deploy/dev/apt-clients.yaml), rendered once per image with `sed` by [deploy/dev/e2e.sh](../../deploy/dev/e2e.sh) (marker `T17 apt-clients`): pods `quader-e2e-apt-<image>` in the namespace `quader-e2e-apt` (Pod Security `baseline`: root, but no privileged container, no host path and no added capability; Q-DEB-106), on the control-plane node like the other client pods, no ServiceAccount token, no credential. The dev CA is the ConfigMap `quader-e2e-apt-ca`, never in an image |
| address | the forwarder listens on `127.0.0.1:<edge port>` and relays to `haproxy-ingress.ingress-controller.svc.cluster.local:443`, so a source `https://localhost:<edge port>/api/deb/<project>/<repository>/`, the address of the setup snippets, works unchanged and APT verifies the edge's certificate for `localhost` |

How a command runs: `aptTry` ([deb_clients_test.go](../../test/e2e/deb_clients_test.go)) is `kubectl exec` of `sh -c` in the pod; `aptClient` ([deb_env_test.go](../../test/e2e/deb_env_test.go)) is one scenario in one pod. It starts from a pod without the files of an earlier scenario (the snippets' source, key and credential files, the lists, the test packages) and removes them again at its end, and it passes the publisher's token as `$QUADER_TOKEN`, the variable of the setup snippets. The scenario runs the `apt.configure.shell` snippet the setup API renders for the repository, unchanged; `apt-get update --error-on=any` is the only form of update, so a warning fails the row; nothing sets `trusted=yes`.

What the real clients do that a unit test would not guess:

- **Ubuntu 24.04 ships APT 2.8**, not the 2.7 the format's client list names ([setup_local.go](../../internal/formats/deb/setup_local.go) lists the series 2.4, 2.6, 2.7 and 3.0); the list is display data and the pin decides what the test runs.
- **A flat root is not a snippet.** The configure snippet writes `Suites: stable`; the flat root `deb <repo URL> ./` has no components, so the test keeps the snippet's key and credential and replaces the source file with `Suites: ./` (without the trailing slash of the address, so that APT asks for `<repo URL>/./InRelease`).
- **The lists are cleared between the cells of the rotation table.** APT keeps lists it fetched, and a source that two keyrings read would report the second cell from the first one's lists.

## The Debian tests

The e2e tier of [R-DEB-035](../spec/formats/debian.md#r-deb-035--test-suites), T-17 WP10. The suite's fixture is `debFx` ([deb_env_test.go](../../test/e2e/deb_env_test.go)): it switches to the `scatter` profile (three `packages` replicas, every request to another one; the main worker has two replicas, which claim the `index` queue), creates the publisher `e2e-deb` and one policy for every repository named `deb-*` (`read`, `deploy`, `delete`; the anonymous read of `deb-open-*`). A test creates the repositories it needs (`localRepo`, `remoteRepo`; each is deleted with the test and waited for on all three replicas), so the cache a test starts with is empty and no version of an earlier run is in the way: package names carry the run, because the bytes of a stored version are immutable. Test packages are generated by `debgen` with the architecture `all`, so that one file is listed for the arm64 laptop and the amd64 runner alike.

| Test | Criterion | What it does |
|---|---|---|
| `TestAPTClients` | R-DEB-035 | the pinned release, APT series and verifier of each image; the edge's certificate is verified with the dev CA |
| `TestDebLocal` | R-DEB-035, R-DEB-006, R-DEB-011, R-DEB-016, R-DEB-018 | per image: a package is uploaded with `curl` from the pod, the index state read waits for its `changeSeq`, the configure snippet runs, `apt-get update --error-on=any` and `apt-get install` install it and the installed script prints its line; the credential file has the mode 600 and the source is verified; a keyring that holds the key of another repository must fail with a signature failure, and the repository's key accepts again; on Debian 13, a repository with `compression: ["xz"]` is read by `Packages.xz` by hash and never by `Packages.gz`; an anonymous request for the key of a repository that requires authentication is 401 |
| `TestDebAnonymous` | R-DEB-035, R-DEB-004 | a repository that grants `read` to anonymous: the configure snippet writes no credential file, and update and install work on all four images |
| `TestDebRemote` | R-DEB-035, R-DEB-019, R-DEB-021, R-DEB-022 | a pull-through remote over the stub with the key `a`: all four images update and install `quader-hello` (and its dependency `libquader1`); the three images after the first cost the stub no request |
| `TestDebFlatRoot` | R-DEB-003, R-DEB-035 | Ubuntu 24.04 installs `quader-flat` from the flat root `deb <repo URL> ./` of a remote whose URL is the stub's `/flatroot/`; the stub counted `GET /flatroot/InRelease`, the canonical path of the directory, which the remote asked for after APT asked it for `/./InRelease` |
| `TestDebRotation` | R-DEB-017, R-DEB-016, R-DEB-035 | the table of R-DEB-017 on Debian 13 (`sqv`), Ubuntu 24.04 (`gpgv` 2.4) and Ubuntu 22.04 (`gpgv` 2.2): before the next key, while both keys sign and after the promotion, a keyring of the old key only, of both keys and of the new key only updates or fails as the table says; the suite is signed by one, then two, then one key (the `signedBy` of the index state). On Debian 13 once more with an imported next key created an hour ago whose only self-signature is 30 s old (Q-DEB-40): the build waits for the rule of R-DEB-016 and the client that holds only the new key verifies |
| `TestDebMirror` | R-DEB-024, R-REPO-050, R-REPO-051 | `debian-mirror`: a mirror of the suite `stable` (components `main`, the architecture of the clients, `includePatterns: ["quader-*", "libquader1"]`) runs a pass on a worker; the stub's connections are cut (`down: reset`); all four images update and install `quader-hello` from the mirror alone |
| `TestDebVirtual` | R-DEB-025, R-DEB-027, R-REPO-023 | `apt`: a virtual repository over a local member (the deployment target) and a verified remote member over the stub; the test waits until the merged `Packages.gz` lists a package of each (the bound is `deb.virtual_index_interval` + 60 s), then all four images install the local package and `quader-hello` (with its dependency) through it; the claim row: `quader-tools` 0.1, first uploaded to the local member, is installed instead of the remote's higher version, and the merged index lists the name once, from `members/<local>/` |
| `TestDebClosing` | R-DEB-031 | set `deb-closing`, the closing run (`QUADER_E2E_DEB_CLOSING=1`): with Valkey stopped (`withValkeyStopped`, the serving pods report degraded), on each of the four images an upload to a local repository, `apt-get update --error-on=any` and `apt-get install` of it, an install of `quader-hello` through a pull-through remote, and an install of a local and a remote package through a virtual repository (built before Valkey stopped) |
| `TestDebClosingPublic` | R-DEB-019, R-DEB-020, R-DEB-035 | the read-only check against the Debian archive: the key `https://ftp-master.debian.org/keys/archive-key-13.asc` is fetched and refused unless its one certificate has the fingerprint pinned in the test (`04B54C3CDCA79751B16BC6B5225629DF75B188BD`); a pull-through remote of `https://deb.debian.org/debian/` with that key, `debian:13` with the source `Suites: trixie` runs `apt-get update --error-on=any` and `apt-get install hello` anonymously, `hello` prints its line, and the remote sent at most 30 requests (`quader_remote_upstream_requests_total` of the repository, summed over the serving pods; the archive's own count is not observable from outside) |

The stub keeps its architecture `all` packages in `binary-all` only, as the real archive does besides listing them in every architecture index; a virtual repository's `Release` lists no `all` architecture and APT finds the `all` files in the architecture indexes (R-DEB-011), so the virtual rows install packages of the client's architecture (`quader-hello`) and the local member's `all` files, which the local class lists under every architecture. A remote member whose upstream lists `all` packages in `binary-all` only would not show them through a virtual repository; the Debian and Ubuntu archives list them in both.

The rotation table runs one client per cell in turn, not three pods: a cell replaces the keyring file of the one client and clears its lists, which is what a client container with that keyring would see (Q-DEB-107). The time rules of Q-DEB-30 are not in this set: one cluster shares one clock, and the integration asserts of R-DEB-010 and R-DEB-016 prove them.

### Running it

```shell
make image VERSION=dev && make dev-up
make e2e SET=apt-clients      # build the four client images, start the pods, run TestAPTClients (the pods stay up)
make e2e SET=deb              # every TestDeb... and TestAPTClients; the counting Debian test upstream and four client pods (CI: job e2e-deb of Test and Release, when the push changes Debian's own paths; nightly job format-deb)
make e2e SET=deb-closing      # TestDebClosing...: the additions of the closing run, Valkey stopped and the read-only check against deb.debian.org (CI: job e2e-deb of a closing=true dispatch; needs internet access)
make e2e SET=apt-clients-down # remove the pods and their namespace
make apt-clients-image        # only build the four images into the local Docker
```

`QUADER_E2E_APT_CLIENTS_TARGET` and `QUADER_E2E_CLIENTS_IMAGE_BUILD=0` act as for the other client pods (`named_clients_up apt` of `e2e.sh`); `QUADER_E2E_REUSE_CLIENTS=1` keeps pods that already run.

### Not covered by the Debian tests

- A real APT client reads a Debian repository only in this set: the integration areas run none since 2026-12-09. A change of shared code that breaks APT is found by the leg `deb` when the push also changes Debian's own paths, else by the nightly's `format-deb`, by the owner's rule of 2026-11-20 ([CLAUDE.md](../../CLAUDE.md), "A format's e2e leg runs … only when that format's own code changed").
- There is no set `deb-long` (the delay bound under load, the drain of the worker that runs a build of a virtual repository): what it was to show is held at cheaper tiers ([deb.md](deb.md#what-is-built-and-what-is-not)). The Debian pass beside clients in the set `deb` and the drain during a Debian pass in a nightly HA set are not built: they need the APT client pods and the Debian test upstream with the worker pool of the mirror and a throttled stub for the drain, which is a long build of its own.
- The images run the host's architecture; the rows were run on arm64 (`linux/arm64` images), the amd64 images were not run.

## The test advisory source

[test/osvstub](../../test/osvstub) is the advisory source of the vulnerability-scanning tests
([R-VULN-029](../spec/vulnerability-scanning.md#r-vuln-029--acceptance-suite)). It stands in for osv.dev's bucket and for the
CISA catalog: the sync of [R-VULN-004](../spec/vulnerability-scanning.md#r-vuln-004--online-synchronization) and the import of
R-VULN-005 read the fixture from it, and the tests read what Quader requested from its request log. Like the other doubles it is a Go
package (`New(cfg) *Stub`, an `http.Handler`, so `httptest.NewTLSServer(osvstub.New(cfg))` works), a container
([cmd/osvstub](../../test/osvstub/cmd/osvstub), [Containerfile](../../test/osvstub/Containerfile)) and a pod of the dev cluster, all
the same code; it reaches no network, and `Stub.Start` and the container answer TLS only.

| File | Responsibility |
|---|---|
| [stub.go](../../test/osvstub/stub.go) | `Config`, `Stub`: the dataset under one mutex (records per ecosystem, the catalog, toggles, faults), `Upsert`, `UpsertAt`, `UpsertAdvisory`, `Withdraw`, `Remove`, `Toggle`, `SetFiller`, `AddKEV`, `RemoveKEV`, `SetFault`, `ResetAll`, `Archive`, `ChangeFile`, `IDs`, `Record`, `Info`; the archive and the change file are rebuilt when records changed |
| [eol.go](../../test/osvstub/eol.go) | The runtimes' end-of-life data at `EOLPath` (`/api/v1/products/full`, R-VULN-056): `DefaultEOL` (the kept products, a few lines each, Node.js 14 and ansible-core 2.9 and 2.10 long ended, and `go`, which nobody keeps; 3 KB), `SetEOL`, `EOLBody` for a mirror test |
| [fixture.go](../../test/osvstub/fixture.go) | `DefaultFixture`: the synthetic records, the toggle groups, the catalog; the constants with the names, ids and versions the tests use |
| [advisory.go](../../test/osvstub/advisory.go) | `Advisory`, the builder of an OSV record, and the range events |
| [serve.go](../../test/osvstub/serve.go) | the request path: resolve the object, apply the faults, headers (`ETag`, `x-goog-hash`, `Cache-Control`), then `http.ServeContent` for `304`, `206`, `416` and `HEAD` |
| [fault.go](../../test/osvstub/fault.go) | `Fault` and its scope |
| [counts.go](../../test/osvstub/counts.go) | the request log and `Counts` |
| [control.go](../../test/osvstub/control.go) | the control API below `/-/stub/` |
| [real.go](../../test/osvstub/real.go) | the frozen real records ([testdata/real](../../test/osvstub/testdata/real/README.md)), embedded |
| [reference.go](../../test/osvstub/reference.go) | the recorded public answers and the OSV records of R-VULN-017's reference comparison ([testdata/reference](../../test/osvstub/testdata/reference/README.md)), embedded; the toggle `reference` |
| [tls.go](../../test/osvstub/tls.go) | `Start` (TLS or nothing), a throwaway CA, a certificate reloaded when its files change |
| [cmd/osvfreeze](../../test/osvstub/cmd/osvfreeze) | fetches the real records again (`make osv-real-refresh`) |
| [cmd/osvreference](../../test/osvstub/cmd/osvreference) | posts the reference bodies to the public registry and fetches the records of the answers again (`make osv-reference-refresh`) |

### What it serves

| Path | Answer |
|---|---|
| `/ecosystems.txt` | `npm`, `NuGet`, one per line |
| `/<ecosystem>/all.zip` | one entry per record, `<id>.json` (a record whose id is no safe file name, `../x`, is stored as `invalid-id-<hash>.json`, so the validation refuses the record and the unpacking does not refuse the archive); deterministic bytes for one dataset |
| `/<ecosystem>/modified_id.csv` | `<modified>,<id>` per record, newest first, `modified` as `2026-11-01T00:00:00.000000Z` |
| `/<ecosystem>/<id>.json` | the record |
| `/sites/default/files/feeds/known_exploited_vulnerabilities.json` | the catalog: `title`, `catalogVersion`, `dateReleased`, `count`, `vulnerabilities[]` with `cveID`, `vendorProject`, `product`, `vulnerabilityName`, `dateAdded`, `shortDescription`, `requiredAction`, `dueDate`, `knownRansomwareCampaignUse`, `notes`, `cwes` |

Every bucket object carries `ETag` (the quoted MD5 of the body), `Last-Modified`, `Accept-Ranges: bytes`, `Cache-Control: public, max-age=3600` and
**two** `x-goog-hash` lines (`crc32c=…` and `md5=<base64>`), as the bucket sends them; a client that reads only the first line never sees the
digest. `If-None-Match` (a list, `*` and weak forms) and `If-Modified-Since` answer `304`; `Range: bytes=a-b`, `a-` and `-n` answer `206` with
`Content-Range` and `416` past the end. The catalog has `ETag` and `Last-Modified` too, and no `x-goog-hash`. The bucket itself answers `206` to a ranged
read of a change file (verified on 2026-11-03 against `NuGet/modified_id.csv`), so the switch below is for the case the spec calls a fallback.

### The fixture

All identifiers are synthetic (`GHSA-aaaa-…`, `MAL-2026-…`) and follow the rules of R-VULN-006. The names are the constants of
[fixture.go](../../test/osvstub/fixture.go). `modified` of the fixture is `2026-10-01T00:00:00Z` plus one minute per record; every later change gets a
`modified` later than all before (even with a clock that stands still).

| Ecosystem | Record | Package and versions | What it is for |
|---|---|---|---|
| npm | `GHSA-aaaa-aaaa-0001` | `quader-test-vuln`: `1.0.0` affected, `1.0.1` fixed | SEMVER range, CVSS 3.1 `…/C:H/I:N/A:N` (7.5, high) |
| npm | `MAL-2026-1234` | `quader-test-mal@1.0.0` | `versions[]` only, no severity |
| npm | `MAL-2026-1235` | `@acme/ui` `1.0.0`, `2.0.0` | malicious record on a claimed internal name |
| npm | `GHSA-aaaa-bbbb-cccc` and `CVE-2026-0001` | `quader-test-alias`: `2.0.0` affected, `2.1.0` fixed | the alias group of R-VULN-006 (each names the other) |
| npm | `GHSA-aaaa-aaaa-0003` | `left-pad`, `last_affected: 1.3.0` | a name of the npm test upstream's own corpus |
| npm | `GHSA-aaaa-aaaa-0004` | `quader-test-cvss` | CVSS 4.0 (9.3) and 3.1 (7.5) vectors |
| npm | `GHSA-aaaa-aaaa-0005` | `quader-test-qualitative` | `database_specific.severity: MODERATE` and no vector |
| npm | `GHSA-aaaa-aaaa-0006` | `quader-test-nosev` | no severity at all |
| npm | `GHSA-aaaa-aaaa-0007` | `quader-test-badrange` | `fixed: "not-a-version"` (unevaluable) |
| npm | `GHSA-aaaa-aaaa-0008` | `quader-test-list`: `1.0.0`, `1.2.0` | a `versions[]` list on a non-`MAL-` record |
| npm | `GHSA-aaaa-aaaa-0009` | `quader-test-withdrawn` | `withdrawn` set; the archive keeps it |
| NuGet | `GHSA-aaaa-aaaa-0101` | `Newtonsoft.Json`: `13.0.1` affected, `13.0.3` fixed | ECOSYSTEM range, CVSS 3.1 7.5 (high) |
| NuGet | `MAL-2026-1301` | `Contoso.Json.Codecs@1.0.0` | malicious, `versions[]` only |
| NuGet | `GHSA-aaaa-aaaa-0102` | `Contoso.Util`: `2.0.0` | `last_affected`, CVSS 5.3 (medium) |

The NuGet names and versions are those of the NuGet test upstream's default corpus; `TestR_VULN_029_NuGetFixtureMatchesTheNuGetUpstream` fails when the two drift. The npm
packages `quader-test-*` are not in the npm test upstream's generated corpus: a test publishes them (to a local repository, or through the upstream's
`/-/stub/publish`) and `left-pad` is in its corpus.

**Toggles** (off at start; `PUT /-/stub/toggles/<name>` `{"on":true}` adds the records with a new `modified`, `false` removes them):

| Toggle | Adds |
|---|---|
| `late` | `GHSA-aaaa-aaaa-0002` for `quader-test-late` (`2.0.0` affected, `2.0.1` fixed, high), and for NuGet `GHSA-aaaa-aaaa-0103` for `Contoso.Util@2.1.0` (fixed `2.2.0`) |
| `invalid-id` | a record with the id `../x` |
| `big-details` | `GHSA-aaaa-aaaa-0010`, `details` of 100 KiB |
| `js-reference` | `GHSA-aaaa-aaaa-0011`, one reference is `javascript:alert(1)` |
| `real` | the 22 real records of the next section, with a new `modified` |
| `reference` | the npm records behind the public answers of R-VULN-017's reference comparison ([testdata/reference](../../test/osvstub/testdata/reference/README.md)), with a new `modified` |

**Real records.** [testdata/real](../../test/osvstub/testdata/real/README.md) holds 13 npm and 9 NuGet records of the live feeds, taken on 2026-11-03 from
`api.osv.dev` (GitHub Advisory Database, CC-BY 4.0; OpenSSF malicious-packages, Apache-2.0), among them `GHSA-vr7g-88fq-vhq3` and
`GHSA-473q-m89c-ghf8`: SEMVER and ECOSYSTEM ranges, `last_affected`, `versions[]`, three withdrawn records, four `MAL-` records, CVSS 3.1 and 4.0, records without
a vector. `osvstub.Real()` returns them for the matching corpus of R-VULN-009; `make osv-real-refresh` takes them again (network access needed; the tests never need it).

**Reference data of R-VULN-017.** [testdata/reference](../../test/osvstub/testdata/reference/README.md) holds, taken on one day (2026-11-03), the public registry's bulk
answers for the reference lockfile (`perf/npm/reference/package-lock.json`, 541 names, 594 versions) and for a control body of ten real packages with known advisories,
and the OSV records of every GHSA identifier those answers name (67 records, `api.osv.dev`). `osvstub.ReferenceAnswers()` returns the bodies and answers,
`osvstub.ReferenceRecords()` the records, and the toggle `reference` serves the records. `make osv-reference-refresh` records all of it again (network access to
`registry.npmjs.org` and `api.osv.dev` needed; both are read on the same run, so the answers and the records agree; the tests never need the network). The answer for
the reference lockfile is `{}`: it resolves from the synthetic corpus, whose names the public registry has no advisory for; the control body is what makes the
comparison of `TestR_VULN_017_TheReferenceLockfileMatchesThePublicAnswer` carry identifiers. A refresh moves the public answer and the records together, so the test
stays green unless the matching or the severity rules differ from the day's data; a difference after a refresh is analysed, not adjusted away.

### Faults and the dataset

A `Fault` is set per ecosystem (`npm`, `NuGet`) or for the catalog (`kev`) and replaces the earlier one; `{}` clears it. `scope` (`all`, `archive`, `changes`,
`records`) narrows `delayMs`, `error`, `truncate` and `abort`.

| Member | Effect |
|---|---|
| `delayMs` | waits before answering (it ends when the client goes away) |
| `error` | answers this status (500) with a short text |
| `truncate` | cuts the body to half; length, `ETag` and digests describe the cut body, so the download succeeds and the archive does not open |
| `abort` | declares the full length, sends half and drops the connection |
| `digestMismatch` | the `md5` of `x-goog-hash` of an archive is wrong; `ETag` and the bytes are right |
| `invalidPercent`, `invalid` | at least this share (rounded up) of the records, spread evenly over the sorted ids, and the named ones, are replaced by `{"id":…,"modified":"not-a-timestamp"}`, in the archive and when fetched singly |
| `shrinkPercent` | at least this share of the records is left out of the archive (change file and single records keep them) |
| `notFound` | `<id>.json` answers 404 for these ids while the change file still lists them |
| `noRange` | `Range` is ignored (`200`, full body) and `Accept-Ranges` is not sent |

The fixture has 12 npm and 3 NuGet records, too few for "2 % invalid" or "30 % fewer"; `PUT /-/stub/filler/<ecosystem>` `{"count":n}` (or `-filler n`, `Config.Filler`)
holds exactly `n` synthetic records `GHSA-fill-NNNN-0000` besides them. A test that needs exact numbers reads `GET /-/stub/dataset` (records, change rows, archive size
and digests per ecosystem).

### Counting and control API

Every request outside `/-/stub/` is logged: method, path, ecosystem, kind (`archive`, `changes`, `record`, `ecosystems`, `kev`, `other`), status, `Range`, whether it was conditional,
bytes. `Counts` has `total`, `kinds` (`"npm/record"`, `"NuGet/archive"`, `"kev"`, `"eol"`, …), `paths` (requests, conditional, notModified, ranged, partial, errors per path) and the log
(newest last, at most 5000). A test asserts "no request" with `Total == 0` after `ResetCounts`, and "exactly 3 record requests" with `Records("npm") == 3`. The control API needs the bearer token
(without `Config.ControlToken` it does not exist) and is not counted:

| Request | Does |
|---|---|
| `GET /-/stub/requests[?log=false]` | `Counts` |
| `POST /-/stub/reset[?all=true]` | zero the counts; with `all`, the dataset, toggles, faults and the catalog go back to the fixture |
| `GET /-/stub/dataset` | `Info`: per ecosystem the records, change rows, newest `modified`, archive bytes, MD5 and SHA-256; catalog size; toggles |
| `GET /-/stub/faults`, `PUT`/`DELETE /-/stub/faults/{ecosystem}` | read, set (a `Fault`), clear |
| `POST /-/stub/records` | `{"ecosystem","record":{…},"modified"?}` adds or replaces a record, sets `modified` (later than every earlier one unless given), answers `{"modified"}` |
| `POST /-/stub/withdraw`, `POST /-/stub/remove` | `{"ecosystem","id"}`: set `withdrawn` (the archive keeps the record), delete the record |
| `PUT /-/stub/toggles/{name}`, `PUT /-/stub/filler/{ecosystem}` | as above |
| `POST /-/stub/kev`, `DELETE /-/stub/kev/{cve}` | add (`{"cveID":"CVE-2026-0001"}` suffices; `dateAdded` defaults to today) or remove a catalog entry |

### In the cluster

[deploy/dev/osvstub.yaml](../../deploy/dev/osvstub.yaml): the Service `osvstub` on 443 in front of one pod (the dataset and the log are in memory), a certificate of the dev CA,
the control token in Secret `quader-osvstub` (key `control-token`), TCP probes (an HTTP probe would be counted). [deploy/dev/e2e.sh](../../deploy/dev/e2e.sh) (marker `M4b osv-stub`) builds
the image (`make osv-stub-image`), loads it into kind, applies the manifest and restarts the Deployment when `QUADER_E2E_OSVSTUB=1`, and exports `QUADER_E2E_OSVSTUB_HOST`
(`osvstub.<ns>.svc`). The base URL of the source is `https://$QUADER_E2E_OSVSTUB_HOST/`; Quader trusts the dev CA for upstreams through `proxy.outbound.tls.ca_files`
([values-dev.yaml](../../deploy/dev/values-dev.yaml)). The sets `vuln` and `vuln-long` export the switch ([the vulnerability tests](#the-vulnerability-tests)); their profile points
the installation at the Service (`values-vuln.yaml`).

Verified: the unit tests (`go test -race ./test/osvstub/...`), the rendered manifest parses (`render` of [lib.sh](../../deploy/dev/lib.sh) and `kubectl create --dry-run=client`), the image
built by `make osv-stub-image` starts, serves over TLS and refuses plain HTTP, and on kind the `workers` of the `vuln` profile synchronize both ecosystems from it (a full run with 100,000 filler records
included) and the clients' audits read what they wrote.

## The CI tests

The tests of GitLab CI OIDC (M4, [R-CI-028](../spec/ci-federation.md#r-ci-028--reference-pipeline-npm-and-nuget-from-gitlab-ci), roadmap E4.1 and E4.4 to
E4.7) run the reference pipeline of the specification's Examples with the real npm and .NET clients of the [npm](#the-npm-client-matrix) and
[NuGet](#the-nuget-clients) client pods, against the [issuer double](#the-oidc-issuer-double) and a chart-installed Quader in the scatter profile
(three `web` replicas, every request to another one). No test runs against a real GitLab (Q-CI-25).

| Set | Tests | Runs | Cluster |
|---|---|---|---|
| `ci` | `TestCIPipeline`, `TestCITokens`, `TestCITasks` | every change, job `e2e-ci` of Test and Release, edge port 8091 | two npm and two NuGet client pods, the double |
| `ci-ha` | `TestCIHADrain`, `TestCIHAValkeyStopped`, `TestCIHASingleUse`, `TestCIHAPodDelete` | nightly and on dispatch, job `e2e-ci` of HA and Performance (nightly), edge port 8092; by hand | the same and the second double `oidcstub-single` |
| `access-long` | `TestE1_11Journeys` with the journey `13-ci` | every change, job `e2e` | the double (`QUADER_E2E_OIDCSTUB=1` is set by the set) |

`make e2e SET=ci` and `SET=ci-ha`; `QUADER_E2E_RUN='^TestCIPipeline$'` runs one test. The long legs are nightly because a drain, a failover and
an outage take minutes (owner, 2026-11-01). A red long leg is a finding, not a release blocker.

| File | Responsibility |
|---|---|
| [ci_env_test.go](../../test/e2e/ci_env_test.go) | `ciFx`: the reference setup, built afresh once per run (the issuer, repositories and policy of an earlier run are deleted first, so a version published before never meets this run's publish): the repositories `npm-internal`, `npm-all`, `nuget-internal`, `nuget-all`, the policy `ci-read-internal`, the issuer and the mapping `acme-release-publish` of the Examples, the mapping `acme-read` of the prose beside them, the packages the two reference projects depend on (published with the setup account's token) and the lockfile; `specExamples`; `runJob`; `fixtureClaims`; the control client of a double |
| [ci_pipeline_test.go](../../test/e2e/ci_pipeline_test.go) | `TestCIPipeline`: E4.1, E4.4, E4.5, R-CI-020's audit entry |
| [ci_tokens_test.go](../../test/e2e/ci_tokens_test.go) | `TestCITokens` (R-CI-017's client criteria, E4.6), `TestCITasks` (R-CI-030) |
| [ci_ha_test.go](../../test/e2e/ci_ha_test.go) | the four long tests (E4.7, R-CI-029, R-CI-018) |

### How a job runs

The pipeline is not typed again in the tests. `specExamples` reads [docs/spec/ci-federation.md](../spec/ci-federation.md), section Examples: the
issuer and mapping bodies (the issuer's URL becomes the double's, with `ca_bundle_ref` naming the dev CA), the `.gitlab-ci.yml` (the hidden job's
`before_script` and the `script` of `publish-npm` and `push-nuget`, run in one `bash -e -o pipefail` as the runner does) and the `nuget.config`;
the example host becomes `localhost:<edge port>`. A job gets its variables (`QUADER_URL`, `CI_*` from the claims), its ID token as a variable
(never a line of the log), a checkout of the repository (`package.json`, the lockfile, the solution and the project) and runs inside the client
pod, whose forwarder carries `https://localhost:<port>` to the edge. The pod has `curl` and `jq` ([Q-CI-45](../spec/ci-federation.md#q-ci-45--curl-and-jq-in-the-client-images-of-the-end-to-end-tests));
`npm` is the row `npm11`. The ID token is minted by the double with the claim set of a recorded fixture ([testdata](../../test/oidcstub/testdata)),
whose IDs and paths are those of the Examples. After the script the harness copies `$QUADER_TOKEN` into a file of the pod, so that a test can try the
token the job revoked; the file is outside the log. The job's log goes to `.out/e2e/ci-job-<name>-<run>-<id>.log`.

### The tests

| Test | Criterion | What it asserts |
|---|---|---|
| `TestCIPipeline` protected tag | R-CI-028, E4.1, R-CI-020 | both jobs exit 0; `@acme-billing/invoice-client` 1.4.0 is in `npm-internal` and `Acme.Billing.InvoiceApi` 1.4.0 in `nuget-internal`; `GET /api/v1/ci/issuances?jobId=` lists one record per job with `projectId` 1234, `ref` `v1.4.0` and the `sha` of the token; the closing `DELETE /api/v1/tokens/current` revoked the token before its expiry and the next request with it gets 401; no log contains a `qdr_cit_` value, the ID token or a part of it; the audit entry of the publish (`artifact.deployed` in the repository) carries the issuance's `token_id`, and `token.revoked` has the reason `owner` |
| `TestCIPipeline` unprotected branch | R-CI-028, R-CI-011, E4.1 | the exchange succeeds through `acme-read` (read scope only); `npm ci` installs, `npm publish` and `dotnet nuget push` get 403; version 1.4.1 exists in neither repository |
| `TestCIPipeline` fork in the parent | R-CI-012, E4.4 | with the claim shape of [id-token-merge-request-fork-in-parent.json](../../test/oidcstub/testdata/id-token-merge-request-fork-in-parent.json): a mapping pins the fork's namespace and the exchange is still refused `fork_pipeline_refused`; the refusal prints `error`, `error_description`, `reason` and `requestId`; no issuance is recorded and version 1.4.2 is not published |
| `TestCIPipeline` dry run | R-CI-019, R-UI-036, E4.5 | for each of the five claim sets above, `POST /api/v1/ci/issuers/{issuer}/evaluate` (the API of the claim tester) selects the mappings the exchange used, its scope is contained in the issued scope (the dry run reads no policy; what the issued scope adds are the reads of the mapping's policy), and its rendered inline grants equal the frozen ones of the issuance |
| `TestCITokens` clients | R-CI-017 | `npm whoami` with the token as the Bearer of `.npmrc`; `dotnet restore` with the Basic credentials of the Examples' `nuget.config`; `dotnet nuget push -k`; `DELETE /api/v1/tokens/current` answers 204 and `npm view` then fails with 401 |
| `TestCITokens` expiry | R-CI-016, E4.6 | an exchange with `ttl=30`; a second after `expiresAt`, nine requests over all three replicas answer 401 |
| `TestCITokens` revocation | R-CI-017, R-CI-020, E4.6 | after `POST /api/v1/ci/issuances/revoke` the token fails on all three replicas; the bound is 2 s |
| `TestCITasks` | R-CI-030 | the three tasks are listed; a run of each succeeds; no job of them names an `api` or `packages` replica and each has run on a `worker` replica (a job names its replica by instance UID, which `GET /api/v1/system/replicas` maps to the role) |
| `TestCIHADrain` | R-CI-028, E4.7 | the pipeline runs in a loop while `drain.sh` drains the node of an `api` replica (the node of variant A of R-HA-059); every run passes and at least one overlaps the drain |
| `TestCIHAValkeyStopped` | R-CI-028, R-CI-029, E4.7 | with Valkey and the Sentinels stopped (`valkey-stop.sh`) every `api` and `packages` replica stays ready and `/readyz` reports `"degraded":["valkey"]`; two pipeline runs pass |
| `TestCIHASingleUse` | R-CI-018, R-CI-029, E4.7 | on `oidcstub-single`, registered with `singleUseSubjectTokens: true`: 250 ID tokens, each exchanged twice at once, give exactly one `200` and one `subject_token_replayed`, while `valkey-failover.sh` and `FLUSHALL` run on the new primary; 500 package requests with the issued tokens answer 200; no 5xx; Valkey holds no key of this page but the counters of the two limiters |
| `TestCIHAPodDelete` | R-CI-029 | 50 jobs, each with a project of its own, exchange every 8 s for 100 s; an `api` pod is deleted gracefully after 15 s; every exchange answers 200 |

### Findings of these tests

- **The Example's `dotnet nuget push` got 401 on the service index** of an installation that does not serve anonymous requests: the client fetches the index before it
  sends the API key, and only the source `quader` (`nuget-all`) had credentials. The `nuget.config` of the Examples now names `nuget-internal` as a source with the same
  credentials ([Q-CI-44](../spec/ci-federation.md#q-ci-44--the-examples-nugetconfig-names-the-push-source)); the user manual has the same file.
- **A job names the instance UID of its replica**, not the pod name; `TestCITasks` maps it through the replica list.
- **The double must not be evicted by a drain**: its keys and counters are in memory, so `oidcstub.yaml` pins it to the control-plane node like the driver and the client pods. The first run
  of `ci-ha` found it on the drained node.
- **A retry storm keeps a rate limit closed**: sixteen goroutines retrying a 429 once a second spend the address budget (600 a minute) faster than it refills. The single-use test
  paces its exchanges at 200 a minute.
- **`make versions-check` fails on this machine** for a reason that has nothing to do with these changes: Docker Desktop's buildx is v0.28.0, the pin is v0.39.1 (`tools/versions.env`).
  The pins of the client images pass.

### Evidence

Measured on the owner's dev cluster (kind, four nodes, an arm64 host with the amd64 emulation of Docker Desktop), 2026-11-03, the scatter profile, three `web` replicas:

| Run | Result |
|---|---|
| `make e2e SET=ci`, twice in a row | 15 tests and subtests passed both times, 104 s and 108 s of `go test` (`TestCIPipeline` 47 to 50 s with the fixture, `TestCITokens` 34 s of which the expiry takes 31 s, `TestCITasks` 0.1 to 2 s) |
| a job of the reference pipeline | the npm job 0.7 to 1.3 s, the NuGet job 2.1 to 2.6 s (exchange, restore or install, publish and revocation, every request to another replica) |
| E4.6 revocation bound | the revoked token failed on every replica after 37 to 42 ms (bound: 2 s); the token with `ttl=30` answered 401 on all three replicas a second after its expiry |
| `make e2e SET=ci-ha`, once | 4 tests passed in 379 s: `TestCIHADrain` 65 s (the drain of `quader-worker` took 18 s, two pipeline runs overlapped it), `TestCIHAValkeyStopped` 52 s, `TestCIHASingleUse` 151 s (250 ID tokens, 500 exchanges, 500 package requests, no 429 or 5xx, across `valkey-failover.sh` and `FLUSHALL`), `TestCIHAPodDelete` 111 s (619 exchanges by 50 jobs, all 200, while `quader-web-…` was deleted) |
| the journey `13-ci` | passed in 42 s of Playwright time, during development with that one check left out, against the backend with every step and both colour schemes, except the axe check of the issuance detail dialog, which fails with `scrollable-region-focusable` (the two `<pre>` blocks of grants and claims and the dialog content scroll without keyboard access): a finding of the UI, open until the screen is fixed; the check stays in the journey |

The first runs of `ci-ha` failed for reasons of the tests, not of Quader: the double was evicted by the drain (it now sits on the control-plane node),
and the single-use test retried a 429 so hard that the budget never refilled (it is paced now). The nightly job has not run yet; the set was run by hand.

### Not covered

- The restore part of E4.7 (`subject_token_predates_restore`) needs the restore of M5 (E5.12).
- The drained cleanup of R-CI-030 over 100,000 rows is not run: the tests check where the jobs run, not a drain under the worker.
- The browser journey `13-ci` is in [web/e2e/tests/13-ci.spec.ts](../../web/e2e/tests/13-ci.spec.ts), the claim tester's decoding of a pasted token is checked there.
- The run uses Valkey stopped with one pipeline pair; the 1,000 single-use tokens of R-CI-018's wording are 250 here, paced under the address budget.

## The project tests

`TestNPMProjectPartner` (set `npm`) and `TestNuGetProjectPartner` (set `nuget`) are the end-to-end half of the beta phase 5a item "a
partner's project service account installs with npm and restores with dotnet through the main installation" (R-AUTHZ-026). They run
in the `scatter` profile through the edge, so every request of a client reaches another packages replica. The regexp of the set `npm` names
`Project` (deploy/dev/e2e.sh); `nuget` takes every `TestNuGet...`.

The harness is [project_env_test.go](../../test/e2e/project_env_test.go). `newPartnerProject` creates the project `<label>-<run>`
(`partner-npm-<hex>`, `partner-nuget-<hex>`), signs bob in through the IdP (a session, no system role) and makes him an Owner of the
project (`PUT /projects/{key}/members/user%3Abob` with `{"role":"owner"}`, Q-AUTHZ-207), then waits until nine requests, spread over the
replicas, all show the project in bob's `authz/me` `projects` with the role `owner` and no system role. Everything inside the project
is done with bob's session (the Owner's administration needs a session or a token with `admin: true`, Q-AUTHZ-183), not with the
administrator token. The administrator token only creates the project and cleans up. The names inside the project carry no prefix
(Q-AUTHZ-209): the repositories are addressed as `<key>/local` and so on.

| Step | Who | Request |
|---|---|---|
| project, Owner | administrator | `POST /projects`, `PUT /projects/{key}/members/user%3Abob` |
| local, remote and virtual repository `local`, `remote`, `all` of the project | bob | `POST /projects/{key}/repositories` (the virtual one: both as members by their bare keys, the local one as deployment target) |
| service account `ci`, principal `sa:<key>/ci` | bob | `POST /projects/{key}/service-accounts` |
| policies `write` (`read`, `deploy` on the local repository) and `read` (`read` on the remote and the virtual repository) | bob | `POST /projects/{key}/policies` |
| a technical token with its secret, no endpoint, scope `inherit`, one hour | bob | `POST /projects/{key}/service-accounts/ci/technical-tokens` |
| publish, install, refusals | the partner, with that token only | the real clients |
| revoke | bob | `DELETE /tokens/{id}`; the test then waits until the replicas refuse the token |
| clean up | administrator | the account, the repositories, the project (the project is deleted when the workers have removed the repositories: a repository of any lifecycle counts as a member, `project_not_empty`) |

What the partner does, per format:

| | npm | NuGet |
|---|---|---|
| publish | `npm publish` with the token into `<key>-local` | `dotnet nuget push --api-key <token>` into the feed of `<key>-local` |
| read through the project | `npm` and `pnpm` install the package, and `@cobalt/eager-lantern` from the remote member of the counting upstream, through `<key>-all` | `dotnet restore` of the package, and of `Contoso.Core.Extensions` from the remote member of the counting upstream, through `<key>-all` |
| outside the project | `npm-local` holds a package of the run; the partner's token has no grant there: the raw read is `404`, `npm install` fails with `E404` | `nuget-e2e` holds a package of the run; the raw read is `404`, `dotnet restore` fails with `NU1301` over `404 (Not Found)` on the service index |
| revoked token | the next `npm install` (a home of its own, nothing cached) fails with `401` | the next `dotnet restore` fails with `401` |

Verified on the dev cluster (2026-11-02, the image of 3a77016 built from the worktree and rolled out; linux/arm64): `TestNPMProjectPartner`
33 to 53 s (alone and inside the set), `TestNuGetProjectPartner` 27 to 67 s. `make e2e SET=npm` is green with 209 tests and subtests,
629 s of test time (10 min 54 s with the image builds and the pods); `make e2e SET=nuget` is green with 84 tests and subtests (79 before
the new test, plus its five), 352 s of test time (6 min 16 s with the loads), against 226 s noted for the 79 tests earlier the same day;
the new test accounts for 30 s of the 126 s, the rest was not investigated (every other test of the set took about as long as before
or longer, no test failed or was retried). Not verified: the time on the CI runner. What the answers were: a push into a repository
outside the project, and a publish into the project's remote repository, are `403` ("The action deploy is not permitted on <key>"),
while a read of a repository outside the project is `404`.
Not covered: the yarn rows of npm, nuget.exe, and an Owner through a group.

## The Bastion tests

Work package WP10 of phase 5b: [R-BAS-049](../spec/bastion.md#r-bas-049--end-to-end-suite-on-kind-with-npm-and-nuget) on the dev cluster, with the real clients, through the
Bastion's own Ingress. The Bastion is described in [bastion.md](bastion.md), its chart in [helm-chart.md](helm-chart.md#the-bastion-chart). Decisions: Q-BAS-110 to Q-BAS-114.

```mermaid
flowchart LR
  subgraph quader["namespace quader"]
    c["client pods<br/>npm, pnpm, Yarn 4, dotnet<br/>(quader-e2e-npm-i, quader-e2e-nuget-i)"]
    m["main installation<br/>profile bastion"]
    pg[("PostgreSQL")]
    s3[("SeaweedFS")]
  end
  subgraph tb["namespace quader-bastion"]
    v["bastion-volume x2<br/>volume backend, routeByPath"]
    b["bastion-bucket x2<br/>bucket backend"]
    vk[("bastion-valkey<br/>2 + 3 Sentinels")]
  end
  c -- "https, hosts bastion-*.quader.localhost" --> h["HAProxy Ingress<br/>ingress-controller"]
  h -- "HTTPS, verified" --> v
  h -- "HTTPS, verified" --> b
  v -- "bst token, :8080" --> m
  b -- "bst token, :8080" --> m
  b --> vk
  b -- "bucket quader-bastion-partners" --> s3
  m --> pg
```

### What is deployed

`make e2e SET=bastion` (and `bastion-long`) starts the npm and the NuGet client pods (two each, outside the Bastion's namespace, with the hosts of the Bastions as host aliases of
their forwarders), and the first test calls `basFx` ([bastion_env_test.go](../../test/e2e/bastion_env_test.go)), which does, once per run:

1. `up.sh` with `QUADER_PROFILE=bastion`: the main installation with [values-bastion.yaml](../../deploy/dev/values-bastion.yaml) (both Bastion base URLs in `server.additional_base_urls`; R-BAS-017); the test registers each Bastion with the pod range
   `10.244.0.0/16` as its `egress` (`basEgress` in [bastion_env_test.go](../../test/e2e/bastion_env_test.go)), so the Bastions' forwarded
   client address counts. The profile is returned to `default` at the end of the run, like
   the scatter profile, unless `QUADER_E2E_BASTION_KEEP=1`.
2. `deploy/dev/bastion.sh infra`: the Bastion's own image (`QUADER_BASTION_IMAGE`, default `guidedtraffic/quader-bastion:<DEV_TAG>`, which
   `make image-bastion` builds when the local Docker lacks it) loaded into the kind nodes, the namespace `quader-bastion` (Pod Security `restricted`), the dev CA as an Issuer and as the trust bundle, the bucket credentials copied from
   `quader-s3-bastion`, and [bastion.yaml](../../deploy/dev/bastion.yaml): the certificates of the two hosts, the signing key and Valkey password (internal-secrets-operator), the Valkey
   `bastion-valkey` with its NetworkPolicy, and the Job that makes the bucket `quader-bastion-partners`.
3. The registrations `partners` and `partners-bucket` through the management API, their old tokens revoked, one `bst` token each, written into the Secrets `bastion-token-volume`
   and `bastion-token-bucket` that the chart reads (R-BAS-004, R-BAS-006).
4. `deploy/dev/bastion.sh install volume|bucket` (in parallel): `helm upgrade --install` of [deploy/helm/quader-bastion](../../deploy/helm/quader-bastion) with
   [bastion-chart-common.yaml](../../deploy/dev/bastion-chart-common.yaml) and `bastion-chart-volume.yaml` or `bastion-chart-bucket.yaml`, the Docker network ranges as
   `networkPolicy.ingress.probeCIDRs`, and the image ID as a pod annotation, so that a rebuilt image rolls the pods and an unchanged one rolls nothing. When the releases existed, the
   deployments are restarted and the Valkey is flushed, so that no block, answer or cached byte of an earlier run is in them.
5. The content of the run on the main installation: the repositories `bas-npm` and `bas-nuget`, the accounts `e2e-bas-pub` (publisher), `e2e-bas-full` (`$FULL`, reads everything)
   and `e2e-bas-part` (`$PART`, reads the packages `bas<run>-open*` only), the npm packages (a root with 19, 7 and 7 dependencies for npm, pnpm and Yarn 4, so the cold run of
   each client has tarballs the others did not fetch; plus an open and a hidden library) and six NuGet packages packed by the real SDK.

| File | Responsibility |
|---|---|
| [deploy/dev/bastion.sh](../../deploy/dev/bastion.sh), [bastion.yaml](../../deploy/dev/bastion.yaml) | `infra`, `install <variant>`, `status`, `down` |
| [bastion-chart-common.yaml](../../deploy/dev/bastion-chart-common.yaml), `bastion-chart-volume.yaml`, `bastion-chart-bucket.yaml` | the values of the two releases; the short periods (answers 30 s, grace 90 s, revalidation 90 s, feed poll 1 s) |
| [deploy/dev/values-bastion.yaml](../../deploy/dev/values-bastion.yaml), `up.sh` | the `bastion` profile of the main installation |
| [test/e2e/bastion_env_test.go](../../test/e2e/bastion_env_test.go) | `basFx`, registrations, tokens, the content, Bastion metrics, `mainLog` and `mainWindow` (what the main installation was asked) |
| [test/e2e/bastion_clients_test.go](../../test/e2e/bastion_clients_test.go) | the clients: the snippets of `client-setup?bastion=` written into the pods, lockfiles, `dotnet restore` |
| [test/e2e/bastion_scenarios_test.go](../../test/e2e/bastion_scenarios_test.go), `bastion_scx_checks_test.go`, `bastion_unreachable_test.go`, `bastion_upgrade_test.go`, `bastion_zflood_test.go` | the short scenarios, in the order of their file names (the destructive ones last) |
| [test/e2e/bastion_journey_test.go](../../test/e2e/bastion_journey_test.go), [web/e2e/bastion/14-bastions.spec.ts](../../web/e2e/bastion/14-bastions.spec.ts), `web/e2e/playwright.bastion.config.ts` | the browser journey of R-BAS-007 |
| [test/e2e/bastion_long_test.go](../../test/e2e/bastion_long_test.go) | the drain and the anonymous flood |
| [test/e2e/bastion_load_test.go](../../test/e2e/bastion_load_test.go), [bastion_failure_long_test.go](../../test/e2e/bastion_failure_long_test.go) | the client load and the fault harness (`underLoad`), and the failure scenarios that use it |

### How a scenario measures

- **The clients are configured the way a user does it.** The snippets are the ones `GET /api/v1/repositories/bas-npm/client-setup?client=npm&bastion=partners&credentials=env`
  renders (`.npmrc` with `replace-registry-host=always`, `~/.npmrc` of pnpm, `.yarnrc.yml`, `nuget.config`); the token is the environment variable the snippet names. Lockfiles are
  written against the main installation's address (`npm install --package-lock-only`, `pnpm install --lockfile-only`, `yarn install --mode=update-lockfile`) and installed through the
  Bastion, which also shows that the host of a lockfile is replaced.
- **What the main installation was asked** is read from its request log (Q-BAS-113): `mainLog` takes the records of the `api` and `packages` replicas, `fromBastion` keeps those whose `peer_addr` is a pod of
  a Bastion, `kind` sorts them (`iface`, `artifact`, `document`). A `mainWindow` is the difference between two snapshots.
- **Addresses.** This machine reaches the Bastion through the edge as the Docker gateway (floods, the token loop); the client pods have their own addresses (the unaffected address of the flood,
  the clients of every other scenario). The flood scenarios come last because they block this machine's address at the Bastion for 15 minutes.
- **Metrics** of a replica are read through the API server's pod proxy (`https:<pod>:8081`), as for the main installation. There is no Prometheus in the profile (Q-BAS-112).

### The scenarios

| Test | Row of R-BAS-049 | What it asserts |
|---|---|---|
| `TestBastion_R_BAS_049_ColdAndWarmCache` | cold cache, warm cache | per Bastion and per client (npm, pnpm, Yarn 4, `dotnet restore`): a cold run sends every tarball or `.nupkg` once, each answered `200`; a second run with an empty client cache within 90 s sends no tarball, `.nupkg` or document (npm adds `npm view`, for a document request); `quader_bastion_requests_total{class=artifact,result=hit}` rises by 20 on the warm `npm ci` of 20 tarballs (R-BAS-040); after 90 s exactly one request per artifact, each a `304` that transferred nothing. The two Bastions run side by side and their client runs take turns (a window of the request log counts both); a client's run after the period waits 95 s from the end of its own warm run, so one Bastion's wait is spent on the other's runs |
| `TestBastion_R_BAS_049_RoutingByPath` | R-BAS-033 | every tarball path of the npm, pnpm and Yarn sets requested twice at the volume Bastion, after one warm-up round that finds every path on the replica the cold runs of the HTTP/1.1 clients filled although `curl` speaks HTTP/2 (Q-BAS-154), causes at most one request to the main installation, both replicas serve hits; every run logs the content and grants entries of the feed each replica applied from before the warm-up to the end, which make the entries validated in the 15 s before unusable (Q-BAS-152) |
| `TestBastion_R_BAS_049_ReadOnly` | read-only | `npm publish` of a 1.5 MB package exits non-zero with `E403` and the read-only sentence the Bastion answers itself (R-BAS-095), without the main installation's URL (R-BAS-099), the Bastion read less than 64 KiB of the upload, the package does not exist at the main installation; `dotnet nuget push` exits non-zero with `403` |
| `TestBastion_R_BAS_049_HiddenContent` | hidden content | what `$PART` may not read is a `404` identical to the main installation's, with the Bastion holding it for `$FULL` or not; narrowing the permission hides the cached open package within 20 s |
| `TestBastion_R_BAS_049_TokenRevoked` | token revoked | a loop at 20 requests a second; the revocation returns; the last `200` is at most 5 s after it and every later answer is a `401`; both replicas refused requests |
| `TestBastion_R_BAS_049_FailedAuthenticationTimeout` | failed-authentication timeout | from a client pod, 20 random well-formed tokens are `401` (asked at the main installation), the 21st and later are `429 auth_timeout` with `Retry-After`, none of the later reaches the main installation, and `$FULL` keeps working on whichever replica the ingress picks, through the answer obtained at the start and shared in Valkey (Q-BAS-153); the steps must stay within the answer period of 30 s |
| `TestBastion_R_BAS_049_NetworkPolicy` | R-BAS-047 | the live policy of the bucket Bastion is `policyTypes: [Ingress]` without egress rules, 8443 from the ingress controller's namespace and 8081; a probe pod (`QUADER_E2E_OPENSSL_IMAGE`, TLS handshake and status line, as `TestE07NetworkPolicy`) in `default` is refused at a Bastion pod's 8443 and 8081; the same probe in the admitted namespace reaches 8443 and is refused at 8081, so each refusal is the policy's; the Bastion serves through its Ingress meanwhile |
| `TestBastion_R_BAS_049_ChartRender` | R-BAS-045 | `helm template` with the required values only, the signing key's Secret among them: Deployment with two replicas, PDB, Ingress with the edge-limit annotations, NetworkPolicy, no Secret, Role or claim; without the signing key it fails and names `secrets.signingKey.existingSecret`; `config.bastion.limits` fails and is named |
| `TestBastion_R_BAS_049_Metrics` | R-BAS-040 | every metric of the table is exported by both replicas of both Bastions |
| `TestBastion_R_BAS_049_MainUnreachable` | main installation unreachable | an egress policy of the test (`e2e-cut-main-bucket`: DNS, the Bastion's Valkey, the bucket, nothing else; the chart renders no egress rule) is applied to the bucket Bastion's pods and the `api` and `packages` pods of the main installation are deleted (a policy stops new connections only; a replica that was restarted instead could not use its answers, R-BAS-026); both replicas report `main_reachable 0` within 60 s; the warm `npm ci` and `dotnet restore` succeed; a cold package and an unseen token get `503 unavailable` with `Retry-After: 30`; 135 s after the last answer everything is `503` and `npm ci` fails (its two retries 1 s and 2 s apart, not npm's 10 s and 60 s); the images of the interface mismatch are built during that wait when the run selects it; the gauge stays 0 for two minutes (the `for` of `QuaderBastionMainUnreachable`); after the test's policy is deleted both replicas are reachable within 40 s and the audit buffers empty |
| `TestBastion_R_BAS_049_InterfaceMismatch` | interface mismatch | Q-BAS-111: the main installation at version 2 makes both replicas report the mismatch (main version 2, own 1) for a minute, the Bastion serves warm content, a cold package is `503`; the Bastion at version 2 clears it and a cold package is `200`; cleanup restores both side by side |
| `TestBastion_R_BAS_049_EdgeLimit` | R-BAS-038 | 20,000 requests from one address that hold twice the Ingress's `limit-connections` in flight at every ready edge replica (each counts on its own: 1,024 connections for 256 at each of two; the e2e volume Bastion sets 256, so the one replica the path is pinned to gets at most 512 of its `max_in_flight` of 1,024), so the edge refuses without the flood outrunning `limit-rps` at each replica: some `429` are the ingress's (a body without the Bastion's `code`, which every error shape of the Bastion carries, R-BAS-095) and are not counted by the Bastion, none is shed, no replica restarts |
| `TestBastion_R_BAS_049_FloodingAddress` | flooding address | 8,000 anonymous requests from one address, paced at up to 900 a second (below the ingress's 2,500, far above the Bastion's anonymous 50 with a burst of 2,500; R-BAS-092), collect the 3,000 refusals that block it (`quader_bastion_blocks_total`), then 60 requests answer `429 address_blocked`, both replicas count `blocked` refusals, a client pod's address is served |
| `TestBastion_R_BAS_007_Journey` | R-BAS-007 | the browser journey: the card of `partners` shows both replicas' last contact; a registration is created, a token of 20 days issued, copied once (clipboard compared), gone after a reload, with the warning mark |
| `TestBastionLong_R_BAS_049_Drain` | drain | `kubectl drain` of a replica's node (not the PostgreSQL primary's) two minutes into a ten-minute loop of `npm ci` and `dotnet restore`: zero failed runs, the replica is rescheduled |
| `TestBastionLong_R_BAS_049_ReplicaLost` | replica lost | per backend (volume, bucket), a replica is force-deleted (`--grace-period=0 --force`) 30 s into the load of Q-BAS-142; no command of the three loops fails after the client's own retries, the pair is ready again, the surviving replica's `result=hit` counter for artifacts rises, and the main installation sends the warm artifacts again not at all (bucket) or at most once per replica (volume, Q-BAS-143) |
| `TestBastionLong_R_BAS_049_MainFailover` | main installation failing over | under the load through the bucket Bastion, one after the other: `failover.sh` (PostgreSQL switchover), `valkey-failover.sh`, a `packages` pod of the main installation force-deleted; no command fails, the three loops each had a command during every fault, the interface never mismatched, the replicas were never all unreachable for two minutes (Q-BAS-141, Q-BAS-144) |
| `TestBastionLong_R_BAS_049_RollingUpgradeMain` | rolling upgrade, main installation | under the same load: `kubectl rollout restart` of `quader-packages`, of `quader-api`, and `up.sh` (`helm upgrade` with the migration Job) with a changed pod annotation `e2e-roll` of both Deployments; the same conditions |
| `TestBastionLong_R_BAS_049_RollingUpgradeBastion` | rolling upgrade, Bastion | per backend: `kubectl rollout restart` of the Bastion's Deployment, and `bastion.sh install` (`helm upgrade`) with a changed pod annotation `e2e-roll`; the same conditions (with the volume backend the caches start empty after each, so the warm loops refill from the main installation) |
| `TestBastionLong_R_BAS_049_AnonymousMissFlood` | anonymous miss flood | 10,000 anonymous requests for random names: at most 2,500 (the anonymous miss budget, R-BAS-092) and the 16 in flight at its start reach the main installation per fixed clock minute (H-474), at most 16 (the anonymous quarter of `max_concurrent`) in flight |

**The failure suite's load and judgement** ([bastion_load_test.go](../../test/e2e/bastion_load_test.go), Q-BAS-141 to Q-BAS-144). `underLoad` warms the clients, publishes a pool of cold packages
to the main installation (`bas<run>-lc-<scenario>-<n>`, 100 to 250 of them), then runs three loops until the last fault is over, every command recorded with its start, end, result and the tail of a failure's output:
`npm ci` (empty client cache each run, the set of the other scenarios), `dotnet restore` (empty client cache each run) and one `npm install --no-save` of the next package of the pool, which the Bastion has
not been asked for, so every run is a miss forwarded to the main installation. The clients run with their default retries. Each loop pauses after a command (2 s, 2 s and 1 s): back to back, one client address sends about 200 requests a second, above the Bastion's per-address limit of 50 (burst 200, R-BAS-035), and the Bastion's `429` makes npm wait 10 s and 60 s (Q-BAS-142). A sampler reads `quader_bastion_interface_mismatch` and `quader_bastion_main_reachable`
of every running replica every 2 s. Each fault is followed by 30 s of load; after the last one the load stops and a subtest per fault (named with the requirement IDs) requires: every command that ran during the
fault or its 30 s exited 0; each loop had a command during the fault itself; the mismatch gauge never rose; the replicas were never all unreachable for two minutes (the condition of `QuaderBastionMainUnreachable`);
and the scenario's own conditions. A failed command outside every fault, and a cold pool that ran out before the load ended, fail the scenario itself. The record of the run (commands, faults, link statistics) is
`bastion-load-<variant>-<scenario>.json` in the artifact directory. A Bastion's rolling restart with the volume backend drops its caches (an ephemeral volume), so the loops refill them from the main installation.
The cold loop is `npm` only; a NuGet miss loop would need NuGet packages published per run (Q-BAS-142).

**Measured** (local kind cluster, Docker Desktop, 2 Bastion replicas, the profile's short periods; the load of Q-BAS-142 with the pauses): a replica force-deleted, ready again after 8 s (volume) and 4 s (bucket), about 100
commands in 75 s, none failed; of the 26 warm artifacts the main installation sent 30 again with the volume backend (the lost replica's share, bound 52) and none with the bucket. The main installation failing over: the PostgreSQL
switchover took 17 s, the Valkey failover 2 s, the force-deleted `packages` pod 16 s; 208 commands in 2 min 36 s, none failed; the slowest was a cold install of 7.9 s during the switchover and an `npm ci` of 10.5 s
during the pod crash, each one client retry (Q-BAS-141). Rolling upgrade of the main installation through the
bucket Bastion, 837 commands in 9 min 56 s (`npm ci` 238, `dotnet restore` 182, cold installs 417 of the pool of 450), none failed, the slowest 1.5 s; `rollout restart` of `packages` took 2 min 27 s, of `api`
2 min 28 s, the `helm upgrade` with the migration Job 3 min 0 s; the mismatch gauge stayed 0 and no replica reported the main installation unreachable. Rolling upgrade of the Bastion: restart 39 s (volume) and 33 s
(bucket), `helm upgrade` 42 s and 34 s, no command failed, the slowest 1.4 s. The first runs showed what a load without pauses does: three 70-second `npm ci` runs and one failure, all `429 rate_limited` of the Bastion
(npm waits 10 s, then 60 s) - the loops sent 200 requests a second from one address.

**Diagnostics of a failure.** A failed Bastion install (`basInstall`) and a failed grace-period install of the interface-mismatch scenario write
`bastion-diag-<test>/` into the artifact directory ([bastion_diag_test.go](../../test/e2e/bastion_diag_test.go)): the pods, the events and the logs (previous
containers too) of the namespace `quader-bastion` and of the main installation, taken before the scenario replaces the pods. The mismatch scenario records every
install of its warm-up loop and, on a failure, says when the last one succeeded relative to the moment the mismatch was seen, which tells answers that
expired from a cache that was never warm.

### Running it

```shell
make image VERSION=dev && make dev-up
make e2e SET=bastion          # the short scenarios; the profile and the Bastions are made by the first test (about 40 minutes)
make e2e SET=bastion-long     # the failure suite, the drain (QUADER_E2E_BASTION_LOOP shortens the loop while a test is written) and the anonymous flood
QUADER_E2E_BASTION_KEEP=1 make e2e SET=bastion QUADER_E2E_RUN='^TestBastion_R_BAS_049_ReadOnly$'   # one test; the Bastions and the profile stay
deploy/dev/bastion.sh status | down
```

The journey needs `npm ci` in `web/` and `npx playwright install --with-deps chromium`, like the journeys of E1.11. CI: job `e2e-bastion` of Test and Release runs the set `bastion` when
the push changes `internal/bastion`, `internal/bastionmain`, `deploy/helm/quader-bastion`, `docs/spec/bastion.md`, the suite's own files or its job, and on every
dispatch; otherwise the job is skipped and takes no runner (job `e2e-scope`, [releasing.md](releasing.md#which-e2e-legs-a-change-runs)); it holds no
release (Q-ARCH-457). It sets `QUADER_E2E_BASTION_KEEP=1`: its cluster is deleted after the set, so removing the Bastions and returning to the
default profile (72 s in Test and Release 49097373643) would buy nothing. Job `e2e-bastion` of HA and Performance (nightly) runs both sets.

### The leg's time

`e2e (bastion)` took 33 minutes in Test and Release 49097373643: 8 minutes of the job's setup steps and `make dev-up`, 2.5 minutes of
`e2e.sh`'s own setup (the driver's build 62 s, the npm client pods 67 s), 1 minute to compile the suite, 19.6 minutes of tests and
72 s of teardown. Four tests took 18 of the 19.6 minutes, most of it waits:

| Test | Seconds then | What changed | Seconds less (derived) |
|---|---|---|---|
| `TestBastion_R_BAS_007_Journey` | 152 | nothing: the first test builds the environment (the profile 67 s, `bastion.sh infra` and both installs, the content), the journey itself takes 14 s | 0 |
| `TestBastion_R_BAS_049_ColdAndWarmCache` | 315 | the two Bastions side by side, each run's wait of 95 s from its own warm run | about 135 |
| `TestBastion_R_BAS_049_MainUnreachable` | 251 | `npm ci` after the grace period with npm's retries 1 s and 2 s apart: the subtest took 71 s for the same three attempts | about 67 |
| `TestBastion_R_BAS_049_InterfaceMismatch` | 377 | its two images built during `MainUnreachable`'s wait of 2 minutes (about 90 s of its first 100 s); the cleanup's main installation and Bastion restored side by side (the Bastion's 26 s) | about 115 |
| The teardown of the run | 72 | `QUADER_E2E_BASTION_KEEP=1` in the job | 72 |

About 6.5 minutes less was derived from that run's log; on the runners the leg's median went from 35.4 to 25.4 minutes
([test-cost.md](test-cost.md#51-what-ut-1-ut-2-and-ut-8-to-ut-10-gained-in-ci-measured-2026-12-16) §51). The waits that are left are
the periods the scenarios assert (the revalidation period, period plus grace period, the alerts' `for`).

### Findings of the Bastion tests

The first runs of the suite found these; each is fixed, with a test, or recorded as a harness fact.

| Finding | Cause | Fix |
|---|---|---|
| The Bastion could not use the profile's Valkey: `NOAUTH` from the Sentinels | the chart `quader-bastion` had no Sentinel credential; the Sentinels of a Valkey that requires a password need `valkey.sentinel.username_file` and `password_file` (R-BAS-046, R-ARCH-031) | `secrets.valkeySentinel`, `BastionSentinel` in `internal/config/bastion_role.go`, the generated schema, `_helpers.tpl`, `TestR_BAS_002_…`, the manual |
| A warm run on the bucket Bastion sent a document request to the main installation | the names of a target's `Vary` are learned per replica, so the replica that did not fetch a document did not find the entry its peer wrote under the key with the values (R-BAS-018, R-BAS-023) | `saveEntry` also writes the entry at the plain key, `learnVaryFromCache` reads the names there ([entries.go](../../internal/bastion/engine/entries.go)); `TestR_BAS_023_AnotherReplicaServesTheDocumentAPeerKeptWithoutKnowingItsVary` |
| `npm publish` and `dotnet nuget push` through a Bastion got `401 credentials_required`, not `403 read_only` | the write probe carries no credential and the authentication stage refused it on an endpoint that refuses anonymous requests (R-BAS-014) | fixed on main (Q-BAS-118) |
| `$PART` read a document `$FULL` had cached and got a `304` it had not asked for | a partial reader's `304` to the shared entry's validator was passed on (R-BAS-023) | fixed on main (Q-BAS-107); this suite found it first |
| A warm run could not tell a client that never asked from a Bastion that served | pnpm 11 and later ignore `npm_config_store_dir`: its store is below `$HOME/.local`, so a "warm" run found everything locally | the wipe removes `$HOME/.local`, and every warm run asserts that the Bastion's hit counter rose by the number of artifacts |
| The main installation answered `421 misdirected_request` to the Bastions' handshake | after the fix wave it checks the host of the request before it recognizes a Bastion; the Service name the Bastions call is not a host it serves | `https://quader-api.quader.svc:8080` and `https://quader-packages.quader.svc:8080` are listed in `server.additional_base_urls` of the profile (the Bastions' `bastion.main.url` and `bastion.main.packages_url`) |
| A NetworkPolicy did not cut the Bastion off | a policy stops new connections only; the replicas kept the connection they held | the scenario restarts the replicas after the cut, so every connection is new (the answers and bytes are in Valkey and the bucket) |
| The edge refused nothing of the flood of R-BAS-038 (Test and Release 47293692746, after the edge's defaults rose to 2,500 a second) | each of the edge's two replicas counts in a table of its own: 300 connections held 144 to 153 in flight at each, never above the 256 of `limit-connections`, so only a flood faster than `limit-rps` at each replica was refused; a GitHub runner's flood reached 1,650 a second in all | the flood holds twice `limit-connections` at every ready edge replica (`edgeInFlight` in [bastion_zflood_test.go](../../test/e2e/bastion_zflood_test.go)); measured at 256 in each table at 500 to 640 a second, also with the test at `GOMAXPROCS=1` under `taskpolicy -c background` |
| The flood did not reach the Bastion's own stage | the edge limit (100 requests a second) refused 90 % of a fast flood first | the flood of R-BAS-037 is paced below the edge limit and above the Bastion's (80 a second) |
| `kubectl debug` was refused by the Pod Security Standard | the default profile adds `SYS_PTRACE` | `--profile=restricted` with an `IfNotPresent` image |
| `go build -overlay` of the version alone made the main installation fail to start | `internal/api/v1/document.go` checks `x-quader-bastion-interface` of the embedded OpenAPI document against the constant | the overlay replaces the embedded copy as well |

Measured on the dev cluster: the first token loop was refused 54 ms after the revocation returned (bound: 5 s); a narrowed permission reached a Bastion in under 1 s; the edge refused 19,897 of 20,000 requests in one second (limit 100 a second per address, 50 connections); 2,000 requests at 80 a second blocked the address after 301 `rate_limited` answers.

### Not covered by the Bastion tests

- The alerts do not fire in a Prometheus: the profile has none (Q-BAS-112). The rules are covered by `promtool test rules` (R-BAS-041) and the gauges by these tests.
- The second flood after a block, which yields 30 minutes (R-BAS-037), needs the first block to expire: 15 minutes. The integration tier covers the doubling.
- The exposure rules of an endpoint (Q-BAS-114).
- The Bastion in front of the main installation's own Ingress: the Bastion calls the Service of the main installation inside the cluster, so the TLS-terminating reverse proxy that Q-BAS-3 mentions is not in the path.
- What a Bastion pod reaches outbound: the chart renders no egress rule (R-BAS-047, [H-522](../security/bastion.md#h-522--the-chart-restricts-no-egress-of-the-bastion-pods)), so no test asserts a refusal there; the only egress policy of the run is the cut of `TestBastion_R_BAS_049_MainUnreachable`.

## The vulnerability tests

Work package WP-H of phase 6: the e2e tier of [R-VULN-029](../spec/vulnerability-scanning.md#r-vuln-029--acceptance-suite) on the dev cluster, with the real clients: exit
criteria E4b.1 (the drain of a full synchronization), E4b.4 to E4b.6 and E4b.8 of the [roadmap](../coverage/roadmap.md#m4b--vulnerability-scanning). The scanning is described in
[vulnerabilities.md](vulnerabilities.md), the test advisory source in [The test advisory source](#the-test-advisory-source). Decisions: Q-VULN-59 and Q-VULN-60 in the
[specification](../spec/vulnerability-scanning.md#q-vuln-59--the-e2e-tier-runs-in-a-vuln-profile-of-its-own-and-every-package-a-test-changes-belongs-to-one-row); the gap, H-494, in
[the security page](../security/vulnerability-scanning.md#h-494--the-e2e-tier-reads-synthetic-advisories-and-never-the-public-registrys-answer).

```mermaid
flowchart LR
  subgraph quader["namespace quader"]
    c["client pods x3<br/>npm 10-12, pnpm 10-12, Yarn 1 and 4<br/>dotnet 8, 9, 10<br/>(quader-e2e-npm-i, quader-e2e-nuget-i)"]
    w["web x3 (scatter)<br/>worker x2"]
    pg[("PostgreSQL")]
    osv["osvstub<br/>advisories, KEV"]
    ns["npmstub"]
    gs["nugetstub"]
  end
  c -- "https, localhost:edge port" --> h["HAProxy Ingress<br/>round robin per request"]
  h --> w
  w --> pg
  w -- "vuln-sync-osv, vuln-sync-kev (workers)" --> osv
  w -- "remote fills (npm-remote, nuget-remote)" --> ns
  w --> gs
```

### What is deployed

`make e2e SET=vuln` (and `vuln-long`) starts the three test upstreams (`QUADER_E2E_NPMSTUB=1`, `QUADER_E2E_NUGETSTUB=1`, `QUADER_E2E_OSVSTUB=1`), three npm and three NuGet client pods, and the first
test calls `vulnFx` ([vuln_env_test.go](../../test/e2e/vuln_env_test.go)), which does, once per run:

1. `up.sh` with `QUADER_PROFILE=vuln`: the chart with [values-scatter.yaml](../../deploy/dev/values-scatter.yaml) (three `api` and three `packages` replicas, the edge balancing every request on its own; the profile's worker pool `vuln` runs the queue of the scanning) and
   [values-vuln.yaml](../../deploy/dev/values-vuln.yaml) (`vulnerabilities.sources.osv.base_url` and `kev.url` at the Service `osvstub`, `public_upstreams` with `npmstub.quader.svc` and
   `nugetstub.quader.svc` next to the public hosts, and the malware scanning on as an installation without internet: `malware.database.source: repository`, so no
   updater `malware-updater-freshclam`, its database in `e2e/clamav-db`, which `TestVuln_R_MAL_030_TheRealClamdFindsTheTestsMarker` fills, Q-MAL-90; and the image scanning on, which every other profile
   switches off, Q-HA-382; `up.sh` loads the test image of `test/e2e/clamav`, built on ClamAV's pin, into the nodes as `quader-e2e-clamav:dev` and the analyser's image of `TRIVY_IMAGE` as `quader-e2e-trivy:dev`, which
   `trivy.image` of values-vuln.yaml names, so no node pulls either from Docker Hub, and waits for every Deployment but the malware scanner); two `worker` replicas come from [values-dev.yaml](../../deploy/dev/values-dev.yaml), which switches both advisory sources off (`vulnerabilities.sources.osv.mode` and `kev.mode`: no test cluster reaches the public hosts, and the npm audit default is `forward` again, which the npm matrix expects); `values-vuln.yaml` turns them back on at the stub and switches the three scheduled syncs (`maintenance.tasks.vuln-sync-osv`, `vuln-sync-osv-full`, `vuln-sync-kev`) off, so that a request the source sees in a test's window is one the test caused (finding 14); the tests start each sync through the task API, which runs a disabled task. The profile is returned to `default` at the end of the run.
2. The three upstreams are reset (the source's dataset back to its fixture, the counters and modes of the npm and NuGet upstreams).
3. The repositories (`ensureRepo` creates them or brings them to the settings; keys another suite defines differently, `npm-all` and `nuget-all` of the CI tests, get their members again).
   After the last patch `awaitChangesApplied` waits until every replica's `quader_cluster_applied_epoch` of the areas `repo_config`
   and `claims` reaches the epoch the database holds (Q-HA-570), so no replica decides with the old settings, members or claims:

   | Repository | Class | Setting that matters |
   |---|---|---|
   | `npm-local` | local | `vulnerabilities.matchPublicAdvisories: always` (it holds public packages: its claims serve routing only) |
   | `npm-vuln-internal` | local | the default (`auto`); holds the manual claim `@acme/*` (scope `global`), so `@acme/ui` is an internal name |
   | `npm-remote` | remote, over `npmstub` | the defaults; its host is in `public_upstreams` (R-VULN-010) |
   | `npm-all` | virtual | `npm-local`, `npm-remote`, deployment target `npm-local` |
   | `nuget-local` | local | `matchPublicAdvisories: always` |
   | `nuget-remote` | remote, over `nugetstub` | `nuget.vulnerabilityInfo: off`: its data comes from `nuget-local` (R-VULN-018) |
   | `nuget-remote-open` | remote, over `nugetstub` | `vulnerabilities.blockMalicious: false`: a malicious version restores, so the audit has a version to warn about |
   | `nuget-all` | virtual | `nuget-local`, `nuget-remote` |

4. One package per client row and per SDK for everything a test changes (Q-VULN-59): `e2e-vtri-<run>-<row>` for the eight npm rows, `E2e.Vtri<run>.L8|L9|L10` for the three SDKs,
   `…-replicas` and `…-valkey` for the replica tests, `e2e-vmal-<run>-mal` and `-malv` with a `MAL-` record for the switch of `blockMalicious`, and `…-pub` for the publish test. The package
   goes to the upstream (`/-/stub/publish`) and its record to the source (`POST /-/stub/records`: `GHSA-e2e-<run>-<label>`, version 1.0.0 affected, 1.0.1 fixed, CVSS 3.1 high). The
   fixed names of the source (`quader-test-vuln`, `quader-test-mal`, `quader-test-alias`, `Newtonsoft.Json`, `Contoso.Json.Codecs`) are only read.
5. A full synchronization (`vuln-sync-osv-full` with `acceptShrink`: a drain run of the long set leaves 100,000 records behind) through the task API, waited for with the job table and the
   evaluation (`vuln_pending_evaluation` empty, no `vuln-evaluate` queued or running).

The three failure-suite tests of the former set `mirror-long`, now in `npm-ha` (`npm_ha_worker_pool_fault_test.go`) had their first run in the nightly run 42177273488; what it found is in [the findings of the mirror tests](#findings-of-the-mirror-tests) (its last three rows). Of their pass conditions only the pod crash has been shown to pass so far (197 s: the pass progressed again 1 min 30 s after the loss, 100 tarballs served, none twice, 15 installs during the loss, none failed). The fixes of the last three findings were made from that run's logs and artifacts and have not run on a cluster yet (the local kind cluster was held by another run); the node-loss, 429, 503 and failover scenarios have still to pass once.

The environment is built once, so one failed request of the setup fails every test of the set. Its administrator client waits out a `429` of the write class as the answer's `Retry-After` says (`withPacedWrites`, at most five times): on an idle host of many cores the setup sent more than the class's burst (R-API-016: 50, then 10 a second) and every test of the set failed on a refusal no test was about. The setup's requests to the three upstreams and its readiness pings on every packages
replica go through kubectl port-forwards, and each is repeated on a new forward after a transport error ([the control clients and a broken forward](#m1-tests): the publishes to the
upstreams with the read-back of a 409, the rest because it is idempotent); its requests through the edge are sent once.

The npm client of a row is the one of the [matrix](#the-npm-client-matrix) (`npmClient`), the NuGet client the one of [The NuGet tests](#the-nuget-tests) (`nugetClient`), so the clients are
configured by the snippets of the setup API and the counting is the upstreams'.

The `.NET 8` and `.NET 9` SDKs are in the [NuGet clients image](#the-nuget-clients) next to `.NET 10` (`E2E_NUGETCLIENTS_SDK8_IMAGE`, `E2E_NUGETCLIENTS_SDK9_IMAGE` of
[tools/versions.env](../../tools/versions.env): the Dockerfile copies the SDK, its runtime and its host resolver from the pinned images). A project picks one with a `global.json`
(`rollForward: latestFeature` of `<major>.0.100`) and sets `DisableImplicitFrameworkReferences`, so the restore needs no targeting pack and no package outside the repositories under test.

### The tests

Every test runs against the one environment; the npm rows and the SDKs run side by side (`t.Parallel` per row, the group of a phase ends when every row has).

| Test | Criterion | What it does |
|---|---|---|
| `TestVuln_SetupSurvivesABrokenForward` | R-VULN-029 (the harness) | runs first and needs no environment: kills the kubectl process of forwards of its own to the npm and NuGet upstreams and a packages pod. After the connection to it was accepted, a control call, a publish and a ping are repeated once on the new forward and answered; after the stub answered a publish (the answer dropped, the client sees `EOF`), the repeat's 409 is accepted when the stub lists the version that was sent (npm and NuGet) and refused when it lists other dependencies; a 409 without a transport error fails |
| `TestVuln_R_VULN_017_NPMAuditThroughEveryRepository` | R-VULN-017, E4b.5 | each row installs `quader-test-vuln@1.0.0` (through `npm-all`, cached in `npm-remote`) and `quader-test-alias@2.0.0` (`npm-local`), then `npm audit`, `pnpm audit` or `yarn npm audit` through `npm-local`, `npm-remote` and `npm-all`: exit non-zero, both advisories reported (Yarn 4 audits a tree per repository, below); pnpm 10 and Yarn 1 are `not applicable` with the reasons of Q-NPM-65; the npm upstream and the source saw no request during the audits |
| `TestVuln_R_VULN_017_NPMAuditBody` | R-VULN-017 | the wire: a tree with `@acme/ui` (claimed), `quader-test-mal`, `quader-test-vuln`, `quader-test-alias`, through every repository and two replicas: the malicious advisory is `critical` with `CWE-506`, `@acme/ui` is withheld and the `npm-notice` says `1 internal name`, both replicas answer the same bytes, the legacy endpoints answer `501`, no request upstream |
| `TestVuln_R_VULN_015_NPMBlockedInstallMalicious` | R-VULN-015, R-VULN-016, E4b.4 | every row: `install quader-test-mal@1.0.0` through `npm-all` fails with `403` (npm: `E403` and the text `Quader blocked … malicious package (MAL-2026-1234)`), nothing in `node_modules`; then on the wire `403`, `no-store`, `vulnerability_blocked` and the text, no tarball request at the npm upstream, no item stored |
| `TestVuln_R_VULN_015_NPMBlockedInstallInTriage` | R-VULN-015, R-VULN-016, E4b.4 | every row: install a package of its own (finding `needs_triage`), confirm and block the finding through the API, wipe the client's installed packages and caches (pnpm's store below `$HOME/.local` too), `install` and the lockfile install (`npm ci`, `--frozen-lockfile`, `--immutable`) fail with `403` and no retry; lift the block (`blocked` to `confirmed`): the install succeeds; the upstream served the tarball once |
| `TestVuln_R_VULN_018_NuGetRestoreAudit` | R-VULN-018, E4b.5 | each SDK: `dotnet restore` of `Newtonsoft.Json 13.0.1` reports `NU1903` with `https://github.com/advisories/GHSA-aaaa-aaaa-0101` through `nuget-all`, and through `nuget-remote` with `nuget-local` as a second source; through `nuget-remote` alone it reports nothing; the malicious `Contoso.Json.Codecs 1.0.0` through `nuget-remote-open` reports `NU1904`; `<NuGetAuditSuppress Include="<url>" />` removes the warning |
| `TestVuln_R_VULN_015_NuGetBlockedRestoreInTriage` | R-VULN-015, R-VULN-016, E4b.4 | each SDK: restore of a package of its own through `nuget-remote`, confirm and block the finding, restore with the packages folder and the HTTP cache removed fails with the `403`, lift, restore succeeds; and on the wire the refusal is one line `vulnerability_blocked: Quader blocked …` as `text/plain`, `no-store` |
| `TestVuln_R_VULN_018_NuGetVulnerabilityInfoOnTheWire` | R-VULN-018 | on every replica: `nuget-remote` (off) lists no resource and answers `404`, `nuget-local` and `nuget-all` list `VulnerabilityInfo/6.7.0` with the one entry `quader`; the page is keyed by lowercased IDs with the severity, url and interval of the rule, has the same `ETag` on every replica and answers `304` |
| `TestVuln_R_VULN_027_AcrossReplicasAndWithoutValkey` | R-VULN-027, R-VULN-002, E4b.8 | clients dialing a replica each: a block set through A refuses B on GET, HEAD, a conditional request and a Range request; a dismissal through A lifts it at B's next request; `blockMalicious` through A is in force on B within 2 s both ways; the same with Valkey stopped, and a sync triggered through the task API starts within `jobs.poll_interval` plus 1 s |
| `TestVuln_R_VULN_011_PublishEvaluatesInTheCommit` | R-VULN-011, R-VULN-001 | `npm publish` to `npm-local` through `npm-all`: the finding is there at the first read, through six requests on several replicas |
| `TestVuln_R_VULN_041_R_VULN_046_AnImagePushedToALocalRepositoryIsAnalysedAndDetectedByAScannerPod` ([vuln_scanner_test.go](../../test/e2e/vuln_scanner_test.go)) | R-VULN-041, R-VULN-048, R-VULN-049, R-HA-065, R-HA-066, R-HA-070, Q-HA-378, R-OPS-048, Q-OPS-225, Q-VULN-205, R-VULN-046 | uploads the fixture database (`internal/vuln/imagescan/testdata/grype/db`: an archive of 5 KB and its listing) to the generic repository `e2e/scanner-db`, which the profile names (`vulnerabilities.images.database.repository` in values-vuln.yaml), runs `vuln-sync-grype-db` and waits until the loader of every scanner pod (the container `database`) logged the load of that digest. Then it pushes an image of about a kilobyte (the package database of Alpine 3.12 with four packages, and a file naming the run) through the registry API, no client image, and runs `vuln-image-scan`: within a minute `vuln_image_sbom` holds the manifest's digest, within two more the image is `scanned` under the fixture database with `CVE-2020-28928`, `CVE-2021-28831` and 4 packages. The worker reached the scanner over `<fullname>-vuln-scanner-grype` and the scanner pulled from `<fullname>-packages-scan`, both with mutual TLS and admitted by the policies of R-HA-042. Then the live spec of a scanner pod: no service-account token; below `/var/run/secrets/quader/` only `tls/ca.crt`, `tls/tls.crt` and `tls/tls.key` of the Secret `quader-tls-vuln-scanner-grype`; no init container; the containers `quader` and `database`, which mount `grype-db` at `/var/lib/quader/scanner-db` read-only and read-write (the image has no shell, Q-HA-342). Last, every scanner pod of both kinds is listed under its kind, an image scanner `ready` with the versions of the libraries in `cmd/quader-grype/go.mod`, the eight digits of the readers' fingerprint and the revision of Quader's settings (Q-VULN-64180), and with the fixture archive's digest and build time as its database. The profile sets `vulnerabilities.images.scan_delay: 0s`, so the pushed image is due at once |
| `TestVuln_R_MAL_030_TheRealClamdFindsTheTestsMarker` ([vuln_malware_test.go](../../test/e2e/vuln_malware_test.go)) | R-MAL-030, R-MAL-002, R-MAL-012, R-MAL-015, R-MAL-016, R-HA-068 | the malware scanning of the profile (Q-MAL-90): deploys `dbtest.Signed`'s containers (signed with the tests' fixed key, which the image's task trusts: [The image of the end-to-end legs](#the-image-of-the-end-to-end-legs)) as `main.cvd` and `daily.cvd` (the body signature of the tests' marker `clamdtest.Malware()`, never EICAR, Q-MAL-65) to `e2e/clamav-db` as an installation without internet deploys the files of cvdupdate, runs `malware-sync-db` and waits for both malware scanners, whose loaders write the files and start `clamd` of the test image [test/e2e/clamav](../../test/e2e/clamav/Dockerfile), which reads them as `.cud` (the product refuses a `.cud`, Q-MAL-82). Then a file with the marker is refused `403 malware_found` through `/files/` and a clean one served; npm 11 publishes a package whose `index.js` holds the marker to `npm-local` and, its cache wiped, installs nothing of it (the real `clamd` finds the marker inside the tgz); a RAR 5 archive behind a line of a script is `infected` by the hash of its file (Q-MAL-116770); with Only checked artifacts on, the first download of a tarball the npm test upstream just published is answered after its scan (the held fill of R-MAL-015, the verdict older than the answer, read without comparing clocks). No client image of its own, files of bytes. First run on 2026-11-21 on a kind cluster of the development machine: the scanners were ready 10.3 s after the version was recorded, the three checks took 0.4 s, 2.1 s and 0.3 s |
| `TestVuln_R_VULN_010_ClaimedNamesAreInternal` | R-VULN-010 | `@acme/ui` in `npm-vuln-internal` has no finding although the source holds a `MAL-` record for it, is listed as a claimed-name match and downloads |
| `TestVuln_R_VULN_011_R_VULN_018_AnAdvisoryAppearsLate` | R-VULN-011, R-VULN-018 | `quader-test-late@2.0.0` cached in `npm-remote`; the `late` toggle of the source and one sync: the finding exists, and the page of the NuGet clients has a new `ETag` on every replica; again with Valkey stopped for a new NuGet advisory |
| `TestVuln_R_VULN_022_Journeys` | R-VULN-022, R-VULN-023, E4b.6 | [web/e2e/vuln](../../web/e2e/vuln) with axe: the report with its filters and the dismissal, the bulk triage, the CSV, 390 px, a reader without selection, the package page with its tab, the block and the lift, the sources screen and the advisory page |
| `TestVulnLong_R_VULN_004_FullSyncDrainedMidRun` | R-VULN-004, E4b.1 | the source holds 100,000 filler records and the import takes 2 s a batch (`throttleImport`, Q-VULN-133); `vuln-sync-osv-full` runs on a worker; once it has committed batches the node is drained (the PostgreSQL primary is moved away first): the job runs on a second worker (so it was released and queued again; the queued state is logged when the one-second sampling sees it), its attempt is unchanged (a queued job shows one less), the second run starts at or after the checkpoint, the ecosystem holds every record; the pool `vuln` of the profile has a grace period of 30 s so that the release is due 14 s after the signal (Q-VULN-92) |
| `TestVulnLong_R_VULN_027_ClientsWithValkeyStopped` | R-VULN-027, E4b.8 | the tests above that drive clients (audits, the endpoint's body, the blocked installs and restores, the NuGet resource) once more with Valkey stopped |
| `TestVulnLong_R_VULN_011_SwitchoverDuringEvaluation` | R-VULN-011, R-HA-052, E5.13 | the repository `npm-vuln-bulk` stores 20,000 packages with four versions each (0.9.0, 1.0.0, 1.0.1, 1.1.0), seeded in the tables under the names of the source's filler records; a full sync imports the 20,000 filler records (introduced 0, fixed 1.0.1), which queues them all; once the `vuln-evaluate` job has committed batches, `failover.sh` switches the PostgreSQL primary over. The job ends `succeeded` (a later attempt is allowed and logged); the findings of the repository are exactly the 40,000 of the two affected versions of every name (missing and unexpected computed with `EXCEPT` against the rule, not counted), no identity exists twice, every finding has exactly one `detected` event, nothing waits in `vuln_pending_evaluation`, no finding lacks its package or version |
| `TestVulnLong_R_VULN_015_BlockHoldsDuringFailures` | R-VULN-015, R-VULN-016, R-VULN-027, R-HA-059, R-HA-052, E5.13 | four versions are probed through the edge by one loop each, 10 requests a second as GET, HEAD and Range GET in turn, with the replica named in `X-Quader-Replica`: the tarball of an npm version and the `.nupkg` of a NuGet version, each blocked in triage after its cache fill, and the tarball of `quader-test-mal` and the `.nupkg` of `Contoso.Json.Codecs` (malicious, never stored). Three faults, each after 10 to 20 s of probing and followed by 30 to 40 s: the drain of the node of variant A (R-HA-059; the PostgreSQL and Valkey primaries are moved away first), `valkey-failover.sh`, `failover.sh`. Every answer is `403` (the GET with `vulnerability_blocked` in the body); a `200`, `206` or `304` is a breach of R-VULN-015, any other status or a transport error a failed request; the drain's probes reach the three `packages` replicas and the replacement of the drained one |
| `TestVulnLong_R_VULN_015_BlockHoldsThroughDrainVariants` | R-VULN-015, R-VULN-016, R-VULN-027, R-HA-059, E5.13 | the same four versions (a label of their own, `variants`) and the same probes, from 20 s before the drain until 40 s after `drain.sh` returned, through drain variants B, C and E of [the harness](#drain-variants-b-to-e), one subtest each: B (the Valkey primary and a Sentinel; the primary change reaches every replica that ran through, none turns unready), C (the PostgreSQL primary; CloudNativePG has requested the switchover before the eviction), E (a running backup pod; the backup Job completes with `backoffLimit` 0). Every answer is the refusal from a replica, the requests reach the three `packages` replicas and the replacement of the one on the node |
| `TestVulnPooler_R_VULN_015_BlockHoldsThroughDrainVariantD` | R-VULN-015, R-VULN-016, R-VULN-027, R-HA-058, R-HA-059, E5.13 | set `vuln-pooler` only: the cluster runs the transaction-mode poolers (`database.pooler.mode: transaction`, two ready pooler pods on two nodes, checked first and failing otherwise); the same probes through drain variant D, the drain of a node with an instance of the request pooler |
| `TestVulnLong_R_VULN_004_FullSyncWorkerKilledMidRun` | R-VULN-004, E5.13 | the source holds 60,000 filler records; once the full sync has committed batches (the job is read as running once more right before the kill) the container's process is ended with SIGKILL through the node's container runtime (`sigkill` of E0.6; a deleted pod, even with `--grace-period=0 --force`, gets SIGTERM, drains and releases the job): the reaper ends the job `failed` with `attempts_exhausted` within the lease plus a poll (MaxAttempts is 1, a killed worker releases nothing, so this is not a resumption); the next full run succeeds, the ecosystem is `complete` and holds the source's records, the advisory table agrees with the state, `vuln_sync_touched` is empty, the evaluation catches up |
| `TestVulnLong_R_VULN_026_RestoreKeepsBlocksAndTriage` | R-VULN-026, R-VULN-013, R-VULN-015, R-BAK-004, R-BAK-022, R-HA-054, E5.13 | the restore drill (Q-VULN-125 to Q-VULN-127), see [below](#the-restore-drill-of-the-vulnerability-data) |

Yarn 4 fetches the package document of every package it audits from the registry it audits through (`YN0035`, a `404` of `npm-local` for a package only `npm-remote` holds), so its trees are per repository, each of what that repository
holds; npm and pnpm audit one tree through all three.

### The restore drill of the vulnerability data

`TestVulnLong_R_VULN_026_RestoreKeepsBlocksAndTriage` ([vuln_restore_test.go](../../test/e2e/vuln_restore_test.go), decisions Q-VULN-125 to Q-VULN-127) restores a backup of the installation under test into the
namespace `quader-restore` and judges the vulnerability data before and after the restored installation's first synchronization. It needs the fixture of `vulnFx` and the Job and restore helpers of the backup tests, not the
profile `backup`. `t.Setenv("QUADER_RESTORE_PROFILE", "vuln")` makes [restore-ns.sh](../../deploy/dev/restore-ns.sh) layer [values-restore-vuln.yaml](../../deploy/dev/values-restore-vuln.yaml): the test advisory source and the test
upstreams of the main namespace, the three scheduled syncs off, two `packages` replicas; each replica is reached through a port-forward of its own and its `X-Quader-Replica` is checked. The restored installation has the
source's base URL and the dev CA like every drill ([Q-BAK-60](../spec/backup-and-restore.md#q-bak-60--e512s-ci-bullets-run-in-the-backup-and-restore-of-testbackupjournal-with-the-issuer-double-started-by-the-set-against-a-restored-installation-configured-like-its-source)).

Twelve packages (npm through `npm-remote`, one NuGet through `nuget-remote`, version 1.0.0 cached before any record exists) are put into the states of the table in Q-VULN-126: `rb`, `rn` blocked, `rd` dismissed, `rm`
malicious and open, `jb`, `js` blocked after the snapshot (journaled; `js` lifted again), `jl` lifted and `jd` dismissed after it (not journaled), `cw` withdrawn, `cn` and `cm` new in the source, `cr` resolved at the snapshot
and re-detected blocked after it. The backup Job is made from the CronJob; the test waits until `revocation_outbox` is empty (the journal is shipped) before it restores. Subtests, in order: the six transient tables are empty;
the restore's output lists the blocks of `jb` and `js` as applied and `js` has a history row without a principal that names the entry; before the first sync every restored block refuses on both replicas (GET, HEAD, Range), the
dismissed version is served with its cached bytes, `cw` stays `needs_triage`, the npm audit answers `503` and `nuget-local` lists no vulnerability resource; the findings keep their IDs and history, their revisions are the
source's plus 2^32 and the source's `ETag` answers `412`; the first `vuln-sync-osv` imports both ecosystems completely with the source's record counts and requests the full evaluation; afterwards the blocks stand on both
replicas, `cw` is resolved `advisory_withdrawn`, `cn` has one new finding, `cr` and `cm` are refused, the audit answers `200` and the vulnerability page has the same `ETag` on both replicas. `cr` (re-detected blocked after the snapshot) and `cm` (a malicious record added after it) are refused before the first sync, because the evaluation's blocks are journaled (Q-VULN-130) and the replay restores them, `cm` as a finding it creates (Q-VULN-131). The installation is removed when the test ends, because the drains of the variants select pods of every namespace.

### Running it

```shell
make image-e2e VERSION=dev && make dev-up   # the tag e2etestkeys: the malware database is signed with the tests' key
make e2e SET=vuln          # the short set: the profile, the upstreams, the clients and the tests (about 20 minutes)
make e2e SET=vuln-long     # the drain of a full sync, the client tests with Valkey stopped, and the scanning under the failure suite (E5.13)
QUADER_E2E_RUN='^TestVulnLong_R_VULN_015_BlockHoldsDuringFailures$' make e2e SET=vuln-long   # variant A and the failovers
QUADER_E2E_RUN='^TestVulnLong_R_VULN_015_BlockHoldsThroughDrainVariants$' make e2e SET=vuln-long   # variants B, C and E
QUADER_E2E_RUN='^TestVulnLong_R_VULN_026_' make e2e SET=vuln-long   # the restore drill
make e2e SET=vuln-pooler    # variant D on the cluster without the poolerss; leaves the cluster in the pooler overlay until the next make dev-up
QUADER_E2E_REUSE_CLIENTS=1 make e2e SET=vuln QUADER_E2E_RUN='^TestVuln_R_VULN_017_'   # one test; client pods that are running stay
```

The journeys need `npm ci` in `web/` and `npx playwright install chromium` (CI: `.github/scripts/playwright-install.sh chromium`), like the journeys of E1.11; `QUADER_E2E_PLAYWRIGHT_ARGS` narrows them (`-g <title>`). The
node of `vuln-long` that is drained must not host the PostgreSQL primary: the test moves it first. CI: job `e2e-vuln` of Test and Release runs the set `vuln` when the push changes
the scanning's paths ([releasing.md](releasing.md#which-e2e-legs-a-change-runs)), job `e2e-vuln` of HA and Performance (nightly) runs both sets.

### Findings of the vulnerability tests

| Finding | Cause | Fix |
|---|---|---|
| The drain of the long set made the next tests fail: the full sync ended `shrink_refused`, the packages of the run were gone | the drained node hosted a stub pod; the stubs keep their dataset in memory, so the restart brought the fixture back | the three stub Deployments run on the control-plane node, like the client pods |
| The tests after the drain found no findings | the source's reset after the drain removed the records of this run's packages | the run remembers its records and adds them again before the synchronization that follows the reset |
| The audit saw a request at the npm upstream | npm fetches the document of every flagged package; a replica that has not cached the (negative) answer asks the upstream | the audit test warms the documents through every replica first and then asserts no request of any kind; the long run needs the same |
| The bulk dialog of the report failed axe: `color-contrast`, `#5b6270 on #d4d7dd, 4.25` | the first field of the dialog opens under the pointer that clicked "Change status"; the hover layer darkens the filled field and the label in `on-surface-variant` falls under 4.5:1 (the dark scheme measures 4.47) | At the time `--mat-form-field-filled-hover-label-text-color: var(--mat-sys-on-surface)` in `main.scss`; the filled Material field is gone (Q-UI-126), the label is above a plain field. `expectAccessible` names the colours it measured |
| The package journey of the UI package waited for `Vulnerabilities (1)` and found 2 | the tab counts the repositories: `quader-test-vuln` is cached in `npm-remote` by the client tests of the same cluster | the journey uses `quader-test-cvss`, which no other test touches; the local repositories of the journeys declare `matchPublicAdvisories: always`, because the first publish of a name makes an automatic claim and a claimed name of a repository without the setting is internal (R-VULN-010) |
| The dismissal step of the first journey found two elements for `Not exploitable` | the detail's `dd` and the history row | the locator is the definition |
| `dotnet restore` of the .NET 8 SDK failed with an IOException on `NuGet-Migrations` | NuGet runs its migrations once per HOME under a named mutex, and the runtime of .NET 8 cannot create one in the pod (the cause was not investigated; the directories the .NET 10 runtime makes for its shared memory do not help); .NET 9 and 10 can, and a restore that finds the marker `$HOME/.local/share/NuGet/Migrations/1` takes no mutex | the entrypoint of the clients image writes the marker (an empty file) |
| A virtual repository of another suite had other members | `npm-all` and `nuget-all` are keys of the CI tests (`npm-internal`, `nuget-internal` as members); a create that answers 409 changes nothing | `ensureRepo` sets the members again; the claimed scope lives in `npm-vuln-internal`, not `npm-internal` |
| A blocked restore and a blocked `pnpm add` succeeded | the SDK's global packages folder and pnpm 11's store below `$HOME/.local` still held the version | the scenarios remove them (`rm -rf packages obj httpcache`, `wipeAll`) |
| The findings filter `package` found nothing for a NuGet ID with capitals | the findings carry the normalized (lowercase) name and the filter compares it as it is | the tests filter with the lowercase ID; reported as a product observation |
| A scanner pod of the profile stayed `Init:ImagePullBackOff` on two nodes (2026-11-21, a local cluster only) | before the set, a measurement had switched the image scanning on in the default profile, so the kubelets of those nodes pulled `docker.io/aquasec/trivy` by digest; the kubelet of Kubernetes 1.37 keeps a record of each image it pulled with the names it was pulled under (`/var/lib/kubelet/image_manager/pulled`, the check of pulled images' credentials), and asked for the same image ID under `quader-e2e-trivy:dev`, which `kind load` had imported, it pulled to verify that name, which no registry serves | none in the suite: a CI leg's nodes never pull the analyser by its registry name before `up.sh` loads it. On a cluster that did, remove the record of that image ID on the node and restart its kubelet, or delete the cluster |
| The set `vuln-pooler` ended before its first test: `kind load of quader-e2e-clamav:dev failed`, `ctr: content digest sha256:6496...: not found` (nightlies 45008950010 and 45393443385, `large` runners) | the runner's Docker 29 keeps images in its containerd store: the pull of `CLAMAV_IMAGE` by the digest of its index kept the index and the host's platform, `docker save` wrote the index, and `kind load docker-image` imports with `ctr images import --all-platforms`, which needs every platform the index names; `TRIVY_IMAGE` fails the same way. A Docker with the older image store saves the one platform it pulled, so the development machine never showed it | `up.sh` saves each of the two images for the nodes' platform alone (`docker save --platform linux/<arch>`, the platform's manifest the archive's target) and loads the archive with `kind load image-archive`. Checked in a `docker:29.9.3-dind` container with its containerd store on 2026-11-24: the plain save of either pin fails `ctr images import --all-platforms` with the missing platform's digest, the save for one platform imports |
| The scanner's case found no analysis within a minute | the image was pushed and the task run at once, and the scan of a new manifest waits `vulnerabilities.images.scan_delay` (30 s); the task found nothing due, and the scheduled run five minutes later analysed it | the profile sets `scan_delay: 0s`; the case logs the scan row (`not_before`, state, code) when it fails. Since Q-VULN-268 a run that finds nothing due runs again when the manifest is due, so the delay alone no longer sends the image to the schedule |
| Every test of the set failed on `create service account e2e-nuget: 429 rate_limited` | the setup's administrator writes, sent at the pace of an idle host of 20 cores, passed the burst of the write class (R-API-016: 50, then 10 a second) | the setup's client waits out a `429` as its `Retry-After` says (`withPacedWrites`) |
| A second run of the set on one cluster failed the journey `16-security-dashboard`: three checkboxes `Security journey` in the project filter | each run creates a project with that display name, and the projects of the two earlier runs on that cluster were still there (why was not investigated) | none: a run of the set starts on a fresh cluster in CI; run it once per cluster, or delete the projects of earlier runs |

### Findings of the first runs of the restore drill and the variants (E5.13)

| Finding | Cause | Fix |
|---|---|---|
| The restore Job failed: `proxy.outbound.tls.ca_files: open /var/run/secrets/quader-dev/keycloak-ca.crt: no such file` | the Job checks the key at start, and the global `extraVolumes` reach the Deployments only (Q-HA-149) | the Jobs take volumes of their own values: `backup.extraVolumes`, `restore.extraVolumes` and `postRestore.extraVolumes` (with the mounts); `values-restore.yaml` and `values-dev.yaml` set the CA volume for them; `TestR_HA_030_BackupSecrets` asserts that each Job gets only its own list. Since `trustedCA` (R-HA-043) mounts the CA bundle in every pod of the release, the Jobs included, the dev values use it and carry no CA volume of their own |
| After the restore the `packages` pods answered `404` to the publisher's token | the replay window starts at the newest audit event, before the snapshot, and replays `authz.policy.updated` entries the database already holds; the journaled selector of kind `key` carries a key and a class that the stored row does not, so the update never matched and was suspended, which cleared the policy's entries | `canonicalSelector` in [journal_replay.go](../../internal/authz/journal_replay.go) compares and writes only what a kind stores (`TestR_AUTHZ_031_APolicyUpdateAlreadyInEffectIsNotSuspended`) |
| Variant B, once in four runs (2026-11-08): the counter of every replica stayed 0 and 0 | the evicted Valkey primary (the Valkey pods use `emptyDir`, so the pod is rescheduled at once) can return before Sentinel's `down-after-milliseconds` (5 s) fires, and then no failover happens; the next two runs failed over and passed | the test names the case: "variant B caused no failover: the evicted primary returned before down-after-milliseconds" when the Sentinels name the same primary before and after; the condition is unchanged |
| Variant C failed twice, once with the order and once with a hanging drain | the old primary pod was marked for deletion 0.6 to 3 s before `.status.currentPrimary` changed (the operator admits the eviction once the switchover is requested); and an installation left in `quader-restore` by `TestBackupJournal` held the drain on its PodDisruptionBudget | the condition is the request before the eviction, read from `targetPrimaryTimestamp` and the pod's `deletionTimestamp` (Q-HA-172); `prepareVariantDrain` removes `quader-restore` first |
| `cr` came back `blocked`, not `resolved` | the replay window also holds the block that preceded the resolution, and the evaluation's re-detection is journaled | `cr` is judged `blocked` before the first sync (Q-VULN-126) |
| Variant B could not find a node with the Valkey primary and without the PostgreSQL primary | the first picker moved one primary and then the other back | one picker for B and C that moves the other primary away, then its own |
| Variant E exceeded 15 minutes | at 256 KiB/s the copy restarts in the second pod and covers the whole installation | 512 KiB/s |

### Findings of the first runs of the failure suite (E5.13)

The nightly run 42177273488 failed `TestVulnLong_R_VULN_011_SwitchoverDuringEvaluation` and `TestVulnLong_R_VULN_004_FullSyncDrainedMidRun`; the causes and their fixes:

| Test | Cause | Fix |
|---|---|---|
| `R_VULN_011` | the seeding built `quader-test-filler-` names with `lpad(i::text, 4, '0')`, which cuts the numbers 10000 to 19999 to four digits: a duplicate key on the 10,001st package. The same cut was in the expected advisory identifier | the number is padded to `greatest(4, length)`, as the source's `%04d` (Q-VULN-93) |
| `R_VULN_004` drained | the sync got faster (Q-VULN-90, Q-VULN-91): 100,000 records in under a minute, and a worker keeps its jobs until 44 s after SIGTERM (`internal/app/shutdown.go`, 60 s grace), so the job finished on its worker | the pool `vuln` of the profile `vuln` has a 30 s grace period: release 14 s after SIGTERM (Q-VULN-92) |
| `R_VULN_004` drained, on kind after that | a product defect: the statement of the alias closure took 13 s for 2,000 names against 50,000 rows that no ANALYZE had seen (63 s against 231,012), hit the statement timeout and ended the sync `database_timeout`; the performance run V-1 failed the same way | the statement looks the names up by construction (Q-VULN-94), integration test `TestR_VULN_028_TheGroupRowsRoundDoesNotDependOnTheStatistics` |
| `R_VULN_011` once | the first write after the fixture was answered 429: the fixture's writes fill the write class's window of 5 s | `buildVulnEnv` waits one window after its last write |
| `R_VULN_004` drained and killed, run 42571414393 on a CI runner | the drained test relied on the speed of the cluster: the 100,027-record run succeeded during the PostgreSQL switchover before the drain. The killed test deleted the pod with `--grace-period=0 --force`, which is no kill: the kubelet sends SIGTERM, the worker drains and releases the job with its attempt unchanged, another worker completes it (`succeeded`, attempt 1, 47 s later on the runner, 69 s locally with a throttled import); the job system was right | the drained test throttles the import with a statement trigger on the advisory table (`throttleImport`, 2 s a batch: at least 200 s on every runner) and reads the job as running right before the drain; the killed test ends the process with `sigkill` and reads the job as running right before it (Q-VULN-133) |

Measured on kind after the fixes: `R_VULN_004` drained 42 s (released at 14 batches, resumed at batch 86 by the second worker), `R_VULN_011` passes (the evaluation of 20,000 advisories ran on one worker, attempt 1, across the switchover; 40,000 findings). The other tests of E5.13 passed in the nightly run.

### Not covered by the vulnerability tests

- The reference lockfile's recorded public answer (R-VULN-017's first criterion, E4b.5): no recorded answer exists in the repository (H-494).
- Mode `repository` and the offline import (R-VULN-005), the fault cases of R-VULN-004, the matching corpus and the lifecycle's re-detection are the integration tier's.
- `pg_stat_statements` over 10,000 cached downloads (R-VULN-015) and the object-store GET counters of a late advisory (R-VULN-011): the e2e profile has neither.
- Drain variants under the full load are E5.9's ([The drain under the full load](#the-drain-under-the-full-load)).
- A worker killed mid-sync is not resumed (Q-VULN-89): the test asserts the specified outcome, a `failed` job and a clean next run; the failure `worker_lost` it leaves on the source is asserted in the integration area `vulnsync`.
- A Windows row and Visual Studio: the NuGet clients image is Linux.

## The mirror tests

Work package WP6b.6: the e2e tier of [R-REPO-059](../spec/repositories-and-proxy.md#r-repo-059--the-mirrors-test-suites) on the dev cluster with the real clients: exit criterion E6b.6 of the
[roadmap](../coverage/roadmap.md#phase-6b--remote-full-mirror) and the e2e criteria of R-REPO-055 (clients first) and R-REPO-058 (n replicas, without Valkey, during a drain). The
mirror is described in [mirror.md](mirror.md). A mirror is a feature of the formats, so the mirror tests are no set of their own
([Q-REPO-306](../spec/repositories-and-proxy.md#q-repo-306--the-mirror-tests-are-part-of-the-formats-and-of-the-nightly-ha-sets-the-worker-pool-is-added-by-the-tests)): the format side runs in the sets `npm`, `nuget`, `oci` and `access-long` (the browser journey), the engine under failure in the nightly sets `npm-ha`, `oci-long` and `nuget-ha`, and the install-time ratio of R-REPO-055 is enforced in `npm-ha-soak` (below). Decisions: Q-REPO-173 to Q-REPO-178 and Q-REPO-306 in the
[specification](../spec/repositories-and-proxy.md#q-repo-173--the-e2e-set-mirror-runs-in-a-profile-of-its-own-the-worker-pool-mirror-of-two-processes-the-three-packages-replicas-as-the-client-serving-ones).

```mermaid
flowchart LR
  subgraph quader["namespace quader"]
    c["client pods x3<br/>npm 11, dotnet 10<br/>(quader-e2e-npm-i, quader-e2e-nuget-i)"]
    p["packages x3 (scatter)<br/>the client-serving replicas"]
    w["worker pool mirror x2<br/>claims the queue mirror alone"]
    pg[("PostgreSQL")]
    vk[("Valkey: mirror_yield")]
    ns["npmstub<br/>registry.npmjs.org, replicate.npmjs.com"]
    gs["nugetstub<br/>catalog on"]
  end
  c -- "https, localhost:edge port" --> h["HAProxy Ingress<br/>round robin per request"]
  h --> p
  p -- "client fills" --> ns
  p --> gs
  w -- "passes: feed, catalog; background fills" --> ns
  w --> gs
  p -. "yield signal" .-> vk
  vk -. " " .-> w
  p --> pg
  w --> pg
```

### What is deployed

Each set starts the counting test upstream of its format (`npm`, `npm-ha`, `npm-ha-soak` the npm one, `nuget` the NuGet one, `oci`, `oci-long` the OCI one, `nuget-ha` both) and the three client pods of its format, and the first mirror test of the process calls `mirrorFx`
([mirror_env_test.go](../../test/e2e/mirror_env_test.go)), which does, once per run:

1. `up.sh` for the set's scatter profile (`scatter` or the `drain` of `nuget-ha`; [values-scatter.yaml](../../deploy/dev/values-scatter.yaml): three `api` and three `packages` replicas, the edge balancing every request on its
   own), then `up.sh` again with `QUADER_HELM_EXTRA=--set-json worker.pools=[...]`, the worker pools `vuln` of [values-dev.yaml](../../deploy/dev/values-dev.yaml) and `mirror` of two processes that claim the queue `mirror` alone (R-HA-062; a Helm value replaces a list, so it names both, and it lives in
   `mirrorPoolValues` of the harness). The two `worker` replicas of values-dev.yaml stay and claim every other queue. No profile carries the pool: it is on the release only in the tests that need it, so the pod counts the other tests of these sets assert are unchanged (Q-REPO-306). The state of the release is recorded (`mirrorPoolOn`, set by every `up.sh` run), `mirrorFx` asks for the pool on each call and `npmHAFx`, which the HA tests that count four workers call, asks for it off, so the order of the test files decides nothing between these tests (the sets without mirror tests never have the pool) ([Q-HA-294](../spec/ha-and-helm.md#q-ha-294--the-worker-pool-of-the-mirror-tests-is-a-state-the-tests-name-not-what-the-first-mirror-test-of-a-process-leaves-behind)). The three `packages`
   replicas are the client-serving ones; no process that serves clients claims the queue `mirror`. The profile returns to `default` at the end of the run (`TestMain`), and with it the pool goes.
2. The mirrors of an earlier, killed run are deleted, the test upstreams of the set are reset, and (when the npm test upstream is deployed) the names of the public registry are made to resolve to it
   (below). The service account `e2e-mirror` gets one token (`inherit`), and one read policy that grows with the repositories of the run.
3. 300 extra packages `e2e-mirror-<run>-NNN` (one version, 1.0.0) are published to the npm test upstream when it is deployed, so that the pass has work the install does not do; the HA tests publish names of their own beside them (`publishNames`, `e2e-mirror-own-<test>-<run>-NNN`).
4. A sampler reads the job table every 400 ms for the whole run (below).

The clients-first npm subtest adds its own readings while its pairs run ([Reading a slow install](#reading-a-slow-install)).

Every repository of the run carries the run's six hex digits (`npm-mirror0-<run>`, `nuget-mirror-<run>`, ...); a run removes what it created in `TestMain` (`mirrorTeardown`), where it also
removes the DNS rewrite and starts a test upstream a test left stopped.

**The public registry's name.** `feed` is offered only for `https://registry.npmjs.org/` (R-REPO-051) and its replication service is `replicate.npmjs.com`, a second host name of the stub
(`-replication-hosts`). `ensurePublicNPMNames` adds two `rewrite name exact` lines to the Corefile of CoreDNS (each ends with the comment `# quader-e2e-mirror`), restarts CoreDNS, and waits until a
client pod resolves both names to the ClusterIP of `npmstub`; the stub's certificate ([npmstub.yaml](../../deploy/dev/npmstub.yaml)) carries both names and the dev CA signs it (the test
also verifies it for each name). The remote's URL is then the real one. `restorePublicNPMNames` removes the lines again at the end of the process; a run that was killed leaves them
(`kubectl -n kube-system edit configmap coredns`: delete the lines with the marker, restart `coredns`), and the next run finds them and removes them. Nothing else in these sets
reaches the real registry. The tests that need no feed (`names`: the Valkey and the two-claimant tests) use the private URL `https://npmstub.<ns>.svc/`.

**The stub's open requests.** The counter of [test/stubkit](../../test/stubkit/inflight.go), in every counting stub, counts the requests being served at
once (from the moment the stub has counted one, its delay included, to the end of its handler; the control API and, for npm, the replication host are not counted) and keep the maximum since
the last reset: `GET /-/stub/inflight` answers `{"open","max","requests"}`, `POST /-/stub/reset` starts the maximum afresh. They count requests, not TCP connections (Q-REPO-175).

### Reading a slow install

The install-time ratio of R-REPO-055 misses on the nightly run without the artifacts saying why. The clients-first npm subtest therefore records, from its first pair to the
computation of the ratio ([Q-REPO-236](../spec/repositories-and-proxy.md#q-repo-236--the-next-reading-of-clients-first-records-the-databases-waits-the-standbys-lag-the-runners-pressure-the-tests-events-and-the-slot-wait)),
these records in the artifact directory (`.out/e2e/`, uploaded always by both workflows), all with wall times in UTC with milliseconds. The code is
[mirror_readings_test.go](../../test/e2e/mirror_readings_test.go); an instrument that fails is logged and never fails the test.

| File | Written by | Content |
|---|---|---|
| `clients-first-npm-events.jsonl` | `readings.event`, also logged by the test | per pair `baseline-created` (key), `baseline-ci-start`, `baseline-ci-end` (`duration_ms`: the timed window of the install, which lies inside the interval from `ci-start` to `ci-end`; the two events also cover the client's set-up and clean-up), `loaded-created` (key), `pass-requested`, `pass-started` (pod, packages filled), `loaded-ci-start`, `loaded-ci-end` (`duration_ms`, the same), `drop-start`, `drop-end`, `no-pass-running`; after the pairs `ratio` |
| `clients-first-npm-pg.jsonl` | one `psql` session on the primary (`kubectl exec`, application name `quader-e2e-readings`, started again at most 5 times after the first start when the exec ends; sessions left by an earlier run are ended at the start and the end), one sample every 250 ms | first line `settings` (`log_min_duration_statement`, `log_parameter_max_length`, `track_wal_io_timing`, `synchronous_standby_names`, `server_version`); a `log_min_duration_statement` of `-1` there means the cluster has no slow log (it was created before the setting; see [the local profile](local-profile.md)); then `sample`: `activity` (the sessions that are not idle and not waiting for work (wait event type `Activity`), counted by backend type, state, wait event type, wait event and the first 48 characters of the query; the sampler's own session left out), `replication` (sync state, write, flush and replay lag in ms, bytes the standby's flush is behind), `wal` (`pg_stat_wal`), `io` (`pg_stat_io`: every row that wrote, evicted or synced, the WAL rows among them with their write and fsync times; the counters run since the statistics were last reset and a clean restart of the server keeps them, so a window is the difference of two samples), `checkpointer` |
| `clients-first-npm-pressure.jsonl` | a goroutine of the test, once a second | what the test process sees: `/proc/pressure/cpu`, `io`, `memory` (`some` and `full`: `avg10`, `total`; these are the whole machine's, whichever cgroup reads them), the test process's own cgroup `cpu.stat` (`usage_usec`, `nr_throttled`, `throttled_usec`) and `cpu.pressure`, `/proc/loadavg`. That cgroup is the job's, not the kind nodes'. A file that does not exist (macOS, a runner without pressure stall information) is recorded once as a line `{"kind":"absent","file":...}` and not again |
| `clients-first-npm-nodes.jsonl` | a helper container (`docker run --rm --cgroupns=host`, the pinned tools image `INTEGRATION_TOOLS_IMAGE`, named `quader-e2e-readings-nodes-<cluster>`; the next start removes a leftover one first, the readings remove it when they stop, and a run that was killed leaves it until its loop ends after an hour), once a second; each block is stamped when it reaches the test | the root of the cgroup tree as the Docker daemon of the kind nodes sees it, which is the cgroup that holds the nodes: `cpu.stat` (`usage_usec`, `nr_throttled`, `throttled_usec`), `cpu.pressure` and `io.pressure`. On the `large` runner that daemon is the job's Docker-in-Docker container, so this is the CPU and IO of the cluster, the stubs and the clients together; absent files are recorded once |
| `clients-first-npm-cluster-logs/` | `deploy/dev/cluster-logs.sh`, called by the test | the logs of every pod of `quader`, of every other namespace with a pod of either chart, and of `ingress-controller`, whole and compressed; only when a loaded install took more than `installBudget` times the best baseline, whether the bound is enforced or only logged |

The cluster logs are taken at that point because the pool's processes, which ran the pass, exist until `TestMain` switches the profile back, and the cluster state of a failed
job is taken after that. The PostgreSQL pod's log holds the statements of the role `quader` above 50 ms (`log_min_duration_statement`, set on the role `quader`, so the operator's own statements, which run as `postgres`, never reach the log; bound values left out by `log_parameter_max_length`).

**Joining them.** The kind nodes, the test and the samplers share the host's clock, so a time in the events, a sample and a line of a pod log (`kubectl logs --timestamps`) are one
axis. An audit event carries the time of its transaction's last step and its log line is written after the commit, so their difference is the duration of the commit
(Q-BAS-52670). `slot_wait_ms` on the upstream record says whether a fetch waited for its slot (R-REPO-047).

| Pattern in the window of a slow install | Points at |
|---|---|
| `activity` with wait event `SyncRep` and a growing `flush_lag_ms` or `flush_behind_bytes` | the standby: every committing write waits for its flush (`ANY 1`) |
| wait events `WALSync` or `WALWrite`, and `fsync_time_ms` of the WAL rows growing | the primary's disk |
| wait event type `Lock` | commits that contend with each other |
| active backends with no wait event | CPU in the database |
| sessions `idle in transaction` | Quader between two statements |
| an autovacuum worker, or `num_requested` or `write_time` of the checkpointer growing | background work of the database |
| high `avg10` or a growing `total` in the pressure files, `nr_throttled` growing | the machine (the nodes file for the cluster's cgroup, the pressure file for the test's), not Quader |
| no statement above 50 ms in the primary's log while Quader measured the stall | the stall is not one slow statement: per-statement logging rules out only that. The time is then between statements (`idle in transaction` in the sampler) or spread over several (`active` backends) |

### The tests

| Test | Criterion | What it does |
|---|---|---|
| `TestNPMMirror_R_REPO_055_ClientsFirst/npm` | R-REPO-055, E6b.6 | the remotes are mirrors of `https://registry.npmjs.org/` (the stub), `limits.maxConcurrentFetches` 8, `mirror.concurrency` 4, `maxVersionsPerPackage` 1, `maxBytes` 4 GiB, so B = 2 and the bound is 8 + 3 − 1 + 2 = 12; the stub holds a document 20 ms and a tarball 120 ms. Three pairs, each on new remotes: `npm ci` of the reference project of [perf/npm/reference](../../perf/npm/reference) (707 packages, its lockfile's addresses pointed at the remote) through a remote whose mirror is paused (the baseline), then the same through a remote whose pass was requested and has filled packages (the pass lists 1,005 names: the 700 of the corpus and the 300 extras). The criterion is the median of the three loaded times within 120 % of the best of the three baselines, enforced with `QUADER_PERF_GATE=1` (the nightly job, on the `large` class since Q-REPO-211; per change the ratio is logged, Q-REPO-197, after Test and Release run 42111093693 measured 136 % on a GitHub-hosted runner with the open requests at 9 of 12) (the machine's speed without the pass: installs of 20 s and 23 s were measured among the 12 s ones when the host was busy, and a slow baseline must not make the pass look free); `quader_mirror_preempted_total` is logged over the three pairs and not asserted there, because a client no longer waits behind a fetch's commit (Q-REPO-235), so a fast install pre-empts nothing (Q-REPO-253); the pass is in a pod of the pool `mirror`, with the method `feed`. The last pass goes on to its end: `complete`, no failed package, at least 300 packages, each extra tarball served once, and the stub never held more than 12 requests open since that pass began. Its readings (events, PostgreSQL, runner and node pressure, cluster logs of a slow install) are described under [Reading a slow install](#reading-a-slow-install) |
| `TestNPMMirror_R_REPO_055_ClientsFirst/preemption` | R-REPO-055, Q-REPO-253 | the contention forced: 84 packages are published (`e2e-preempt-<run>-NNN`); a remote of the private stub takes the 84 names, the stub holds a tarball 1.5 s while the subtest runs (its delay is keyed by the kind of request for the whole stub; the subtests run one after another and each resets it), and the pass runs with two background fetches in their exchange; 24 distinct tarballs of the last names are requested at once by two service accounts in turn (one caller holds a part of a share, and its wait for that part pre-empts nothing, R-REPO-040), once the stub holds the pass's two fetches open, through the three client-serving replicas (9 slots): every one answers 200 and `quader_mirror_preempted_total` of the remote grows; the remote is deleted and the pass halted in the subtest's cleanup, a failure included. The budget of 8 is the binding limit: 24 requests make 3 waves of about 1.55 s, the last waits about 3.1 s of the 10 s queue timeout |
| `TestNuGetMirror_R_REPO_055_ClientsFirst` | R-REPO-055, E6b.6 | set `nuget`: the same shape for NuGet: the stub lists `Catalog/3.0.0` (`Mode.Catalog`) and holds a `.nupkg` 100 ms; the pass uses `feed`; `dotnet restore` of the reference solution ([perf/nuget/reference](../../perf/nuget/reference), 174 packages) through the same remote succeeds while it runs, the stub never holds more than 12 requests open; the pass ends `complete` with every package |
| `TestNPMHA_R_REPO_058_MirrorStatusFromEveryReplica`, `TestNuGetHA_R_REPO_058_MirrorStatusFromEveryReplica` | R-REPO-058 | sets `npm-ha` and `nuget-ha`: after a complete pass of a mirror of that format (the npm one over names the test publishes, the NuGet one the clients-first test's mirror): the status `GET /api/v1/projects/{projectKey}/repositories/{repoKey}/mirror` is byte-identical (as JSON) through each of the three `api` pods, which serve the operation; a `packages` pod answers `404` (logged: the management API is the `api` role's, R-ARCH-001) |
| `TestNPMHA_R_REPO_058_TwoMirrorClaimantsOneJobPerRepository` | R-REPO-058 | set `npm-ha`: six mirrors (private URL, `names`, three packages each) are created at once and asked for a pass by three callers each, in three rounds 62 s apart, so that `mirror-dispatch` ticks (every minute, on either process of the pool) between them; the job table, read throughout, never holds two unfinished `mirror-pass` jobs of one repository; every request answers `202` or `409`; every pass ends `complete`; the task was enqueued at least twice; the metric `quader_jobs_claimed_total{kind="mirror-dispatch"}` of each process is logged |
| `TestNPMHA_R_REPO_058_ValkeyStoppedForAWholeMirrorPass` | R-REPO-058 | set `npm-ha`: Valkey and the Sentinels are stopped before the pass is requested (every `api` and `packages` pod reports `degraded: valkey`) and started after it: the pass of 40 packages ends `complete`, the stub served each tarball once, the status is the same through the three `api` pods, and after the restart too |
| `TestNPMMirror_R_REPO_059_RestoreWithTheUpstreamStopped`, `TestNuGetMirror_R_REPO_059_RestoreWithTheUpstreamStopped` | E6b.3, R-REPO-059 | sets `npm` and `nuget`: the stub of the format is scaled to zero after a complete pass: `npm install` of three mirrored versions (`e2e-mirror-<run>-000` to `002`) or `dotnet restore` of `Newtonsoft.Json 13.0.3` through the same remote succeeds with an empty client cache; the stub is started again and the npm extras republished |
| [web/e2e/tests/14-mirror.spec.ts](../../web/e2e/tests/14-mirror.spec.ts), run by `TestE1_11Journeys` (set `access-long`) | R-REPO-059, R-UI-021 | the section Mirror (status, pause, resume, run a pass, run a full pass, with axe in both schemes) and the upstream settings of a remote, among the other journeys (the status and the answer to a run request do not depend on which process runs a pass) |
| `TestOCIMirror_R_REPO_055_APassRunsWhileClientsPull` | R-REPO-055, R-OCI-026 | set `oci`: the OCI pass: a mirror of the counting OCI test upstream (catalog, `library/*` and 1,000 tags of `bulk/tags`, each manifest held 100 ms) runs in a process of the pool while `docker` and `podman` on three client pods pull `library/alpine:3`, `library/busybox:latest` and `library/nginx:1` through the same remote; every pull succeeds, the upstream never holds more than the bound open, the pass ends `complete` (needs the OCI client pods and the OCI test upstream, which the set starts) |
| `TestOCILong_R_REPO_058_DrainOfTheNodeOfAMirrorPass` | R-REPO-058, R-OCI-026 | the set `oci-long`: the node of the pool process that runs a pass of 400 tags of `bulk/tags` (each manifest held 300 ms) is drained while `docker` pulls through the remote; the pass ends `complete` in the other process and at most `concurrency` manifests were served twice |
| `TestNPMHA_R_REPO_058_DrainOfTheNodeOfAMirrorPass` | R-REPO-058, E6b.6 | the set `npm-ha`: a mirror of the registry's name with `includePatterns: ["e2e-mirror-<run>-*"]`, the 300 extras, `mirror.concurrency` 2; the stub holds a tarball 1 s, so the pass lasts 150 s and outlasts the 60 s grace period of the pool. At 40 packages the node of the pool's process that runs the pass is drained (`deploy/dev/drain.sh`; the PostgreSQL primary is moved first when it is on that node). The job is `queued` again (its attempt unchanged: a release at shutdown counts none), the other process of the pool ends the pass `complete` with 300 packages and none failed, the stub served every tarball and at most `concurrency` of them twice (the fetches in flight at the drain), and the pool has two ready pods again |
| `TestNPMHA_R_REPO_053_WorkerLostMidMirrorPass` | R-REPO-053, R-REPO-058, R-HA-052 | the set `npm-ha`: the failure suite's "pod crash", "node loss" and a frozen node on a pass. Each subtest has a remote of its own over a hundred of the run's extras (the include pattern `e2e-mirror-<run>-0*`, `-1*`, `-2*`), `mirror.concurrency` 2, the test upstream holding a tarball 2 s (a pass of 100 s); when the pass has filled 10 packages a client installs the last package of its order (the remote serves it from the upstream), then the process that holds the pass (read from the job table; the other process of the pool must be on another node) is lost: **(1)** `kubectl delete pod --grace-period=0 --force`; **(2)** `docker stop` of its kind node, then `docker start` after another process has progressed by 10 packages (the PostgreSQL primary, the Valkey primary and the pods of the two operators are moved off the node first, [Q-REPO-200](../spec/repositories-and-proxy.md#q-repo-200--the-node-lost-under-a-pass-is-cleared-of-the-operators-and-the-primaries-first), in the order and with the waits of [the clearance](#the-failure-suite-under-npm-load)); **(3)** `docker pause` of the node, `docker unpause` at the same point, so that the lost process comes back while another one owns the fence. Pass conditions: the pass progresses again in another process (a job id other than the lost one, a holder other than the lost pod) within 5 minutes of the loss; its counter never goes down; it ends `complete` with exactly 100 packages and none failed; the test upstream served every tarball of the range and at most `concurrency` of them twice (the exempt tarball is the one the client fetched); an `npm install` of a stored version through the same remote every 5 s during the loss succeeds (for the node cases from the moment the node is not ready and none of its serving pods is ready, the edge no longer sending requests there: R-HA-052 "node loss" allows failures until then); the pool has two ready pods, the database two ready instances and the serving roles settled again; the job table never held two unfinished passes of the repository |
| `TestNPMHA_R_REPO_054_ThrottledUpstreamAcrossAMirrorMove` | R-REPO-054, R-REPO-053, R-HA-059, R-HA-052 | the same remotes (ranges `0*` and `1*` of the extras) with the upstream rate-limiting the tarball requests when the pass has filled 20 packages. **(1)** `429` with `Retry-After: 30` for 45 s from the first throttled request; when the first answer has gone out a client installs a stored version through the remote (the upstream must see no request for it), then the node of the pass's process is drained (`deploy/dev/drain.sh`): the job is released with the wait stored in `rate_limited_until`, and the process that claims it must send nothing until it is over (Q-REPO-187). **(2)** `503` with the `SlowDown` body and no `Retry-After` for the next 8 tarball requests; the pass's pod is force-deleted at the first answer. Pass conditions: in the upstream's request log (`GET /-/stub/requests`, Q-REPO-198) no request of any kind arrives between 500 ms after a throttled answer and the end of the wait it named less 1 s (for `SlowDown`: the floor of one second less 200 ms); at least one and at most 6 (12) throttled answers (no burst after the move); the pass ends `complete` with 100 packages; every tarball was served, at most `concurrency` of them twice and none more often (the throttled answers are taken out of the counts, [Q-REPO-201](../spec/repositories-and-proxy.md#q-repo-201--a-throttled-answer-is-not-a-fetch-the-per-name-bound-of-the-tarballs-counts-what-the-upstream-served)) |
| `TestNPMHA_R_REPO_053_PostgresSwitchoverAndValkeyFailoverDuringAMirrorPass` | R-REPO-053, R-REPO-026, R-HA-052, R-HA-057 | a pass of 100 packages (range `2*`): a PostgreSQL switchover (`deploy/dev/failover.sh`) at 15 packages and a Valkey planned failover (`valkey-failover.sh`) at 45. The processes stay: the pass ends `complete` with each package counted once, and the test upstream served every tarball exactly once (a lost commit of a deleted pending row fills the package again, which stores nothing twice) |

The environment is built once per process, so one failed request of the setup fails every mirror test of the set. Each set runs its tests by file name; the HA tests sort after the failovers of `TestNPMHA` and `TestNuGetHA` (`npm_ha_worker_pool_*`, `nuget_ha_worker_pool_*`), which count four worker pods (`quaderSettled`), so that the pool comes after them. The restore tests take the mirror the clients-first test leaves (`needNPMMirror`, `needNuGetMirror` build it when a test runs alone).

### Running it

```shell
make image VERSION=dev && make dev-up
make e2e SET=npm QUADER_E2E_RUN='^TestNPMMirror'            # the npm side (likewise SET=nuget '^TestNuGetMirror', SET=oci '^TestOCIMirror')
make e2e SET=npm-ha QUADER_E2E_RUN='^TestNPMHA_'             # the HA side: the pool's tests, without the failovers of TestNPMHA
QUADER_E2E_REUSE_CLIENTS=1 make e2e SET=npm-ha QUADER_E2E_RUN='^TestNPMHA_R_REPO_058_Valkey'   # one test; client pods that are running stay
```

CI: the sets `npm`, `nuget`, `oci` and `access-long` (the journey) of Test and Release ([releasing.md](releasing.md#ci)), the sets `npm-ha`, `nuget-ha`, `oci-long` and `npm-ha-soak` (the clients-first ratio, `QUADER_PERF_GATE=1`) of HA and Performance (nightly).

### Measured on the dev cluster

2026-11-05, linux/arm64 kind on a 20-CPU developer machine that other work shared (so a stall of a few seconds happens: two baselines of 19.9 s and 23.2 s were measured among the 11.5 s ones).

| What | Measured |
|---|---|
| `npm ci` of 707 packages, mirror paused | 11.4 s to 12.5 s when the host was quiet |
| the same with a pass running, before the slot came first (Q-REPO-179) | 41 s (308 %), two requests of 31 s each |
| the same with the pass, after it: with / without, in three pairs | 11.6 s / 11.8 s (98 %), 11.1 s / 12.5 s (89 %), 11.4 s / 11.6 s (98 %) in one run; 11.3 s / 11.9 s (95 %), 11.2 s / 11.6 s (96 %), 11.2 s / 11.7 s (96 %) in another; the criterion is the median of the three against the best baseline: 98 % and 97 % |
| open requests at the stub (bound 12 = 8 + 3 − 1 + 2) | at most 9 in every run, with and without the pass |
| `quader_mirror_preempted_total` | 0 to 2 per pass; 5 and 6 over the three pairs of a run |
| `dotnet restore` of 174 packages with the NuGet pass | 4.5 s to 4.8 s; at most 9 open requests; the pass `complete` with 185 packages |
| the npm pass of the load | 1,005 packages, 591 items, 3.5 MB, method `feed`, `complete`, each of the 300 extra tarballs served once |
| a pass with Valkey stopped | 40 packages `complete` in 30 s to 80 s; the status the same through the three `api` pods, before and after Valkey returns |
| two claimants | 18 accepted and 36 refused (`409`) run requests over 2 min 6 s, `mirror-dispatch` enqueued twice and claimed by both processes of the pool, 977 samples of the job table, never two unfinished `mirror-pass` jobs of one repository |
| restore with the upstreams stopped | `npm install` 0.3 s and `dotnet restore` of `Newtonsoft.Json 13.0.3` 1.2 s to 1.3 s |
| the drain (the former set `mirror-long`) | the pass of 300 packages ran in a pool process on the node `quader-worker`; `drain.sh` returned after 37 s; the job went to the other process of the pool with its attempt unchanged; 300 tarballs served, 2 of them twice (`concurrency` is 2) |
| duration | the former set `mirror` 9.5 to 10 minutes of tests (the first test builds the profile: about 100 s), the former set `mirror-long` 4 minutes 40 s |
| the failure suite after F-65 (the former set `mirror-long`, 2026-11-06, Q-HA-126 and Q-HA-127) | whole set 25 min 51 s, every scenario passed; the pass progressed again 1 min 47 s after the pod crash, 1 min 55 s after the node loss (the primary switched over before the stop), 1 min 12 s after the freeze (the Valkey primary failed over first); an earlier run of the clearance alone cleared a node of the primary, the Valkey primary and the CloudNativePG operator (the operator in charge again after 3 s, the Valkey operator after 17 s). With the `scheduler` lease's holder and the standby moved onto the frozen node first (the configuration of nightly run 42211913572), the pass progressed again 2 min 7 s after the freeze; `failover.sh` took 14 to 18 s per switchover |

### Findings of the mirror tests

| Finding | Cause | Fix |
|---|---|---|
| `npm ci` with a pass running took 41 s against 12 s (308 %), two tarball requests of 31 s | a background fetch that led a flight waited for its background slot while it held the cross-replica flight; the yield window of a signal (30 s) keeps the slot away, so every client that asked for that item waited for the flight for the window, and the pass's own fetch was not yet running, so no signal could pre-empt it | the slot comes first: a background request takes it before it enters a flight (Q-REPO-179, [mirror.md](mirror.md#the-remote-engines-side-c1)). The code review of the engine's author found the same cause independently while this set was built; the set measured it (12 s with a pass running, 95 % to 99 % of the time without it) |
| No pass ever started in the pool: the job failed with `mirror: the npm format has no discovery` | the mirror host of a worker needs the engine's set of invalidation rows, which `wireInvalidation` builds only for a process with a client listener; the host could not be built, and the lazy host answered `Lister` as a format without discovery without saying why | the area `mirror-engine` builds an engine, a set of invalidations and a format host of a worker's own, and `Ready` reports a build error (Q-ARCH-316, Q-ARCH-319); the first run of this set met it, and the engine's reviews had found it independently |
| `deploy/dev/drain.sh` failed in the profile `mirror`: `deployment "quader-worker-vuln" not found` | the script waited for the Deployments `quader-worker-vuln` by name | it waits for every Deployment of the roles `api`, `packages` and `worker` (the pools of the profile in use) |
| The set judged `npm ci` on one loaded run, which a host stall of a few seconds can fail; and one pair showed no pre-emption | an install lasts 12 s and the budget is 20 %; the pre-emptions depend on whether the pass has a fetch in flight when the first client waits | the median of three loaded installs against the best of three baselines, and the pre-emption count over the three pairs, numbers fixed in the test (`clientsFirstPairs`) |
| The browser journeys 08 (the third) and 14 (the first) fail on the form of a remote in the creation form: `getByRole('textbox', { name: 'Pass interval in seconds' })` resolved to 2 elements (`strict mode violation`): `f-remote-mirror-intervalSeconds` and `f-remote-mirror-fullPassIntervalSeconds`, whose name "Full pass interval in seconds" contains the first | a text match of an accessible name is a substring match, and the form has a second field since the Mirror section was extended; [npm/packages.spec.ts](../../web/e2e/formats/npm/packages.spec.ts) line 286 (`interval`, step "mode mirror shows the members with their defaults…") and [14-mirror.spec.ts](../../web/e2e/tests/14-mirror.spec.ts) line 67 | not fixed here (`web/e2e` is the UI wave's): `{ name: 'Pass interval in seconds', exact: true }`; the journeys 02, 08 (first and second) and 11 pass, and so does the second journey of 14. `TestMirror_R_REPO_059_BrowserJourney` stays red until then |
| Three failure-suite scenarios of the first nightly run (node loss, the 429 drain, the switchover) failed within a second with `write policy …: 412`, and the drain test after them failed with 104 tarballs served twice (it passed with 2 the day before), the throttling test with nine requests inside a wait | the account reads the remotes through one policy that lists them. Deleting a remote with content is a job (`202`); the job's end removes the row and moves the version of the policies that name it (R-AUTHZ-028). The next scenario's grant read the policy, the job finished, and the write on the old version answered `412`. The scenario had created its remote before the grant failed and registered its cleanup after the create, so the remote stayed, unpaused, until the end of the process: its passes ran against the test upstream during the scenarios after it (the stub's log shows requests for the names `-000` to `-003`, the range of the 429 scenario, one second apart while the next scenario ran; the 104 tarballs served twice by the drain test are the size of one such range and are explained by it, not measured separately) | the cleanup is registered before the create, `drop` waits until the repository answers `404`, and `ensurePolicy` reads the version again and writes again on `412`, five times at most ([Q-REPO-199](../spec/repositories-and-proxy.md#q-repo-199--the-scenarios-of-the-failure-suite-do-not-outlive-each-other-the-remote-is-removed-and-gone-before-the-next-scenario-and-a-policy-write-that-meets-a-moved-version-is-read-and-written-again)) |
| The frozen-node scenario ended with "no install ran during the loss" | the loop that watches the pass stopped as soon as the pass had progressed 10 packages (1 min 11 s after the freeze), before the node controller had marked the paused node `NotReady` and removed its serving pods from the endpoints, which is when the scenario's clients' path counts as whole | the loop also runs until one install has been made while the loss lasts; the conditions on the installs are unchanged |
| The throttling scenario with the killed process reported nine requests "inside a wait" with `503` and no `Retry-After` | the requests were those of the remote a failed scenario had left behind (the previous row): the upstream's throttle is global, each remote waits on its own, and the check read both. In the stub's log the pass's own requests for one tarball lie 1.01 s and 1.36 s apart, the wait of at least one second and the second wait of `[1 s, 2 s]` | none beyond the previous row: the check is unchanged and reads the request log of one remote |
| The node-loss subtest of the pass lost its process and saw the pass progress after 6 min 51 s (bound 5 min) and three of four installs answer `503` (nightly run 42192042297) | the node hosted the PostgreSQL standby and the CloudNativePG operator. The primary's commits waited for the synchronous standby (`canceling wait for synchronous replication` in the primary's log from 2 s after the stop) until Kubernetes had replaced the operator after its toleration of 300 s and the new operator dropped the standby (09:20:16, stop 09:14:18); the pass progressed 53 s later. The frozen-node subtest, whose node had neither, took 1 min 5 s. The harness had moved only the PostgreSQL primary | `clearNode` moves the operators, the Valkey primary and the PostgreSQL primary first ([Q-REPO-200](../spec/repositories-and-proxy.md#q-repo-200--the-node-lost-under-a-pass-is-cleared-of-the-operators-and-the-primaries-first)); the standby may stay: the local run with the standby on the lost node progressed after 1 min 3 s and no install failed |
| The node-loss subtest failed in the clearance: `failover.sh` "switchover did not finish in 3 minutes (primary quader-db-2, ready 2, phase 'Cluster in healthy state')" (nightly run 42211913572, F-65) | the clearance cordoned the node of the primary and the CloudNativePG operator first; the operator switches a primary off a cordoned node by itself (event `SwitchingOver … unschedulable node`), so `failover.sh`, 14 s later, found the primary moved and asked to switch back to the old one on the cordoned node, which the operator undid; reproduced on the dev cluster with the same error | the primaries are moved before the cordon, the operators' replacements must hold their leases, and `failover.sh` waits for the operator and a settled cluster and refuses a standby on a cordoned node ([Q-HA-126](../spec/ha-and-helm.md#q-ha-126--the-node-clearance-moves-the-primaries-before-the-cordon-and-failoversh-waits-for-what-a-switchover-needs), [the clearance](#the-failure-suite-under-npm-load)) |
| The frozen-node subtest of the same run: the pass did not continue in another process for 15 minutes; the test upstream saw no request of it from the pause to the unpause of the cleanup, and the paused process went on 0.2 s after that | a pass moves through the next `mirror-dispatch`, which only the holder of the `scheduler` lease enqueues; the lease is a session-level advisory lock, and a paused process's kernel keeps answering the server's keepalive, so a paused holder keeps it for as long as the pause lasts. The run's artifacts cannot name the holder; the mechanism is reproduced by `TestLeases_R_HA_006_FrozenHolder` (34 s held against a 4 s keepalive bound) and on the dev cluster (`docker pause` of the holder's node: the lock stayed for the whole 172 s of the pause) | the lease sessions carry `idle_session_timeout` at the keepalive's bound, 120 s with the defaults ([Q-HA-127](../spec/ha-and-helm.md#q-ha-127--a-lease-session-that-stays-silent-is-ended-by-the-server-within-the-keepalives-bound)) |
| Both throttling subtests failed on "served 3 / 4 / 6 times" with the pass `complete`, no request inside a wait and 3 and 8 throttled answers | the stub's counters count the refused requests of a path too, and the `SlowDown` throttle refuses the first eight tarball requests, which the two fetches in flight repeat on a few names; the per-name bound read them as fetches | the refused requests are subtracted per path from the request log ([Q-REPO-201](../spec/repositories-and-proxy.md#q-repo-201--a-throttled-answer-is-not-a-fetch-the-per-name-bound-of-the-tarballs-counts-what-the-upstream-served)); a name fetched three times without a refusal still fails |

### Not covered by the mirror tests

- The feed's incremental pass and the replication host's credential rule (E6b.2), the discovery of the catalog after a cursor and a `PackageDelete` (E6b.3), the rate-limit answers and the long wait
  (E6b.4), and the fence and the lost lease are the integration tier's.
- A drain of a `packages` replica during a pass: the drains of R-HA-059 variant A and the roles (`drain-roles`) run clients, not a pass. The pool's process lost and the throttled pass moving are covered by the set `npm-ha` (above); the loss of the Valkey primary and the outage of Valkey during a pass are not (a pass with Valkey stopped is `TestNPMHA_R_REPO_058_ValkeyStoppedForAWholeMirrorPass`).
- The status through a `packages` pod: the management API is the `api` role's.
- `maxBytes`, the project's quota and the capacity guard's bound ([R-REPO-052](../spec/repositories-and-proxy.md)) are the unit and the integration tier's
  (`TestR_REPO_052_TheProjectQuotaAndTheCapacityStopAMirror`, `TestR_STOR_029_TheCapacityStopsAMirrorAndRefusesANewFill`).

## The upgrade tests

The acceptance criterion of [R-HA-020](../spec/ha-and-helm.md#r-ha-020--rolling-upgrade-and-mixed-version-operation), the rows
"Rolling upgrade" and "Rollback" of [R-HA-052](../spec/ha-and-helm.md#r-ha-052--failure-injection-test-suite) (E5.4), and the UI's
hashed files across the window (F-58). Two sets, cut by what they test
([Q-HA-314](../spec/ha-and-helm.md#q-ha-314--the-nightly-run-runs-the-rolling-upgrade-of-the-commit-the-upgrade-from-the-published-release-stays-on-dispatch)):

| Set | Test | What it tests | When it runs |
|---|---|---|---|
| `upgrade` | `TestUpgrade_R_HA_020_AcrossTwoBundles` | the rolling upgrade of one commit, from its second UI bundle to the image under test: the window with two builds, the drain, the edge, the shared asset store. No published artifact | nightly, on dispatch (`-f sets=upgrade`), locally |
| `upgrade-release` | `TestUpgrade_R_HA_020_RollingFromThePreviousRelease` | the upgrade from the newest published release before the commit and the rollback to it: the compatibility of two releases | on a dispatch that names it (`-f sets=upgrade-release`) and locally; the nightly run skips it until the first stable release ([releasing.md](releasing.md#switched-off-until-the-first-stable-release), [Q-ARCH-340](../spec/architecture.md#q-arch-340--no-backward-compatibility-until-the-first-stable-release)) |

Decisions: Q-HA-95 to Q-HA-97, Q-HA-131 and Q-HA-311 to Q-HA-314 in the
[specification](../spec/ha-and-helm.md#q-ha-95--how-the-upgrade-tests-get-and-install-the-older-release), and
[Q-HA-124](../spec/ha-and-helm.md#q-ha-124--how-the-upgrade-tests-prove-an-upgrade-between-two-bundles) for the upgrade across two bundles.
The upgrade across the cut into roles from `v0.16.0` (E6a.7, `TestUpgrade_R_HA_064_AcrossTheCut`) is removed: since the rename to
Quader no release before the cut is published, and none can be upgraded from
([Q-HA-313](../spec/ha-and-helm.md#q-ha-313--the-upgrade-across-the-cut-is-no-longer-tested-and-r-ha-064-loses-its-end-to-end-criterion)).

```mermaid
flowchart LR
  subgraph host["host"]
    t["go test<br/>helm, kubectl, kind"]
    b["Playwright loop<br/>web/e2e/upgrade"]
  end
  subgraph quader["namespace quader"]
    c["client pods x2 per kind<br/>npm ci / npm publish<br/>dotnet restore loops"]
    r["release: old, then new<br/>api, packages, worker"]
    pg[("PostgreSQL<br/>dropped and created")]
    s["npmstub, nugetstub<br/>the remote members"]
  end
  t -- "helm install / upgrade / rollback" --> r
  c -- "https, localhost:edge port" --> h["HAProxy Ingress"]
  b --> h
  h --> r
  r --> pg
  r --> s
  repo[("guided-traffic.github.io/quader<br/>docker.io/guidedtraffic/quader")] -. "upgrade-release: old chart, old image" .-> r
  m["make image-marked"] -. "upgrade: the commit's second bundle" .-> r
```

### What it does

The tests replace the installation, so they are sets of their own and end by putting the current dev release back.

1. **Reset** ([upgrade_env_test.go](../../test/e2e/upgrade_env_test.go) `resetInstallation`): `helm uninstall quader`, `DROP DATABASE quader WITH (FORCE)` and
   `CREATE DATABASE quader OWNER quader` with the settings of R-HA-013 (`C`, `C`) on the primary of `quader-db`, and `FLUSHALL` on Valkey (`valkey-cli.sh`). There are no down migrations, and the upgrade is to run the
   migration Job on the schema of the older release, so the older release gets an empty database and migrates it itself. Then
   `emptyStoreLocations` deletes every version and delete marker below `quader/` of the buckets `quader-blobs` (the connection's location: the
   marker `_connection` of R-STOR-051, the blobs, the revocation journal) and `quader-backups` (the backup target's, with its marker), in one Job
   with the aws-cli image (`devS3Job`). Both markers name the installation by the id in its database, so after the reset a new installation
   meets them and refuses to start ([Q-HA-95](../spec/ha-and-helm.md#q-ha-95--how-the-upgrade-tests-get-and-install-the-older-release)).
   PostgreSQL, Valkey, S3 with its buckets, the IdP, the test upstreams and the Secrets of the dev profile stay.
2. **The release to start from.** `upgrade` installs the chart of the working tree with the image of `make image-marked`
   (`guidedtraffic/quader:dev-marked`, `QUADER_IMAGE_MARKED`). `upgrade-release` installs a published release (`installPrior`): the chart `quader` at the version of the tag from the Helm
   repository the release pipeline publishes to (`https://guided-traffic.github.io/quader/`), the image of that chart's `appVersion` (the kind nodes pull it from Docker Hub themselves), and the dev values of that
   tag's own checkout (`git show <tag>:deploy/dev/values-dev.yaml` and `values-scatter.yaml`), with the node ranges and the edge port that
   [release-values.sh](../../deploy/dev/release-values.sh) adds. **Which release** (`previousRelease`,
   [Q-HA-311](../spec/ha-and-helm.md#q-ha-311--the-rolling-upgrade-starts-from-the-newest-release-before-the-commit-that-the-chart-repository-lists)):
   the newest `vX.Y.Z` tag merged into `HEAD` that does not point at `HEAD` and whose chart version the repository's `index.yaml` lists. A newer tag the index does not list
   (a release whose workflow has not published its chart yet, a release of the former name) is passed over and logged; the repository publishes a chart only after its
   image, so a listed chart has its image. The tags must be in the checkout (`git fetch --tags`; a shallow clone needs `fetch-depth: 0`): a checkout without a release tag,
   or an index that does not answer after three tries, fails the test; an index that lists none of the release tags before `HEAD` skips it with that reason. The rule is
   [test/e2e/priorrelease](../../test/e2e/priorrelease/priorrelease.go), without the build tag, so `go test ./test/e2e/priorrelease/` checks it without a cluster.
   **Whether the upgrade can run** (`requireUpgradable`,
   [Q-HA-312](../spec/ha-and-helm.md#q-ha-312--a-commit-that-cannot-be-upgraded-to-without-a-new-database-skips-the-upgrade-from-the-release-until-the-first-stable-release)):
   before anything is installed, `git diff --name-status <tag> HEAD` on the migrations directory is read; a step the release applied that `HEAD` changed, removed or renamed
   (the runner refuses such a database), or an added step headed `-- quader:phase contract` (R-HA-021), skips the test with the files named while `EnforceMigrationPhases`
   is `false` (until the first stable release, Q-ARCH-340), and fails it once the switch is on.
3. **The fixtures** (`buildUpgradeFixture`) are made through the API of the installed release and are served by the new one: the administrator `e2e-admin` (`quader admin` in
   the worker pod), the npm repositories `npm-local`, `npm-remote` (over the counting npm test upstream) and `npm-all` (virtual, deploy target `npm-local`) with the
   400-package lockfile of the HA load ([npm_load_test.go](../../test/e2e/npm_load_test.go) `buildNPMHAFixture`), the NuGet repositories `nuget-e2e` (local), a remote over the counting NuGet
   test upstream and a virtual repository over both, and one NuGet package pushed through the virtual repository into the local one.
4. **The loops** ([upgrade_loops_test.go](../../test/e2e/upgrade_loops_test.go)) start and run through the whole upgrade, each iteration recorded in a file of its pod (or, for the browser, in the
   test): three `npm ci` loops of the 400-package lockfile with an empty client cache (`ciLoopScript`; the packages come from `npm-local` and from the remote member of `npm-all`), one
   `npm publish` of a new version to `npm-local` every 10 s (`publishLoopScript`), two `dotnet restore --no-cache` loops with an empty package cache of a project that references the local
   package and the remote's `Contoso.Core.Extensions` and its dependency through the virtual repository (`nugetRestoreLoopScript`; an iteration counts only when both packages were extracted,
   because `dotnet restore` exits 0 on some failures), and one loop of the browser journey [web/e2e/upgrade/16-upgrade.spec.ts](../../web/e2e/upgrade/16-upgrade.spec.ts) on the host (one
   Playwright run per iteration, [playwright.upgrade.config.ts](../../web/e2e/playwright.upgrade.config.ts): the local administrator sign-in, the repository list, the status screen, a reload, sign-out, with the CSP watch of `support.ts`).
   The clients run with their default retries; a record is written per iteration, so a `kubectl exec` that breaks never counts as a failed iteration.
5. **The steps** (`upgradeToTree`): `helm upgrade --wait --timeout 15m` of the chart of the working tree with the image `guidedtraffic/quader:dev` (loaded into the nodes first) and the values of
   `release-values.sh scatter` (the dev values, the scatter profile and the image ID annotation of up.sh). A sampler reads `GET /api/v1/system/replicas` every 2 s during
   a step: the distinct version sets are the proof that the step ran in the mixed-version window, the replica states are logged (a replica of the old release is `draining`
   while it stops, which is part of the window and no error), and its request outcomes are logged (not gated; the clients' iterations are the pass condition).
6. **The end** (`restoreCurrentRelease`, a `t.Cleanup` that runs also after a failure): a release that helm does not know is reset; then
   `up.sh` in the default profile upgrades or installs the current dev release, which later sets expect.

### The tests

| Test | Criterion | What it does |
|---|---|---|
| `TestUpgrade_R_HA_020_RollingFromThePreviousRelease` (set `upgrade-release`) | R-HA-020, R-HA-052 "Rolling upgrade" and "Rollback", E5.4 | the previous release installed, the fixtures and loops, `helm upgrade --wait` to the working tree (migration Job first). R-HA-020's verification (subtest): `kubectl rollout status` of every Deployment, the registry lists only the version under test (a `draining` row of the old release is waited out: it is deleted when its replica stops, or no longer listed `system.heartbeat_stale_after` after its last heartbeat; the wait is 3 minutes), and `GET /api/v1/system/migrations` (`requireMigrationsDone`) answered by a replica of the version under test shows no pending step, the schema the binary requires, and exactly the background migrations the binary declares (none until the first stable release), each `succeeded` within 3 minutes (a missing, an undeclared and a `failed` one fail at once); `quader migrate status` in the worker must agree with it. Then `helm rollback` to the revision the upgrade started from under the same loops: the registry lists only the previous release, which serves the migrated schema (R-HA-019: no down migrations), read with `quader migrate status` in its worker. Both windows: zero failed iterations; the edge answered no request with `503` for want of a backend while the loops ran (Q-HA-131); every acknowledged publish installs and every listed tarball matches its integrity |
| `TestUpgrade_R_HA_020_AcrossTwoBundles` ([upgrade_bundles_test.go](../../test/e2e/upgrade_bundles_test.go), set `upgrade`) | R-HA-020 (the UI's hashed files, Q-HA-120), F-58 | instead of a release, the chart of the working tree with the image of `make image-marked` (`guidedtraffic/quader:dev-marked`, `QUADER_IMAGE_MARKED`): the same code with the second UI bundle, nearly every hashed name different (Q-HA-124). The fixtures and loops, 45 s, `helm upgrade --wait` to the image under test, 45 s. A sampler reads `/ui/en/` through the edge twice a second during the upgrade and asks the edge three times for the `main-<hash>.js` that index names. Subtest: the rollout is complete, the index names another main script after the upgrade than before (two bundles, read until twelve answers in a row agree, so a draining old replica is not counted), the sampler saw both, every index and every main script it asked for answered `200`, and at least one main script was answered by a replica whose own index names the other one, which only the shared asset store can do. Then zero failed iterations of every loop: a journey that meets a `404` for a hashed asset fails the test |

**The UI's hashed files.** Between two releases that both have the shared asset store a page loads on the replicas of both
([web-ui.md](web-ui.md#the-shared-asset-store)); every published release named Quader has it, and both tests are strict
([Q-HA-125](../spec/ha-and-helm.md#q-ha-125--the-rolling-upgrade-from-a-release-without-the-store-stays-strict)): a journey iteration that met a `404` for a
hashed asset fails like any other, and its record says so (`skew`). Both images of the test across two bundles report the version `dev`, so that test sees
the window in the bundles the index names, not in the registry's versions.

**`GET /api/v1/system/migrations`.** R-HA-020's verification reads it with the administrator's token through the edge (`upMigrations`), after the upgrade and only from a replica of the version under
test: an answer of a pod of the release before that the edge still reaches while it drains (another `binary.version`, or a `404` from a release without the route) is read again, for
up to 90 s. The declared background migrations are `app.BackgroundMigrations()`, printed by [cmd/backgroundmigrations](../../test/e2e/cmd/backgroundmigrations/main.go), which the test
runs with `go run` before it installs anything; the comparison is [backgroundlist](../../test/e2e/backgroundlist/backgroundlist.go), unit-tested without a cluster. `quader migrate status` in the worker runs the same code (`postgres.Report`) and is the cross-check; it also reads the rollback's release in its own worker
([Q-HA-116](../spec/ha-and-helm.md#q-ha-116--the-upgrade-tests-read-get-apiv1systemmigrations-from-the-release-under-test), which supersedes Q-HA-96).

### Running it

```shell
make image && make dev-up                  # the dev profile must be up; make image tags guidedtraffic/quader:dev
make image-marked                          # guidedtraffic/quader:dev-marked, the second UI bundle of the set upgrade
git fetch --tags                           # the release tags are the input of the set upgrade-release
(cd web && npm ci && npx playwright install chromium)
make e2e SET=upgrade                       # the rolling upgrade of the commit
make e2e SET=upgrade-release               # the upgrade and rollback from the newest published release
go test ./test/e2e/priorrelease/           # the rules of the start and of the skip, without a cluster
go test ./test/e2e/backgroundlist/         # the rule on the background migrations, without a cluster
```

The sets build the client images and start two npm and two NuGet client pods and both counting test upstreams, as the other sets do. `upgrade-release` needs the cluster to reach `docker.io` and
`guided-traffic.github.io`. Artifacts in `.out/e2e/`: `upgrade-<label>.log` (the helm output of every step), `upgrade-loops-<name>.json` (every iteration of every loop with the tail of a failed one),
`npm-load-<name>.json`, `profile-default.log` (the return to the dev release); what a failed browser iteration leaves is in `.out/playwright/upgrade/<test>/<n>/` (`rolling` or `bundles`; a passed iteration's directory is removed, and each test removes only its own, F-64). A journey iteration prints `SERVER-ERROR <status> <method> <url> <replica>` for every answer of 500 or above, `ASSET-SKEW <url> <replica>` for a `404` of a hashed asset, `REQUEST-FAILED <network error> <method> <url>` for a request without a whole answer and `PAGE-LOAD <url>` for each document, each `<url>` without its query; the test copies the lines of failures in front of a failed iteration's log, so the cause stays in the job log when the trace is not at hand.

One failed journey iteration at most is set aside, with a line in the log: one whose last page met `net::ERR_NETWORK_CHANGED` and nothing else in the iteration went wrong ([journeylog](../../test/e2e/journeylog/journeylog.go)). Chromium drops its requests with that error when an interface of the runner changes, which says nothing about the upgrade. A second one, or any other failure, fails the test.

### What the CI legs provide

The CI legs of the sets (HA and Performance, job `e2e-upgrade`, [performance.yml](../../.github/workflows/performance.yml)) must provide: a checkout with all tags (`fetch-depth: 0`); the Quader image of the run before the set (the
tag `guidedtraffic/quader:dev`, loaded from the job `image`, [The images of a CI leg](#the-images-of-a-ci-leg)) and, for `upgrade`, `make image-marked` (the tag `guidedtraffic/quader:dev-marked`); Node from `web/.nvmrc`, `npm ci` in `web/` and `npx playwright install --with-deps chromium`; for `upgrade-release`, network access to Docker Hub and to `guided-traffic.github.io`; the dev profile
(`make dev-up`) as for every e2e leg; a step timeout above the measured duration of the set.

### Measured on the dev cluster

2026-11-06, linux/arm64 kind on a 20-CPU developer machine (3 workers; the scatter profile: 3 `api`, 3 `packages`, 2 `worker`, 2 `worker-vuln`), before the rename to Quader.

| What | `TestUpgrade_R_HA_020_RollingFromThePreviousRelease` (v0.19.0) |
|---|---|
| install of the old release (`--wait`) | 29 s |
| the fixture (400-package lockfile, 475 locked, 22 documents; 20 tokens) | 20 s |
| the upgrade (`--wait`, migration Job included) | 56 s |
| the rollback (`--wait`) | 39 s |
| registry samples while the step ran | 4 old only, 22 both; 19 both and 1 new only while rolling back |
| `npm ci` iterations, failed | 447, 0 |
| `npm publish` iterations, failed (every one installs with its content, every tarball matches its integrity) | 47, 0 |
| `dotnet restore` iterations (two loops), failed | 545, 0 |
| browser journey iterations, failed | 71, 0 |
| slowest iteration | 14.4 s (an `npm ci`) |
| test duration | 721 s |

`TestUpgrade_R_HA_020_AcrossTwoBundles`, the same machine, 2026-11-06 (`guidedtraffic/quader:dev-marked` to `guidedtraffic/quader:dev`, both of the working tree): the upgrade took 42 s; during it the index named the main script of the first bundle 42 times and of the second 29 times, and the 213 requests for the main scripts the indexes named all answered `200`, 81 of them by a replica whose own index names the other bundle; 180 `npm ci`, 14 publishes, 204 `dotnet restore` and 25 browser journeys, none failed and none met the asset skew (8 journeys ran during the upgrade). The first `api` replica of the second bundle published 244 new files of 270 in 1.2 s, the next one found them all in 7 ms. The test took 257 s, the return to the dev release included. With the store in the image under test, the rolling test from v0.19.5 passed in the same session (the migration 00043 applied, the rollback to v0.19.5 on it) with 271 `npm ci`, 29 publishes, 333 `dotnet restore` and 44 journeys, none failed and none met the skew, since the bundle did not change.

In CI (GitHub-hosted runner, dispatched nightly run 42258656348 of 2026-11-06, then with the test across the cut): the job took 48 minutes, of which the test across two bundles 300 s and the rolling test 452 s; the rest is the bring-up (images, clients images, `make dev-up`). Neither set has run since the rename.

### Findings of the upgrade tests

The first five rows are of the runs up to 2026-11-06, the cut test among them.

| Finding | Cause | Fix |
|---|---|---|
| Step 1 failed: the migration Job refused `the connection budget needs 403 connections but the server allows 400 (max_connections)` | the scatter profile has `api` 3, and the bridge in it holds 18 pods at their surge (20 connections each) beside `web`; the dev PostgreSQL was sized for `api` 2 (383) | `max_connections` 450 in [postgres.yaml](../../deploy/dev/postgres.yaml) ([Q-HA-98](../spec/ha-and-helm.md#q-ha-98--the-connection-budget-of-the-bridge-in-the-scatter-profile)); back to 400 with the bridge's removal (Q-HA-315) |
| The journey stayed on a blank login page in 2 of 25 iterations during step 1 | The UI's assets are named after their content: of the requests for `main-*.js`, `polyfills-*.js` and `chunk-*.js` that one page load makes, the ones that reach a pod of the other release answer `404` (`quader-web-5bb78c9659-*` of the image under test against `quader-web-59876cdf84-*` of v0.16.0 in the trace). The pods of v0.16.0 cannot be changed. The rolling upgrade from v0.19.0 meets no skew because the bundle did not change | the shared asset store (F-58, [Q-HA-120](../spec/ha-and-helm.md#q-ha-120--how-a-replica-serves-a-hashed-ui-file-of-the-other-release)) between releases that both have it, proved by `TestUpgrade_R_HA_020_AcrossTwoBundles`. The cut test counted the skew against v0.16.0 as a finding until it was removed ([Q-HA-99](../spec/ha-and-helm.md#q-ha-99--the-uis-hashed-assets-across-an-upgrade), Q-HA-313) |
| `GET /api/v1/system/migrations` answered `404` (finding F-59) | the endpoint was specified (R-HA-018) and not built | built (`getMigrationStatus`, [Q-HA-114](../spec/ha-and-helm.md#q-ha-114--which-background-migrations-the-migration-report-lists-before-r-ha-022s-table-exists), [Q-HA-115](../spec/ha-and-helm.md#q-ha-115--how-a-contract-step-declares-the-background-migration-it-depends-on-and-what-the-guard-does-with-it)); the tests read it ([Q-HA-116](../spec/ha-and-helm.md#q-ha-116--the-upgrade-tests-read-get-apiv1systemmigrations-from-the-release-under-test)). The read of the endpoint has not run on kind yet |
| One journey iteration of 14 failed in step 2 of the then two-step cut (nightly run 42194413882, F-64): `TimeoutError` waiting for the sign-in form, no `ASSET-SKEW` line | the edge answered `GET /ui/en/login?local=1` with `503` (`quader_quader_http/<NOSRV>`, `SC--`): Helm deleted the Service `quader` and moved the Ingress in one apply, HAProxy Ingress emptied the backend at once and took the new routes with its next reload, 1.4 s later; 509 requests met the gap, the npm clients repeated theirs | the cut takes three steps, each changing either the edge or the backends ([Q-HA-130](../spec/ha-and-helm.md#q-ha-130--the-cut-moves-the-edge-and-removes-the-bridge-in-two-separate-upgrades)); both tests read the edge's access lines for answers without a backend ([Q-HA-131](../spec/ha-and-helm.md#q-ha-131--the-upgrade-tests-read-the-edges-access-lines-for-answers-without-a-backend)); the trace of a failed iteration is kept per test |
| The guard, the steps, the registry's roles and the rollback of a release (R-HA-064, R-HA-020, R-HA-052) | none: they behave as specified | |
| F-130: since the rename to Quader the set had no release to start from: the cut test installed `v0.16.0` and the rolling test the newest tag, while the chart repository and Docker Hub offer only the releases from `v0.56.0` under the new name | the releases of the former name are no longer published ([ADR-199](../decisions.md#adr-199--the-product-is-renamed-from-trove-to-quader-with-the-token-prefix-qdr_-and-a-new-mark)); a tag also exists minutes before its chart | the rolling test starts from the newest release the chart repository lists (Q-HA-311) and skips a commit that needs a new database (Q-HA-312); the cut test is removed (Q-HA-313); the set is cut in two, and the rolling upgrade of the commit runs nightly (Q-HA-314). Not run yet after the change |

### Not covered by the upgrade tests

- An upgrade across several published releases: the test starts from the newest one only.
- A rolling restart of the Deployments (R-HA-052's first row) is the drain tests'; the upgrade of the dependencies (PostgreSQL, Valkey) is not part of Quader's release.
- The cluster-minimum-version gate of R-HA-020 (a feature answers `503 cluster_upgrade_in_progress` while an older replica lives) has no feature to gate yet.
- The k6 load of the drain tests and the 1 GiB transfers do not run under the upgrade; the loops are the clients' (Q-HA-97).

## The backup tests

Work package WP5.10 (the end-to-end suite and the drill): the e2e tier of [R-BAK-029](../spec/backup-and-restore.md#r-bak-029--backup-and-restore-test-suite) on the dev cluster, the row
"Restore drill, Quader backup" of [R-HA-052](../spec/ha-and-helm.md#r-ha-052--failure-injection-test-suite) and the exit criteria E5.1, E5.11 and E5.12 of the
[roadmap](../coverage/roadmap.md). The lane is described in [backup.md](backup.md). Decisions: Q-BAK-45 to Q-BAK-48 and Q-HA-154 to Q-HA-156 in the
[specification](../spec/backup-and-restore.md#q-bak-45--the-restore-drill-runs-in-a-second-namespace-of-the-dev-cluster).

```mermaid
flowchart LR
  subgraph quader["namespace quader (the source)"]
    l["the load: publish, delete, trash,<br/>gc every 10 s (grace 0s)"]
    r["api, packages, worker"]
    cj["CronJob quader-backup<br/>Jobs made from it"]
    s3[("SeaweedFS<br/>quader-blobs, quader-backups")]
  end
  subgraph rs["namespace quader-restore (restore-ns.sh)"]
    j["Job quader-restore"]
    db[("fresh CloudNativePG")]
    vk[("fresh Valkey")]
    r2["api, packages, worker<br/>after the final helm upgrade"]
  end
  l --> r
  cj -- "create" --> s3
  j -- "reads the target, writes<br/>quader-restore-blobs" --> s3
  j --> db
  r2 --> db
  r2 --> vk
  t["the test"] -. "port-forwards, npm view in a client pod" .-> r2
```

**The profile.** `backup` ([values-backup.yaml](../../deploy/dev/values-backup.yaml), `QUADER_PROFILE=backup`) is the dev profile with `storage.gc.grace_period: 0s`. With the default of 24 hours a blob
nothing references any more is not collectable, so the hold of R-BAK-007 would not be exercised. `TestMain` returns the cluster to the default profile. The dev profile itself carries
the backup target (the bucket `quader-backups` of the dev SeaweedFS, `backup.target.sse.mode: none` because the dev SeaweedFS has no KMS and answers an SSE-S3 write with a 500) and the CronJob
`quader-backup`.

**The second installation** ([restore-ns.sh](../../deploy/dev/restore-ns.sh), [restore-ns.yaml](../../deploy/dev/restore-ns.yaml), [values-restore.yaml](../../deploy/dev/values-restore.yaml)). `infra` removes an earlier
one and creates the namespace `quader-restore` (Pod Security restricted), a copy of the dev CA, of the S3 logins of its roles, of the CA of the S3 certificate and of the **key ring** (a restore refuses a key ring that does not open
the backup's canary rows, R-BAK-020 check 3), a CloudNativePG cluster with one instance whose `postInitApplicationSQL` creates the schema `quader` (R-BAK-020 check 4 needs the schema and no relation), a Valkey
with three Sentinels, and an empty bucket `quader-restore-blobs` in the dev SeaweedFS (a Job in the main namespace). `install <backup id>` is `helm install` of the chart with the sequence of R-BAK-021: every role
at zero, `restore.enabled`, `restore.backupId`. `serve` is the final `helm upgrade` with `restore.enabled` off, which renders the migration Job and starts one replica of each role. The target to read from is
the bucket the source writes to; the second namespace uses the dev SeaweedFS of the main one with logins of its own: its replicas write to `quader-restore-blobs` alone, and the restore Job reads the target and the
source's journal with a reader each ([the logins](local-profile.md#the-logins-of-the-object-store)). The source signs its
backups with the dev Secret `quader-backup-signing`; the second installation is given its public key alone (`backup_public_key` of [lib.sh](../../deploy/dev/lib.sh), R-BAK-034).

| File | What it does |
|---|---|
| [backup_env_test.go](../../test/e2e/backup_env_test.go) | the profile, the repositories `bak-npm`, `bak-nuget` and `bak-files`, the publishing helpers (npm document with an attached tarball, NuGet push, file `PUT`), the load (`startBakLoad`), Jobs made from the CronJob with another command, environment, retry budget or node (`bakCreateJob`), the state of a Job and the exit codes of its pods, the port-forwards to the restored Services (`openRestored`), the run record of a create Job (`bakCreateRun`), the timings artifact |
| [backup_drill_test.go](../../test/e2e/backup_drill_test.go) | `TestBackupDrill`: scenario 1 with the restore into the second namespace and the judgement of the result, `verify --deep`, scenario 3 (two overlapping Jobs) and the timings of scenario 9 |
| [backup_drain_test.go](../../test/e2e/backup_drain_test.go) | `TestBackupDrain`: scenario 8, a drain and a `kill -9` of a backup and of a restore |
| [backup_journal_test.go](../../test/e2e/backup_journal_test.go) | `TestBackupJournal`: E5.12, what the revocation journal brings back across a restore |

**What the drill checks** (`TestBackupDrill`).

1. *Scenario 1.* A reference data set (12 files of 1 MiB, four npm and four NuGet packages) is published; the load then publishes an npm and a NuGet package and a file every 0.7 s, deletes a file for good every third round
   (into the trash can and out of it again), trashes one every fourth, empties the trash can of its files every ninth round, each through the API, and posts `POST /api/v1/system/tasks/gc/run` every 10 s. A Job
   made from the CronJob runs with `QUADER_BACKUP_COPY_BYTES_PER_SECOND=2MiB` and one copy worker, so that it runs for a while beside the load; the test requires that the load published npm, NuGet and
   file items **during** the Job. The backup is restored with the commands of R-BAK-021. In the restored database every untrashed file item is fetched with `GET /files/…` and its bytes hash to the recorded digest; the
   objects of **all** referenced blobs, trashed items included, are read from the restored bucket by a Job (`blob-check`, the AWS CLI image of the profile) and hashed; the same Job has each of the five S3 logins of the namespace refused a write to a bucket that is not its own; `npm view <name> versions` of a client pod lists
   exactly the versions of the restored database for every package; the version lists of the NuGet flat container equal the database's; `quader backup verify <id> --deep` as a Job exits 0.
2. *Scenario 3.* Two Jobs from the CronJob created together: one is Complete, the other Failed with exit code 3 (the pod failure policy fails the Job without a retry).
3. *Scenario 9.* `.out/e2e/backup-timings.json` (an artifact of the leg `e2e-backup`): the duration of the backup Job, the duration of the restore Job and its phases (`phasesSeconds` of the restore's JSON output), the
   time of the final `helm upgrade`, the numbers of the drain tests, and the copy throughput of a full backup into a fresh prefix per mode (`server`, `stream`). Each copy Job must copy every
   referenced blob, none damaged; its numbers come from its run record (`backup_run.result`, `bakCreateRun`), not from its log: right after a Job ends `kubectl logs` can miss the result the pod printed
   last or carry a line of standard error inside it, and a result not found must not read as a backup that copied nothing.

**Scenario 8** (`TestBackupDrain`). The backup Job of the drain test is pinned to a worker node that holds no PostgreSQL primary (a PodDisruptionBudget refuses its eviction) and copies a fresh target at 1 MiB/s. After
five seconds `deploy/dev/drain.sh <node>` drains the node; the Job (`backoffLimit: 0`) ends Complete, because an eviction is ignored by the pod failure policy. A `kill -9` (a forced deletion with grace period 0) of the
next backup pod during the copy: with a lease of 20 s and a heartbeat of 2 s the retry pod of the same Job takes over after the lease and the Job ends Complete (Q-BAK-44). The restore Job, with
`restore.backoffLimit: 0`, is drained during its blob copy and ends Complete; a second restore with the default budget is killed during the copy, and its next pod resumes from the anchor. The restore has no rate
limit and copies server-side, which ends step 3 in seconds, so the restore Jobs of this test stream (`QUADER_BACKUP_COPY_SERVER_SIDE=never`) with one worker through the pod. The restore Job has no scheduling values, so the
test steers its pod: every worker node but the one to drain is cordoned while the Job is created, and uncordoned as soon as the pod has left the drained node. The number of pods a Job
created is counted from its `SuccessfulCreate` events, because an evicted or killed pod is gone from the list.

**E5.12** (`TestBackupJournal`). After a backup: a service-account token is revoked, a user (alice, signed in through the test IdP) is disabled, an npm version is unpublished with the real npm client, a NuGet
package is pushed and deleted. The journal ships to the blob bucket (5 s interval); the backup is restored. The restore Job's output lists `token.revoked … applied`; the revoked token answers 401 on the restored
installation, the administrator's token of the snapshot still works; alice is disabled; `npm view` does not list the unpublished version until its restore from the trash can (R-NPM-047); another build of the NuGet version
number is refused and the journaled bytes are accepted (R-NUGET-033); the first overview (`/api/v1/system/overview`) equals the `blobs` table (R-STOR-047); the backup summary of the restored installation names the restore
origin and the runs (R-API-050, R-UI-048; the browser journey `16-backups.spec.ts` runs against the source installation).

E5.12's CI bullets ([backup_ci_test.go](../../test/e2e/backup_ci_test.go), Q-BAK-60) run in the same cycle; the set `backup` starts the issuer double (`QUADER_E2E_OIDCSTUB=1`). Before the snapshot the test
registers a CI issuer of the double with single-use subject tokens and a clock skew of 5 s, two policies on `bak-npm`, and four mappings of the issuer's system tier: M0 (priority 5, project R), M1 (10) and M2 (20, read and
deploy) for project P, M3 (30) for project Q; an exchange for P names M1. After the snapshot M1 is disabled (a `PUT` with `enabled: false`) and a subject token for R is minted. After the restore: the restore's output lists
`ci.mapping.disabled` of M1 as applied and of M2 and M3 as suspended, M0 stays enabled, a fresh token for P answers `400 no_matching_mapping` (R-CI-020, Q-CI-11); the token minted before the restore finished answers `400
subject_token_predates_restore`, a token minted more than the skew after `restored_at` is exchanged through M0, and its second use answers `subject_token_replayed` (R-CI-018, R-CI-029). The restored installation has the
source's base URL (its edge port) and the dev CA at the source's path, so it accepts the source's audience and verifies the double's certificate.

**Measured on the dev cluster** (kind with four nodes on a laptop, runs of 2026-11-07; the numbers are measured, not promised, Q-BAK-48; `backup-timings.json` of the leg has them per run).

| What | Measured |
|---|---|
| Backup Job during the load (12 reference files of 1 MiB at 1 to 2 MiB/s, then about 1,000 files of the earlier runs) | 15 s from the creation of the Job to its end; during it the load published 19 npm packages, 19 NuGet packages and 19 files, deleted 7 files, marked 2 or 3 trashed, with 0 errors |
| Full backup into a fresh target, 1,232 blobs, 132,051,237 bytes | server-side copy: run under 1 s, Job 4.5 s; streamed through the pod: run 2 s (63 MiB/s), Job 6.6 s |
| Restore Job, the same backup | 6.6 s: schema 0.20 s, blobs 0.50 s, load 0.36 s, forward 0.002 s, fix-ups 0.013 s, journal 0.40 s, verification 0.005 s, finish 0.001 s; the second installation's infrastructure took 33 to 55 s, the final `helm upgrade` with ready roles 16.6 s |
| The restored installation judged | 1,036 untrashed file items fetched with `GET /files/…` and 1,037 blob objects hashed (about 1.5 minutes with eight readers in the Job), `npm view` of 39 packages and the NuGet version lists of 34 packages equal the database, `verify --deep` exits 0 in 5 s |
| Drain of the node of a backup pod | the drain 18 s, the Job (`backoffLimit: 0`) Complete after 128 s with a second pod |
| `kill -9` of a backup pod (lease 20 s, heartbeat 2 s) | the retry pod took over and the Job was Complete 1 min 49 s after the kill |
| Drain of the node of a restore pod during the blob copy | the drain 26 s, the Job (`restore.backoffLimit: 0`) Complete with a second pod |
| `kill -9` of a restore pod during the blob copy | the next pod resumed and the Job was Complete 59 s later |

The runs of 2026-11-07 each ran on this cluster after `make image`; `TestBackupDrain` (four subtests), `TestBackupDrill` (five) and `TestBackupJournal` (seven) passed in full.

### Findings of the backup tests

| Finding | Cause | Fix |
|---|---|---|
| The first backup Job of the dev cluster failed at the probe of the target: `PutObject … InternalError (HTTP 500)` | the default `backup.target.sse.mode` is `s3` and the dev SeaweedFS has no KMS | `backup.target.sse.mode: none` in `values-dev.yaml` and `values-restore.yaml` (Q-HA-156) |
| `helm upgrade` of the dev release failed at the migration Job: `migration 00002_storage_core.sql was changed after this database applied it` | the dev database was installed with an earlier build; before the first stable release a changed migration file needs a new database (Q-ARCH-340) | the database `quader` was dropped and created again by hand (the steps of `resetInstallation`); no product change |
| The load's scenario waited for two minutes for the first trashed item: `relation "blob_gc_queue" does not exist` | the trigger of `items` names its tables without a schema and psql's `search_path` was `public`; the replicas set `search_path` to the schema | the load's SQL sets `search_path` to `quader` first; no product change (a statement written by hand outside a replica needs the same) |
| The npm client call failed with `npm: No such file or directory` | the client pods have the wrappers `npm10` to `npm12`, not `npm` | `npm11`, as the CI tests do |
| 294 `GET /files/…` of the restored installation answered `429 rate_limited` | the read class of the token (R-API-016) | the test honours `Retry-After` |
| A drain test counted one pod for a Job that had been drained | the evicted pod is deleted, so it is gone from the list | the pods a Job created are counted from its `SuccessfulCreate` events |
| The restore Job of the drain test ended before the drain started | the restore has no rate limit and copies server-side, which takes under a second on this data | the restore Jobs of the drain tests stream through the pod with one worker (`QUADER_BACKUP_COPY_SERVER_SIDE=never`); the restore Job has no scheduling values, so the test steers its pod by cordoning |
| The overview of the restored installation was 2 blobs behind the `blobs` table, and the table had 259 rows more than at the end of the restore | the restore recounts the usage counters and the blobs' equal the table at its end (`701 totals, 0 physical deltas, 701 live, 701 rows; 1 repository deltas`: the replay of the journal runs after the recount and moves the unpublished npm tarball to the trash can, whose delta the first fold takes); `ui_assets` is a transient table, so the replicas that start publish the blobs of the UI bundle again, and the usage fold follows | no defect; the test judges the equality at the end of the restore and again once the roles have started and the fold has run |
| The restored database listed no backup run | `backup_run` is a transient table (R-BAK-004): the run is the source installation's record | the test reads the run and the stored backups from the source's API and the restore origin from the restored one |
| A replayed update of an exposure rule from `releases/**` to `releases/2.0/**` was `suspended`, not applied | the comparator compares patterns as strings, never by glob containment (Q-EP-79), so the rule is disabled | as specified (R-EP-020): the test narrows one rule provably (a pattern leaves the include list) and one unprovably, and expects the second disabled |

**Not covered by the backup tests** (the mechanism is covered by the integration tier, [test/integration/backup](../../test/integration/backup)):

- Scenarios 2, 5, 7 and 10 of R-BAK-029 run without a cluster (`scenario_*_test.go`), against the shared integration stack and the real S3 store; scenario 1 also runs there, with generic files.
- A kill at steps 2 and 4 of a restore: the load is a transaction of milliseconds on the drill's data, so a pod cannot be killed there reliably from outside. The binary is killed at steps 2, 3 and 4 by
  `TestR_BAK_021_KillNine` (integration).
- Hand-written journal objects (R-AUTHZ-031, held by the integration tests `TestR_HA_054_*`) and the restore across two releases
  (R-BAK-023, [H-568](../spec/backup-and-restore.md#h-568--the-restore-across-releases-and-across-postgresql-major-versions-is-not-run-by-the-drill)) are not run on the cluster.
- The exposure rules of E5.12 are judged in the restored database, not through the second endpoint: the restored installation has no endpoint `customers` (values-restore.yaml configures the default
  endpoint only), so no request reaches a rule there.
- The browser journey `16-backups.spec.ts` runs against the source installation (the restored one has no edge and no identity provider); the restored installation's side of the screen is the summary
  of the API (`restoredFrom`), which `TestBackupJournal` reads.
- The trash can serves no file's bytes: a trashed item's blob is judged through the restored bucket (Q-BAK-46).

## The point-in-time restore drill

The second restore drill of exit criterion E5.1 ([roadmap](../coverage/roadmap.md)): the platform layer of [R-HA-023](../spec/ha-and-helm.md#r-ha-023--backup-of-postgresql-object-storage-and-keys)
restored by the steps of [R-HA-025](../spec/ha-and-helm.md#r-ha-025--restore-procedure), on the installation itself. The quader-backup drill into an empty namespace is
[above](#the-backup-tests). Decisions: [Q-HA-210](../spec/ha-and-helm.md#q-ha-210--the-platform-layer-of-r-ha-023-in-the-dev-stack-is-opt-in-quader_pitr1-installs-the-barman-cloud-plugin-by-pinned-manifest-and-keeps-the-archive-on-the-dev-seaweedfs-over-tls)
and [Q-HA-211](../spec/ha-and-helm.md#q-ha-211--the-point-in-time-drill-restores-the-installations-own-database-into-a-new-cluster-and-does-steps-5-and-7-of-r-ha-025-with-the-commands).

**The platform layer in the dev stack.** `QUADER_PITR=1 make dev-up` (the set `backup-pitr` exports it) installs the Barman Cloud plugin of CloudNativePG
(`DEV_BARMAN_PLUGIN_*` in [versions.env](../../tools/versions.env): the release manifest by SHA-256, the operator and sidecar images by digest, fetched by
`make dev-charts` in CI), applies the `ObjectStore` [pitr.yaml](../../deploy/dev/pitr.yaml) and adds `spec.plugins` to the Cluster `quader-db`. The WAL goes to
`s3://quader-pg-archive/` on the dev SeaweedFS over TLS (the dev CA as `endpointCA`), with the login `quader-s3-pg-archive`, which reaches no other bucket. It is off by default: it adds a Deployment, a sidecar to both PostgreSQL pods
and a rolling restart of the cluster. The switch is sticky for a cluster that exists. [pitr.sh](../../deploy/dev/pitr.sh) is the PostgreSQL side: `backup` (a `Backup`
of method `plugin`), `archive-wal` (`pg_switch_wal` and wait for the archiver), `restore <time>` (the Cluster `quader-db-pitr` from
[pitr-restore.yaml](../../deploy/dev/pitr-restore.yaml): `bootstrap.recovery` from the plugin's external cluster with `recoveryTarget.targetTime`), `down`.

**The drill** (`TestBackupPITR_R_HA_025_R_HA_023_R_HA_054_PointInTimeRestoreOfThePlatformLayer`, [backup_pitr_test.go](../../test/e2e/backup_pitr_test.go), `make e2e SET=backup-pitr`,
CI: a step of the nightly job `e2e-backup`). Stages, each stops the drill when it fails:

| Stage | What it does | What it asserts |
|---|---|---|
| base backup | `pitr.sh backup`, records `system_state.keyspace_id` | the archiver has shipped a segment without failure |
| before *t* | two 512 KiB files (`keep`, `gone`), an npm package 1.0.0, a service-account token | the token works |
| a backup before *t* | a Job from the backup CronJob, in a target prefix of the drill's own | the run record names the backup; the target's marker names the source's incarnation |
| after *t* | *t* from `clock_timestamp()` of the primary, then the token is revoked, `post.bin` and npm 1.1.0 are written, `gone` is deleted (journaled, [Q-STOR-792](../spec/storage.md#q-stor-792--the-platform-journals-every-formats-removal-and-restore-and-its-replay-goes-through-the-trash-can)), removed from the trash can (`DELETE /api/v1/trash-can/items`) and collected (grace 0 s, so the versioned bucket gets a delete marker), the revocation journal is shipped, `pitr.sh archive-wal` | the blob row of `gone` is collected |
| step 1 | `helm upgrade` with `postRestore.hold=true` and every role and pool at zero (Q-HA-212), then the running backup Job is deleted | no replica is left |
| step 2 | `pitr.sh restore <t>` | the new database holds `keep` and `gone`, not `post`; the token is **not** revoked in it |
| steps 3 and 4 | `helm upgrade` with `config.database.host`, `secrets.database` and `secrets.databaseCA` of `quader-db-pitr`, `postRestore.enabled` (journal credentials `static`, the dev login) | the Job's output lists `token.revoked` and the `artifact.deleted` of `gone` as applied and a `storage verify:` line with at least one blob without object (Q-HA-213); the token is revoked in the new database; `keyspace_id` differs; the deletion pause is set |
| step 5 | `quader admin storage restore-versions --before <t> --credentials-file …` as a one-off Job with the pod template of the post-restore Job (`pitrAdminJob`) | the totals line reports at least one blob restored and none still without object |
| step 6 | `helm upgrade` with the normal values on the new cluster | the roles are live and the administrator's token works; `quader admin storage verify` in the worker pod exits 0 with no blob without its object |
| the result | reads through the edge | `keep` answers 200 with its SHA-256; `gone` (withheld by the replay) and `post.bin` 404; the packument lists only 1.0.0; the revoked token answers 401 |
| the trash can | lists `gone` and restores the replay's deletion (`POST /api/v1/trash-can/restorations`) | one entry with the SHA-256 of `gone`, one file restored, and `gone` answers 200 with its SHA-256: the replay deleted nothing and step 5 brought its object back |
| step 7 | an S3 Job (the object written after *t* is still there), `kubectl exec deploy/quader-worker -- quader admin maintenance resume-deletions`, a collection run | the object written after *t* was not deleted while the pause was set; the command reports the post-restore's pause cleared and `system_state` holds none |
| the next backup | two Jobs from the backup CronJob in the same prefix: `quader backup create --trigger schedule --adopt-target`, then `quader backup list` | the backup completes, `system.backup.target_adopted` names the source's incarnation, and the list names both backups ([Q-ARCH-1544](../spec/architecture.md#q-arch-1544--the-point-in-time-drill-ends-with-a-backup-that-adopts-its-target)) |

The test's cleanup returns the release to `quader-db` (`helm upgrade` with the profile's values) and deletes `quader-db-pitr`. Once step 4 began, the post-restore may have written the new incarnation into the marker `quader/_connection` ([Q-BAK-133](../spec/backup-and-restore.md#q-bak-133--a-restore-writes-its-incarnation-into-every-connections-marker-before-step-3)), and the start check refuses every replica on `quader-db`; the cleanup first sets the roles to zero and deletes the marker, as the refusal says for an abandoned restore, and the start writes it anew. Every `helm upgrade` of the drill passes `--force-conflicts` ([Q-HA-289](../spec/ha-and-helm.md#q-ha-289--the-point-in-time-drill-and-the-dev-stacks-release-install-take-over-the-replica-counts-that-earlier-tests-set-with-kubectl)): a Deployment whose `spec.replicas` an earlier test scaled with `kubectl` would otherwise stop the upgrade. Start the set on a cluster whose PostgreSQL has finished the rollout that `QUADER_PITR=1` causes (`kubectl -n quader wait --for=condition=Ready cluster/quader-db`); the migration Job fails while the primary restarts. **Not verified by the drill:** the ETag
bullet, the orphan sweep after the resume and the run with `backup.revocation_journal.enabled: false` of R-HA-025's acceptance criteria. Steps 5 and 7 call the product's commands; step 7 runs in a pod of the started installation because the post-restore Job and its credentials ConfigMap are gone after the upgrade of step 6.

## The edge and alert tests

Exit criterion E5.5 of the [roadmap](../coverage/roadmap.md) has three parts that need a cluster: R-HA-038 and R-HA-039 through an HTTPRoute on an existing
Gateway as well as through the Ingress (and R-HA-053's Gateway the chart creates, with a ping and a small file), and the alerts of R-HA-045 in their R-HA-052 scenarios. Each is a profile of the dev stack that installs what it needs
(`QUADER_PROFILE=edge` and `alerts`, [local-profile.md](local-profile.md#the-edge-profile)) and a set; the production example values it also names are
rendered by the chart tests ([helm-chart.md](helm-chart.md)).

### The edge set

`make e2e SET=edge` ([edge_test.go](../../test/e2e/edge_test.go)) switches the cluster to the profile `edge` and starts one NuGet and one npm client pod
(`QUADER_E2E_NUGET_CLIENTS_WORK` sizes the work volume of the NuGet pod, 4Gi by default, enough for the 1 GiB package). The profile's HTTPRoute has two parents,
`shared` and the chart's own `quader-gateway` (`gateway.create`), and Envoy Gateway runs a proxy for each; the fixture waits for the chart's Gateway to be
`Programmed` and for the route to be accepted by both.

```mermaid
flowchart LR
  pod[NuGet clients pod: curl --connect-to] --> ing[HAProxy Ingress] --> q[Quader Services]
  pod --> shared[Gateway shared: proxy, policies of gateway.yaml] --> q
  pod --> own[Gateway quader-gateway of the chart: proxy] --> q
```

`TestEdge_R_HA_053_APingAndAFileThroughTheGatewayTheChartCreates` sends a ping and a file of 1 KiB through the chart's Gateway: the upload answers 200 or 201
and the download has the file's SHA-256 ([Q-HA-567](../spec/ha-and-helm.md#q-ha-567--the-nightlys-edge-leg-sends-a-ping-and-a-small-file-through-the-charts-gateway)).
`TestEdge_R_HA_039_TransfersThroughTheIngressAndTheGateway` has, for the Ingress and for `shared`:

| Subtest | What it shows |
|---|---|
| the edge under test | the Gateway's proxy adds `x-envoy-upstream-service-time` to the answer (`enableEnvoyHeaders` of the ClientTrafficPolicy) and the Ingress's controller does not, so a request cannot reach the other edge unseen |
| `curl -T` of 6 GiB | the upload succeeds (HTTP 200 or 201) and the download of the same object has the SHA-256 of the bytes that were sent: they are made from `/dev/urandom` while they are sent (`tee` into `sha256sum`, `curl -T -`, chunked, at 150 MB/s) and are written to no file; the object is deleted afterwards |
| `curl --limit-rate 2M` | a 2 GiB object read at 2 MiB/s answers 200, delivers every byte and takes more than 15 minutes ([Q-HA-261](../spec/ha-and-helm.md#q-ha-261--the-slow-download-of-r-ha-039-reads-a-2-gib-object-the-6-gib-object-is-downloaded-at-full-speed-and-compared-by-its-sha-256)) |
| `dotnet nuget push` of 1 GiB | a package that `dotnet pack` makes around a random content file is accepted by a local NuGet repository |
| `npm publish` of 200 MB, `npm view`, the packument, the UI | `@acme/ui` with a 200 MB file is published; `npm view @acme/ui version` and `GET .../npm/e2e/<repo>/@acme%2fui` (the encoded slash) answer with the version, the packument from a `packages` pod; `GET /` answers 200 from an `api` pod (R-HA-038) |

`curl` runs in the NuGet pod and reaches an edge by name with `--connect-to localhost:<port>:<Service>:443`: the URL stays `https://localhost:<port>`, so the
certificate is verified for `localhost` with the dev CA, and the connection goes to the Service of the Ingress controller or of the Gateway's proxy
(`envoy-gateway-system`, found by the labels the controller puts on it). `dotnet` and `npm` need the forwarder of their pod (the base URL Quader hands back is the
same for both edges), which the test points at an edge through `/tmp/target` and returns to the Ingress at the end. The uploads and downloads of 6 GiB and 2 GiB are streamed and rate-limited because two runs of this set on the shared large runner (2026-11-09) ended with "the runner lost communication" about six minutes after the set began, when the pod wrote its 8 GiB of files beside the spool and the blob store; the cause was not proved (no log of the host survived). Every transfer of minutes runs detached in the pod
(`nohup`, an exit file and an output file that the test polls), so no exec session to the API server has to last 17 minutes. The two 2 GiB reads run side by side;
the uploads run one after the other, because a `packages` pod spools one upload of 6 GiB (`spool.sizeLimit: 10Gi` in [values-edge.yaml](../../deploy/dev/values-edge.yaml)).
The 6 GiB object is the same bytes through both edges, so the blob store deduplicates the second upload by SHA-256 after the edge has carried it; the multipart path
of S3 is exercised by the first. The Envoy side of R-HA-039 is the policies of [gateway.yaml](../../deploy/dev/gateway.yaml) (the example the spec shows, plus no
request-received timeout and an idle timeout of one hour), the HTTPRoute's `timeouts` of two hours and the BackendTLSPolicies the chart renders.

Measured on the dev cluster (arm64 laptop, 2026-11-09, both edges): the upload of 6144 MiB took 1m16s and the download 46s through each, the push of the 1 GiB
package 14s, the publish of 200 MB 11 to 12 s, and the two reads of 2 GiB at 2 MiB/s 17m7s each; the set took 25 minutes. The first full-size runs failed on the dev
stack, not on an edge: the SeaweedFS of the dev profile allowed 100 volumes of 128 MB (`-volume.max`), which the data of earlier suites and a 6 GiB object (48 volumes) exceed, and
the store answered the upload with `503` after a minute; it allows 400 now ([s3.yaml](../../deploy/dev/s3.yaml)). In CI the leg `e2e-edge` runs at full size on a `large` runner and has passed in every full nightly since 2026-11-19 (27 to 31 minutes).

### The alerts set

`make e2e SET=alerts` ([alerts_test.go](../../test/e2e/alerts_test.go)) switches to the profile `alerts` on the cluster without the poolers, waits until the Prometheus has loaded the rules of the chart, scrapes every replica and has kube-state-metrics series, and records the alerts
that already fire after two minutes (none on a fresh cluster; on a cluster that earlier suites used, for example the claimed-name match that the vulnerability tests leave
in the database, `QuaderVulnerabilityClaimedNameMalicious`): "Maintenance stays quiet" leaves exactly those names out of its reading. It reads the Prometheus through the API server's Service proxy (`/api/v1/alerts`, `/api/v1/query`). The tests run in the order of the file
(`QuaderValkeyFailoverFlapping` stays firing for an hour after its own scenario, so "Maintenance stays quiet" is first):

| Test | Scenario of R-HA-052 and R-OPS-046 | What it requires |
|---|---|---|
| `TestAlerts_R_OPS_046_MaintenanceStaysQuiet` | drain variants A, B, C and E (`prepareVariantDrain` of [drain_variants_test.go](../../test/e2e/drain_variants_test.go), variant A added for it), the planned failover of Valkey, a rolling restart of the three roles | each drain having run (its own conditions are the drain tests'), then no alert of the chart firing at any evaluation of the window (`max_over_time(ALERTS{alertstate="firing"}[window])`), except `QuaderValkeyFailoverFlapping` when the window held two or more primary changes ([Q-HA-264](../spec/ha-and-helm.md#q-ha-264--maintenance-stays-quiet-runs-the-drain-variants-a-b-c-and-e-the-planned-failover-and-the-rolling-restarts-without-client-load-and-reads-the-window-back-from-the-prometheus)) |
| `TestAlerts_R_OPS_046_ValkeyOutage` | Valkey and the Sentinels stopped until both alerts have fired, a little over 5 minutes (the `for` of the second) | `QuaderValkeyUnavailable` fires; `quader_valkey_available` is 0 on every replica and `quader_valkey_degraded_total` grows (R-OPS-045); `QuaderValkeySentinelsDegraded` fires; both resolve after the return |
| `TestAlerts_R_OPS_046_OneReplicaCutOffFromValkey` | a NetworkPolicy denies one pod the egress to the Valkey pods | `QuaderValkeyUnavailableSingleReplica` fires and `QuaderValkeyUnavailable` does not; it resolves when the policy is lifted |
| `TestAlerts_R_OPS_046_ValkeyFailoverFlapping` | three `SENTINEL FAILOVER` | each one raises `quader_valkey_primary_changes_total` by one on every replica, the fast path is subscribed again and `quader_valkey_primary_views` is back to 1 (R-OPS-045); `QuaderValkeyFailoverFlapping` fires |
| `TestAlerts_R_OPS_045_SlowValkey` | `CLIENT PAUSE 4000 ALL` ([Q-OPS-197](../spec/operations-and-observability.md)) | `quader_valkey_errors_total{kind="timeout"}` grows and a circuit opens |
| `TestAlerts_R_OPS_046_PostgreSQLOutage` | PostgreSQL fenced for 3 minutes under a read loop | `QuaderDatabaseUnreachable` fires and resolves |
| `TestAlerts_R_OPS_046_RoleBelowTwoReplicas` | the worker Deployment scaled to one replica | `QuaderReplicasNotReady` fires for `quader-worker` only and resolves ([Q-HA-264](../spec/ha-and-helm.md)) |
| `TestAlerts_R_OPS_046_BackupFailedAndStale` | the process of a backup run killed with kill -9 from the node; then the interval lowered to a minute with the CronJob suspended | `QuaderBackupFailed` fires and a successful run resolves it; `QuaderBackupStale` fires and resolves ([Q-OPS-196](../spec/operations-and-observability.md)) |

Not covered: `QuaderObjectStoreUnreachable`, `QuaderValkeyPrimaryDisagreement` and `QuaderControlConnectionWaits` are tested by their rule tests only (the scenarios
need a blocked Sentinel path and a test build that holds the control connection); the faults run without client load ([Q-HA-264](../spec/ha-and-helm.md)); drain variant D
is not in the set, so no Prometheus watches a drain of a pooler instance ([Q-HA-509](../spec/ha-and-helm.md#q-ha-509--drain-variant-d-stays-out-of-the-set-alerts-which-runs-without-the-poolers)).

### Running it

```shell
make dev-up
make e2e SET=edge      # about 90 minutes: two uploads of 6 GiB and 2 GiB, two reads of 17 minutes side by side, the pushes
make e2e SET=alerts    # about 2.5 hours: the quiet scenario about 30 minutes, the faults the rest
```

The legs run in the nightly workflow as the jobs `e2e-edge` (a large runner, the end of lane 2 of Q-ARCH-431) and `e2e-alerts` (a GitHub-hosted runner), and on a
dispatch (`-f sets=e2e-edge,e2e-alerts`). A red leg is a finding, not a blocker (owner, 2026-11-01).

## The Ansible tests

The Ansible Galaxy registry ([R-ANS-032](../spec/formats/ansible.md#r-ans-032--test-suites), Q-ANS-23) has a set of its own, `ansible`, with the real `ansible-galaxy`. The set runs in the scatter profile (three packages replicas, every request to another one) against the counting Galaxy test upstream of [ansible-remote.md](ansible-remote.md) and the two client pods below. Every command of a test runs in a clean home, with an `ansible.cfg` the test writes, or with the snippets the client setup API renders, pasted unchanged. The collections are built in the pod with `ansible-galaxy collection init` and `build`.

### The Ansible clients

Two clients, each in a pod of its own ([Q-ANS-49](../spec/formats/ansible.md#q-ans-49--the-client-images-the-python-each-release-supports-every-dependency-pinned-no-credential-and-no-ca-baked-in), [Q-ANS-50](../spec/formats/ansible.md#q-ans-50--the-client-pods-the-dev-ca-by-environment-variable-every-command-in-a-clean-home)):

| Pin | Image | ansible-core | Python |
|---|---|---|---|
| `E2E_ANSIBLECLIENTS_CORE217_VERSION`, `E2E_ANSIBLECLIENTS_CORE217_IMAGE` | `docker.io/library/python:3.11-slim-bookworm` | 2.17.14 (supports Python 3.10 to 3.12) | 3.11 |
| `E2E_ANSIBLECLIENTS_CORE221_VERSION`, `E2E_ANSIBLECLIENTS_CORE221_IMAGE` | `docker.io/library/python:3.13-slim-trixie` | 2.21.6 (supports Python 3.12 to 3.14) | 3.13 |

The tag of an image pin is the Python the release runs on and never moves ([renovate.json](../../renovate.json) takes the digest only). The ansible-core versions are edited by hand together with the constraints files [constraints-2.17.txt](../../test/e2e/ansibleclients/constraints-2.17.txt) and [constraints-2.21.txt](../../test/e2e/ansibleclients/constraints-2.21.txt), which pin every dependency of `pip freeze` with the SHA-256 of its wheels for `amd64` and `arm64`; the image installs from them with `--require-hashes` (Q-ANS-5394). `make versions-check` runs [check-pins.mjs](../../test/e2e/ansibleclients/check-pins.mjs), and `TestAnsibleClients` compares `ansible-galaxy --version` with the pins.

| Part | What it is |
|---|---|
| images | `make ansible-clients-image` runs [test/e2e/ansibleclients/build.sh](../../test/e2e/ansibleclients/build.sh): the forwarder of the npm clients for `linux/<arch>`, then the one [Dockerfile](../../test/e2e/ansibleclients/Dockerfile) per client (`quader-e2e-ansibleclients-<core217\|core221>:dev`). Test images, never pushed; the base, the version and the series are build arguments without a default |
| what the image adds | `curl` (the upload through `/files/`), the forwarder, the entrypoint, and `quader-clean` ([clean.sh](../../test/e2e/ansibleclients/clean.sh)): it runs a command in a new home that is removed afterwards, so that no `ansible.cfg`, `~/.netrc`, galaxy cache or installed collection of an earlier scenario reaches it |
| trust | the pod's environment sets `SSL_CERT_FILE` to the mounted dev CA; `ansible-galaxy` has no CA option and uses the default verify paths of Python. Nothing is baked into an image |
| pods | [deploy/dev/ansible-clients.yaml](../../deploy/dev/ansible-clients.yaml), rendered once per image with `sed` by [deploy/dev/e2e.sh](../../deploy/dev/e2e.sh) (marker `F0 ansible`): pods `quader-e2e-ansible-<core217\|core221>` in the namespace `quader-e2e-ansible` (Pod Security `baseline`), on the control-plane node, no ServiceAccount token, no credential. The dev CA is the ConfigMap `quader-e2e-ansible-ca` |
| tests | [ansible_clients_test.go](../../test/e2e/ansible_clients_test.go): `ansiblePod`, `ansibleTry` (a script in a clean home through `kubectl exec`), `ansibleEdge`, and `TestAnsibleClients`; the harness is [ansible_env_test.go](../../test/e2e/ansible_env_test.go) |

### The Ansible tests

Each test runs for both clients. R-ANS identifiers are in the names of the subtests.

| Test | File | What it proves |
|---|---|---|
| `TestAnsibleClients` | [ansible_clients_test.go](../../test/e2e/ansible_clients_test.go) | each pod runs the ansible-core release and the Python its pins name, verifies the edge's certificate with the dev CA, and starts every command in a clean home |
| `TestAnsibleLocal` | [ansible_local_test.go](../../test/e2e/ansible_local_test.go) | `collection publish` prints the import messages; `install` of a collection and its dependency six times over random replicas; a `requirements.yml` with a pinned version and a range; a retry of the same archive succeeds and leaves one version; other bytes under an existing version are refused and the version list stays; the discovery document of a local repository lists `v3` and no `v1` |
| `TestAnsibleAuth` | [ansible_auth_test.go](../../test/e2e/ansible_auth_test.go) | a publish with `--token`; an install with `token=` in `ansible.cfg`, with the variable of the server (which beats a wrong `token=`) and with a username and the token as the password; a wrong token and no token are refused with the client's 401; a publish without a token is refused |
| `TestAnsibleRemote` | [ansible_remote_test.go](../../test/e2e/ansible_remote_test.go) | `acme.tools` and its dependency through a remote over the stub; the second client costs the upstream no request; a pinned version; a role (with the netrc line) and a collection of one `requirements.yml`; the second client's role install costs the upstream no request; a role archive without the netrc line fails with 401; the role version on an unlisted host is not offered |
| `TestAnsibleDigest` | [ansible_digest_test.go](../../test/e2e/ansible_digest_test.go) | the stub's `wrong_digest` archive is refused, nothing is installed, and the install succeeds once the upstream is right again |
| `TestAnsibleSnippets` | [ansible_snippets_test.go](../../test/e2e/ansible_snippets_test.go) | the configure, install, requirements and publish snippets the setup API renders work when pasted |
| `TestAnsibleVirtual` | [ansible_virtual_test.go](../../test/e2e/ansible_virtual_test.go) | a publish through the virtual repository lands in the deployment target and installs from the virtual address; the local member's collection and the remote member's (a dependency included) install through one address; the name the local member published first is claimed, so the remote's versions of it are not offered; a version that a path pattern of a grant hides stays hidden from the list and from the install of that principal |
| `TestAnsibleMirror` | [ansible_mirror_test.go](../../test/e2e/ansible_mirror_test.go) | a pass of the pattern `acme.*` against the stub completes; with the stub's connections cut, both clients install a collection and its dependency and an older version, a collection the pattern does not select is absent, and the stub delivered no answer after the cut |
| `TestAnsibleDocsLocal` | [ansible_docs_test.go](../../test/e2e/ansible_docs_test.go) | a collection with a README, a Markdown file and a module is built in the pod, published and installed by both clients; the Galaxy route `docs-blob/` answers its document with the client's token and refuses without one; the tree has the README and the file first and the module; the module page has its parameters, the suboption, the return value and the examples; a search keeps the counts and narrows the entries, one character is refused; the import task is listed by collection and version |
| `TestAnsibleDocsRemote` | [ansible_docs_test.go](../../test/e2e/ansible_docs_test.go) | after an install through a remote over the stub the documentation becomes available by the fetch job; the tree is the upstream's (module, filter without documentation, role); no served document or page holds script, an event handler or a `javascript:` link although the stub's README does; reads cost the upstream no further docs request |
| `TestAnsibleDocsVirtual` | [ansible_docs_test.go](../../test/e2e/ansible_docs_test.go) | through the virtual repository the documentation of a collection published into the deployment target is generated and read from the target, that of a collection only the remote member serves is the member's and sanitized |
| `TestAnsibleDocsJourney` | [ansible_docs_test.go](../../test/e2e/ansible_docs_test.go) | the browser journey [formats/ansible/docs.spec.ts](../../web/e2e/formats/ansible/docs.spec.ts) (`playwright.formats.config.ts`, [A format's browser journeys](#a-formats-browser-journeys)): the tabs, the tree with its counts, the search, the module page, Contents and Import log of a published collection, the remote's documentation without script, the layout at 1440 and 390 px, axe in both colour schemes. The wiki row of R-ANS-046 is added with the wiki part of the repository. The set `ansible` runs it like every other `TestAnsible...`; its Playwright run needs `npm ci` in `web/` and the Chromium of `npx playwright install` on the host (the job `e2e (ansible)` installs both behind `make dev-up`) |
| `TestAnsibleClosing` | [ansible_closing_test.go](../../test/e2e/ansible_closing_test.go) | with Valkey stopped, a publish and installs through a local repository and an install through a remote (CI: the leg `ansible-closing` of a `closing=true` dispatch) |

The set's other browser journey is [formats/ansible/repository.spec.ts](../../web/e2e/formats/ansible/repository.spec.ts) (`TestAnsibleJourneys_R_UI_047_SetupAndSettings`): the page Set up client of a local repository, the netrc line of the roles behind the fold **To install roles**, which it opens as a reader does, and below the snippets the heading **Guide** over closed rows, **What a local repository is** first (R-UI-125, Q-UI-805); the repository page's **Set up client** that leads there, and the two closed sections Import tasks and Tombstones of its settings.

### Running the Ansible clients

```shell
make image VERSION=dev && make dev-up
make e2e SET=ansible-clients       # build the two client images, start the pods, run TestAnsibleClients (the pods stay up)
make e2e SET=ansible-clients-down  # remove the pods and their namespace
make ansible-clients-image         # only build the two images into the local Docker
```

`QUADER_E2E_ANSIBLE_CLIENTS_TARGET` and `QUADER_E2E_CLIENTS_IMAGE_BUILD=0` act as for the other client pods (`named_clients_up ansible` of `e2e.sh`). The set `ansible` (`QUADER_E2E_ANSIBLESTUB=1` deploys the counting Galaxy test upstream of [ansible-remote.md](ansible-remote.md)) and `ansible-closing` are selected in the same marker. CI runs `ansible` as the job `e2e (ansible)` of Test and Release on every change that touches the format; it does not hold Semantic Release back.

```shell
make e2e SET=ansible          # every TestAnsible... and TestAnsibleClients
make e2e SET=ansible-closing  # TestAnsibleClosing: Valkey stopped (needs the closing run)
```

## The Terraform tests

The Terraform and OpenTofu registry ([R-TF-014](../spec/formats/terraform.md#r-tf-014--the-test-suites), Q-TF-4) has a set of its own,
`terraform`, with the real `terraform` and `tofu`. A module address starts with the registry's host and has no port, and the clients read
the registry only at the root of a host, so the set needs a host bound to its repository on 443: the dev values bind
`tf-registry.quader.localhost`, a second name of the default endpoint, to `e2e/terraform`
([Q-TF-34](../spec/formats/terraform.md#q-tf-34--the-dev-profile-binds-a-second-name-of-the-default-endpoint-not-the-main-host)), and
`tf-limits.quader.localhost`, a third, to `e2e/terraform-limits`, the repository of the case of the download limits, whose rule must
meet no other case
([Q-TF-37](../spec/formats/terraform.md#q-tf-37--the-sets-case-of-the-download-limits-has-a-repository-and-a-bound-host-of-its-own)),
and `tf-remote.quader.localhost`, a fourth, to `e2e/terraform-remote`, the remote repository of the case of the remote modules (R-TF-017).
Each test makes the repository it uses and deletes it at its end; the publisher's policy names all four by the glob `terraform*`.

The remote's upstream is the counting Terraform test upstream [test/terraformstub](../../test/terraformstub), which
`deploy/dev/e2e.sh` (marker `TF-6 terraform-stub`, switch `QUADER_E2E_TERRAFORMSTUB=1` of the set) builds (`make terraform-stub-image`),
loads into kind and starts from [deploy/dev/terraformstub.yaml](../../deploy/dev/terraformstub.yaml): the Service
`terraformstub.<ns>.svc` on 443 with a certificate of the dev CA that also names `github.com` and `codeload.github.com`. Its download
answers name `git::https://github.com/<owner>/<repo>?ref=<commit>`, the production form, so Quader translates them and fetches the
archive from `codeload.github.com`; the step adds a `hosts` block to the cluster's CoreDNS that answers that name with the stub's Service
address, and restarts CoreDNS (a few seconds). The entry stays while the kind cluster lives and is written again by every run; nothing
outside the cluster resolves it. The set
stays in the default profile: what the scatter profile shows is the same for every format. Every command runs in a clean home with the
snippets the client setup API renders for the repository, unchanged but for the examples a reader replaces.

### The Terraform clients

Three clients, each in a pod of its own (Q-TF-4: the oldest supported release and the newest of each project):

| Pin | Client | Image base |
|---|---|---|
| `E2E_TERRAFORMCLIENTS_TERRAFORM15_VERSION` and its two `_SHA256_LINUX_*` | Terraform 1.5.7 | `E2E_TERRAFORMCLIENTS_BASE_IMAGE` (Debian 13 slim by digest) |
| `TERRAFORM_VERSION` and its two `_SHA256_LINUX_*` | the newest Terraform (1.17.3 on 2026-12-10) | the same |
| `TOFU_VERSION` and its two `_SHA256_LINUX_*` | the newest OpenTofu (1.13.11 on 2026-12-10) | the same |

The newest releases are the pins of the tools the repository runs anyway (`tools/versions.env`); 1.5.7 is edited by hand and stays on
1.5. `make versions-check` runs [check-pins.mjs](../../test/e2e/terraformclients/check-pins.mjs), and `TestTerraformClients` compares
the first line of `<cli> version` with the pins.

| Part | What it is |
|---|---|
| images | `make terraform-clients-image` runs [test/e2e/terraformclients/build.sh](../../test/e2e/terraformclients/build.sh): the forwarder of the npm clients for `linux/<arch>`, then the one [Dockerfile](../../test/e2e/terraformclients/Dockerfile) per client (`quader-e2e-terraformclients-<terraform15\|terraform\|tofu>:dev`): the release's archive from releases.hashicorp.com or the OpenTofu release on GitHub, checked against its SHA-256 pin. Test images, never pushed; the base, the client, the version and the digests are build arguments without a default. 1 min 18 s for all three on the development machine (`linux/arm64`, cold), 193, 250 and 235 MB |
| what the image adds | `curl` (the publish), `unzip`, the forwarder, the entrypoint, `CHECKPOINT_DISABLE=1`, and `quader-clean` ([clean.sh](../../test/e2e/terraformclients/clean.sh)): a command in a new home and working directory, so that no CLI configuration, `.terraform` directory or lock file of an earlier scenario reaches it |
| reach | the bound hosts resolve to the pod's loopback (`hostAliases`), where one forwarder listens on 443 and a second on the edge's port, both to the in-cluster edge, which reads the host from the client's SNI: a module address names the host without a port, the publish and the API the edge's address |
| trust | the pod's environment sets `SSL_CERT_FILE` to the mounted dev CA, which both clients' Go TLS reads. Nothing is baked into an image |
| pods | [deploy/dev/terraform-clients.yaml](../../deploy/dev/terraform-clients.yaml), rendered once per image by [deploy/dev/e2e.sh](../../deploy/dev/e2e.sh) (marker `TF-5 terraform`): pods `quader-e2e-terraform-<terraform15\|terraform\|tofu>` in the namespace `quader-e2e-terraform` (Pod Security `baseline`), on the control-plane node, no ServiceAccount token, no credential. The dev CA is the ConfigMap `quader-e2e-terraform-ca` |
| tests | [terraform_clients_test.go](../../test/e2e/terraform_clients_test.go): `tfPod`, `tfTry` (a script in a clean home through `kubectl exec`) and `TestTerraformClients`; the harness is [terraform_env_test.go](../../test/e2e/terraform_env_test.go) |

### The Terraform tests

| Test | File | What it proves |
|---|---|---|
| `TestTerraformClients` | [terraform_clients_test.go](../../test/e2e/terraform_clients_test.go) | each pod runs the release its pin names, reaches the bound host on 443 and the edge's port with the edge's certificate verified, and starts every command in a clean home |
| `TestTerraformModules` | [terraform_modules_test.go](../../test/e2e/terraform_modules_test.go) | the publish snippet uploads two modules with curl; Terraform 1.5.7 and the newest Terraform install both with the snippet of `TF_TOKEN_<host>`, the newest OpenTofu with the snippet of the credentials block of `~/.tofurc`; the second module is published as `Acme_Corp/Net-Work_2/aws` and asked for as `ACME_corp/net-WORK_2/aws`, so the path each client writes for upper case, `_` and `-` is folded by the registry (R-TF-003); each archive is read through the grant of `X-Terraform-Get` |
| `TestTerraformProviders` | [terraform_providers_test.go](../../test/e2e/terraform_providers_test.go) | the publish snippet uploads the release directory of `acme/inventory` 0.3.0, unchanged (a zip for `linux_amd64` and one for `linux_arm64`, each a shell script of about 60 bytes, and the manifest); each client installs it with the snippet of its setup, names the key ID the publish answers and `listTerraformSigningKeys` lists as the signer, unpacks the zip of its own platform, and writes both `zh:` and that zip's `h1:` into its lock file; no case alters the signature ([Q-TF-38](../spec/formats/terraform.md#q-tf-38--the-e2e-set-proves-the-clients-verification-by-the-key-they-name-not-by-an-altered-signature)) |
| `TestTerraform_R_STOR_071_ClientsCheckALink` | [terraform_links_test.go](../../test/e2e/terraform_links_test.go) | the set's case of [the signed links](#the-signed-links-cases): a fresh 0.3.0 whose zips carry the run's time; each client installs it through a link, and after `driver overwrite` of both zips refuses it on the checksum |
| `TestTerraformMirror` | [terraform_mirror_test.go](../../test/e2e/terraform_mirror_test.go) | a remote of the Terraform registry test upstream (below); the newest Terraform and the newest OpenTofu each write the snippet `<client>.mirror.configure`, require `<stub host>/hashicorp/null` with the snippet `<client>.mirror-provider.install` and run `init`: each writes the provider, version 3.2.4 and its `h1:` into its lock file (the log shows `Installed … v3.2.4 (verified checksum)`); the stub served the zip once for both clients (R-TF-012 item 5, R-TF-015) |
| `TestTerraformRemoteModules` | [terraform_remote_modules_test.go](../../test/e2e/terraform_remote_modules_test.go) | the newest Terraform and the newest OpenTofu each install `acme/network/aws` 1.0.0 and `acme/subnet/aws` 2.0.0 of the test upstream from `tf-remote.quader.localhost` in one `init`: Quader answers its own archive address with the grant, for `subnet` with `//modules/subnet` before it, fetches each archive from the stub's codeload route once for both installs and serves it without GitHub's top directory, so `main.tf` lies at the root of `.terraform/modules/network`, and `subnet`'s directory is `modules/subnet` of its package with its `../shared` resolved inside it (R-TF-017, Q-TF-60, Q-TF-61). Its first run, with the answer `archive.tar.gz//*`, failed with both clients: `Cannot find directory "*"` |
| `TestTerraformVirtualModules` | [terraform_modules_test.go](../../test/e2e/terraform_modules_test.go) | `acme/network/aws` is published into `e2e/terraform-member`, the one member of a virtual repository made as `e2e/terraform`; its download answer names the archive with the member's tag in `qdr_member` before the grant, and the newest Terraform and the newest OpenTofu each install the module through it in one `init`, so both keep the query an archive without it answers `404` to ([Q-TF-87](../spec/formats/terraform.md#q-tf-87--a-virtual-repositorys-archive-address-names-the-member-whose-download-answer-named-it)). Not run yet: written and compiled on 2026-12-16 without a cluster |
| `TestTerraformLogin` | [terraform_login_test.go](../../test/e2e/terraform_login_test.go) | the newest Terraform and the newest OpenTofu each run `login tf-registry.quader.localhost` in one `kubectl exec -i`: the client reads `login.v1` from the private repository's discovery document anonymously, curl in the pod stands in for the browser and reports the approval page, alice approves it from a browser session of the test, the pod's curl follows the redirect to the client's loopback, and the stored token answers `whoami` as alice (R-AUTH-036, R-TF-002) |
| `TestTerraformLimits_R_LIM_021_R_LIM_039_…` | [terraform_limits_test.go](../../test/e2e/terraform_limits_test.go) | the set's case of the download limits (R-LIM-039): a module in `e2e/terraform-limits`, a rule of one byte an hour for every technical token, the versions document and `awaitFlush`; each client's `init` is refused at the archive and prints `bad response code: 429.` without the reason, once, exit 1 (`noteRefusal`, a row of the manual's table) |

Measured locally on `linux/arm64` on 2026-12-11 (`make e2e SET=terraform` on a fresh `make dev-up`, beside a lint run): the go test of
the set 15.4 s: `TestTerraformClients` 2.8 s; `TestTerraformLimits_…` 6.3 s (its repository, the publish and the rule, 0.1 s until every
replica's index has the rule, 2.1 s for two rounds of the charge buffer, three refused `init` of 0.3 to 0.4 s each); `TestTerraformModules`
2.4 s (the cases 1.6 s, 0.3 to 0.4 s per `init` of two modules); `TestTerraformProviders` 3.3 s (the repository made again once the
modules' is deleted, and the publish, 2.2 s; the cases 1.0 s, 0.2 to 0.3 s per `init` of the provider). The whole step with the driver and the three pods 57 s. A second run the same day, on the release
`make dev-up` had upgraded to a newer image: the set 16.4 s (the clients 2.5 s, the limits 7.0 s, the modules 2.1 s, the providers 4.2 s),
the step 69 s. Data under 3 KB (three module archives of about 200 bytes, two provider zips of about 200 bytes and the manifest).
A run on 2026-12-11 with `TestTerraformMirror` (`make e2e SET=terraform` on a fresh `make dev-up` of the worktree's own cluster): the
set 16.4 s, `TestTerraformMirror` 2.1 s (0.8 s Terraform, 0.5 s OpenTofu); the stub's image and its start before the tests 38 s, the
step 88 s. The mirror case adds one zip of a few hundred bytes and the stub's documents of a few kilobytes.

The remote's upstream is the Terraform registry test upstream of [test/terraformstub](../../test/terraformstub)
(`make terraform-stub-image`, [deploy/dev/terraformstub.yaml](../../deploy/dev/terraformstub.yaml), started by the block `TF-6
terraform-stub` of `e2e.sh` for the set `terraform`): the registry on `terraformstub.<namespace>.svc` and its release host on a Service
of its own, `terraformstub-releases.<namespace>.svc`, so that the download answer names a host other than the registry's, as the public
registry's does. What the
remote verifies and refuses is tested at the integration tier ([test/integration/terraformremote](../../test/integration/terraformremote));
the case shows only that the clients install through the mirror.

With the remote modules (TF-7, 2026-12-11, `make e2e SET=terraform` on the agent's own kind cluster after `make dev-up`): the set 12.3 s,
`TestTerraformRemoteModules` 1.0 s of it (its remote repository and the replicas' read 0.5 s, the `init` of Terraform 0.30 s and of
OpenTofu 0.18 s); the stub's step before the tests 18 s on a cold build cache (its image 14 s, its start and CoreDNS's restart 4 s) and
8 s warm; the whole step 52 s with a warm driver. Data: one module archive of about 300 bytes, fetched once. With the module of a
subdirectory (FC-27, 2026-12-14, the same command on the worktree's own cluster): `TestTerraformRemoteModules` 1.04 s, the cases 0.7 s,
the `init` of both modules 0.44 s with Terraform and 0.22 s with OpenTofu, so the set gains about 0.2 s; one more archive of about
500 bytes, fetched once.

The CI token of a job reading through the grant is no client's behaviour and is tested once in the integration area `terraformlocal`
(`TestR_TF_009_ACITokenReadsThroughTheGrant`, 3.3 s alone, 6.4 s in a run of the area).

### Running the Terraform clients

```shell
make image VERSION=dev && make dev-up
make e2e SET=terraform-clients       # build the three client images, start the pods, run TestTerraformClients (the pods stay up)
make e2e SET=terraform-clients-down  # remove the pods and their namespace
make terraform-clients-image         # only build the three images into the local Docker
make e2e SET=terraform               # every TestTerraform...
```

`QUADER_E2E_TERRAFORM_CLIENTS_TARGET` and `QUADER_E2E_CLIENTS_IMAGE_BUILD=0` act as for the other client pods (`named_clients_up terraform`
of `e2e.sh`). CI runs `terraform` as the job `e2e (terraform)` of Test and Release on every change that touches the format, and as
`format-terraform` in lane 2 of the nightly; it does not hold Semantic Release back.

## The Hugging Face tests

The Hugging Face format ([R-HF-017](../spec/formats/huggingface.md#r-hf-017--test-suites),
[Q-HF-14](../spec/formats/huggingface.md#q-hf-14--the-e2e-clients-are-hf-and-llamacpp)) has a set of its own, `huggingface`, with `hf` of
`huggingface_hub` and llama.cpp's `llama-cli -hf`. Its downloads read remotes of the Hub test upstream
[test/hfstub](../../test/hfstub), models and the dataset `t/tickets`; its uploads (L3, and one dataset) go into a local repository,
read back also through a virtual one over it and a remote. `deploy/dev/e2e.sh` (marker `HF-5 huggingface`, switch `QUADER_E2E_HFSTUB=1` of the set) builds the stub
(`make hf-stub-image`), loads it into kind and starts it from [deploy/dev/hfstub.yaml](../../deploy/dev/hfstub.yaml): the Hub on
`hfstub.<ns>.svc` and the host its LFS files redirect to on `hfstub-cdn.<ns>.svc`, both on 443 with one certificate of the dev CA. The
stub generates its models in code and no test of the set moves a branch, so the set does not show that llama.cpp and `hf` can
read two commits of `main` for one period after a push (R-HF-004). Nothing of
the set reaches `huggingface.co`: the remote's upstream is the stub, the clients' endpoint is Quader (`HF_ENDPOINT`, `MODEL_ENDPOINT`),
and the `hf` image switches off the update check and the telemetry.

Each test makes the repositories it uses and deletes them at its end; the reader's policy names them by the glob `huggingface*`, the
writer's (read and deploy) those of the two cases that write by `huggingface-up*`. The dev profile sets `huggingface.xet_read_threshold` to 1 MiB
([values-dev.yaml](../../deploy/dev/values-dev.yaml)): the one file of 2 MiB is read by Xet, every other file of the set by HTTP. Every
command runs in a clean home with the snippets the client setup API renders for the repository (`hf.configure.env`, `hf.install`,
`llama.cpp.configure.env`, `llama.cpp.install`), unchanged. What Quader served is read from `quader_http_requests_total` of every serving
replica, by the format's route (the `handler` label) and method; what the stub received, from its control API. The set stays in the
default profile: what the scatter profile shows is the same for every format.

### The Hugging Face clients

Two clients, each in a pod of its own (Q-HF-14); no framework in either image:

| Pin | Client | Image base |
|---|---|---|
| `E2E_HUGGINGFACECLIENTS_HF_VERSION` and every dependency in [constraints-hf.txt](../../test/e2e/huggingfaceclients/constraints-hf.txt) | `hf` of `huggingface_hub` 2.7.0 with `hf_xet` 1.8.2 (the newest on 2026-12-11) | `E2E_HUGGINGFACECLIENTS_HF_IMAGE` (Python 3.15 slim on Debian 13, by digest) |
| `E2E_HUGGINGFACECLIENTS_LLAMACPP_IMAGE` | `llama-cli` of llama.cpp build 13186 (the newest on 2026-12-11) | the project's own `light` image, by digest |

`make versions-check` runs [check-pins.mjs](../../test/e2e/huggingfaceclients/check-pins.mjs) (the forms of the three pins, the
constraints file, the build arguments), and `TestHuggingFaceClients` compares `hf --version` with the pin and the build `llama-cli
--version` names with the image's tag.

| Part | What it is |
|---|---|
| images | `make huggingface-clients-image` runs [test/e2e/huggingfaceclients/build.sh](../../test/e2e/huggingfaceclients/build.sh): the forwarder of the npm clients for `linux/<arch>`, then [Dockerfile.hf](../../test/e2e/huggingfaceclients/Dockerfile.hf) (`pip install` of the pinned `huggingface_hub` with `hf-xet` under the constraints file) and [Dockerfile.llamacpp](../../test/e2e/huggingfaceclients/Dockerfile.llamacpp) (the project's image, `/app` on `PATH` and on the loader's path), as `quader-e2e-huggingfaceclients-<hf\|llamacpp>:dev`. Test images, never pushed; the bases and the version are build arguments without a default. 39 s for both on the development machine (`linux/arm64`), 222 and 886 MB; the bases are 54 and 315 MB compressed for `linux/amd64` |
| what the image adds | the forwarder, the entrypoint and `quader-clean` ([clean.sh](../../test/e2e/huggingfaceclients/clean.sh)): a command in a new home, so that no cache of `~/.cache/huggingface` and no token of an earlier command reaches it; `hf`'s image sets `HF_HUB_DISABLE_UPDATE_CHECK=1` and `HF_HUB_DISABLE_TELEMETRY=1` |
| reach | the forwarder listens on the edge's port on the pod's loopback and forwards to the in-cluster edge, so the repository's address works unchanged |
| trust | the pod's environment sets `SSL_CERT_FILE` to the mounted dev CA, which `hf` (httpx with truststore) and llama.cpp (cpp-httplib with OpenSSL) read. Nothing is baked into an image |
| pods | [deploy/dev/huggingface-clients.yaml](../../deploy/dev/huggingface-clients.yaml), rendered once per image by `e2e.sh` (marker `HF-5 huggingface`, `named_clients_up huggingface`): pods `quader-e2e-huggingface-<hf\|llamacpp>` in the namespace `quader-e2e-huggingface` (Pod Security `baseline`), on the control-plane node, no ServiceAccount token, no credential. The dev CA is the ConfigMap `quader-e2e-huggingface-ca` |
| tests | [huggingface_clients_test.go](../../test/e2e/huggingface_clients_test.go): `hfPod`, `hfTry` (a script in a clean home or a kept one through `kubectl exec`) and `TestHuggingFaceClients`; the harness is [huggingface_env_test.go](../../test/e2e/huggingface_env_test.go) |

### The Hugging Face tests

| Test | File | What it proves |
|---|---|---|
| `TestHuggingFaceClients` | [huggingface_clients_test.go](../../test/e2e/huggingface_clients_test.go) | each pod runs the release its pin names (`hf` with `hf_xet` importable), reaches the edge's port with the edge's certificate verified, and starts every command in a clean home |
| `TestHuggingFace_R_HF_001_HfDownloadsAModelAndAFileAndAgainFromItsCache` | [huggingface_downloads_test.go](../../test/e2e/huggingface_downloads_test.go) | on a private remote with the reader's token: `hf download` of the stub's `t/tiny` writes its four files into the snapshot of the commit `main` names, each with the listing's size and SHA-256 or git blob SHA-1; Quader answered the revision info, one tree page, four `HEAD` and four `GET` of `resolve`: every file by HTTP although `hf_xet` is installed (R-HF-008). One file in a home of its own: one `HEAD`, one `GET`. That file again: only its `HEAD` reaches Quader, and the stub receives no request (R-HF-006) |
| `TestHuggingFace_R_HF_039_HfUploadsBranchesAndReadsByXetAndThroughAVirtual` | [huggingface_upload_test.go](../../test/e2e/huggingface_upload_test.go) | [R-HF-039](../spec/formats/huggingface.md#r-hf-039--the-test-suites-of-l3), with the writer's token, one `kubectl exec` per step: (1) `HF_HUB_DISABLE_XET=1 hf upload` creates `e2e/model` in the local repository by preupload, LFS batch, one `PUT` and the commit, and `hf download` reads both files back; (2) `hf upload` of a 2 MiB file by Xet (write token, a xorb and a shard, no LFS batch), its SHA-256 in `main`'s tree; (3) `hf upload --revision dev` creates the branch, `hf repos tag create` the tag `v1` on it, `hf download --revision v1` reads the file, `main` lacks it; (4) `hf download` of the 2 MiB file: read token, reconstruction and a xorb's range, no `GET` of `resolve`; (5) through the virtual repository, `config.json` of the local member's model and of the remote member's `t/tiny` |
| `TestHuggingFace_R_HF_051_HfReadsADatasetAndUploadsOne` | [huggingface_datasets_test.go](../../test/e2e/huggingface_datasets_test.go) | [R-HF-051](../spec/formats/huggingface.md#r-hf-051--the-tests-of-datasets), with the writer's token and the setup's `hf.configure.env` (no image holds the library `datasets`, [Q-HF-149](../spec/formats/huggingface.md#q-hf-149--the-e2e-set-reads-datasets-with-hf-and-hffilesystem-and-datasets-is-replayed-at-the-integration-tier)), one `kubectl exec` per step, each reaching only a dataset's routes and the shared `create_repo`: (1) `hf download --repo-type dataset t/tickets` through a private remote writes the four files into `datasets--t--tickets/snapshots/<commit of main>/` as the listing declares them, its blobs named by the ETags Quader sent (the SHA-256 or git blob SHA-1): the revision, one tree page, four `HEAD`, four `GET`; (2) again from that cache: only the revision reaches Quader, nothing the stub; (3) `--revision refs/convert/parquet`: the conversion's three files in its commit's snapshot; (4) `HfFileSystem` with the cache `none` reads four bytes, `PAR1`: the range was served, since that cache returns the answer whole; (5) `hf upload --repo-type dataset e2e/tickets` of 1 KiB into the local repository by Xet, and the commit URL it prints is a dataset's below `HF_ENDPOINT`; (6) `hf download` of that dataset through the virtual repository reads the file of that commit |
| `TestHuggingFace_R_HF_006_LlamaCppDownloadsAGGUFIntoItsCache` | [huggingface_downloads_test.go](../../test/e2e/huggingface_downloads_test.go) | on a private remote, with the setup's `HF_TOKEN`: the reader's token in the Hub's spelling, the one form llama.cpp sends ([R-HF-009](../spec/formats/huggingface.md#r-hf-009--credentials-the-clients-and-the-upstreams)): `llama-cli -hf t/tiny-gguf` writes `tiny-Q4_K_M.gguf` (112 bytes, the listing's SHA-256) into `models--t--tiny-gguf/snapshots/<commit>/`; Quader answered `refs`, one tree page, one `HEAD` and one `GET`. The stub's GGUF is a header without tensors, so the step ends by design with exit status 1 and `failed to load model` for that file, which the test pins: a client that stopped before the download, or loaded another file, fails it |

Measured locally on `linux/arm64` on 2026-12-11 (`make e2e SET=huggingface` on a fresh `make dev-up` of the worktree's own cluster, which
took 2 min 51 s): the go test of the set 10.1 s: `TestHuggingFaceClients` 2.6 s, `TestHuggingFace_R_HF_001_…` 5.6 s (the fixture, its
repository and the replicas' read 1.9 s, the whole model 1.6 s, one file 1.1 s, from the cache 1.0 s), `TestHuggingFace_R_HF_006_…` 1.4 s. The stub's
image, its start and the check of the built client images before the tests 26 s; the whole step 58 s. A second run on the final
commit, beside other sessions' runs: the set 9.3 s, the stub's start 65 s, the step 1 min 50 s. Data: a model of four files of 1.5 KB in all,
downloaded once whole and one file twice, and a GGUF of 112 bytes.

L3's case (FC-20, 2026-12-14, the same command on the worktree's own cluster): `TestHuggingFace_R_HF_039_…` 11.5 and 10.9 s in two
runs (the three repositories, the writer and the replicas' read 1.1 s; the steps 2.3 to 2.6, 1.9 to 2.0, 2.6 to 2.8, 1.1 and 1.7 to 2.0 s),
the set's go test 21.4 and 20.6 s, the step 3 min 3 s and 2 min 34 s with the client images built. Data: files of 0.1 to 4 KiB and one of 2 MiB, written in the pod.

The dataset case (HFDS-7, 2026-12-19, the same command on the worktree's own cluster, beside other sessions' runs): `TestHuggingFace_R_HF_051_…`
9.0 s (the three repositories, the writer and the replicas' read 1.6 s; the steps 1.0 to 1.4 s), the set's go test 28.3 s, 22.2 s before;
two more runs at a load average of 45 to 50, in which every test of the set ran slower: the case 11.8 and 18.1 s, the set 43.8 and 47.9 s.
Data: the stub's dataset (four files of 46 to 825 bytes, its conversion's three) and one file of 1 KiB written in the pod.

What the remote does between the client and the Hub (the listing's pages, the redirects, the Xet signals, a wrong byte, a gated model) and
what the classes local and virtual do with a commit, an upload and a name (refusals, multipart, codecs, resolution) is tested once, in
process, at the integration tier (`huggingfaceremote`, `huggingfacelocal`, `huggingfacevirtual` under
[test/integration](../../test/integration)), and so are `load_dataset`'s recorded requests; the set shows only the clients' request
sequences.

### Running the Hugging Face clients

```shell
make image VERSION=dev && make dev-up
make e2e SET=huggingface-clients       # build the two client images, start the pods, run TestHuggingFaceClients (the pods stay up)
make e2e SET=huggingface-clients-down  # remove the pods and their namespace
make huggingface-clients-image         # only build the two images into the local Docker
make e2e SET=huggingface               # every TestHuggingFace...
```

`QUADER_E2E_HUGGINGFACE_CLIENTS_TARGET` and `QUADER_E2E_CLIENTS_IMAGE_BUILD=0` act as for the other client pods (`named_clients_up
huggingface` of `e2e.sh`). CI runs `huggingface` as the job `e2e (huggingface)` of Test and Release on every change that touches the
format, and as `format-huggingface` in lane 2 of the nightly; it does not hold Semantic Release back.

## The Ollama tests

The Ollama format ([R-OLL-021](../spec/formats/ollama.md#r-oll-021--test-suites-and-their-cost),
[Q-OLL-15](../spec/formats/ollama.md#q-oll-15--the-e2e-set-ollama-pull-ollama-cp-and-ollama-push-through-a-proxy-no-ollama-run)) has a set
of its own, `ollama`, with the real `ollama serve` of the pinned release in a client pod. Ollama reads a registry only at the root of the
host a model's name starts with, so each of the set's repositories is bound to a host of its own on 443: the dev values bind
`ollama-remote.quader.localhost`, `ollama-local.quader.localhost` and `ollama-virtual.quader.localhost`, names of the default endpoint, to
`e2e/ollama-remote`, `e2e/ollama-local` and `e2e/ollama-virtual` (the virtual one over the other two, the local one its deploy target).

The remote's upstream is the counting Ollama test upstream [test/ollamastub](../../test/ollamastub), which `deploy/dev/e2e.sh` (marker
`OL-6 ollama`, switch `QUADER_E2E_OLLAMASTUB=1` of the set) builds (`make ollama-stub-image`), loads into kind and starts from
[deploy/dev/ollamastub.yaml](../../deploy/dev/ollamastub.yaml): the registry on `ollamastub.<ns>.svc` and the object store its blobs
redirect to on `ollamastub-r2.<ns>.svc`, both on 443 with one certificate of the dev CA, and its CONNECT proxy on
`ollamastub-proxy.<ns>.svc:3128`.

Ollama reads a blob only from a public address unless its `HTTPS_PROXY` applies to the host
([formats/ollama.md](../spec/formats/ollama.md) R-OLL-019), and the cluster's Quader is
private. The pod's server therefore runs with `HTTPS_PROXY` at the stub's proxy, which opens every tunnel at the in-cluster edge
(`-proxy-to`) whatever host the `CONNECT` names; the edge reads the bound host from the client's SNI. No name of `*.quader.localhost`
resolves in the cluster and none needs to. The proxy counts each tunnel with its target, so a step proves which bound host the client
reached, and that it reached no other.

```mermaid
flowchart LR
  O["ollama serve<br/>(pod quader-e2e-ollama-ollama)"] -- "CONNECT ollama-*.quader.localhost:443" --> P["ollamastub-proxy:3128"]
  P -- "every tunnel" --> E["edge (SNI)"]
  E --> Q["Quader: e2e/ollama-remote, -local, -virtual"]
  Q -- "remote: manifest, token, blobs" --> S["ollamastub, ollamastub-r2"]
```

### The Ollama client

| Pin | Client | Image base |
|---|---|---|
| `E2E_OLLAMACLIENTS_VERSION` and its two `_SHA256_LINUX_*` | `ollama` 0.40.22 (the newest release on 2026-12-12) | `E2E_OLLAMACLIENTS_BASE_IMAGE` (Debian 13 slim by digest) |

`make versions-check` runs [check-pins.mjs](../../test/e2e/ollamaclients/check-pins.mjs) (the forms of the pins, the build arguments
without a default), and `TestR_OLL_021_OllamaClient` compares `ollama --version` with the pin.

| Part | What it is |
|---|---|
| image | `make ollama-clients-image` runs [test/e2e/ollamaclients/build.sh](../../test/e2e/ollamaclients/build.sh): the [Dockerfile](../../test/e2e/ollamaclients/Dockerfile) downloads the release's `ollama-linux-<arch>.tar.zst` from GitHub once, checks it against its SHA-256 pin and keeps `bin/ollama` alone, as `quader-e2e-ollamaclients-ollama:dev` ([Q-OLL-16](../spec/formats/ollama.md#q-oll-16--the-client-image-carries-the-releases-ollama-binary-alone)). A test image, never pushed; nothing is downloaded when a test runs. 67 s cold on the development machine (`linux/arm64`), 62 s of it the download of 1.7 GB, 2 s warm; 144 MB |
| what the image adds | the binary, a user of its own (UID 10001) and the entrypoint, which refuses to start without `SSL_CERT_FILE` and `HTTPS_PROXY` and runs `ollama serve`; the server makes its key `~/.ollama/id_ed25519` at its first start. No forwarder: the proxy is the reach |
| trust | the pod's environment sets `SSL_CERT_FILE` to the mounted dev CA, which the server's Go TLS reads. Nothing is baked into the image |
| pod | [deploy/dev/ollama-clients.yaml](../../deploy/dev/ollama-clients.yaml), rendered by `e2e.sh` (marker `OL-6 ollama`, `named_clients_up ollama`): the pod `quader-e2e-ollama-ollama` in the namespace `quader-e2e-ollama` (Pod Security `restricted`), on the control-plane node, no ServiceAccount token, no credential; `OLLAMA_NO_CLOUD=1`. The dev CA is the ConfigMap `quader-e2e-ollama-ca` |
| tests | [ollama_test.go](../../test/e2e/ollama_test.go): `olTry` and `olMust` (a script through `kubectl exec`), `olStore` (every file below the server's models directory), `newOLEnv` (the repositories, alice's policy, the server's key registered as alice's Ollama key) |

### The Ollama tests

| Test | What it proves |
|---|---|
| `TestR_OLL_021_OllamaClient` | the pod runs the release its pin names, and the server has made its key |
| `TestR_OLL_021_PullPushPull`, `R-OLL-007 R-OLL-012 …` | `ollama pull ollama-remote.quader.localhost/library/smollm2:135m` keeps the upstream's manifest byte for byte (Ollama stores it as a blob of its digest and names it in the manifest it writes for the model) and the config and every layer with the upstream's bytes; every tunnel went to the remote's bound host; the remote fetched the manifest from the registry and the blobs from the object store; the remote repository holds the manifest by its digest and each blob |
| `…`, `R-OLL-006 R-OLL-008 R-OLL-009 …` | `ollama cp` to `ollama-local.quader.localhost/team/smollm2:135m` and `ollama push`: the handshake is signed with the server's key, which is alice's, so the tag item is created by `user:alice`; Ollama pushes the manifest it pulled unchanged (the tag item's SHA-256 is the upstream's manifest's), and the local repository holds each blob with its size and SHA-256; the requests upstream are the shadowing check's probes of `team/smollm2:135m` and `team/smollm2:latest`, each answered 404 (R-REPO-048, Q-OLL-51) |
| `…`, `R-OLL-015 …` | after `ollama rm` of both models, whose store is then empty, `ollama pull ollama-virtual.quader.localhost/team/smollm2:135m` keeps the pushed manifest and the same blobs; every tunnel went to the virtual repository's host, and the upstream received nothing: the name is the local member's alone, so the virtual repository served it from there |

Measured locally on `linux/arm64` on 2026-12-12 (`make e2e SET=ollama` on a fresh `make dev-up` of the worktree's own cluster, which
took about 3.5 minutes, at a load average of 20 on 20 cores): the go test of the set 5.7 and 5.3 s in two runs: `TestR_OLL_021_OllamaClient`
0.2 s, `TestR_OLL_021_PullPushPull` 5.0 and 4.7 s (the repositories, alice's token and key and the replicas' read 2.3 to 2.5 s; the pull through
the remote 0.8 to 0.9 s, `cp` and the push 1.0 s, `rm` and the pull through the virtual repository 0.6 s). The driver, the stub's
image and start and the pod before the tests 18 to 19 s; the whole step 34 to 38 s.
Data: the stub's `library/smollm2:135m`, a GGUF of 128 bytes, four text layers of 38 to 183 bytes, a config of 560 bytes and the
manifest of 1,115 bytes, about 2 KB in all, pulled twice and pushed once.

What the remote, the push and the virtual repository do between the client and the upstream (the refusals, a list, a tensor model, the
session bound, the parts after a revocation) is tested once, in process, at the integration tier
([test/integration/ollamaremote](../../test/integration/ollamaremote), [ollamalocal](../../test/integration/ollamalocal),
[ollamavirtual](../../test/integration/ollamavirtual)); the set shows only what the real client does: the handshake it signs, the parts it
reads with the grant, the public-address rule its proxy passes, the manifest it writes back on a push.

### Running the Ollama client

```shell
make image VERSION=dev && make dev-up
make e2e SET=ollama-clients       # build the client image, start the pod, run TestR_OLL_021_OllamaClient (the pod stays up)
make e2e SET=ollama-clients-down  # remove the pod and its namespace
make ollama-clients-image         # only build the image into the local Docker
make e2e SET=ollama               # the stub, the pod and every TestR_OLL_021_...
```

`QUADER_E2E_OLLAMA_CLIENTS_TARGET` (the proxy, `ollamastub-proxy.<ns>.svc.cluster.local:3128` by default) and
`QUADER_E2E_CLIENTS_IMAGE_BUILD=0` act as for the other client pods. CI runs `ollama` as the job `e2e (ollama)` of Test and Release on
every change that touches the format, and as `format-ollama` in lane 2 of the nightly; it does not hold Semantic Release back.

## The PyPI tests

The PyPI format ([R-PYPI-019](../spec/formats/pypi.md#r-pypi-019--pip-uv-poetry-and-twine),
[R-PYPI-025](../spec/formats/pypi.md#r-pypi-025--test-suites-and-their-cost)) has a set of its own, `pypi`, with pip, uv, Poetry and
Twine in one client pod. One installation per run holds three repositories: a local one, a remote whose upstream is the counting Python
package index test upstream [test/pypistub](../../test/pypistub), and a virtual one over both whose deploy target is the local one. A
service account reads and deploys on them (`pypi-*`); its token is every client's credential, as `__token__`. The repositories are private,
so an anonymous request is answered `401`.

`deploy/dev/e2e.sh` (marker `PY-9 pypi`, switch `QUADER_E2E_PYPISTUB=1` of the set) builds the stub (`make pypi-stub-image`), loads it
into kind and starts it from [deploy/dev/pypistub.yaml](../../deploy/dev/pypistub.yaml): the index on `pypistub.<ns>.svc` and the host its
pages name the files on, `pypistub-files.<ns>.svc`, as pypi.org names `files.pythonhosted.org`; both on 443 with one certificate of the dev
CA. The remote reaches the files host as an extra host without the credential. The stub serves the two projects of its corpus
([corpus.go](../../test/pypistub/corpus.go): `quader-e2e-uv` and `quader-e2e-pip`, one wheel each, built in code) and counts every request
by kind, host and credential; its control API below `/-/stub/` reads and zeroes the counters behind the token of the Secret
`quader-pypistub` and is never counted. Nothing of the set reaches pypi.org.

```mermaid
flowchart LR
  C["pip, uv, Poetry, Twine<br/>(pod quader-e2e-pypi-python)"] -- "https://localhost:&lt;edge port&gt;<br/>forwarder" --> E["edge"]
  E --> L["pypi-local"]
  E --> V["pypi-all (virtual)"]
  E --> R["pypi-remote"]
  V -- "member, deploy target" --> L
  V -- "member" --> R
  R -- "pages" --> S["pypistub"]
  R -- "files, .metadata,<br/>no credential" --> F["pypistub-files"]
```

What Quader served is read from `quader_http_requests_total` of every serving replica, by the format's route (the `handler` label:
`pypi.upload`, `pypi.project.get`, `pypi.file.get`, `pypi.metadata.get`, …), method and status; what the stub received, from its control
API; what a client wrote, from the files in its home. Each case writes the client's configuration in the form the setup snippets give
([R-PYPI-020](../spec/formats/pypi.md#r-pypi-020--setup-snippets-and-guide-per-client)) into a home of its own; the token lives in a file of
that home and no command line carries it. The set stays in the default profile.

### The PyPI clients

| Pin | Client |
|---|---|
| `E2E_PYPICLIENTS_PIP_VERSION` | pip 26.3.1 |
| `E2E_PYPICLIENTS_UV_VERSION` | uv 0.13.15 |
| `E2E_PYPICLIENTS_POETRY_VERSION` | Poetry 2.5.3 |
| `E2E_PYPICLIENTS_TWINE_VERSION` | Twine 7.0.0 |

All four run on `E2E_PYPICLIENTS_IMAGE`, Python 3.15 slim on Debian 13 by digest (the `hf` image's), the newest releases on 2026-12-12.
Every other package of the image is pinned in [constraints.txt](../../test/e2e/pypiclients/constraints.txt) (53 packages), whose header
gives the command that resolves it again. Renovate moves the four versions as PEP 440 versions in one pull request that waits for review
(group "PyPI clients" of `renovate.json`); the base's tag never moves, only its digest. `make versions-check` runs
[check-pins.mjs](../../test/e2e/pypiclients/check-pins.mjs) (the forms of the pins, the Renovate comment above each version, the
constraints without the four clients, the build arguments without a default), and `TestR_PYPI_019_PyPIClients` compares each client's
version with its pin.

| Part | What it is |
|---|---|
| image | `make pypi-clients-image` runs [test/e2e/pypiclients/build.sh](../../test/e2e/pypiclients/build.sh): the forwarder of the npm clients for `linux/<arch>`, then the [Dockerfile](../../test/e2e/pypiclients/Dockerfile): pip of its pin, then uv, Poetry and Twine under the constraints, each install through `fetch.sh`; the build fails when `pip check` fails, when anything but the constraints is installed, or when a client prints another version. `quader-e2e-pypiclients-python:dev`, a test image, never pushed; 42 s on the development machine (`linux/arm64`) with the base present, 323 MB |
| what the image adds | the forwarder, the entrypoint (it refuses to start without `SSL_CERT_FILE` and `REQUESTS_CA_BUNDLE`) and `quader-clean` ([clean.sh](../../test/e2e/pypiclients/clean.sh)): a command in a new home, so that no cache, configuration or credential of an earlier command reaches it. The environment switches off pip's version check and uv's Python downloads, and sets keyring's null backend: pip and Poetry find no keyring, as on a CI runner |
| reach and trust | the forwarder listens on the edge's port on the pod's loopback and forwards to the in-cluster edge, so `https://localhost:<edge port>/api/pypi/…` works unchanged; `SSL_CERT_FILE` and `REQUESTS_CA_BUNDLE` point at the mounted dev CA (pip's truststore and uv read the first, Poetry and Twine, which verify with requests, the second). Nothing is baked into the image |
| pod | [deploy/dev/pypi-clients.yaml](../../deploy/dev/pypi-clients.yaml), rendered by `e2e.sh` (marker `PY-9 pypi`, `named_clients_up pypi`): the pod `quader-e2e-pypi-python` in the namespace `quader-e2e-pypi` (Pod Security `baseline`), on the control-plane node, no ServiceAccount token, no credential. The dev CA is the ConfigMap `quader-e2e-pypi-ca` |
| tests | [pypi_test.go](../../test/e2e/pypi_test.go): `pyTry` and `pyMust` (a script through `kubectl exec`, in a clean home or a kept one), `pyHome` (a home of the case's own with its files, the token file and `.netrc` 0600), `pyServedNow` (the replicas' answers by route), `newPYEnv` (the service account, its token and the three repositories, read on every replica before a case starts) |

### The PyPI tests

| Test | What it proves |
|---|---|
| `TestR_PYPI_019_PyPIClients` | each client is the release its pin names, the pod reaches the edge's port with the edge's certificate verified, and every command starts in a clean home |
| `TestR_PYPI_019_FourClients`, `R-PYPI-010 R-PYPI-019 R-PYPI-025 twine …` | `twine upload -r quader` (`~/.pypirc`) of a wheel and an sdist to the local repository: two uploads answered 2xx, the files held with their SHA-256 and created by the service account. A wheel of the same name with other bytes: one `409`, Twine prints `409 Conflict` and Quader's `pypi_file_exists: …` and fails, the stored files unchanged. Twine 7 refuses `--skip-existing` for any index but pypi.org's and test.pypi.org's, so the case shows the `409` and its text |
| `…`, `R-PYPI-017 R-PYPI-019 R-PYPI-025 poetry …` | `poetry build` and `poetry publish -r quader` to the virtual repository: two uploads answered 2xx, both files in the local repository, created by the service account. Then `poetry source add --priority=primary` of the virtual repository's index and `poetry add`: the virtual repository serves the page and the wheel, and the installed module is the published one |
| `…`, `R-PYPI-008 R-PYPI-019 R-PYPI-025 uv …` | `uv publish --index quader` (the index's `publish-url`, its URL as the check URL with `UV_INDEX_QUADER_*`): one upload; again: no upload, the index page read, uv says it skips the file. `uv lock` over the virtual repository and the remote: the core metadata (`.metadata`) and no file; `uv sync`: the wheel once. The stub received the metadata and the wheel on its files host, without a credential |
| `…`, `R-PYPI-013 R-PYPI-019 R-PYPI-025 pip …` | `pip install --require-hashes` from the private remote with the token in `~/.netrc`: the page and the wheel answered with the credential at once, no `401`; the stub fetched the wheel once from its files host. Without `.netrc`, `pip download --no-input` ends on the `401`, and the challenge is `Basic realm="quader"` |

Measured locally on `linux/arm64` on 2026-12-12 (`make e2e SET=pypi` on the worktree's own cluster after a `make dev-up` of 4 min 36 s,
beside other sessions' runs) [V], two runs: the go test of the set 26.3 and 23.8 s: `TestR_PYPI_019_PyPIClients` 5.0 and 3.3 s,
`TestR_PYPI_019_FourClients` 20.5 and 19.9 s (the installation 2.0 and 3.1 s; Twine 2.2 and 2.4 s, Poetry 9.1 and 7.7 s, uv 4.6 and 1.9 s,
pip 2.6 and 4.8 s). The driver, the stub's image and start and the pod before the tests 30 s with the client image cached, 69 s when the
first run rebuilt it after a change of its Dockerfile; the whole step 79 s, and 109 s with the rebuild. Data: the stub's two wheels of 1,162 and 1,172 bytes, and six files
built in the test (Twine's wheel of 1,181 bytes and sdist of 311, the changed wheel of 1,180, uv's wheel of 1,183) or by `poetry build` (a
wheel of 1,110 bytes and an sdist of 525), about 8 KB in all.

What the upload, the pages, the remote and the virtual repository do between a client and the upstream (the form's checks, the
negotiation, the merge, every refusal) is tested once, in process, at the integration tier
([test/integration/pypilocal](../../test/integration/pypilocal), [pypiremote](../../test/integration/pypiremote),
[pypivirtual](../../test/integration/pypivirtual)); the set shows only what each client does that no other does.

### Running the PyPI clients

```shell
make image VERSION=dev && make dev-up
make e2e SET=pypi-clients       # build the client image, start the pod, run TestR_PYPI_019_PyPIClients (the pod stays up)
make e2e SET=pypi-clients-down  # remove the pod and its namespace
make pypi-clients-image         # only build the image into the local Docker
make e2e SET=pypi               # the stub, the pod and every TestR_PYPI_019_...
```

`QUADER_E2E_PYPI_CLIENTS_TARGET` and `QUADER_E2E_CLIENTS_IMAGE_BUILD=0` act as for the other client pods (`named_clients_up pypi` of
`e2e.sh`). CI runs `pypi` as the job `e2e (pypi)` of Test and Release on every change that touches the format's own files, and as
`format-pypi` in lane 3 of the nightly; it does not hold Semantic Release back.

## The Helm tests

The Helm format ([R-HELM-019](../spec/formats/helm.md#r-helm-019--helm-the-push-plugin-and-the-tools-that-read-an-index),
[R-HELM-024](../spec/formats/helm.md#r-helm-024--test-suites-and-their-cost)) has a set of its own, `helm`, with no client pod: `helm`
is on the runner already for the stack's install, at its pin (`HELM_VERSION`), and the push plugin `cm-push` is a download of its pin
(`HELM_PUSH_VERSION` of [versions.env](../../tools/versions.env)): `make helm-push` fetches the release archive of the host's platform
into `.bin/helm-push-<pin>/cm-push`, checks it against the release's checksums file and puts the archive's Helm 4 manifest in place of its
Helm 3 one, and the tests run helm with `HELM_PLUGINS` on that directory. Renovate moves the pin (the generic rule of `tools/versions.env`).

One installation per run holds four repositories: `helm-local`, `helm-remote` and `helm-frozen`, two remotes of the counting Helm chart
repository test upstream [test/helmstub](../../test/helmstub) (the frozen one fills only for `deploy`, R-AUTHZ-008), and `helm-all`, a
virtual one over the local and the first remote whose deploy target is the local one. A service account reads and deploys on them
(`helm-*`), a second one reads the frozen remote alone; their tokens go to `helm repo add --password-stdin`. `deploy/dev/e2e.sh` (marker
`HELM-9 helm`, switch `QUADER_E2E_HELMSTUB=1` of the set) builds the stub (`make helm-stub-image`), loads it into kind and starts it from
[deploy/dev/helmstub.yaml](../../deploy/dev/helmstub.yaml): the index on `helmstub.<ns>.svc` and the host it names one archive on by an
absolute URL, `helmstub-cdn.<ns>.svc`, as a repository that keeps its archives on a CDN; both on 443 with one certificate of the dev CA.
The stub serves the three charts of its corpus ([corpus.go](../../test/helmstub/corpus.go): `e2e-cdn`, `e2e-upstream` and
`e2e-throttled`, whose archive it answers `429`) in the directory `charts`, counts every request by kind, host and credential, and its
control API below `/-/stub/` reads and zeroes the counters behind the token of the Secret `quader-helmstub`.

```mermaid
flowchart LR
  H["helm, helm cm-push, curl<br/>(the runner, a home per case)"] -- "https://localhost:&lt;edge port&gt;" --> E["edge"]
  E --> L["helm-local"]
  E --> V["helm-all (virtual)"]
  E --> R["helm-remote, helm-frozen"]
  V -- "member, deploy target" --> L
  V -- "member" --> R
  R -- "index.yaml, archives" --> S["helmstub"]
  R -- "e2e-cdn's archive,<br/>no credential" --> C["helmstub-cdn"]
```

Each case runs helm in a home of its own (`HELM_CONFIG_HOME`, `HELM_CACHE_HOME`, `HELM_DATA_HOME` in a directory of the test, no
`HELM_*` of the host); the token reaches helm and curl on standard input only. What the repositories hold is read through the API, what
the stub received from its control API. The set stays in the default profile.

| Test | What it proves |
|---|---|
| `TestR_HELM_019_R_HELM_024_HelmAndThePushPlugin`, `R-HELM-009 R-HELM-019 R-HELM-023 helm cm-push, curl, …` | an anonymous `helm repo add` fails on the `401`; `helm repo add --password-stdin`; `helm cm-push` of an archive (with `--ca-file`: the plugin does not take the CA file `helm repo add` stored) and `curl -F chart=@… -F prov=@…` of a signed archive, all three files held and created by the service account; `helm search repo` lists both; `helm pull --verify` and `helm verify` with the armoured public key of a key made in the test name the signer and the archive's SHA-256; `helm template` renders the pushed chart |
| `…`, `R-HELM-013 R-HELM-019 helm template over a remote …` | `helm search repo` of the remote lists the upstream's charts; `helm template` of `e2e-cdn` renders the upstream's chart, and the stub served its archive once, on the CDN host, without a credential |
| `…`, `R-HELM-017 R-HELM-018 R-HELM-019 helm cm-push through a virtual …` | `helm cm-push` of a chart directory to the virtual repository lands in the local one; the merged `helm search repo` lists the local's and the remote's charts; `helm dependency update` of a chart whose two dependencies name the virtual's URL writes both archives with the credential `helm repo add` stored, and `helm template` renders both |
| `…`, `R-HELM-019 R-MAL-016 helm pull prints …` | the reader's `helm pull` from the frozen remote ends on `403 Forbidden`, the writer's `helm pull` of the throttled chart on `503 Service Unavailable`: helm prints `Error: failed to fetch <archive URL> : <status line>`, never Quader's text ([R-MAL-016](../spec/malware-scanning.md#r-mal-016--the-answer-each-formats-client-gets)). Last, because the `429` opens the remote's circuit |

Measured locally on `linux/arm64` on 2026-12-12 (`make e2e SET=helm` on the worktree's own cluster) [V]: the go test of the set 5.1 s
(the installation about 3 s, the cases 0.3 to 0.8 s each); the driver, the stub's image and start and the plugin before the tests 13 s with
the images built; the whole step 33 s. A fresh leg: `make dev-up` 3 min 22 s, the step 38 s (its go test 5.3 s), `make dev-down` 8 s; 4 min 9 s in all. Data: the stub's
three charts and the test's three (each about 400 bytes) and one `.prov` of about 600 bytes, about 3 KB; the plugin's archive of about 10 MB
once per runner, kept in `.bin`.

What the upload, the index, the remote and the virtual repository do between helm and the upstream (the form's checks, the merge, the
shadowing check, every refusal) is tested once, in process, at the integration tier ([test/integration/helmlocal](../../test/integration/helmlocal),
[helmremote](../../test/integration/helmremote), [helmvirtual](../../test/integration/helmvirtual)).

```shell
make image VERSION=dev && make dev-up
make e2e SET=helm               # the stub, the plugin and every TestR_HELM_019_...
make helm-push                  # only fetch the plugin into .bin
```

CI runs `helm` as the job `e2e (helm)` of Test and Release on every change that touches the format's own files, and as `format-helm` in
lane 2 of the nightly; the leg loads no clients image (the template's `clients` is empty) and does not hold Semantic Release back.

## The Go tests

The Go format ([R-GO-017](../spec/formats/go.md#r-go-017--the-go-command), [R-GO-023](../spec/formats/go.md#r-go-023--test-suites-and-their-cost))
has a set of its own, `go`, with no client pod and no pin: the client is the go command the runner has for the build (`actions/setup-go`
from [go.mod](../../go.mod)). One installation holds `go-local`, `go-remote` (a remote of the counting Go module proxy test upstream
[test/gostub](../../test/gostub) that checks against and relays its checksum database) and `go-all`, a virtual one over both whose deploy
target is the local one; a service account reads and deploys on `go-*`. `deploy/dev/e2e.sh` (marker `GO-10 go`, switch
`QUADER_E2E_GOSTUB=1`) builds the stub (`make go-stub-image`) and starts it from [deploy/dev/gostub.yaml](../../deploy/dev/gostub.yaml):
the module proxy on `gostub.<ns>.svc`, its database on `gostub-sum.<ns>.svc`, one certificate of the dev CA. The database is named
`sum.gostub.invalid`, signed with a key the stub makes at its start; the control API below `/-/stub/` answers the key's verifier behind the
token of the Secret `quader-gostub`.

```mermaid
flowchart LR
  G["go get, curl -T<br/>(the runner, a home per case)"] -- "GOPROXY https://localhost:&lt;edge port&gt;/api/go/e2e/go-all" --> V["go-all (virtual)"]
  V -- "member, deploy target" --> L["go-local"]
  V -- "member; sumdb/sum.gostub.invalid/…" --> R["go-remote"]
  R -- "modules" --> S["gostub"]
  R -- "lookups, tiles" --> D["gostub-sum"]
  G -. "sum.gostub.invalid: no such host" .-> X["nowhere"]
```

Each case runs the go command in a home of its own: `HOME`, `GOPATH`, `GOMODCACHE`, `GOCACHE` and `TMPDIR` in a directory of the test,
`GOENV=off`, `GOTOOLCHAIN=local`, `GOFLAGS=-modcacherw`, `SSL_CERT_FILE` the dev CA, `GOPROXY` the virtual repository alone (no
`,direct`), `GOSUMDB` the stub's verifier key at the virtual repository's `sumdb/sum.gostub.invalid` (the snippet's form, Q-GO-43),
`GONOSUMDB=gostub.example/acme` and `NETRC` a file of the test. Nothing names
`proxy.golang.org` or `sum.golang.org`.

| Test | What it proves |
|---|---|
| `TestR_GO_017_R_GO_023_TheGoCommand`, `R-GO-002 R-GO-014 R-GO-015 R-GO-017 go get through a virtual …` | `curl -T` publishes `gostub.example/acme/lib` v1.0.0 through the virtual; `go get` of it and of the stub's `gostub.example/pub/hello` v1.1.0 with the `.netrc`'s credential succeeds: the go command checked `hello` through the relay `GOSUMDB` names (its tree of `sum.gostub.invalid` stands below `GOPATH/pkg/sumdb`), and `go.sum`'s four lines equal the stub's hashes and those the API records; the remote's record of `hello` is `verified` |
| `…`, `R-GO-002 R-GO-017 without a .netrc …` | the same `go get` without the `.netrc` fails, and the go command prints `401 Unauthorized` and `server response: ` with Quader's one line of the `401` |

Each case failed first [V, 2026-12-13]: a remote without `checksumDatabase` (so `supported` answers `404`) made the go command ask
`https://sum.gostub.invalid/lookup/…` itself and fail on `no such host`; the second case with the `.netrc` succeeded. A `.netrc` line is
matched by the URL's host and port: `machine localhost` was not sent to `localhost:<edge port>` (`401`), `machine localhost:<edge port>`
was.

Measured locally on `linux/arm64` on 2026-12-13 (`make e2e SET=go` on the worktree's own cluster) [V]: the go test of the set 2.6 to 2.9 s
(the installation about 2 s, the cases 0.6 to 0.7 s and 0.1 s); the driver and the stub's image and start before it 11 to 26 s; the step
26 to 46 s. A fresh leg: `make dev-up` 3 min 30 s, the step, `make dev-down` 9 s, about 4 min 5 s to 4 min 25 s in all. Data: two modules of one `go.mod` each, zips of about
200 bytes.

```shell
make image VERSION=dev && make dev-up
make e2e SET=go                 # the stub and every TestR_GO_017_...
```

CI runs `go` as the job `e2e (go)` of Test and Release on every change of Go's own files, and as `format-go` in lane 3 of the nightly; the
leg loads no clients image and does not hold Semantic Release back.

## The Maven tests

The Maven format ([R-MVN-019](../spec/formats/maven.md#r-mvn-019--gradle), [R-MVN-026](../spec/formats/maven.md#r-mvn-026--tests-and-what-they-cost),
[R-MVN-031](../spec/formats/maven.md#r-mvn-031--sbts-tests-and-what-they-cost)) has a set of its own, `maven`, with Maven, Gradle and sbt in
one client pod. One installation holds `maven-local`, `maven-remote` (a remote of
the counting Maven repository test upstream [test/mavenstub](../../test/mavenstub)) and `maven-all`, a virtual one over both whose deploy
target is the local one; a service account reads and deploys on `maven-*`, and its token is every client's password. The repositories are
private, so an anonymous request is answered `401` with the Basic challenge.

`deploy/dev/e2e.sh` (marker `MVN-11 maven`, switch `QUADER_E2E_MAVENSTUB=1` of the set) builds the stub (`make maven-stub-image`), loads it
into kind and starts it from [deploy/dev/mavenstub.yaml](../../deploy/dev/mavenstub.yaml) on `mavenstub.<ns>.svc`, 443, with a certificate
of the dev CA. It serves the corpus of `SetE2ECorpus` ([corpus.go](../../test/mavenstub/corpus.go)): `org.stub:parent:1.0`, a POM;
`org.stub:dep:1.0`, whose POM names that parent; `org.stub:range` 1.0, 1.2 and 2.0 with the artifact's document; the sbt plugin
`org.stub:sbt-stub` 1.0 by its legacy names alone; each JAR a zip of a few hundred bytes built in code. It counts every request, and its
control API below `/-/stub/` reads and zeroes the counters behind the token of the Secret `quader-mavenstub`. Nothing of the set reaches Maven
Central or the Gradle plugin portal: the two Maven plugins come from the image's `/opt/m2/repository`, the tail of Maven's chained local
repository; `java-library` and `maven-publish` ship with Gradle; sbt, Scala 2.12 and the compiler bridge come from the image's
`/opt/sbt/repository`, which the sbt case names in its repositories file before Quader.

```mermaid
flowchart LR
  C["mvn, gradle, sbt<br/>(pod quader-e2e-maven-jdk21)"] -- "https://localhost:&lt;edge port&gt;<br/>forwarder" --> E["edge"]
  E --> V["maven-all (virtual)"]
  V -- "member, deploy target" --> L["maven-local"]
  V -- "member" --> R["maven-remote"]
  R -- "POMs, JARs, .sha1, documents" --> S["mavenstub"]
  C -. "the two plugins" .-> T["/opt/m2/repository<br/>(image, read-only)"]
  C -. "sbt, Scala, the compiler bridge" .-> U["/opt/sbt/repository<br/>(image, read-only)"]
```

What Quader served is read from `quader_http_requests_total` of every serving replica, by the format's route (`maven.file.get`,
`maven.metadata.get`, `maven.put`, `maven.step.put`), method and status; what the stub received, from its control API; what the deploy target holds, from the
items API (the SHA-256 and the service account as its creator); what a client wrote, from the files in its home. Each case runs in a home of
its own with Maven's `settings.xml` in the form of the setup ([R-MVN-020](../spec/formats/maven.md#r-mvn-020--clients-setup-and-guide)): a
server and a mirror `central` of `*` on the virtual repository, the token from `${env.QUADER_TOKEN}`, and a profile that names `central`
with snapshots on, without which Maven asks for no snapshot behind a mirror. Gradle's builds are Groovy, run with `--no-daemon`, and read
the token from the environment. sbt's case runs the sbt snippets of the virtual repository's setup as the API answers them. The token lives in a file of the home; no command line carries it. The set stays in the default profile.

### The Maven client

| Pin | What |
|---|---|
| `E2E_MAVENCLIENTS_IMAGE` | Eclipse Temurin's JDK 21 on Ubuntu 24.04 (`eclipse-temurin:21-jdk-noble`), by digest |
| `MAVEN_VERSION`, `MAVEN_SHA512` | Maven 3.10.3 and the SHA-512 Maven Central publishes for its archive |
| `GRADLE_VERSION`, `GRADLE_SHA256` | Gradle 9.9.4 and the SHA-256 services.gradle.org publishes for its archive |
| `E2E_MAVENCLIENTS_SBT_VERSION`, `E2E_MAVENCLIENTS_SBT_SHA256` | sbt 1.13.2 (Renovate reads Maven Central's `org.scala-sbt:sbt-launch` and holds major 1) and the SHA-256 GitHub publishes beside its release archive `sbt-<v>.tgz` ([Q-MVN-62](../spec/formats/maven.md#q-mvn-62--sbt-enters-the-client-image-as-its-release-archive-its-version-read-from-maven-centrals-sbt-launch)) |
| `E2E_MAVENCLIENTS_DEPLOY_PLUGIN_VERSION`, `E2E_MAVENCLIENTS_DEPENDENCY_PLUGIN_VERSION` | maven-deploy-plugin 3.2.0 and maven-dependency-plugin 3.11.0, the two goals the cases run by their full coordinates |

The newest releases on 2026-12-13 (sbt's on 2026-12-19), each checksum compared with its publisher's. Renovate moves the versions in one
pull request that waits for review (group "Maven clients" of `renovate.json`) and the base by its digest. Its post-upgrade task
[fill-checksums.mjs](../../hack/pins/fill-checksums.mjs) writes the publisher's checksum of each moved version into the same pull request
(allowed by `RENOVATE_ALLOWED_COMMANDS` of [renovate.yml](../../.github/workflows/renovate.yml); `make pins-test` runs its unit tests); a hand
edit of a version runs the same command, and the image build fails on a stale checksum. `make versions-check` runs [check-pins.mjs](../../test/e2e/mavenclients/check-pins.mjs) (the forms of the pins, the Renovate
comment above each version, each checksum below its version, the build arguments without a default), and `TestR_MVN_026_MavenClients`
compares each client's version with its pin.

| Part | What it is |
|---|---|
| image | `make maven-clients-image` runs [build.sh](../../test/e2e/mavenclients/build.sh): the forwarder of the npm clients for `linux/<arch>`, then the [Dockerfile](../../test/e2e/mavenclients/Dockerfile): Maven's, Gradle's and sbt's archives through `fetch.sh`, each checked against its checksum (of sbt's the runner script and the launcher are kept); the two Maven plugins resolved once into `/opt/m2/repository`; [sbt-repository.sh](../../test/e2e/mavenclients/sbt-repository.sh) runs one `sbt publish` and one `sbt run` against Maven Central and keeps Coursier's cache as `/opt/sbt/repository` (59 MB). Both repositories are read-only. `quader-e2e-mavenclients-jdk21:<tag>`, a test image, never pushed; 96 s on the development machine (`linux/arm64`) without the build cache, sbt's two layers 48 s of it; 738 MB (446 MB as `docker save` through `gzip -1`) |
| reach and trust | the forwarder listens on the edge's port on the pod's loopback and relays to the in-cluster edge, so `https://localhost:<edge port>/api/maven/…` works unchanged. The entrypoint writes the mounted dev CA into a PKCS12 truststore in `/tmp` with `keytool`, and `JAVA_TOOL_OPTIONS` names it, so Java trusts the dev CA alone. Maven's and Gradle's HTTP transports send no SNI for `localhost`, so the dev edge's default certificate is its own ([up.sh](../../deploy/dev/up.sh), [Q-MVN-43](../spec/formats/maven.md#q-mvn-43--the-dev-edge-answers-a-handshake-without-sni-with-its-own-certificate)) |
| pod | [deploy/dev/maven-clients.yaml](../../deploy/dev/maven-clients.yaml), rendered by `e2e.sh` (`named_clients_up maven`): the pod `quader-e2e-maven-jdk21` in the namespace `quader-e2e-maven` (Pod Security `restricted`), user 10001, no capability, no ServiceAccount token, on the control-plane node. The dev CA is the ConfigMap `quader-e2e-maven-ca` |
| tests | [maven_test.go](../../test/e2e/maven_test.go): `mvTry` and `mvMust` (a script through `kubectl exec` in a home), `mvHome` (a fresh home with its files), `mvServedNow` (the replicas' answers by route), `newMVEnv` (the service account, its token and the three repositories, read through the virtual on every replica before a case starts) |

### The Maven tests

| Test | What it proves |
|---|---|
| `TestR_MVN_026_MavenClients` | each client is the release its pin names (sbt by its runner's `--script-version`), Java's truststore holds the dev CA alone, and the pod reaches the edge's port with the edge's certificate verified |
| `TestR_MVN_026_MavenAndGradle`, `R-MVN-006 R-MVN-012 R-MVN-016 R-MVN-026 mvn deploys …` | `mvn deploy:deploy-file` of a JAR and a POM that depends on the stub's `dep` through the virtual: every `PUT` answered 2xx (nine `201`), the files held by the local repository with their SHA-256. `dependency:get --strict-checksums` in a fresh home: the JAR, the POM, `dep`'s POM and JAR and its parent's POM arrive with Quader's checksum files; no `4xx` but the `401` before the credential (one); the stub was asked once for each of its three files |
| `…`, `R-MVN-008 R-MVN-010 R-MVN-026 a snapshot deployed twice …` | two deploys of `1.0-SNAPSHOT`: Maven numbers the builds 1 and 2 from the document it reads before each, the local repository holds both builds' JARs with their bytes, and a resolve writes build 2 as `snap-1.0-SNAPSHOT.jar` and under its timestamped name |
| `…`, `R-MVN-006 R-MVN-026 a release deployed again …` | a second deploy of `fixed:1.0` with other bytes: one `409`, Maven ends on `Could not transfer artifact org.e2e:fixed:jar:1.0 from/to central (…): HTTP Status: 409` and prints neither the reason phrase nor Quader's text; the first JAR stays |
| `…`, `R-MVN-019 R-MVN-026 gradle publishes …` | `gradle publish` of a `java-library` with `maven-publish`: every `PUT` answered 2xx, the `.module`, the POM and the JAR held as Gradle wrote them. A second build resolves `org.e2e:glib:1.+` through its `.module` (variant `runtimeElements`) and `org.stub:range:1.+` through the merged document to 1.2 (variant `runtime`, derived from the POM); the stub was asked for 1.2's POM and for no other version |
| `TestR_MVN_031_Sbt`, `R-MVN-028 R-MVN-030 R-MVN-031 sbt publishes a snapshot twice …` | in one home the setup's `sbt.configure.credentials` and `sbt.configure.repositories` as the API renders them, then `sbt-image: file:///opt/sbt/repository/` put before Quader's line of `~/.sbt/repositories`. Two `sbt publish` of `org.e2e:sbtlib_2.12:0.1.0-SNAPSHOT` through the virtual with the setup's `publishTo`, the second with other bytes: each one `401` and twelve `201`, Quader stamps builds 1 and 2, the local repository holds each build's JAR with sbt's bytes |
| `…`, `R-MVN-008 R-MVN-027 R-MVN-029 R-MVN-030 R-MVN-031 a second project resolves build 2 …` | `sbt run` of a project with the setup's `sbt.install` and a resolver of its own that holds build 1: it prints build 2's text and Coursier's cache holds build 2's JAR, so the override kept the build's resolver out; every file came after a `401`; its `project/plugins.sbt` names `org.stub:sbt-stub`, which the remote member fetched once by its legacy POM and JAR after the Maven-valid name's `404` |

Each case failed first [V, 2026-12-13], in one run with four changes of the test: a resolve through the local repository alone (`Could not
find artifact org.stub:dep:jar:1.0`); the two builds deployed in the other order (each build's bytes and the resolved JAR differ); the second
release with the first's bytes (Quader answered `200`, Maven succeeded, no `409`); Gradle's module metadata switched off (no `.module`
held, the variant not `runtimeElements`). The first runs failed on what the set then wrote down: without SNI the edge answered with its
fallback certificate (`PKIX path building failed` in all four cases), `--no-transfer-progress` hides the uploaded file names, and without the
snapshot profile `dependency:get` ended on `Could not find artifact org.e2e:snap:jar:1.0-SNAPSHOT`.

sbt's two steps failed first [V, 2026-12-19]: with a second publish of the first's bytes (one SHA-256 for both builds, the run printed
build 1) and with the override's line removed from `sbtopts` (the build's own resolver gave build 1, Coursier's cache held no JAR from
Quader). Its first run failed on the snippets' IDs, which the API answers as `sbt.configure.credentials` and `sbt.configure.repositories`.

Measured locally on `linux/arm64` on 2026-12-13 (`make e2e SET=maven` on the worktree's own cluster, beside other sessions' runs) [V], two
green runs: the go test of the set 41.7 and 42.1 s: `TestR_MVN_026_MavenClients` 4.3 and 3.2 s, `TestR_MVN_026_MavenAndGradle` 36.9 and
38.3 s (the installation 1.5 and 1.9 s; Maven's deploy and resolve 5.8 and 7.4 s, the snapshot 7.6 and 9.1 s, the second release 4.7 and
5.3 s, Gradle's two builds 17.3 and 14.5 s). The driver, the stub's image and start and the pod before the tests 25 s on a running
cluster and 54 s on a fresh one, where the client image is loaded into kind; the whole step 80 and 108 s. A fresh leg: `make dev-up`
2 min 51 s, the step 108 s, `make dev-down` 5 s, 4 min 45 s in all. Data: the stub's five POMs, four JARs of about 400 bytes and one
document; the test's five JARs of about 400 bytes and one POM; Gradle's library (a JAR, a POM, a `.module`); under 10 KB in all. sbt's
case on 2026-12-19, four green runs on a machine under a load of 20 to 35 [V]: 48.0, 52.5, 49.3 and 63.2 s (the first publish about 20 s, as sbt
boots from the image's repository and compiles the compiler bridge; the second about 8 s; the second project 10 to 18 s); the set's go test
85.6 to 118.3 s, the step 127 to 171 s on a running cluster and 207 s with the client image rebuilt and loaded. Its data: per publish a
POM, a JAR, a sources and an empty javadoc JAR of 3.1 KB (`Compile / doc / sources := Seq.empty`: Scaladoc's files would make the javadoc
JAR 1.1 MB), the stub's plugin of about 750 bytes, about 12 KB of bodies on the wire.

What the deploy, the documents, the remote and the virtual repository do between a client and the upstream (the layout's rules, the merge,
every refusal, sbt's stamped builds and legacy plugin names) is tested once, in process, at the integration tier
([test/integration/mavenlocal](../../test/integration/mavenlocal), [mavenremote](../../test/integration/mavenremote),
[mavenvirtual](../../test/integration/mavenvirtual)); the set shows only what Maven, Gradle and sbt do that no cheaper tier shows.

### Running the Maven client

```shell
make image VERSION=dev && make dev-up
make e2e SET=maven-clients       # build the client image, start the pod, run TestR_MVN_026_MavenClients (the pod stays up)
make e2e SET=maven-clients-down  # remove the pod and its namespace
make maven-clients-image         # only build the image into the local Docker
make e2e SET=maven               # the stub, the pod, every TestR_MVN_026_... and TestR_MVN_031_Sbt
```

`QUADER_E2E_MAVEN_CLIENTS_TARGET` and `QUADER_E2E_CLIENTS_IMAGE_BUILD=0` act as for the other client pods (`named_clients_up maven` of
`e2e.sh`). CI runs `maven` as the job `e2e (maven)` of Test and Release on every change of Maven's own files, and as `format-maven` in lane 2
of the nightly; it does not hold Semantic Release back.

## The RPM tests

The RPM format ([R-RPM-023](../spec/formats/rpm.md#r-rpm-023--the-clients), [R-RPM-024](../spec/formats/rpm.md#r-rpm-024--client-authentication-and-the-401),
[R-RPM-032](../spec/formats/rpm.md#r-rpm-032--test-suites-and-their-cost)) has a set of its own, `rpm`: dnf 4.20 of AlmaLinux 10, dnf5 of
Fedora and zypper of openSUSE Leap 16, each in a pod of its distribution's official image. One installation holds `rpm-local` (folder
depth 2), `rpm-remote` (a remote of the counting RPM tree test upstream [test/rpmstub](../../test/rpmstub), with the stub's key a as its
upstream key) and `rpm-all`, a virtual one over both whose deploy target is the local one and whose `rpm.paths` names `el10/noarch`; a
service account reads and deploys on `rpm-*`, and its token is every client's password.

`deploy/dev/e2e.sh` (marker `RPM-12 rpm`, switch `QUADER_E2E_RPMSTUB=1` of the set) builds the stub (`make rpm-stub-image`), loads it into
kind and starts it from [deploy/dev/rpmstub.yaml](../../deploy/dev/rpmstub.yaml) on `rpmstub.<ns>.svc`, 443, with a certificate of the dev
CA. It serves one root, `el10/noarch`, with one package, `quader-e2e-remote`, and its `repodata/` signed with its key a, both keys made at
its start. It counts every request, and its control API below `/-/stub/` behind the token of the Secret `quader-rpmstub` reads and zeroes
the counters, hands out the public key a and switches the signature to the key b or to none ([control.go](../../test/rpmstub/control.go)).
The two packages are built once by `rpmbuild` with [make-packages.sh](../../test/rpmstub/e2e/make-packages.sh) and embedded: noarch,
without dependencies, each installs `/usr/bin/<name>`, which prints `hello from <name> 1.0-1`; one file installs on all three releases.

```mermaid
flowchart LR
  A["dnf 4.20<br/>quader-e2e-rpm-almalinux10"] -- "https://localhost:&lt;edge port&gt;<br/>forwarder" --> E["edge"]
  F["dnf5<br/>quader-e2e-rpm-fedora"] --> E
  Z["zypper<br/>quader-e2e-rpm-leap16"] --> E
  E --> V["rpm-all (virtual)<br/>metadata merged, signed with its key"]
  V -- "member, deploy target" --> L["rpm-local<br/>quader-e2e-local (curl -T)"]
  V -- "member, members/&lt;tag&gt;/…" --> R["rpm-remote<br/>checked with key a"]
  R -- "repomd.xml, .asc, primary, package" --> S["rpmstub<br/>el10/noarch"]
```

Every client is configured by the configure snippet the setup API renders for `rpm-all` with `root=el10/noarch`, run unchanged under
`set -e` with the token in `$QUADER_TOKEN`: the key file, the `.repo` file with `repo_gpgcheck=1`, the credential in a file only root
reads. The local package is uploaded from the AlmaLinux pod with the publish snippet, its example file name replaced; the test waits until
the virtual's merged `primary` lists both packages. The set stays in the default profile.

### The RPM clients

| Pin | What |
|---|---|
| `E2E_RPMCLIENTS_ALMALINUX10_IMAGE` | `almalinux:10`, AlmaLinux 10.3: dnf 4.20.0, rpm 4.19.1.1 with rpm-sequoia, curl 8.12.1 |
| `E2E_RPMCLIENTS_FEDORA_IMAGE` | `fedora:45`: dnf5 5.4.6.0, rpm 6.1.0 |
| `E2E_RPMCLIENTS_LEAP16_IMAGE` | `opensuse/leap:16.0`: zypper 1.14.102, libzypp 17.38.17, rpm 4.20.1 |

Each pinned by digest in [tools/versions.env](../../tools/versions.env); Renovate moves the digests only (the digest rule of
`renovate.json`), a new release is a hand edit of the tag. `make versions-check` runs [check-pins.mjs](../../test/e2e/rpmclients/check-pins.mjs)
(the tags, the digests, a Dockerfile without `RUN`), and `TestR_RPM_032_RPMClients` compares each pod's `/etc/os-release` and its client's
series with the pin.

| Part | What it is |
|---|---|
| image | `make rpm-clients-image` runs [build.sh](../../test/e2e/rpmclients/build.sh): the forwarder of the npm clients for `linux/<arch>`, then the [Dockerfile](../../test/e2e/rpmclients/Dockerfile) on each base: the forwarder, a `sudo` that runs its arguments and the entrypoint; nothing is installed, dnf and zypper are in the official images. `quader-e2e-rpmclients-<name>:<tag>`, test images, never pushed; 208, 206 and 127 MB |
| reach and trust | the forwarder listens on the edge's port on the pod's loopback and relays to the in-cluster edge, so `https://localhost:<edge port>/api/rpm/…` works unchanged. The [entrypoint](../../test/e2e/rpmclients/entrypoint.sh) puts the mounted dev CA into the system's store (`update-ca-trust` on AlmaLinux and Fedora, `update-ca-certificates` on Leap) and removes the image's own repositories and openSUSE's service, which would add them back on every refresh: no client reaches the internet |
| pod | [deploy/dev/rpm-clients.yaml](../../deploy/dev/rpm-clients.yaml), rendered by `e2e.sh` (`named_clients_up rpm`): the pods `quader-e2e-rpm-almalinux10`, `-fedora` and `-leap16` in the namespace `quader-e2e-rpm` (Pod Security `baseline`: the clients install packages as root), no ServiceAccount token, on the control-plane node. The dev CA is the ConfigMap `quader-e2e-rpm-ca` |
| tests | [rpm_test.go](../../test/e2e/rpm_test.go): `rpmTry` (a script through `kubectl exec`), `newRPMEnv` (the stub's key, the service account, its token and the three repositories, readable on every replica before a case starts), `snippet` (a snippet of the setup API under `set -e`), `rpmClient.reset` (the snippets' files, the caches and the packages, before and after each case) |

### The RPM cases

| Test | What it proves |
|---|---|
| `TestR_RPM_032_RPMClients` | each pod is the release its pin names with the client's series, trusts the dev CA and reaches the edge |
| `TestR_RPM_032_R_RPM_023_R_RPM_024_TheClients`, `R-RPM-023 R-RPM-025 dnf 4.20 installs …` | the configure snippet, `dnf -y install` of both packages through the virtual, each program prints its line; the stub was asked for its package |
| `…`, `R-RPM-024 dnf 4.20 without the credential …` | the credential lines removed from the `.repo` file: `dnf makecache` fails and prints `Status code: 401 for https://localhost:<port>/api/rpm/e2e/rpm-all/el10/noarch/repodata/repomd.xml` |
| `…`, `R-RPM-023 R-RPM-025 dnf5 installs …` | the same snippet on Fedora, `dnf -y install` of both |
| `…`, `R-RPM-023 R-RPM-025 zypper installs …` | the zypper snippet: the key folder, `rpm --import`, `credentials.d`; `zypper --non-interactive install` of both |

The zypper case failed first [V, 2026-12-18]: the snippet fetched the key into `/etc/pki/rpm-gpg/`, which Leap lacks, and zypper refused
the virtual's `repomd.xml.asc` ("Signature verification failed for repomd.xml"); the snippet makes the folder now
([Q-RPM-78](../spec/formats/rpm.md#q-rpm-78--zyppers-snippet-makes-the-folder-of-the-key-file)), and the set runs every snippet under
`set -e`, so a failing line fails the case where it fails. The other three cases passed at their first complete run; that they fail
without what they prove was not run. What the three clients do with a remote without upstream keys was run once by hand
([Q-RPM-79](../spec/formats/rpm.md#q-rpm-79--zypper-checks-a-remotes-metadata-without-upstream-keys-only-where-the-distribution-signs-them)).

Measured locally on `linux/arm64` on 2026-12-18 (`make e2e SET=rpm` on the worktree's own cluster, beside other sessions' runs, load
average above 30) [V]: the go test of the set 24.6 s with fresh pods, 19.1 and 32.5 s with reused ones; `TestR_RPM_032_RPMClients` 2.6 to 2.7 s;
`TheClients` 21.4 s with fresh pods (the installation, the upload and the merge about 9.7 s; dnf 4.20 3.4 s, the `401` 1.1 s, dnf5 3.6 s,
zypper 3.7 s). Before the tests: the driver 12 s, the stub's image and start 4 s, the three client images built, loaded into kind and their
pods started 74 s; the whole step 134 s on a running cluster. Data: two packages of 6.6 KB and the stub's metadata of about 2 KB.

What the classes, the merge, the depth, the rotation and the bounds do between a client and the upstream is tested once, in process, at the
integration tier ([test/integration/rpmlocal](../../test/integration/rpmlocal), [rpmremote](../../test/integration/rpmremote),
[rpmvirtual](../../test/integration/rpmvirtual)); the set shows only what dnf, dnf5 and zypper do that no cheaper tier shows.

### Running the RPM clients

```shell
make image VERSION=dev && make dev-up
make e2e SET=rpm-clients       # build the client images, start the pods, run TestR_RPM_032_RPMClients (the pods stay up)
make e2e SET=rpm-clients-down  # remove the pods and their namespace
make rpm-clients-image         # only build the images into the local Docker
make e2e SET=rpm               # the stub, the pods and every TestR_RPM_032_...
```

`QUADER_E2E_REUSE_CLIENTS=1`, `QUADER_E2E_RPM_CLIENTS_TARGET` and `QUADER_E2E_CLIENTS_IMAGE_BUILD=0` act as for the other client pods
(`named_clients_up rpm` of `e2e.sh`). CI runs `rpm` as the job `e2e (rpm)` of Test and Release on every change of RPM's own files, and as
`format-rpm` in lane 3 of the nightly; it does not hold Semantic Release back.

## The apk tests

The apk format ([R-APK-020](../spec/formats/alpine.md#r-apk-020--the-clients), [R-APK-026](../spec/formats/alpine.md#r-apk-026--test-suites-and-their-cost))
has a set of its own, `apk`, with one client pod per apk build: Alpine 3.25 (apk-tools 3.0.12), Alpine 3.22 (2.14.13) and OpenWrt 25.12
(3.0.5 with mbedtls and `uclient-fetch`). One installation holds `apk-local`, `apk-remote` (a remote of the counting apk tree test upstream
[test/apkstub](../../test/apkstub), its key a as `apk.upstreamKeys`) and `apk-all`, a virtual one over both whose deploy target is the local
one; a service account reads and publishes on `apk-*`. Every case runs the virtual repository's configure snippet as `client-setup`
renders it, with the token in `QUADER_TOKEN` from standard input, so the set fails when a snippet does.

`deploy/dev/e2e.sh` (marker `APK-10 apk`, switch `QUADER_E2E_APKSTUB=1` of the set) builds the stub (`make apk-stub-image`), loads it into
kind and starts it from [deploy/dev/apkstub.yaml](../../deploy/dev/apkstub.yaml) on `apkstub.<ns>.svc`, 443, with a certificate of the dev
CA. It serves Alpine's tree of its binary's architecture (`x86_64` on amd64, `aarch64` on arm64, `NewFor` of
[stub.go](../../test/apkstub/stub.go)), signed with key a, which the test reads from the control API below `/-/stub/` behind the token of
the Secret `quader-apkstub`. Nothing of the set reaches a distribution's mirror: the entrypoint empties the images' own repository lines.

```mermaid
flowchart LR
  A["apk of Alpine 3.25 and 3.22<br/>.netrc after the 401"] -- "https://localhost:&lt;edge port&gt;<br/>forwarder" --> E["edge"]
  O["apk of OpenWrt 25.12<br/>token in the URL"] -- "forwarder" --> E
  E --> V["apk-all (virtual)"]
  V -- "member, deploy target" --> L["apk-local"]
  V -- "member" --> R["apk-remote"]
  R -- "indexes, packages" --> S["apkstub"]
```

| Part | What it is |
|---|---|
| pins | `E2E_APKCLIENTS_ALPINE325_IMAGE`, `E2E_APKCLIENTS_ALPINE322_IMAGE`, and OpenWrt's per architecture, `E2E_APKCLIENTS_OPENWRT_AMD64_IMAGE` (`x86-64`) and `…_ARM64_IMAGE` (`armsr-armv8`), the official images by digest ([Q-APK-61](../spec/formats/alpine.md#q-apk-61--the-official-images-unchanged-openwrts-of-the-nodes-architecture)). Renovate moves only their digests (`renovate.json`); a new release is a hand edit |
| images | `make apk-clients-image` runs [build.sh](../../test/e2e/apkclients/build.sh): the forwarder of the npm clients for `linux/<arch>` and the [entrypoint](../../test/e2e/apkclients/entrypoint.sh) on each base, nothing installed. `quader-e2e-apkclients-{alpine325,alpine322,openwrt2512}:<tag>`, 13.5, 13.4 and 16.3 MB on `linux/arm64`, test images, never pushed |
| reach and trust | the entrypoint appends the dev CA to `/etc/ssl/certs/ca-certificates.crt`, empties `/etc/apk/repositories` and every `repositories.d/*.list`, writes the image's keys to `/etc/apk/keys.image` and starts the forwarder on `127.0.0.1` and `[::1]` (musl resolves `localhost` to `::1` first and BusyBox wget tries no second address) |
| pods | [deploy/dev/apk-clients.yaml](../../deploy/dev/apk-clients.yaml), rendered by `e2e.sh` (`named_clients_up apk`): `quader-e2e-apk-<image>` in the namespace `quader-e2e-apk` (Pod Security `baseline`; apk writes `/etc` and `/lib/apk` as root), on the control-plane node. The dev CA is the ConfigMap `quader-e2e-apk-ca` |
| tests | [apk_clients_test.go](../../test/e2e/apk_clients_test.go): `apkTry` and `apkMust` (a script through `kubectl exec`), `apkReset` (the pod back to the image's lines and keys, the test's packages removed), `newAPKEnv` (the account, the three repositories, the keys of the local and the virtual answered by every replica, the two snippets) |

| Test | What it proves |
|---|---|
| `TestR_APK_020_ApkClients` | each pod is the release its pin names and runs the apk-tools of R-APK-020's table, and reaches the edge with the certificate verified |
| `TestR_APK_020_FiveClientCases`, case 1 | apk 3.0.12, the plain line the snippet writes (no token in `/etc/apk/repositories`, `.netrc` of mode 600): `apk add` of the local's package and the stub's `libfoo` from the virtual's `APKINDEX.tar.gz`, trusted |
| case 2 | the same line as `v3`: both packages from `Packages.adb` |
| case 3 | apk 2.14.13: the snippet's `apk update` prints no `UNTRUSTED`, `apk add` installs the local's package |
| case 4 | without the `.netrc`: `apk update` fails and prints `HTTP 401: Unauthorized` |
| case 5 | OpenWrt: the snippet's list file of mode 600 holds `v3 https://quader:<token>@localhost:<port>/…/25.12/main`; `apk add` installs an unsigned v3 package that `apk mkpkg` of the Alpine 3.25 pod made for OpenWrt's architecture ([Q-APK-62](../spec/formats/alpine.md#q-apk-62--the-openwrt-case-publishes-a-package-made-by-apk-mkpkg)) |

Measured locally on `linux/arm64` on 2026-12-18 (`make e2e SET=apk` on the worktree's own cluster, beside other sessions' runs) [V]: the
go test of the set 22.9 s: `TestR_APK_020_ApkClients` 1.9 s, `TestR_APK_020_FiveClientCases` 20.4 s (the installation and the keys on
every replica about 11.6 s; the cases 1.9, 1.0, 0.9, 0.5 and 4.5 s). The whole step 72 s on a running cluster with the images built, 2 min
47 s with the driver, the stub and the three client images built and loaded first. Data: three packages of 300 to 600 bytes, the stub's
three packages and indexes under 1 KiB.

What the classes, the merge, the identities, the upstream keys and every refusal do is tested once, in process, at the integration tier
([test/integration/apklocal](../../test/integration/apklocal), [apkremote](../../test/integration/apkremote),
[apkvirtual](../../test/integration/apkvirtual)); the set shows only what each apk build does with Quader's answers.

```shell
make image-e2e && make dev-up
make e2e SET=apk-clients        # build the client images, start the pods, run TestR_APK_020_ApkClients (the pods stay up)
make e2e SET=apk-clients-down   # remove the pods and their namespace
make e2e SET=apk                # the stub, the pods and every TestR_APK_020_...
```

CI runs `apk` as the job `e2e (apk)` of Test and Release on every change of apk's own files, and as `format-apk` in lane 2 of the nightly;
it does not hold Semantic Release back.

## The conda tests

The Conda format ([R-CONDA-020](../spec/formats/conda.md#r-conda-020--the-clients-and-their-credentials),
[R-CONDA-025](../spec/formats/conda.md#r-conda-025--test-suites-and-their-cost)) has a set of its own, `conda`, with one client pod that
holds all three readers of a channel: conda 26.9.4 and mamba 2.9.0 of the pinned Miniforge image and pixi 0.87.0 of its pin. One
installation holds `conda-local` with `acme-hello` 1.0.0, which depends on `stub-dep <2`, `conda-remote` (a remote of the channel `e2e` of
the counting conda channel test upstream [test/condastub](../../test/condastub), which serves `stub-dep` 1.0.0 and 2.0.0) and `conda-all`, a
virtual one over both whose deploy target is the local one; a service account reads and publishes on `conda-*`. Every case runs in a home
and a package cache of its own, configured by the virtual repository's configure snippets as `client-setup` renders them (a file snippet
written to the file it names, a script run), with the token in `QUADER_TOKEN` from standard input, so the set fails when a snippet does.

`deploy/dev/e2e.sh` (marker `CONDA-13 conda`, switch `QUADER_E2E_CONDASTUB=1` of the set) builds the stub (`make conda-stub-image`), loads it
into kind and starts it from [deploy/dev/condastub.yaml](../../deploy/dev/condastub.yaml) on `condastub.<ns>.svc`, 443, with a certificate
of the dev CA. It serves `NewE2E` of [e2e.go](../../test/condastub/e2e.go), made in memory at start; it has no control API. Nothing of the set
reaches a public channel: the image's own `.condarc`, which names conda-forge and two public mirrors of it, is emptied.

```mermaid
flowchart LR
  C["conda: shards, classic index<br/>mamba: HEAD, shards<br/>pixi: shards"] -- ".netrc<br/>https://localhost:&lt;edge port&gt;<br/>forwarder" --> E["edge"]
  E --> V["conda-all (virtual)"]
  V -- "member, deploy target" --> L["conda-local<br/>acme-hello"]
  V -- "member" --> R["conda-remote"]
  R -- "indexes, shards, files" --> S["condastub<br/>stub-dep 1.0.0, 2.0.0"]
```

| Part | What it is |
|---|---|
| pins | `E2E_CONDACLIENTS_IMAGE` (`condaforge/miniforge3`, tag and digest of the multi-architecture index, moved by Renovate with the build number as a fourth number), `E2E_CONDACLIENTS_PIXI_VERSION` and the SHA-256 of pixi's musl archive per architecture (`…_PIXI_SHA256_LINUX_AMD64`, `…_ARM64`), a hand edit |
| image | `make conda-clients-image` runs [build.sh](../../test/e2e/condaclients/build.sh): the [Dockerfile](../../test/e2e/condaclients/Dockerfile) fetches pixi's archive through `fetch.sh`, checks its SHA-256 and unpacks `pixi`, empties `/opt/conda/.condarc`, writes `/etc/pixi/config.toml` with `tls-root-certs = "system"` (pixi verifies against its own copy of the public roots without it), and adds the forwarder of the npm clients. `quader-e2e-condaclients-miniforge:<tag>`, 669 MB on `linux/arm64`, a test image, never pushed |
| reach and trust | the [entrypoint](../../test/e2e/condaclients/entrypoint.sh) appends the dev CA to `/opt/conda/ssl/cacert.pem` (conda's and mamba's, certifi's too) and to the system bundle (pixi's), and starts the forwarder on `127.0.0.1` and `[::1]` |
| pod | [deploy/dev/conda-clients.yaml](../../deploy/dev/conda-clients.yaml), rendered by `e2e.sh` (`named_clients_up conda`): `quader-e2e-conda-miniforge` in the namespace `quader-e2e-conda` (Pod Security `baseline`), on the control-plane node. The dev CA is the ConfigMap `quader-e2e-conda-ca` |
| tests | [conda_test.go](../../test/e2e/conda_test.go): `condaTry` and `condaMust` (a script through `kubectl exec`, in a home), `condaHome` (a home of the case's own, removed after it), `newCondaEnv` (the account, the three repositories, the configure snippets of each client), `publish` (the `PUT` of the publish snippet through the virtual, then the file answered by every replica), `condaServedNow` (the requests of each conda route the serving replicas answered, from `quader_http_requests_total`) |

| Test | What it proves |
|---|---|
| `TestR_CONDA_025_CondaClients` | conda is the release the image's tag names, mamba is 2.x, pixi the version of its pin; the image's `.condarc` is empty; the edge's certificate verifies with the system bundle (wget) and with conda's (Python with certifi) |
| `TestR_CONDA_025_FiveClientCases`, case 1 | conda with the snippets (`.netrc` of mode 600, no token in `.condarc`): `conda create` installs `acme-hello` and the stub's `stub-dep` 1.0.0, read from the shard index and shards; no classic index answered |
| case 2 | the same with `repodata_use_shards: false`: from the classic index; no shard index or shard asked |
| case 3 | mamba: `HEAD` of the shard index, then the index, the shards and both files. The snippet names nothing of the project upstream, whose presets are off in the set's installation, and runs whole ([Q-CONDA-73](../spec/formats/conda.md#q-conda-73--the-setup-names-a-preset-only-while-it-is-on-each-name-in-custom_channels)) |
| case 4 | pixi: `pixi add` in a new workspace from the snippet's `pixi.toml` with the platform appended; the shard index and shards, no classic index |
| case 5 | without the `.netrc`: `conda search` fails and names the `401` |

Each install case holds that the environment's `share/acme-hello/data.txt` and `share/stub-dep/data.txt` name 1.0.0: the dependency was
chosen over 2.0.0 by `acme-hello`'s depends. The packages carry `info/paths.json` (`condatest.Spec.Paths`): pixi links no package without
it, conda none of its files [V-run].

Measured locally on `linux/arm64` on 2026-12-18 (`make e2e SET=conda` on the worktree's own cluster, at a load average of 24 to 40 beside
other sessions' clusters and stacks) [V], two runs in a row: the go test of the set 11.7 and 28.8 s: `TestR_CONDA_025_CondaClients` 1.0 and
5.7 s, `TestR_CONDA_025_FiveClientCases` 10.1 and 22.3 s (the installation and the upload about 1.8 and 5.8 s; the cases 2.9 and 7.8, 2.3
and 4.5, 1.2 and 1.4, 1.1 and 1.7, 0.8 and 1.1 s). The whole step 65 and 103 s on a running cluster with the images built; the first run,
with the driver, the stub and the client image built from the cache and loaded, 89 s. Data: `acme-hello` of 1,138 bytes, the stub's two
packages of 1,110 bytes and their indexes and shards under 1 KiB.

What the classes, the merge, the indexes, the upstream's checks and every refusal do is tested once, in process, at the integration tier
([test/integration/condalocal](../../test/integration/condalocal), [condaremote](../../test/integration/condaremote),
[condavirtual](../../test/integration/condavirtual)); the set shows only what each client does with Quader's answers.

```shell
make image-e2e && make dev-up
make e2e SET=conda-clients        # build the client image, start the pod, run TestR_CONDA_025_CondaClients (the pod stays up)
make e2e SET=conda-clients-down   # remove the pod and its namespace
make e2e SET=conda                # the stub, the pod and every TestR_CONDA_025_...
```

CI runs `conda` as the job `e2e (conda)` of Test and Release on every change of conda's own files, and as `format-conda` in lane 2 of the
nightly; it does not hold Semantic Release back.

## The Cargo tests

The Cargo format ([R-CARGO-021](../spec/formats/cargo.md#r-cargo-021--cargo), [R-CARGO-027](../spec/formats/cargo.md#r-cargo-027--test-suites-and-their-cost))
has a set of its own, `cargo`, with one client pod of the official Rust image: cargo and rustc of the pin's release. One installation holds
`cargo-local`, `cargo-remote` (a remote of the counting Cargo registry test upstream [test/cargostub](../../test/cargostub), its files'
and web API's hosts as extra hosts without the credential) and `cargo-all`, a virtual one over both whose deploy target is the local one; a
service account reads and deploys on `cargo-*`. Each case has a `CARGO_HOME` and a crate directory of its own below `/tmp/quader-cargo/`
in the pod and runs the snippets `client-setup` renders for `cargo-all` unchanged, the token in `QUADER_TOKEN` from standard input, so the
set fails when a snippet does.

`deploy/dev/e2e.sh` (marker `CARGO-10 cargo`, switch `QUADER_E2E_CARGOSTUB=1` of the set) builds the stub (`make cargo-stub-image`), loads
it into kind and starts it from [deploy/dev/cargostub.yaml](../../deploy/dev/cargostub.yaml): one pod behind three Services on 443,
`cargostub` (the index), `cargostub-static` (the `.crate` files, crates.io's `dl` form) and `cargostub-api` (the web API), each name of
the dev CA's certificate. `NewE2E` of [e2e.go](../../test/cargostub/e2e.go) serves the registry `crates` with one crate,
`quader_e2e_remote` 1.0.0, whose `lib.rs` is one line; `config.json` names the configured hosts without a port. The stub has no control
API: the set reads nothing back from it.

```mermaid
flowchart LR
  C["cargo 1.100.1<br/>CARGO_HOME per case"] -- "https://localhost:&lt;edge port&gt;<br/>forwarder" --> E["edge"]
  E --> V["cargo-all (virtual)<br/>registry cargo-all, replaces crates-io"]
  V -- "member, deploy target" --> L["cargo-local<br/>quader_e2e_local (cargo publish)"]
  V -- "member" --> R["cargo-remote"]
  R -- "config.json, index" --> S["cargostub"]
  R -- ".crate" --> D["cargostub-static"]
```

| Part | What it is |
|---|---|
| pin | `E2E_CARGOCLIENTS_IMAGE`, `rust:<release>-slim-trixie` by digest. Renovate moves tag and digest with Rust's releases; the smoke test compares `cargo --version` and `rustc --version` with the tag |
| image | `make cargo-clients-image` runs [build.sh](../../test/e2e/cargoclients/build.sh): the forwarder of the npm clients for `linux/<arch>` and the [entrypoint](../../test/e2e/cargoclients/entrypoint.sh) on the base, nothing installed. `quader-e2e-cargoclients-rust:<tag>`, 877 MB on `linux/arm64`, a test image, never pushed |
| reach and trust | `CARGO_HTTP_CAINFO` names the dev CA of the ConfigMap `quader-e2e-cargo-ca`, the one CA Cargo trusts; the entrypoint refuses to start without it and starts the forwarder on `127.0.0.1:<edge port>` |
| pod | [deploy/dev/cargo-clients.yaml](../../deploy/dev/cargo-clients.yaml), rendered by `e2e.sh` (`named_clients_up cargo`): `quader-e2e-cargo-rust` in the namespace `quader-e2e-cargo` under Pod Security `restricted`, user 1000, no capability, `HOME=/tmp`; Cargo writes only below its `CARGO_HOME` and the crate's directory |
| tests | [cargo_test.go](../../test/e2e/cargo_test.go): `cargoTry` and `cargoMust` (a script through `kubectl exec`), `cargoCase` (a case's empty directory and `CARGO_HOME`), `newCargoEnv` (the account, the three repositories, `config.json` of the virtual answered `200` by every replica, the snippets), `cargoLock` (the sources and checksums of `Cargo.lock`) |

| Test | What it proves |
|---|---|
| `TestR_CARGO_021_CargoClients` | cargo and rustc are the release the pin names; cargo reaches the edge with the certificate verified and stops on Quader's `401` with `auth-required` |
| `TestR_CARGO_021_CargoCases`, case 1 | the login snippet's `cargo login`; `cargo publish --registry cargo-all` of a crate whose `Cargo.toml` starts with the publish snippet, and the line in the virtual's index when it returns; `cargo add` by the install snippet and of the stub's crate through the replacement; `cargo run` prints both; `Cargo.lock` names `sparse+<the virtual's URL>` and crates.io's index with the checksums of Quader's lines; `cargo yank`, the line `yanked`, and `cargo build --locked` from an empty cache |
| case 2 | a revoked token in `CARGO_REGISTRIES_CARGO_ALL_TOKEN`, as CI gives it ([Q-CARGO-68](../spec/formats/cargo.md#q-cargo-68--the-e2e-cases-give-cargo-the-token-both-ways-the-setup-does)): `cargo add` fails and prints Quader's detail `The token is not valid.` |
| `TestR_CARGO_021_R_STOR_071_CargoChecksALink` | R-STOR-071's case ([below](#the-signed-links-cases)): `cargo fetch` of a fresh crate of `cargo-links` through a link, then the altered object refused with `failed to verify the checksum` |

Measured locally on `linux/arm64` on 2026-12-18 (`make e2e SET=cargo` on the worktree's own cluster, beside other sessions' runs at a
load average of about 30) [V]: the go test of the set 10.2 s: `TestR_CARGO_021_CargoClients` 1.1 s, `TestR_CARGO_021_CargoCases` 5.9 s
(the installation and `config.json` on every replica about 2.4 s; case 1 2.7 s with its publish, two compiles of the consumer and the yank;
case 2 0.8 s), `TestR_CARGO_021_R_STOR_071_CargoChecksALink` 2.8 s. The whole step 58 s on a running cluster with the images built, 1 min
56 s on a new cluster, where the client image of 877 MB is loaded into the control-plane node first (about 45 s). Data: two crates of one
line under 1 KB and the stub's crate of about 300 bytes.

What the classes, the merge, the frame, the identities and every refusal do is tested once, in process, at the integration tier
([test/integration/cargolocal](../../test/integration/cargolocal), [cargoremote](../../test/integration/cargoremote),
[cargovirtual](../../test/integration/cargovirtual)); the set shows only what Cargo does with Quader's answers.

```shell
make image-e2e && make dev-up
make e2e SET=cargo-clients        # build the client image, start the pod, run TestR_CARGO_021_CargoClients (the pod stays up)
make e2e SET=cargo-clients-down   # remove the pod and its namespace
make e2e SET=cargo                # the stub, the pod and every TestR_CARGO_021_...
```

CI runs `cargo` as the job `e2e (cargo)` of Test and Release on every change of Cargo's own files, and as `format-cargo` in lane 3 of the
nightly; it does not hold Semantic Release back.

## The Composer tests

The Composer format ([R-COMPOSER-023](../spec/formats/composer.md#r-composer-023--composer),
[R-COMPOSER-029](../spec/formats/composer.md#r-composer-029--test-suites-and-their-cost)) has a set of its own, `composer`, with one client
pod of the official Composer image: Composer, PHP and curl of the pin's release. One installation holds `composer-local`, `composer-remote`
(a remote of the counting Composer repository test upstream [test/composerstub](../../test/composerstub), its archives' two hosts as extra
hosts without the credential) and `composer-all`, a virtual one over both whose deploy target is the local one; a service account reads
and deploys on `composer-*`. Each case has a `COMPOSER_HOME`, a cache and its projects below `/tmp/quader-composer/` in the pod and runs the
snippets `client-setup` renders for `composer-all` and the guide's `COMPOSER_AUTH` line for CI unchanged, the token in `QUADER_TOKEN` from
standard input, so the set fails when a snippet does.

`deploy/dev/e2e.sh` (marker `COMPOSER-10 composer`, switch `QUADER_E2E_COMPOSERSTUB=1` of the set) builds the stub (`make
composer-stub-image`), loads it into kind and starts it from [deploy/dev/composerstub.yaml](../../deploy/dev/composerstub.yaml): one pod
behind three Services on 443, `composerstub` (the repository), `composerstub-api` (the archives' addresses, a `302` as GitHub's API
answers) and `composerstub-files` (the archives), each name of the dev CA's certificate. `NewE2E` of [e2e.go](../../test/composerstub/e2e.go)
serves the registry `packagist` with one package, `demo/e2e-hello` 1.0.0, whose archive holds `composer.json` and one PHP line and whose
entry states its SHA-1. The stub has no control API: the set reads nothing back from it.

```mermaid
flowchart LR
  C["composer 2.11.4, curl<br/>COMPOSER_HOME per case"] -- "https://localhost:&lt;edge port&gt;<br/>forwarder" --> E["edge"]
  E --> V["composer-all (virtual)<br/>Packagist disabled"]
  V -- "member, deploy target" --> L["composer-local<br/>acme/e2e-billing (curl PUT)"]
  V -- "member" --> R["composer-remote"]
  R -- "packages.json, p2/" --> S["composerstub"]
  R -- "zipball, 302" --> A["composerstub-api"]
  A --> F["composerstub-files"]
```

| Part | What it is |
|---|---|
| pin | `E2E_COMPOSERCLIENTS_IMAGE`, `composer:<release>` by digest. Renovate moves tag and digest with Composer's releases; the smoke test compares `composer --version` with the tag |
| image | `make composer-clients-image` runs [build.sh](../../test/e2e/composerclients/build.sh): the forwarder of the npm clients for `linux/<arch>` and the [entrypoint](../../test/e2e/composerclients/entrypoint.sh) on the base, nothing installed. `quader-e2e-composerclients-composer:<tag>`, 223 MB on `linux/arm64`, a test image, never pushed |
| reach and trust | `COMPOSER_CAFILE` (Composer) and `CURL_CA_BUNDLE` (the upload's curl) name the dev CA of the ConfigMap `quader-e2e-composer-ca`, the one CA either trusts; the entrypoint refuses to start without them and starts the forwarder on `127.0.0.1:<edge port>` |
| pod | [deploy/dev/composer-clients.yaml](../../deploy/dev/composer-clients.yaml), rendered by `e2e.sh` (`named_clients_up composer`): `quader-e2e-composer-composer` in the namespace `quader-e2e-composer` under Pod Security `restricted`, user 1000, no capability, `HOME=/tmp` |
| tests | [composer_test.go](../../test/e2e/composer_test.go): `composerTry` and `composerMust` (a script through `kubectl exec`), `composerCase` (a case's empty directory, `COMPOSER_HOME`, the cache and `COLUMNS`, so that a message is not wrapped), `newComposerEnv` (the account, the three repositories, `packages.json` of the virtual answered `200` by every replica, the snippets, the guide's line), `composerLock` (the packages of `composer.lock`) |

| Test | What it proves |
|---|---|
| `TestR_COMPOSER_023_ComposerClients` | Composer is the release the pin names; it reaches the edge with the certificate verified and stops on Quader's `401` |
| `TestR_COMPOSER_023_ComposerCases`, case 1 | the upload snippet's `composer archive` and curl's `PUT` with the token on standard input; in a project with `preferred-install: source`, the configure snippet's `composer repo add` and `composer repo disable packagist.org`, the guide's `COMPOSER_AUTH`, the install snippet's `composer require` of the uploaded package, which requires the stub's; `composer.lock` names both on `composer-all` with the SHA-1 of the archive Quader serves and no `source`, both installed from their `dist`; `composer update` with the cache sends `If-Modified-Since` for both documents and gets `304` from whichever packages replica answers ([Q-COMPOSER-15390](../spec/formats/composer.md#q-composer-15390--one-table-dates-the-documents-for-every-replica)); `composer install` from the lock with an empty cache |
| case 2 | a revoked token in `COMPOSER_AUTH`: Composer stops with "required authentication (HTTP 401)" and "You must be using the interactive console to authenticate" |
| `TestR_COMPOSER_023_R_STOR_071_ComposerChecksALink` | R-STOR-071's case ([below](#the-signed-links-cases)): `composer require` of a fresh archive of `composer-links` through a link, then `composer install` of the altered object refused with "The checksum verification of the file failed" |

Measured locally on `linux/arm64` on 2026-12-19 (`make e2e SET=composer` on the worktree's own cluster, beside other sessions' runs at a
load average of about 40) [V]: the go test of the set 11.3 s: `TestR_COMPOSER_023_ComposerClients` 0.9 s, `TestR_COMPOSER_023_ComposerCases`
5.6 s (the installation and `packages.json` on every replica about 2.1 s; case 1 2.5 s with its upload, require, one or two updates and the
locked install; case 2 1.0 s), `TestR_COMPOSER_023_R_STOR_071_ComposerChecksALink` 4.2 s. The whole step 76 s with the client image built and
loaded into the running cluster (about 31 s of it), 44 s on a second run with the image
already built (its go test 8.8 s). Data: an archive of 314 bytes Composer builds in the
pod, the stub's and the link case's archives of a few hundred bytes.

What the classes, the merge, the dates, the upload's checks, the advisories and every refusal do is tested once, in process, at the
integration tier ([test/integration/composerlocal](../../test/integration/composerlocal), [composerremote](../../test/integration/composerremote),
[composervirtual](../../test/integration/composervirtual)); the set shows only what Composer does with Quader's answers.

```shell
make image-e2e && make dev-up
make e2e SET=composer-clients        # build the client image, start the pod, run TestR_COMPOSER_023_ComposerClients (the pod stays up)
make e2e SET=composer-clients-down   # remove the pod and its namespace
make e2e SET=composer                # the stub, the pod and every TestR_COMPOSER_023_...
```

CI runs `composer` as the job `e2e (composer)` of Test and Release on every change of Composer's own files, and as `format-composer` in
lane 3 of the nightly; it does not hold Semantic Release back.

## The RubyGems tests

The RubyGems format ([R-GEMS-022](../spec/formats/rubygems.md#r-gems-022--gem-and-bundler),
[R-GEMS-028](../spec/formats/rubygems.md#r-gems-028--test-suites-and-their-cost)) has a set of its own, `rubygems`, with one client pod of
the official Ruby image: `gem` and `bundle` of the pin's release. One installation holds `rubygems-local`, `rubygems-remote` (a remote of the
counting RubyGems test upstream [test/rubygemsstub](../../test/rubygemsstub), its compact index and files on its own host) and
`rubygems-all`, a virtual one over both whose deploy target is the local one; a service account reads and deploys on `rubygems-*`. Each case
has a `HOME` and a `GEM_HOME` below `/tmp/quader-rubygems/` in the pod and runs the snippets `client-setup` renders for `rubygems-all` and
the guide's `gem yank` line unchanged, the token in `QUADER_TOKEN` from standard input and `<token>` in every output the test keeps.

```mermaid
flowchart LR
  C["gem, bundle 4.0.20<br/>HOME, GEM_HOME per case"] -- "https://localhost:&lt;edge port&gt;<br/>forwarder" --> E["edge"]
  E --> V["rubygems-all (virtual)<br/>the build: versions, specs"]
  V -- "member, deploy target" --> L["rubygems-local<br/>two gems (gem push)"]
  V -- "member" --> R["rubygems-remote"]
  R -- "versions, info, gems, .rz" --> S["rubygemsstub<br/>e2e-hello 1.0.0"]
```

| Part | What it is |
|---|---|
| pin | `E2E_RUBYGEMSCLIENTS_IMAGE`, `ruby:<release>-slim-trixie` by digest. Renovate moves tag and digest with Ruby's releases; the smoke test compares `ruby --version` with the tag and `gem --version` with Bundler's |
| image | `make rubygems-clients-image` runs [build.sh](../../test/e2e/rubygemsclients/build.sh): the forwarder of the npm clients for `linux/<arch>` and the [entrypoint](../../test/e2e/rubygemsclients/entrypoint.sh) on the base, nothing installed. `quader-e2e-rubygemsclients-ruby:<tag>`, 205 MB on `linux/arm64`, a test image, never pushed |
| reach and trust | `SSL_CERT_FILE` names the dev CA of the ConfigMap `quader-e2e-rubygems-ca` for OpenSSL's default store, which `gem` and Bundler read; the entrypoint refuses to start without it and starts the forwarder on `127.0.0.1:<edge port>` |
| pod | [deploy/dev/rubygems-clients.yaml](../../deploy/dev/rubygems-clients.yaml), rendered by `e2e.sh` (`named_clients_up rubygems`): `quader-e2e-rubygems-ruby` in the namespace `quader-e2e-rubygems` under Pod Security `restricted`, user 1000, no capability, `HOME=/tmp` |
| stub | [deploy/dev/rubygemsstub.yaml](../../deploy/dev/rubygemsstub.yaml), marker `GEMS-11 rubygems` of `e2e.sh`, switch `QUADER_E2E_RUBYGEMSSTUB=1`: one pod behind the Service `rubygemsstub` on 443; `NewE2E` of [e2e.go](../../test/rubygemsstub/e2e.go) serves `e2e-hello` 1.0.0, a `.gem` of one line that Bundler installs and its `.rz` written by Quader's Marshal writer. No control API |
| tests | [rubygems_test.go](../../test/e2e/rubygems_test.go): `gemsTry` and `gemsMust` (a script through `kubectl exec`), `gemsCase` (a case's empty `HOME` and `GEM_HOME`), `newGemsEnv` (the account, the three repositories, `info/quader-none` of the virtual answered `404` by every replica, which leaves its build to the first read after the pushes, the snippets of both clients, the guide's yank line), `gemsBuilt` (the build lists the names), `gemsChecksums` (`CHECKSUMS` of `Gemfile.lock`) |

| Test | What it proves |
|---|---|
| `TestR_GEMS_022_RubyGemsClients` | Ruby is the release the pin names, `gem` and Bundler of one release; `gem sources --add` reaches the edge with the certificate verified and stops on Quader's `401` |
| `TestR_GEMS_022_RubyGemsCases`, case 1 | `gem build` of a pure gem that depends on the stub's and of a native gem of the pod's platform, both with the gemspec snippet's `allowed_push_host`, and the push snippet with `GEM_HOST_API_KEY` to `rubygems-all` ("Successfully registered gem"); the pushes build the virtual's index; `gem sources --add` with the token in the URL loads its `specs.4.8.gz`, `gem search --remote` names the native gem's platform from it, and `gem install` of the native gem loads the `.rz` Quader writes and installs the platform's `.gem`; the Gemfile snippet, `BUNDLE_LOCALHOST` and `bundle add` resolve both gems through the virtual; `Gemfile.lock` names the virtual without the token, and its `CHECKSUMS` are the SHA-256 of the `.gem` `gem build` wrote and of the stub's; `bundle lock --update --verbose` gets `304` for `versions`; the guide's `gem yank` ("Successfully deleted gem"), a reindex of the virtual, and `bundle install` of the lock with empty caches exits 7 with "Your bundle is locked to … that version can no longer be found in that source" |
| case 2 | a revoked token: `bundle install` exits 17 with "Bad username or password for localhost", `gem push` prints Quader's "invalid_token: The token is not valid." |

Measured locally on `linux/arm64` on 2026-12-19 (`make e2e SET=rubygems` on the worktree's own cluster, beside other sessions' runs at a
load average of about 25) [V]: the go test of the set 7.7 s: `TestR_GEMS_022_RubyGemsClients` 0.7 s, `TestR_GEMS_022_RubyGemsCases` 6.5 s
(the installation and the grant on every replica about 1.6 s; case 1 3.9 s; case 2 1.0 s). The whole step 49 s with the client image built
from the cached base and loaded into the running cluster. Data: three gems of one line, about 4 KB each, built by `gem` in the pod, and the
stub's of the same size.

The virtual's build follows a push and a yank at once (Q-GEMS-19940). After the yank of a gem's last version it still names the gem until
the month's rewrite ([H-5156](../spec/formats/rubygems.md#h-5156--a-virtuals-versions-names-a-gem-whose-last-version-is-gone-until-the-months-rewrite));
the case asks for a reindex, which writes `versions` without it. The versions file comes from the stored build, one `ETag` on every replica, so the `304`
does not depend on the replica. What the classes, the merge, the build's appends, the names, the bounds
and every refusal do is tested once, in process, at the integration tier ([test/integration/rubygemslocal](../../test/integration/rubygemslocal),
[rubygemsremote](../../test/integration/rubygemsremote), [rubygemsvirtual](../../test/integration/rubygemsvirtual)); the set shows only what
`gem` and Bundler do with Quader's answers.

```shell
make image-e2e && make dev-up
make e2e SET=rubygems-clients        # build the client image, start the pod, run TestR_GEMS_022_RubyGemsClients (the pod stays up)
make e2e SET=rubygems-clients-down   # remove the pod and its namespace
make e2e SET=rubygems                # the stub, the pod and every TestR_GEMS_022_...
```

CI runs `rubygems` as the job `e2e (rubygems)` of Test and Release on every change of RubyGems' own files, and as `format-rubygems` in
lane 2 of the nightly; it does not hold Semantic Release back.

## The pub tests

The pub format ([R-PUB-024](../spec/formats/pub.md#r-pub-024--dart-pub-and-flutter-pub),
[R-PUB-027](../spec/formats/pub.md#r-pub-027--test-suites-and-their-cost)) has a set of its own, `pub`, with one client pod of the official
Dart image: `dart pub` of the pin's release. One installation holds `pub-local`, `pub-remote` (a remote of the counting pub test upstream
[test/pubstub](../../test/pubstub), its listings and archives on one host), `pub-all`, a virtual one over both whose deploy target is the
local one, and `pub-no-target`, a virtual one without a target; a service account reads and deploys on `pub-*`. Each case has a `HOME` and a
`PUB_CACHE` below `/tmp/quader-pub/` in the pod and runs the snippets `client-setup` renders, the token in `QUADER_TOKEN` from standard input
and `<token>` in every output the test keeps. `PUB_MAX_HTTP_RETRIES=1` ends a refusal at once, where the client asks seven times by default.

```mermaid
flowchart LR
  C["dart pub 3.14.4<br/>HOME, PUB_CACHE per case"] -- "https://localhost:&lt;edge port&gt;<br/>forwarder" --> E["edge"]
  E --> V["pub-all (virtual)"]
  V -- "member, deploy target" --> L["pub-local<br/>acme_e2e_core 1.0.0, 1.1.0"]
  V -- "member" --> R["pub-remote"]
  R -- "listing, archive" --> S["pubstub<br/>e2e_hello 1.0.0"]
  E -- "307 to a signed link" --> O["the store<br/>pub-links' archive"]
```

| Part | What it is |
|---|---|
| pin | `E2E_PUBCLIENTS_IMAGE`, `dart:<release>` by digest. Renovate moves tag and digest with Dart's releases; the smoke test compares `dart --version` with the tag |
| image | `make pub-clients-image` runs [build.sh](../../test/e2e/pubclients/build.sh): the forwarder of the npm clients for `linux/<arch>` and the [entrypoint](../../test/e2e/pubclients/entrypoint.sh) on the base, nothing installed. `quader-e2e-pubclients-dart:<tag>`, 980 MB on `linux/arm64`, a test image, never pushed |
| reach and trust | `dart` reads neither `SSL_CERT_FILE` nor `SSL_CERT_DIR`, only the system's certificate store. The pod mounts the dev CA of the ConfigMap `quader-e2e-pub-ca` over the store's bundle `/etc/ssl/certs/ca-certificates.crt`; the entrypoint refuses to start without it and starts the forwarder on `127.0.0.1:<edge port>` |
| pod | [deploy/dev/pub-clients.yaml](../../deploy/dev/pub-clients.yaml), rendered by `e2e.sh` (`named_clients_up pub`): `quader-e2e-pub-dart` in the namespace `quader-e2e-pub` under Pod Security `restricted`, user 1000, no capability, `HOME=/tmp` |
| stub | [deploy/dev/pubstub.yaml](../../deploy/dev/pubstub.yaml), marker `PUB-11 pub` of `e2e.sh`, switch `QUADER_E2E_PUBSTUB=1`: one pod behind the Service `pubstub` on 443; `NewE2E` of [e2e.go](../../test/pubstub/e2e.go) serves `e2e_hello` 1.0.0, a library of one line. No control API |
| tests | [pub_test.go](../../test/e2e/pub_test.go): `pubTry` and `pubMust` (a script through `kubectl exec`), `pubCase` (a case's empty `HOME` and `PUB_CACHE`), `newPubEnv` (the account, the four repositories), `pubSnippets` (the setup's snippets by ID), `pubEverywhere` (a grant, a revocation or a retraction seen by every `packages` replica), `pubLock` (the hosted packages of `pubspec.lock`) |

| Test | What it proves |
|---|---|
| `TestR_PUB_024_PubClients` | Dart is the release the pin names; `dart pub get` reaches the edge with the certificate verified and stops on Quader's `401` |
| `TestR_PUB_024_PubCases`, case 1 | the snippets of the token and of `publish_to`, then `dart pub publish --force` of two versions to `pub-all` ("Message from server: … is published in …/pub-all."); the same publish to `pub-no-target` prints the sentence of its `405` ("… has no deployment target; publish to a local repository.") and fails; `PUB_HOSTED_URL` at the virtual and `dart pub add` resolve both packages; `pubspec.lock` holds the virtual's address, the SHA-256 the listing names and no token, and neither does `pub-tokens.json`; after the retraction through the API `dart pub get --enforce-lockfile` with an empty cache installs the locked version, and a new project resolves the older one |
| case 2 | a revoked token, the dependency named with `hosted:`: `dart pub get` prints "Invalid token for …/pub-all/ deleted." and Quader's "The token is not valid.", exits 69 and has no token left |
| `TestR_PUB_024_R_STOR_071_PubChecksALink` | case 3, [the signed links' cases](#the-signed-links-cases): `dart pub` fetches an archive of a local repository through a link and refuses altered bytes ("had wrong content-hash"), exit 75 |

Measured locally on `linux/arm64` on 2026-12-20 (`make e2e SET=pub` on the worktree's own cluster, beside other sessions' runs at a load
average of about 16) [V]: the go test of the set 6.3 s: `TestR_PUB_024_PubClients` 0.2 s, `TestR_PUB_024_PubCases` 3.9 s (case 1 1.7 s,
case 2 1.0 s, the rest the installation and the grant on every replica), the signed link's case 1.6 s. The whole step 40 s with the client
image already in the cluster, 95 s the first time, which loads its 980 MB. Data: archives below 1 KB, three packed by `dart pub`, one by the test and the stub's one.

`flutter pub` is not run: it calls the same `dart pub` of Flutter's SDK (R-PUB-024, Q-PUB-32). What the classes, the merge, the names, the
bounds and every refusal do is tested once, in process, at the integration tier ([test/integration/publocal](../../test/integration/publocal),
[pubremote](../../test/integration/pubremote), [pubvirtual](../../test/integration/pubvirtual)); the set shows only what `dart pub` does with
Quader's answers.

```shell
make image-e2e && make dev-up
make e2e SET=pub-clients        # build the client image, start the pod, run TestR_PUB_024_PubClients (the pod stays up)
make e2e SET=pub-clients-down   # remove the pod and its namespace
make e2e SET=pub                # the stub, the pod and every TestR_PUB_024_...
```

CI runs `pub` as the job `e2e (pub)` of Test and Release on every change of pub's own files, and as `format-pub` in lane 3 of the nightly; it
does not hold Semantic Release back.

## The Conan tests

The Conan format ([R-CONAN-023](../spec/formats/conan.md#r-conan-023--the-conan-client),
[R-CONAN-030](../spec/formats/conan.md#r-conan-030--test-suites-and-their-cost)) has a set of its own, `conan`, with one client pod:
Conan of the pin's release in the PyPI set's Python image. One installation holds `conan-local`, `conan-remote` (a remote of the Conan
test upstream [test/conanstub](../../test/conanstub) in the cluster) and `conan-all`, a virtual one over both whose deploy target is the
local one; a service account reads and deploys on `conan-*`. Each case has its `CONAN_HOME` below `/tmp/quader-conan/` in the pod with the
dev CA as `core.net.http:cacert_path`, `core:non_interactive=True`, a profile without a compiler (the recipes are header-only) and one
remote `quader`, `conancenter` disabled. The token goes in `CONAN_PASSWORD_QUADER` from standard input; every output the test keeps has
`<token>` in its place.

```mermaid
flowchart LR
  C["conan 2.35.0<br/>CONAN_HOME per case"] -- "https://localhost:&lt;edge port&gt;<br/>forwarder" --> E["edge"]
  E --> V["conan-all (virtual)"]
  V -- "member, deploy target" --> L["conan-local<br/>acme-hello/1.0.0, two revisions"]
  V -- "member" --> R["conan-remote"]
  R -- "search, revisions, files" --> S["conanstub<br/>tiny/1.0.0"]
```

| Part | What it is |
|---|---|
| pins | `E2E_PYPICLIENTS_IMAGE` (the base, the PyPI set's Python by digest) and `E2E_CONANCLIENTS_CONAN_VERSION`. Renovate moves Conan's pin in a pull request that waits for review; a move of the Python pin starts the legs `pypi` and `conan` |
| image | `make conan-clients-image` runs [build.sh](../../test/e2e/conanclients/build.sh): pip installs Conan with `--require-hashes` from [constraints.txt](../../test/e2e/conanclients/constraints.txt), which pins every package with its SHA-256; the build fails on a package installed but not pinned and on a `conan --version` other than the pin. `quader-e2e-conanclients-conan:<tag>`, 204 MB on `linux/arm64`, a test image, never pushed. [check-pins.mjs](../../test/e2e/conanclients/check-pins.mjs) of `make versions-check` keeps pin, constraints and build in step |
| reach and trust | the pod mounts the ConfigMap `quader-e2e-conan-ca` at `/etc/quader-ca`; the [entrypoint](../../test/e2e/conanclients/entrypoint.sh) refuses to start without it and starts the forwarder on `127.0.0.1:<edge port>` |
| pod | [deploy/dev/conan-clients.yaml](../../deploy/dev/conan-clients.yaml), rendered by `e2e.sh` (`named_clients_up conan`): `quader-e2e-conan-conan` in the namespace `quader-e2e-conan` under Pod Security `restricted`, user 1000, no capability, `HOME=/tmp` |
| stub | [deploy/dev/conanstub.yaml](../../deploy/dev/conanstub.yaml), marker `CONAN-11 conan` of `e2e.sh`, switch `QUADER_E2E_CONANSTUB=1`: one pod behind the Service `conanstub` on 443; `NewE2E` of [e2e.go](../../test/conanstub/e2e.go) serves `tiny/1.0.0` under `/center/` as `conan create` writes it, its revisions those of Conan 2.35.0. No control API |
| tests | [conan_test.go](../../test/e2e/conan_test.go): `conanTry` and `conanMust` (a script through `kubectl exec`), `conanCase` (a case's `CONAN_HOME`, configuration and remote), `newConanEnv` (the account, the three repositories), `conanEverywhere` (a grant or a revocation seen by every `packages` replica), `conanLocked` (the pins of a lockfile) |

| Test | What it proves |
|---|---|
| `TestR_CONAN_023_ConanClients` | Conan is the release the pin names; `conan search` reaches the edge with the certificate verified and stops on Quader's `401` ("Remote 'quader' needs authentication", "Conan interactive mode disabled") |
| `TestR_CONAN_023_ConanCases`, case 1 | `conan create` of `acme-hello/1.0.0`, which requires the stub's `tiny/[>=1.0 <2]`, and `conan upload` through `conan-all` into the local one; `conan lock create` pins both recipe revisions with Quader's times; with an empty cache `conan install --lockfile` downloads both recipes and binaries through Quader; a second revision uploaded, the lockfile's install keeps the first and `--update` takes the second |
| case 2 | a revoked token: from the token kept in `.conan.db` Conan stops with "Conan interactive mode disabled", from the environment with `Wrong password for user "e2e-conan"` and "Authentication error in remote 'quader'"; both exit 1 ([Q-CONAN-75](../spec/formats/conan.md#q-conan-75--the-e2e-case-of-a-revoked-token-proves-both-ways-conan-logs-in-again)) |

Measured locally on `linux/arm64` on 2026-12-21 (`make e2e SET=conan` on the worktree's own cluster, at a load average of 13 to 27) [V]:
the go test of the set 17.2 s: `TestR_CONAN_023_ConanClients` 2.5 s, `TestR_CONAN_023_ConanCases` 14.3 s (case 1 8.6 s, case 2 4.5 s, the
rest the installation). The whole step 79 s, with the client image built from the build cache and loaded into the cluster and the stub's
image built. Data: two recipes of one header each, a few hundred bytes, two revisions of one, and the stub's one.

No case for signed links: Conan compares no downloaded file with a digest ([storage.md](../spec/storage.md) R-STOR-071). What the classes,
the merge, the completion check and every refusal do is tested once, in process, at the integration tier
([test/integration/conanlocal](../../test/integration/conanlocal), [conanremote](../../test/integration/conanremote),
[conanvirtual](../../test/integration/conanvirtual)); the set shows only what `conan` does with Quader's answers.

```shell
make image-e2e && make dev-up
make e2e SET=conan-clients        # build the client image, start the pod, run TestR_CONAN_023_ConanClients (the pod stays up)
make e2e SET=conan-clients-down   # remove the pod and its namespace
make e2e SET=conan                # the stub, the pod and every TestR_CONAN_023_...
```

CI runs `conan` as the job `e2e (conan)` of Test and Release on every change of Conan's own files, and as `format-conan` in lane 2 of the
nightly; it does not hold Semantic Release back.

## The CRAN tests

The CRAN format ([R-CRAN-022](../spec/formats/cran.md#r-cran-022--the-clients),
[R-CRAN-028](../spec/formats/cran.md#r-cran-028--test-suites-and-their-cost)) has a set of its own, `cran`, with one client pod: R of
the official `r-base` image with renv, remotes and pak. One installation holds `cran-local`, `cran-remote` (a remote of the CRAN test
upstream [test/cranstub](../../test/cranstub) in the cluster) and `cran-all`, a virtual one over both whose deploy target is the local
one; a service account reads and deploys on `cran-*`. Each case has a `HOME`, a library and a project of its own below
`/tmp/quader-cran/` in the pod, and writes the netrc line and the R profiles that the client setup of `cran-all` renders. The token goes
in `QUADER_TOKEN` from standard input; every output the test keeps has `<token>` in its place. What each client asked is read from
Quader's request records of the `packages` replicas, not from the clients' words.

```mermaid
flowchart LR
  C["R 4.6.2 · renv · remotes · pak<br/>HOME per case"] -- "https://localhost:&lt;edge port&gt;<br/>forwarder" --> E["edge"]
  E --> V["cran-all (virtual)"]
  V -- "member, deploy target" --> L["cran-local<br/>acmehello 1.0.0, 1.1.0"]
  V -- "member" --> R["cran-remote"]
  R -- "index, files" --> S["cranstub<br/>tinystub 0.2.0"]
  T["the test"] -- "PUT src/contrib/" --> V
```

| Part | What it is |
|---|---|
| pins | `E2E_CRANCLIENTS_IMAGE` (`r-base` by the digest of its index), renv and remotes as CRAN's source tarballs and pak as its binary for the image's R, each with its SHA-256 (`E2E_CRANCLIENTS_*` of [tools/versions.env](../../tools/versions.env)). Renovate moves the image; a new R minor or major waits for review, as pak's binary is built for one R minor. renv, remotes and pak are moved by hand |
| image | `make cran-clients-image` runs [build.sh](../../test/e2e/cranclients/build.sh): the [Dockerfile](../../test/e2e/cranclients/Dockerfile) fetches each file with [fetch.R](../../test/e2e/cranclients/fetch.R) (CRAN's `src/contrib` then `Archive/`; pak's blob from ghcr.io by its digest, the address pak's own repository names), checks it with `sha256sum --check`, installs the three and refuses a version other than the pin and a pak built for another R. `quader-e2e-cranclients-r:<tag>`, 995 MB on `linux/arm64`, of which the base 967 MB; a test image, never pushed |
| reach and trust | the pod mounts the ConfigMap `quader-e2e-cran-ca` at `/etc/quader-ca` and names it in `CURL_CA_BUNDLE`, which R's libcurl reads; the [entrypoint](../../test/e2e/cranclients/entrypoint.sh) refuses to start without it and starts the forwarder on `127.0.0.1:<edge port>`. pak's worker carries its own bundle: the pak case names the file in `options(async_http_cainfo)`, as a site with a private CA would |
| pod | [deploy/dev/cran-clients.yaml](../../deploy/dev/cran-clients.yaml), rendered by `e2e.sh` (`named_clients_up cran`): `quader-e2e-cran-r` in the namespace `quader-e2e-cran` under Pod Security `restricted`, user 1000, no capability, `HOME=/tmp`; a NetworkPolicy that admits DNS and the edge alone; `crandb.r-pkg.org` and `github.com` named `127.0.0.1` in `hostAliases`, so that renv's and pak's own requests there are refused at once instead of waiting out a dropped connection ([Q-CRAN-96](../spec/formats/cran.md#q-cran-96--the-client-pod-refuses-renvs-and-paks-outside-hosts-at-once)) |
| stub | [deploy/dev/cranstub.yaml](../../deploy/dev/cranstub.yaml), marker `CRAN-12 cran` of `e2e.sh`, switch `QUADER_E2E_CRANSTUB=1`: one pod behind the Service `cranstub` on 443; `NewE2E` of [e2e.go](../../test/cranstub/e2e.go) serves `tinystub` 0.2.0 under `/cran/` on any host name. No control API |
| tests | [cran_test.go](../../test/e2e/cran_test.go): `cranTry` and `cranMust` (a script through `kubectl exec`), `cranCase` (a case's `HOME`, library and project), `newCRANEnv` (the account, the three repositories, the snippets of `client-setup`), `upload` (a source package `PUT` from the test), `cranEverywhere` (a grant or a revocation seen by every `packages` replica), `cranRequests` (the records of the virtual's paths since a time) |

| Test | What it proves |
|---|---|
| `TestR_CRAN_022_CRANClients` | R, renv, remotes and pak are the releases the pins name; R reaches the edge with the certificate verified and stops on Quader's `401`; CRAN's own host is out of reach |
| `TestR_CRAN_022_CRANCases`, case 1 | the test uploads `acmehello` 1.0.0, which imports the stub's `tinystub`; `install.packages` reads `PACKAGES.rds` and both files with Basic from the netrc file and installs both; with a revoked token Quader answers the index `401` and R finds no package |
| case 2 | `acmehello` 1.1.0 uploaded; `remotes::install_version` of 1.0.0 reads `Meta/archive.rds` and `Archive/`; `renv::snapshot` writes a lockfile whose repository is the virtual's URL without a credential; `renv::restore` from the lockfile alone, with an empty library and cache, installs 1.0.0 again |
| case 3 | `pak::pkg_install` with the setup's options reads `PACKAGES.gz` with Basic, never `PACKAGES.rds`, and takes 1.1.0 and `tinystub` from Quader; `pak::meta_update` sends `If-None-Match` and gets `304` |

Measured locally on `linux/arm64` on 2026-12-21 (`deploy/dev/e2e.sh cran` on the worktree's own cluster, beside other sessions' runs) [V]:
the go test of the set 39.7 s: `TestR_CRAN_022_CRANClients` 6.0 s, `TestR_CRAN_022_CRANCases` 33.1 s (case 1 4.5 s, case 2 11.4 s,
case 3 15.3 s, the rest the installation). The whole step 114 s on a new cluster, with the client image built from the build cache and
loaded into the cluster and the stub's image built; `make dev-up` before it 178 s. Data: two source packages of one R function, a few hundred bytes each,
and the stub's one.

What the classes, the merge, `archive.rds` and every refusal do is tested once, in process, at the integration tier
([test/integration/cranlocal](../../test/integration/cranlocal), [cranremote](../../test/integration/cranremote),
[cranvirtual](../../test/integration/cranvirtual)); the set shows only what R and its clients do with Quader's answers. Not a case: pak's
`<pkg>@<ver>` and the binary types (R-CRAN-028).

```shell
make image-e2e && make dev-up
make e2e SET=cran-clients        # build the client image, start the pod, run TestR_CRAN_022_CRANClients (the pod stays up)
make e2e SET=cran-clients-down   # remove the pod and its namespace
make e2e SET=cran                # the stub, the pod and every TestR_CRAN_022_...
```

CI runs `cran` as the job `e2e (cran)` of Test and Release on every change of CRAN's own files, and as `format-cran` in lane 3 of the
nightly; it does not hold Semantic Release back.

## The VS Code extension tests

The VS Code extension format ([R-VSX-026](../spec/formats/vsx.md#r-vsx-026--test-suites-and-their-cost)) has a set of its own, `vsx`, with
one client pod: code-server 4.151.0 from the project's release archive. One installation holds `vsx-remote`, a remote of the Open VSX test
upstream [test/vsxstub](../../test/vsxstub) in the cluster with the block rule `badpub.*`; a service account reads `vsx-*`. Each case runs
in a `HOME` of its own below `/tmp/quader-vsx/` in the pod and runs the lines that the client setup of `vsx-remote` renders for
code-server: `EXTENSIONS_GALLERY` with the token as `${QUADER_TOKEN}`, then `code-server --install-extension`. The token goes in
`QUADER_TOKEN` from standard input; every output the test keeps has `<token>` in its place. What code-server asked is read from Quader's
request records of the `packages` replicas.

```mermaid
flowchart LR
  C["code-server 4.151.0<br/>HOME per case"] -- "https://localhost:&lt;edge port&gt;<br/>forwarder, Bearer" --> E["edge"]
  E --> R["vsx-remote<br/>block badpub.*"]
  R -- "document, page, .vsix, .sigzip" --> S["vsxstub<br/>acme.hello 0.9.0, 1.0.0 · badpub.tool 1.0.0"]
```

| Part | What it is |
|---|---|
| pins | `E2E_VSXCLIENTS_BASE_IMAGE` (`debian:13-slim` by digest), code-server's version and the SHA-256 of its archive per architecture (`E2E_VSXCLIENTS_*` of [tools/versions.env](../../tools/versions.env)). Renovate moves the base; code-server is moved by hand |
| image | `make vsx-clients-image` runs [build.sh](../../test/e2e/vsxclients/build.sh): the [Dockerfile](../../test/e2e/vsxclients/Dockerfile) fetches `code-server-<v>-linux-<arch>.tar.gz` of GitHub's release, checks it with `sha256sum --check` and refuses a release that prints another version ([Q-VSX-79](../spec/formats/vsx.md#q-vsx-79--code-servers-release-archive-on-debian-slim-is-the-e2e-sets-client-image)). `quader-e2e-vsxclients-code-server:<tag>`, 712 MB on `linux/arm64`; a test image, never pushed |
| reach and trust | the pod mounts the ConfigMap `quader-e2e-vsx-ca` at `/etc/quader-ca` and names it in `NODE_EXTRA_CA_CERTS`, which code-server's Node reads; the [entrypoint](../../test/e2e/vsxclients/entrypoint.sh) refuses to start without it and starts the forwarder on `127.0.0.1:<edge port>` |
| pod | [deploy/dev/vsx-clients.yaml](../../deploy/dev/vsx-clients.yaml), rendered by `e2e.sh` (`named_clients_up vsx`): `quader-e2e-vsx-code-server` in the namespace `quader-e2e-vsx` under Pod Security `restricted`, user 1000, no capability, `HOME=/tmp`; a NetworkPolicy that admits DNS and the edge alone. No `hostAliases`: code-server's CLI looked up no name but the gallery's [V] |
| stub | [deploy/dev/vsxstub.yaml](../../deploy/dev/vsxstub.yaml), marker `VSX-10 vsx` of `e2e.sh`, switch `QUADER_E2E_VSXSTUB=1`: one pod behind the Service `vsxstub` on 443; `NewE2E` of [e2e.go](../../test/vsxstub/e2e.go) serves the registry `e2e`, its URLs on the Service's name, each version signed and published months ago, so the release age's default holds nothing back ([Q-VSX-80](../spec/formats/vsx.md#q-vsx-80--the-e2e-set-blocks-a-publisher-by-a-delivery-rule-and-keeps-the-release-ages-default)) |
| tests | [vsx_test.go](../../test/e2e/vsx_test.go): `vsxTry` and `vsxMust` (a script through `kubectl exec`), `vsxCase` (a case's `HOME`), `newVSXEnv` (the account, the remote, the block rule), `setup` (the snippets of `client-setup`), `vsxEverywhere` (a grant or a level seen by every `packages` replica), `vsxRequests` (the records of the remote's paths since a time) |

| Test | What it proves |
|---|---|
| `TestR_VSX_026_VSXClients` | code-server is the release the pin names; its Node reaches the edge with the certificate verified and reads Quader's `401`; `open-vsx.org` is out of reach |
| `TestR_VSX_026_VSXCases`, case 1 | at `private`, with the setup's token: `--install-extension acme.hello` takes 1.0.0, `acme.hello@0.9.0` the pinned one, the query and the `.vsix` each with the `Bearer`; `badpub.tool` fails and nothing is installed |
| case 2 | at `public`, the setup's lines without a token: the install succeeds, the query and the `.vsix` read without a credential; at `private` again Quader answers the query `401` and code-server reports "not found" |

code-server reads the control manifest without its token: of a private repository it gets `401`
([H-4626](../spec/formats/vsx.md#h-4626--code-server-reads-a-private-repositorys-control-manifest-without-its-token)). Case 1 checks the
`Bearer` on every other request.

Measured locally on `linux/arm64` on 2026-12-21 (`deploy/dev/e2e.sh vsx` on the worktree's own new cluster, beside other sessions'
runs) [V]: the go test of the set 16.5 s: `TestR_VSX_026_VSXClients` 7.2 s (5 s of it the timeout towards `open-vsx.org`),
`TestR_VSX_026_VSXCases` 8.3 s (case 1 3.5 s, case 2 3.3 s, the rest the installation). The whole step 87 s, with the client image loaded
into the cluster and the stub's image built; `make dev-up` before it 197 s, `make dev-down` 4 s. The client image 78 s to build without
the cache, 712,451,303 bytes; the stub's 9,319,666 bytes, 3 s. Data: the stub's three `.vsix` of about 1.2 KB and their
signatures.

What the gallery, the signatures, the rules and the release age do is tested once, in process, at the integration tier
([test/integration/vsxremote](../../test/integration/vsxremote)); the set shows only what code-server does with Quader's answers. Not a
case: the local and the virtual class (R-VSX-026), the other editors (their requests are the integration tier's).

```shell
make image-e2e && make dev-up
make e2e SET=vsx-clients        # build the client image, start the pod, run TestR_VSX_026_VSXClients (the pod stays up)
make e2e SET=vsx-clients-down   # remove the pod and its namespace
make e2e SET=vsx                # the stub, the pod and every TestR_VSX_026_...
```

CI runs `vsx` as the job `e2e (vsx)` of Test and Release on every change of the format's own files or its pins, and as `format-vsx` in
lane 2 of the nightly; it does not hold Semantic Release back.

## The Hex tests

The Hex format ([R-HEX-021](../spec/formats/hex.md#r-hex-021--the-clients), [R-HEX-027](../spec/formats/hex.md#r-hex-027--test-suites-and-their-cost))
has a set of its own, `hex`, with one client pod: Mix of Elixir 1.20.5 with the Hex client 2.8.0, and rebar3 3.28.1. One installation holds
`hex-all`, a virtual over `hex-local` (its deploy target) and `hex-remote`, a remote of the Hex test upstream [test/hexstub](../../test/hexstub)
in the cluster; a service account reads and deploys on `hex-*`. Each case runs in a `HOME` of its own below `/tmp/quader-hex/` and runs
the repository's snippets of R-HEX-022 as `client-setup` renders them: `curl` fetches the key file, then `mix hex.repo set hexpm …
--no-oauth-exchange` and `HEX_API_URL` for Mix, the global `rebar.config` with the stack's CA added for rebar3. The test compares the
fetched key file with the `public_key` it reads itself. The token goes in `QUADER_TOKEN`
from standard input; every output the test keeps has `<token>` in its place.
What the clients asked is read from Quader's request records of the `packages` replicas, each client known by its user agent.

```mermaid
flowchart LR
  M["Mix + Hex 2.8.0<br/>rebar3 3.28.1<br/>HOME per case"] -- "https://localhost:&lt;edge port&gt;<br/>forwarder, token without scheme" --> E["edge"]
  E --> V["hex-all"]
  V --> L["hex-local<br/>acme_hello 1.0.0"]
  V --> R["hex-remote<br/>root keys of the stub"]
  R -- "names, packages/tiny, tarball" --> S["hexstub<br/>tiny 0.1.0, two builds"]
  M -. "case 3: 307, signed link" .-> O["quader-s3:9000<br/>hex-links' tarball"]
```

| Part | What it is |
|---|---|
| pins | `E2E_HEXCLIENTS_IMAGE` (`elixir:1.20.5-otp-29-slim` by digest), the Hex archive's release, Elixir, OTP and SHA-512, rebar3's release and SHA-256, curl's apt version (`E2E_HEXCLIENTS_*` of [tools/versions.env](../../tools/versions.env)). Renovate moves the image within OTP 29 (`allowedVersions` of its rule for `docker.io/library/elixir` in [renovate.json](../../renovate.json)), as the archive is built for one OTP; Hex, rebar3 and curl are moved by hand |
| image | `make hex-clients-image` runs [build.sh](../../test/e2e/hexclients/build.sh): the [Dockerfile](../../test/e2e/hexclients/Dockerfile) fetches `installs/1.20.0/hex-2.8.0-otp-29.ez` of `builds.hex.pm` and the rebar3 escript of GitHub's release, checks each with `sha*sum --check`, installs the archive in `MIX_ARCHIVES` outside every `HOME`, replaces the image's rebar3 3.27.0, installs Debian's `curl` of the pinned version without its recommended packages and refuses a client of another version or a Hex whose modules OTP 29 does not load ([Q-HEX-129](../spec/formats/hex.md#q-hex-129--the-client-image-takes-the-hex-archive-built-for-its-otp-from-installshexcsv)). The build's own BEAM runs map the JIT once (`+JMsingle`), so the image also builds across architectures. `quader-e2e-hexclients-mix:<tag>`, 357 MB on `linux/arm64` with `curl` (HEX-14); a test image, never pushed |
| reach and trust | the pod mounts the ConfigMap `quader-e2e-hex-ca` at `/etc/quader-ca` and names it in `HEX_CACERTS_PATH`, which Mix reads, and in `CURL_CA_BUNDLE`, which `curl` reads; rebar3 reads it from `ssl_cacerts_path` of its global configuration. The [entrypoint](../../test/e2e/hexclients/entrypoint.sh) refuses to start without it and starts the forwarder on `127.0.0.1:<edge port>` |
| pod | [deploy/dev/hex-clients.yaml](../../deploy/dev/hex-clients.yaml), rendered by `e2e.sh` (`named_clients_up hex`): `quader-e2e-hex-mix` in the namespace `quader-e2e-hex` under Pod Security `restricted`, user 1000, no capability, `HOME=/tmp`; a NetworkPolicy that admits DNS, the edge and the object store's port 9000 (case 3's links) alone. No `hostAliases`: no client step took longer than 5 s [V], so none waits on a host it cannot reach |
| stub | [deploy/dev/hexstub.yaml](../../deploy/dev/hexstub.yaml), marker `HEX-13 hex` of `e2e.sh`, switch `QUADER_E2E_HEXSTUB=1`: one pod behind the Service `hexstub` on 443; `NewE2E` of [e2e.go](../../test/hexstub/e2e.go) serves the repository `e2e` with `tiny` 0.1.0 without a publication time. Its control API ([control.go](../../test/hexstub/control.go)) behind the token of the Secret `quader-hexstub` gives out the root keys made at start and replaces or resets the release ([Q-HEX-130](../spec/formats/hex.md#q-hex-130--the-e2e-stub-gives-out-its-root-keys-and-replaces-its-release-through-a-control-api)) |
| tests | [hex_test.go](../../test/e2e/hex_test.go): `hexTry` and `hexMust` (a script through `kubectl exec`), `hexCase` and `hexIn` (a case's directory and `HOME`), `newHexEnv` (the account, the stub's keys, the three repositories; the remote reads again after a second), `setup` (a repository's key and snippets), `mix`, `api` and `rebar3` (the snippets of `client-setup` of `hexEnv.repo`, `curl`'s line included), `hexEverywhere` (a grant seen by every `packages` replica), `hexRequests` (the records of the virtual's paths since a time), `mixLock` and `rebarLock` |

| Test | What it proves |
|---|---|
| `TestR_HEX_021_HexClients` | Elixir, Hex and rebar3 are the releases the pins name; OTP's `httpc` reaches the edge with the certificate verified against `HEX_CACERTS_PATH` and reads Quader's `401`; `repo.hex.pm` is out of reach |
| `TestR_HEX_021_HexCases`, case 1 | Mix: `mix deps.get` and `mix hex.publish package` of `acme_hello` (needs `tiny`) through the virtual, answered `201` with the token without a scheme; `mix hex.info` prints a date for `acme_hello` and none for `tiny`; a consumer's `mix deps.get` writes both releases' versions, inner and outer checksums into `mix.lock` and the daily check reads `installs/hex-1.x.csv` without a credential (`200`); again with Hex's cache, both registry documents answered `304`; `mix hex.retire` and then `mix hex.audit` fails naming the release; the stub replaces `tiny`, `mix deps.get` stops at "Registry checksum mismatch against lock (tiny 0.1.0)", `mix deps.unlock tiny` and `mix deps.get` take the new checksums |
| case 2 | rebar3: `rebar3 get-deps` of a consumer of `acme_hello` writes `pkg_hash` and `pkg_hash_ext` of both into `rebar.lock`; again from the lock with an empty cache, both fetched and checked; every registry and tarball request with the token without a scheme ([Q-HEX-131](../spec/formats/hex.md#q-hex-131--rebar3s-case-fetches-with-rebar3-get-deps-the-package-mix-published)) |
| `TestR_HEX_021_R_STOR_071_MixAndRebar3CheckALink`, case 3 | [the signed links' cases](#the-signed-links-cases): a local `hex-links` with one fresh tarball; Mix and rebar3 each fetch it through a `307` to the object store, then refuse it after `driver overwrite`: Mix "Checksum mismatch against registry (outer)", rebar3 `bad_registry_checksum` ([Q-HEX-57](../spec/formats/hex.md#q-hex-57--a-tarballs-route-declares-a-client-digest-once-mix-and-rebar3-show-the-check)) |

`mix deps.update tiny` does not take a replaced release: Hex 2.8.0 checks the release it resolves against the lock file it replaces
([H-4687](../spec/formats/hex.md#h-4687--mix-depsupdate-does-not-take-a-replaced-release)).

Measured locally on `linux/arm64` on 2026-12-22 (`make e2e SET=hex` twice on the worktree's own new cluster, beside other sessions'
runs at a load average of 9 to 14) [V]: the go test of the set 38.7 s and 37.8 s: `TestR_HEX_021_HexClients` 7.9 s (2 s of it the
timeout towards `repo.hex.pm`), `TestR_HEX_021_HexCases` 30 s (case 1 23 s, about 1.5 s per Mix command, of which the replacement about
6 s; case 2 3.5 s; the rest the installation). The whole step 84 s the first time, with the stub's image built and the client image loaded
into the cluster, and 68 s the second; `make dev-up` before it 245 s. The client image 344,166,076 bytes on `linux/arm64` and 328,664,164
on `linux/amd64` (built across, [V]); the stub's 9,843,954 bytes. Data: `acme_hello` and the stub's `tiny` in two builds, a few hundred
bytes each. With HEX-14's `curl` and case 3 (2026-12-22, twice on the same cluster, load average 8 to 18) [V]: the go test 79 s and 51 s,
case 3 11.2 s and 12.2 s (each client's fetch and refusal 1.7 to 3.5 s, the rest the repository, the publish and the wait for the first
`307`), the step 119 s and 82 s; the first run's pin check took 31 s for the pod's first command, the second's 3.6 s. A third run failed
when the kind cluster's control plane stalled (every leader election lost at once) and the edge closed Mix's connections; case 3 passed in it.

What the registry, its signatures, the merge, the checks and the refusals do is tested once, in process, at the integration tier
([hexlocal](../../test/integration/hexlocal), [hexremote](../../test/integration/hexremote), [hexvirtual](../../test/integration/hexvirtual));
the set shows only what Mix and rebar3 do with Quader's answers. Not a case: `mix hex.publish docs`, `mix hex.docs fetch`,
`mix hex.outdated`, `mix hex.publish --revert` and `rebar3 upgrade` (their requests are the integration tier's).

```shell
make image-e2e && make dev-up
make e2e SET=hex-clients        # build the client image, start the pod, run TestR_HEX_021_HexClients (the pod stays up)
make e2e SET=hex-clients-down   # remove the pod and its namespace
make e2e SET=hex                # the stub, the pod and every TestR_HEX_021_...
```

CI runs `hex` as the job `e2e (hex)` of Test and Release on every change of Hex's own files or its pins, and as `format-hex` in lane 2 of
the nightly; it does not hold Semantic Release back.

## The signed links' cases

One case in the leg of each format whose route declares that its clients check a digest ([storage.md](../spec/storage.md) R-STOR-071,
R-STOR-074; [download-links.md](download-links.md)): `TestOCI_R_STOR_071_ClientsCheckALink` in `oci` (Docker and Podman),
`TestAnsible_R_STOR_071_ClientsCheckALink` in `ansible` (both ansible-core images), `TestTerraform_R_STOR_071_ClientsCheckALink` in
`terraform` (its three clients, a provider zip), `TestR_CARGO_021_R_STOR_071_CargoChecksALink` in `cargo` (a `.crate`),
`TestR_COMPOSER_023_R_STOR_071_ComposerChecksALink` in `composer` (a local's archive), `TestR_PUB_024_R_STOR_071_PubChecksALink` in
`pub` (a local's archive) and `TestR_HEX_021_R_STOR_071_MixAndRebar3CheckALink` in `hex` (a local's tarball). npm has none: its case showed Yarn 4 installing an
altered tarball, and npm's tarball route declares nothing since
([Q-STOR-354](../spec/storage.md#q-stor-354--yarn-4-installs-a-tarball-whose-object-was-altered-so-npms-tarball-route-declares-nothing)). Each publishes a fresh one-file artifact of kilobytes, marks its blob `clean` with a statement (the
case is about the clients' check, not the scanner), switches the delivery on with `driver links on` (off again when the test ends), waits
for a `307` with the e2e administrator's token, installs with every client, and after `driver overwrite` installs again and requires
every client to refuse. `driver overwrite` flips the header time of a gzip stream (an image layer, a collection), of a zip's first local
header (a provider) or of an uncompressed tar's first header with its header checksum written anew (a Hex tarball), which lies outside the
CRC and the members' contents: the altered bytes unpack to the same files, so only a check of the digest refuses them,
never the unpacking. Each attempt must raise
`quader_storage_download_links_total` of the format over the serving replicas, so a refusal is the client's and never Quader's stream,
which would abort on the digest as well. The test clusters run no scrub on its schedule
([values-dev.yaml](../../deploy/dev/values-dev.yaml), held by `TestR_STOR_071_TheTestClustersRunNoScrubOnItsSchedule` of `make chart-test`):
the scrub reads a copy an upload session wrote, which no write verified, and marked the altered layer corrupt in the second before the pull
on 2026-12-21, so that both clients met Quader's 500 instead of their own check. The harness is [links_env_test.go](../../test/e2e/links_env_test.go). The clients reach the dev
profile's store at its endpoint `https://quader-s3.quader.svc:9000`, whose certificate is issued by the dev CA they trust.

Run once on 2026-11-22 on a kind cluster of their own: the OCI case 36 s (Docker and Podman pulled through links and refused the altered
layer), the Ansible case 54 s (both images installed through a link and refused the altered archive on its hash). The Cargo case ran on
2026-12-18 in 2.8 s: Cargo 1.100.1 fetched a `.crate` through a link and refused the altered one ("failed to verify the checksum"). The
Composer case ran on 2026-12-19 in 4.2 s: Composer 2.11.4 fetched an archive through a link and refused the altered one ("The checksum
verification of the file failed"). The Hex case ran on 2026-12-22 in 11 to 18 s: Mix and rebar3 fetched a tarball through a link and
refused the altered one. The Terraform case was
written on 2026-12-14 and not run before it landed; about 6 to 10 s are estimated from the set's measured `init` of 0.2 to 0.3 s. To run one case alone,
name it: `QUADER_E2E_RUN='^TestOCI_R_STOR_071_ClientsCheckALink$' make e2e SET=oci`.

## Extension checklist

- **A new failure case of the npm upstream.** A field in `Mode` ([mode.go](../../test/npmstub/mode.go)) with its
  validation, its effect in `gate` or the document view ([serve.go](../../test/npmstub/serve.go),
  [stub.go](../../test/npmstub/stub.go) `viewLocked`), a test in
  [stub_test.go](../../test/npmstub/stub_test.go), and a row in the table above. Never a new listener.

- **A new M1 check.** Use `adminAPI` for the seed and `newSAToken` for a token of your own: the shared administrator
  token has a read budget (R-API-016) that a list walk spends. A case that writes more than a handful of times takes a
  token of its own (`freshAdmin`) under `withWriteBudget`, never a sleep. A test that exceeds a per-address limit goes through
  `podForwards`; one that needs Valkey down goes through `withValkeyStopped`.

- **A new browser journey.** A file `web/e2e/tests/NN-<topic>.spec.ts`, importing `test` and `expect` from `../support`
  (never from `@playwright/test`, so the CSP watch and the replica collection apply), a title that starts with the
  requirement IDs, data prepared through the `admin` fixture, `expectAccessible` on every screen it visits and an
  assertion on `replicas`. Names carry `unique(...)`. Selectors are roles and labels, scoped (`getByRole('dialog')`,
  `getByRole('group', { name })`), because the page behind a dialog keeps its fields.
- **A new client row.** Edit the table of R-NPM-045, add the alias to `test/e2e/clients/package.json`, regenerate the
  lockfile with the pinned Node image (`docker run --rm -v "$PWD/test/e2e/clients:/w" -w /w <NODE_BUILD_IMAGE>
  npm install --package-lock-only --ignore-scripts`), add `bin/<alias>`, add it to `npmGateRows`, run `make versions-check`
  and `make npm-clients-image`.
- **A new e2e check.** Put it in the file of its exit criterion, name the subtest `R-… E0.x …`, and fail
  with a message that says what was measured. Use `faultRun` for a fault under load.
- **A new fault.** A script in `deploy/dev/` that injects, waits for the recovery and prints how long
  it took; a `make dev-…` target; a case in `TestE13Failover`.
- **A later milestone's client load.** The npm part of R-HA-059's load is [npm_load_test.go](../../test/e2e/npm_load_test.go) and
  [k6/npm.js](../../test/e2e/k6/npm.js). NuGet (M3) adds a `dotnet restore` loop beside `ciLoopScript` (four loops, R-HA-059), a push beside
  the publish loop, its 20 % of k6 requests to `k6/npm.js`'s mix (or a script of its own at 30 requests/s, so the total is 150), and the same
  conditions in `npmLoadResult`. `k6/load.js` stays M0's ping load.
- **A new job kind for a test.** Register it in the release image only when the test cannot be written
  without it, and say so here.
