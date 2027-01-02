# Helm values

Every value of the charts quader, quader-bastion, quader-docs and quader-docs-search of this version, with its default and its comment in values.yaml.

`helm show values quader/quader` prints the same file with its layout. The value `config` is Quader's configuration file: its keys, and the defaults the binary has for the keys the chart leaves out, are on [Configuration keys](configuration.md). How to install with these values: [Install](../operate/installation.md).

## Chart `quader`

<details>
<summary>Global · 12 values</summary>

| Value | Default and description |
|---|---|
| `global.imageRegistry` | `""`; empty = image.registry |
| `global.imagePullSecrets` | `[]`; example: \[{name: registry-pull}\] |
| `nameOverride` | `""` |
| `fullnameOverride` | `""`; empty = the release name, or \<release\>-quader; never cut: the render fails when a name built from it would be too long (at most 40 characters with the chart's kinds) |
| `commonLabels` | `{}` |
| `commonAnnotations` | `{}` |
| `image.registry` | `docker.io`; Docker Hub (build.yml publishes there) |
| `image.repository` | `guidedtraffic/quader`; the image of the release pipeline |
| `image.tag` | `""`; the version the pod names; empty = chart appVersion |
| `image.digest` | `""`; a released chart: that tag's index digest (build.yml); it decides what is pulled, so change both |
| `image.pullPolicy` | `IfNotPresent` |
| `highAvailability.enforce` | `true`; \>= 2 replicas, a PDB and DoNotSchedule host spreading per role; Sentinel mode with \>= 3 Sentinels |

</details>

<details>
<summary>api Deployment: quader serve --role api · 43 values</summary>

The UI, the management API, the sign-in and the CI exchange; the login secrets mount here only.

| Value | Default and description |
|---|---|
| `api.replicaCount` | `2`; ignored when autoscaling.enabled |
| `api.minReadySeconds` | `10` |
| `api.revisionHistoryLimit` | `5` |
| `api.strategy.type` | `RollingUpdate` |
| `api.strategy.rollingUpdate.maxSurge` | `1` |
| `api.strategy.rollingUpdate.maxUnavailable` | `0` |
| `api.terminationGracePeriodSeconds` | `120`; the UI's uploads and the audit exports |
| `api.spool.sizeLimit` | `5Gi`; holds the UI's uploads through the content route, up to config.ui.deploy.max\_upload\_bytes |
| `api.resources.requests.cpu` | `500m` |
| `api.resources.requests.memory` | `512Mi` |
| `api.resources.requests.ephemeral-storage` | `1Gi` |
| `api.resources.limits.memory` | `2Gi`; the default cache budgets and the replica's own 64 MiB stay below the heap gate's low-water mark; no CPU limit by default |
| `api.autoscaling.enabled` | `false` |
| `api.autoscaling.minReplicas` | `2` |
| `api.autoscaling.maxReplicas` | `4` |
| `api.autoscaling.targetCPUUtilizationPercentage` | `70` |
| `api.autoscaling.targetMemoryUtilizationPercentage` | `0`; 0 = no memory metric |
| `api.autoscaling.metrics` | `[]`; additional autoscaling/v2 metric specs |
| `api.autoscaling.behavior.scaleUp.stabilizationWindowSeconds` | `0` |
| `api.autoscaling.behavior.scaleUp.policies` | `[{type: Pods, value: 2, periodSeconds: 60}]` |
| `api.autoscaling.behavior.scaleDown.stabilizationWindowSeconds` | `300` |
| `api.autoscaling.behavior.scaleDown.policies` | `[{type: Pods, value: 1, periodSeconds: 120}]` |
| `api.podDisruptionBudget.enabled` | `true` |
| `api.podDisruptionBudget.maxUnavailable` | `1` |
| `api.podDisruptionBudget.minAvailable` | `null`; mutually exclusive with maxUnavailable |
| `api.podDisruptionBudget.unhealthyPodEvictionPolicy` | `AlwaysAllow` |
| `api.topologySpread.enabled` | `true`; render the two constraints below |
| `api.topologySpread.nodeTaintsPolicy` | `Honor`; cordoned nodes do not count as domains |
| `api.topologySpread.zone.maxSkew` | `1` |
| `api.topologySpread.zone.whenUnsatisfiable` | `ScheduleAnyway` |
| `api.topologySpread.host.maxSkew` | `1` |
| `api.topologySpread.host.whenUnsatisfiable` | `DoNotSchedule`; required with highAvailability.enforce |
| `api.topologySpreadConstraints` | `[]`; non-empty replaces the generated constraints |
| `api.nodeFailureTolerationSeconds` | `60`; not-ready/unreachable tolerations |
| `api.affinity` | `{}` |
| `api.nodeSelector` | `{}`; example: {kubernetes.io/arch: arm64} |
| `api.tolerations` | `[]` |
| `api.priorityClassName` | `""`; example: business-critical |
| `api.schedulerName` | `""` |
| `api.podAnnotations` | `{}` |
| `api.podLabels` | `{}` |
| `api.extraEnv` | `[]`; appended after the shared extraEnv |
| `api.pools` | `[]`; example: \[{name: admin, paths: \[/api/v1/repositories\], replicaCount: 2}\]; routed: false renders the pool without its route until its pods are ready |

</details>

<details>
<summary>packages Deployment: quader serve --role packages · 43 values</summary>

The package protocols and the raw file transfer, tokens only; no login secret mounts here.

| Value | Default and description |
|---|---|
| `packages.replicaCount` | `3`; ignored when autoscaling.enabled |
| `packages.minReadySeconds` | `10` |
| `packages.revisionHistoryLimit` | `5` |
| `packages.strategy.type` | `RollingUpdate` |
| `packages.strategy.rollingUpdate.maxSurge` | `1` |
| `packages.strategy.rollingUpdate.maxUnavailable` | `0` |
| `packages.terminationGracePeriodSeconds` | `120` |
| `packages.spool.sizeLimit` | `""`; empty = spool.sizeLimit |
| `packages.resources.requests.cpu` | `"1"` |
| `packages.resources.requests.memory` | `1Gi` |
| `packages.resources.requests.ephemeral-storage` | `2Gi` |
| `packages.resources.limits.memory` | `2Gi`; no CPU limit by default |
| `packages.autoscaling.enabled` | `false` |
| `packages.autoscaling.minReplicas` | `3` |
| `packages.autoscaling.maxReplicas` | `8` |
| `packages.autoscaling.targetCPUUtilizationPercentage` | `70` |
| `packages.autoscaling.targetMemoryUtilizationPercentage` | `0`; 0 = no memory metric |
| `packages.autoscaling.metrics` | `[]`; additional autoscaling/v2 metric specs |
| `packages.autoscaling.behavior.scaleUp.stabilizationWindowSeconds` | `0` |
| `packages.autoscaling.behavior.scaleUp.policies` | `[{type: Pods, value: 2, periodSeconds: 60}]` |
| `packages.autoscaling.behavior.scaleDown.stabilizationWindowSeconds` | `300` |
| `packages.autoscaling.behavior.scaleDown.policies` | `[{type: Pods, value: 1, periodSeconds: 120}]` |
| `packages.podDisruptionBudget.enabled` | `true` |
| `packages.podDisruptionBudget.maxUnavailable` | `1` |
| `packages.podDisruptionBudget.minAvailable` | `null`; mutually exclusive with maxUnavailable |
| `packages.podDisruptionBudget.unhealthyPodEvictionPolicy` | `AlwaysAllow` |
| `packages.topologySpread.enabled` | `true`; render the two constraints below |
| `packages.topologySpread.nodeTaintsPolicy` | `Honor`; cordoned nodes do not count as domains |
| `packages.topologySpread.zone.maxSkew` | `1` |
| `packages.topologySpread.zone.whenUnsatisfiable` | `ScheduleAnyway` |
| `packages.topologySpread.host.maxSkew` | `1` |
| `packages.topologySpread.host.whenUnsatisfiable` | `DoNotSchedule`; required with highAvailability.enforce |
| `packages.topologySpreadConstraints` | `[]`; non-empty replaces the generated constraints |
| `packages.nodeFailureTolerationSeconds` | `60`; not-ready/unreachable tolerations |
| `packages.affinity` | `{}` |
| `packages.nodeSelector` | `{}`; example: {kubernetes.io/arch: arm64} |
| `packages.tolerations` | `[]` |
| `packages.priorityClassName` | `""`; example: business-critical |
| `packages.schedulerName` | `""` |
| `packages.podAnnotations` | `{}` |
| `packages.podLabels` | `{}` |
| `packages.extraEnv` | `[]`; appended after the shared extraEnv |
| `packages.pools` | `[]`; example: \[{name: npm, paths: \[/api/npm\], replicaCount: 4}\]; routed: false renders the pool without its route until its pods are ready |

</details>

<details>
<summary>worker Deployment: quader serve --role worker · 46 values</summary>

| Value | Default and description |
|---|---|
| `worker.replicaCount` | `2` |
| `worker.minReadySeconds` | `10` |
| `worker.revisionHistoryLimit` | `5` |
| `worker.strategy.type` | `RollingUpdate` |
| `worker.strategy.rollingUpdate.maxSurge` | `1` |
| `worker.strategy.rollingUpdate.maxUnavailable` | `0` |
| `worker.terminationGracePeriodSeconds` | `300`; jobs persist their cursor before exit |
| `worker.spool.sizeLimit` | `5Gi`; also the working space of the image scanning's detection (config.vulnerabilities.images.scan\_dir below this spool), admitted through the spool budget (sizeLimit minus spool.headroom): the unpacked database (1.6 GiB on 2026-11-10, validated with 2 GiB) and 512 MiB for the rest, validated for the pool that claims the queue vuln; the images are analysed in the scanner's spool. Workers spool only cache fills of jobs, the artifacts of a mirror pass (at most the background share B of a repository at a time, each up to the repository maxArtifactBytes), one advisory archive while a sync runs (config.vulnerabilities.sources.osv.max\_archive\_size, validated), the compressed indexes of the one Debian suite or RPM root an index job builds and, from P1, the nuget-symbol-index job's one extracted PDB at a time |
| `worker.resources.requests.cpu` | `500m` |
| `worker.resources.requests.memory` | `512Mi` |
| `worker.resources.requests.ephemeral-storage` | `1Gi` |
| `worker.resources.limits.memory` | `1792Mi`; includes the remote engine a worker builds for mirror passes and for what a large copy asks an upstream (16 MiB of metadata bytes, 10,000 negative entries and no query cache) and the image scanning's analyses on their way into the database: a call holds the gzip of its analysis, at most 64 MiB and up to three times that for the moment it is stored, times the calls in flight (config.vulnerabilities.images.concurrency, 2); the analysers run in the scanner pods |
| `worker.autoscaling.enabled` | `false` |
| `worker.autoscaling.minReplicas` | `2` |
| `worker.autoscaling.maxReplicas` | `4` |
| `worker.autoscaling.targetCPUUtilizationPercentage` | `80` |
| `worker.autoscaling.targetMemoryUtilizationPercentage` | `0` |
| `worker.autoscaling.metrics` | `[]` |
| `worker.autoscaling.behavior` | `{}`; Kubernetes defaults |
| `worker.podDisruptionBudget.enabled` | `true` |
| `worker.podDisruptionBudget.maxUnavailable` | `1` |
| `worker.podDisruptionBudget.minAvailable` | `null` |
| `worker.podDisruptionBudget.unhealthyPodEvictionPolicy` | `AlwaysAllow` |
| `worker.topologySpread.enabled` | `true` |
| `worker.topologySpread.nodeTaintsPolicy` | `Honor` |
| `worker.topologySpread.zone.maxSkew` | `1` |
| `worker.topologySpread.zone.whenUnsatisfiable` | `ScheduleAnyway` |
| `worker.topologySpread.host.maxSkew` | `1` |
| `worker.topologySpread.host.whenUnsatisfiable` | `DoNotSchedule`; workers spread evenly; with nodes ≥ replicas no two share a node |
| `worker.topologySpreadConstraints` | `[]` |
| `worker.nodeFailureTolerationSeconds` | `60` |
| `worker.affinity` | `{}` |
| `worker.nodeSelector` | `{}` |
| `worker.tolerations` | `[]` |
| `worker.priorityClassName` | `""` |
| `worker.schedulerName` | `""` |
| `worker.podAnnotations` | `{}` |
| `worker.podLabels` | `{}` |
| `worker.extraEnv` | `[]` |
| `worker.slots` | Slots: the most jobs of each long queue one replica runs at a time (config jobs.workers.\<queue\>). An instance administrator chooses from 1 to this number at run time, in the admin area under System; the number here is the choice they start from. Memory: the chart refuses a maximum the limit cannot hold: 64 MiB + the sum of slots × the MiB below, of the queues a Deployment claims, + the model checks of the queue malware, twice the malware scanners' replicas (the one of a rollout included) × config.malware.scanner.slots, two of them at 160 MiB and the others at 30, + 4 × 32 MiB for the builder of the Bastions' public catalogues on the queue default, must fit config.runtime.memory\_limit\_ratio × resources.limits.memory (the defaults need 1432 of 1523 MiB). Measured on 2026-12-21, the live heap of one slot at its peak: |
| `worker.slots.downloads` | `4`; 46 MiB each: the index step of a remote (Fedora's primary.xml, 77,664 packages); a file is spooled and holds 1 MiB |
| `worker.slots.mirror` | `2`; 32 MiB each: a pass over 2,000 packages with 8 fetches at a time |
| `worker.slots.index` | `2`; 46 MiB each: the parse of the same index; Debian's largest (68,829 packages) needs 22 MiB |
| `worker.slots.contents` | `4`; 70 MiB each: a .deb whose xz dictionary has the 64 MiB the reader admits; a usual one needs 21 MiB |
| `worker.slotsMemoryCheck` | `true`; Refuse slots that need more memory at their peak than the worker's limit holds. false renders them: a worker whose long jobs all peak at once is then killed by Kubernetes with every run it holds, and the notes name each worker its limit is too small for. A pool inherits it and may set its own. |
| `worker.pools` | `[]`; example: \[{name: vuln, queues: \[vuln\], replicaCount: 2}\]; the main worker claims every queue no pool lists |

</details>

<details>
<summary>Trivy: the init container trivy of vuln-scanner-trivy, which copies the analyser into the pod · 6 values</summary>

| Value | Default and description |
|---|---|
| `trivy.image` | `docker.io/aquasec/trivy:0.77.0@sha256:6c905f47039ccead7e05e9c452b9a880e02d5a410d7eb6b70fa71fd9f7f54a36`; the TRIVY\_IMAGE of tools/versions.env, which a chart test holds it to: the publisher's multi-arch image; a mirror keeps the digest |
| `trivy.pullPolicy` | `IfNotPresent` |
| `trivy.resources` | the copy of one binary of 164 MB (not measured) |
| `trivy.resources.requests.cpu` | `10m` |
| `trivy.resources.requests.memory` | `32Mi` |
| `trivy.resources.limits.memory` | `128Mi` |

</details>

<details>
<summary>vuln-scanner-grype Deployment: quader serve --role scanner, Syft and Grype · 45 values</summary>

The analysis of container images for the worker's image scanning with the default tool, \<fullname\>-vuln-scanner-grype; rendered while config.vulnerabilities.enabled and config.vulnerabilities.images.enabled are true and config.vulnerabilities.images.scanner.tool is grype (the default). Syft and Grype are one program of the release image, quader-grype; no init container. No secret of PostgreSQL, the object store or Valkey and no key ring mounts here, and none of the shared extraEnv, extraEnvFrom, extraVolumes and extraVolumeMounts reaches it. The sizes are the measurement's of 2026-12-11: the imported database is 3.78 GB, its import peaks at about 810 MiB of memory, the detector keeps it open.

| Value | Default and description |
|---|---|
| `vulnScannerGrype.replicaCount` | `2`; ignored when autoscaling.enabled; the capacity is replicas × config.vulnerabilities.images.scanner.slots |
| `vulnScannerGrype.minReadySeconds` | `10` |
| `vulnScannerGrype.revisionHistoryLimit` | `5` |
| `vulnScannerGrype.strategy.type` | `RollingUpdate` |
| `vulnScannerGrype.strategy.rollingUpdate.maxSurge` | `1` |
| `vulnScannerGrype.strategy.rollingUpdate.maxUnavailable` | `0` |
| `vulnScannerGrype.terminationGracePeriodSeconds` | `60`; an analysis still running at the shutdown timeout is killed and put off by the worker without an attempt |
| `vulnScannerGrype.spool.sizeLimit` | `16Gi`; the analyses: per slot the largest image (config.vulnerabilities.images.max\_image\_size) plus 64 MiB, validated, and the layers Syft unpacks beside it, checked per image (spool\_too\_small) |
| `vulnScannerGrype.resources.requests.cpu` | `500m` |
| `vulnScannerGrype.resources.requests.memory` | `1Gi` |
| `vulnScannerGrype.resources.requests.ephemeral-storage` | `4Gi`; an image and its unpacked layers on the node's disk |
| `vulnScannerGrype.resources.limits.memory` | `2Gi`; one analysis per slot (config.vulnerabilities.images.memory\_limit is its soft limit) and the detector that keeps the database open |
| `vulnScannerGrype.database` | the container database, the loader of Grype's database |
| `vulnScannerGrype.database.sizeLimit` | `10Gi`; the volume grype-db and the loader's budget: the newest database and the one before it (3.78 GB each on 2026-12-11) and the archive while it is imported; at least 8Gi, validated; follows spool.type |
| `vulnScannerGrype.database.resources.requests.cpu` | `100m` |
| `vulnScannerGrype.database.resources.requests.memory` | `1Gi` |
| `vulnScannerGrype.database.resources.requests.ephemeral-storage` | `4Gi`; one database on the node's disk |
| `vulnScannerGrype.database.resources.limits.memory` | `1536Mi`; the import of the archive peaks at about 810 MiB |
| `vulnScannerGrype.autoscaling.enabled` | `false` |
| `vulnScannerGrype.autoscaling.minReplicas` | `2` |
| `vulnScannerGrype.autoscaling.maxReplicas` | `4` |
| `vulnScannerGrype.autoscaling.targetCPUUtilizationPercentage` | `80` |
| `vulnScannerGrype.autoscaling.targetMemoryUtilizationPercentage` | `0` |
| `vulnScannerGrype.autoscaling.metrics` | `[]` |
| `vulnScannerGrype.autoscaling.behavior` | `{}`; Kubernetes defaults |
| `vulnScannerGrype.podDisruptionBudget.enabled` | `true` |
| `vulnScannerGrype.podDisruptionBudget.maxUnavailable` | `1` |
| `vulnScannerGrype.podDisruptionBudget.minAvailable` | `null` |
| `vulnScannerGrype.podDisruptionBudget.unhealthyPodEvictionPolicy` | `AlwaysAllow` |
| `vulnScannerGrype.topologySpread.enabled` | `true` |
| `vulnScannerGrype.topologySpread.nodeTaintsPolicy` | `Honor` |
| `vulnScannerGrype.topologySpread.zone.maxSkew` | `1` |
| `vulnScannerGrype.topologySpread.zone.whenUnsatisfiable` | `ScheduleAnyway` |
| `vulnScannerGrype.topologySpread.host.maxSkew` | `1` |
| `vulnScannerGrype.topologySpread.host.whenUnsatisfiable` | `DoNotSchedule` |
| `vulnScannerGrype.topologySpreadConstraints` | `[]` |
| `vulnScannerGrype.nodeFailureTolerationSeconds` | `60` |
| `vulnScannerGrype.affinity` | `{}` |
| `vulnScannerGrype.nodeSelector` | `{}` |
| `vulnScannerGrype.tolerations` | `[]` |
| `vulnScannerGrype.priorityClassName` | `""` |
| `vulnScannerGrype.schedulerName` | `""` |
| `vulnScannerGrype.podAnnotations` | `{}` |
| `vulnScannerGrype.podLabels` | `{}` |
| `vulnScannerGrype.extraEnv` | `[]`; the scanner's own; the shared extraEnv does not reach it |

</details>

<details>
<summary>vuln-scanner-trivy Deployment: quader serve --role scanner, Trivy · 45 values</summary>

The analysis of container images for the worker's image scanning with Trivy, \<fullname\>-vuln-scanner-trivy; rendered while config.vulnerabilities.enabled and config.vulnerabilities.images.enabled are true and config.vulnerabilities.images.scanner.tool is trivy. No secret of PostgreSQL, the object store or Valkey and no key ring mounts here, and none of the shared extraEnv, extraEnvFrom, extraVolumes and extraVolumeMounts reaches it.

| Value | Default and description |
|---|---|
| `vulnScannerTrivy.replicaCount` | `2`; ignored when autoscaling.enabled; the capacity is replicas × config.vulnerabilities.images.scanner.slots |
| `vulnScannerTrivy.minReadySeconds` | `10` |
| `vulnScannerTrivy.revisionHistoryLimit` | `5` |
| `vulnScannerTrivy.strategy.type` | `RollingUpdate` |
| `vulnScannerTrivy.strategy.rollingUpdate.maxSurge` | `1` |
| `vulnScannerTrivy.strategy.rollingUpdate.maxUnavailable` | `0` |
| `vulnScannerTrivy.terminationGracePeriodSeconds` | `60`; an analysis still running at the shutdown timeout is killed and put off by the worker without an attempt |
| `vulnScannerTrivy.spool.sizeLimit` | `6Gi`; the analyses, admitted through the budget (sizeLimit minus spool.headroom): per slot the largest image (config.vulnerabilities.images.max\_image\_size) plus 64 MiB, validated |
| `vulnScannerTrivy.resources.requests.cpu` | `500m` |
| `vulnScannerTrivy.resources.requests.memory` | `1Gi` |
| `vulnScannerTrivy.resources.requests.ephemeral-storage` | `1280Mi`; 1 GiB and 256 MiB for the analyser's copy in trivy-bin |
| `vulnScannerTrivy.resources.limits.memory` | `2Gi`; one analyser per slot (config.vulnerabilities.images.memory\_limit is its soft limit); an image that needs more ends this pod's analysis, never a worker |
| `vulnScannerTrivy.database` | the container database, the loader of Trivy's database |
| `vulnScannerTrivy.database.sizeLimit` | `5Gi`; the volume trivy-db and the loader's budget: the newest database and the one before it (1.7 GiB each on 2026-11-21); at least 4Gi, validated; follows spool.type |
| `vulnScannerTrivy.database.resources.requests.cpu` | `50m` |
| `vulnScannerTrivy.database.resources.requests.memory` | `64Mi` |
| `vulnScannerTrivy.database.resources.requests.ephemeral-storage` | `2Gi`; one database on the node's disk |
| `vulnScannerTrivy.database.resources.limits.memory` | `256Mi` |
| `vulnScannerTrivy.autoscaling.enabled` | `false` |
| `vulnScannerTrivy.autoscaling.minReplicas` | `2` |
| `vulnScannerTrivy.autoscaling.maxReplicas` | `4` |
| `vulnScannerTrivy.autoscaling.targetCPUUtilizationPercentage` | `80` |
| `vulnScannerTrivy.autoscaling.targetMemoryUtilizationPercentage` | `0` |
| `vulnScannerTrivy.autoscaling.metrics` | `[]` |
| `vulnScannerTrivy.autoscaling.behavior` | `{}`; Kubernetes defaults |
| `vulnScannerTrivy.podDisruptionBudget.enabled` | `true` |
| `vulnScannerTrivy.podDisruptionBudget.maxUnavailable` | `1` |
| `vulnScannerTrivy.podDisruptionBudget.minAvailable` | `null` |
| `vulnScannerTrivy.podDisruptionBudget.unhealthyPodEvictionPolicy` | `AlwaysAllow` |
| `vulnScannerTrivy.topologySpread.enabled` | `true` |
| `vulnScannerTrivy.topologySpread.nodeTaintsPolicy` | `Honor` |
| `vulnScannerTrivy.topologySpread.zone.maxSkew` | `1` |
| `vulnScannerTrivy.topologySpread.zone.whenUnsatisfiable` | `ScheduleAnyway` |
| `vulnScannerTrivy.topologySpread.host.maxSkew` | `1` |
| `vulnScannerTrivy.topologySpread.host.whenUnsatisfiable` | `DoNotSchedule` |
| `vulnScannerTrivy.topologySpreadConstraints` | `[]` |
| `vulnScannerTrivy.nodeFailureTolerationSeconds` | `60` |
| `vulnScannerTrivy.affinity` | `{}` |
| `vulnScannerTrivy.nodeSelector` | `{}` |
| `vulnScannerTrivy.tolerations` | `[]` |
| `vulnScannerTrivy.priorityClassName` | `""` |
| `vulnScannerTrivy.schedulerName` | `""` |
| `vulnScannerTrivy.podAnnotations` | `{}` |
| `vulnScannerTrivy.podLabels` | `{}` |
| `vulnScannerTrivy.extraEnv` | `[]`; the scanner's own; the shared extraEnv does not reach it |

</details>

<details>
<summary>ClamAV: the clamd container of malware-scanner-clamav and the freshclam container of malware-updater-freshclam · 2 values</summary>

| Value | Default and description |
|---|---|
| `clamav.image` | `docker.io/clamav/clamav-debian:1.5.5_base@sha256:393e35d9bfa0bad89732073c2cff6d9ea73a31bb80d85207672b26fbf29c02de`; the CLAMAV\_IMAGE of tools/versions.env, which a chart test holds it to: ClamAV's own multi-arch image without a database |
| `clamav.pullPolicy` | `IfNotPresent` |

</details>

<details>
<summary>malware-scanner-clamav Deployment: quader serve --role scanner of the kind clamav, clamd beside it · 46 values</summary>

\<fullname\>-malware-scanner-clamav, rendered while config.malware.enabled is true. The quader container reads one blob through the scan listener of packages and hands it to clamd over a Unix socket of the pod; clamd holds the signature database the quader container loaded. No secret of PostgreSQL, the object store or Valkey and no key ring mounts here, and none of the shared extras reaches it.

| Value | Default and description |
|---|---|
| `malwareScannerClamav.replicaCount` | `2`; ignored when autoscaling.enabled; the capacity is replicas × config.malware.scanner.slots |
| `malwareScannerClamav.minReadySeconds` | `10` |
| `malwareScannerClamav.revisionHistoryLimit` | `5` |
| `malwareScannerClamav.strategy.type` | `RollingUpdate` |
| `malwareScannerClamav.strategy.rollingUpdate.maxSurge` | `1` |
| `malwareScannerClamav.strategy.rollingUpdate.maxUnavailable` | `0` |
| `malwareScannerClamav.terminationGracePeriodSeconds` | `60`; a scan still running at the shutdown timeout is answered scanner\_draining and put off by the worker without an attempt |
| `malwareScannerClamav.spool.sizeLimit` | `3Gi`; the quader container's spool; the unpacking reads streams and writes nothing to it |
| `malwareScannerClamav.resources` | the quader container |
| `malwareScannerClamav.resources.requests.cpu` | `250m` |
| `malwareScannerClamav.resources.requests.memory` | `256Mi` |
| `malwareScannerClamav.resources.requests.ephemeral-storage` | `256Mi` |
| `malwareScannerClamav.resources.limits.memory` | `1536Mi`; checked: 64 MiB and 576 MiB for each of config.malware.scanner.slots, the most the unpacking of one artifact holds, must fit config.runtime.memory\_limit\_ratio × this: 1216 of 1305 MiB with two slots; the other 231 MiB are above the Go limit |
| `malwareScannerClamav.clamd.resources.requests.cpu` | `500m` |
| `malwareScannerClamav.clamd.resources.requests.memory` | `1280Mi`; measured: clamd holds 1.0 GiB resident with ClamAV's whole database, 1.1 GiB at its peak |
| `malwareScannerClamav.clamd.resources.requests.ephemeral-storage` | `1Gi` |
| `malwareScannerClamav.clamd.resources.limits.memory` | `2Gi`; at least 1.5Gi, checked: ConcurrentDatabaseReload is off, so a reload does not hold two databases; more for higher config.malware.scanner.slots or scan\_timeout |
| `malwareScannerClamav.database.sizeLimit` | `1Gi`; clamd-db: the version the quader container loaded and the next one while it loads |
| `malwareScannerClamav.clamdTmp.sizeLimit` | `8Gi`; clamd's temporary files; at least slots × (max\_file\_size + max\_scan\_size), checked |
| `malwareScannerClamav.autoscaling.enabled` | `false` |
| `malwareScannerClamav.autoscaling.minReplicas` | `2` |
| `malwareScannerClamav.autoscaling.maxReplicas` | `4` |
| `malwareScannerClamav.autoscaling.targetCPUUtilizationPercentage` | `80` |
| `malwareScannerClamav.autoscaling.targetMemoryUtilizationPercentage` | `0` |
| `malwareScannerClamav.autoscaling.metrics` | `[]` |
| `malwareScannerClamav.autoscaling.behavior` | `{}`; Kubernetes defaults |
| `malwareScannerClamav.podDisruptionBudget.enabled` | `true` |
| `malwareScannerClamav.podDisruptionBudget.maxUnavailable` | `1` |
| `malwareScannerClamav.podDisruptionBudget.minAvailable` | `null` |
| `malwareScannerClamav.podDisruptionBudget.unhealthyPodEvictionPolicy` | `AlwaysAllow` |
| `malwareScannerClamav.topologySpread.enabled` | `true` |
| `malwareScannerClamav.topologySpread.nodeTaintsPolicy` | `Honor` |
| `malwareScannerClamav.topologySpread.zone.maxSkew` | `1` |
| `malwareScannerClamav.topologySpread.zone.whenUnsatisfiable` | `ScheduleAnyway` |
| `malwareScannerClamav.topologySpread.host.maxSkew` | `1` |
| `malwareScannerClamav.topologySpread.host.whenUnsatisfiable` | `DoNotSchedule` |
| `malwareScannerClamav.topologySpreadConstraints` | `[]` |
| `malwareScannerClamav.nodeFailureTolerationSeconds` | `60` |
| `malwareScannerClamav.affinity` | `{}` |
| `malwareScannerClamav.nodeSelector` | `{}` |
| `malwareScannerClamav.tolerations` | `[]` |
| `malwareScannerClamav.priorityClassName` | `""` |
| `malwareScannerClamav.schedulerName` | `""` |
| `malwareScannerClamav.podAnnotations` | `{}` |
| `malwareScannerClamav.podLabels` | `{}` |
| `malwareScannerClamav.extraEnv` | `[]`; the quader container's own; the shared extraEnv does not reach it |

</details>

<details>
<summary>malware-updater-freshclam Deployment: freshclam and quader serve --role scanner of the kind freshclam · 20 values</summary>

\<fullname\>-malware-updater-freshclam, rendered while config.malware.enabled is true and config.malware.database.source is updater. The one pod that reaches ClamAV's network: freshclam fetches whole signed containers, the quader container seeds its directory from the set in use and lists it for the worker, which takes each new set. No credential, no Secret but its TLS pair; an egress policy of the cluster admits it by a label of podLabels.

| Value | Default and description |
|---|---|
| `malwareUpdaterFreshclam.replicaCount` | `1`; at least 1; exempt from highAvailability.enforce: one fetcher per network |
| `malwareUpdaterFreshclam.privateMirror` | `""`; an internal mirror of whole containers instead of ClamAV's network, rendered as PrivateMirror; example: https://clamav-mirror.example.com |
| `malwareUpdaterFreshclam.proxy` | `""`; an HTTP proxy for freshclam, rendered as HTTPProxyServer and HTTPProxyPort; example: http://proxy.example.com:3128 |
| `malwareUpdaterFreshclam.terminationGracePeriodSeconds` | `30` |
| `malwareUpdaterFreshclam.resources` | the quader container |
| `malwareUpdaterFreshclam.resources.requests.cpu` | `50m` |
| `malwareUpdaterFreshclam.resources.requests.memory` | `64Mi` |
| `malwareUpdaterFreshclam.resources.requests.ephemeral-storage` | `64Mi` |
| `malwareUpdaterFreshclam.resources.limits.memory` | `256Mi` |
| `malwareUpdaterFreshclam.freshclam.resources.requests.cpu` | `50m` |
| `malwareUpdaterFreshclam.freshclam.resources.requests.memory` | `128Mi` |
| `malwareUpdaterFreshclam.freshclam.resources.limits.memory` | `512Mi`; TestDatabases no: freshclam does not load the database it fetched |
| `malwareUpdaterFreshclam.database.sizeLimit` | `1Gi`; freshclam-db: the containers (about 110 MiB) and freshclam's temporary copies |
| `malwareUpdaterFreshclam.affinity` | `{}` |
| `malwareUpdaterFreshclam.nodeSelector` | `{}` |
| `malwareUpdaterFreshclam.tolerations` | `[]` |
| `malwareUpdaterFreshclam.priorityClassName` | `""` |
| `malwareUpdaterFreshclam.podAnnotations` | `{}` |
| `malwareUpdaterFreshclam.podLabels` | `{}`; the label an egress policy of the cluster admits for the way to ClamAV's network |
| `malwareUpdaterFreshclam.extraEnv` | `[]`; the quader container's own; the shared extraEnv does not reach it |

</details>

<details>
<summary>The docs search: the subchart quader-docs-search, started on request · 4 values</summary>

docsSearch.enabled renders the chart quader-docs-search of this release as a Deployment of its own, \<release\>-docs-search (one pod of the search with the embedding model and its read-only PostgreSQL with the release's manual), and sets config.agent.docs\_search\_url to its Service, https://\<release\>-docs-search.\<namespace\>.svc:8443/mcp. Every key below enabled is a value of that chart (Helm values › Chart quader-docs-search); its network policy admits the api pods of this release. Quader verifies the pod's certificate with the CA in docsSearch.tls.caKey (ca.crt) of the pod's TLS Secret alone, mounted into Quader's replicas (no Job) and set as config.agent.docs\_search\_ca\_file; trustedCA is not involved.

| Value | Default and description |
|---|---|
| `docsSearch.enabled` | `false`; true: the assistant searches the manual of this release in its own pod |
| `docsSearch.nameOverride` | `docs-search`; the objects are \<release\>-docs-search |
| `docsSearch.tls.certManager.issuerRef.name` | `""`; required with enabled; example: cluster-ca, a CA issuer, which writes ca.crt into the pod's TLS Secret |
| `docsSearch.networkPolicy.ingress.search.from` | `[{podSelector: {matchLabels: {app.kubernetes.io/instance: "{{ .Release.Name }}", app.kubernetes.io/component: api}}}]`; the api pods of this release, which run the assistant |

</details>

<details>
<summary>Quader configuration (rendered to /etc/quader/quader.yaml) · 40 values</summary>

Chart-managed keys (secret file paths, storage.spool.dir) must not be set here. One file serves every Deployment and Job; the role is the container argument --role. The subtree is free-form until the binary emits its JSON Schema (internal/config/schema.json); the keys below are the ones the chart reads itself or that are required.

| Value | Default and description |
|---|---|
| `config.server.base_url` | `""`; required; example: https://quader.example.com |
| `config.server.trusted_proxies` | `[]`; no proxy is trusted, the TCP peer is the client; example: \["10.244.3.17", "10.244.5.9"\] (the addresses of the ingress controller pods, never the whole pod CIDR; a prefix of length 0 is refused) |
| `config.server.forwarded_header` | `x-forwarded-for`; the one header the edge rewrites, x-forwarded-for \| forwarded; the other is never read |
| `config.health.shutdown_drain_delay` | `5s`; default; must exceed the edge's endpoint removal time (0.2 to 1.8 s measured for HAProxy Ingress on the CI runners) |
| `config.log.level` | `info` |
| `config.database.host` | `""`; required; example: quader-db-rw.quader.svc |
| `config.database.port` | `5432` |
| `config.database.name` | `quader` |
| `config.database.ssl_mode` | `verify-full` |
| `config.database.session_host` | `""`; empty = host (the migration Job connects there) |
| `config.valkey.mode` | `sentinel`; sentinel \| endpoint (a managed Valkey's primary endpoint that follows a failover) \| standalone (development only) |
| `config.valkey.sentinel.addresses` | `[]`; required; example: \[quader-valkey-sentinel-0.quader-valkey-sentinel.quader.svc:26379, quader-valkey-sentinel-1.quader-valkey-sentinel.quader.svc:26379, quader-valkey-sentinel-2.quader-valkey-sentinel.quader.svc:26379\] |
| `config.valkey.sentinel.primary_name` | `""`; required; example: quader |
| `config.valkey.sentinel.tls` | `true` |
| `config.valkey.address` | `""`; endpoint and standalone mode only; example: quader-valkey.abc123.ng.0001.euc1.cache.amazonaws.com:6379 (endpoint), quader-valkey.quader.svc:6379 (standalone) |
| `config.valkey.tls.mode` | `verify-full`; verify-full \| verify-ca \| disable |
| `config.valkey.allow_insecure` | `false` |
| `config.storage.connections` | `[{id: default, bucket: "", prefix: quader, region: "", endpoint: "", force_path_style: false, credentials_source: default, role_arn: "", encrypted: false, capacity: ""}]`; The object-store connections: one to eight elements, every blob on every connection that is not draining; the list order is the write order and the read order. A list given in the values replaces this one whole, so an element of it carries only what it sets; the binary has the defaults below. One connection is one element with a bucket. A Secret of a connection (static keys, a provisioner's bucket, region and endpoint, a CA) is an entry of secrets.storageConnections with the element's id; the chart then sets the element's \*\_file keys. Every further key of an element (prefix rules, checksums, server-side encryption, scrub, drain) and the shared client settings (storage.object\_store, storage.replication, storage.reconcile, storage.scrub) are storage.md's. |
| `config.storage.capacity` | the capacity guard, in percent of the smallest stated capacity |
| `config.storage.capacity.warn_percent` | `0`; default: declares nothing, the administrator's level applies (80 until changed); a value here (1 to 100; example: 85) wins and is read-only in Quader |
| `config.storage.capacity.limit_percent` | `0`; default: declares nothing, the administrator's level applies (95 until changed); from it uploads and new cache fills are refused; a value here wins and is read-only |
| `config.storage.upload.max_size` | `10GiB`; must fit the spool |
| `config.metrics.auth` | `none`; none \| static (needs secrets.metricsToken) |
| `config.oci.untagged_manifest_retention` | `0s`; default: declares nothing, the administrator's setting applies (90 days until changed); a value here (whole days; example: 2160h) wins and is read-only in Quader |
| `config.backup` | backup-and-restore.md R-BAK-011 owns these keys; the chart manages manual\_run and the credential and CA file paths of the target |
| `config.backup.target.endpoint` | `""`; AWS resolution; example: https://s3.eu-central-1.amazonaws.com |
| `config.backup.target.region` | `""`; example: eu-central-1 |
| `config.backup.target.bucket` | `""`; required with backup.enabled or restore.enabled; example: quader-backups |
| `config.backup.target.credentials.source` | `default`; default \| webIdentity \| static (secrets.backupTarget) |
| `config.backup.signing.trusted_keys` | `[]`; the public keys a backup may be signed with, each the line quader backup keygen prints (quader-backup-public-key-v1:…); list, verify, retention and the next backup then refuse every other backup, and a restore needs one |
| `config.backup.expected_interval` | `24h`; drives QuaderBackupStale through its gauge; the chart reads it for the window of the alert on a backup that never ran |
| `config.backup.verify_expected_interval` | `24h`; how often backup.verify.schedule verifies; drives QuaderBackupVerifyStale, and the chart reads it for the window of the alert on a target never verified |
| `config.auth.login_page.auto_redirect` | `true`; true: with exactly one OIDC provider the sign-in page goes straight to it; /ui/login?auto\_sign\_in=false still shows the page with the local administrator form. false: the page lists the providers |
| `config.ui.default_locale` | `""`; The installation's language, en or de: what a visitor reads whose browser names no language Quader has. A signed-in reader's saved language and the languages of the browser come first. It also holds for every Bastion's pages. Empty is English. example: de |
| `config.ui.default_theme` | `""`; The installation's theme, cold or warm: the colours of every page whose reader chose no theme of their own, of the sign-in page and of every Bastion's pages. Empty declares nothing: an administrator sets it under Settings, General, or a pipeline with the Terraform resource quader\_default\_theme, and it is warm until set. A theme declared here is read-only in the UI, the API and Terraform. example: cold |
| `config.ui.legal` | The imprint and the privacy notice the installation serves itself (/ui/\<locale\>/legal/imprint and …/privacy), linked at the end of every screen and of the sign-in screen. Markdown, at most 64 KiB per page and language, rendered at start under the README sanitizer: no script, style or SVG, an image becomes a link. The operator answers for what the texts say. A language without a text of its own shows the other one's; a page with neither has no link. Configuration, never a Secret: a change is a rollout. |
| `config.ui.legal.imprint.en` | `""`; example: "Example Operations GmbH\\\\\\nMusterstraße 1\\\\\\n12345 Berlin\\n\\nMail: \<legal@example.com\>" |
| `config.ui.legal.imprint.de` | `""`; example: "Example Operations GmbH\\\\\\nMusterstraße 1\\\\\\n12345 Berlin" |
| `config.ui.legal.privacy.en` | `""`; example: "This installation records the address of every request for 30 days …" |
| `config.ui.legal.privacy.de` | `""`; example: "Diese Installation speichert die Adresse jeder Anfrage 30 Tage …" |

Peers whose trace is continued, so that a Bastion's request and its forward share one trace ID: addresses only the Bastion's pods send from, where they connect without a proxy between them. A listed peer chooses the trace ID of this installation's log and audit records of its requests. Never the ingress controller's, an egress or NAT address other workloads share, or the whole pod CIDR (a client's own trace ID would count). Without it the Bastion's record names the main installation's trace ID as main\_request\_id.

An example of `config.tracing`:

```yaml
tracing:
  trusted_peers: []                 # default; example: ["198.51.100.16/28"]
```

The local administrator's security keys or passkeys: public keys, no Secret. With one or more, the local sign-in needs the password of secrets.breakGlass and an assertion of any one of them, and a key taken out of the list ends the sessions it opened. The page /ui/login/security-key of the installation writes an entry; a key signs in at the host of server.base\_url and the hosts below it only. The default is none: the password alone signs in.

An example of `config.auth.break_glass`:

```yaml
break_glass:
  security_keys:
    - name: safe-a                # example; ^[a-z0-9]+(-[a-z0-9]+)*$, at most 64 characters, unique
      credential_id: Xk3vQ2bN8sWm1pLr7tYc0A   # example; base64url, as the page writes it
      public_key: MFkwEwYHKoZIzj0CAQYIKoZIzj0DAQcDQgAE…   # example; base64 of the SubjectPublicKeyInfo: P-256, Ed25519 or RSA of 2048 to 8192 bits
```

The vulnerability scanning. Every key has a default in the binary and is rendered only when set here; the chart reads three of them: enabled, sources.osv.mode and sources.osv.max\_archive\_size (the worker spool must hold one archive, validated), and stale\_after (the threshold of QuaderVulnerabilityDataStale).

An example of `config.vulnerabilities`:

```yaml
vulnerabilities:
  enabled: true
  enforcement: enforce              # enforce | report
  stale_after: 24h
  sources:
    osv:
      mode: online                  # online | repository | off
      max_archive_size: 1GiB        # at most the worker spool budget (worker.spool.sizeLimit - spool.headroom)
```

The NuGet format. Every key has a default and is rendered only when set here; the settings of one repository (deleteMode, forwardSearch) are in its document, not in this file.

An example of `config.nuget`:

```yaml
nuget:
  archive:
    max_nuspec_bytes: 1MiB          # 1KiB to 1MiB, can only be tightened
    max_entries: 65535              # entries the central directory of a package may declare
    max_uncompressed_bytes: 4GiB    # the sum of the declared sizes of a package
    max_compression_ratio: 100      # 1 to 100, of an entry read into memory
  registration:
    page_size: 64                   # versions per registration page
    inline_below: 128               # a package with fewer visible versions has its pages inlined
  search:
    default_take: 20                # at most max_take
    max_take: 1000
    max_skip: 3000                  # a larger skip answers 400
    virtual_merge_window: 1000      # results per member a virtual repository merges
    remote_result_ttl: 60s          # how long a forwarded search answer is kept, at most 1h
```

System role bindings. The migration Job (quader migrate) applies the list on every install and upgrade and removes the bindings taken out of it; the API and the UI show them read-only. A group that does not exist is created, and the login provider's group sync fills it: a rule of config.auth.oidc.providers.\<id\>.group\_sync must map the IdP group to the same name. A user or service account must exist, or the Job fails. Whoever controls the membership of a declared IdP group holds the role. The default is no declaration.

An example of `config.authz`:

```yaml
authz:
  role_bindings:
    - role: admin                   # example: admin | security-admin | auditor | repository-admin | webhook-admin
      group: gh-example-platform-admins   # exactly one of group, user, service_account
    - role: auditor                 # example: reads every repository's metadata and the configuration, changes nothing
      group: gh-example-platform-auditors
```

GitLab CI OIDC federation. Every key has a default and is rendered only when set here. ci.issuers declares GitLab instances as trusted CI issuers: the migration Job applies the list on every install and upgrade (an issuer taken out of it is disabled, not deleted), the API and the UI show them read-only with source "configuration", and their mappings are managed through the API.

An example of `config.ci`:

```yaml
ci:
  token:
    default_ttl: 15m                # lifetime of a CI token that asks for none
    max_ttl: 1h                     # at most auth.tokens.cit.max_ttl (6h), or the pod does not start
    min_ttl: 30s
  exchange:
  enabled: true
    expose_reason: true             # false leaves the reason out of the 400 answers
    rate_limit:
      per_client_ip_per_minute: 600 # cluster-wide
      per_client_ip_burst: 100
      per_subject_per_minute: 300   # per issuer and project, cluster-wide
      per_subject_burst: 100
      exempt_cidrs: []              # example: ["10.20.0.0/16"], a runner network behind NAT
  signing_keys:
    max_stale: 24h                  # older key sets fail closed with 503
  mappings:
    max_per_issuer: 1000            # mappings of one issuer, all tiers
    max_per_project: 100            # of one project's tier on one issuer, at most max_per_issuer
  replay:
    retention_after_expiry: 15m     # counted from exp plus 5m, the largest clock skew; at least 1m
  issuers:
    - name: gitlab-main             # example: ^[a-z0-9][a-z0-9._-]{1,63}$
      kind: gitlab                  # gitlab, github, bitbucket, or generic with recipe: (ci-federation.md R-CI-031)
      issuer: https://gitlab.example.com   # example: https, exactly the iss of the ID tokens
      public_issuer: false          # example: the organization's own CI, an internal GitLab; default true
      available_to_projects: true   # example: the Owners of projects may use it for their mappings; default false
      allowed_audiences: ["https://packages.example.com"]   # without it the base URL and npm:<host name>
      ca_bundle_ref: file:/var/run/secrets/gitlab-ca/ca.crt  # example: an instance behind a private CA
```

The signatures on artifacts. Every key has a default and is rendered only when set here; the chart reads enabled, which renders the four QuaderSignature\* alerts. The anchors are declared in signatures.anchors (below trustedCA), never here.

An example of `config.signatures`:

```yaml
signatures:
  enabled: true                     # false: no signature is detected, checked or shown; the stored rows stay
  max_object_size: 256KiB           # largest signature object read, at most 1MiB
  trust_root:
    refresh: true                   # false: the release's snapshot of the public Sigstore root (no internet)
    url: https://tuf-repo-cdn.sigstore.dev   # or a TUF mirror of your own, https only
```

Quader's signing identity. Every key has a default and is rendered only when set here; the chart reads enabled, which renders the four QuaderSigning\* alerts. The identity's files are the chart's (signing.identity below).

An example of `config.signing`:

```yaml
signing:
  enabled: true                     # false: Quader signs nothing, also with an identity
  identity:
    reload_interval: 1m             # how often a worker reads the identity's files again, 1s to 1h
    announce_period: 10m            # how long a new identity is listed before it signs; 0s: current at once
```

An example of `config.system`:

```yaml
system:                               # operations-and-observability.md R-OPS-1080
  # The daily look at the public chart repository for a newer version of Quader, shown on the dashboard: daily or never. Unset, an
  # administrator's switch under Settings, General, applies, which is on until changed. The request names neither this installation
  # nor its version; never sends none.
  release_check: never                                                      # example
  release_index_url: https://guided-traffic.github.io/quader/index.yaml     # default; or a mirror's index
```

</details>

<details>
<summary>TLS on Quader's own listeners · 31 values</summary>

Every kind of pod (api, packages, worker, vuln-scanner-grype or vuln-scanner-trivy, malware-scanner-clamav, malware-updater-freshclam) has a pair and a name of its own: \<fullname\>-\<kind\>.\<namespace\>.svc, and \<fullname\>-ops.\<namespace\>.svc for the scrape. With tls.certManager the chart renders a cert-manager Certificate per kind into the Secret \<fullname\>-tls-\<kind\>; tls.existingSecrets names an existing Secret per kind instead. A pod mounts its kind's Secret only, as a directory volume without subPath, so a rotated Secret reaches its pods through the kubelet's atomic swap and the process reloads the files (tls.reloadInterval). tls.\* configures the default client listener :8080 and the operations listener :8081; each entry of endpoints carries its own tls block.

| Value | Default and description |
|---|---|
| `tls.enabled` | `true`; false = plain HTTP inside the cluster |
| `tls.existingSecrets` | empty = the cert-manager Certificates below; else an existing Secret per kind with tls.crt, tls.key and ca.crt, one CA for all, a different Secret for each kind; the chart never creates them |
| `tls.existingSecrets.api` | `""`; example: quader-tls-api (names \<fullname\>-api.\<namespace\>.svc and \<fullname\>-ops.\<namespace\>.svc, usage server auth) |
| `tls.existingSecrets.packages` | `""`; example: quader-tls-packages (\<fullname\>-packages.\<namespace\>.svc and the ops name, server auth) |
| `tls.existingSecrets.worker` | `""`; example: quader-tls-worker (\<fullname\>-worker.\<namespace\>.svc and the ops name, server auth and client auth) |
| `tls.existingSecrets.vuln-scanner-grype` | `""`; example: quader-tls-vuln-scanner-grype (\<fullname\>-vuln-scanner-grype.\<namespace\>.svc and the ops name, server auth and client auth); needed while the image scanning is on with Grype (the default tool) |
| `tls.existingSecrets.vuln-scanner-trivy` | `""`; example: quader-tls-vuln-scanner-trivy (\<fullname\>-vuln-scanner-trivy.\<namespace\>.svc and the ops name, server auth and client auth); needed while the image scanning is on with Trivy |
| `tls.existingSecrets.malware-scanner-clamav` | `""`; example: quader-tls-malware-scanner-clamav (\<fullname\>-malware-scanner-clamav.\<namespace\>.svc and the ops name, server auth and client auth); needed while the malware scanning is on |
| `tls.existingSecrets.malware-updater-freshclam` | `""`; example: quader-tls-malware-updater-freshclam (\<fullname\>-malware-updater-freshclam.\<namespace\>.svc and the ops name, server and client auth) |
| `tls.certManager` | the Certificate per kind the chart renders while existingSecrets is empty: \<fullname\>-tls-\<kind\> |
| `tls.certManager.issuerRef.kind` | `ClusterIssuer`; ClusterIssuer \| Issuer (an Issuer of the release namespace) |
| `tls.certManager.issuerRef.name` | `""`; required with tls.enabled unless existingSecrets names a Secret per kind; example: cluster-ca |
| `tls.certManager.issuerRef.group` | `cert-manager.io` |
| `tls.certManager.duration` | `2160h`; 90 days |
| `tls.certManager.renewBefore` | `720h`; 30 days |
| `tls.certManager.privateKey` | always ECDSA, and a renewal changes the key too; for an issuer that signs RSA requests only, bring the pairs in existingSecrets |
| `tls.certManager.privateKey.size` | `256`; 256 \| 384 |
| `tls.certManager.extraDnsNames` | `[]`; names every pair carries besides its kind's, for a client that reaches a pod by port-forward; no check of the chart relies on them; example: \[localhost\] |
| `tls.certManager.extraIpAddresses` | `[]`; example: \[127.0.0.1\] |
| `tls.minVersion` | `"1.2"`; "1.2" \| "1.3" (server.tls.min\_version) |
| `tls.reloadInterval` | `10s`; content poll of the mounted files (server.tls.reload\_interval) |
| `tls.clientCA` | optional mutual TLS: the edge must present a client certificate |
| `tls.clientCA.secretName` | `""`; empty = no client certificates requested; example: quader-edge-ca |
| `tls.clientCA.key` | `ca.crt`; key of the CA bundle in that Secret |
| `tls.clientCA.auth` | `require`; require \| verify\_if\_given (server.tls.client\_auth) |
| `tls.clientCA.dnsNames` | `[]`; empty = every certificate of the CAs; example: \[edge.example.com, "\*.edge.example.com"\] (one of the certificate's DNS names must match, server.tls.client\_dns\_names) |
| `tls.clientCA.crlSecretName` | `""`; empty = no revocation list is read; example: quader-edge-crl, or the Secret of secretName (server.tls.client\_crl\_file) |
| `tls.clientCA.crlKey` | `ca.crl`; key of the CAs' revocation lists in that Secret: PEM with any number of lists, or one list in DER |
| `tls.backendTLSPolicy` | Gateway API: how the Gateway verifies quader (needs the BackendTLSPolicy CRD) |
| `tls.backendTLSPolicy.enabled` | `false` |
| `tls.backendTLSPolicy.caConfigMapName` | `""`; required when enabled; example: quader-tls-ca (a ConfigMap with ca.crt: Gateway API takes no Secret here); each policy verifies its Service's kind name |

</details>

<details>
<summary>Existing Secrets (the chart never creates one) · 49 values</summary>

| Value | Default and description |
|---|---|
| `secrets.database.existingSecret` | `""`; required; example: quader-db-app (CloudNativePG application Secret) |
| `secrets.database.usernameKey` | `username` |
| `secrets.database.passwordKey` | `password` |
| `secrets.databaseMigration.existingSecret` | `""`; empty = single-role mode; example: quader-db-owner |
| `secrets.databaseMigration.usernameKey` | `username` |
| `secrets.databaseMigration.passwordKey` | `password` |
| `secrets.databaseBackup.existingSecret` | `""`; empty = secrets.database; the backup pods only; example: quader-db-backup (the login of database.backup\_role) |
| `secrets.databaseBackup.usernameKey` | `username` |
| `secrets.databaseBackup.passwordKey` | `password` |
| `secrets.databaseCA.existingSecret` | `""`; example: quader-db-ca (only ca.crt is projected) |
| `secrets.databaseCA.key` | `ca.crt` |
| `secrets.databaseClientCert.existingSecret` | `""`; no client certificate |
| `secrets.databaseClientCert.certKey` | `tls.crt` |
| `secrets.databaseClientCert.keyKey` | `tls.key` |
| `secrets.storageConnections` | `[]`; The Secrets of the object-store connections: one entry per connection of config.storage.connections that needs one, by its id. Each field mounts a projection of its Secret at /var/run/secrets/quader/s3-\<id\>\[-location\|-ca\|-backup\|-journal\]/ in the pods that read it and sets the element's \*\_file keys, which config must then not set. no Secret: workload identity, the bucket in config; example: |
| `secrets.objectStoreProxy` | The credential of the object store's proxy, config.storage.object\_store.http.proxy\_url: one line user:password, which every pod that opens a connection sends to that proxy alone as Proxy-Authorization: Basic. Mounted at /var/run/secrets/quader/object-store-proxy/credentials; a rotated Secret applies within a second of the file changing. |
| `secrets.objectStoreProxy.existingSecret` | `""`; empty = a proxy without authentication, or none; example: quader-s3-proxy |
| `secrets.objectStoreProxy.key` | `credentials` |
| `secrets.valkey.existingSecret` | `""`; required; example: quader-valkey |
| `secrets.valkey.usernameKey` | `username`; empty = the "default" user, the file is not mounted |
| `secrets.valkey.passwordKey` | `password` |
| `secrets.valkeySentinel.existingSecret` | `""`; Sentinels without authentication; example: quader-valkey-sentinel |
| `secrets.valkeySentinel.usernameKey` | `""`; empty = no Sentinel user, the file is not mounted |
| `secrets.valkeySentinel.passwordKey` | `password` |
| `secrets.backupTarget.existingSecret` | `""`; required with config.backup.target.credentials.source static while backup.enabled or restore.enabled; the backup pods, and the verify and restore pods while backupTargetReader is empty |
| `secrets.backupTarget.accessKeyIdKey` | `access-key-id` |
| `secrets.backupTarget.secretAccessKeyKey` | `secret-access-key` |
| `secrets.backupTarget.sessionTokenKey` | `""`; empty = no session token |
| `secrets.backupTargetReader` | with credentials.source static: a key of the target that may read only ('s target reader), for the verify CronJob and the restore Job; empty = secrets.backupTarget |
| `secrets.backupTargetReader.existingSecret` | `""`; example: quader-backup-target-reader |
| `secrets.backupTargetReader.accessKeyIdKey` | `access-key-id` |
| `secrets.backupTargetReader.secretAccessKeyKey` | `secret-access-key` |
| `secrets.backupTargetReader.sessionTokenKey` | `""`; empty = no session token |
| `secrets.backupTargetCA.existingSecret` | `""`; empty = the system trust store; the backup and restore pods only; example: quader-backup-target-tls. Renders backup.target.ca\_file |
| `secrets.backupTargetCA.key` | `ca.crt` |
| `secrets.valkeyCA.existingSecret` | `""`; empty = system roots; example: quader-valkey-ca |
| `secrets.valkeyCA.key` | `ca.crt` |
| `secrets.valkeyClientCert.existingSecret` | `""`; no client certificate; needed while Valkey keeps tls-auth-clients yes |
| `secrets.valkeyClientCert.certKey` | `tls.crt` |
| `secrets.valkeyClientCert.keyKey` | `tls.key` |
| `secrets.oidc` | `[]`; no client secrets; mounted in api pods only. Each entry mounts the Secret at /var/run/secrets/quader/oidc-\<providerId\>/ and renders client\_secret\_file of that provider; the provider itself is config.auth.oidc.providers.\<providerId\> |
| `secrets.ciProviders` | `[]`; no app secret; mounted in api pods only. Each entry mounts the Secret at /var/run/secrets/quader/ci-provider-\<name\>/ and renders client\_secret\_file of the entry of config.ci.providers with that name |
| `secrets.upstreamAccounts` | `{}`; The accounts of the registries of the built-in project upstream, by the key Admin area › Upstream registries shows (docker-hub, quay, ghcr, gitlab, npmjs, ..., scanner-trivy). Each entry projects its Secret into the api, packages and worker pods at /var/run/secrets/quader/upstream-accounts/\<key\>/ and renders config.repositories.upstream\_accounts.\<key\>, which the migration Job applies and the admin page shows read-only. The files are read at every use, so a changed Secret reaches every pod within 2 minutes without a restart; a Secret or key that does not exist fails that registry's fetches with 502 upstream\_secret\_unavailable and starts every pod. Whoever can read the registry pulls with its account: give it one that reads public content only. no account from the values; example: |
| `secrets.breakGlass.existingSecret` | `""`; empty = no local administrator; a name turns it on, unless config.auth.break\_glass.enabled says false; example: quader-break-glass. api pods only |
| `secrets.breakGlass.key` | `password`; plaintext (at least 20 characters) or an Argon2id PHC hash |
| `secrets.encryption.existingSecret` | `""`; required; example: quader-encryption-keys |
| `secrets.encryption.keys` | `[]`; required; ordered, first = active; example: \[2026-10.key, 2026-04.key\] |
| `secrets.metricsToken.existingSecret` | `""`; needed with config.metrics.auth static |
| `secrets.metricsToken.key` | `token` |

An example of `secrets.storageConnections`:

```yaml
- connectionId: default            # the id of an element of config.storage.connections
  existingSecret: quader-s3        # the static keys (credentials_source static), or an S3 provisioner's Secret when a *Key is set; api, packages, worker, restore and post-restore pods
  accessKeyIdKey: access-key-id    # example (provisioner Secret): AWS_ACCESS_KEY_ID
  secretAccessKeyKey: secret-access-key   # example (provisioner Secret): AWS_SECRET_ACCESS_KEY
  sessionTokenKey: ""              # empty = no session token
  bucketKey: ""                    # example (provisioner Secret): S3_BUCKET; set = the element's bucket_file, and the element has no bucket
  regionKey: ""                    # example: S3_REGION; set = region_file
  endpointKey: ""                  # example: S3_ENDPOINT (a host without scheme, which Quader reaches over https); set = endpoint_file
  ca:                              # the connection's ca_file, its whole trust store; empty = the outbound trust store, or trustedCA with useForObjectStore
    existingSecret: ""             # example: internal-truststore
    key: ca.crt
  backupSource:                    # the backup pods only, in place of existingSecret: a login that may only read this connection (s3:GetObject, and s3:ListBucket so that a missing copy is told from a refused one, R-BAK-015), its element of backup.source.connections; required with credentials_source static while backup.enabled
    existingSecret: ""             # example: quader-s3-read
    accessKeyIdKey: access-key-id
    secretAccessKeyKey: secret-access-key
  journalReader:                   # the restore and post-restore Jobs only, with their journalCredentials.source static: a login that lists the object versions of this connection (s3:ListBucketVersions, R-HA-023); required then in the entry of every connection without drain
    existingSecret: ""             # example: quader-s3-versions
    accessKeyIdKey: access-key-id
    secretAccessKeyKey: secret-access-key
```

An example of `secrets.oidc`:

```yaml
- providerId: corp                 # the ID of a provider in config.auth.oidc.providers ([a-z0-9-], at most 32)
  existingSecret: quader-oidc-corp
  key: client-secret
```

An example of `secrets.ciProviders`:

```yaml
- name: github                     # the name of an entry of config.ci.providers that has a client_id
  existingSecret: quader-ci-github
  key: client-secret
```

An example of `secrets.upstreamAccounts`:

```yaml
docker-hub:
  existingSecret: quader-upstream-docker-hub
  authMode: basic                  # default; basic: a username and a password or access token (the OCI registries) | bearer: a token alone (npm)
  usernameKey: username            # default; basic only
  passwordKey: token               # default password; the password or the access token
```

</details>

<details>
<summary>Trusted CA bundle · 4 values</summary>

The CA certificates every outbound TLS connection trusts besides the system roots (upstreams, OIDC issuers, GitLab, webhooks). Mounted at /etc/quader/ca/ into every pod of the release (roles, migration, backup, restore and post-restore Jobs) without subPath, so a rotated source reaches the pods and the binary reloads the files within 60 s. PostgreSQL never uses it: the database connection trusts secrets.databaseCA only.

| Value | Default and description |
|---|---|
| `trustedCA.existingSecret` | `""`; empty = no bundle; at most one of existingSecret and existingConfigMap; example: corp-ca-bundle |
| `trustedCA.existingConfigMap` | `""`; example: corp-ca-bundle (a trust-manager Bundle target) |
| `trustedCA.keys` | `[ca-bundle.crt]`; the files of the source that are mounted, each a PEM bundle; they are added to config.proxy.outbound.tls.ca\_files |
| `trustedCA.useForObjectStore` | `false`; true also sets the ca\_file of every connection without a ca of its own in secrets.storageConnections to the one file of keys, for an S3-compatible store with a private CA; then it is that store's whole trust store |

</details>

<details>
<summary>Trust anchors of the signatures on artifacts</summary>

Who the installation trusts as a signer, beside the shipped anchors and those an administrator adds in the UI. The chart renders the list into config.signatures.anchors; the migration Job (quader migrate) applies it on every install and upgrade with the scope configuration, removes an anchor taken out of it, and fails with the anchor's key and the reason when its material does not pass the checks. The API and the UI show these anchors read-only. Each entry has a key (^\[a-z0-9\]+(-\[a-z0-9\]+)\*$, at most 64 characters, unique), a title (1 to 128 characters, the name shown at a signature), a kind (ca \| openpgp \| public-key \| sigstore) and exactly the block of its kind. The material is public: inline, or \<member\>From.configMapKeyRef naming a key of a ConfigMap in the release namespace, which only the migration Job mounts, read-only, at /etc/quader/signature-anchors/\<key\>/. A Secret is not accepted. With migrations.mode disabled, whoever runs quader migrate provides those files. The default is no declaration; the tuning keys of the signatures are under config.signatures.

An example of `signatures`:

```yaml
signatures:
  anchors:
    - key: gitlab-ci-signing          # the private CA that signs the CI's images and packages
      title: GitLab CI signing CA
      kind: ca
      ca:
        certificatesFrom:             # or certificates: inline PEM, 1 to 16 certificates
          configMapKeyRef: {name: ci-signing-ca, key: ca.crt}
        use: codeSigning              # codeSigning (when left out) | timestamping (a timestamp authority's root, never a signer)
        subject: {O: Example GmbH}    # optional: attributes O, OU, CN, C the signer's certificate must carry exactly
        subjectAltNames: []           # optional: RE2 patterns, one of which an alternative name of the signer must match
    - key: release-key                # an OpenPGP key that signs Debian repositories or files
      title: Release signing key
      kind: openpgp
      openpgp:
        keysFrom:                     # or keys: inline, 1 to 32 armored public certificates
          configMapKeyRef: {name: release-keys, key: release.asc}
    - key: npm-mirror-keys            # raw public keys, such as an npm registry's signing keys
      title: npm mirror signing keys
      kind: public-key
      publicKey:
        keys:                         # 1 to 32
          - pem: |                    # or pemFrom.configMapKeyRef
              -----BEGIN PUBLIC KEY-----
              ...
              -----END PUBLIC KEY-----
            keyid: "SHA256:jl3bwswu80PjjokCgh0o2w5c2U4LhQAE57gj9cz1kzA"   # optional: npm's keyid
            expires: "2027-01-01T00:00:00Z"   # optional: when the key stops signing, RFC 3339
    - key: own-sigstore               # a Sigstore identity: who signed keyless, under which issuer
      title: Own Sigstore
      kind: sigstore
      sigstore:
        issuer: https://gitlab.example.com
        identityPattern: "^https://gitlab.example.com/platform/.+//\\.gitlab-ci\\.yml@refs/heads/main$"   # or identity: an exact value
        trustRoot: own                # public: the shipped public Sigstore root (when no trusted root is given) | own: a private Sigstore's
        trustedRootFrom:              # or trustedRoot: inline trusted_root.json, at most 512 KiB
          configMapKeyRef: {name: own-sigstore-root, key: trusted_root.json}
```

</details>

<details>
<summary>Bastions declared in the values · 1 value</summary>

A Bastion registration that exists because the values say so, also after a fresh database. The chart renders the list into config.bastions.declared; the migration Job (quader migrate) applies it on every install and upgrade: it creates a missing registration, makes its description, egress and token follow the entry, replaces the token when the Secret holds another value (a rotation is a change of the Secret and a rollout), and of a registration taken out of the list revokes the declared token and keeps the registration. Limits, presets, switches and tokens issued on the screen stay an administrator's; after a fresh database they are the registration's defaults again. The Bastions page shows the entry's members read-only. The token comes from an existing Secret of the release namespace: the same value the Bastion's chart reads from secrets.mainToken. Only the migration Job mounts it, read-only, at /var/run/secrets/quader/bastion-tokens/\<name\>/token; the database keeps its hash, as it does of every token. The value is a Bastion token (qdr\_bst\_, 57 characters with its checksum); a random string of a secret generator is refused, because the Bastion and the main installation both check the format before anything else. Make one with `quader admin bastion token generate` (needs no database: kubectl exec into an api pod, or run the image) or with the Bastions page's Issue token, and put it into the Secret of both releases. A missing Secret or a value that is not a Bastion token stops the migration Job with the entry's name. With migrations.mode disabled, whoever runs quader migrate provides the file.

| Value | Default and description |
|---|---|
| `bastions.declared` | `[]`; no declaration; example: |

An example of `bastions.declared`:

```yaml
- name: partners                   # the registration's name: ^[a-z][a-z0-9-]{0,19}$, unique
  description: Partner access      # optional
  egress: [10.252.0.0/16]          # the networks the Bastion connects from, CIDR or single addresses; optional
  token:
    existingSecret: quader-bastion-token   # required; the Secret the Bastion's chart names in secrets.mainToken
    key: token                     # default token
```

</details>

<details>
<summary>SCIM provisioning · 2 values</summary>

The identity provider (Entra ID, Okta) creates, disables and deletes users and fills its groups at \<base\_url\>/api/v1/scim/v2 with the token of the SCIM connector, the service account scim that the migration Job creates while config.auth.scim.enabled is true (with config.auth.scim.login\_provider, link\_by and external\_id\_claim). Its token is issued on Admin area \> Settings \> Authentication, or declared here: an existing Secret of the release namespace whose key holds a service-account token (qdr\_sat\_, 57 characters with its checksum; make one with `quader admin scim token generate`, which needs no database). Only the migration Job mounts it, read-only, at /var/run/secrets/quader/scim-token/token; the database keeps its hash. Declared, it is the connector's one token: the settings page issues none, a new value in the Secret replaces it at the next rollout, and taking the Secret out of the values revokes it. A missing Secret or a value that is not a service-account token stops the migration Job naming auth.scim.token\_file.

| Value | Default and description |
|---|---|
| `scim.token.existingSecret` | `""`; empty = the token is issued on the settings page; example: quader-scim-token |
| `scim.token.key` | `token`; default token |

</details>

<details>
<summary>Quader's signing identity · 12 values</summary>

One identity per installation: a key with a code-signing certificate of your CA, with which Quader signs as a registry and issues its attestations. At most one source. The Secret (tls.crt: the leaf and its intermediates, tls.key: the key, ca.crt: the root) reaches the worker pods only, mounted at /var/run/secrets/quader/signing/; config.signing.identity.cert\_file, key\_file and ca\_file are set by the chart. A renewal reaches the workers without a restart and is announced before it signs (config.signing.identity.announce\_period). Without either source an administrator creates the identity in the admin area (Admin area › Settings › Signatures). The tuning keys are under config.signing.

| Value | Default and description |
|---|---|
| `signing.identity.existingSecret` | `""`; example: quader-signing (tls.crt: leaf and intermediates, tls.key: ECDSA P-256 or P-384, ca.crt: the root, whose own key may be RSA; code signing, a URI as alternative name) |
| `signing.identity.certManager` | the Certificate \<fullname\>-signing the chart renders while issuerRef.name is set |
| `signing.identity.certManager.issuerRef.kind` | `ClusterIssuer`; ClusterIssuer \| Issuer (an Issuer of the release namespace) |
| `signing.identity.certManager.issuerRef.name` | `""`; empty = no Certificate; example: code-signing |
| `signing.identity.certManager.issuerRef.group` | `cert-manager.io` |
| `signing.identity.certManager.commonName` | `Quader signing` |
| `signing.identity.certManager.subject` | `{}`; example: {organizations: \[Example GmbH\], countries: \[DE\]} |
| `signing.identity.certManager.uris` | `[]`; besides config.server.base\_url, which is always the first; example: \[https://quader.example.com/signing\] |
| `signing.identity.certManager.duration` | `2160h`; 90 days |
| `signing.identity.certManager.renewBefore` | `720h`; 30 days |
| `signing.identity.certManager.privateKey` | rotationPolicy is Always: a renewal changes the key too |
| `signing.identity.certManager.privateKey.size` | `256`; 256 \| 384; always ECDSA; npm signs with 256 alone, 384 leaves local npm packages unsigned |

</details>

<details>
<summary>Monitoring (the ServiceMonitor and the alerts of the chart) · 13 values</summary>

| Value | Default and description |
|---|---|
| `metrics.serviceMonitor.enabled` | `false`; needs the Prometheus operator's CRDs |
| `metrics.serviceMonitor.namespace` | `""`; release namespace; with tls.enabled it must be the release namespace, because the CA Secret is read from the ServiceMonitor's namespace |
| `metrics.serviceMonitor.interval` | `30s` |
| `metrics.serviceMonitor.scrapeTimeout` | `10s` |
| `metrics.serviceMonitor.labels` | `{}`; example: {release: kube-prometheus-stack} |
| `metrics.serviceMonitor.relabelings` | `[]`; appended after the fixed role and pool relabelings |
| `metrics.serviceMonitor.metricRelabelings` | `[]` |
| `metrics.prometheusRule.enabled` | `false`; needs the Prometheus operator's CRDs |
| `metrics.prometheusRule.labels` | `{}`; example: {release: kube-prometheus-stack} |
| `metrics.prometheusRule.disabledAlerts` | `[]`; example: \[QuaderVulnerabilitySyncFailing\] |
| `metrics.prometheusRule.baseBackupTimestamp` | `max(barman_cloud_cloudnative_pg_io_last_available_backup_timestamp{namespace="{{ .Release.Namespace }}"})`; With config.backup.recovery\_window declared: a PromQL expression, rendered as a template, for the UNIX time of PostgreSQL's newest base backup, 0 when there is none. One alert fires when it is older than the window, one when it has no value. The default reads the Barman Cloud plugin of CloudNativePG, whose PostgreSQL pods your Prometheus must scrape; "" renders neither alert. example: max(cnpg\_collector\_last\_available\_backup\_timestamp{namespace="quader"}) for the operator's own backups without the plugin |
| `metrics.prometheusRule.firstRecoverabilityPoint` | `max by (pod) (barman_cloud_cloudnative_pg_io_first_recoverability_point{namespace="{{ .Release.Namespace }}"})`; With config.backup.recovery\_window declared: a PromQL expression, rendered as a template, for the UNIX time of the oldest point PostgreSQL can be recovered to, one series per PostgreSQL pod, 0 when there is none. One alert fires when the point moved forward and is younger than the window, one when it has no value. The default reads the Barman Cloud plugin of CloudNativePG (read at v0.15.1); "" renders neither alert. |
| `metrics.prometheusRule.extraRules` | `[]`; appended after the alerts of the chart |

</details>

<details>
<summary>Network policy: ingress rules only, one policy per Deployment, each rule with its port · 4 values</summary>

No egress value exists: the chart renders no egress rule and no policy for pods it does not deploy.

| Value | Default and description |
|---|---|
| `networkPolicy.enabled` | `true`; every Deployment accepts only the ports it opens, from the listed peers; the migration Job accepts nothing |
| `networkPolicy.ingress.http.from` | `[]`; empty = port 8080 from anywhere, so the ingress controller works wherever it runs; example: \[{namespaceSelector: {matchLabels: {kubernetes.io/metadata.name: traefik}}}\] |
| `networkPolicy.ingress.ops.from` | `[{namespaceSelector: {matchLabels: {kubernetes.io/metadata.name: monitoring}}}]`; port 8081 (probes, metrics) only from the monitoring namespace and probeCIDRs |
| `networkPolicy.ingress.probeCIDRs` | `[]`; most CNIs exempt kubelet probes; where one does not, list the node CIDRs; example: \["10.0.0.0/16"\] |

</details>

<details>
<summary>Pod identity and security · 16 values</summary>

| Value | Default and description |
|---|---|
| `serviceAccount.create` | `true` |
| `serviceAccount.name` | `""`; \<fullname\> |
| `serviceAccount.annotations` | `{}`; example (IRSA): {eks.amazonaws.com/role-arn: "arn:aws:iam::123456789012:role/quader-s3"} |
| `serviceAccount.automountServiceAccountToken` | `false`; quader never calls the Kubernetes API |
| `podSecurityContext.runAsNonRoot` | `true` |
| `podSecurityContext.runAsUser` | `65532`; null on OpenShift (restricted-v2 assigns the UID) |
| `podSecurityContext.runAsGroup` | `65532`; null on OpenShift |
| `podSecurityContext.fsGroup` | `65532`; null on OpenShift |
| `podSecurityContext.fsGroupChangePolicy` | `OnRootMismatch` |
| `podSecurityContext.seccompProfile.type` | `RuntimeDefault` |
| `securityContext.allowPrivilegeEscalation` | `false` |
| `securityContext.privileged` | `false` |
| `securityContext.readOnlyRootFilesystem` | `true` |
| `securityContext.runAsNonRoot` | `true` |
| `securityContext.capabilities.drop` | `[ALL]` |
| `securityContext.seccompProfile.type` | `RuntimeDefault` |

</details>

<details>
<summary>Volumes (nothing ReadWriteMany, nothing persistent) · 8 values</summary>

| Value | Default and description |
|---|---|
| `spool.type` | `emptyDir`; emptyDir \| ephemeral |
| `spool.sizeLimit` | `20Gi`; api.spool, packages.spool and worker.spool override it |
| `spool.headroom` | `2GiB`; sizeLimit - headroom = storage.spool.max\_bytes |
| `spool.medium` | `""`; node disk; "Memory" counts against the memory limit |
| `spool.ephemeral.storageClassName` | `""`; cluster default |
| `spool.ephemeral.size` | `50Gi`; used with type ephemeral |
| `spool.ephemeral.accessModes` | `[ReadWriteOnce]`; ReadWriteOnce \| ReadWriteOncePod; nothing else validates |
| `tmp.sizeLimit` | `1Gi`; /tmp under readOnlyRootFilesystem |

</details>

<details>
<summary>Probes · 19 values</summary>

| Value | Default and description |
|---|---|
| `probes.startup.enabled` | `true` |
| `probes.startup.path` | `/healthz` |
| `probes.startup.periodSeconds` | `2` |
| `probes.startup.timeoutSeconds` | `2` |
| `probes.startup.failureThreshold` | `60`; 2 minutes to bind the listeners |
| `probes.startup.custom` | `{}`; replaces the generated probe |
| `probes.liveness.enabled` | `true` |
| `probes.liveness.path` | `/healthz` |
| `probes.liveness.periodSeconds` | `10` |
| `probes.liveness.timeoutSeconds` | `3` |
| `probes.liveness.failureThreshold` | `6` |
| `probes.liveness.custom` | `{}` |
| `probes.readiness.enabled` | `true` |
| `probes.readiness.path` | `/readyz` |
| `probes.readiness.periodSeconds` | `5` |
| `probes.readiness.timeoutSeconds` | `3` |
| `probes.readiness.failureThreshold` | `2`; the process debounces its checks (health.failure\_threshold); the second failure covers a probe lost on the way |
| `probes.readiness.successThreshold` | `1` |
| `probes.readiness.custom` | `{}` |

</details>

<details>
<summary>Exposure · 38 values</summary>

| Value | Default and description |
|---|---|
| `service.type` | `ClusterIP`; ClusterIP \| LoadBalancer \| NodePort |
| `service.port` | `8080` |
| `service.opsPort` | `8081` |
| `service.annotations` | `{}`; The role Services \<fullname\>-api and \<fullname\>-packages and the Services of the path pools take type and port from here. A LoadBalancer or NodePort role Service reaches one role only: a host is split between roles at the Ingress. No sessionAffinity value: every Service renders sessionAffinity: None. |
| `service.labels` | `{}` |
| `service.loadBalancerSourceRanges` | `[]`; the client CIDRs a LoadBalancer admits; only with type LoadBalancer; example: \[10.0.0.0/8, "fd00::/8"\] |
| `service.externalTrafficPolicy` | `""`; Kubernetes default (Cluster); only with type LoadBalancer or NodePort; example: Local (keeps the client address) |
| `service.ipFamilyPolicy` | `""`; cluster default; on every Service of the chart; example: PreferDualStack |
| `service.ipFamilies` | `[]`; cluster default; example: \[IPv6, IPv4\] |
| `ingress.enabled` | `false` |
| `ingress.className` | `""`; cluster default IngressClass; example: traefik |
| `ingress.annotations` | `{}`; controller-specific settings; never cookie affinity |
| `ingress.labels` | `{}` |
| `ingress.hosts` | `[]`; empty = host of config.server.base\_url |
| `ingress.tls` | `[]`; No path value: every host gets the fixed path rules (Prefix rules per route family onto \<fullname\>-api and \<fullname\>-packages, plus the paths of api.pools and packages.pools). example: \[{secretName: quader-tls, hosts: \[quader.example.com\]}\] |
| `ingress.backendTLS` | how the controller reaches quader when tls.enabled; quader speaks HTTPS, so the controller must too |
| `ingress.backendTLS.controller` | `haproxy`; haproxy (HAProxy Ingress, the primary target) \| traefik \| ingress-nginx \| manual (you set the backend protocol in ingress.annotations / service.annotations) |
| `ingress.backendTLS.verify` | `true`; the controller verifies each backend under its kind's name, \<fullname\>-api.\<namespace\>.svc or \<fullname\>-packages.\<namespace\>.svc; traefik needs serversTransports; false = encrypted but unverified |
| `ingress.backendTLS.caSecret` | `""`; haproxy, ingress-nginx: empty = the Secret of the pair the backend serves (its kind's, or a further endpoint's own), whose ca.crt the controller reads; example: quader-internal-ca |
| `ingress.backendTLS.clientCertSecret` | `""`; haproxy: Secret with tls.crt and tls.key that HAProxy Ingress presents to quader (required with tls.clientCA); example: quader-edge-client |
| `ingress.backendTLS.serversTransports` | traefik: a ServersTransport per kind, reference \<namespace\>-\<name\>@kubernetescrd, with that kind's name as serverName; required with verify on traefik |
| `ingress.backendTLS.serversTransports.api` | `""`; example: quader-quader-api@kubernetescrd |
| `ingress.backendTLS.serversTransports.packages` | `""`; example: quader-quader-packages@kubernetescrd |
| `gateway.enabled` | `false`; an HTTPRoute (gateway.networking.k8s.io/v1, Gateway API v1.2 or later) with the path rules of the Ingress; may run beside ingress.enabled |
| `gateway.parentRefs` | `[]`; required with enabled; the platform-owned Gateway; example: \[{name: shared, namespace: gateway-system, sectionName: https}\] |
| `gateway.hostnames` | `[]`; empty = host of config.server.base\_url |
| `gateway.annotations` | `{}` |
| `gateway.labels` | `{}` |
| `gateway.timeouts.request` | `3600s`; on every rule; backendRequest must not exceed it |
| `gateway.timeouts.backendRequest` | `3600s` |
| `gateway.filters` | `[]`; HTTPRoute filters on every path rule; example: \[{type: RequestHeaderModifier, requestHeaderModifier: {set: \[{name: X-Edge, value: gw}\]}}\] |
| `gateway.extraRules` | `[]`; HTTPRoute rules appended after the path rules |
| `gateway.create` | a Gateway of the release, \<fullname\>-gateway, for a single-tenant cluster; a shared cluster attaches to a platform-owned Gateway with parentRefs |
| `gateway.create.enabled` | `false`; with gateway.enabled; the HTTPRoute attaches to it first, then to parentRefs |
| `gateway.create.gatewayClassName` | `""`; required with enabled; example: envoy-gateway |
| `gateway.create.listeners` | `[]`; required with enabled; the chart creates no TLS Secret; example: \[{name: https, protocol: HTTPS, port: 443, tls: {certificateRefs: \[{name: quader-tls}\]}}\] |
| `gateway.create.annotations` | `{}`; example: {cert-manager.io/cluster-issuer: letsencrypt} (cert-manager issues the Secret of each listener's certificateRefs) |
| `gateway.create.routeHTTPListeners` | `false`; the HTTPRoute attaches to the HTTPS listeners by sectionName, an HTTP listener stays free for a redirect; true attaches it to the HTTP listeners too, only where a load balancer in front of the Gateway ends TLS |

</details>

<details>
<summary>Endpoints · 1 value</summary>

Further client entry points, each with its own listener port, Service, Ingress, NetworkPolicy, certificates and optionally its own pool of pods per role its surface holds. The default endpoint (:8080, config.server.base\_url, tls.\*, ingress.\*) always exists; an entry named default tunes it, with these keys only: hosts, wildcardHost, hostRoots, surface, auth, exposure, cacheFill, rateLimitClass, replicaHeader. The chart renders the entries into server.endpoints of quader.yaml; config.server.endpoints is refused. Values of a further endpoint are listed once here and carry their defaults.

| Value | Default and description |
|---|---|
| `endpoints` | `{}`; only the default endpoint; example: |

An example of `endpoints`:

```yaml
default:                             # optional
  hosts: []                          # with a further endpoint, the hosts of config.server.base_url and additional_base_urls; add the in-cluster Service name here when clients use it
  auth: {anonymous: true}            # default; false: nothing is read or written without a credential and no level can be Public; people still sign in
customers:                           # example: the endpoint name, ^[a-z][a-z0-9-]{0,19}$, <fullname>-ep-<name> at most 63 characters
  port: 8443                         # required; container port and Service port; not 8080, 8081 or another endpoint's port
  baseUrl: https://packages.example.com   # required; an origin (scheme, host, optional port)
  uiBaseUrl: https://quader.example.com    # default: config.server.base_url; the origin this endpoint's links to a page of the web interface name; "" names none and offers no browser login, which also needs auth.tokenTypes with pat and boundTokensOnly: false (Q-EP-113)
  hosts: []                          # example [pkgs.example.org]
  wildcardHost: ""                   # example "*.packages.example.com" (one label, at least two labels in the domain)
  hostRoots: {}                      # host -> qualified repository name <projectKey>/<repoKey>; binds the host's /v2/ to an OCI repository (Docker Engine mirror)
  surface: [packages]                # ui is not allowed on a further endpoint; api, ci_exchange, scim, files are off by default; [scim] serves the identity provider's user sync alone and needs auth.boundTokensOnly: false
  auth: {tokenTypes: [sat], boundTokensOnly: true, anonymous: false, clientCertificates: false}   # clientCertificates: a client certificate the endpoint verifies against tls.clientCaSecret is a credential (a further endpoint only, needs clientCaSecret and anonymous: false); it reads only upstream/clamav while ClamAV definition updates is on
  exposure: rules                    # rules | all; enforced from the exposure milestone
  cacheFill: false
  rateLimitClass: external
  replicaHeader: never               # authenticated | always | never
  maxInFlight: 1024                  # per replica and endpoint
  trustedProxies: []                 # config.server.trusted_proxies
  tls:
    existingSecret: ""               # "" = the pair of the kind of the pods that serve it; example quader-packages-tls (keys tls.crt, tls.key)
    extraSecrets: []                 # example [quader-packages-wildcard-tls]: further pairs, chosen by SNI
    clientCaSecret: ""               # no client certificates; example quader-customer-ca (key ca.crt)
    clientDnsNames: []               # every certificate of the CAs; example ["*.hosts.example.com"]: one of the certificate's DNS names must match
    clientCrlSecret: ""              # no revocation list is read; example quader-customer-crl, or the Secret of clientCaSecret (key ca.crl)
  pool:
    enabled: false                   # served by the main Deployments of the roles the surface holds; true renders <fullname>-packages-ep-<name> and, with api families, <fullname>-api-ep-<name>
    replicaCount: 2                  # every key of the role's values (api or packages) may be overridden here
  service:
    type: ClusterIP                  # ClusterIP | LoadBalancer | NodePort
    annotations: {}
    loadBalancerSourceRanges: []
  ingress:
    enabled: false
    className: ""                    # cluster default IngressClass; example traefik-external
    annotations: {}
    tls: []                          # example [{secretName: packages-tls, hosts: [packages.example.com, "*.packages.example.com"]}]
    backendTLS: {}                   # ingress.backendTLS; any key given here wins for this endpoint (controller, verify, caSecret, ...)
    tlsPassthrough: false            # true: the controller passes the client's TLS through to quader, so a client certificate reaches the endpoint; haproxy and ingress-nginx (with --enable-ssl-passthrough) by an annotation, traefik refused, manual through annotations; needs tls.existingSecret, no tls entries and a surface within one role
  networkPolicy:
    from: []                         # empty = from anywhere
```

</details>

<details>
<summary>Migrations · 9 values</summary>

| Value | Default and description |
|---|---|
| `migrations.mode` | `hook`; hook \| disabled |
| `migrations.backoffLimit` | `2` |
| `migrations.activeDeadlineSeconds` | `1800` |
| `migrations.ttlSecondsAfterFinished` | `86400` |
| `migrations.resources.requests.cpu` | `100m` |
| `migrations.resources.requests.memory` | `128Mi` |
| `migrations.resources.limits.memory` | `512Mi` |
| `migrations.podAnnotations` | `{}` |
| `migrations.extraEnv` | `[]` |

</details>

<details>
<summary>Post-restore Job · 19 values</summary>

The clean-up after a platform (point-in-time) restore: a post-install and post-upgrade hook that Helm waits for. Run it while every role is at zero. A restore with restore.enabled runs the same clean-up itself.

| Value | Default and description |
|---|---|
| `postRestore.hold` | `false`; R-HA-025 step 1: every role and pool may be at zero (replicaCount 0 and autoscaling off are required, nothing else of the role minimums applies) and the backup CronJob is suspended, with no Job; the upgrade of the steps after it keeps it until the final one without it |
| `postRestore.enabled` | `false` |
| `postRestore.restoredTo` | `""`; required with enabled, the time t the platform restore went to, RFC 3339; example: "2026-10-28T09:15:00Z" |
| `postRestore.skipRevocationJournal` | `false`; only when the source's bucket is gone; the Job then mounts no key ring |
| `postRestore.extraArgs` | `[]`; appended to quader admin post-restore; example: \[--without-journal-key=2026-10\] when that key of the key ring is lost for good |
| `postRestore.journalCredentials.source` | `runtime`; runtime (the blob store's credential, a plain listing) \| default (the identity of the Job's ServiceAccount lists object versions) \| static (the journalReader of each entry of secrets.storageConnections) |
| `postRestore.backoffLimit` | `2`; a retry applies the clean-up again; its steps are safe to repeat |
| `postRestore.activeDeadlineSeconds` | `0`; 0 = not rendered |
| `postRestore.terminationGracePeriodSeconds` | `60`; at least 30 |
| `postRestore.serviceAccount.create` | `true` |
| `postRestore.serviceAccount.name` | `""`; \<fullname\>-post-restore |
| `postRestore.serviceAccount.annotations` | `{}`; example (IRSA, with s3:ListBucketVersions on the blob bucket when journalCredentials.source is default): {eks.amazonaws.com/role-arn: "arn:aws:iam::123456789012:role/quader-post-restore"} |
| `postRestore.resources.requests.cpu` | `100m` |
| `postRestore.resources.requests.memory` | `128Mi` |
| `postRestore.resources.limits.memory` | `512Mi` |
| `postRestore.podAnnotations` | `{}`; safe-to-evict: "false" is always added |
| `postRestore.extraEnv` | `[]` |
| `postRestore.extraVolumes` | `[]`; the post-restore Job's own, like extraEnv: it holds the owner login, the blob store, the journal reader and the key ring, never the target; see backup.extraVolumes |
| `postRestore.extraVolumeMounts` | `[]` |

</details>

<details>
<summary>Backup CronJob and restore Job · 69 values</summary>

Both are Jobs of the binary's command `quader backup`, not roles. They serve nothing, open no port and mount no volume but /tmp, the extra volumes of their own values and their keys (the age recipients and the signing key in the backup pod, the age identity in the restore Job).

| Value | Default and description |
|---|---|
| `backup.enabled` | `false`; true turns the backup on and then needs config.backup.target.bucket |
| `backup.schedule` | `"0 2 * * *"`; five fields or one of the @-macros, the dialect of quader's cron parser; no seconds, no ?, day of week 0-6, no @every, no TZ= |
| `backup.timeZone` | `Etc/UTC` |
| `backup.suspend` | `false`; rendered true while restore.enabled |
| `backup.adoptTarget` | `false`; adds --adopt-target, to adopt the target of the installation this one was restored from |
| `backup.encryption` | every table file encrypted to age recipients before upload; without recipients only the target's server-side encryption protects them |
| `backup.encryption.recipients` | `[]`; post-quantum age public keys (age-keygen -pq of age 1.3 or newer; 1,959 characters each), rendered into the ConfigMap \<fullname\>-backup-recipients; example: \[age1pq1t2avuw5tg7w9v…\] |
| `backup.encryption.existingConfigMap` | `""`; instead of recipients: your ConfigMap whose key recipients.txt lists them, one per line; example: quader-backup-recipients |
| `backup.encryption.existingSecret` | `""`; instead of recipients: your Secret with the key recipients.txt; example: quader-backup-recipients |
| `backup.signing` | the manifest signed, so that whoever can write to the target cannot change what a restore loads; without a key the backup is unsigned and says so |
| `backup.signing.existingSecret` | `""`; your Secret whose key signing.key holds the file quader backup keygen writes, or exactly 64 random bytes; mounted in the backup pod only, its public key goes into config.backup.signing.trusted\_keys; example: quader-backup-signing |
| `backup.startingDeadlineSeconds` | `3600`; a run missed by more than this is skipped, not started late |
| `backup.successfulJobsHistoryLimit` | `3` |
| `backup.failedJobsHistoryLimit` | `3` |
| `backup.backoffLimit` | `2`; a drain or an eviction is not counted (podFailurePolicy) |
| `backup.activeDeadlineSeconds` | `0`; 0 = not rendered: a first backup of a large installation takes many hours, and a hung run cancels itself after config.backup.stall\_timeout |
| `backup.terminationGracePeriodSeconds` | `60`; at least 30: time to end the run as interrupted |
| `backup.tmpSizeLimit` | `256Mi`; the only volume the chart adds; the commands use at most 64 MiB of it |
| `backup.resources.requests.cpu` | `500m` |
| `backup.resources.requests.memory` | `256Mi` |
| `backup.resources.limits.memory` | `1Gi` |
| `backup.serviceAccount.create` | `true` |
| `backup.serviceAccount.name` | `""`; \<fullname\>-backup |
| `backup.serviceAccount.annotations` | `{}`; example (IRSA, read on the blob bucket, write on the target): {eks.amazonaws.com/role-arn: "arn:aws:iam::123456789012:role/quader-backup"} |
| `backup.nodeSelector` | `{}` |
| `backup.tolerations` | `[]` |
| `backup.affinity` | `{}` |
| `backup.priorityClassName` | `""` |
| `backup.podAnnotations` | `{}`; cluster-autoscaler.kubernetes.io/safe-to-evict: "false" is always added |
| `backup.podLabels` | `{}` |
| `backup.extraEnv` | `[]` |
| `backup.extraVolumes` | `[]`; the backup pod's own, like extraEnv: the global extraVolumes reach the Deployments only; a file the configuration names (proxy.outbound.tls.ca\_files) must exist here |
| `backup.extraVolumeMounts` | `[]` |
| `backup.verify` | The scheduled verification, the CronJob \<fullname\>-backup-verify: quader backup verify --latest --trigger schedule, without a key, recorded in backup\_verification with the replicas' database login (secrets.database), which the backup's own login (secrets.databaseBackup) cannot write. Its placement and extension values are the backup's above (nodeSelector to extraVolumeMounts); config.backup.verify\_expected\_interval is how often the replicas expect it (QuaderBackupVerifyStale). |
| `backup.verify.schedule` | `"0 7 * * *"`; five hours after the backup's default; the dialect of backup.schedule |
| `backup.verify.suspend` | `false`; rendered true while restore.enabled, postRestore.enabled or postRestore.hold |
| `backup.verify.startingDeadlineSeconds` | `3600` |
| `backup.verify.successfulJobsHistoryLimit` | `3` |
| `backup.verify.failedJobsHistoryLimit` | `3` |
| `backup.verify.backoffLimit` | `2`; a drain or an eviction is not counted; a finding (exit 5) is not retried |
| `backup.verify.terminationGracePeriodSeconds` | `60` |
| `backup.verify.resources.requests.cpu` | `250m` |
| `backup.verify.resources.requests.memory` | `128Mi` |
| `backup.verify.resources.limits.memory` | `1Gi` |
| `backup.verify.serviceAccount.create` | `true` |
| `backup.verify.serviceAccount.name` | `""`; \<fullname\>-backup-verify |
| `backup.verify.serviceAccount.annotations` | `{}`; example (IRSA, read on the target only): {eks.amazonaws.com/role-arn: "arn:aws:iam::123456789012:role/quader-backup-verify"} |
| `restore.enabled` | `false`; renders the restore Job, no migration Job and a suspended CronJob; every role and pool must have no replica |
| `restore.backupId` | `""`; required with enabled; example: 20261028T020000Z-7f3a |
| `restore.skipRevocationJournal` | `false`; only when the source's bucket is gone |
| `restore.existingBlobs` | `refuse`; refuse (empty blob prefixes only) \| reuse (onto this installation's blob prefixes once the installation that wrote them is stopped; leaves deletions paused) |
| `restore.deep` | `false`; read and hash every object the restore keeps, and write again one that is not its blob |
| `restore.acceptUnauthenticated` | `""`; the ID of restore.backupId once more restores that backup although no key of config.backup.signing.trusted\_keys signed it, or its manifest differs from its record in the revocation journal: whoever can write to the target then decides what is loaded; recorded in system.restored |
| `restore.extraArgs` | `[]`; appended to quader backup restore; example: \[--check\] for a run of the preconditions only |
| `restore.identity.existingSecret` | `""`; your Secret whose key identity.txt (the output of age-keygen -pq) opens a backup encrypted to backup.encryption's recipients; mounted in the restore Job only; example: quader-backup-identity |
| `restore.journalCredentials.source` | `runtime`; runtime (the blob store's credential, a plain listing) \| default (the identity of the Job's ServiceAccount lists object versions) \| static (the journalReader of each entry of secrets.storageConnections); anything but runtime keeps a deletion with the runtime credential from hiding a journal entry |
| `restore.backoffLimit` | `2`; a drain or an eviction is not counted; every retry resumes from the anchor |
| `restore.activeDeadlineSeconds` | `0`; 0 = not rendered |
| `restore.terminationGracePeriodSeconds` | `60`; at least 30 |
| `restore.serviceAccount.create` | `true` |
| `restore.serviceAccount.name` | `""`; \<fullname\>-restore |
| `restore.serviceAccount.annotations` | `{}`; example (IRSA, read on the target, write on the new blob prefix, read on the source's journal): {eks.amazonaws.com/role-arn: "arn:aws:iam::123456789012:role/quader-restore"} |
| `restore.resources.requests.cpu` | `"1"` |
| `restore.resources.requests.memory` | `1Gi` |
| `restore.resources.limits.memory` | `2Gi` |
| `restore.podAnnotations` | `{}`; safe-to-evict: "false" is always added, as for backup pods |
| `restore.extraEnv` | `[]` |
| `restore.extraVolumes` | `[]`; the restore Job's own, like extraEnv; see backup.extraVolumes |
| `restore.extraVolumeMounts` | `[]` |

</details>

<details>
<summary>Extension points · 8 values</summary>

| Value | Default and description |
|---|---|
| `extraEnv` | `[]`; example: \[{name: QUADER\_LOG\_LEVEL, value: debug}\] |
| `extraEnvFrom` | `[]` |
| `extraVolumes` | `[]`; the operator's, for the Deployments only (the Jobs take backup.extraVolumes and restore.extraVolumes); the chart's volume check cannot see a claim's access mode; a remote's mounted secrets go here as one projected volume with an items path \<domain\>/\<file\> per Secret |
| `extraVolumeMounts` | `[]` |
| `initContainers` | `[]`; every Deployment of api, packages and worker (not the scanners, not the Jobs); run before Quader starts; example: \[{name: fetch-ca, image: busybox, command: \[cp, /src/ca.crt, /shared/\]}\] |
| `sidecars` | `[]`; the same Deployments; an entry with restartPolicy: Always is a native sidecar (an init container that keeps running) |
| `lifecycle` | `{}`; none: Quader drains itself; the Quader container's hooks; a preStop sleep is subtracted from the grace period the process plans with |
| `extraObjects` | `[]`; extra manifests rendered with tpl |

</details>

## Chart `quader-bastion`

<details>
<summary>Global · 12 values</summary>

| Value | Default and description |
|---|---|
| `global.imageRegistry` | `""`; empty = image.registry |
| `global.imagePullSecrets` | `[]`; example: \[{name: registry-pull}\] |
| `nameOverride` | `""` |
| `fullnameOverride` | `""` |
| `commonLabels` | `{}` |
| `commonAnnotations` | `{}` |
| `image.registry` | `docker.io`; Docker Hub, as the chart quader |
| `image.repository` | `guidedtraffic/quader-bastion`; the Bastion's own image: quader-bastion and nothing else |
| `image.tag` | `""`; the version the pod names; empty = chart appVersion |
| `image.digest` | `""`; a released chart: that tag's index digest (build.yml); it decides what is pulled, so change both |
| `image.pullPolicy` | `IfNotPresent` |
| `highAvailability.enforce` | `true`; ≥ 2 replicas, a PDB, DoNotSchedule host spreading |

</details>

<details>
<summary>Bastion pods: quader-bastion · 35 values</summary>

| Value | Default and description |
|---|---|
| `replicaCount` | `2`; ignored when autoscaling.enabled; rendered into bastion.replicas and bastion.min\_replicas |
| `minReadySeconds` | `10` |
| `revisionHistoryLimit` | `5` |
| `strategy.type` | `RollingUpdate` |
| `strategy.rollingUpdate.maxSurge` | `1` |
| `strategy.rollingUpdate.maxUnavailable` | `0` |
| `terminationGracePeriodSeconds` | `120`; long transfers finish or are cut |
| `resources.requests.cpu` | `500m` |
| `resources.requests.memory` | `1Gi`; answers and private copies live in memory |
| `resources.requests.ephemeral-storage` | `1Gi` |
| `resources.limits.memory` | `2Gi`; no CPU limit by default |
| `autoscaling.enabled` | `false` |
| `autoscaling.minReplicas` | `2`; rendered into bastion.min\_replicas |
| `autoscaling.maxReplicas` | `6`; rendered into bastion.replicas |
| `autoscaling.targetCPUUtilizationPercentage` | `70` |
| `autoscaling.targetMemoryUtilizationPercentage` | `0`; 0 = no memory metric |
| `autoscaling.metrics` | `[]` |
| `autoscaling.behavior` | `{}`; Kubernetes defaults |
| `podDisruptionBudget.enabled` | `true` |
| `podDisruptionBudget.maxUnavailable` | `1` |
| `podDisruptionBudget.minAvailable` | `null`; mutually exclusive with maxUnavailable |
| `podDisruptionBudget.unhealthyPodEvictionPolicy` | `AlwaysAllow` |
| `topologySpread.enabled` | `true` |
| `topologySpread.nodeTaintsPolicy` | `Honor` |
| `topologySpread.zone.maxSkew` | `1` |
| `topologySpread.zone.whenUnsatisfiable` | `ScheduleAnyway` |
| `topologySpread.host.maxSkew` | `1` |
| `topologySpread.host.whenUnsatisfiable` | `DoNotSchedule`; required with highAvailability.enforce |
| `topologySpreadConstraints` | `[]`; non-empty replaces the generated constraints |
| `affinity` | `{}` |
| `nodeSelector` | `{}` |
| `tolerations` | `[]` |
| `priorityClassName` | `""` |
| `podAnnotations` | `{}` |
| `podLabels` | `{}` |

</details>

<details>
<summary>Cache volume · 5 values</summary>

| Value | Default and description |
|---|---|
| `cacheVolume.type` | `ephemeral`; ephemeral \| persistent \| emptyDir; used with config.bastion.cache.backend volume |
| `cacheVolume.storageClassName` | `""`; cluster default |
| `cacheVolume.size` | `25Gi`; above config.bastion.cache.max\_bytes |
| `cacheVolume.accessModes` | `[ReadWriteOnce]`; ReadWriteOnce \| ReadWriteOncePod |
| `cacheVolume.routeByPath` | `false`; URI hashing at HAProxy Ingress |

</details>

<details>
<summary>Bastion configuration (rendered to /etc/quader/quader.yaml) · 71 values</summary>

| Value | Default and description |
|---|---|
| `config.server.listen` | `":8443"` |
| `config.server.ops_listen` | `":8081"` |
| `config.server.base_url` | `""`; required; example: https://packages.example.com |
| `config.server.trusted_proxies` | `[]`; REQUIRED while ingress.enabled: the CIDRs of the ingress controller's pods, example: \["10.244.0.0/16"\] |
| `config.server.forwarded_header` | `x-forwarded-for`; x-forwarded-for \| forwarded |
| `config.server.max_in_flight` | `1024`; per replica |
| `config.bastion.main.url` | `""`; required; example: https://quader.example.com (the main endpoint) |
| `config.bastion.main.packages_url` | `""`; empty = url; example: https://quader-packages.quader.svc:8080 (the main installation's packages Service) |
| `config.bastion.main.connect_timeout` | `5s` |
| `config.bastion.main.response_header_timeout` | `30s` |
| `config.bastion.main.max_forwarded_body` | `8MiB`; bodies of read routes such as npm's bulk audit |
| `config.bastion.main.handshake_interval` | `1m`; 5s to 1m: the main installation divides the limits by the deployments heard within 3 minutes |
| `config.bastion.main.unreachable_after` | `10s`; at least 3 × feed.poll\_interval |
| `config.bastion.main.token_reload_interval` | `10s` |
| `config.bastion.answers.period` | `5m`; 30s to 1h |
| `config.bastion.answers.grace_period` | `15m`; default (proposed; the owner's proposal); 0 to 24h |
| `config.bastion.answers.max_entries` | `200000`; per replica; their memory: 2 KiB per entry together, at least 1 MiB |
| `config.bastion.feed.poll_interval` | `2s`; 1s to 10s |
| `config.bastion.cache.backend` | `volume`; volume \| bucket |
| `config.bastion.cache.max_bytes` | `20GiB`; artifacts get max\_bytes less documents\_max\_bytes less gui.max\_bytes, at least max\_object\_bytes, or the role does not start |
| `config.bastion.cache.max_object_bytes` | `2GiB`; Hugging Face models: raise max\_object\_bytes above the largest file to keep (a model's shards are usually 2 to 50 GB), spool\_max\_bytes to at least as much, and max\_bytes for several models. A file above huggingface.xet\_read\_threshold (50 GB) is read by Xet and kept only with max\_object\_bytes above 50 GB. |
| `config.bastion.cache.spool_max_bytes` | `2GiB`; the files that arrive hold at most this in temporary storage, each its whole size from its start; one without room is served and not kept; at least max\_object\_bytes |
| `config.bastion.cache.documents_max_bytes` | `2GiB`; a share of max\_bytes for metadata |
| `config.bastion.cache.private_documents_max_bytes` | `256MiB`; per replica, memory |
| `config.bastion.cache.metadata_revalidate_after` | `1m` |
| `config.bastion.cache.artifact_revalidate_after` | `10m` |
| `config.bastion.cache.negative_period` | `1m` |
| `config.bastion.cache.negative_max_entries` | `100000`; per replica; their memory: 2 KiB per entry together, at least 1 MiB |
| `config.bastion.cache.sweep_interval` | `5m` |
| `config.bastion.cache.access_resolution` | `1h` |
| `config.bastion.cache.fill_wait_max` | `10m`; 30s to 1h; how long a replica waits for another replica's fill of a key (bucket backend with Valkey) |
| `config.bastion.cache.bucket.endpoint` | `""`; AWS resolution; example: https://object.storage.eu01.onstackit.cloud |
| `config.bastion.cache.bucket.region` | `""`; example: eu01 |
| `config.bastion.cache.bucket.bucket` | `""`; required with backend bucket; example: quader-bastion-partners |
| `config.bastion.cache.bucket.prefix` | `quader-bastion` |
| `config.bastion.cache.bucket.force_path_style` | `false` |
| `config.bastion.cache.bucket.credentials.source` | `static`; static (secrets.cacheBucket) \| webIdentity \| default |
| `config.bastion.cache.bucket.credentials.role_arn` | `""`; example: arn:aws:iam::123456789012:role/quader-bastion |
| `config.bastion.audit.buffer_events` | `100000`; per replica |
| `config.bastion.audit.batch_size` | `500` |
| `config.bastion.audit.flush_interval` | `1s` |
| `config.bastion.audit.spool_max_events` | `1000000` |
| `config.bastion.token.warn_before` | `720h`; 30 days (the owner's proposal) |
| `config.bastion.gui` | the public catalogue of the web interface; on and off at the main installation |
| `config.bastion.gui.poll_interval` | `10s`; 1s to 10m; a feed entry reads at once |
| `config.bastion.gui.max_bytes` | `4GiB`; a share of cache.max\_bytes, reserved whether or not the web interface is on (compressed documents) |
| `config.bastion.gui.docs_index_max_bytes` | `128MiB`; memory per replica for the index of the packages' documentation; above it the largest are left out of the search |
| `config.bastion.gui.stale_after` | `1h`; the pages say they are old after this, and QuaderBastionCatalogueStale fires; they are served on |
| `config.valkey` | Optional. The Bastion's own Valkey, never the main installation's: a Valkey that carries the main installation's mark is refused. Recommended: a Valkey of the guided-traffic valkey-operator (TLS on 16379 and Sentinel 36379); the examples name its objects for a Valkey quader-bastion-valkey in the namespace quader-bastion. |
| `config.valkey.mode` | `none`; none \| sentinel \| endpoint (a primary endpoint that follows a failover) \| standalone (development only) |
| `config.valkey.sentinel.addresses` | `[]`; required with mode sentinel; example: \[quader-bastion-valkey-sentinel-0.quader-bastion-valkey-sentinel-headless.quader-bastion.svc.cluster.local:36379, quader-bastion-valkey-sentinel-1.quader-bastion-valkey-sentinel-headless.quader-bastion.svc.cluster.local:36379, quader-bastion-valkey-sentinel-2.quader-bastion-valkey-sentinel-headless.quader-bastion.svc.cluster.local:36379\] |
| `config.valkey.sentinel.primary_name` | `""`; required with mode sentinel; example: quader-bastion-valkey |
| `config.valkey.sentinel.tls` | `true` |
| `config.valkey.sentinel.refresh_interval` | `5s` |
| `config.valkey.address` | `""`; endpoint and standalone mode only; example: quader-bastion-valkey.abc123.ng.0001.euc1.cache.amazonaws.com:6379 |
| `config.valkey.key_prefix` | `""`; empty = the host of config.server.base\_url |
| `config.valkey.tls.mode` | `verify-full`; verify-full \| verify-ca \| disable |
| `config.valkey.tls.server_name` | `""`; host name of each address |
| `config.valkey.connect_timeout` | `2s` |
| `config.valkey.command_timeout` | `500ms` |
| `config.log.level` | `info`; operations-and-observability.md |
| `config.metrics.auth` | `none`; none \| static (needs secrets.metricsToken): /metrics on the ops port asks for a bearer token |
| `config.tracing.enabled` | `false` |
| `config.tracing.endpoint` | `""`; example: https://otel-collector.observability:4318 |
| `config.tracing.sample_ratio` | `0.1` |
| `config.runtime.memory_limit_ratio` | `0.85` |
| `config.ui.legal` | This Bastion's own imprint and privacy notice, for its web interface: Markdown, at most 64 KiB per page and language, rendered at start under the README sanitizer. The Bastion's administrator answers for what they say; they name the operator of this Bastion and are never taken from the main installation. A change is a rollout. |
| `config.ui.legal.imprint.en` | `""`; example: "Example Operations GmbH\\\\\\nMusterstraße 1\\\\\\n12345 Berlin" |
| `config.ui.legal.imprint.de` | `""` |
| `config.ui.legal.privacy.en` | `""` |
| `config.ui.legal.privacy.de` | `""` |

</details>

<details>
<summary>Existing Secrets (the chart never creates one) · 23 values</summary>

| Value | Default and description |
|---|---|
| `secrets.mainToken` | The Bastion's token: issued on the main installation's Bastions page, or declared in its values (bastions.declared), where the main installation's migration Job reads the same value from a Secret of its namespace, so that the registration survives a fresh database. Make a value with `quader admin bastion token generate`. |
| `secrets.mainToken.existingSecret` | `""`; required; example: quader-bastion-token (the qdr\_bst\_ token) |
| `secrets.mainToken.key` | `token` |
| `secrets.signingKey.existingSecret` | `""`; required; example: quader-bastion-signing (32 random bytes) |
| `secrets.signingKey.key` | `key` |
| `secrets.cacheKey.existingSecret` | `""`; empty = the cache stays plain; example: quader-bastion-cache-key (32 random bytes); a new key empties the cache |
| `secrets.cacheKey.key` | `key` |
| `secrets.metricsToken.existingSecret` | `""`; needed with config.metrics.auth static; example: quader-bastion-metrics (the scrape's bearer token) |
| `secrets.metricsToken.key` | `token` |
| `secrets.cacheBucket.existingSecret` | `""`; required with credentials.source static; example: quader-bastion-s3 (stackit-s3-provisioner) |
| `secrets.cacheBucket.accessKeyIdKey` | `access-key-id` |
| `secrets.cacheBucket.secretAccessKeyKey` | `secret-access-key` |
| `secrets.valkey.existingSecret` | `""`; required with Valkey; example: quader-bastion-valkey-password (the operator's auth Secret, with usernameKey "") |
| `secrets.valkey.usernameKey` | `username`; empty = the default user |
| `secrets.valkey.passwordKey` | `password` |
| `secrets.valkeySentinel.existingSecret` | `""`; no authentication at the Sentinels; example: quader-bastion-valkey-password (the operator's one password) |
| `secrets.valkeySentinel.usernameKey` | `username`; empty = the default user |
| `secrets.valkeySentinel.passwordKey` | `password` |
| `secrets.valkeyCA.existingSecret` | `""`; system roots plus trustedCA; example: quader-bastion-valkey-tls (the operator's certificate) |
| `secrets.valkeyCA.key` | `ca.crt` |
| `trustedCA.existingSecret` | `""`; example: corp-ca-bundle; trust for the main installation, its object store, Valkey and the bucket |
| `trustedCA.existingConfigMap` | `""`; example: corp-ca-bundle (trust-manager target) |
| `trustedCA.keys` | `[ca-bundle.crt]`; exactly one key: the bundle is one file (bastion.main.ca\_file) |

</details>

<details>
<summary>TLS of the Bastion's own listener · 7 values</summary>

| Value | Default and description |
|---|---|
| `tls.enabled` | `true`; false only with the explicit plaintext switch of INV-20 |
| `tls.existingSecret` | `""`; empty = the cert-manager Certificate below |
| `tls.certManager.enabled` | `true` |
| `tls.certManager.issuerRef.kind` | `ClusterIssuer` |
| `tls.certManager.issuerRef.name` | `""`; required with certManager.enabled; example: internal-ca |
| `tls.certManager.duration` | `2160h` |
| `tls.certManager.renewBefore` | `720h` |

</details>

<details>
<summary>Pod identity and security · 17 values</summary>

| Value | Default and description |
|---|---|
| `serviceAccount.create` | `true` |
| `serviceAccount.name` | `""`; \<fullname\> |
| `serviceAccount.annotations` | `{}`; the IRSA role annotation of the cache bucket goes here |
| `serviceAccount.automountServiceAccountToken` | `false`; eks.amazonaws.com/role-arn: arn:aws:iam::123456789012:role/quader-bastion the Bastion never calls the Kubernetes API |
| `podSecurityContext.runAsNonRoot` | `true` |
| `podSecurityContext.runAsUser` | `65532` |
| `podSecurityContext.runAsGroup` | `65532` |
| `podSecurityContext.fsGroup` | `65532` |
| `podSecurityContext.fsGroupChangePolicy` | `OnRootMismatch` |
| `podSecurityContext.seccompProfile.type` | `RuntimeDefault` |
| `securityContext.allowPrivilegeEscalation` | `false` |
| `securityContext.privileged` | `false` |
| `securityContext.readOnlyRootFilesystem` | `true` |
| `securityContext.runAsNonRoot` | `true` |
| `securityContext.capabilities.drop` | `[ALL]` |
| `securityContext.seccompProfile.type` | `RuntimeDefault` |
| `tmp.sizeLimit` | `""`; empty = 1Gi with the volume backend; where fills are spooled here (the bucket backend, or the volume backend with secrets.cacheKey) config.bastion.cache.spool\_max\_bytes plus 256Mi; example: 3Gi |

</details>

<details>
<summary>Probes · 16 values</summary>

| Value | Default and description |
|---|---|
| `probes.startup.enabled` | `true` |
| `probes.startup.path` | `/healthz` |
| `probes.startup.periodSeconds` | `2` |
| `probes.startup.timeoutSeconds` | `2` |
| `probes.startup.failureThreshold` | `60` |
| `probes.liveness.enabled` | `true` |
| `probes.liveness.path` | `/healthz` |
| `probes.liveness.periodSeconds` | `10` |
| `probes.liveness.timeoutSeconds` | `3` |
| `probes.liveness.failureThreshold` | `6` |
| `probes.readiness.enabled` | `true` |
| `probes.readiness.path` | `/readyz` |
| `probes.readiness.periodSeconds` | `5` |
| `probes.readiness.timeoutSeconds` | `3` |
| `probes.readiness.failureThreshold` | `2`; the process debounces its checks (health.failure\_threshold); the second failure covers a probe lost on the way |
| `probes.readiness.successThreshold` | `1` |

</details>

<details>
<summary>Exposure · 21 values</summary>

| Value | Default and description |
|---|---|
| `service.type` | `ClusterIP` |
| `service.port` | `8443` |
| `service.opsPort` | `8081` |
| `service.annotations` | `{}` |
| `service.labels` | `{}` |
| `service.ipFamilyPolicy` | `""`; example: PreferDualStack |
| `service.ipFamilies` | `[]` |
| `ingress.enabled` | `true`; the Bastion is reached through its own Ingress |
| `ingress.className` | `haproxy`; HAProxy Ingress, the owner's edge |
| `ingress.annotations` | `{}`; appended to the generated ones |
| `ingress.labels` | `{}` |
| `ingress.hosts` | `[]`; empty = host of config.server.base\_url |
| `ingress.tls` | `[]`; example: \[{secretName: quader-bastion-public-tls, hosts: \[packages.example.com\]}\] |
| `ingress.backendTLS` | TLS from the Ingress to the pods while tls.enabled; HAProxy Ingress keys |
| `ingress.backendTLS.verify` | `true`; the controller verifies the pods' certificate against caSecret |
| `ingress.backendTLS.caSecret` | `""`; empty = the listener's Secret (tls.existingSecret or \<fullname\>-tls), which must carry ca.crt |
| `edgeLimit` | stage 1 of the blocking; HAProxy Ingress counts HTTP requests, also on a kept-alive connection; rendered into bastion.edge\_limit and reported to the main installation |
| `edgeLimit.enabled` | `true` |
| `edgeLimit.requestsPerSecond` | `5000`; default; per address, in the last second, no burst: a signed-in dotnet restore of 1,000 packages is 4,002, each request first without its credential; keep it above the signed-in flood figure of the Bastion's registration, which the card warns about |
| `edgeLimit.connections` | `1024`; default; per address: requests in flight at once, one replica's server.max\_in\_flight: a cold dotnet restore holds one per package |
| `edgeLimit.exemptCIDRs` | `[]`; addresses the ingress does not limit (limit-whitelist); example: \["198.51.100.0/24"\] |

</details>

<details>
<summary>Network policy: ingress rules only, each rule with its port · 4 values</summary>

No egress value exists: the chart renders no egress rule; the Bastion pods' egress is the cluster's own policy.

| Value | Default and description |
|---|---|
| `networkPolicy.enabled` | `true` |
| `networkPolicy.ingress.https.from` | `[{namespaceSelector: {matchLabels: {kubernetes.io/metadata.name: haproxy-ingress}}}]`; the ingress controller's namespace |
| `networkPolicy.ingress.ops.from` | `[{namespaceSelector: {matchLabels: {kubernetes.io/metadata.name: monitoring}}}]` |
| `networkPolicy.ingress.probeCIDRs` | `[]` |

</details>

<details>
<summary>Monitoring · 11 values</summary>

| Value | Default and description |
|---|---|
| `metrics.serviceMonitor.enabled` | `false` |
| `metrics.serviceMonitor.namespace` | `""`; release namespace |
| `metrics.serviceMonitor.interval` | `30s` |
| `metrics.serviceMonitor.scrapeTimeout` | `10s` |
| `metrics.serviceMonitor.labels` | `{}`; example: {release: kube-prometheus-stack} |
| `metrics.serviceMonitor.relabelings` | `[]`; appended after the fixed role relabeling (role="bastion") |
| `metrics.serviceMonitor.metricRelabelings` | `[]` |
| `metrics.prometheusRule.enabled` | `false` |
| `metrics.prometheusRule.labels` | `{}` |
| `metrics.prometheusRule.disabledAlerts` | `[]`; example: \[QuaderBastionCacheCorrupt\] |
| `metrics.prometheusRule.extraRules` | `[]` |

</details>

<details>
<summary>Extension points · 7 values</summary>

| Value | Default and description |
|---|---|
| `extraEnv` | `[]` |
| `extraEnvFrom` | `[]` |
| `extraVolumes` | `[]` |
| `extraVolumeMounts` | `[]` |
| `initContainers` | `[]` |
| `sidecars` | `[]` |
| `extraObjects` | `[]` |

</details>

## Chart `quader-docs`

<details>
<summary>Global · 11 values</summary>

| Value | Default and description |
|---|---|
| `global.imageRegistry` | `""`; empty = image.registry |
| `global.imagePullSecrets` | `[]`; example: \[{name: registry-pull}\] |
| `nameOverride` | `""` |
| `fullnameOverride` | `""` |
| `commonLabels` | `{}` |
| `commonAnnotations` | `{}` |
| `image.registry` | `docker.io`; Docker Hub, as the charts quader and quader-bastion |
| `image.repository` | `guidedtraffic/quader-docs`; the release's documentation and its server, nothing else |
| `image.tag` | `""`; the version the pod names; empty = chart appVersion |
| `image.digest` | `""`; a released chart: that tag's index digest (build.yml); it decides what is pulled, so change both |
| `image.pullPolicy` | `IfNotPresent` |

</details>

<details>
<summary>Pods · 48 values</summary>

| Value | Default and description |
|---|---|
| `replicaCount` | `2`; two pods on two hosts: a drain or a rollout leaves one serving |
| `minReadySeconds` | `5` |
| `revisionHistoryLimit` | `5` |
| `strategy.type` | `RollingUpdate` |
| `strategy.rollingUpdate.maxSurge` | `1` |
| `strategy.rollingUpdate.maxUnavailable` | `0` |
| `terminationGracePeriodSeconds` | `30`; the server answers not ready for 5 s, then requests have 15 s to finish |
| `resources.requests.cpu` | `10m` |
| `resources.requests.memory` | `64Mi`; the rendered site and its compressed files are held in memory |
| `resources.limits.memory` | `128Mi`; no CPU limit |
| `podDisruptionBudget.enabled` | `true` |
| `podDisruptionBudget.maxUnavailable` | `1` |
| `podDisruptionBudget.minAvailable` | `null`; mutually exclusive with maxUnavailable |
| `podDisruptionBudget.unhealthyPodEvictionPolicy` | `AlwaysAllow` |
| `topologySpread.enabled` | `true` |
| `topologySpread.nodeTaintsPolicy` | `Honor` |
| `topologySpread.zone.maxSkew` | `1` |
| `topologySpread.zone.whenUnsatisfiable` | `ScheduleAnyway` |
| `topologySpread.host.maxSkew` | `1` |
| `topologySpread.host.whenUnsatisfiable` | `DoNotSchedule` |
| `topologySpreadConstraints` | `[]`; non-empty replaces the generated constraints |
| `affinity` | `{}` |
| `nodeSelector` | `{}` |
| `tolerations` | `[]` |
| `priorityClassName` | `""` |
| `podAnnotations` | `{}` |
| `podLabels` | `{}` |
| `podSecurityContext.runAsNonRoot` | `true` |
| `podSecurityContext.runAsUser` | `65532` |
| `podSecurityContext.runAsGroup` | `65532` |
| `podSecurityContext.fsGroup` | `65532` |
| `podSecurityContext.seccompProfile.type` | `RuntimeDefault` |
| `securityContext.allowPrivilegeEscalation` | `false` |
| `securityContext.privileged` | `false` |
| `securityContext.readOnlyRootFilesystem` | `true` |
| `securityContext.runAsNonRoot` | `true` |
| `securityContext.capabilities.drop` | `[ALL]` |
| `securityContext.seccompProfile.type` | `RuntimeDefault` |
| `probes.startup.periodSeconds` | `2` |
| `probes.startup.timeoutSeconds` | `2` |
| `probes.startup.failureThreshold` | `30`; the site is rendered before the listeners open: about a second |
| `probes.liveness.periodSeconds` | `10` |
| `probes.liveness.timeoutSeconds` | `2` |
| `probes.liveness.failureThreshold` | `3` |
| `probes.readiness.periodSeconds` | `5` |
| `probes.readiness.timeoutSeconds` | `2` |
| `probes.readiness.failureThreshold` | `2` |
| `probes.readiness.successThreshold` | `1` |

</details>

<details>
<summary>The site · 6 values</summary>

| Value | Default and description |
|---|---|
| `site.basePath` | `/`; the path the site is served under, with a trailing slash; robots.txt counts only at / |
| `site.url` | `""`; empty = https://\<the first host\>\<basePath\>, the sitemap's addresses; example: https://docs.example.com/ |
| `site.logLevel` | `info`; debug \| info \| warn \| error; a request's line holds method, path, status, duration and bytes, never the client's address |
| `legal` | The operator's imprint and privacy notice: Markdown, at most 64 KiB each, rendered at start under the README sanitizer (images become links, no raw HTML), as the pages /imprint and /privacy in the site's layout and linked from every page's footer. An empty text leaves its page and its link out. The operator answers for what they say; a change rolls the pods. |
| `legal.imprint` | `""`; example: "# Impressum\\n\\nExample Operations GmbH\\\\\\nMusterstraße 1\\\\\\n12345 Berlin" |
| `legal.privacy` | `""`; example: "# Datenschutzerklärung\\n\\nDiese Seite setzt keine Cookies …" |

</details>

<details>
<summary>TLS of the pods' listeners · 12 values</summary>

The site and the ops listener serve this pair and read it again every reloadInterval: a renewed certificate serves new handshakes without a restart. The public certificate of the host is the Ingress's or the Gateway's, not this one.

| Value | Default and description |
|---|---|
| `tls.enabled` | `true`; false serves plain HTTP (--plain-http): a local run only |
| `tls.existingSecret` | `""`; a kubernetes.io/tls Secret with tls.crt, tls.key and ca.crt; empty = the Certificate below |
| `tls.reloadInterval` | `10s` |
| `tls.certManager.enabled` | `true` |
| `tls.certManager.issuerRef.kind` | `ClusterIssuer` |
| `tls.certManager.issuerRef.name` | `""`; required with certManager.enabled and no existingSecret; example: internal-ca |
| `tls.certManager.duration` | `2160h`; 90 days |
| `tls.certManager.renewBefore` | `720h`; 30 days |
| `service.type` | `ClusterIP` |
| `service.port` | `8443` |
| `service.annotations` | `{}` |
| `service.labels` | `{}` |

</details>

<details>
<summary>Edge · 15 values</summary>

| Value | Default and description |
|---|---|
| `ingress.enabled` | `true` |
| `ingress.className` | `""`; empty = the cluster's default class; example: haproxy |
| `ingress.hosts` | `[]`; required with ingress or gateway; example: \[docs.example.com\] |
| `ingress.annotations` | `{}`; example: {cert-manager.io/cluster-issuer: letsencrypt} |
| `ingress.labels` | `{}` |
| `ingress.tls` | `[]`; example: \[{secretName: quader-docs-public-tls, hosts: \[docs.example.com\]}\] |
| `ingress.backendTLS.verify` | `true`; HAProxy Ingress verifies the pod's certificate (secure-verify-ca-secret, secure-sni) |
| `ingress.backendTLS.caSecret` | `""`; empty = the pods' own Secret, whose ca.crt the issuer wrote |
| `gateway.enabled` | `false`; an HTTPRoute (gateway.networking.k8s.io/v1) to the Service; may run beside ingress.enabled |
| `gateway.parentRefs` | `[]`; required with enabled; example: \[{name: shared, namespace: gateway-system, sectionName: https}\] |
| `gateway.hostnames` | `[]`; empty = ingress.hosts |
| `gateway.annotations` | `{}` |
| `gateway.labels` | `{}` |
| `gateway.backendTLSPolicy.enabled` | `false`; a BackendTLSPolicy that verifies the pods' certificate for the Gateway |
| `gateway.backendTLSPolicy.caConfigMapName` | `""`; required with enabled: a ConfigMap with ca.crt (Gateway API takes no Secret here) |

</details>

<details>
<summary>The manual's search for agents · 5 values</summary>

/mcp of the site's hosts routed to the Service of the chart quader-docs-search in this namespace, by an Ingress of its own beside the site's and, with gateway.enabled, a rule of the HTTPRoute; llms.txt then names the endpoint. The search's limits per client are its own chart's; its network policy admits the ingress controller.

| Value | Default and description |
|---|---|
| `mcp.service` | `""`; empty = no /mcp; example: quader-docs-search, the Service of the chart quader-docs-search |
| `mcp.port` | `8443`; the Service's port (quader-docs-search service.port) |
| `mcp.tls` | `true`; the search's pods serve TLS (quader-docs-search tls.enabled) |
| `mcp.caSecret` | `""`; empty = \<service\>-tls, the Secret of the search's Certificate; HAProxy Ingress verifies the pods with its ca.crt while ingress.backendTLS.verify |
| `mcp.annotations` | `{}`; the Ingress of /mcp: ingress.annotations stay on the site's, so a certificate annotation does not claim the host's Secret twice |

</details>

<details>
<summary>Network policy: ingress rules only · 4 values</summary>

| Value | Default and description |
|---|---|
| `networkPolicy.enabled` | `true` |
| `networkPolicy.ingress.site.from` | `[]`; required with enabled: the ingress controller's or the Gateway's pods; example: \[{namespaceSelector: {matchLabels: {kubernetes.io/metadata.name: haproxy-ingress}}}\] |
| `networkPolicy.ingress.ops.from` | `[]`; no peer: the ops port admits only what probeCIDRs names |
| `networkPolicy.ingress.probeCIDRs` | `[]`; example: \["10.0.0.0/8"\] where the kubelet's probes need a rule of their own |

</details>

## Chart `quader-docs-search`

<details>
<summary>Global · 12 values</summary>

| Value | Default and description |
|---|---|
| `global.imageRegistry` | `""`; empty = image.registry and postgres.image.registry |
| `global.imagePullSecrets` | `[]`; example: \[{name: registry-pull}\] |
| `nameOverride` | `""`; empty = quader-docs-search; the chart quader sets docs-search |
| `fullnameOverride` | `""` |
| `commonLabels` | `{}` |
| `commonAnnotations` | `{}` |
| `image` | the search: the binary quader-docs-search and the model's files |
| `image.registry` | `docker.io`; Docker Hub, as the charts quader and quader-docs |
| `image.repository` | `guidedtraffic/quader-docs-search` |
| `image.tag` | `""`; the version the pod names; empty = chart appVersion |
| `image.digest` | `""`; a released chart: that tag's index digest (build.yml); it decides what is pulled, so change both |
| `image.pullPolicy` | `IfNotPresent` |

</details>

<details>
<summary>Pods · 51 values</summary>

| Value | Default and description |
|---|---|
| `replicaCount` | `1`; an installation's assistant answers without its docs tools while the pod is away; 2 for a public endpoint |
| `minReadySeconds` | `5` |
| `revisionHistoryLimit` | `5` |
| `strategy.type` | `RollingUpdate` |
| `strategy.rollingUpdate.maxSurge` | `1` |
| `strategy.rollingUpdate.maxUnavailable` | `0` |
| `terminationGracePeriodSeconds` | `30`; the search answers not ready for 5 s, then requests have 15 s to finish; postgres stops after it |
| `resources` | the container docs-search: the model and one query embedded at a time |
| `resources.requests.cpu` | `250m`; one query is about 33 ms of CPU |
| `resources.requests.memory` | `1536Mi` |
| `resources.limits.memory` | `2Gi`; the model loaded takes about 1.3 GiB; no CPU limit |
| `podDisruptionBudget.enabled` | `true` |
| `podDisruptionBudget.maxUnavailable` | `1` |
| `podDisruptionBudget.minAvailable` | `null`; mutually exclusive with maxUnavailable |
| `podDisruptionBudget.unhealthyPodEvictionPolicy` | `AlwaysAllow` |
| `topologySpread.enabled` | `true` |
| `topologySpread.nodeTaintsPolicy` | `Honor` |
| `topologySpread.zone.maxSkew` | `1` |
| `topologySpread.zone.whenUnsatisfiable` | `ScheduleAnyway` |
| `topologySpread.host.maxSkew` | `1` |
| `topologySpread.host.whenUnsatisfiable` | `DoNotSchedule` |
| `topologySpreadConstraints` | `[]`; non-empty replaces the generated constraints |
| `affinity` | `{}` |
| `nodeSelector` | `{}` |
| `tolerations` | `[]` |
| `priorityClassName` | `""` |
| `podAnnotations` | `{}` |
| `podLabels` | `{}` |
| `podSecurityContext.runAsNonRoot` | `true` |
| `podSecurityContext.fsGroup` | `65532`; the volumes' group; each container runs as its image's user (securityContext, postgres.securityContext) |
| `podSecurityContext.seccompProfile.type` | `RuntimeDefault` |
| `securityContext` | the container docs-search |
| `securityContext.runAsUser` | `65532` |
| `securityContext.runAsGroup` | `65532` |
| `securityContext.allowPrivilegeEscalation` | `false` |
| `securityContext.privileged` | `false` |
| `securityContext.readOnlyRootFilesystem` | `true` |
| `securityContext.runAsNonRoot` | `true` |
| `securityContext.capabilities.drop` | `[ALL]` |
| `securityContext.seccompProfile.type` | `RuntimeDefault` |
| `probes` | the container docs-search, on the ops port |
| `probes.startup.periodSeconds` | `2` |
| `probes.startup.timeoutSeconds` | `2` |
| `probes.startup.failureThreshold` | `60`; the model is checked against its card and the index opened before the listeners open |
| `probes.liveness.periodSeconds` | `10` |
| `probes.liveness.timeoutSeconds` | `2` |
| `probes.liveness.failureThreshold` | `3` |
| `probes.readiness.periodSeconds` | `5` |
| `probes.readiness.timeoutSeconds` | `2` |
| `probes.readiness.failureThreshold` | `2` |
| `probes.readiness.successThreshold` | `1` |

</details>

<details>
<summary>The search · 8 values</summary>

| Value | Default and description |
|---|---|
| `search.siteUrl` | `""`; the manual's public address, which each hit's url starts with; empty = hits without url; example: https://quader-docs.example.com/ |
| `search.logLevel` | `info`; debug \| info \| warn \| error; a log line never holds a client's address |
| `search.trustedProxies` | `[]`; The edge whose X-Forwarded-For the search believes (--trusted-proxies): a request from one of these addresses is limited by the right-most address of the header that is not itself one of them. Empty = every request is limited by its TCP peer, so behind an ingress controller every caller shares the controller's one bucket. A prefix of length 0 is refused. example: \["10.0.0.0/8"\], the pod network the ingress controller's pods run in |
| `search.limits` | the public endpoint /mcp; the binary's defaults |
| `search.limits.rate` | `0.5`; requests a second one client address earns (--rate) |
| `search.limits.burst` | `20`; requests one client address may make at once (--burst) |
| `search.limits.maxClients` | `100000`; client addresses held in memory; beyond it new ones share one bucket (--max-clients) |
| `search.limits.maxConcurrent` | `16`; requests the pod serves at once; one more answers 503 (--max-concurrent) |

</details>

<details>
<summary>PostgreSQL with the release's index · 18 values</summary>

A native sidecar of the image guidedtraffic/quader-docs-search-postgres: it starts before the search and stops after it. The init container pgdata copies the image's data directory into the volume pgdata first; postgres listens on no TCP port, only on the Unix socket in the volume both containers mount, admits the reader role there and nothing else, and runs every transaction read-only.

| Value | Default and description |
|---|---|
| `postgres.image.registry` | `docker.io` |
| `postgres.image.repository` | `guidedtraffic/quader-docs-search-postgres` |
| `postgres.image.tag` | `""`; the version the pod names; empty = chart appVersion |
| `postgres.image.digest` | `""`; a released chart: that tag's index digest (build.yml); it decides what is pulled, so change both |
| `postgres.image.pullPolicy` | `IfNotPresent` |
| `postgres.resources.requests.cpu` | `50m` |
| `postgres.resources.requests.memory` | `128Mi` |
| `postgres.resources.limits.memory` | `512Mi`; the index is about 14 MB; PostgreSQL's own shared buffers are 128 MiB |
| `postgres.dataSizeLimit` | `256Mi`; the volume pgdata: the copy of the data directory (about 14 MB) and what PostgreSQL writes beside it |
| `postgres.securityContext` | postgres and the init container pgdata: the image's user postgres |
| `postgres.securityContext.runAsUser` | `999` |
| `postgres.securityContext.runAsGroup` | `999` |
| `postgres.securityContext.allowPrivilegeEscalation` | `false` |
| `postgres.securityContext.privileged` | `false` |
| `postgres.securityContext.readOnlyRootFilesystem` | `true` |
| `postgres.securityContext.runAsNonRoot` | `true` |
| `postgres.securityContext.capabilities.drop` | `[ALL]` |
| `postgres.securityContext.seccompProfile.type` | `RuntimeDefault` |

</details>

<details>
<summary>TLS of the pod's listeners · 13 values</summary>

The search and the ops listener serve this pair and read it again every reloadInterval: a renewed certificate serves new handshakes without a restart. Quader verifies it (: the docs search is https, or http to loopback).

| Value | Default and description |
|---|---|
| `tls.enabled` | `true`; false serves plain HTTP (--plain-http): a local run only; the chart quader refuses it |
| `tls.existingSecret` | `""`; a kubernetes.io/tls Secret with tls.crt and tls.key; empty = the Certificate below |
| `tls.caKey` | `ca.crt`; The key of that Secret that holds the CA a client verifies the pod with: the chart quader mounts it into its pods as agent.docs\_search\_ca\_file. cert-manager writes ca.crt for a CA or Vault issuer; empty = clients verify with their system roots (a public issuer such as ACME writes no ca.crt). |
| `tls.reloadInterval` | `10s` |
| `tls.certManager.enabled` | `true` |
| `tls.certManager.issuerRef.kind` | `ClusterIssuer` |
| `tls.certManager.issuerRef.name` | `""`; required with certManager.enabled and no existingSecret; example: cluster-ca |
| `tls.certManager.duration` | `2160h`; 90 days |
| `tls.certManager.renewBefore` | `720h`; 30 days |
| `service.type` | `ClusterIP` |
| `service.port` | `8443` |
| `service.annotations` | `{}` |
| `service.labels` | `{}` |

</details>

<details>
<summary>Network policy: ingress rules only · 4 values</summary>

| Value | Default and description |
|---|---|
| `networkPolicy.enabled` | `true` |
| `networkPolicy.ingress.search.from` | `[]`; required with enabled: who searches (Quader's api pods; the ingress controller of the public endpoint, routed by the chart quader-docs); each entry is a template ({{ .Release.Name }}); example: \[{podSelector: {matchLabels: {app.kubernetes.io/instance: quader, app.kubernetes.io/component: api}}}\] |
| `networkPolicy.ingress.ops.from` | `[]`; no peer: the ops port admits only what probeCIDRs names |
| `networkPolicy.ingress.probeCIDRs` | `[]`; example: \["10.0.0.0/8"\] where the kubelet's probes need a rule of their own |

</details>

This page is generated from `deploy/helm/quader/values.yaml`, `deploy/helm/quader-bastion/values.yaml`, `deploy/helm/quader-docs/values.yaml` and `deploy/helm/quader/charts/quader-docs-search/values.yaml` by `go generate ./internal/manual`; change the source, not the page.
