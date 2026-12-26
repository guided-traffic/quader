# Upgrade

Upgrade with one helm upgrade: the migration Job brings the schema forward before the pods of the new version replace the old ones.

```mermaid
sequenceDiagram
  accTitle: The order of an upgrade
  accDescr: helm upgrade checks the values, then runs the migration Job with the new image. The Job checks the configuration and the database's connection budget, takes the migration lock and applies the pending migrations. Only when it succeeds does Helm update the Deployments, whose pods are replaced one at a time; the old pods keep serving until then.
  participant H as helm upgrade
  participant J as Job migrate
  participant DB as PostgreSQL
  participant D as Deployments
  H->>H: check the values against the chart's schema
  H->>J: start with the new image and configuration
  J->>DB: check config and connections, take the lock
  J->>DB: apply every pending migration in order
  J-->>H: succeeded
  H->>D: roll api, packages, worker one pod at a time
```

## Versions

The version comes from the commit messages: a fix is a patch, a feature or a breaking change a minor release while the major version is
0. The image and the chart carry the same version, and the chart installs its own version's image. Read the notes of every release
between yours and the target on the [releases page](https://github.com/guided-traffic/quader/releases); they list breaking changes apart.

## Before the first stable release

> [!WARNING]
> Quader is pre-alpha and keeps no backward compatibility until its first stable release.

- **A fresh database may be needed.** A release may change a migration your database already applied. The Job then refuses with
  `checksum mismatch`, applies nothing, and the old pods keep serving; the way forward is a new, empty database.
- **No rollback.** `helm rollback` runs no migration, and nothing guarantees an older release against the newer schema. The way back is
  the database backup you took before the upgrade, losing what was written since.
- **Old and new pods side by side are not supported**, so a request can fail during the rollout: upgrade in a maintenance window if that
  matters.
- **Anything can change**: keys, values, the API, stored formats, without an alias.

## Before you upgrade

1. Adjust your values to the release notes.
2. Back up PostgreSQL with your platform's tools, such as [CloudNativePG](https://cloudnative-pg.io/documentation/)'s backups. Quader's
   own backup restores into a new installation and is no rollback ([Backup and restore](backup-and-restore.md)).
3. Render the new chart with your values: `helm template quader quader/quader -n quader -f values.yaml --version <version> > /dev/null`.
   The keys inside `config` are checked by the Job.
4. Check `GET /api/v1/system/migrations` (needs `settings:read`): every entry of `background` should be `succeeded`, because a migration
   that removes data a background migration converts waits for it.

## Upgrade with Helm

```shell
helm upgrade quader quader/quader -n quader -f values.yaml --version <version>   # example
kubectl -n quader logs job/quader-migrate
kubectl -n quader rollout status deployment/quader-api
kubectl -n quader get pods -o custom-columns=POD:.metadata.name,IMAGE:.spec.containers[*].image   # names the version of each pod
```

If the Job fails, `helm upgrade` fails and the old pods keep serving; its log names the cause. It retries twice within 30 minutes
(`migrations.backoffLimit`, `migrations.activeDeadlineSeconds`), except after a refusal (exit status 3), which no retry can change. With
`migrations.mode: disabled` run `quader migrate up` yourself with the new image before rolling the Deployments; new pods wait unready
meanwhile.

The UI of both versions loads during the rollout: each `api` pod stores its version's UI files in the object store and serves the other
version's from there, for 7 days after its last pod stopped. While the object store is unreachable a page can load empty once; a reload
fixes it.

## How the migrations work

- Migrations are embedded in the binary, numbered, each in its own transaction, recorded with a checksum. One run at a time holds a
  PostgreSQL advisory lock; another waits up to `migrate.advisory_lock_wait`.
- A migration can need a minimum Quader version, or a finished background migration: the runner refuses it while that does not hold.
- A replica whose schema is behind its binary stays unready; one whose schema needs a newer binary exits.
- Corrections of stored data run after the upgrade as jobs on a worker, so the Job does not grow with the data. Follow them in
  **Admin area › System › System status**, tab **Jobs** ([Monitor](monitor.md#jobs)), and under `background` of `GET /api/v1/system/migrations`.

`quader migrate status` prints the same report as `GET /api/v1/system/migrations`, from the binary it runs in.

The database orders text by bytes ([Install](installation.md#the-database)), so an update of the server's C library or ICU needs no
`REINDEX`.

## After the upgrade

1. The Job's log ends with a JSON summary: `applied`, or `nothingToDo: true`.
2. `GET /api/v1/system/migrations` shows the new `binary.version`, an empty `pending`, and `background` finishing.
3. **Admin area › System › System status** shows **All roles ready** and the new version on every replica.
4. Sign in, open a repository and download a file.

The task `describe` then reads once more every file a remote repository stored though the release before could not read it:

| The new release | The file |
|---|---|
| can read it | its version's page fills, and **Copy to…** works |
| cannot read it either | is served as before and keeps its mark `<format>.unread` |

It reads the stored file, never the upstream, and starts when a worker starts and daily at 04:23 UTC.

## Bastions

A main installation and a Bastion talk only with the same version of the Bastion interface. When a release raises it, upgrade the main
installation first and the Bastions within `bastion.answers.grace_period`; until then each side treats the other as unreachable and
`QuaderBastionInterfaceMismatch` fires. **Admin area › Bastions** shows each replica's interface version.

## What is not verified yet

- An upgrade across several releases is one migration run, but no test covers it.
- The test that upgrades the newest release and rolls it back under load runs on request, not for every release.
- Rollback and mixed versions are not supported before the first stable release.
