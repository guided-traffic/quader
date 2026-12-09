# The Helm charts leave GitHub Pages: plan

Written by the development agent's planner on 2026-12-09 against `main` at aba2cead0. Read-only: the main checkout, the owner's
deployment repository in its local checkout (HEAD 5319300), public answers of Docker Hub and the published sources of
Helm v4.3.3 and Flux. Nothing was changed, committed or pushed.

Markers: **[V]** verified here, with where; **[I]** inferred, with what it rests on.

## 1 · The premise, corrected first

The question says the chart repository on GitHub Pages is against the owner's rule. That is stronger than the record:

- [V] The rule in `docs/projektplan/rules.md` section 4 reads: "nothing **new** depends on GitHub beyond the Actions that release; a
  site or service Quader publishes ships as an image and a chart, never as GitHub Pages". The owner's words of 2026-11-29 were said
  about the documentation site ([Q-ARCH-1076](../../spec/architecture.md#q-arch-1076--the-documentation-on-the-internet-is-an-image-of-its-own-per-release-versions-from-the-stable-release)):
  "Ich will mittelfristig meine Abhängigkeit von GitHub abbauen. Muss als Container bereitgestellt werden."
- [V] The chart repository on `gh-pages` is the owner's own choice of 2026-10-29
  ([Q-HA-11](../../spec/ha-and-helm.md#q-ha-11--publishing-location-of-images-and-chart), "the charts to the organisation's chart
  repository, as its other repositories do", [ADR-130](../../decisions.md#adr-130--the-organisations-ci-and-release-standard)). The
  option he was shown then, (d), already named "the chart as an OCI artifact there [Docker Hub]", and he chose `gh-pages`.
- [V] The organisation's standard still publishes charts to Pages: `guided-traffic/valkey-operator`'s `build.yml` has the job
  `release-helm-gh` "Release Helm Chart to GitHub Pages" (read with `gh api` on 2026-12-09).

What follows: the move rests on his medium-term goal of 2026-11-29, not on the letter of the rule, and it changes a choice he made in
so many words. By rules.md section 5 ("What he hears: an answer that changes what he chose") it is decided by the development agent and
**told to him in one line**, together with the acts it needs from him (section 7). Quader's chart job then no longer matches the
organisation's standard job of the same purpose; the workflow kinds of ADR-130 stay.

## 2 · Facts

### Publishing today

- [V] [build.yml](../../../.github/workflows/build.yml) "Release Docker & Helm" runs on `release: published` only. Job `build` pushes
  `guidedtraffic/quader`, `guidedtraffic/quader-docs` and `guidedtraffic/quader-bastion` by digest, asserts the SBOM attestations,
  then tags each index `<x.y.z>`, `<x.y>`, `<x>` and `sha-<7>`. Job `release-helm-gh` (needs `build`) rewrites `version`, `appVersion`
  and `image.digest` of the three charts, runs `helm package`, checks the packages with
  [chart-digests.sh](../../../.github/scripts/chart-digests.sh), checks out `gh-pages` with `fetch-depth: 0`, merges `index.yaml` with
  `--url https://guided-traffic.github.io/quader/`, force-pushes `gh-pages`, and attaches the three packages and `index.yaml` to the
  GitHub release. Its token holds `contents: write` and `pages: write`.
- [V] Nothing is signed: no cosign step in build.yml; the images carry BuildKit provenance and SBOM attestations (R-HA-047, ADR-130).
  The charts carry neither.
- [V] The Pages index on 2026-12-09: HTTP 200, 420,478 bytes, 699 `version:` entries. The newest release tag is `v0.235.3`.
- [V] `helm package` of the three charts at `0.0.0-dev` (this machine): `quader` 129,265 bytes, `quader-bastion` 34,590,
  `quader-docs` 9,741.
- [V] Nothing in the repository downloads Quader's own chart packages from the GitHub release (`git grep` for the package names and
  `releases/download`; `chart_release_tgz` of `deploy/dev/lib.sh` serves other projects' charts).

### Names and tags on Docker Hub

- [V] Chart names equal image repository names: `deploy/helm/*/Chart.yaml` `name: quader | quader-bastion | quader-docs`; the images
  `guidedtraffic/quader | quader-bastion | quader-docs`.
- [V] Helm v4.3.3 (the pin `HELM_VERSION` of `tools/versions.env`) builds the push reference as `<href>/<chart name>:<chart version>`
  (`pkg/pusher/ocipusher.go` line 89) and refuses any other by default: `strictMode: true` (`pkg/registry/client.go` line 721),
  "strict mode enabled, ref basename and tag must match the chart name and version" (line 733). Its pull checks no name.
- [V] Hence `helm push quader-0.236.0.tgz oci://registry-1.docker.io/guidedtraffic` writes `guidedtraffic/quader:0.236.0`, the tag the
  job `build` sets on the image index of the same release (Docker Hub lists 290 `x.y.z` tags there, `0.56.0` to `0.235.3`, 762 tags in
  all). The chart would take the image's version tag. The image repository cannot hold the chart.
- [V] Docker Hub repository names are `<namespace>/<name>`, the name of lowercase letters, digits, `-` and `_`, and cannot be renamed
  (docs.docker.com, "Create a repository"). No slash: no nested path such as `guidedtraffic/charts/quader`.
- [V] Docker Hub documents Helm charts as OCI artifacts: `helm push demo-0.1.0.tgz oci://registry-1.docker.io/<namespace>` "creates a
  `<namespace>/demo` repository if one does not already exist" (docs.docker.com, "OCI artifacts").
- [V] `guidedtraffic` on Docker Hub is an **Organization** (`hub.docker.com/v2/orgs/guidedtraffic` answered `"type": "Organization"`
  on 2026-12-09), with 32 public repositories. Creating another organization requires choosing a plan and a purchase (docs.docker.com,
  "Create your organization").
- [I] `DOCKERHUB_PAT` is an organization access token: build.yml logs in as `guidedtraffic`, and an organization has no login of its
  own. [releasing.md](../../developer/releasing.md#secrets-and-settings) calls it the token "of the user `guidedtraffic`".
- [V dates, I cause] The release token creates repositories by push, and they come out public: `guidedtraffic/quader-docs` was
  registered 2026-11-29T07:45:44Z, 4.5 minutes after the run of `v0.175.0` started (07:41:11Z; the first release with the docs image,
  c88ae85ed); `guidedtraffic/quader-bastion` 2026-12-07T23:23:10Z, 5 minutes after the run of `v0.232.0` (23:18:08Z; c8e5653f9). Both
  `is_private: false`. Nobody created them by hand in between, as far as the record shows.
- [V] Precedents for a chart beside its image on Docker Hub: Envoy Gateway's image `envoyproxy/gateway` and chart
  `oci://docker.io/envoyproxy/gateway-helm` in one namespace; Bitnami's charts in a namespace of their own (`bitnamicharts`).
- [V] Docker Hub counts a GET of a manifest as a pull and not a HEAD; anonymous: 100 pulls per 6 hours per IPv4 address
  (docs.docker.com, "Usage and limits"). The registry's `tags/list` for `guidedtraffic/quader` answered all 762 tags at once, without a
  `Link` header, with `ratelimit-limit: 1500;w=60` (2026-12-09).
- [V] Docker Hub offers immutable tags per repository (beta), set by an administrator of the repository (docs.docker.com).
  [I] Not known whether the organisation's plan has it.

### Helm and Flux

- [V] Helm v4.3.3 takes the newest semver tag when `--version` is empty (`pkg/registry/tag.go`, constraint `*`), and its registry client
  falls back to Docker's credential store (`client.go` lines 111 to 121).
- [V] Flux documentation: HelmRepository `type: oci` "is in maintenance mode. For improved support for OCI Helm charts, please use the
  OCIRepository API." OCIRepository `ref.semver` takes the newest matching tag and skips pre-releases; `layerSelector` with
  `application/vnd.cncf.helm.chart.content.v1.tar+gzip` and `operation: copy` hands the chart over unaltered.
- [V] source-controller (`internal/controller/ocirepository_controller.go` on `main`) checks a tag with `remote.Head`, GET only as a
  fallback, and lists tags with `remote.List`: the check every interval costs no pull. [I] It pulls the artifact only when the digest
  changed.
- [V] helm-controller (`internal/controller/helmrelease_controller.go` line ~390 on `main`): when the loaded chart's **name** differs
  from the release's, it **uninstalls the release and installs it anew**, unless `spec.upgrade.chartNameChangeStrategy: InPlaceUpdate`.
  The field exists since helm-controller 1.6.0 (2026-06-17); the default is `Reinstall` (`api/v2/helmrelease_types.go`).

### The owner's deployment repository

- [V] One HelmRepository `flux-system/quader` (`repositories/helm/quader.yml`, `url: https://guided-traffic.github.io/quader/`,
  `interval: 1m`) feeds three HelmReleases with `version: "*"`: `apps/quader/app/helm-release.yml` (chart `quader`),
  `apps/quader/bastion/helm-release.yml` (chart `quader-bastion`), and `apps/quader-docs/app/helm-release.yml` (chart `quader-docs`,
  **outside `apps/quader`**, namespace `quader-docs`, the public site `quader-docs.guided-traffic.com`).
- [V] The owner already uses `OCIRepository` + `chartRef` (`repositories/helm/galaxy-ng.yml` with cosign verification,
  `apps/galaxy-ng/app/helm-release.yml`) and a HelmRepository of `type: oci` (litellm), both on ghcr.io. No Flux source reads Docker
  Hub today.
- [V] The Kustomizations `quader` and `quader-bastion` set `targetNamespace: quader`; `app/` and `bastion/` have no kustomization file,
  so every YAML file there is applied ([I] kustomize-controller generates the list).
- [V] What a reinstall would not touch: the database (CloudNativePG, `apps/quader/postgres`), the bucket (`s3b-quader-blobs.yml`), the key
  ring (`s-quader-encryption-keys.yml`), the Bastion's token and signing Secrets are Flux objects outside the chart; R-HA-028: "The chart
  never creates or generates a Secret."

### Where the Pages URL and the repository alias stand

`git grep -n 'guided-traffic.github.io'` and the alias `quader/quader…` in commands, on aba2cead0 [V]. The URLs of the owner's other
projects (`…github.io/valkey-operator`, `…/internal-secrets-operator`, in `performance.yml`, `release.yml`, `deploy/dev/up.sh`,
`tools/versions.env`) are inputs of the dev profile and stay.

| Place | What it holds | Change |
|---|---|---|
| `.github/workflows/build.yml` lines 1 to 6, 29, 262, 423 to 554 | the chart job and its comments | rewritten (package step 2) |
| `.github/scripts/chart-digests.sh` | `${chart}-${version}.tgz` | package name and chart directory apart |
| `.github/workflows/performance.yml` 4126, 4288 to 4289 | comment; reachability loop with `…github.io/quader` | drop the Quader URL from the loop, fix the comment |
| `deploy/dev/e2e.sh` 292 | comment of `upgrade-release` | Docker Hub only |
| `test/e2e/upgrade_env_test.go` 12, 41, 92 to 134, 308 to 318 | `upgradeChartRepo`, `fetchChartIndex`, `helm install … --repo` | OCI (package step 3) |
| `test/e2e/priorrelease/priorrelease.go` + test | `Listed(index.yaml)` | `Tags(tags/list)` |
| `test/chart/release_workflow_test.go`, `test/chart/image_test.go` 14 | job `release-helm-gh`, `pages: write`, `git push` | new job (package step 4) |
| `README.md` 103 to 104, 169 to 170, 213 | `helm repo add`, `quader/quader`, `quader/quader-bastion` | OCI commands |
| `docs/manual/operate/installation.md` 58 to 60, 166; `upgrades.md` 45, 53; `backup-and-restore.md` 129, 141; `public-documentation.md` 21 to 22; `bastion/set-up-a-bastion.md` 130 | install commands | OCI commands |
| `docs/developer/helm-chart.md` 1294 | `helm upgrade --install quader quader/quader` | OCI |
| `docs/developer/releasing.md` 7, 502 (other projects: stays), 903, 1103, 1118 to 1124, 1135 to 1136, 1170 to 1171, 1182, the secrets paragraph | the pipeline's description | rewritten |
| `docs/developer/e2e.md` 4124, 4142 to 4146, 4205 | the upgrade test's source | OCI |
| `docs/spec/ha-and-helm.md` R-HA-028 (4257), 3613 to 3622, R-HA-047 (6573 to 6589, 6616), Q-HA-11 (7424 to 7452), Q-HA-311 (11866 to 11872) | requirement text and decisions | new decision Q-HA-543, dated notes on Q-HA-11 and Q-HA-311 |
| `docs/spec/backup-and-restore.md` 1429 to 1439 | restore commands | OCI |
| `docs/spec/README.md` 59, `docs/coverage/roadmap.md` 1308, `docs/decisions.md` 4768 and ADR-130 | summaries | one clause each |
| `docs/security/data-and-secret-flow.md` 409 to 414, H-325 (647 to 694) | the credentials table, the moved-tag gap | rows rewritten, H-2890 added |
| `internal/tools/refdocs/main.go` 69 and `helm.go` 38 to 48 | the chart names of the generated Helm values page, `helm show values quader/quader` | new names; `go generate ./internal/manual` |

Decision records that quote the old URL as history stay as they are: Q-ARCH-1076 option (a), Q-HA-95's context (8912), Q-HA-163 and
Q-HA-164 (superseded), Q-HA-311's context (11855), `docs/spec/bastion.md` 10017 to 10024 (gets a one-line dated note), the owner's
`apps/quader/README.md` lines 210 to 235 (the migration from the former name).

### What the upgrade test fetches

- [V] `previousRelease` (`test/e2e/upgrade_env_test.go`) reads `https://guided-traffic.github.io/quader/index.yaml` (three tries),
  takes the versions of chart `quader` (`priorrelease.Listed`), and `priorrelease.Pick` chooses the newest `vX.Y.Z` merged into HEAD,
  not at HEAD, that the index lists. `installPrior` runs `helm install quader quader --repo <Pages> --version <v>` with that tag's own
  dev values from git and `image.tag=<v>`; the kind nodes pull `guidedtraffic/quader:<v>` from Docker Hub.
- [V] A source that lists none of the tags merged into HEAD **skips** the test ("which only the first release under a new name meets");
  a source that does not answer fails it. The leg `upgrade-release` runs only on a dispatch until the first stable release
  (performance.yml comment at 4126, Q-ARCH-340).

## 3 · The decision, ready for `docs/spec/ha-and-helm.md`

The page that owns publishing is `docs/spec/ha-and-helm.md`: R-HA-047 carries "Publishing location (Q-HA-11)", and the decision this
revises is Q-HA-11 on that page. The block goes after the highest Q-HA entry; its row goes into `docs/decisions.md`.

```markdown
### Q-HA-543 · The charts are OCI artifacts on Docker Hub beside their images, under names of their own

Status: **Decided by the development agent on 2026-12-09** under the owner's rule of 2026-11-29 ("Ich will mittelfristig meine
Abhängigkeit von GitHub abbauen. Muss als Container bereitgestellt werden.", [rules.md](../projektplan/rules.md) section 4); it
stands until the owner objects. It revises the charts' half of [Q-HA-11](#q-ha-11--publishing-location-of-images-and-chart) (the
owner's choice of 2026-10-29: the charts in the organisation's chart repository on `gh-pages`); the images' half stands.
[R-HA-047](#r-ha-047--images-private-registries-air-gapped-installation-and-attestations).

Context: every installation pulls the image from Docker Hub and the chart from GitHub Pages, two hosts, one of them GitHub's. Helm
pushes a chart into the repository named like the chart (`helm push` refuses another name by default), Docker Hub has no nested
repository path, and the image repositories `guidedtraffic/quader`, `quader-bastion` and `quader-docs` already carry each release's
version as a tag: a chart of the same name would take the image's tag.

| Option | What it means | For | Against |
|---|---|---|---|
| **(a) OCI on Docker Hub in `guidedtraffic`, the charts named `quader-chart`, `quader-bastion-chart`, `quader-docs-chart` (chosen)** | `helm push` of each package to `oci://registry-1.docker.io/guidedtraffic`; `helm install quader oci://registry-1.docker.io/guidedtraffic/quader-chart` | One host for image and chart, none of them GitHub; Helm's own push and pull, Flux's `OCIRepository`; the release's namespace, token and repository defaults as they are; the chart job's GitHub token drops to read | The three chart names change: the install commands, the label `helm.sh/chart`, about a hundred lines of documentation; a Flux release whose chart name changes is reinstalled unless it opts into an in-place upgrade; the Docker Hub token now writes chart and image ([H-2890](../security/data-and-secret-flow.md#h-2890--one-docker-hub-token-decides-both-the-chart-and-the-image-an-installation-runs)) |
| (b) OCI on Docker Hub in a namespace of its own, names unchanged | e.g. `<charts namespace>/quader` | No rename | A second organization (a plan and a purchase) or a person's account, a second writing token and secret in the workflow: acts of the owner and more secret surface |
| (c) OCI on Docker Hub, names unchanged, pushed with another OCI client into `guidedtraffic/<name>-chart` | Helm's name check bypassed | No rename | Helm's push refuses this layout by default; one more tool to pin; a mirror made with `helm push` lands under another name than the source; its one gain, that existing installations need no change, is no cost before the first stable release |
| (d) A static chart repository (`index.yaml` and packages) in an image of its own, on the operator's cluster like the documentation site | the rule's "image and chart" literally | A container of the project's own | An installation then needs two hosts again (Docker Hub and that site); the site's own chart would come from the site, so a broken site cannot be repaired from it; the image either grows by every release's packages or forgets older versions, which pinned installs and the upgrade test need; one more public service and host name to run |
| (e) The operator's own Quader installation as the chart registry, read through its Bastion | the product serves its charts | Uses the product | The preview may be reset at any time; the release would depend on the installation it upgrades; a writing credential of that installation in the workflow |
| (f) Stay on GitHub Pages | nothing changes | The organisation's standard (`valkey-operator`, `cogpit`); no work | The one artifact an installation still needs from GitHub, against the owner's goal of 2026-11-29 |

**Choice:** (a), with the suffix `-chart` (the word the documentation uses for the artifact; `-helm`, as Envoy Gateway names its chart,
would serve as well).

**Rationale.** Each gain holds because:

- one host fewer for an installation: the chart's default image is `docker.io/guidedtraffic/quader` (`deploy/helm/quader/values.yaml`),
  so Docker Hub is needed anyway, and the chart joins it;
- nothing new to run or pay: the namespace `guidedtraffic` and the release's `DOCKERHUB_PAT` already push there, and the repositories
  of a new name are created by the first push, public (as `quader-docs` and `quader-bastion` were on their first releases);
- Flux reads it with what the owner already runs (`OCIRepository` and `chartRef`), and the check every interval is a HEAD of the tag,
  which Docker Hub does not count as a pull;
- the chart job writes nothing to GitHub: no `gh-pages`, no release asset, so its `GITHUB_TOKEN` keeps the workflow's `contents: read`.

Certain costs: the rename of three charts and of every command and sentence that names them; a one-time reinstall of a Flux release
that follows the old name, unless `upgrade.chartNameChangeStrategy: InPlaceUpdate` (helm-controller 1.6.0 and later); the token that
publishes the image can now also replace a published chart (H-2890). The resources keep their names: the chart's helpers name them
after the product (`quader`, `quader-bastion`, `quader-docs`), not after the package, so a release `quader` keeps `<fullname>` `quader`.

Further, in the same decision: the chart packages are no longer attached to the GitHub release (one place to install from); nothing is
signed (ADR-130 stands); the `gh-pages` branch and the Pages setting receive nothing from the first release after this change and stay
until the owner removes them (a setting of his repository, and the branch holds every chart published so far).

**Applied in the spec:** R-HA-028 (the chart names and the naming of resources), R-HA-047 (publishing location, install, air-gapped
mirror), Q-HA-11 and Q-HA-311 (dated notes), R-BAK-021's commands ([backup-and-restore.md](backup-and-restore.md)), R-BAS-001 and
R-BAS-045 ([bastion.md](bastion.md)), R-ARCH-039 ([architecture.md](architecture.md)); code: [build.yml](../../.github/workflows/build.yml)
job `release-helm`, `deploy/helm/*/Chart.yaml` and `_helpers.tpl`.
```

Row for `docs/decisions.md`: `| [Q-HA-543](spec/ha-and-helm.md#q-ha-543--the-charts-are-oci-artifacts-on-docker-hub-beside-their-images-under-names-of-their-own) | The charts are OCI artifacts on Docker Hub beside their images, under names of their own | Decided by the development agent on 2026-12-09 | (a) `guidedtraffic/quader-chart`, `quader-bastion-chart`, `quader-docs-chart` | [ADR-130](#adr-130--the-organisations-ci-and-release-standard), Q-HA-11 |`

The new gap, for `docs/security/data-and-secret-flow.md` under "What this does not cover":

```markdown
### H-2890 · One Docker Hub token decides both the chart and the image an installation runs

Stage: Release Docker & Helm ([build.yml](../../.github/workflows/build.yml)), the jobs `build` and `release-helm`, on every
published release; the Docker Hub repositories `guidedtraffic/quader-chart`, `quader-bastion-chart` and `quader-docs-chart`
([Q-HA-543](../spec/ha-and-helm.md#q-ha-543--the-charts-are-oci-artifacts-on-docker-hub-beside-their-images-under-names-of-their-own)).
Subject: what an installation runs that installs a chart by its version or follows the newest one, as a Flux `OCIRepository` with
`semver: "*"` does.

- **Live** from the first release that pushes the charts to Docker Hub. Until then the charts were written to `gh-pages` with the
  chart job's `GITHUB_TOKEN`, and `DOCKERHUB_PAT` could replace the image of a tag but not what a released chart pulls, since the
  chart names its image by digest (R-HA-047). Now the same token writes the charts' repositories: a chart pushed again under a
  released version can name any image digest, and an installation that pulls that version, or follows the newest, runs it.
- **What makes it real:** `DOCKERHUB_PAT` in other hands: a moved action tag in a job that holds it ([H-325](#h-325--a-moved-action-tag-runs-in-a-job-that-holds-release-secrets),
  `azure/setup-helm` in `release-helm` among them, which installs the `helm` that later reads the token), or an account of the
  Docker Hub organisation.
- **What an operator can do:** install a chart by its digest (`helm install … oci://registry-1.docker.io/guidedtraffic/quader-chart@sha256:<digest>`,
  an `OCIRepository` with `ref.digest`). The organisation could make the released tags of the three repositories immutable (Docker
  Hub's immutable tags, beta); whether its plan offers them is not verified. Signatures stay out (ADR-130).
```

No Q-ARCH identifier is needed. Q-HA-543 is the next free Q-HA number on `main` (Q-HA-542 was taken on 2026-12-09); the orchestrator
reserves it, or the next free one if a builder holds it. H-2890 is the first of the range given.

## 4 · The package for one builder

One change, one commit (`feat:`; the subject tells a user where the charts are now and how to install them), because the tests below
guard each other: the workflow test wants the new job, the repository-wide test wants no Pages URL left in the scanned paths.

### Step 1 · Rename the three charts; the resources keep their names

1. `deploy/helm/quader/Chart.yaml` `name: quader-chart`; `deploy/helm/quader-bastion/Chart.yaml` `name: quader-bastion-chart`;
   `deploy/helm/quader-docs/Chart.yaml` `name: quader-docs-chart`. Their comments name the job `release-helm`. The directories stay
   (`helm lint` requires no match of name and directory: `validateChartName` checks only that the name has no path; 83 files name the
   directories).
2. In each `templates/_helpers.tpl`: `<chart>.name` and `<chart>.fullname` take the product's literal (`"quader"`,
   `"quader-bastion"`, `"quader-docs"`) where they read `.Chart.Name` today; `deploy/helm/quader/templates/_validate.tpl` line 61 the
   same. `<chart>.chart` (the label `helm.sh/chart`) keeps `.Chart.Name`. One comment says why: the package's name is where it is
   published, the resources are named after the product (R-HA-028). `.Chart.Name` appears nowhere else in the templates [V].
3. The existing render tests of `test/chart` already pin the resource names (`quader-api`, `quader-bastion`, `quader-docs` …) [V]; a
   rename without step 2 fails them. Add to one existing render per chart an assertion that `Chart.yaml`'s name is `<product>-chart`
   and the selector label `app.kubernetes.io/name` is `<product>`. No new `helm template` run.

### Step 2 · The chart job pushes to Docker Hub

In `.github/workflows/build.yml`:

1. The job `release-helm-gh` becomes `release-helm`, name "Release Helm charts to Docker Hub", `needs: build`, `runs-on: self-hosted`,
   `permissions: contents: read` (comment: the charts go to Docker Hub; the job writes nothing to the repository).
2. Steps, in order: `Checkout` (default depth), `Load the tool pins`, `Install Helm` (as today), `Update Chart Versions` (unchanged, the
   same `sed` lines that `test/chart/release_workflow_test.go` holds), `Create Helm Packages` (`helm package quader/ quader-bastion/
   quader-docs/ --destination repo`, no `helm repo index`), `The packaged charts pull the release's images by digest` (unchanged call),
   then:
   - `Log in to Docker Hub for Helm`: `env: DOCKERHUB_PAT: ${{ secrets.DOCKERHUB_PAT }}`, run `helm registry login registry-1.docker.io
     --username guidedtraffic --password-stdin <<<"$DOCKERHUB_PAT"` (the token never on a command line or in a file of the checkout);
   - `Push the charts to Docker Hub`: for `quader-chart`, `quader-bastion-chart`, `quader-docs-chart` in this order,
     `helm push "deploy/helm/repo/<chart>-${VERSION}.tgz" oci://registry-1.docker.io/guidedtraffic`; a missing package fails the step
     before any push;
   - `Log out of Docker Hub` with `if: always()`: `helm registry logout registry-1.docker.io || true`.
3. Removed: `Configure Git`, `Save Chart Package`, `Checkout gh-pages branch`, `Publish to GitHub Pages`, `Update Release Assets`.
4. The header comment (lines 1 to 6) and the comments at 29 and 262 name the charts' new place and the job `release-helm`.
5. `.github/scripts/chart-digests.sh`: `check <directory> <package name> <repository> <digest>`, e.g. `check quader quader-chart
   guidedtraffic/quader "$image"`; the package is `<package name>-<version>.tgz`, the values file `deploy/helm/<directory>/ci/required-only.yaml`;
   header and usage lines.
6. `.github/workflows/performance.yml`: the comment at 4126 says the chart comes from `oci://registry-1.docker.io/guidedtraffic/quader-chart`;
   the loop at 4289 loses `https://guided-traffic.github.io/quader` (the test's own read of the tags fails with a named error after three
   tries, which the loop's check did before). `deploy/dev/e2e.sh` line 292: the cluster needs Docker Hub only.

A rerun of a failed `release-helm` (`gh run rerun <id> --failed`) packages from the tag again and pushes all three again: a tag that
was pushed already moves to a new package of the same content (`helm package` is not byte-reproducible [I]); the chart's image digest
is the same.

### Step 3 · The upgrade test reads the chart's tags

1. `test/e2e/priorrelease/priorrelease.go`: `Listed(index, chart)` goes; `Tags(body []byte) (map[string]bool, error)` reads the
   registry's `tags/list` answer (`{"name": …, "tags": […]}`), keeps the `x.y.z` tags, and fails on a body that is no such document
   (an HTML error page must not read as "no versions"). A small `BearerChallenge(header string) (realm, service, scope string, err error)`
   reads a `WWW-Authenticate: Bearer …` field. The package comment and `Pick`'s wording ("the chart's repository does not list it").
   Unit tests beside the existing ones; the parser of `internal/formats/oci/remote_auth.go` is unexported and stays the product's.
2. `test/e2e/upgrade_env_test.go`: `upgradeChartRef = "oci://registry-1.docker.io/guidedtraffic/quader-chart"`; `fetchChartTags`
   asks `https://registry-1.docker.io/v2/guidedtraffic/quader-chart/tags/list`, follows the `401`'s challenge to an anonymous token,
   asks again with it; three tries with the waits of today; `previousRelease` passes `priorrelease.Tags(…)` to `Pick`;
   `installPrior` runs `helm install quader <upgradeChartRef> --version <v> …`; the header comment and the messages name the OCI
   repository.

### Step 4 · Tests that hold the move

| Test | Tier | Time | Data | What fails it |
|---|---|---|---|---|
| `TestR_HA_047_TheTokensHoldWhatTheJobsUse` (changed), `test/chart/release_workflow_test.go` | chart, YAML parse | ms | none | `release-helm` with any permission but `contents: read` |
| `TestR_HA_047_TheChartsPullTheReleasesImagesByDigest` (changed) | chart | ms | none | the order version → package → digest check → login → push broken; the push not to `oci://registry-1.docker.io/guidedtraffic`; a package other than `quader-chart`, `quader-bastion-chart`, `quader-docs-chart`; `DOCKERHUB_PAT` anywhere but the `env` of the login step, or the login without `--password-stdin` |
| `TestR_HA_047_TheChartJobWritesNothingToGitHub` (new, same file) | chart | ms | none | a step of `release-helm` that checks out a ref, runs `git push` or `helm repo index`, or uses `softprops/action-gh-release` |
| `TestNothingPublishesToGitHubPages` (new, `internal/tools/ciworkflows/pages_test.go`) | unit | about 0.1 s (2,176 files, 29.7 MB read, measured with `git ls-files`/`wc`) | none | a workflow with `pages: write`, a checkout of `gh-pages`, a step that uses `actions/deploy-pages`, `actions/upload-pages-artifact`, `actions/configure-pages` or a `gh-pages` deploy action; a file under `.github/`, `deploy/`, `test/`, `tools/`, `docs/manual/`, `docs/developer/`, `README.md` or `Makefile` that names Quader's Pages site (`guided-traffic\.github\.io/quader([/"'\s)]|$)`) or the repository alias in a command (`(^|\s)quader/quader(-bastion|-docs)?(\s|$)`). The pattern is built from parts, so the test file does not match itself. The spec pages and `docs/decisions.md` are not scanned: their decision records quote the old place as history |
| `priorrelease` unit tests (changed, new cases) | unit | µs | none | a tags document read wrongly; an error page read as an empty list; a challenge without realm accepted |
| the chart renders of step 1.3 | chart | 0 s added (assertions on existing renders) | none | a resource name or selector label that follows the package name |

What a CI leg gains: `unit` about 0.1 s, `chart` milliseconds. No new job, leg or matrix entry; nothing grows with the number of formats.
The release job loses two `fetch-depth: 0` checkouts (the repository's history and `gh-pages` with every package published so far)
and gains a login and three pushes of 174 KB in all. `upgrade-release` (dispatch only) reads one token and one tags document instead
of a 420 KB index.

### Step 5 · Documentation, in the same change

- **Commands:** every place of the table in section 2. Install: `helm install quader oci://registry-1.docker.io/guidedtraffic/quader-chart
  -n quader -f values.yaml --version <version>`; Bastion: `…/quader-bastion-chart`; docs site: `…/quader-docs-chart`. No `helm repo add`
  or `helm repo update`. Versions: without `--version` Helm takes the newest; the versions are the tags of
  `https://hub.docker.com/r/guidedtraffic/quader-chart/tags` (no `helm search` for OCI). Air-gapped (R-HA-047): `helm pull
  oci://registry-1.docker.io/guidedtraffic/quader-chart --version <v>` and `helm push` into the internal registry, or a copy of the
  artifact by digest.
- **Names:** "the chart `quader`" and its siblings in prose (about 70 hits in about 30 files, `git grep -E 'chart \`quader(-bastion|-docs)?\`'`)
  become the new names wherever they name the package; one name per thing. `docs/developer/naming-conventions.md` gets a row: the
  published charts, where they are, and that the resources keep the product's name. `docs/developer/helm-chart.md` line 157: the base of
  `<fullname>` is the product's name, not the package's. `web/src/locale/GLOSSARY.md`: the one mention.
- **Generated reference:** `internal/tools/refdocs/main.go` line 69 and `helm.go` line 38 (`helm show values quader/quader`) take the
  new names; `go generate ./internal/manual` rewrites `docs/manual/reference/helm-values.md` (headings `Chart \`quader-chart\`` etc., so
  the anchors become `#chart-quader-chart` …) and `web/src/app/core/docs-pages.generated.ts`; the links `helm-values.md#chart-quader…` of
  the manual follow. No UI code links those anchors [V].
- **Pipeline:** `docs/developer/releasing.md` (the table of the release jobs, "The chart repository" becomes "The charts on Docker
  Hub", the pull-by-digest table, "Secrets and settings": `DOCKERHUB_PAT` is the token of the Docker Hub **organisation**
  `guidedtraffic`, now named by both publish jobs; the `gh-pages` setting paragraph goes; "Not in place yet": "from Docker Hub or GitHub
  Pages" becomes "from Docker Hub"); `docs/developer/e2e.md` (4124, 4142 to 4146, 4205).
- **Spec:** the decision block and the dated notes of section 3; R-HA-047's bullet "Publishing location": the image and the chart on
  Docker Hub, with the install snippet; R-HA-028's first bullet; `docs/spec/README.md` 59; `docs/coverage/roadmap.md` 1308 ("the
  publishing locations of Q-HA-11 and Q-HA-543"); ADR-130's consequence "Docker Hub and GitHub Pages replace ghcr.io" gets "the charts
  moved to Docker Hub by Q-HA-543 (2026-12-09)"; `docs/decisions.md` 4768 one clause.
- **Security** (`docs/security/data-and-secret-flow.md`): the credentials table: `DOCKERHUB_PAT` row: what it can do (push the three
  images and the three chart repositories under any tag) and who holds it (`Build Docker Image` and `Release Helm charts to Docker Hub`,
  build.yml alone; the row's list of release.yml jobs is stale: `git grep 'secrets.DOCKERHUB_PAT'` finds build.yml only, and
  `TestOnlyThePublishingWorkflowHoldsTheWritingRegistryToken` holds that [V]); `GITHUB_TOKEN` of build.yml: `build` `contents: write`
  for the SPDX assets, `release-helm` `contents: read`. H-325: the `DOCKERHUB_PAT` bullet names `azure/setup-helm` in `release-helm` and
  drops "only an installation that sets `image.tag` without the digest runs it" (H-2890 replaces it); the `GITHUB_TOKEN` bullet names
  the one job with `contents: write` and drops `gh-pages`; the "Live" paragraph's claims that performance.yml jobs and a dispatch of
  build.yml hold `DOCKERHUB_PAT` are corrected (build.yml runs on `release` only, `TestR_HA_047_BuildRunsOnReleasesAndNoCommandTakesEventText`
  [V]). H-2890 as in section 3.
- **Plan:** one line in `docs/projektplan/open.md`; the owner's acts of section 6 as one line he hears.

### Step 6 · Local gates before the push

`go test ./internal/tools/ciworkflows/ ./test/e2e/priorrelease/ ./internal/tools/refdocs/ ./internal/manual/`; the chart tier
(`make` target of `test/chart`, build tag `chart`); `go vet -tags e2e ./test/e2e/` (the e2e package compiles); `helm lint
deploy/helm/*`; actionlint through the repository's lint target; the local digest check of releasing.md (`helm package` after the same
`sed`, then `chart-digests.sh` with three made-up digests). Once, not committed: a push of the three packages to a throwaway local
registry (`helm push … oci://localhost:<port>/guidedtraffic --plain-http`, then `helm show chart oci://localhost:<port>/guidedtraffic/quader-chart
--version 0.0.0-dev --plain-http`) proves the push command and the names in seconds. The local `helm` is v4.3.2, the pin v4.3.3 (`make
versions-check` reports it [V]): bring the local one to the pin first.

## 5 · The order of the switch, so that no release is lost

1. **The builder's change lands** (one push). Semantic Release cuts release N+1 from it.
2. **Release Docker & Helm of N+1:** `build` pushes and tags the images as before; `release-helm` pushes `quader-chart`,
   `quader-bastion-chart` and `quader-docs-chart` at N+1. Their Docker Hub repositories are created by this push, public, as `quader-docs`
   and `quader-bastion` were [I]. `gh-pages` stays at N and receives nothing from now on.
   If the push is refused (the token may not create a repository, or a repository came out private): the images of N+1 are out and the
   charts are not. The cause is the owner's to fix on Docker Hub (create the three public repositories, or widen the token); then
   `gh run rerun <id> --failed` publishes N+1's charts from its tag. Nothing else was written, so the rerun loses nothing.
3. **The read after the release** (rules.md section 4, not a test of the pipeline): anonymously, `helm show chart
   oci://registry-1.docker.io/guidedtraffic/quader-chart --version <N+1>` and the same for the two others answer the new name and
   version; `hub.docker.com/v2/namespaces/guidedtraffic/repositories/<chart>` shows `is_private: false`. That is the proof that the first
   release after the change installs from the new place.
4. **The owner's installation** (section 6, `apps/quader`, the development agent's commit): only after step 3, so the source finds a
   version at once. Until then it stays on N from Pages, which keeps answering.
5. **What only he does** (section 7): `apps/quader-docs`, then the unused HelmRepository, then Pages.

`upgrade-release`: a commit after N+1 finds N+1 among the tags merged into HEAD and upgrades from it. The commit of N+1 itself, and any
commit between the landing and N+1's chart, finds no published release under the new name and skips with that reason, the case the
test was written for at the product's rename (Q-HA-311). Once after N+1, one dispatch of the leg (`-f sets=upgrade-release`) proves
the new read and install path end to end; until then that path has run only in its unit tests.

## 6 · The change in `apps/quader` of the owner's deployment repository

Committed and pushed by the development agent after step 3 of section 5 (rules.md section 6: "Ja, du darfst in apps/quader
commiten."). Before the commit:

- **Read the helm-controller version** of the cluster (kubeconfig for reading). From 1.6.0 on, each HelmRelease gets
  `upgrade.chartNameChangeStrategy: InPlaceUpdate`, and the switch is an ordinary upgrade. Below 1.6.0 the field does not exist and the
  switch **uninstalls and reinstalls** `quader` and `quader-bastion`: minutes without service, the migration Job runs again, the chart's
  cert-manager Certificates are issued anew (the signing identity's key with them); the database, the bucket, the key ring and the
  Bastion's Secrets stay (they are outside the chart). That reinstall is named to him first (rules.md section 6).
- **Check the egress** of source-controller to `registry-1.docker.io`, `auth.docker.io` and Docker Hub's blob host: no Flux source reads
  Docker Hub today [V], and the cluster denies egress by default.
- **Render** N+1's chart against his values, as for any chart change (rules.md section 6): `helm template quader
  oci://registry-1.docker.io/guidedtraffic/quader-chart --version <N+1> -n quader` with the values of `app/helm-release.yml`, the
  `cm-quader-legal.yml` values and the cluster settings substituted. The content is N+1's; only the package's name is new.

New file `apps/quader/app/oci-repository.yml`:

```yaml
---
# The chart of every Quader release: an OCI artifact on Docker Hub beside the image guidedtraffic/quader,
# pushed by "Release Docker & Helm" after the image. semver "*" takes the newest release; the HelmRelease
# follows it through chartRef. Unsigned, as the image (Quader's ADR-130); the chart names its image by digest.

apiVersion: source.toolkit.fluxcd.io/v1
kind: OCIRepository
metadata:
  name: quader-chart
spec:
  interval: 1m   # a HEAD of the tag, which Docker Hub does not count as a pull
  url: oci://registry-1.docker.io/guidedtraffic/quader-chart
  ref:
    semver: "*"  # lookup: https://hub.docker.com/r/guidedtraffic/quader-chart/tags
  layerSelector:
    mediaType: "application/vnd.cncf.helm.chart.content.v1.tar+gzip"
    operation: copy
```

`apps/quader/app/helm-release.yml`: the block `chart: spec: {chart: quader, version: "*", sourceRef: …}` becomes

```yaml
  chartRef:
    kind: OCIRepository
    name: quader-chart
  upgrade:
    # the chart's name changed from quader to quader-chart: upgrade in place, never uninstall (helm-controller 1.6.0 and later)
    chartNameChangeStrategy: InPlaceUpdate
```

and the header comment (lines 4 to 6) names the chart `quader-chart` on Docker Hub instead of Pages. The `upgrade:` block only if the
controller is 1.6.0 or later; the existing note "No upgrade remediation on purpose" stays true (no `remediation` key is added).

New file `apps/quader/bastion/oci-repository.yml`: the same with `name: quader-bastion-chart` and
`url: oci://registry-1.docker.io/guidedtraffic/quader-bastion-chart`. `apps/quader/bastion/helm-release.yml`: `chartRef` to
`quader-bastion-chart` and the same `upgrade:` block; its header's sentence on publishing names the chart `quader-bastion-chart`.

`apps/quader/ks.yml` line 5 and `apps/quader/README.md` "How it updates" (lines 12 to 16): the chart `quader-chart` on Docker Hub,
followed by `app/oci-repository.yml`; the history at lines 210 to 235 stays.

After the push: the HelmReleases `quader` and `quader-bastion` reach N+1 (or the newest), Deployments ready on the new image, certificates,
an answer through the ingress, and the version said in one line (rules.md section 6).

## 7 · Outside `apps/quader`: the owner's acts, prepared

The development agent may not commit there (rules.md section 6, "the rest of that repository needs his word per commit"). Until he acts,
the public documentation site stays on release N, the last chart on Pages; nothing breaks.

1. `apps/quader-docs/app/oci-repository.yml` (new), the same as above with `name: quader-docs-chart` and
   `url: oci://registry-1.docker.io/guidedtraffic/quader-docs-chart`; `apps/quader-docs/app/helm-release.yml`: `chartRef` to
   `quader-docs-chart` (same namespace, `quader-docs`) and the same `upgrade:` block under the same condition; `apps/quader-docs/README.md`
   line 5 names the new source. The development agent can make this commit on his word, in one line asked.
2. Then `repositories/helm/quader.yml` is unused: deleting it removes the HelmRepository `flux-system/quader` (the Kustomization
   `wds18-apps-flux-helm-charts` prunes).
3. When he wishes: GitHub Pages off in the repository's settings and the branch `gh-pages` deleted. Neither is done unasked: the branch
   holds every chart published so far, and the setting is his.
4. Optional, for H-2890: immutable tags on the three chart repositories in Docker Hub's settings, if the organisation's plan has them.
   A rerun of a release job that had already pushed a chart would then fail for that chart.

The one line he hears: the charts are on Docker Hub now (`oci://registry-1.docker.io/guidedtraffic/quader-chart`), which changes his
choice of 2026-10-29 under his goal of 2026-11-29; his installation and the Bastion follow from `apps/quader`; `apps/quader-docs` and the
old HelmRepository wait for his word or his commit; Pages can go when he likes.

## 8 · Not verified

- **helm-controller's version on the owner's cluster**, so whether `chartNameChangeStrategy: InPlaceUpdate` exists there. The kubeconfig
  that his deployment repository's instructions name is not on this machine, and `kubectl` has no
  context. The owner's local Flux CLI is 2.8.6 [V]; which helm-controller his cluster runs was not read.
- **source-controller's egress** to Docker Hub on his cluster. No Flux source reads Docker Hub today [V].
- **That the release token may create repositories by push and that they come out public** rests on the timing of `quader-docs` and
  `quader-bastion` [V dates]; the token's scopes and the organisation's default privacy were not read. Step 2 of section 5 says what a
  refusal costs and how it is repaired.
- **That anonymous `helm install` of a Helm 4.3.3 package from Docker Hub works**: Docker documents Helm charts as OCI artifacts [V], the
  push and pull were not tried against Docker Hub here.
- **That `tags/list` does not count as a pull**: Docker's page does not name it; the answer carried a separate limit of 1500 per minute
  [V].
- **That source-controller pulls only on a changed digest**: the HEAD per interval is verified in its source; the pull on change is
  inferred.
- **What a reinstall costs on his cluster** beyond what R-HA-028 and his manifests show: not tried.
- **Docker Hub's immutable tags** for the organisation's plan.
- **Whether the documentation's shot of the Helm values page** (the `ui-layout` freshness snapshot of `docs-reference`, if it covers the
  headings) changes with the renamed headings: if it fails, `make docs-shots` refreshes it.

Side findings for the orchestrator, outside this plan's scope: the local `helm` is v4.3.2 against the pin v4.3.3 [V]; the security
page's `DOCKERHUB_PAT` row and H-325 describe jobs of release.yml and performance.yml and a dispatch of build.yml as holding the writing
token, which the workflows and `TestOnlyThePublishingWorkflowHoldsTheWritingRegistryToken` contradict [V] (corrected in step 5 because
the rows are edited anyway).
