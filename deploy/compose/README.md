# Quader with Docker Compose

Quader on one Docker host, with the smallest footprint that still runs the whole product: one Quader server for every role, one
PostgreSQL, one Valkey, one S3 store and the image scanner. The ClamAV malware scan is optional, because it alone needs about 1 GiB.
Every connection is TLS. On the first start the service `init` creates a CA of its own, the certificates and every password and key.
You fill in nothing.

This setup is **not** highly available. It is one node with one copy of each service, and the server runs the role `all`, which Quader
logs as meant for development. When a container fails, it restarts and its clients wait. For production on Kubernetes use the
[Helm chart](../../README.md#-install-with-helm).

Where Quader's screens say "Helm configuration", this setup means [quader.yaml](quader.yaml) and [quader.env](quader.env) (with the
profile `malware-scan`, [quader.malware-scan.env](quader.malware-scan.env)).

```mermaid
flowchart LR
  client["browser, npm, docker, …"] -- "https :8443" --> quader["quader<br/>serve --role all"]
  quader -- TLS --> pg[("postgres")]
  quader -- TLS --> vk[("valkey")]
  quader -- TLS --> s3[("s3 (Silo)")]
  quader -- "mTLS :8080" --> grype["vuln-scanner-grype<br/>+ -database"]
  grype -- "mTLS :8082 scan listener" --> quader
  quader -. "mTLS, profile malware-scan" .-> clam["malware-scanner-clamav + clamd<br/>malware-updater-freshclam + freshclam"]
```

## Start

You need Docker Engine 26 or later with Compose v2: each service mounts its own subdirectory of the volume `secrets`, which older engines
cannot. Only Docker Engine 28.4 with Compose 2.39 on arm64 is tested.

```shell
cd deploy/compose
docker compose up -d                                # pulls the images, ready in about 40 s once they are pulled
docker compose run --rm --no-deps -T init ca > quader-ca.crt   # the CA your clients have to trust
curl --cacert quader-ca.crt https://localhost:8443/api/v1/system/ping   # 200
```

Settings go into a file `.env` next to `compose.yaml`, or into the environment:

| Variable | Value | Means |
|---|---|---|
| `QUADER_HOSTNAME` | `localhost` # default | The host name clients use. It goes into the base URL and the server certificate, so set it before the first start. If you change it later, the next `up` issues a new certificate. |
| `QUADER_HTTPS_PORT` | `8443` # default | The one published port: the UI, the API and every package protocol. HTTPS only. |
| `QUADER_VERSION` | the release of `compose.yaml`, by its digest # default | The Quader release to run, as the image tag, `v<version>`, or as `v<version>@sha256:<digest>`. With the digest, Docker runs exactly that image, also if the tag is moved later. |
| `COMPOSE_PROFILES` | `malware-scan` # example | Turns on the malware scan ([below](#turn-on-the-malware-scan)). |

```shell
# .env  (example)
QUADER_HOSTNAME=quader.example.com
```

## First sign-in

1. Read the password of the local administrator `admin`. The command prints it and nothing else:
   `docker compose run --rm --no-deps -T init admin-password`
2. Open `https://<QUADER_HOSTNAME>:<QUADER_HTTPS_PORT>/ui/login`. Your browser trusts the page once you import `quader-ca.crt`.
3. Sign in as `admin` with that password.

No sign-in provider is configured, so `admin` is the only way in. This account locks after repeated failures, its session ends after
15 minutes idle and after one hour, and it owns no token. To let people sign in with their own accounts, add an OpenID Connect provider
to [quader.yaml](quader.yaml) (`auth.oidc.providers`, see [Sign-in and identities](../../docs/manual/administer/sign-in-and-identity.md))
and mount its client secret into the service `quader` as a file. Then give your own user the administrator role under **Admin area › Access › System roles**.

Clients need a token. Tokens of service accounts are issued with
`docker compose run --rm --no-deps -T quader admin token create --service-account <name>`, see [Install](../../docs/manual/operate/installation.md#bootstrap-and-recovery-commands).

## Turn on the malware scan

ClamAV keeps its whole signature database in memory: clamd holds about 950 MiB while idle. It runs in the profile `malware-scan`. Turn
the profile on with the variable `COMPOSE_PROFILES`, not with `--profile`: the Quader server must know about the profile, and only the
variable reaches it.

```shell
echo COMPOSE_PROFILES=malware-scan >> .env          # every later docker compose command includes it
docker compose up -d                                # recreates the server with the malware scan on, starts ClamAV
```

The first signatures arrive about a minute after the start. ClamAV's network limits how often one address may download them. Without
the profile, **Admin area › Settings › Malware scanning** says that the scan is off. Nothing is scanned, and no download waits for a
scan. A start with `--profile malware-scan` alone stops with a message before ClamAV starts, because the server would keep the scan
off.

To turn it off again, remove the line from `.env`, stop with the profile, and start without it:
`COMPOSE_PROFILES=malware-scan docker compose down && docker compose up -d`.

## Scan images with Trivy instead of Grype

The image scanning runs Grype, Quader's default tool. Its database is 218 MB to download and 3.78 GB once imported, and its import
holds about 810 MiB of memory for a minute or two (measured on 2026-12-11). Trivy is the other tool: its database is smaller (1.8 GB
unpacked) and its binary comes from Trivy's own image. One tool scans at a time. To switch a stopped stack to Trivy:

```shell
perl -pi -e 's/vuln-scanner-grype/vuln-scanner-trivy/g' quader.yaml init.sh compose.yaml
```

Then, in `quader.yaml`, add `tool: trivy` under `vulnerabilities.images.scanner`; in `compose.yaml`, set `QUADER_PROCESS_SCANNER_KIND`
of `vuln-scanner-trivy` to `trivy` and of `vuln-scanner-trivy-database` to `trivy-db`, and give the scanner Trivy's binary: a service
that copies it into a volume of its own, that volume mounted at `/opt/trivy` in `vuln-scanner-trivy`, and the volume declared.

```yaml
services:
  vuln-scanner-trivy-bin:
    image: docker.io/aquasec/trivy:0.77.0@sha256:6c905f47039ccead7e05e9c452b9a880e02d5a410d7eb6b70fa71fd9f7f54a36   # TRIVY_IMAGE of tools/versions.env
    entrypoint: ["cp", "/usr/local/bin/trivy", "/opt/trivy/trivy"]
    network_mode: none
    read_only: true
    cap_drop: [ALL]
    security_opt: [no-new-privileges:true]
    volumes:
      - vuln-scanner-trivy-bin:/opt/trivy
  vuln-scanner-trivy:
    volumes:                                   # added to the service's list
      - vuln-scanner-trivy-bin:/opt/trivy:ro
    depends_on:                                # added to the service's list
      vuln-scanner-trivy-bin: {condition: service_completed_successfully}
volumes:
  vuln-scanner-trivy-bin:
```

`docker compose up -d` then starts Trivy's scanner and loader; the next run of `vuln-sync-trivy-db` fetches Trivy's database, and every
stored image is scanned again with Trivy. The volumes of Grype's scanner (`vuln-scanner-grype-spool`, `vuln-scanner-grype-db`) are no
longer used: `docker volume rm quader_vuln-scanner-grype-spool quader_vuln-scanner-grype-db`.

## Stop, upgrade, back up

```shell
docker compose down                     # stops and removes the containers; the volumes and the data stay
docker compose up -d                    # starts again
docker compose down -v                  # removes everything, the data and the CA too
```

**Upgrade:** take the new `compose.yaml`, or set `QUADER_VERSION` to the new release, and run
`docker compose pull && docker compose up -d`. To pin the release by its digest, set `QUADER_VERSION=v<version>@sha256:<digest>`; this
prints the digest:

```shell
docker buildx imagetools inspect docker.io/guidedtraffic/quader:v<version> --format '{{.Manifest.Digest}}'
```

The service `migrate` migrates the schema before the server starts. Read the [release notes](https://github.com/guided-traffic/quader/releases) first:
before the first stable release, a release may need a change to `quader.yaml`.

**Back up:** stop the stack and save the volumes `secrets`, `postgres-data` and `s3-data` together. `secrets` holds the CA, every
password and the key ring: without it, Quader cannot decrypt the secrets it stored in the database. Valkey, the spools, the image
scanner's database and ClamAV's volumes are filled again on their own.

```shell
docker compose down
for v in secrets postgres-data s3-data; do      # quader_ is the default project name
  docker run --rm -v "quader_$v:/v:ro" -v "$PWD:/b" alpine:3.24 tar -C /v -czf "/b/$v.tgz" .
done
docker compose up -d
```

To restore, unpack the archives into the empty volumes of a stopped stack, then start it:

```shell
docker compose down -v
docker compose create                           # the empty volumes, nothing started
for v in secrets postgres-data s3-data; do
  docker run --rm -v "quader_$v:/v" -v "$PWD:/b:ro" alpine:3.24 tar -C /v -xzf "/b/$v.tgz"
done
docker compose up -d
```

For backups while Quader runs, see Quader's own [backup](../../docs/manual/operate/backup-and-restore.md), which needs a bucket of its own.
Sign them, or whoever can write to that bucket decides what a restore loads. Make a key on the host and print its public half:

```shell
head -c 64 /dev/urandom > backup-signing.key                      # exactly 64 random bytes are a key
docker compose run --rm --no-deps -T quader backup keygen --public - < backup-signing.key
sudo chown 65532 backup-signing.key && sudo chmod 0400 backup-signing.key   # the user of Quader's image
```

The printed line goes into `quader.yaml`, which every command reads. The key goes into the one container that writes the backup, never
into the server's:

```yaml
backup:
  signing:
    trusted_keys: ["quader-backup-public-key-v1:…"]
```

```shell
docker compose run --rm -v "$PWD/backup-signing.key:/run/backup-signing.key:ro" \
  -e QUADER_BACKUP_SIGNING_KEY_FILE=/run/backup-signing.key quader backup create
```

**Certificates:** they are valid for 397 days. Each `docker compose up` renews a certificate when fewer than 30 days remain. Quader
reads its new certificate within 10 seconds. PostgreSQL, Valkey and Silo read theirs only when they start, so `init` names them when it
has renewed one: `docker compose restart postgres valkey s3`.

## What runs

| Service | Image | Memory limit | What it does |
|---|---|---|---|
| `init` | alpine/openssl | | One-shot, at each start: the CA, the certificates, the passwords and keys, the owners of the volumes |
| `postgres` | postgres 18.7 | 768 MiB | TLS only, two logins: `quader` owns the schema and runs `migrate`, `quader_app` runs the containers |
| `valkey` | valkey 9.2 | 64 MiB | Standalone, TLS only, with a password |
| `s3`, `s3-setup` | Silo (MinIO fork) | 256 MiB | One bucket `quader-blobs`, and an access key for Quader that may use only that bucket |
| `migrate` | Quader | | One-shot, at each start: the schema |
| `quader` | Quader | 1.625 GiB | `serve --role all`: the UI, the API, every package protocol, the jobs |
| `vuln-scanner-grype`, `vuln-scanner-grype-database` | Quader | 2 GiB, 1.5 GiB | The image scanning with Grype, which Quader's image carries: the scanner and the loader of Grype's database |
| `malware-scanner-clamav`, `-clamd` | Quader, ClamAV | 1.5 GiB, 1.5 GiB | Profile `malware-scan`: the scanner and clamd beside it |
| `malware-updater-freshclam`, `-freshclam` | Quader, ClamAV | 256 MiB, 512 MiB | Profile `malware-scan`: freshclam and the updater that hands its signatures to Quader |

The images are pinned with tag and digest, the same pins as in [tools/versions.env](../../tools/versions.env). The containers run as
non-root users with a read-only root file system and no capabilities. Only `quader` publishes a port. `postgres` runs under Docker's init:
as the container's first process, PostgreSQL would restart when a command left behind by `docker compose exec` ends with an error.

## Footprint

Measured on 2026-12-04 with `docker stats` on Docker Desktop (arm64, 20 CPUs) with Quader 0.216.1, about ten minutes after the start,
with one npm package and one small image stored, while the image scanning still ran Trivy. Grype's scanner and loader have not been
measured in this setup; what is known of Grype is in the volumes below. CPU is the mean share of one CPU over a minute:

| Service | Idle memory | Idle CPU |
|---|---|---|
| `quader` | 96 to 137 MiB | 3 % |
| `postgres` | 156 to 530 MiB | 2 % |
| `s3` | 76 MiB | 1 % |
| `valkey` | 5 MiB | 1 % |
| `vuln-scanner-trivy` | 25 MiB | 0 % |
| `vuln-scanner-trivy-database` | 34 MiB | 0 % |
| **Without the malware scan** | **0.4 to 0.8 GiB** | **7 %** |
| `malware-scanner-clamav-clamd` | 965 MiB | 0 % |
| `malware-scanner-clamav` | 28 MiB | 0 % |
| `malware-updater-freshclam` | 25 MiB | 0 % |
| `malware-updater-freshclam-freshclam` | 9 MiB | 0 % |
| **With the malware scan** | **1.4 to 1.8 GiB** | **7 %** |

The figures for `postgres` include the database pages the kernel caches for it: 156 MiB some minutes after a restart, 530 MiB after
the first start. Of these, PostgreSQL could not give back at most 430 MiB, the reason for its limit of 768 MiB. The first start costs
more than idle, because Quader downloads the npm advisories and Trivy's database right away. During that, `quader` peaked at 334 MiB.
The one-shot services run for seconds at each start and hold nothing afterwards.

`quader`'s limit holds its caches and every job at its peak at once; idle it takes less than a tenth of it. On a host with less memory
lower `jobs.workers` in `quader.yaml` first, then the limit in both places of `compose.yaml`.

On disk, after the first start:

| Volume | Size | Holds |
|---|---|---|
| `vuln-scanner-grype-db` | 3.78 GB (Grype's import, measured on 2026-12-11 outside this setup); two while a new one is imported | Grype's database, imported; replaced when a new one arrives |
| `vuln-scanner-trivy-db` | 1.8 GB, with Trivy only | Trivy's database, unpacked |
| `postgres-data` | 0.65 GB | the metadata, mostly the advisories, and up to 256 MB of write-ahead log |
| `s3-data` | 0.17 GB, 0.27 GB with the malware scan, measured with Trivy | the artifacts, the image scanning's database as Quader downloaded it (Grype's archive 218 MB, Trivy's 143 MB) and ClamAV's signatures |
| `vuln-scanner-trivy-bin` | 0.16 GB, with Trivy only | Trivy's binary |

The images take about 1.0 GB, and 1.25 GB with ClamAV's.
