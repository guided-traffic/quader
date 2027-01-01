# Developer documentation

Status: phases 1 to 6 and the backup lane of phase 7 ([backup.md](backup.md)) are built. The repository holds the Go binary, its
configuration, the database and cache layers, the S3 blob layer on one to eight object-store connections with their encryption
([blob-store.md](blob-store.md), [stored-content-encryption.md](stored-content-encryption.md)) and the delivery by signed links
([download-links.md](download-links.md)), the system, management and ops APIs, the OIDC login and the local administrator, tokens,
permission policies and the grant index, endpoints and exposure rules, raw transfer under `/files/`, every format registered in
[all.go](../../internal/formats/all/all.go) (each format's page below says which classes are built), the Bastion, the vulnerability
and malware scanning, signatures on artifacts, download limits and usage, the audit trail, the Angular UI with the in-app manual and the
assistant, the Helm chart, the local profile on kind, the test tiers and the CI workflows. What is not built stands in the status line
of each page of [docs/spec/](../spec/README.md) and at the head of the page here that describes it.

## What to have in your head first

- **Four parts, one direction.** The [feature catalog](../features/README.md) says *what* a full-featured
  repository manager does. The [specification](../spec/README.md) says *how* Quader does it, one
  requirement at a time (`R-<AREA>-nnn`). [Coverage](../coverage/README.md) measures the gap, and
  [decisions.md](../decisions.md) records *why*.
- **Owner constraints are fixed.** Go 1.27.5, Angular 22, PostgreSQL, S3-compatible storage, Helm, OIDC
  login, own tokens, detailed permissions, GitLab CI OIDC, pull-through proxying, npm and NuGet first, and
  the high-availability and scale constraints of 2026-10-28 ([spec/README.md](../spec/README.md#owner-constraints)).
- **Invariants `INV-1` to `INV-20` bind every spec page.** A page may refine an invariant but must not
  contradict it ([spec/README.md](../spec/README.md#design-invariants)).
- **Roles, one binary** ([R-ARCH-001](../spec/architecture.md), [process.go](../../internal/config/process.go)). `api` serves the UI,
  the management API and the CI exchange and holds the sessions and login secrets; `packages` serves the package protocols and
  `/files/` with tokens only; neither claims a job or holds a lease. `worker` claims jobs, holds leases and serves only the ops
  listener. `web` is `api` and `packages` in one process and `all` every role but the Bastion, both for development and tests and
  never rendered by the chart. `bastion` is the read-only cache of phase 5b with a configuration tree of its own and
  no PostgreSQL ([bastion.md](bastion.md)). `scanner` wraps one third-party tool for the worker, chosen by `process.scanner_kind`
  (`grype`, `grype-db`, `trivy`, `trivy-db`, `clamav`, `freshclam`), and holds no secret of the database, the object store, Valkey or the key ring
  ([vulnerabilities.md](vulnerabilities.md#the-role-scanner), [malware.md](malware.md)). `backup` is a command
  of the binary, not a serving role ([backup.md](backup.md)).
- **PostgreSQL decides, Valkey accelerates.** State whose loss would corrupt data lives in PostgreSQL,
  including every mutual exclusion whose failure would corrupt data. Valkey holds shared ephemeral state and
  never the only copy of anything. Only `internal/cluster` talks to Valkey, and every key expires.
- **No state between requests** ([R-ARCH-032](../spec/architecture.md)). Consecutive requests of one client
  may land on different replicas.
- **Every repository is in one project** ([projects.md](projects.md)). Its name is the pair `<projectKey>/<repoKey>`
  (`qname.Repo`), unique as a pair; every address names both (`/api/<format>/<projectKey>/<repoKey>/…`,
  `/files/<projectKey>/<repoKey>/…`, `/api/v1/projects/<projectKey>/repositories/<repoKey>`), and a name that is stored or
  labelled (a job's target, the `repo` label of a metric) is `Repo.String()`. Users and groups reach a project's repositories
  through their role there.
- **Tools read the headings.** `### <ID> · <Title>` followed directly by a `Priority:` line is how the coverage
  generator finds catalog entries and requirements. Keep both on one line each.
- **One version per tool.** Pins live in [tools/versions.env](../../tools/versions.env) (tools and images),
  `go.mod` (Go, sqlc, oapi-codegen), `web/package-lock.json` (Angular) and `web/.nvmrc` (Node.js). `make
  versions-check` compares the installed tools with the pins.

## Pages

| Page | Content |
|---|---|
| [built-features.md](built-features.md) | What each phase built, one line per feature with the page that describes it, and what is not built yet |
| [naming-conventions.md](naming-conventions.md) | Every name and pattern the code produces: binary, listeners, URL paths, headers, cookies, token prefixes, environment variables, TLS mounts, Valkey keys, object-store and backup layouts, tables, change-log areas, metrics, chart objects, events, error codes, job kinds |
| [command-line.md](command-line.md) | Every command of the binary with its flags, and the exit codes of the backup and recovery commands |
| [api-operations.md](api-operations.md) | Every operation of the management API with its permission and what it does, held to `api/openapi.yaml` by R-API-008's test |
| [api-walkthrough.md](api-walkthrough.md) | The management API step by step with `curl`: a first session and file, the GitLab CI exchange, the advisory data, container images, Debian packages |
| [repository-documents.md](repository-documents.md) | The members of the repository document particular to the vulnerability scanning, OCI, Debian and the malware scanning |
| [architecture.md](architecture.md) | Components, layers, request path, startup and shutdown, coordination, configuration and secrets |
| [workstation.md](workstation.md) | A development machine from scratch: the tools and their pins, Docker's resources, the disk, the order of the first make targets, what `.dev/` holds and what writes it, what travels by hand, the Go build cache's trim |
| [build-and-test.md](build-and-test.md) | Build, generate, lint and test targets, the test tiers and their build tags, and the in-process harness (`testenv`: a stack, replicas through `app.New`, seeded principals and real tokens) |
| [releasing.md](releasing.md) | The CI jobs and their make targets, semantic-release and the release pipeline (Docker Hub and the Helm chart repository), the Renovate policy, the secrets and settings the pipeline needs |
| [configuration.md](configuration.md) | How `quader.yaml`, environment variables and flags combine, and how a key is added |
| [coverage.md](coverage.md) | The requirement coverage generator, its rules and its evidence record |
| [database.md](database.md) | PostgreSQL connections, pools, migrations, sqlc and the job and change tables |
| [blob-store.md](blob-store.md) | The S3 blob layer on one to eight object-store connections: keys, spool, commit, copies, download, garbage collection, the orphan sweep, the reconciliation, the scrub, the storage summary and the connections' list |
| [quota.md](quota.md) | The storage quotas of repositories and projects: where an upload is admitted, the one statement, the project quota's API, quota-watch, what never asks, the tests and what a new format adds |
| [properties.md](properties.md) | The properties of files and folders and the property sets: the model, the paths of a write (API, /files/, every format's upload), the virtual read, the rows and their bounds, the tests and what a new format adds |
| [cleanup.md](cleanup.md) | The cleanup rules: the engine, its tables, the selection and its protections, runs, the gate, marks and their execution, the formats' part, the API, the tests and how to add a condition |
| [backup.md](backup.md) | The backup lane: the on-target format, the run record and its lease, the ports, the restore fix-ups, the revocation journal, the command tree and how to add to them |
| [coordination.md](coordination.md) | Change log, signals, leases, the job queue and the replica registry |
| [valkey.md](valkey.md) | The Valkey client, Sentinel discovery, key families, degraded mode, the flight lock and the negative store |
| [observability.md](observability.md) | Logs, metrics, traces, health and the ops listener |
| [secrets.md](secrets.md) | The stored-secret key ring and the envelope of sealed columns |
| [agent.md](agent.md) | The assistant: the model endpoint's setting, a turn and its one dispatch point, the daily limits, the client of the manual's search, the stub endpoint of the tests; the panel in the browser, its actions and a form's fill hook |
| [tls.md](tls.md) | TLS material on every listener and client: loading, reloading, rotating, testing |
| [endpoints.md](endpoints.md) | Endpoints: listeners, identity, hosts, surfaces, TLS per endpoint, the chart rendering, accepted credentials, exposure rules and their ceiling, package formats on an endpoint (the exposure view, filtered documents, member names, the cache-fill policy), the endpoint rate-limit class, the endpoint API |
| [http-api.md](http-api.md) | Listeners, the middleware chain, the system API and the problem format |
| [helm-chart.md](helm-chart.md) | The chart: values, rendered objects, validation and the chart tests |
| [local-profile.md](local-profile.md) | The HA-shaped dev profile on kind, its scripts and its pins |
| [e2e.md](e2e.md) | The end-to-end suite on the dev cluster: harness, driver, k6 load, tests and open findings; the npm client matrix and its tests (E2.1 to E2.12), the counting npm test upstream and its corpus, the OIDC issuer double of the CI tests, the closing run |
| [test-cost.md](test-cost.md) | What a format costs in CI: the runner minutes of a push and of a nightly per leg and per test, split into set-up, a format's own client and behaviour repeated per format; a measurement of 2026-11-20, not kept current |
| [audit.md](audit.md) | Audit trail: registry, recorder, journal row, query, partitions, how to add an event type |
| [repositories.md](repositories.md) | The repository model: service, snapshot and unknown-key lookup, validation, patterns, deletion job, the format registry and the generic format |
| [wellknown.md](wellknown.md) | The built-in project `upstream`: the package `internal/wellknown` (names, states, the declarations from the catalog, the reconcile's plan), the reconcile of `quader migrate` and the purge, the table `upstream_repository` and the guards of migration 00086, the operations of the admin page and the refusals, `scanner-trivy`, the tests, what is built and what is not |
| [proxy.md](proxy.md) | The pull-through proxy: what a format adds to the engine; the upstream clients of remote repositories (settings applied to the outbound client, credentials, secret references, the client cache, the foreign-host check, the upstream test); the cache invalidation of remote repositories (rows, the per-replica matcher the engine asks, the invalidate and entry-list operations, the fold task); the engine (the request path, the flights, the circuit, the fill) |
| [system-state.md](system-state.md) | The banner and the read-only maintenance mode: `internal/sysstate`, the four doors that refuse a write, the declaration `x-quader-maintenance`, how to add a write path or a task |
| [virtual.md](virtual.md) | Virtual repositories: members, deploy target and pin rules as rows, namespace claims and their API, the routing (`Route`, `AutoClaim`, `ExposureSet`), the detach of a deleted member; the virtual engine (`Plan`, tiers, the merged-metadata cache, the shadowing check, the explanation API) and the seam to bind the proxy engine to |
| [packages.md](packages.md) | The package screens' API: the read model across repositories (`internal/packages/view`), the visibility filter (`authz.ReadScoper`) and the statements that count with it, the format's `ViewAdapter`, the README renderer (`internal/packages/readme`), the client setup snippets and the tests that pin them (R-API-029, R-API-030, R-UI-008, Q-API-164 to Q-API-168) |
| [search.md](search.md) | The searches of names: the ladder of `textfold.Match`, pg_trgm and the edit distance, the file search (`GET /api/v1/search/items`, its statements, its read rule and cursor), the package searches on trigrams, and the measurement at 1,000,000 files (R-API-028, R-API-062, R-API-064) |
| [npm.md](npm.md) | The npm format: the route table, classification, error shape, publish, the data port and the leaf libraries `name`, `semver`, `manifest`, `tarball`, `publish` (R-NPM-001 to R-NPM-008, R-NPM-041, R-NPM-043, R-NPM-044, R-ARCH-028); the package documents with their validators and rendition cache, tarballs and the serve-time check, dist-tags, unpublish and the removal hooks, whoami and ping (R-NPM-009 to R-NPM-017, R-NPM-019, R-NPM-047); the remote and virtual classes are in its sections; `npm deprecate` (R-NPM-018) |
| [ansible.md](ansible.md) | The Ansible Galaxy format of F0 (R-ANS-001 to R-ANS-032, ADR-191): the routes, the files, the leaf packages, the schema, the scheme `Token` of the authentication stage, the data port, and what is built and what is not |
| [ansible-remote.md](ansible-remote.md) | The remote class of the Ansible Galaxy format (R-ANS-016 to R-ANS-021): roles, the mirror, the hub exchange, the counting stub every test of the format uses as its upstream |
| [ansible-virtual.md](ansible-virtual.md) | The virtual class of the Ansible Galaxy format (R-ANS-022 to R-ANS-024): the merge leaf, the adapter, the documents of a member, publish through the deploy target, role ids by member, the conflict counter |
| [clamav.md](clamav.md) | The format of ClamAV's definitions (R-CLAMAV-001 to R-CLAMAV-009, ADR-225): system only, the layout and its metadata, the endpoint a stock freshclam asks, the answers without 403 and 429, the data port and the interface of the database task, the switch of the clients |
| [terraform.md](terraform.md) | The Terraform format (formats/terraform.md), local, remote and virtual classes: the publish of an archive and of a provider release, the signing key, discovery on a bound host, the module and provider registry protocols with the download grant, the tombstones, the data port, the key rotation with the job `terraform-resign` and the job `terraform-reindex`; a remote's providers and modules, the virtual repository, a module's README and views |
| [helm.md](helm.md) | The Helm format (formats/helm.md), local, remote and virtual classes: a remote's read of its upstream's index, the virtual's merge, the screens; ChartMuseum's upload and its checks, a version once and its tombstone, the tables `helm_versions` and `helm_index_revisions` and their data port, the leaves of chart names, Helm's versions and constraints, the `Chart.yaml` read as Helm reads YAML, the index's model and its streaming writer, the tests |
| [go.md](go.md) | The Go format (formats/go.md), local, remote and virtual classes: the remote with the checksum database, the virtual, the view, setup and screens; the publish by `PUT` and `/files/`, a version once by its hashes, the table `gomod_versions` and its data port, the documents rendered from the rows; the leaves of module paths, versions, the go.mod and the module zip with its `h1:` hash, what is golang.org/x/mod's and what is Quader's, the tests |
| [rpm.md](rpm.md) | The RPM format (formats/rpm.md), local, remote and virtual classes: the signed metadata of every root and its build, the remote and the presets' keys, the virtual's merged metadata, setup and screens, endpoint exposure, package signatures; the upload by `PUT` under rpm's file name, a `<NEVRA>` once per root, the tables `rpm_packages` and `rpm_roots` with their triggers and the data port, delete and restore, the key files; the leaves that read a package as rpm reads it, order versions as rpmvercmp, write the repository's metadata as createrepo_c writes it as zstd frames per package, and read and merge an upstream's metadata within bounds; the fixtures and their rebuild, the tests |
| [ollama.md](ollama.md) | The Ollama format (formats/ollama.md), local, remote and virtual classes: the layout, the push of blobs on both of the client's paths and of manifests and lists, a pull through a remote and on the bound host, a virtual repository, the commit and removal hooks over the format's two tables, the data port, the tests |
| [pypi.md](pypi.md) | The PyPI format (formats/pypi.md), local, remote and virtual classes: the upload and its checks, the files and a wheel's core metadata, the table `pypi_files` and its data port, the leaves of project names, PEP 440's versions and the distribution files, the tests |
| [ansible-docs.md](ansible-docs.md) | The documentation of Ansible Galaxy collections (R-ANS-033 to R-ANS-046): the neutral form, the port group, the generator and the `Markup` capability, the wiki seam, the route, the operations, and what is built and what is not |
| [deb.md](deb.md) | The Debian (APT) format of T-17 (R-DEB-001 to R-DEB-035, ADR-170 to ADR-172), in the order of a request: the routes, the files, the schema, the upload and the coordinates of the local class, the index builder and the publication port, the signing keys and the OpenPGP leaf package, the reads, the remote class and its jobs, the mirror, the virtual class, the restore, the screens and the setup, the tests, the counting stub archive, and what is not built |
| [repokeys.md](repokeys.md) | The signing keys of every format that declares them (R-REPO-080, R-API-089, R-UI-290, ADR-692): the custody, its kinds and rotation models, the table, the creation hook, the replay and the re-seal walk, the panel, how to give a format keys |
| [index-builds.md](index-builds.md) | The index builds every format shares (R-REPO-081, R-API-090, R-UI-291): the leaf `indexbuild` (time and retention rules, outcomes, the `waitFor` parser), the state route `…/index` and its services per format, the metrics `quader_index_*`, the panel, how to give a format an index state |
| [oci.md](oci.md) | The OCI (Docker) registry (R-OCI-001 to R-OCI-035): the registry root below `/v2/` and its one match, the token service and registry tokens, manifests and the push path, blob uploads over the upload sessions and the mount, removal, the sweep and the replay, the remote class, the mirror and the virtual class, the configuration keys, the tests, the protocol tests and the conformance suite, and the counting stub registry |
| [nuget.md](nuget.md) | The NuGet format, local, remote and virtual classes: the route table, the write side, symbol packages, rendered documents, a customer endpoint, search, signatures, the v2 feed and its OData leaf; the rule libraries (`id`, `version`, `nupkg`, `nuspec`), the golden vectors and their regeneration, fuzzing, the counting test upstream and the contract additions the format uses |
| [apk.md](apk.md) | The apk format (formats/alpine.md), local, remote and virtual classes: the upload by `PUT` and through `/files/`, a version once per directory, one version across directories, the table `apk_packages` and its data port, delete and restore, the indexes and the key, the remote with OpenWrt's tree, the virtual, the setup and screens; the leaves: the readers and writers of v2 and v3 packages and indexes, the version order, the fixtures and the scripts that made them, the fuzz targets, the tests |
| [cargo.md](cargo.md) | The Cargo format (formats/cargo.md), local, remote and virtual classes, the setup, guide and screens: the publish of Cargo's web API, a version once and the name's spelling, the index file read from rows with `ETag` and `304`, `config.json`, yank and unyank, search, owners and `/me`, errors in Cargo's form, the table `cargo_versions`; the leaves `names`, `semver`, `index`, `crate`; the tests |
| [composer.md](composer.md) | The Composer format (formats/composer.md), local, remote and virtual classes: the remote's documents, rewrite and archives, the virtual's merge; the upload by `PUT` and through `/files/`, a version once and `1.2.0` against `v1.2.0`, `packages.json`, a package's two metadata documents rendered from rows (minified, gzip, the date rule, `304`), the archives, `abandoned`, the delete, restore, copy and move with the tombstone, the tables `composer_versions` and `composer_abandoned` and their data port, the tests |
| [conda.md](conda.md) | The Conda format (formats/conda.md), local, remote and virtual classes, the built classic index and the screens: the upload by `PUT` and through `/files/`, a file once per path, the record and the name's shard written at the commit, the shard index and `repodata.json` rendered per revision and filtered by the caller, delete and restore, the tables `conda_records`, `conda_shards`, `conda_index_revisions`; the leaves `condapkg`, `version`, `repodata`; the tests |
| [rubygems.md](rubygems.md) | The RubyGems format (formats/rubygems.md), local, remote and virtual classes: the remote's `versions` refreshed by its tail and each `.gem` checked against its info line, the virtual's built index; the push raw and as `gem push --attestation`'s form, the deploy through `/files/`, a file once, the tombstone and the name's spelling, `versions`, `info`, `names`, the specs files and the `.rz` rendered from rows, yank and unyank, signin and owners, errors as one line, delete, restore, copy and move with the tombstone, the signatures `gem-x509` and the push's bundles, the tables `rubygems_gems` and `rubygems_files`; the leaves `names`, `gemver`, `gemfile`, `marshal`, `index`; the tests |
| [pub.md](pub.md) | The pub format (formats/pub.md), local, remote and virtual classes: `dart pub publish`'s three requests, a version once and the name's spelling, the listing rendered from rows with `ETag` and `304`, a version's document, the archive with its client digest, errors as pub's JSON, the upload's XML and the challenge, the tables `pub_packages` and `pub_versions`; the remote's listing read, rewritten and served with its held versions, each archive fetched once from the address its listing names and checked against `archive_sha256`, the preset, the search and the mirror; the virtual's merge by version and its deploy target; the advisories, the view data and the exposure; the client setup, **Upload package** and the package's pages; the tests |
| [conan.md](conan.md) | The Conan format (formats/conan.md), classes `local`, `remote` and `virtual`: the ping, the login that hands the token back, the upload file by file, the pending revision and its completion by the manifest with every check, a complete revision that never changes, the JSON answers from rows with `ETag` and `304`, the recipe search with its pattern and bounds, the downloads, a removal that takes a revision whole, its restore, copy and move, a signing plugin's mark, errors as one line, the tables `conan_revisions` and `conan_files` and their data port, the readers and rule leaves; the remote's answers read, rendered anew and joined with what is held, each file fetched after its manifest and checked against its revision, the search passed through, a copy into a local repository that fetches what is missing; the virtual's merged answers, its search over the members and its writes at the deploy target; the client setup with its guide, the version's tab **Revisions**; a run of the client against ConanCenter; the tests |
| [cran.md](cran.md) | The CRAN format (formats/cran.md), classes `local`, `remote` and `virtual`: R's DCF read as R 4.6.2 reads it and written only as it reads back, names, versions and dependencies after `package_version`, R's answers as a table, R's serialization of `PACKAGES.rds` and `archive.rds` with a strict reader, a package file read in a stream with its sums held; the upload by `PUT` and from the screen at the path R reads, held to the DESCRIPTION, `Built`, one spelling per name and the once-rule; delete, restore, copy and move; R 4.6's package signature; the remote's documents, files and catalogue; the virtual's merge per name; the tables; the tests |
| [hex.md](hex.md) | The Hex format (formats/hex.md), classes `local`, `remote` and `virtual`: the leaves of the term formats (`etf`, `erlterm`), the registry's leaf with one RSA key, hex.pm's root keys, key lists and freshness header, the names, versions and requirements (`hexver`), the package tarball; the publish as Mix sends it, the deploy by path, the registry rendered from `hex_releases` per caller and signed with the repository's key, documentation, retirement and the platform's yank, revert, the package's information, copies; the remote's checks of its upstream, its rows and its tarballs, its connection test, search and mirror; the virtual's choice of a member per release and its writes; the advisories, the view data, dependencies, release lines and exposure; the fixtures and the tests, the e2e set with Mix and rebar3 |
| [vsx.md](vsx.md) | The VS Code extension format (formats/vsx.md), classes `local`, `remote` and `virtual`: the rule leaves (extension IDs as Open VSX takes them and their fold, the gallery's UUIDs, SemVer 2.0, the target platforms, the gallery query's parser and its bounds), the readers of a `.vsix` and its `.sigzip`, every route declared with its refusals, the remote's documents, pages of versions and fills with the identity, the `.sha256` and the signature checked; the local's publish, removal, restore, copy, answers and search; the virtual's merge, search and control manifest; the readme by the wiki level; the screens and the setup of the three classes with the upload; the tables and the counting stub; the tests |
| [maven.md](maven.md) | The Maven format (formats/maven.md), local, remote and virtual classes, the view, the sweep of snapshot builds, exposure, setup and screens: the deploy of one `PUT` per file and through `/files/`, a file once, checksum files before and after their file, the documents computed at each read and the base-version name, removal and its tombstones, the `.asc` signatures, the tables `maven_files` and `maven_builds` and their data port; the leaves of the layout's paths, Maven Resolver's versions and ranges, the POM, the computed `maven-metadata.xml`, the archetype catalogue and a JAR's plugin prefix and class-file version, what is Maven's and what is Quader's, the tests |
| [huggingface.md](huggingface.md) | The Hugging Face format (formats/huggingface.md), local, remote and virtual classes: models and datasets, the Hub's API and its paths, a commit's files, the remote's revisions and the screens |
| [login.md](login.md) | The OIDC login, the server-side session, CSRF, logout and the local administrator: files, flows, seams to the identity, api and audit areas, configuration, tests |
| [identity.md](identity.md) | Principals, groups, service accounts, tokens, the authentication stage, caches and revocation propagation, the failed-credential throttle |
| [authorization.md](authorization.md) | Permission policies, roles, the evaluation, the compiled grant index and its invalidation, epochs and `Quader-Authz-Min-Epoch`, how an operation declares its permission, the populate check and `MemberUsable`, package ownership |
| [projects.md](projects.md) | Projects, members and roles: the role in the decision path, the two selector contexts, the stored names of a project's policies, the project service (members, the move of a repository), error codes, audit events, the schema and the tests |
| [bastion.md](bastion.md) | The Bastion (phase 5b): the contracts of the eight work packages: package tree, the seams and who implements each, the interface guard, the request flows (hit, check, miss, write probe), the schema and configuration it added, how to run the role locally; status: built |
| [ci-federation.md](ci-federation.md) | CI OIDC federation: the contracts laid for beta phase 5 (schema, the `internal/ci` packages and interfaces, the token and evaluation seam, the gate, API, configuration, events, tasks), the project tier, the work packages W1 to W7 and their files; status: built |
| [usage-and-limits.md](usage-and-limits.md) | Download limits and usage (W-26, built): what runs where, the request path with its hook points, the package layout, and the three work packages (technical tokens, accounting and enforcement, the screens) with the files, migrations and identifiers each owns |
| [download-statements.md](download-statements.md) | The statements of a download: the budget of R-ARCH-027 per route, measured; `GetLiveItem` reading the rows of the serve check and the cache entry; how a format adds its rows |
| [vulnerabilities.md](vulnerabilities.md) | Vulnerability scanning (phase 6, M4b): the contracts of the work packages and a section per package A to G (the packages and layers, the ports `States`, `Evaluator` and `Advisories`, the download policy and verdict, the format contract's optional vulnerability adapter, the schema, the API operations, configuration, coordination, audit, metrics and errors), the work packages S and A to H with the files each owns, the contract files; status: built and integrated |
| [signatures.md](signatures.md) | Signatures on artifacts (built in four packages): the four packages, the contract's declaration and detector, kit check 18, the store of 00092 and its API, the commit and fill hooks, what each format's detector hands over |
| [malware.md](malware.md) | Malware scanning (built): the four packages and what each owns, the tables of 00088, the store interface `malware.Store` the packages build on, the change and signal areas and the job's name, the operations under `/api/v1/malware/` and the member `malware` of a file, the screens and their files, the configuration keys, backups and the journal's replay, the tests |
| [status-badges.md](status-badges.md) | Status badges (package 1 built): the renderer and its generated drawing, where the outlines come from and their licences, the store, the address, the job, how to add a state, the tests |
| [download-links.md](download-links.md) | Delivery by signed links of the object store (built, all three packages): the three packages and what each owns, where each step of the decision is answered, the files of package 2, the tests and their measured cost |
| [bastion-package-shapes.md](bastion-package-shapes.md) | Read shapes per package at a Bastion (built, all four packages): what to have in your head first, the four packages and what each owns, their order, the tests and their cost, the measurement to run once, what was not verified |
| [bastion-handover.md](bastion-handover.md) | The handover per blob to a Bastion (built, all five packages; what each left is named there): the five packages and what each owns, the order against the packages of the signed links, several connections and the encryption, where each step of the serve point's decision is answered, the tests and their cost |
| [bastion-limits.md](bastion-limits.md) | A Bastion's limits, its configuration from the main installation, the throughput and a Bastion that names nothing of the main installation (W-34; built, every package): what to have in your head first, the packages E4 to E17 in their waves, what each builds and follows, its identifiers, what a builder of E7 and E8 reads first, the tests and their cost |
| [stored-content-encryption.md](stored-content-encryption.md) | Encryption of stored content per connection (built, all seven packages): the seven packages, what each owns and after which package of stage 1 it starts, the format's files and names, the vectors and their independent check, the fuzz job, the tests and their cost |
| [mirror.md](mirror.md) | The mirror mode of remote repositories (phase 6b): the contract wave, the four work packages A to D with the directories each owns, the engine (work package C2: its files, how a pass runs and ends, what the status reads, the seams of its tests), the tests each package writes, the rules every package keeps; status: built |
| [upstream-downloads.md](upstream-downloads.md) | The downloads from the upstreams of remote repositories (T-26; the backend, the API and the top bar's panel built): the one hook in the engine, the tracker and its speed window, the publisher and its sweep, the two tables, the wiring per role, the tests and what they cost |
| [remote-curation.md](remote-curation.md) | Curating a remote repository (built, all eight packages): the delivery rules, the upstream catalogue, downloads ahead of a client and the queue, requests and examination, the tabs; the eight packages (contracts first, then rules, catalogue and queue side by side), the files each owns, the contracts between them, the tests and what they cost, what is rendered |
| [import.md](import.md) | The import tooling (R-IMP-001 to R-IMP-009): `quader admin import` as a client of the source and of the target's publish protocol, the `importer.Format` seam, the runner, the state file, the report, how to add a format, the tests |
| [files.md](files.md) | Raw transfer under `/files/`: the generic layer over the item store, deploy, download with Range, folders, the items API, deletes, activity and download statistics |
| [items.md](items.md) | The item store: the one commit and its order, the storage hooks, spool, read, listing rows, subtree delete and the `items-delete` job |
| [format-capabilities.md](format-capabilities.md) | Generated: one row per registered format and one column per capability (classes, presets, the upstream's lookup and search, mirror, shadowing, copy, deprecation and yank, version line, dependency ranges, uploads, exposure, signatures, advisories), with the reasons the code gives for what a format lacks |
| [formats.md](formats.md) | The format contract: `formats.Format`, the registry and its start-up checks, the `Host`, the storage hooks, the dispatcher for `/api/<format>/<repoKey>/`, content headers and error shapes, the wiring, how to add a format |
| [m1-contracts.md](m1-contracts.md) | The M1 package map, shared Go contracts, marked sections in shared files, error codes, Valkey and audit names, API path prefixes per work package |
| [web-ui.md](web-ui.md) | The Angular workspace, the local UI development profile with hot reload, the renders of every screen (`make ui-renders`), the embedded build, the budget and the UI tests |
| [design-language.md](design-language.md) | The look of the UI: the themes Cold and Warm (colours only, the forms shared), the measured colours of both schemes, what was adjusted for WCAG AA, where the values live and how to change one |
| [ui-style-guide.md](ui-style-guide.md) | How to build and style a screen: page anatomy, lists, settings pages, forms, buttons, text, and the checklist before a commit |
| [terraform-provider.md](terraform-provider.md) | The Terraform provider `quader` (built): what runs where, the one door every request passes, the files, the generated repository members, how to add a resource, the area `tfprovider` and the pinned Terraform and OpenTofu |
| [manual.md](manual.md) | The documentation site under `/docs/`: the pipeline, the page, how to write and add a page, the tests |
| [docs-search.md](docs-search.md) | The docs search over the manual (AG-3 to AG-5 built): the binary `quader-docs-search`, the index the release builds, the pinned model, the fused ranking, the public MCP endpoint and its limits, the two images, the commands, the cost, the seams left for the chart |

## Core flows

One fact per line; each links to the page that explains it.

- **Start-up:** `quader serve` loads the configuration, builds the components of its role and waits for the
  PostgreSQL schema check, then becomes ready ([architecture.md](architecture.md)).
- **Configuration:** defaults, then the file, then the environment, then flags; strict validation; the
  effective view is printed by `quader admin config validate` ([configuration.md](configuration.md)).
- **Requests:** the middleware chain assigns `X-Request-Id`, applies the client address and the body limits,
  then the handler; every error is written as `application/problem+json` ([http-api.md](http-api.md)).
- **Migrations:** `quader migrate up` holds the migration advisory lock and applies each step in its own
  transaction; a replica waits, not ready, until the schema is current ([database.md](database.md)).
- **Cross-replica change:** every replica polls the change log; a Valkey message only evicts early
  ([coordination.md](coordination.md)).
- **Singleton work:** a worker takes a session-level advisory lease on its lease pool and fences its writes
  to that session ([coordination.md](coordination.md)).
- **Jobs:** a worker claims rows with `FOR NO KEY UPDATE SKIP LOCKED`, extends its lease with a heartbeat, and settles
  the attempt with the worker and attempt as owner ([coordination.md](coordination.md)).
- **Valkey:** keys come from registered families with a mandatory expiry; the client follows the primary that
  Sentinel reports ([valkey.md](valkey.md)).
- **Blobs:** content-addressed keys under `<prefix>/sha256/…` on every object-store connection, a row per copy; each connection's S3 client sits behind an outbound factory and a circuit breaker of its own
  ([blob-store.md](blob-store.md)).
- **Health:** readiness checks, watched loops and the liveness watchdog ([observability.md](observability.md)).
- **Login:** `GET /auth/oidc/{providerId}/start` writes nothing; it sets `__Host-qdr_oidc_binding` and the flow's sealed
  cookie (Q-AUTH-611); the callback opens that cookie, checks the binding, exchanges the code with PKCE, verifies the ID token, provisions the principal and creates the
  session in a second transaction ([login.md](login.md), Q-AUTH-32).
- **Local administrator login:** `POST /auth/local/login` reserves an attempt before it verifies the password, and refuses while
  the lockout applies or the replica holds a replaced password ([login.md](login.md), Q-AUTH-171 and Q-AUTH-610); with a security key
  declared, the assertion of `POST /auth/local/challenge`'s challenge is checked first, and a refused one is not counted (R-AUTH-048).
- **Token request:** a `Bearer` value `qdr_pat_…` or `qdr_sat_…` is hashed and looked up; the auth caches answer
  while the change log is fresh; the scope is intersected with the subject's permissions ([identity.md](identity.md)).
- **Decision:** the subject (who, and the endpoint the listener accepted the request on, which fixes the exposure ceiling)
  and the action go to `authz`, which denies by default; the request takes the grant index once and asks every question
  of it; the index is per replica and a request may name the epoch it must see with `Quader-Authz-Min-Epoch`
  ([authorization.md](authorization.md)).
- **Format request:** `/api/<format>/<projectKey>/<repoKey>/…` reaches the dispatcher, which splits the path with `qname.ParseAddress`
  and cleans it, asks the format's `Match`, takes the request's index, runs the coarse check, resolves the repository by its project and
  key and calls the route through `formats.ServeRoute`; the handler works through `Host`; every error, the chain's refusals included, is rendered by the format ([formats.md](formats.md)).
- **Raw upload:** `PUT /files/{projectKey}/{repoKey}/{path}` is decided before the body is read; the body is spooled and digested, the write
  is decided again on a new index, then `items.Store.Commit` writes the item, the committer's rows, the format's hook and the
  audit row in one transaction ([files.md](files.md), [items.md](items.md)).

## Repository layout

```text
quader/
├── Makefile                  # the task runner: build, generate, lint, scans, test, web, chart, image, dev profile, integration, Silo
├── go.mod                    # go 1.27.5; sqlc and oapi-codegen as tool directives
├── tools/versions.env        # pins of every tool and image that is not a Go module or an npm package
├── tools/github-download.sh  # downloads a GitHub release asset, with the job's token when there is one (Q-ARCH-356)
├── tools/neighbours/         # a nightly leg's record of the jobs of Test and Release that ran beside it on the shared runners (Q-ARCH-1062)
├── tools/model-spdx/         # the docs search's embedding model as an SPDX document, written in the image build for the image's SBOM (R-AGENT-017)
├── tools/sbom-generator/     # the BuildKit SBOM generator that runs the pinned syft (registry.sh serves it during the release build), check-pins.sh for make versions-check, package.sh: an image's SBOM names a package URL (and only its CPE), model-refs.sh: the docs search model's package URL and CPE
├── Containerfile             # the release images: web build, cross-compiled Go builds, distroless final stage (quader), targets docs and bastion
├── package.json              # release tooling only (semantic-release); its lockfile is package-lock.json, web/ has its own
├── .releaserc.json           # semantic-release: conventional commits, releases from main
├── .shellcheckrc             # shellcheck follows the files a script sources, where its `# shellcheck source=` directive names them
├── renovate.json             # Renovate: the Go, npm, GitHub Actions, Docker and tools/versions.env managers
├── cmd/quader/                # main.go (dispatch), serve.go, migrate.go, admin.go (dispatch), admin_login.go and admin_identity.go
│                             # (the recovery and bootstrap commands of R-AUTH-015)
├── cmd/quader-bastion/       # the Bastion's own binary, the image guidedtraffic/quader-bastion: --config, --log-level, --version, no subcommand (R-BAS-001, Q-BAS-22)
├── cmd/quader-docs/          # the public documentation site's binary (R-ARCH-039)
├── cmd/quader-docs-search/   # the docs search: index (the release's index build) and serve, the public MCP endpoint (docs-search.md)
├── cmd/terraform-provider-quader/  # the Terraform provider's binary: providerserver over internal/tfprovider (terraform-provider.md)
├── api/openapi.yaml          # OpenAPI 3.1 source of truth; go generate copies it into internal/api/v1
├── internal/
│   ├── app/                  # composition root: components per role, start and stop order
│   ├── api/edge/             # request-to-domain conversions every entry point shares: SubjectFrom (with the endpoint), Access (the request's index)
│   ├── api/dispatch/         # the format dispatcher: /api/<format>/<projectKey>/<repoKey>/…, the error shape of a format prefix, and the one match below /v2/ (registry_target.go)
│   ├── api/registry/         # the OCI registry root: the enforcement point of registry tokens, the token service /v2/_token, the version check, the catalog (oci.md)
│   ├── api/login/            # the browser login routes under /auth/ (edge of internal/auth/oidc): cookies, redirects, the error page
│   ├── api/rawfiles/         # the /files/ handler (edge of internal/files)
│   ├── api/v1/               # management API handlers and the conventions (paging, ETag, merge patch, idempotency, CORS,
│   │                         # rate limits); gen/ is generated (oapi-codegen); apitest/ validates responses against the document
│   ├── archtest/             # layer, import, state and source rules, tested on fixtures in testdata/; the closures of the two
│   │                         # internet-facing binaries (bastion.go, docsite.go) and the reverse rule that keeps cmd/quader free of the Bastion
│   ├── audit/                # event registry (journal flag), recorder (transactional and async), store and query
│   ├── auth/                 # the authentication stage and the failed-credential throttle; principal/ (users, groups,
│   │                         # service accounts, provisioner), token/ (format, store, lifetime, revocation), scope/ (the scope value type, a leaf),
│   │                         # session/ (UI sessions, CSRF, the session cache), oidc/ (providers, login flow, callback, break-glass),
│   │                         # jws/ (compact JWS and JWK sets, a leaf the login and the CI validation share)
│   ├── authz/                # decision point: engine, compiled grant index, epochs, policy and role service, decision audit
│   ├── bastion/              # the Bastion's own code (R-BAS-001, bastion.md): iface (the wire contract), forwardable (what a Bastion forwards), cataloguebounds (the catalogue's figures), answers, metrics, mainclient, cache, shared, guard, downloads, engine, server; the binary cmd/quader-bastion and these packages import no subsystem of the main installation (archtest: rooted at the binary, transitive, with the listed exceptions of its dependency closure, and a ban of third-party libraries)
│   ├── bastionmain/          # the main installation's side of the Bastion: the seams of the work packages (recognition, token authenticator, read-shape resolver, route observer, chain stages); servedknown/ (whether a Bastion's downloads are known to a sweep)
│   ├── backup/               # quader backup: contracts, run record, lease; format/ target/ fixup/ tables/ (backup.md)
│   ├── journal/              # the revocation journal: object, ports, replay handlers (backup.md)
│   ├── blob/                 # store, spool, digests, commit, download, GC; object/ the object-store port; s3/ is the S3 client,
│   │                         # s3/s3target/ the backup target and the restore's blob sink over it; blobtest/ fixtures
│   ├── buildinfo/            # version, commit and build date from -ldflags
│   ├── cache/                # bounded in-process caches with change-area invalidation
│   ├── ci/                   # CI OIDC federation (contracts laid, ci-federation.md): types, service interfaces, stubs, metrics; reason/, claims/ (claim engine, built) and subject/ (subject-token validation, built) are pure leaves
│   ├── cluster/              # change log, signals, leases, lock categories, replica registry, watchdog loops; kv/ the only
│   │                         # Valkey client: key registry (valkey_keys.go), FlightLock, the cluster limiter, the Bastion's state
│   ├── config/               # struct tree with defaults, loader, validation, schema.json (generated)
│   ├── downloadlinks/        # the delivery by signed links of the object store: the switch's store and snapshot, the host rule, each
│   │                         # connection's state and link check, the signing of one link (download-links.md)
│   ├── errs/                 # error kinds, the code registry (codes.go), problem rendering
│   ├── httpserver/           # listeners, routes, middleware chain, client address, ops endpoints; content/ the content-header wrapper;
│   │                         # caller/ the request's principal, its context and the authentication stage (stage 6)
│   ├── flushslot/            # the turn of a write-only buffer's flushes: one writes at a time, another waits (a leaf, R-ARCH-032)
│   ├── formathost/           # the Host of the format contract, the hook and seam adapters, the data-port bindings
│   ├── packages/             # the generic package rows: store and writer (rev_seq raised once per package per transaction); view/ the read model
│   ├── jobs/                 # job kinds, tasks, the queue, workers, scheduler, reaper
│   ├── meta/                 # transactions and the revision-column registry
│   ├── meta/postgres/        # pools, connect, retry, migrations/ (embedded), queries/ (sqlc input), q/ (sqlc output),
│   │                         # listq/ (dynamic queries with bound values)
│   ├── observability/        # logs, metrics, tracing and OTLP export, health checks
│   ├── outbound/             # the one HTTP client factory and the egress address policy
│   ├── project/              # projects: create with the first Owners, the members, the move of a repository
│   ├── qname/                # the name of a repository (project and key) and of a project's objects, the one parser of the protocol and
│   │                         # raw-file paths (ParseAddress), the selector grammar (ParseSelector); standard library only, a leaf
│   ├── releasecheck/         # the task release-check: the newest released version from the public chart repository (R-OPS-1080)
│   ├── repository/           # repository model: service, snapshot reader, validation, patterns, deletion job
│   ├── files/                # the generic layer: decides on the request's index, resolves, admits; over items/
│   ├── items/                # the item store: spool, the one commit, stat, open, listing, subtree delete, statistics; no authz
│   ├── formats/              # format contract and registry; one directory per format (<id>/, generic/ the raw files); all/ registers
│   │                         # every format; shared leaves catalog/ (the facts of every format), untrusted/ (limits of untrusted
│   │                         # content), versionkey/, indexbuild/, indexhold/ (the 503 of an index withheld after a
│   │                         # restore), docstamp/ (one Last-Modified per document for every replica), searchguard/ (a
│   │                         # search text read word by word), formattest/ (the kit)
│   ├── formatdata/           # the data port of each format with side tables (<id>/, no generic/), sqlc-backed tables and the
│   │                         # format's jobs such as oci-sweep; indexjob/ the shared frame of index builds,
│   │                         # layersweep/ of the sweeps of layers no manifest names (OCI, Ollama), docstamp/ the
│   │                         # table of the dates of documents made at the request (apk, Composer)
│   ├── uploads/              # the upload-session service of multi-request blob uploads (R-STOR-011): sessions, parts, tails, finalize
│   ├── secrets/              # key ring and sealed-column registry
│   ├── agent/                # the assistant's server half (agent.md): the setting, the turn's loop on openai-go, the limits, the docs client; tools/ the registry (a leaf)
│   ├── scanreport/           # a scanner replica's report of itself: route, body, bounds, the sending loop (a leaf, R-OPS-048)
│   ├── statusbadge/          # the status badges' pictures (a leaf) and their store/ (status-badges.md)
│   ├── support/              # the support bundles (R-OPS-027): store, redaction by value, the parts, the replica's collector, job, download (observability.md)
│   ├── vuln/                 # vulnerability scanning (contracts laid, vulnerabilities.md): the domain vocabulary and ports; advisory/, match/, osv/, metrics/ are leaves; store/, sync/, evaluate/, triage/, report/ are the work packages'
│   ├── fills/                # the downloads from upstreams (upstream-downloads.md): tracker, speed window, publisher with its sweep, store
│   ├── mirror/               # the mirror mode of remote repositories (mirror.md): the engine (dispatch, pass, fence, window, bounds, store, metrics) beside the names of its job kinds and queue; discover/ is the leaf contract a format's remote adapter implements; quota/ is what is left of an upstream's limit
│   ├── tfprovider/           # the Terraform provider: resources, the one door of every request (api.go), the shared rules; gen/ is
│   │                         # generated from api/openapi.yaml for the operations it calls, blockgen/ writes the repository's members; imports no server package (terraform-provider.md)
│   ├── importer/             # the import tooling (import.md): the runner, the clients of the source and of the target, the state file, the npm and NuGet formats of the importer
│   ├── tools/coverage/       # the requirement coverage generator (docs/coverage)
│   ├── tools/ciworkflows/    # tests of .github: no bare apt-get, step timeouts of the gating jobs, apt-install.sh against stubs, every integration package in one shard, the cluster state by one script
│   ├── tools/e2eevidence/    # tests of the stall recorder's cgroup readers (deploy/dev/e2e-evidence.sh) against fabricated cgroup trees of both runner classes
│   ├── tools/devprofile/     # tests of deploy/dev/upstream-accounts.sh with bash -x and made-up values: the files, the kubectl calls, no value in a trace; the logins of the dev object store (s3.yaml)
│   └── webui/                # go:embed of the Angular build; dist/index.html is the committed placeholder
├── web/                      # Angular workspace: angular.json, src/, scripts/ (build-embed, check-budget), .nvmrc
├── deploy/
│   ├── helm/quader/           # the chart: templates/, values.yaml, values.schema.json, ci/ value sets
│   ├── compose/              # the minimal Docker Compose setup: one of everything on one host, the init that writes the CA and the secrets (README.md)
│   └── dev/                  # the local profile: kind, HAProxy Ingress, cert-manager, CloudNativePG, valkey-operator, internal-secrets-operator, SeaweedFS, scripts
├── test/
│   ├── integration/          # build tag `integration`: area folders with an env_test.go: api/, apikey/, audit/, authz/, endpoints/, files/,
│   │                         # identity/, login/, repository/, tls/, coordination/, postgres/, server/ (each creates its own database)
│   ├── chart/                # build tag `chart`: render assertions and the lint script
│   ├── npmstub/              # the counting npm test upstream (TLS only): stub, corpus/ (700 synthetic packages), recorded set, cmd/npmstub, Containerfile
│   ├── nugetstub/            # the counting NuGet test upstream (TLS only): corpus, two hosts, catalog, throttling modes, control API, cmd/nugetstub, Containerfile
│   ├── ocistub/              # the counting OCI test upstream (TLS only): registry, token realm and blob CDN on three hosts, generated image set, switches, counters, control API, cmd/ocistub, Containerfile
│   ├── osvstub/              # the test advisory source of the vulnerability tests (TLS only): OSV records, cmd/osvstub, Containerfile
│   ├── oidcstub/             # the GitLab-shaped OIDC issuer double (TLS only): rotating keys, minted ID tokens, faults, counters, control API, cmd/oidcstub, Containerfile
│   ├── hfstub/               # the counting Hugging Face Hub test upstream (TLS only): eight generated models and two datasets, the Hub and a CDN host, every Xet signal, the Hub's refusals, control API, cmd/hfstub, Containerfile
│   ├── ollamastub/           # the counting Ollama test upstream (TLS only): registry.ollama.ai's and the Hub's Ollama view's shapes, the realm and object store, signed token requests, the CONNECT proxy, control API, cmd/ollamastub
│   ├── ollamaclient/         # Ollama's request sequences as its server sends them (the signed token request, the GGUF download in parts, the push), for the Ollama integration areas
│   ├── stubkit/              # what the counting stubs share: the throttle of R-REPO-059 and the counter of open requests (Q-ARCH-1098)
│   ├── cputime/              # the CPU time of the test's thread and Linear, which fails a test whose work outgrows its input (Q-ARCH-702)
│   ├── perfgate/             # the performance switch QUADER_PERF_GATE and the nearest-rank percentile of every test (Q-ARCH-1397)
│   └── e2e/                  # build tag `e2e`: M0 scenarios (e03 to e16, e99), the M1 access-core scenarios (e1_01 login,
│                             # e1_08 rate limits, e1_11 scatter, e1_13 transfer, e1_14 exposure), m1_env_test.go; k6 load script
│                             # clients/: the npm client matrix image (R-NPM-045), npm_clients_test.go
│                             # nugetclients/: the NuGet clients image (.NET SDK, nuget.exe on Mono; R-NUGET-027), nuget_clients_test.go
├── perf/                     # data of the performance tests: npm/reference (package.json, package-lock.json), see perf/README.md
├── .github/
│   ├── workflows/              # release.yml (Test and Release), performance.yml (nightly), build.yml (Release Docker & Helm), renovate.yml,
│   │                           # e2e-leg.yml (the leg template every format's e2e job calls, Q-ARCH-1097)
│   ├── actionlint.yaml         # actionlint's configuration (the App token inputs of the pinned version)
│   ├── scripts/                # s3-conformance.sh, run by make s3-conformance; apt-install.sh, every OS package of a job, bounded in time;
│   │                           # nightly-images.sh, the images a dispatch of the nightly makes (releasing.md)
│   ├── actions/load-pins/      # loads tools/versions.env into the job
│   ├── actions/build-tools/    # make, the C compiler and the commands a job names, when the runner lacks them (apt-install.sh)
│   ├── actions/install-buildx/ # the pinned Docker Buildx, verified and cached under .bin (Q-ARCH-355)
│   └── actions/select-leg/     # decides whether a leg of the nightly runs: the sets of a dispatch, a recent full run on the schedule
├── hack/                     # verify-release-tooling.mjs: the release notes of .releaserc.json rendered
│                             # pins/: fill-checksums.mjs, Renovate's post-upgrade task for a moved client pin's checksum
│                             # w99-movedecl/: moves Go declarations between packages and rewrites every use (bastion.md)
├── test/coverage/            # report.sh: merges the unit and integration profiles into the badge
└── docs/                     # README.md, decisions.md, developer/, spec/, security/, coverage/, features/, manual/, images/ (the README's banners, make readme-banner)
```

M1 ([m1-contracts.md](m1-contracts.md)): the shared types and interfaces of `internal/audit/` (event registry, recorder),
`internal/auth/` with `principal/`, `token/`, `session/` and `oidc/`, `internal/authz/` and `internal/repository/` are
implemented; `internal/api/rawfiles/` and `internal/files/` carry the raw transfer. The `Principal` the
chain stores is in [internal/httpserver/caller/principal.go](../../internal/httpserver/caller/principal.go).

M2 starts with its schema: the tables of the remote engine, the virtual engine, claims, ownership and npm exist
([database.md](database.md#m2-tables)), with their configuration keys ([configuration.md](configuration.md#m2-keys)), change
areas and layer rows in `internal/archtest`. Built, from [R-ARCH-003](../spec/architecture.md): the npm format (`internal/formats/npm`), its store
(`internal/formatdata/npm`), the remote fetch engine (`internal/proxy/`) and the virtual engine (`internal/virtual/`).
The NuGet format (`internal/formats/nuget`) followed in phase 4 ([nuget.md](nuget.md)). The OCI format (`internal/formats/oci`, data port `internal/formatdata/oci`, registry root `internal/api/registry`, registry tokens `internal/auth/registrytoken`, upload sessions `internal/uploads`) followed in phase T-16 ([oci.md](oci.md)).

## Test tiers

| Tier | How it runs | Where |
|---|---|---|
| Unit | `make test` (`go test -race`, JSON to `.out/test-unit.json`, as the unit job); before a push `make unit`, the same packages with the runner's environment, without the race detector | next to the code; `_test.go` |
| Architecture | part of unit: `go test ./internal/archtest` | `internal/archtest/` |
| Integration | `make integration-up`, then `make test-integration`; one area on whichever instance of the stack is free: `test/integration/run.sh ./test/integration/<area>/` ([several stacks](build-and-test.md#integration-stack)); build tag `integration`; `-p 1`; S3 conformance against Silo: `make silo-up`, `make s3-conformance` | `test/integration/<area>/` |
| Chart | `make chart-lint`, `make chart-test`; build tag `chart` | `test/chart/` |
| End-to-end | `make e2e` against the dev cluster; build tag `e2e` | `test/e2e/` |
| Web unit | Angular's `unit-test` builder with Vitest and jsdom | `web/` |

The coverage evidence is written by CI from the unit, chart and integration reports and committed with each release; the
rules are in [coverage.md](coverage.md).

## ID schemes

| ID | Where it lives | Rule |
|---|---|---|
| `<PREFIX>-nnn` | [docs/features/](../features/README.md), one prefix per page (page table there) | Three digits; `### <ID> · <Title>`, then `Priority:` |
| `FMT-nnn` | [features/formats/README.md](../features/formats/README.md) | Cross-format behavior |
| `PKG-<FORMAT>-nnn` | [docs/features/formats/](../features/formats/README.md), one prefix per format page | The prefix is a short form shown by the page's first entry, e.g. `alpine.md` uses `PKG-APK`, `rubygems.md` uses `PKG-GEMS` |
| Priority | Every catalog entry and requirement | `MVP`, `P1`, `P2`, `Later`, `Out of scope`; rubric in [features/README.md](../features/README.md#priority-rubric) |
| `INV-n` | [spec/README.md](../spec/README.md#design-invariants) | Design invariants |
| `R-<AREA>-nnn` | [docs/spec/](../spec/README.md), one prefix per page (page table there) | `### R-<AREA>-nnn · <Title>`, then `Priority: **<P>** · Covers: <catalog IDs>` or `Covers: quader-only` |
| `Q-<AREA>-n` | `## Decisions` of each spec page | Status line, options table, the development agent's choice, rationale with a revisit condition, and what the choice changed; format in [spec/README.md](../spec/README.md#requirement-format); listed in the generated index of [decisions.md](../decisions.md#decisions-by-the-development-agent) |
| `H-n` | `## What this does not cover` of the one page that records the gap: the spec page for a gap the specification owns, the security page of its mechanism for a gap docs/security owns; the security page of the mechanism links a spec-owned gap under its number | Unique across all spec and security pages; see [security/README.md](../security/README.md#form) |

Next free number for a prefix (examples for `RMT`, `R-REPO` and `H`):

```shell
grep -rhoE '^### RMT-[0-9]{3} · ' docs/features | sort | tail -n 1
grep -rhoE '^### R-REPO-[0-9]{3} · ' docs/spec | sort | tail -n 1
grep -rhoE '^### H-[0-9]+ · ' docs/spec docs/security | sed -E 's/^### H-([0-9]+).*/\1/' | sort -n | tail -n 1
```

## How to add something

The ordered steps for each kind of addition live on the topic pages, next to the code they describe:

- a configuration key: [configuration.md](configuration.md);
- a system API operation or an error code: [http-api.md](http-api.md) (the code registry is `internal/errs/codes.go`);
- a Valkey key family: [valkey.md](valkey.md);
- a job kind or a periodic task: [coordination.md](coordination.md);
- a metric family: [observability.md](observability.md);
- a Helm value or a rendered object: [helm-chart.md](helm-chart.md);
- a spec requirement or a catalog entry: the steps below.

For a spec requirement: take the next free number in the page's prefix, write the heading and the
`Priority:` line, state the normative text with MUST, SHOULD and MAY, and put any open question under
`## Decisions` in the block format of [spec/README.md](../spec/README.md#requirement-format). A security gap goes
under `## What this does not cover` as `H-<n>`, numbered across all spec and security pages. Then regenerate the
coverage checklist, the index of decided questions in [decisions.md](../decisions.md#decisions-by-the-development-agent)
and the index of gaps in [security/README.md](../security/README.md#gaps) with `go run ./internal/tools/coverage` (`make coverage`) and check the links with `go run ./internal/tools/coverage -links`.
A decision is written in its block only, never as a row of the index: the run writes the row from the block, and after a
rebase it resolves a conflict in the index ([coverage.md](coverage.md#the-index-of-decided-questions)).

## Conventions

- English only, in code, comments, commits and documentation.
- Documentation of a behaviour changes in the same change as the behaviour.
- Generated files are committed and never edited by hand; `make generate-check` fails on a diff ([generated files](build-and-test.md#generated-files)).
- No secret in a repository file, a ConfigMap or a log line; secrets are referenced as files.
