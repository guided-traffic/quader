# The cross-site drill of R-HA-026, a measurement

A measurement, run once and written down in [ha-and-helm.md](../../docs/spec/ha-and-helm.md#r-ha-026--cross-site-disaster-recovery)
(R-HA-026, [Q-HA-559](../../docs/spec/ha-and-helm.md#q-ha-559--the-cross-site-drill-is-a-measurement-the-lag-window-a-test-in-process)). It is
not a test and no pipeline runs it; what can regress, the answer in the lag window, is the integration test
`TestR_HA_026_ADatabaseAheadOfItsBucketAnswers503NeverNotFound`. These scripts are here so that the drill can be run again, for
example after a change of the failover steps, the reconciliation or the chart's post-restore Job. Nothing here enters the product.

## What it builds

```mermaid
flowchart LR
  client["publish loop, check, npm<br/>(drill.py)"] --> fwd["forwarder localhost:18443<br/>= the DNS name of base_url"]
  fwd -->|before the cut| ea
  fwd -.->|after the move| eb
  subgraph A["site a · kind quader-dr-a"]
    ea["edge"] --> qa["quader<br/>api, packages, worker"]
    qa --> pga[("PostgreSQL<br/>primary")]
    qa --> sa[("SeaweedFS<br/>connection default")]
  end
  subgraph B["site b · kind quader-dr-b"]
    eb["edge"] --> qb["quader<br/>at 0 until the failover"]
    qb --> pgb[("PostgreSQL<br/>replica cluster")]
    qb --> sb[("SeaweedFS<br/>connection site-b")]
  end
  pga -->|streaming, NodePort 30432| pgb
  qa -->|reconciliation, NodePort 30900| sb
```

- **Two single-node kind clusters**, `quader-dr-a` and `quader-dr-b`, each with the dev profile's dependency stack from
  [deploy/dev](../../deploy/dev) (its manifests, pins and `lib.sh`), slimmed to fit beside other work on one machine: one PostgreSQL
  instance, one replica per role, no worker pool, no backup, no test IdP.
- **The database:** site b's CloudNativePG cluster is a replica cluster streaming from site a's primary (`pg_basebackup`, then
  streaming as `streaming_replica` with site a's client certificate).
- **The blobs:** the variant of a connection at the recovery site that Quader's reconciliation fills
  ([storage.md](../../docs/spec/storage.md) R-STOR-056, Q-HA-392): site a's release lists `default` (its own SeaweedFS) and `site-b`;
  site b's release lists `site-b` alone, so that the failover waits on no store of the lost site
  ([Q-HA-561](../../docs/spec/ha-and-helm.md#q-ha-561--the-recovery-sites-release-leaves-the-lost-sites-connection-out-until-that-site-is-back)).
  The store's own bucket replication is not built here.
- **The recovery release:** installed at zero (`postRestore.hold`), with `migrations.mode: disabled` while its database is a replica
  ([Q-HA-560](../../docs/spec/ha-and-helm.md#q-ha-560--the-recovery-sites-release-runs-no-migration-job-while-its-database-is-a-replica)),
  the same encryption key Secret.
- **The DNS name** of `server.base_url` is a TCP forwarder on `localhost:18443` (`DR_PORT`), whose target the drill moves from
  site a's edge to site b's: a TTL of zero.

## How to run it again

```shell
make image                     # the worktree's image, guidedtraffic/quader:dev-<worktree>
hack/dr-drill/up.sh            # both sites, the replica cluster, the cross-site Services, both releases, the drill's token; about 6 minutes
hack/dr-drill/drill.sh         # the drill once; DR_LOAD_SECONDS (default 60) of publishing before the cut
hack/dr-drill/down.sh          # deletes both clusters by name
```

Each run writes `.dev/dr-drill/run-<time>/`: `publish.jsonl` (one line per publish: sent, answered, status), `lag-state.tsv` (what
site b's database held at the cut: per package whether its tarball had a present copy on `site-b`), `timings.json` (the cut and
the end of each failover step, in milliseconds; `kill` when the order to kill site a's node is given, `cut` when the node is gone),
`check.json` (every package acknowledged before the cut and every package site b's database holds, asked for at site b),
`npm.txt` (npm's own install of the oldest package and of one in the lag window) and `report.json`, which `drill.py report` derives:

| Field | How it is derived |
|---|---|
| `db.rpo_ms` | the oldest acknowledgement before the cut whose package site b's database lacks, as its distance to the cut (0: none lacking) |
| `bucket.rpo_ms` | the same for a package whose tarball has no present copy on `site-b` in site b's database |
| `rpo_ms` | the larger of the two: R-HA-026's max lag |
| `rto_ms` | from the kill to the first tarball site b serves through the moved name, with each step's part |
| `acceptance` | the answers of the packages acknowledged more than `rpo_ms` before the cut (all `200`), and of those in the lag window (never `404`): acknowledged at most `rpo_ms` before the cut, or held by site b's database without a copy on `site-b`, acknowledged or not |

| File | What it is |
|---|---|
| `lib.sh` | the two sites' handles on top of [deploy/dev/lib.sh](../../deploy/dev/lib.sh), the copy of a Secret between them through a pipe |
| `kind-site.yaml` | one node, the dev profile's pod range, the edge on a free loopback port |
| `site-up.sh` | one site's dependency stack |
| `values-site.yaml` | the layer over [values-dev.yaml](../../deploy/dev/values-dev.yaml) both releases share |
| `up.sh` | the topology before the disaster |
| `drill.sh` | the cut, the failover steps of R-HA-026 and the check |
| `drill.py` | the forwarder, the publish loop (the request libnpmpublish sends), the check and the report |
| `down.sh` | deletes the two clusters |
