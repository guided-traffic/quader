# Data and secret flow

Status: implemented in M0 for the credentials of every connection, the stored-secret key ring and its envelope, and the
redaction of logs, spans and error texts, and in M2 for the upstream credentials of remote repositories: their sealed rows, the
secret references and the clients that send them, and for the names an npm audit forwards to an advisory provider; the release
pipeline's secrets as the workflows hold them. Package bytes are blobs in the object store; who can read them there besides Quader is
[H-11](../spec/storage.md#h-11--object-store-principals-bypass-quaders-authorization-and-integrity-checks) on
[file-transfer.md](file-transfer.md).

This page says where each credential lives inside the running installation, when a process reads it, what a process holds in
memory, and what is written where it could be read by someone else, and which code the release pipeline's credentials reach.
The rules are the code's; the requirement pages are linked.

## Where credentials live

Credentials are files. The chart mounts each one from an existing Secret and names only the path in the configuration.
No Secret becomes an environment variable, not even the non-secret bucket, region and endpoint that an object-store provisioner writes
beside the keys: they are files under `/var/run/secrets/quader/s3-<id>-location/` that the connection's `bucket_file`, `region_file` and
`endpoint_file` name ([_storage.tpl](../../deploy/helm/quader/templates/_storage.tpl), [ha-and-helm.md](../spec/ha-and-helm.md)
R-HA-072). The chart never creates a Secret ([values.yaml](../../deploy/helm/quader/values.yaml), `secrets`).

| Credential | Where it lives | When a process reads it | Where it is not |
|---|---|---|---|
| PostgreSQL user and password | files under `/var/run/secrets/quader/database/` | on every new connection ([postgres/connect.go](../../internal/meta/postgres/connect.go), `beforeConnect`) | the connection string carries neither ([connString](../../internal/meta/postgres/connect.go)) |
| Valkey user and password, Sentinel user and password | files under `/var/run/secrets/quader/valkey/` and `valkey-sentinel/` | on every connection attempt, through `AuthCredentialsFn` ([cluster/kv/valkey_auth.go](../../internal/cluster/kv/valkey_auth.go)) | the process holds the values only while it authenticates |
| Object-store access key and secret, per connection | files under `/var/run/secrets/quader/s3-<id>/` (`credentials_source: static`, the entry of `secrets.storageConnections` with that id), or the SDK's default chain, or a web-identity token file | the static files at most once per second ([blob/s3/credentials.go](../../internal/blob/s3/credentials.go), `fileReread`) | the default chain, logged once per connection with the provider that answered: [privilege-footprint.md](privilege-footprint.md#object-store) |
| Metrics bearer token | file `metrics.bearer_token_file` | on every request to `/metrics` with `auth: static` ([observability/metrics.go](../../internal/observability/metrics.go), `authorized`) | not logged |
| OTLP headers | file `tracing.headers_file`, `Name: value` per line | once, when the exporter is built ([observability/otlp.go](../../internal/observability/otlp.go)) | not in the configuration |
| Stored-secret key ring | files under `/var/run/secrets/quader/encryption/`, one per key | once, at start ([wire_keys.go](../../internal/app/wire_keys.go), `secrets.Load`) | see [H-55](../spec/architecture.md#h-55--a-key-file-changed-under-the-same-name-stays-in-memory-until-a-restart) |
| Local administrator password | one file, `/var/run/secrets/quader/break-glass/password`, from `secrets.breakGlass`; plaintext (at least 20 characters) or an Argon2id hash | at start and again whenever its modification time changes, looked at every `auth.break_glass.check_interval` ([oidc/breakglass.go](../../internal/auth/oidc/breakglass.go)); read by `api` replicas only, and by `web` in the bridge of the upgrade across the cut (R-AUTH-042) | not in PostgreSQL (which keeps only an HMAC of the file under a key the key ring seals, Q-AUTH-610), not in `packages`, `worker`, the migration Job or the backup, restore and post-restore pods; not logged |
| Upstream password or token of a remote repository | sealed in `repository_secrets.sealed`, or a reference to a file `<domain>/<name>` under `config_as_code.secrets_dir`, sent only to that domain | a sealed value when the repository's client is built; a reference at most every 10 s ([upstream/secret.go](../../internal/proxy/upstream/secret.go)); both only by the replica that sends a request to that upstream | not in `repositories.config` (it holds `{"set": true}` or the reference), not in an audit event, a log line or an error text, not in any API answer |
| Password of a named outbound proxy ([repositories-and-proxy.md](../spec/repositories-and-proxy.md) R-REPO-037) | sealed in `outbound_proxies.password`, bound to the proxy's name, or a reference to a file `<domain>/<name>` under `config_as_code.secrets_dir` whose folder binds the proxy's host | the sealed value is opened when the replica's snapshot of the table loads and held in memory, a reference is read at its first use and again at most every 10 s ([outboundproxies/snapshot.go](../../internal/outboundproxies/snapshot.go)); by every replica of a role that sends outbound requests; sent as `Proxy-Authorization: Basic` to the proxy alone ([egress.md](egress.md#outbound-proxies)) | not in an API answer (`{"set": true}` or the reference), an audit event (the members changed only), a log line or an error text; never to a target |
| Private key of a client certificate for upstreams ([repositories-and-proxy.md](../spec/repositories-and-proxy.md) R-REPO-034) | sealed in `client_certificates.private_key`, bound to the certificate's name; uploaded unencrypted in a PEM bundle (a password-protected key is refused) | opened when the replica's snapshot of the table loads and held in memory ([clientcerts/snapshot.go](../../internal/clientcerts/snapshot.go)); by every replica that sends a remote's requests; used to sign the TLS handshake with those of the upstream origin and the hosts that receive the credential which match the hosts stored with the certificate ([egress.md](egress.md#which-hosts-receive-credentials)) | not in an API answer (the chain's facts and fingerprint only), an audit event (the name and the leaf's fingerprint), a log line or an error text |
| Value of a sensitive custom header of a remote ([repositories-and-proxy.md](../spec/repositories-and-proxy.md) R-REPO-036) | sealed in `repository_secrets.sealed` under `/remote/headers/<name in lower case>/value`, or a reference bound like the password's | as the upstream password: on every request by the replica that sends it ([upstream/secret.go](../../internal/proxy/upstream/secret.go)); sent where the credential goes | not in `repositories.config` (`{"set": true}` or the reference), an API answer, an audit event, a log line or an error text; redacted from an upstream test's answer that echoes it |
| Credential of the object store's proxy ([storage.md](../spec/storage.md) R-STOR-034) | one file `user:password`, `/var/run/secrets/quader/object-store-proxy/credentials`, from `secrets.objectStoreProxy` | at most once per second by the S3 client of every connection ([blob/s3/proxy_credentials.go](../../internal/blob/s3/proxy_credentials.go)); sent as `Proxy-Authorization: Basic` to `proxy_url` alone, never to the store or to a proxy of the environment (Q-STOR-782) | not in PostgreSQL, the configuration file (it holds the path), a log line or an error text |
| Account of a well-known repository from the configuration (`repositories.upstream_accounts`, [R-REPO-077](../spec/repositories-and-proxy.md)) | files under `/var/run/secrets/quader/upstream-accounts/<key>/` (`username`, `password`), one projected volume of the Secrets `secrets.upstreamAccounts` names, optional, in the pods of `api`, `packages` and `worker` ([R-HA-073](../spec/ha-and-helm.md)) | when the repository's client is built and again at most every 10 s, 1 s after a failure ([upstream/secret.go](../../internal/proxy/upstream/secret.go), `newFileSecret`), by the replica that sends a request to that upstream; the admin page's answer reads them for their state and drops them ([upstream_accounts.go](../../internal/repository/upstream_accounts.go), `FilesState`) | not in PostgreSQL (the document holds `authMode: none`, the row the time of the declaration, `upstream_account_credential` a keyed fingerprint of each value read), not in the configuration file (it holds the paths and the Secret's name), the values, an API answer, an audit event, a log line (the path only) or an error text; not in a scanner, the updater or any Job |
| Signing key of a repository whose format signs its index (Debian, RPM, Alpine, Hex) | sealed in `repo_signing_keys.private_key`, bound to the row's id; generated by Quader or imported (the passphrase of an import is used once and not kept) | opened by the format's data port for one signing call (a build, a cut, a merge, a Hex registry file) and by the self-test at generation and import, on the replica that does it ([repokeys/custody.go](../../internal/repokeys/custody.go), `Signers`); never handed to a format's code (Q-ARCH-1503) | not in an API answer, an audit event, a journal entry, a log line or an error text; see [repository-signing-keys.md](repository-signing-keys.md) |
| Own key of an Ollama remote ([formats/ollama.md](../spec/formats/ollama.md) R-OLL-011) | the ed25519 seed sealed in `ollama_remote_keys.private_key`, bound to the repository's id; generated by Quader when the remote is created, or at its first use for a remote `quader migrate` wrote (Q-OLL-29); the public half in `public_key` | opened for one signature of a token request to the upstream's own host, on the replica that sends it ([formatdata/ollama/remote.go](../../internal/formatdata/ollama/remote.go), `SignTokenRequest`); the engine sends the signature to the upstream's origin alone (ADR-401) | not in an API answer (the API answers the public half), an audit event, a log line or an error text; never to a realm on another host |
| Link to a stored file ([storage.md](../spec/storage.md) R-STOR-112) | its SHA-256 in `file_link.secret_sha256` for the lookup, and the link sealed in `file_link.sealed_secret`, bound to the row's id | the lookup of the link route reads the hash only; the seal is opened when its publisher is shown the link again ([filelinks.go](../../internal/filelinks/filelinks.go) `Secret`) | in the answer of its creation and of `GET …/links/{linkId}` only; not in a list, an audit event, a journal entry or a log line (the scrubber redacts it in a path); see [file-links.md](file-links.md) |
| Signing key of the installation ([signatures.md](../spec/signatures.md) R-SIG-045 to R-SIG-047) | either files under `/var/run/secrets/quader/signing/` from the Secret of `signing.identity` (existing, or issued by cert-manager), mounted into the `worker` pods only ([ha-and-helm.md](../spec/ha-and-helm.md) R-HA-071); or sealed in `signing_identities.sealed_key`, bound to the row's id, generated by Quader for a certificate request or imported (an import's passphrase is used once and not kept) | the files at start and whenever their content changes, by the worker; the sealed key by the job `signing` of the worker for its signing calls; `api` holds a generated or imported key only until it is sealed | not in `api` or `packages` after that, and not in an API answer, an audit event, a journal entry, a log line or an error text; see [artifact-signatures.md](artifact-signatures.md#quaders-own-signature-stage-2) and [H-1188](artifact-signatures.md#h-1188--an-uploaded-identity-can-be-opened-by-every-role-that-holds-the-key-ring-and-the-database) |
| OIDC client secrets | one file per provider, `/var/run/secrets/quader/oidc-<providerId>/client-secret`, from `secrets.oidc[]` | when the file's modification time changes ([oidc/provider.go](../../internal/auth/oidc/provider.go)); `api` replicas only | not in PostgreSQL, not in `packages`, `worker` or any Job |
| Client secrets of the provider connections ([ci-federation.md](../spec/ci-federation.md) R-CI-037) | one file per connection, `/var/run/secrets/quader/ci-provider-<name>/client-secret`, from `secrets.ciProviders[]` | at each token exchange and revocation ([account/service.go](../../internal/ci/account/service.go)); `api` replicas only | not in PostgreSQL, not in the API, not in `packages`, `worker` or any Job |
| A user's access at a CI provider ([identity-and-authentication.md](../spec/identity-and-authentication.md) R-AUTH-047) | `user_ci_account_token.sealed`, sealed with a key that needs the session cookie and the key ring (`secrets.SessionSealer`), class `transient`; a refresh token nowhere | by the request of the session that holds it, to call the provider | never in an answer, an event, a log line or an error text; see [connected-accounts.md](connected-accounts.md) |
| Scan token of the image scanning ([registrytoken/scan.go](../../internal/auth/registrytoken/scan.go)) | nowhere at rest: the worker signs it with the registry key for one call and holds it in memory in a type that renders nothing; it travels in the call's body to the scanner, which holds it for the call and sends it as `Authorization: Bearer` to the scan listener ([R-OCI-037](../spec/formats/oci.md#r-oci-037--scan-tokens-the-registry-token-of-the-image-scannings-pull)) | by the scan listener of `packages`, on each pull request of the call | not in a job's arguments or result, a scan row, an error text, an audit event or a log line; the scan ID `sid` is what the logs carry |
| Blob token of the malware scanning ([registrytoken/blob.go](../../internal/auth/registrytoken/blob.go)) | nowhere at rest: the worker signs it with the registry key for one call and holds it in memory in a type that renders nothing; it travels in the call's body to the malware scanner, which holds it for the call and sends it as `Authorization: Bearer` to the scan listener ([R-MAL-006](../spec/malware-scanning.md#r-mal-006--the-scanners-read-of-a-blob-the-route-on-the-scan-listener-and-its-token)) | by the scan listener of `packages`, on the read of the blob | not in a job's arguments or result, a row of `malware_scan`, an error text, an audit event or a log line; the scan ID is what the logs carry |

The chart mounts each Secret into the pods that need it and nowhere else ([_secrets.tpl](../../deploy/helm/quader/templates/_secrets.tpl)):

- the key ring (`encryption`) in the pods of every role but `scanner`, in the restore Job, which checks that it opens every key ID of
  the backup, and in the post-restore Job, which authenticates the revocation journal with it (not with `postRestore.skipRevocationJournal`;
  [Q-HA-591](../spec/ha-and-helm.md#q-ha-591--the-post-restore-job-mounts-the-key-ring-when-it-replays-the-journal)); never in the migration Job or the backup pods, which never seal, open or check a value;
- the TLS pair of each kind of pod (`api`, `packages`, `worker`, `scanner`; Secret `<fullname>-tls-<kind>`, which the chart's Certificate
  makes, or `tls.existingSecrets.<kind>`) in the pods of that kind only, and its `ca.crt` beside it where a link verifies with it
  ([R-HA-063](../spec/ha-and-helm.md#r-ha-063--chart-tls-wiring)); a pod holds no other kind's pair;
- in the pods of `vuln-scanner-grype` or `vuln-scanner-trivy` (the installation's tool, R-VULN-057), the scanner's own pair and the
  internal CA, and nothing else: no key ring, no database, Valkey or object-store file, no shared `extraEnvFrom` or
  `extraVolumes` ([R-HA-065](../spec/ha-and-helm.md#r-ha-065--the-scanner-deployment), [vuln-scanner.yaml](../../deploy/helm/quader/templates/vuln-scanner.yaml));
  the same pair in their container `database` too, and, with Trivy, nothing of the installation in their init container `trivy`, which
  mounts the volume `trivy-bin` alone ([R-HA-070](../spec/ha-and-helm.md#r-ha-070--the-analyser-from-its-own-image-and-the-database-in-the-scanner-pod)); the same in the container `quader` of the `malware-scanner-clamav` pods, and nothing
  of the installation in its container `clamd` or in the container `freshclam` of the updater `malware-updater-freshclam` (whose
  `quader` container holds its own pair and the CA and nothing else, [malware-updater-freshclam.yaml](../../deploy/helm/quader/templates/malware-updater-freshclam.yaml)), which hold no credential at all
  ([R-HA-068](../spec/ha-and-helm.md#r-ha-068--the-malware-scanner-deployment), [R-HA-069](../spec/ha-and-helm.md#r-ha-069--the-updater-deployment-malware-updater-freshclam));
- in the `worker` pods while the image scanning is on, the worker's pair as the identity they present to the scanner, and the internal
  CA; in the main `packages` pods, the internal CA for the scan listener ([R-HA-066](../spec/ha-and-helm.md#r-ha-066--the-links-of-the-image-scanning-inside-the-chart));
- the object-store credentials only with `credentials_source: static`, per connection;
- the metrics token only with `metrics.auth: static`, in the pods of a Bastion too (its chart's own `secrets.metricsToken`);
- the accounts of the well-known repositories (`secrets.upstreamAccounts`) in the pods of `api`, `packages` and `worker`, their pools and
  endpoint pools, which build the clients of the upstreams; never in a scanner, the updater, the migration Job (which applies the
  declaration from the configuration alone) or a backup, restore or post-restore Job ([R-HA-073](../spec/ha-and-helm.md));
- the local administrator's password, the OIDC client secrets and the provider connections' client secrets (`secrets.ciProviders`) only in the
  pods of the role `api` (the main Deployment, its path pools and its endpoint pools), which serve the login and the connects; `packages`, `worker` and the Jobs never get them. The Secret that holds the local administrator's password is an administrator credential: while no security key is declared,
  whoever can read it through the Kubernetes API can sign in as the local administrator, so its RBAC is the access control of that account.
  With a key declared in `config.auth.break_glass.security_keys`, a replica refuses the password alone: the sign-in needs an assertion of
  a declared key too ([R-AUTH-048](../spec/identity-and-authentication.md#r-auth-048--second-factor-of-the-local-administrator)). The
  declared keys are public keys and no secret: they stand in the values and the rendered configuration file, and the settings status
  and `quader admin break-glass status` show their names, credential IDs and algorithms. Whoever can change the values can declare a key
  of their own, as they can replace the password Secret;
- the listener certificate (`tls.crt` and `tls.key`) only in the pods whose process serves a listener, and `ca.crt` only in the
  `worker`, `packages`, `vuln-scanner-grype` or `vuln-scanner-trivy` and `malware-scanner-clamav` pods while a scanning is on, where the links of R-HA-066 and
  R-HA-068 verify with it.

The Valkey and PostgreSQL files are mounted with `defaultMode: 0440`, read-only, without `subPath`, so a rotated Secret reaches
the process through the kubelet's swap and the next read (see [transport-encryption.md](transport-encryption.md)).

## Upstream credentials of remote repositories

Specified on 2026-11-23, not built: the upstream catalogue of a remote asks with the same credential, to the same hosts, so its answers are
that account's view ([remote-curation.md](remote-curation.md),
[H-1722](remote-curation.md#h-1722--the-catalogue-shows-what-the-upstream-credential-sees)); a catalogue host of a preset receives no
credential.

A remote repository's password (the token with `authMode: bearer`) is a secret field ([R-REPO-033](../spec/repositories-and-proxy.md),
[remote.go](../../internal/repository/remote.go), `SecretField`). Three forms exist, and each has one place:

| Form | In the request | In `repositories.config` and in every read | In `repository_secrets` |
|---|---|---|---|
| inline value | `{"value": "…"}`, through the API only, with a `version` of the writer's where it gives one | `{"set": true}` and that `version`: a number the writer chose, which says nothing of the value ([Q-TFP-7780](../spec/terraform-provider.md#q-tfp-7780--the-version-of-a-write-only-value-is-stored-beside-it)) | `sealed`: AES-256-GCM under the active key, associated data `(table, column, repo_id, field)` |
| reference | `{"secretRef": {"file": "<domain>/<name>"}}` | the reference | `secret_ref` |
| keep | `{"set": true}` | `{"set": true}` | unchanged; 422 `secret` when there is no sealed value |

The plaintext of a request exists in `Settings.pending` between the validation and the write, in an `observability.Secret`, and is
sealed in the transaction that writes the row ([secrets_store.go](../../internal/repository/secrets_store.go), `writeSecrets`). No JSON form
of the field can carry it (`SecretField.MarshalJSON`), the audit event of the update lists the member `remote` and nothing of its content,
and the idempotency layer stores a hash of the request body, not the body. A value that is wrong (a line break, over 8 KiB, empty) is
refused before anything is written; an error text never repeats a value.

The associated data binds a sealed value to its repository and field: copying the `sealed` text of one repository's row into another's
makes that repository's client fail with `502 upstream_secret_unavailable` and leaves every other repository working
([upstream/clients.go](../../internal/proxy/upstream/clients.go), `secretOf`). A reference is checked twice, when the document is written
and when the client reads it (`SecretRef.Valid`): a domain folder and a file name in it, no other path separator, no `..` and no
leading dot, so the files of the key ring and Quader's own secrets cannot be routed to an upstream whatever a row says.

The seal binds a value to its repository and field, not to the address it is sent to. That address is part of the stored
configuration, which the database's writer is trusted with as with every role binding and token
([H-543](ui-asset-store.md#h-543--a-writer-of-the-database-can-make-every-ui-replica-serve-a-script-of-its-choosing)). Through the
API a changed destination asks for the secret again (below). Quader opens the value in two files, the build of the remote's client
and the store of the repository's secrets. A test of the source refuses any other file of the binary that names the function which
opens it or the sealed column; it does not look at test files or at files behind a build tag
(`TestR_REPO_033_ARemotesSecretIsOpenedAtTwoPlaces`, [secretopeners.go](../../internal/archtest/secretopeners.go)).

A sealed value goes only where it went when it was given, and only where the upstream it was given for directs it. The client that sends it
is built with the address and the secrets of one stored configuration version (`buildSaved`,
[Q-REPO-8400](../spec/repositories-and-proxy.md#q-repo-8400--a-client-of-a-remote-repository-is-built-only-for-the-configuration-version-that-is-stored)). Whoever writes, `{"set": true}` is refused (422 `secret_value_required`)
when the update changes where the value goes, so a writer who never reads it cannot carry it to a host of its own choice
([Q-REPO-503](../spec/repositories-and-proxy.md#q-repo-503--every-writer-gives-an-upstream-secret-again-where-it-would-go-somewhere-new),
`remoteWriteRules` in [delegated.go](../../internal/repository/delegated.go)):

| The update | `{"set": true}` is refused for |
|---|---|
| another `url`: host, path, or `https` to `http` | every secret: the password, the sensitive headers and the keys of `remote.sources`, whose use the upstream's answers direct ([Q-REPO-740](../spec/repositories-and-proxy.md#q-repo-740--a-changed-address-asks-for-the-keys-of-the-module-sources-again)) |
| a new `extraHosts` pattern with `sendCredentials` | the password, the headers, the S3 key |
| a new `extraHosts` pattern that can match a host of Amazon S3, or of Google's storage ([Q-TF-120](../spec/formats/terraform.md#q-tf-120--a-new-further-host-asks-for-the-s3-or-the-google-key-again-only-where-the-key-can-go-to-it)) | the S3 key, or the Google key |
| another host in `sources.ssh.knownHosts` | the SSH key |
| more in the allow-list of a key of `remote.sources`, or that list emptied ([Q-TF-22300](../spec/formats/terraform.md#q-tf-22300--a-wider-allow-list-asks-for-its-key-again)) | that key |
| `forwardAuthOnRedirect` switched on | the password, the headers |
| `ansible.authUrl` set, moved or removed: the realm the refresh token goes to ([Q-REPO-504](../spec/repositories-and-proxy.md#q-repo-504--a-change-of-ansibleauthurl-is-a-change-of-where-the-credential-goes)) | the password, the headers |
| none of these | nothing |
| a stored section that does not load, so nothing compares | every secret |

The key an Ollama remote generated for itself stays at every change: no person gave it, and what it signs names the host that asked.

A reference is bound by its folder instead ([below](#a-reference-goes-only-to-its-domain)); an account of a well-known repository by
the host rule of its address ([below](#an-account-on-a-well-known-repository)). An Owner of a project without
`repositories:write-config` (R-AUTHZ-026) is held to more: its writes and its unsaved upstream test give a secret as a value, refuse a
reference other than the one the repository holds, and that reference does not follow the changes of the table either
([Q-REPO-127](../spec/repositories-and-proxy.md#q-repo-127--a-project-administrator-gives-an-upstream-secret-as-a-value-and-a-stored-one-stays-with-its-hosts),
[delegated-administration.md](delegated-administration.md#remote-repositories-of-a-project)).

A remote's `url` carries no query, not even a lone `?` (422 `url_no_userinfo`,
[Q-REPO-195](../spec/repositories-and-proxy.md#q-repo-195--no-remotes-url-carries-a-query)): the url is returned as written to every
reader of the configuration, so a token belongs in the secret field, never in the address.

The plaintext lives in the replica that sends a request: in the client's credential object for as long as the client is cached, and in
the `Authorization` header of the request in flight. The credential policy of the client removes every `Authorization` header and sets it
again only for the hosts of [egress.md](egress.md#which-hosts-receive-credentials), and over `https` only while the upstream itself is
`https`; a URL in the upstream's metadata cannot move a fetch to `http` (Q-ARCH-224). A rotated reference reaches a replica within 10 s
without a new client; a rotated inline value moves the repository's `config_version`, which replaces the client.

### A reference goes only to its domain

Built ([Q-REPO-493](../spec/repositories-and-proxy.md#q-repo-493--a-mounted-secret-goes-only-to-the-domain-whose-folder-holds-it), the owner's choice of 2026-11-29). The folder the operator
mounts a partner's Secret in is the binding; whoever configures a repository picks the reference and the upstream, not where the value
may go:

| Recipient | Inside the domain | Outside it |
|---|---|---|
| the upstream's host | sent | 422 `secret` at the save and the unsaved test, naming the reference, the host and the rule; 502 `upstream_secret_unavailable` for a row written around the API |
| an `extraHosts` pattern with `sendCredentials` | sent | 422 at the save unless every host the pattern can match is inside (`*.partner.example` is, `*partner.example` is not); 502 at the hop |
| a redirect with `forwardAuthOnRedirect` | sent | 502, nothing is sent to that host |
| a redirect the policy gives no credential | sent without it | sent without it, as for any secret |

"Inside" is the domain itself or a name below it on a label boundary: `registry.partner.example` and `partner.example` for the folder
`partner.example`, never `evilpartner.example`; an IP address as the folder holds only itself. The check runs where the header is built
(`CredentialPolicy.Bound`, [outbound/hop.go](../../internal/outbound/hop.go)), so no hop escapes it. What stays inside the binding: a
subdomain of the partner's domain that someone else controls (a taken-over `cdn.partner.example` receives the token), and every host
below a folder chosen too wide (a folder `example` binds all of `*.example`), and every port of a host inside it
([H-5034](#h-5034--a-mounted-secret-is-bound-to-its-domain-not-to-a-port)). Environment variables are no references: a variable's name
cannot carry a domain.

A mounted secret is also never sent in clear text ([Q-REPO-810](../spec/repositories-and-proxy.md#q-repo-810--a-mounted-secret-is-sent-over-https-only)):
the save and the unsaved test refuse a reference on an `http` upstream (422, reason `https_required`), and a hop that would carry it over
plain http is not sent (502). Plain http to a loopback address is allowed. A value typed into the repository travels over an `http`
upstream with a warning, as before.

### An account on a well-known repository

Built ([repositories-and-proxy.md](../spec/repositories-and-proxy.md) R-REPO-069, R-REPO-073; `setUpstreamRepositoryAccount`). An administrator may store
an account on a repository of the built-in project `upstream` (owner, 2026-11-20: "um zum Beispiel Rate-Limits zu umgehen oder besser
umzugehen"). It is stored and sealed as every remote's credential, in the rows above; what differs is who uses it.

- **Said plainly: whoever reads the repository pulls with the account.** A well-known repository at `internal` is read by every
  signed-in subject that is not a user flagged external or that user's token, people, CI tokens and service-account tokens alike,
  directly and through every team's virtual repository that lists it ([authorization.md](../spec/authorization.md) R-AUTHZ-030,
  Q-AUTHZ-302); at `public`, by anyone on the internet. Every one of their misses is fetched with the account. An account
  that can read more than the public registry's public content (a Docker Hub account with private repositories, a GitHub token with
  access to an organization's packages, a GitLab token of a project) hands that content to every one of those callers, under the
  installation's name ([H-1025](#h-1025--an-account-stored-on-a-well-known-repository-pulls-for-everyone-who-reads-it)). The
  installation's own private registries are not presets for that reason (T-21b).
- **The account stays with its hosts, for every caller.** The rule that an Owner's write of a project's remote must enter a stored
  credential again when its hosts change binds every caller here, holders of `repositories:write-config` included: an address override
  that moves the hosts that receive the account carries a new account or removes it (422 `secret_value_required` otherwise, also for an
  account whose password is the marker of the stored one,
  [Q-REPO-741](../spec/repositories-and-proxy.md#q-repo-741--the-marker-of-the-stored-password-is-no-new-account-for-another-address)). A release
  that moves the product's hosts removes a stored account in the reconcile of `quader migrate` and records `accountRemoved: true`
  (Q-REPO-377), so a credential never follows the product to a host nobody entered it for.
- **Every account write** needs recent authentication and is recorded with the secret as a fingerprint (R-API-007, R-OPS-016).
- **The account takes a value only** ([Q-REPO-487](../spec/repositories-and-proxy.md#q-repo-487--the-account-operation-of-a-well-known-repository-takes-a-value-only)):
  a `secretRef` is refused (422 `secret_value_required`), so a file under `config_as_code.secrets_dir` reaches a well-known repository
  through no write of the API.
- **An account from the installation's configuration** ([R-REPO-077](../spec/repositories-and-proxy.md), R-HA-073). The operator names an
  existing Secret in `secrets.upstreamAccounts.<key>`; the value never leaves the Secret's files: the migration Job sees the configuration
  (paths and the Secret's name) only, removes an account an administrator had stored, and records the change with the actor
  `system:configuration` and `account: {source, authMode}`, without a value or a fingerprint. The replica reads the files at use, as a
  reference; a username with a colon or a file that cannot be used fails that repository with `502 upstream_secret_unavailable` and is logged
  with its path only. The paths are outside `secrets_dir`, so no `secretRef` names them. The account's writes and an address that moves the
  hosts receiving it answer 409 `managed_by_config` ([Q-REPO-486](../spec/repositories-and-proxy.md#q-repo-486--a-declared-account-follows-its-registry-an-address-that-moves-its-hosts-is-refused)):
  only the operator decides where the token goes. Whoever can read the Secret through the Kubernetes API holds the account; whoever reads the
  repository pulls with it, as above. A rotation reaches every replica within the kubelet's sync and 10 s
  ([H-1940](#h-1940--replicas-send-the-old-and-the-new-token-of-a-declared-account-side-by-side-for-up-to-two-minutes)). The first
  replica that reads a new value records `repository.upstream_account.credential_changed` with the file and the Secret's name, once
  across the cluster ([Q-REPO-495](../spec/repositories-and-proxy.md#q-repo-495--a-rotation-of-a-declared-accounts-secret-is-one-audit-event-written-by-the-first-replica-that-reads-it)):
  the trail says when each new value came into use. It keeps an HMAC of each value under a random key the key ring seals
  (`upstream_account_credential`), never the value; a value that returns after another one is not recorded again
  ([H-2542](#h-2542--a-declared-accounts-earlier-value-that-returns-writes-no-event)).

### The development profiles' Docker Hub account

Built for the two development profiles only ([architecture.md](../spec/architecture.md) Q-ARCH-1066 to Q-ARCH-1069,
[local-profile.md](../developer/local-profile.md#the-docker-hub-account)); nothing of it is in the product, the chart or an image. The owner
keeps his Docker Hub user and a read-only access token in `<main checkout>/.dev/credentials/upstream-registries.env` (mode `0600` in a
directory of `0700`, ignored by git and by the image build), and [upstream-accounts.sh](../../deploy/dev/upstream-accounts.sh) hands it to
Quader the way an operator declares an account above: the UI profile through `repositories.upstream_accounts` of its configuration, the kind
profile through the Secret `quader-upstream-docker-hub` that `secrets.upstreamAccounts` names.

- **Where the value goes.** `sed` reads it from the file into a file (`umask 077`, renamed into place) under the profile's state:
  `.dev/ui-dev/upstream-accounts/docker-hub/` or `.dev/upstream-accounts/docker-hub/`. From there `kubectl create secret --from-file` and
  `base64` read it; the Secret's manifest and the nodes' Docker configuration go through pipes, into `kubectl apply --server-side` (no
  `last-applied-configuration` annotation holds the data) and into each node's `/var/lib/kubelet/config.json` (mode `0600`). The source
  file is never sourced. No value becomes a shell word, so a `bash -x` trace, the process list, the profiles' logs and the pipeline's
  failure capture hold key names and paths only; `TestTheAccountFileReachesTheProfilesAndNoTraceShowsAValue`
  ([internal/tools/devprofile](../../internal/tools/devprofile/upstream_accounts_test.go)) runs the script with `bash -x` and made-up values
  and fails on a value, or its base64, in the trace, the output or an argument of `kubectl`.
- **Who uses it.** The main checkout's instance 1 of the UI profile and its kind cluster; a git worktree and the instances 2 to 8 read no
  account unless `UPSTREAM_ACCOUNTS_FILE` names a file (Q-ARCH-1067), so a builder's run never pulls with it unasked. A placeholder or an
  empty value is no account; every CI leg has no file.
- **What stays exposed** on the machine and in the kind cluster is below:
  [H-1942](#h-1942--the-development-profiles-keep-the-owners-upstream-token-in-plaintext-files-of-the-machine),
  [H-1943](#h-1943--the-kind-profiles-cluster-holds-the-owners-upstream-token-where-its-kubeconfig-and-its-nodes-reach), and the shared
  allowance, [H-1944](#h-1944--the-profiles-and-the-owners-installation-draw-on-one-docker-hub-accounts-allowance). Whoever can read
  `upstream/docker-hub` of a profile pulls with the account (H-1025); the UI profile listens on the loopback address only.

## The stored-secret key ring

A key ring holds the keys with which the database's sealed columns are encrypted (R-ARCH-021). Keys are loaded from
`secrets.encryption_key_files`; the active key is `secrets.active_key_id` ([config/secrets.go](../../internal/config/secrets.go)).

- **File form.** A key file holds 32 random bytes. A file of exactly 32 bytes is the key itself. Any other file is base64 text
  that decodes to 32 bytes, standard or unpadded. The check of the exact length comes before any trimming, because a random
  key may start or end with a white-space byte ([secrets/keyring.go](../../internal/secrets/keyring.go), `readKeyFile`).
- **Key ID.** The file name without `.key`. It must match `^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`, and no two files may share one
  ([keyring.go](../../internal/secrets/keyring.go), `Load`).
- **Ring.** Every listed key opens values; only the active key seals. The active ID must be one of the listed keys
  ([config/secrets.go](../../internal/config/secrets.go), `Validate`). The chart takes the first key of `secrets.encryption.keys`
  as active ([_helpers.tpl](../../deploy/helm/quader/templates/_helpers.tpl)).
- **Fingerprint.** `Fingerprint` is an HMAC-SHA-256 under a key derived with HKDF-SHA-256 from the active key, info
  `quader fingerprint v1`. It has no call site.
- **Journal signature.** The entries of the revocation journal in object storage are signed with HMAC-SHA-256 under a key derived in the
  same way, info `quader revocation journal v1`, with the key's ID beside the signature
  ([authenticator.go](../../internal/journal/authenticator.go), [Q-HA-588](../spec/ha-and-helm.md#q-ha-588--an-object-of-the-revocation-journal-is-the-signed-text-of-its-entry)). What it protects
  is on [backup-and-restore.md](backup-and-restore.md#the-revocation-journal).
- **List cursors.** The cursor of every list is sealed with AES-256-GCM under a key derived in the same way, info
  `quader list cursor v1`, its nonce under `quader list cursor nonce v1` ([cursor.go](../../internal/api/edge/cursor.go));
  what that protects is on [api-edge.md](api-edge.md#the-cursors-of-the-lists).
- **Read sets.** The fingerprint of what a caller reads of a repository, from which the `ETag` of a filtered document is made, is an
  HMAC-SHA-256 under a key derived in the same way, info `quader read set v1` ([virtual.go](../../internal/formathost/virtual.go),
  `readSet.Fingerprint`). The same key seals the marks a format makes of its own (`ReadScope.Seal`). Nothing made with it is stored. What it stands for is on [permissions.md](permissions.md).
- **Canary.** `SealCanary` and `CheckCanary` seal and open a known text in the `secret_key_canary` row of a key. Every role checks
  them at start, before it serves ([wire_api.go](../../internal/app/wire_api.go), `wireKeyRing`, `verifyKeyRingCanaries`): a replica
  refuses to start when sealed rows reference a key ID its ring lacks (`RequireKeys`, which names the missing IDs; the session-bound
  column of the connected accounts is not counted, [Q-AUTH-613](../spec/identity-and-authentication.md#q-auth-613--a-provider-access-is-sealed-with-a-key-that-needs-the-session-cookie)), and when its ring
  cannot open the canary of a key ID it holds (the same ID with other key material); a key ID without a canary gets one. The restore
  runs the same checks against the backup's key IDs ([restore/checks.go](../../internal/backup/restore/checks.go)). A reference file of
  a remote repository is not part of it: each replica resolves those in the background after start, without holding readiness
  ([Q-REPO-497](../spec/repositories-and-proxy.md#q-repo-497--a-credential-read-from-a-file-is-checked-in-the-background-after-start-and-never-holds-readiness)).
- **Errors.** Errors name the file or the key ID, never key material. `MismatchError` lists missing key IDs only
  ([keyring.go](../../internal/secrets/keyring.go), `MismatchError`).
- **Logging.** `KeyRing` implements `String` and `LogValue` with the key IDs only ([keyring.go](../../internal/secrets/keyring.go)).

## The envelope and its additional data

A sealed value is stored as `v1:<key ID>:<base64(nonce ‖ ciphertext ‖ tag)>`:

- AES-256-GCM with a random 96-bit nonce per value, from `crypto/rand`;
- the key ID is in clear, so a value under an old key is found and re-sealed by its ID, and an unknown ID names only the ID
  (`ErrUnknownKey`);
- the additional data binds the value to its row and column. It is the strings `quader/sealed/v1`, the table name and the
  column name, then the count of primary-key parts, then each primary-key part, every string prefixed with its length as an
  unsigned varint ([keyring.go](../../internal/secrets/keyring.go), `aad`). A value moved to another row or column fails
  authentication (`ErrAuthentication`), and two different row keys do not encode alike (`("a:b")` and `("a", "b")` differ);
- a row key with the wrong number of parts is refused (`ErrRowKey`), and a column that is not registered cannot be sealed or
  opened (`ErrUnregistered`).

Rotation: a value under a key other than the active one is re-sealed (`Reseal`, `NeedsReseal`), a value under the active key is
left as it is, so the re-encryption job is idempotent. The procedure in [R-ARCH-021](../spec/architecture.md#r-arch-021--encryption-of-stored-secrets-and-the-stored-secret-key)
adds the new key first (decrypt-only on every replica), makes it active, re-seals, and removes the old key last, once no restore can go to a
point in time before the newest journal entry it signed (`journal_signed_until`, [Q-HA-590](../spec/ha-and-helm.md#q-ha-590--a-retired-key-stays-until-no-restore-reaches-behind-the-newest-entry-it-signed)). The first start of a replica
with the new key active records when it became active in the key's canary row (`activated_at`, `MarkSecretKeyActivated`), which the
encryption status and the storage page show as **Active since**.

## Redaction

Secrets are kept out of every log record, span attribute, error text and ring-buffer record. The mechanism is in
[observability/redact.go](../../internal/observability/redact.go):

- a `Secret` type whose string forms are the marker `[REDACTED]`; only `Reveal` returns the value, and only the code that needs to
  send it calls that. `config.Secret` does the same for configuration values ([config/secret.go](../../internal/config/secret.go));
- attribute keys containing `password`, `secret`, `token`, `authorization`, `cookie`, `api_key`, `apikey`, `private_key` or
  `credential` have their value replaced (`token_id` and `token_type` are exempt);
- free text: `qdr_<prefix>_<value>` tokens keep the prefix and lose the value, and so do the CI providers' tokens (`ghu_`, `gho_`,
  `ghs_`, `ghr_`, `ghp_`, `github_pat_`, `glpat-`, `ATATT`), `Bearer` and `Basic` values are replaced, URL user
  information is replaced up to the last `@` before the authority ends, the poll secret of a `/auth/cli/` path and the query of a login's
  or a connect's callback are replaced, and
  the values of the configured query parameters (`log.request.redact_query_params`) are replaced; by default these name the
  parameter that carries the secret of each well-known signed address (S3's and Google Cloud Storage's signature and credential,
  `sig` of an Azure SAS, `Signature` of a CloudFront link, Galaxy's `validate_token`, Docker Hub's `verify`, GitHub's `jwt`,
  `hmac`, Quay's `cf_sign`);
- **addresses of other systems** (R-OPS-013 rule 7, [Q-OPS-426](../spec/operations-and-observability.md#q-ops-426--an-address-of-another-system-keeps-its-path-and-the-names-of-its-query-a-value-only-where-quader-wrote-it)):
  an address Quader asks or an upstream hands back keeps its scheme, host, port, path and the names of its query; a value only for a
  parameter Quader writes itself (`ProductQueryParams`) and only when Quader built the address. A redirect's target, such as the
  signed address of a CDN or an object store a download is sent on to, keeps no value on any host. The same rule rewrites every
  absolute address in free text. A list of signatures to hide fails open at the next scheme; the list of what Quader writes fails
  closed.

The redaction runs in the output handler's `replaceAttr`, below the per-component level, so a temporary log-level override
([R-OPS-012](../spec/operations-and-observability.md#r-ops-012--log-levels-and-temporary-overrides)) changes which records are written,
never what a record keeps: a `debug` record of a component passes the same rules as its `info` records. Neither an override nor a
configured level silences the request log or the log copy of the audit trail
([Q-OPS-550](../spec/operations-and-observability.md#q-ops-550--the-request-log-and-the-log-copy-of-the-audit-trail-follow-no-level)).

Where an address of an upstream is held, and in which form:

| Place | Form |
|---|---|
| The upstream log's `url` ([roundtripper.go](../../internal/outbound/roundtripper.go)), the client span's `url.full` ([tracing.go](../../internal/observability/tracing.go)) | rule 7, hop by hop: the first hop keeps Quader's values, a redirect's hop none |
| The upstream log's `error`, every other log field and message, every exported span attribute, error texts | free text: rule 7 on every absolute address, the redaction list on the rest |
| The `upstream_url` of an item and of a cache entry ([metadata.go](../../internal/proxy/metadata.go) `finalAddress`, [commit.go](../../internal/items/commit.go) `upstreamAddress`), and so the event `artifact.cached`, the item's and the cache's API answers, the signature origin and Quader's provenance statement | rule 7 of the address the bytes came from; a redirected download's keeps no value |
| The failure of a download (its address and target, [failure.go](../../internal/proxy/failure.go)), the connection test's probe address and realm ([probe.go](../../internal/proxy/upstream/probe.go)), the importer's messages | without the query (`ScrubURLPath`), as their screens say |
| The excerpt of an upstream's error answer and the detail of a failure inside Quader, the catalogue's error detail, the trust root's refresh failure | free text |
| A job's error (`job.error`'s `detail`, [worker.go](../../internal/jobs/worker.go) `jobDetail`) | free text, scrubbed by the worker when it writes the row, whatever the job kind |
| Other stored failure texts of another system's error: the signature database's `last_error` (the updater's link, a scanner's refusal; [task.go](../../internal/malware/database/task.go)), an image scan's `error_detail` (the scanner's and the analyser's text; [service.go](../../internal/vuln/imagescan/service.go) `record`), a blob copy's `last_error` (the object store's; [queue.go](../../internal/blob/reconcile/queue.go) `failureText`), a backup run's `error` and report ([runstore.go](../../internal/backup/runstore.go) `scrubbedRecord`) | free text, scrubbed where the row is written; the audit details pass the same scrubber in the recorder ([row.go](../../internal/audit/row.go)) |
| The mirror's failure text (`mirror_state.last_error`) | a host for every address ([end.go](../../internal/mirror/end.go) `sanitize`, [H-530](#h-530--the-mirror-status-shows-the-engines-failure-text-as-stored)) |
| A mirror's failed package (`mirror_pending.failure`, [fill.go](../../internal/mirror/fill.go) `failPackage`) | the download queue's form: addresses without the query, no request header, the upstream's words only to who may change the remote ([R-REPO-086](../spec/repositories-and-proxy.md#r-repo-086--a-mirrors-failed-packages-say-why)) |
| A version a mirror left out (`mirror_skipped.detail`, [fill.go](../../internal/mirror/fill.go) `keptSkips`) | a host for every address, as the mirror's failure text |
| A download's attempt details after DL-WHY (the exchanges, the bytes, the trace ID, the earlier attempts; [remote-curation.md](remote-curation.md#the-bounds-on-what-an-upstream-answers)) | addresses without the query, no request header, no cookie, no body but the upstream's excerpt with every URL's query cut |
| The download overview's rows (`upstream_download_finished`) and metrics labels | no address: a repository path, a class and a code; labels hold the purpose and the status |

The scrubber runs before a field is cut to its length, so a secret is never split into a fragment that no pattern recognises
(`clipField`, [requestlog.go](../../internal/observability/requestlog.go)). The span exporter scrubs its attributes through a
wrapper ([tracing.go](../../internal/observability/tracing.go), `scrubExporter`).

The status of a mirror (`GET /api/v1/projects/{projectKey}/repositories/{repoKey}/mirror`, R-REPO-056) shows `errors.lastMessage`, the failure text the engine
stored in `mirror_state.last_error`; the status adds no scrubbing of its own, so the rule that the text names hosts and never a URL or
a credential is the engine's ([H-530](#h-530--the-mirror-status-shows-the-engines-failure-text-as-stored)).

The in-memory ring buffer holds the same lines the log handler writes, bounded by record count and bytes, and a record above
16 KiB is kept as a stub ([ring.go](../../internal/observability/ring.go)). Standard output is not bounded, which is
[H-70](#h-70--the-standard-output-log-carries-every-record-in-full).

A support bundle ([R-OPS-027](../spec/operations-and-observability.md#r-ops-027--support-bundle)) leaves the installation by hand, so
every file of it passes a second door at the writer ([support/redact.go](../../internal/support/redact.go)): the scrubber above, then
the shapes of other systems' credentials wherever they stand (a PEM private key, a JSON Web Token, an AWS or Google Cloud access key, a
Hugging Face Hub token, a `password=` or `"secret": …` assignment in free text), and in JSON the whole value of a member whose name says
it holds a secret. The ring buffer's records pass it again. Audit events, users, groups, token records, package content and request
bodies are never collected, and `MANIFEST.json` lists every file so the administrator can read the bundle before handing it on. The two
binary profiles and the goroutine dumps lose every profiling label at the writer ([profile_labels.go](../../internal/support/profile_labels.go),
[Q-OPS-494](../spec/operations-and-observability.md#q-ops-494--a-bundle-drops-every-profiling-label-at-the-writer)): a label's value is
whatever the code that set it was handed, a dependency's included, and the profiles keep functions, files, lines and values. A secret of
an unknown shape is [H-3630](#h-3630--a-credential-of-an-unknown-shape-in-free-text-reaches-a-support-bundle-or-an-audit-event).

## A failed answer in the browser

Every failed call of the web UI shows what the browser knows of its answer and copies it as one text for a ticket
([R-UI-216](../spec/api-and-ui.md#r-ui-216--a-failure-shows-every-fact-of-its-answer),
[Q-UI-1186](../spec/api-and-ui.md#q-ui-1186--a-failures-facts-leave-out-every-credential-and-show-a-foreign-body-as-text)). The facts
come from one function, `apiErrorOf` in [failure.ts](../../web/src/app/core/http/failure.ts), for the interceptors and the upload's
own client alike, and leave out what carries a credential:

- **Nothing of the request but its method and its path.** No request header (the session cookie, the CSRF token, the
  `Idempotency-Key`, an `Authorization`), no request body (a password, a token's secret), no cookie.
- **A query parameter that carries a credential is named without its value** (`token=[redacted]`): a name that contains `token`,
  `signature`, `secret`, `password`, `passwd` or `credential`, `sig`, `api_key`/`apikey`, and the `X-Amz-` and `X-Goog-` parameters
  of a signed address. No call of the UI carries one today (verified 2026-11-25: the sign-in sends its password in a body, a signed
  download link is a navigation of the browser, not a call); the rule is for the one that will.
- **The answer's headers that a script may read**, less `Set-Cookie`, `Set-Cookie2`, `Authorization`, `Proxy-Authorization` and
  `Cookie`; the address of a `Location`, `Content-Location`, `Link` or `Refresh` header loses its credential parameters by the same
  rule.
- **The body of an answer that is no problem document**, a gateway's error page, as text at most 4,000 characters, and never as
  markup: Angular's interpolation writes it as a text node. **Never the body of a successful answer that could not be read**: it may
  be a token's secret that a proxy broke (R-UI-043); the notice says only that it could not be read, with the parser's message.

The viewer sees nothing the browser did not already hold: the same answer was readable in the browser's developer tools. What
changes is that **Copy report** puts it into a text that travels, which [H-1960](#h-1960--a-failures-report-carries-what-the-answer-named)
names.

## A connection test's result in the browser

**Test connection** of a remote repository and of an upstream registry shows its stages and what each learned, and copies them as one
text (R-UI-288, [Q-UI-1226](../spec/api-and-ui.md#q-ui-1226--a-tests-result-shows-what-it-learned-in-one-shared-component-with-copy-report)).
Unlike a failed answer, these facts come from the server, which knows the repository's credential, so the server leaves it out
([Q-REPO-628](../spec/repositories-and-proxy.md#q-repo-628--the-upstream-tests-answer-is-its-stages),
`addressOf` of [probe.go](../../internal/proxy/upstream/probe.go), `credentialValues` and `encodedForms` of
[probe_body.go](../../internal/proxy/upstream/probe_body.go), the exchange of [conntest.go](../../internal/outbound/conntest.go)):

- **An address without its query and its user information**: the address the probe asked and the token service's realm. A signed
  address carries its credential in the query.
- **How the credential went, never what it is**: `credential` is `none`, `basic` or `bearer`.
- **The token service's status, never its accepting body**: the body of a login's `200` is the token; a refusal shows its head and
  first KiB.
- **A failed stage's answer as text, with the credential replaced**: the answer's head and its first KiB, in which every value the
  server sent as the credential (the `Authorization` value, its token or Base64 part, a Basic password, each also escaped and in
  Base64-URL) reads `[redacted]`, and a body cut inside such a value loses its start; the head's credential headers read `[redacted]`.
  The browser writes the text as a text node, never as markup.

Who sees it: whoever may run the test, a holder of `repositories:write-config` or the project's Owner (R-AUTHZ-026), the same who may
point the repository at that address. An egress refusal names the refused address and the rule (`egress_denied`), and an internal
service's error page is shown to them and to nobody else; what that adds to the test's channel is
[H-282](egress.md#h-282--the-upstream-test-tells-its-caller-what-it-sees-of-an-address).
**Copy report** puts the facts into a text that travels, as [H-1960](#h-1960--a-failures-report-carries-what-the-answer-named) says of a
failure; a credential the upstream returned in another form is [H-2000](#h-2000--a-credential-an-upstream-returns-in-a-form-not-foreseen-is-shown).

## What a process holds, and what Valkey may hold

A replica holds in memory the key ring and the credentials it has read, for as long as it uses them. The plaintext of a sealed
value exists only while a request needs it. Nothing Quader writes to disk holds a credential: the spool holds bodies of running
uploads, with mode `0600` and UUID names ([spool.go](../../internal/blob/spool.go)), and its contents are not encrypted by Quader
([H-2](../spec/architecture.md#h-2--the-upload-spool-is-not-encrypted-by-quader)).

Valkey holds coordination state and the negative cache of remote repositories. Keys are built from registered families with a
mandatory expiry ([valkey_keys.go](../../internal/cluster/kv/valkey_keys.go)); their parts match `[A-Za-z0-9_-]`. Nothing Quader
serves is read from Valkey and no positive authentication or authorization result is ([spec Q-ARCH-16](../spec/architecture.md#q-arch-16--what-valkey-may-hold)).
What a Valkey writer can do is on [roles-and-trust-boundaries.md](roles-and-trust-boundaries.md).

## The audit forward

`npm audit`, `pnpm audit` (pnpm 11 and later) and `yarn npm audit` post a project's dependency names and versions to the
registry. A remote repository forwards them to its advisory provider ([R-NPM-038](../spec/formats/npm.md#r-npm-038--security-audit-endpoints),
[handlers_audit.go](../../internal/formats/npm/handlers_audit.go)); a virtual repository forwards through its first forwarding
remote member. This is the one place where Quader sends data a client posted to a third party.

| What | Leaves the installation | Is withheld |
|---|---|---|
| A name the forwarding remote holds a stored upstream document for (`npm_remote_packages`, also one marked gone) | yes, with the versions the client listed | — |
| A name that a package row or a tombstone of any npm local repository holds | — | `local` |
| A name a namespace claim of any scope of an npm local repository covers | — | `claimed` |
| A name a pin rule of the requesting virtual repository selects | — | `pinned` |
| A name the remote never fetched, one its or the virtual repository's patterns refuse, one the caller may not read on the forwarding remote (its grants, role, token scope and endpoint, decided through the addressed repository, Q-NPM-81), and what is no npm name | — | `not_proxied` |

One statement decides all of it before the provider is asked (`NPMAuditNames` in
[npm_remote.sql](../../internal/meta/postgres/queries/npm_remote.sql)), on committed rows, so a claim made a moment ago on another
replica withholds already. The withheld names are counted in `quader_npm_audit_names_withheld_total{repo,reason}` and named, as a
count, in the `npm-notice` header of the answer. Nothing of the request is stored, logged beyond the access record, or kept in Valkey.

Where the request goes and what travels with it:

- **The provider** is `npm.audit.providerURL` of the forwarding remote, by default its upstream URL. The URL is `https` and carries no
  user info, query or fragment (the schema and `settingsOf` refuse them), because the repository document is shown in clear to every
  holder of `repositories:read-config` (H-303 of the settings form's work). A credential never travels in it.
- **The connection** is the remote's upstream client ([egress.md](egress.md#which-connections-are-checked)): the address policy, the
  trust store and the redirect rules apply, and a refusal is `502 egress_denied` with the security event `proxy.egress_denied`.
- **The credential** is the remote's sealed upstream credential, added by the client's credential policy only on a request to the
  upstream origin or to an `extraHosts` entry with `sendCredentials: true`
  ([egress.md](egress.md#which-hosts-receive-credentials)). A `providerURL` on another host gets no credential.
- **The answer** is the provider's body, passed to the client unchanged and bounded to 128 MiB; Quader does not check what it says
  ([H-300](#h-300--the-advisory-providers-answer-is-trusted-as-it-is)).

What the audit does not send: the client's own credential (the request to the provider is Quader's), the `npm-command`, `npm-session`
and other client headers, the project's name, and any name of the table's lower rows. What it does send is still the combination of
public names a project uses: [H-34](../spec/formats/npm.md#h-34--audit-forwarding-discloses-the-dependency-set).

## The release pipeline's credentials

The workflows that test, release and publish Quader hold credentials that the running installation never sees, but that
decide what every installation pulls: the image and the chart. They are secrets of the organisation
([releasing.md](../developer/releasing.md#secrets-and-settings)), and each job that names one receives it. Every action is
referenced by a tag, not by a commit (the owner's decision of 2026-10-31,
[ADR-130](../decisions.md#adr-130--the-organisations-ci-and-release-standard)), so the third-party actions of a job run with
what that job holds:

| Credential | What it can do | Jobs that hold it | Third-party actions in those jobs |
|---|---|---|---|
| `DOCKERHUB_PAT`, the access token of the Docker Hub user `guidedtraffic` | push the five images build.yml publishes (`docker.io/guidedtraffic/quader`, `quader-docs`, `quader-bastion`, `quader-docs-search`, `quader-docs-search-postgres`) under any tag | two jobs of [build.yml](../../.github/workflows/build.yml) and no other workflow ([H-80](../spec/ha-and-helm.md#h-80--self-hosted-runners-build-the-code-of-every-pull-request)): `Build Docker Image` and `Build the docs search images`, which push | the `docker/*` build actions, `softprops/action-gh-release@v3`, and the throwaway registry container (the image `SBOM_GENERATOR_REGISTRY_IMAGE`, by digest) that holds no credential and shares Docker's default bridge network with the builder and the `RUN` steps of the image build (the generator is referenced by digest, so none of them can replace what the builder runs) |
| `DOCKERHUB_READ_TOKEN`, a token of the same user that reads public repositories only | pull public images against the account's limit | the jobs of [release.yml](../../.github/workflows/release.yml) and [performance.yml](../../.github/workflows/performance.yml) that pull images, on pull requests from this repository's branches too, and the two jobs of build.yml that only read: `Release Helm Chart to GitHub Pages` (the five tags it writes into the charts) and `Docker Scout report of the released images` | `docker/*` (`docker/scout-action@v1` among them, which reads that login), `aquasecurity/trivy-action@v0.36.0`, `azure/setup-helm@v5`, `azure/setup-kubectl@v5`, `softprops/action-gh-release@v3` |
| `APP_CLIENT_ID`, `APP_PRIVATE_KEY`, the organisation's GitHub App | an installation token for this repository: tags, releases (a release starts build.yml), commits and pushes to any branch | `Semantic Release` (release.yml, token with `contents: write` and nothing else: the tag, the release, and since [Q-ARCH-811](../spec/architecture.md#q-arch-811--the-pipeline-writes-the-evidence-record-and-the-coverage-badge-onto-the-branch-coverage-main-holds-neither) the push of the branch `coverage` by [publish-coverage-record.sh](../../tools/publish-coverage-record.sh), which never pushes `main` and never forces; a token cannot be limited to one branch, so the branch adds no reach the job did not have. The token has no `workflows` permission, so it cannot create or change a workflow on any branch: GitHub refuses such a push, and a commit on `coverage` holds the record and the badge alone ([Q-ARCH-1040](../spec/architecture.md#q-arch-1040--a-commit-on-the-branch-coverage-holds-the-record-and-the-badge-alone))), `renovate` ([renovate.yml](../../.github/workflows/renovate.yml), token with every permission of the App) | `Semantic Release`: none, only `actions/*`; `renovate`: `renovatebot/github-action@v46.3.10` |
| `GITHUB_TOKEN` of release.yml (the workflow default is `contents: read`) | `coverage-evidence` and `Semantic Release`: `actions: read` beside `contents: read`, to list the runs of `main` and download their report, record and badge artifacts. The artifacts taken come only from runs of this repository started by a push, a schedule or a dispatch, never from a pull request's or a fork's run, and only from runs of the commit itself or an ancestor | `coverage-evidence`, `Semantic Release` | as above; the token goes to `curl` on standard input, never on its command line |
| `GITHUB_TOKEN` of build.yml (the workflow default is `contents: read`) | `Build Docker Image`: `contents: write`, for the release's assets; `Release Helm Chart to GitHub Pages`: `contents: write`, for the release's assets and the push of the `gh-pages` branch that serves the chart repository, and `pages: write`, which no step of the job uses (GitHub Pages builds the site from the push); `Build the docs search images` and `Release the Terraform provider`: `contents: write`, for the release's assets; `Docker Scout report of the released images`: `contents: read`. No job holds `attestations` or `actions` | the five jobs of build.yml | as for `DOCKERHUB_PAT` in the two image jobs; `docker/login-action@v4`, `azure/setup-helm@v5` and `softprops/action-gh-release@v3` in the chart job; `docker/login-action@v4` and `docker/scout-action@v1` in the report's; `actions/setup-go@v7` and `softprops/action-gh-release@v3` in the provider's job |
| GitHub's ID token of `Release the Terraform provider` (`id-token: write`, the only job that holds it) | asked for by the publish step with the owner's installation as audience (`QUADER_URL`) and exchanged there for a CI token that the installation's mapping lets deploy into one Terraform repository; the CI token is revoked when the step ends ([Q-TFP-36](../spec/terraform-provider.md#q-tfp-36--the-release-job-signs-in-with-its-id-token-and-reads-the-installation-from-two-variables)). Whoever may create a release tag decides what that job publishes ([H-3034](../spec/terraform-provider.md#h-3034--whoever-may-create-a-release-tag-in-the-github-repository-publishes-a-provider-into-the-installation)) | `Release the Terraform provider` | `actions/setup-go@v7`, `softprops/action-gh-release@v3`; the request token is in every step's environment of that job |
| `GITHUB_TOKEN` of performance.yml (the workflow default is `contents: read`) | `vuln-perf`: `issues: write`, to open a regression issue after a miss or a failed run; it can open, edit and comment on every issue of the repository. The other jobs: `contents: read` | `vuln-perf` | `docker/login-action@v4` (with `DOCKERHUB_PAT` in the same job) |

**The job token in release downloads.** The jobs that download a GitHub release asset send their `GITHUB_TOKEN` to github.com, in the request for the release URL (not to the API), and to no other host. The request is the one `actions/setup-go` makes with its default token; github.com does not validate the header on that route (measured during the incident of 2026-11-08), so the token is not what makes the download work, and it is sent anyway. [tools/github-download.sh](../../tools/github-download.sh) sends it on stdin in a request that does not follow redirects, and fetches the redirect target (the storage host) in a second request without it. The steps that hold the token while they run are the buildx installation of a job that needs the pinned plugin, `make dev-charts` (the haproxy-ingress and cloudnative-pg archives) and `make promtool`; each runs only that download (`make trivy` downloads nothing from GitHub since 2026-11-21: it takes the analyser out of `TRIVY_IMAGE` with Docker's login and holds no `GITHUB_TOKEN`), and the steps of `make dev-up` and `make chart-test` do not hold it. The token's scope is `contents: read` in every job that sends it. The job `build`, whose token is `contents: write`, sends a placeholder
in its place (the input `job-token: 'false'` of [install-buildx](../../.github/actions/install-buildx/action.yml)): github.com answers the
request on the header's presence (Q-ARCH-356), so the writing token is in no download step's environment. Should github.com start to
check the header, that one download fails, and only when the runner lacks the pinned plugin. The token is never printed or written to a file. Without a token (a local run) the same download is unauthenticated. The digest of the archive, not the request, decides what is used.

**What a release job takes from a test job.** Nothing unchecked. A job that publishes restores no shared cache, since any test job can
write one; the one archive it does take from a cache, Docker Buildx, is checked against its pinned digest. `Release the Terraform
provider` downloads its Go modules itself, checked against `go.sum`. `Semantic Release` reads the evidence record's and the badge's files
by name out of their artifacts and unpacks nothing
([Q-ARCH-1682](../spec/architecture.md#q-arch-1682--a-job-that-publishes-takes-nothing-from-a-test-job-unchecked)). It installs its npm
packages without their install scripts and checks the registry's signatures before any of their code runs beside the App's token
([Q-ARCH-1683](../spec/architecture.md#q-arch-1683--the-release-tooling-is-installed-without-install-scripts)); a package
that is signed and bad still runs in the release step.

No job runs in a GitHub environment with protection rules, so the secrets are bound to nothing but the job that names them.

## What this does not cover

The gaps of the spec pages whose mechanism this page describes:

- [H-2](../spec/architecture.md#h-2--the-upload-spool-is-not-encrypted-by-quader): the upload spool is not encrypted by Quader.
- [H-8](../spec/repositories-and-proxy.md#h-8--the-stored-secret-key-sits-on-every-replica): the stored-secret key sits on every replica.
- [H-55](../spec/architecture.md#h-55--a-key-file-changed-under-the-same-name-stays-in-memory-until-a-restart): a key file changed under the same name stays in memory until a restart; a chart change of the key list rolls every replica.
- [H-5183](../spec/terraform-provider.md#h-5183--a-secret-replaced-under-the-same-version-is-no-drift): a remote's secret replaced under the same version is no drift for the Terraform provider.
- [H-34](../spec/formats/npm.md#h-34--audit-forwarding-discloses-the-dependency-set): the audit forward discloses the dependency set.
- [H-80](../spec/ha-and-helm.md#h-80--self-hosted-runners-build-the-code-of-every-pull-request): self-hosted runners build the code of every pull request, whose branch can change the workflow to name `DOCKERHUB_PAT`.

### H-3630 · A credential of an unknown shape in free text reaches a support bundle or an audit event

Component: the redaction of a bundle ([redact.go](../../internal/support/redact.go), Q-OPS-489) and the scrubber of an audit event's details
(`scrubbed` of [row.go](../../internal/audit/row.go), R-OPS-013). Subject: whoever receives a bundle from the administrator; whoever reads
`audit_event` or an export of it. Live today for any free text these hold:

| Where | Which text | What stays |
|---|---|---|
| A support bundle | a log record, a goroutine dump, a metric's label value, a source's error, a statement of `pg_stat_statements` (where `slowQueries` is asked and the extension installed) | a secret that has none of the shapes the redaction knows and stands without a key that names a secret |
| An audit event's details | a string a producer puts into `details`; a journal entry is not scrubbed (H-5096) | what the log scrubber alone does not know: a bare password, a hash, a third-party token without a scheme, the first parameter of a form body quoted in a text, which has no `?`, `&` or `;` before its name; a key is not judged by its name there |

What makes it real: for a bundle, a password an upstream echoes in an error message without `password=`, or a literal in a slow statement;
for the audit trail, a producer change that adds a field with such a value. The manifest of a bundle lists every file so the administrator
can read it before handing it on; what would close the gap is a known shape for that secret or keeping such text out of the source. Accepted
by the owner on 2026-12-15 ("(a) So lassen"): shapes are added as they turn up.

### H-3730 · A dependency's profiling label stands in a crash's traceback on standard error

Component: the Go runtime's traceback, which prints a goroutine's labels in its header since Go 1.27
([Q-OPS-494](../spec/operations-and-observability.md#q-ops-494--a-bundle-drops-every-profiling-label-at-the-writer)). Subject: whoever
reads the replica's standard error in the platform's log stack. Dormant: the module's own code sets no label
(`TestR_OPS_027_NoCodeSetsAPprofLabel`), and the one dependency found that can, gRPC's server, does so only under
`GRPC_GO_SERVER_GOROUTINE_LABELS` and with a method's name. What makes it real: a dependency that labels a goroutine with data it is
handed, and a panic or `SIGQUIT` in that goroutine. A support bundle drops the labels; the traceback is written by the runtime, past
every scrubber.

### H-1025 · An account stored on a well-known repository pulls for everyone who reads it

Stage: the account of a repository of the project `upstream` ([repositories-and-proxy.md](../spec/repositories-and-proxy.md) R-REPO-069,
built). Subject: whatever the account can read at its registry beyond the public content, and the account's pull
allowance.

- **Live by design.** Quader does not know what an account can read; a fetch through the repository
  sends it for every miss of every caller the repository's level and the global policies on it admit. An account with access to private content at
  the registry turns that content into content of the installation, readable by those callers without any grant that names it. The
  admin page says so beside the account's fields (R-UI-188); nothing checks it.
- What makes it real: an administrator who stores a personal or organization account instead of an account that reads only public
  content. Use an account made for pulling public content, or keep the repository `private` and grant it through global policies.

### H-70 · The standard-output log carries every record in full

Stage: every log record written to standard output, which the platform's log stack collects
([observability/ring.go](../../internal/observability/ring.go) bounds only the in-memory copy).

Dormant: the in-memory copy is bounded, but the line on standard output is the whole record. A record above 16 KiB is kept in
the ring as a stub with its head and its original size, while standard output keeps all of it. The request log clips the
user agent, path and host before they reach a record ([requestlog.go](../../internal/observability/requestlog.go)), so the
gap becomes live only with a new attribute that carries client data unclipped, or with a value that a scrubber pattern does not
match. Subject: the log storage of the platform, which keeps what standard output carries.

### H-300 · The advisory provider's answer is trusted as it is

Stage: the answer of an audit forward ([handlers_audit.go](../../internal/formats/npm/handlers_audit.go), `handleAudit`,
[R-NPM-038](../spec/formats/npm.md#r-npm-038--security-audit-endpoints)).

Live wherever a remote forwards (the default). Quader passes the provider's 200 body to the client unchanged; it checks neither its
shape nor a signature. Subject: what `npm audit`, `pnpm audit` and `yarn npm audit` report to developers and CI gates. A provider, or
whoever controls the path to it, can leave out advisories (a vulnerable package reported clean) or add false ones (a build blocked).
The TLS verification of the upstream client protects the path; the provider itself is the operator's choice, by default the upstream.

What makes it real: a `providerURL` that points at a service the operator does not control, or an upstream that is itself a mirror of
unknown provenance. Mitigation: leave `providerURL` empty or point it at a provider the organization trusts; treat audit results as
one signal next to the vulnerability scanning of the installation.

### H-301 · A replica holds up to four audit bodies in memory

Stage: the reading of an audit body ([handlers_audit.go](../../internal/formats/npm/handlers_audit.go), `readAuditBody`, `auditSlot`).

| Bound | Value |
|---|---|
| Text of one audit's names and versions | ten times `npm.audit.maxBodySize`: 10 MiB at the default 1 MiB, 100 MiB at the 10 MiB ceiling ([Q-NPM-64](../spec/formats/npm.md#q-npm-64--the-bounds-of-an-audit-body)) |
| Their number | 100,000 names and 500,000 versions, counted while the body is read ([Q-NPM-139](../spec/formats/npm.md#q-npm-139--what-npm-reads-of-a-foreign-document-is-counted)) |
| What a slot holds | the decoded names and versions, never the body: up to 26 MiB at the default and 118 MiB at the ceiling (measured on the worst bodies tried); in mode `forward` also the text of the forwarded ones, once more |
| Audits at once per replica | four; the next waits 2 s for a slot, then 503 `server_busy` with `Retry-After` |

Live: four such slots, some 150 MiB of a `packages` replica at the default and 900 MiB at the ceiling, outside the memory guard, which counts an audit as one download slot. A caller
with `read` on a forwarding repository (an anonymous one where anonymous read is on) can keep the slots busy, so other audits get 503 and a
CI audit gate fails until its retry. What makes it real: a raised `maxBodySize` together with a burst of large audits. Mitigation: keep the
default, and keep anonymous read off on repositories that forward audits.

### H-302 · pnpm and Yarn do not show that an audit was partial

Stage: the `npm-notice` header of an audit answer ([R-NPM-038](../spec/formats/npm.md#r-npm-038--security-audit-endpoints)).

Live: a withheld name is absent from the answer, which every client reads as "no advisories". npm prints the notice that says how many
names were withheld; pnpm 11 and 12 and Yarn 4 do not print it on a successful answer (measured with the pinned clients on 2026-10-31).
Subject: the developers and CI jobs that audit with pnpm or Yarn. A package installed from elsewhere (a lockfile resolved against
another registry, a tarball dependency) that a remote never fetched is reported clean, whatever advisories exist for it.

What makes it real: lockfiles that were not resolved through Quader, and audit gates in CI that run `pnpm audit` or `yarn npm audit`.
Mitigation: install through Quader before auditing (an install fetches every public package of the tree), and watch
`quader_npm_audit_names_withheld_total{reason="not_proxied"}`, whose sustained growth is the revisit condition of
[Q-NPM-3](../spec/formats/npm.md#q-npm-3--audit-forwarding-on-by-default).

### H-530 · The mirror status shows the engine's failure text as stored

Stage: the status of a remote repository's mirror ([mirror_api.go](../../internal/api/v1/mirror_api.go), `buildMirrorStatus`) and the
failure text the engine stores for it (`mirror_state.last_error`, at most 1024 characters). Subject: the upstream URLs and credentials
that a failure's text could carry, and who can read the status: a holder of `repositories:read-config`, a holder of `manage` on the
repository (a Maintainer or an Owner of its project among them) and an Owner of its project
([Q-REPO-166](../spec/repositories-and-proxy.md#q-repo-166--errorslastmessage-is-shown-as-the-engine-stored-it)).

Before the text is stored, logged or put in the event, `sanitize` ([end.go](../../internal/mirror/end.go)) reduces every URL to its
host and runs the log scrubber ([redact.go](../../internal/observability/redact.go), R-OPS-013) over the rest, so a Quader token, an
`Authorization` value and user information never reach `mirror_state.last_error`.

- **Dormant:** the engine builds its messages from hosts (R-REPO-056). What is left is a secret the scrubber does not recognise, such as a
  bare password or an upstream token without a scheme, in an engine message built from an upstream's answer.

### H-1960 · A failure's report carries what the answer named

Stage: the shared error notice of the web UI and its **Copy report**
([error-notice.ts](../../web/src/app/shared/error-notice.ts), R-UI-216). Subject: what a failed answer names besides a credential: the
server's own sentence of a problem (`detail`, which may name a repository, a path or a host of the installation), the headers of a
gateway (its software and version, `server: nginx/1.27.3`) and its error page, and the path of the call with its query.

- **Live by design.** The notice shows them to the person whose browser received the answer, who could read them in the developer
  tools before; the report copies them as they are, and a ticket or a chat that receives it gives them to whoever reads there. A
  gateway's error page that names an internal address, or a server's sentence that names a project the ticket's readers may not see,
  goes with it.
- What makes it real: an edge whose error pages name internal hosts, and a report pasted where people read who may not see the
  installation. The report holds no credential of the rules of the section above; whatever else the answer carried, it carries.

### H-1961 · A credential in a query parameter of another name is shown

Stage: `redactUrl` of [failure.ts](../../web/src/app/core/http/failure.ts), which reads a parameter's name (R-UI-216). Subject: a
credential that a future call of the UI sends in its query under a name the rule does not know.

- **Dormant.** No call of the UI sends a credential in its query (verified 2026-11-25 against the clients of `web/src/app/api`); a
  cursor (`cursor=`) is an opaque position, not a credential. The rule reads names, so a call that put a token into `q=` or into
  `cursor=` would show and copy it.
- What makes it real: a new call that authenticates by its query. Its parameter's name joins the rule in the same change.

### H-2000 · A credential an upstream returns in a form not foreseen is shown

Stage: the exchange of a connection test's failed stage (`Exchange` and the recorder of [conntest.go](../../internal/outbound/conntest.go)),
an upstream test's included (Q-REPO-628). In the address, the head and the first KiB of the answer it replaces the values the test was
handed (`WithSecrets`), a repository's credential also query-escaped, path-escaped and in Base64-URL (`encodedForms` of
[probe_body.go](../../internal/proxy/upstream/probe_body.go)), the values of the headers named in [The connection
tests](egress.md#the-connection-tests), the values of a handed-back address and what the scrubber knows. The request's own headers are never
part of it. Subject: a credential the far end echoes in a form not on that list: cut by a line break, in another encoding, in a header of
another name, a token derived from it, or a relative signed address in the body of an error answer.

- **Live, unlikely.** No registry of the well-known ones echoes a request's headers in an error answer (not verified against each; the fakes
  of the formats do not).
- What makes it real: an endpoint, or a proxy in front of it, whose error page reflects the `Authorization` header in such a form. The
  caller is one who typed the credential or may set the address; the report it copies carries what the page showed.

### H-2061 · A credential in a relative address under a name off the list is shown in free text

Stage: `Scrubber.String` of [redact.go](../../internal/observability/redact.go). Rule 7 rewrites the query of an absolute `http` or
`https` address in text; a relative address or a query alone (`/x?a=b`, a request log's path) is held only to
`log.request.redact_query_params`. Subject: a credential under a name the list does not hold, or a token standing as the whole query.

- **Dormant.** Quader logs the addresses of other systems absolute; a relative one is a path of Quader's own API in the request log, whose
  parameters carry no credential of another system (the one secret there, an OIDC callback's query, has its own pattern).
- What makes it real: an error text that names an upstream's address relative to its host, with a credential in its query.

### H-2062 · An address an upstream named and Quader asked first keeps the values of Quader's own parameter names

Stage: `ScrubRequestURL` of [redact.go](../../internal/observability/redact.go). An address an upstream named in a document or a header
and that Quader asks as a first hop (a token service's realm, a `next` link, a tarball's address) is not marked as handed: the values of
the names Quader writes itself (`q`, `name`, `namespace`, `scope`, `limit` …) stay in the upstream log, the span and the stored address.
Subject: a credential an upstream put under one of those names.

- **Dormant.** No upstream of the six formats is known to carry a credential under such a name; they use names of their own (the
  redaction list's).
- What makes it real: an upstream that signs its addresses with, say, `?name=<token>`. What would close it: a mark on the request that
  the address was handed, set where a format reads it from a document.

### H-2063 · A problem's detail that an upstream's text went into is scrubbed where it is composed, not where it is written

Stage: the error writers of the API and of the formats (`errs.ProblemOf` and the formats' `errors.go`), which write the detail the code
composed; R-UI-216's "Technical details" and **Copy report** show it. Subject: an upstream's text with a signed address in it.

- **Dormant.** The details found that take an upstream's or a transport's text are scrubbed as free text where they are made (the
  catalogue's, a download's failure, the trust root's refresh, an OpenID provider's status); the engine's other details name a host, and
  the formats' parse errors name fields, not addresses.
- What makes it real: a new detail built from `err.Error()` of a request that followed a redirect. What would close it: the scrub in each
  error writer, which `internal/errs`, a leaf without the scrubber, cannot do itself.

### H-2064 · The address of a file an upstream's document named is kept whole for its fetch

Stage: `remote_url_map` ([metadata.go](../../internal/proxy/metadata.go) `recordMappings`), the address of a file that a document of the
upstream names when it differs from the address the format would build (an npm tarball on another path), kept with its query so that
the fill asks it. Subject: a credential in that address's query.

- **Dormant.** The table is read by the fill alone and shown in no answer, event or log line (the fill's request is logged by rule 7); a
  reader of the database or of a backup sees it. The public registries name their tarballs without a query.
- What makes it real: a private registry that signs the tarball addresses in its documents. The stored document itself holds the same
  address, as the upstream sent it.

### H-325 · A moved action tag runs in a job that holds release secrets

Stage: the actions of [release.yml](../../.github/workflows/release.yml), [build.yml](../../.github/workflows/build.yml),
[performance.yml](../../.github/workflows/performance.yml) and [renovate.yml](../../.github/workflows/renovate.yml), each referenced by a tag
([the release pipeline's credentials](#the-release-pipelines-credentials)).

Live wherever the workflows run: Test and Release on every push and on every pull request from a branch of this repository,
Renovate every day, the performance workflow every night and on every dispatch of any ref the dispatcher can push to (its
jobs that pull images run that ref's workflow file with `DOCKERHUB_READ_TOKEN`, and `vuln-perf` with `issues: write` as well), Release
Docker & Helm on every published release. A tag is a movable reference: whoever controls an action's repository, or a maintainer's account, can point it at another
commit, and the next run of a job that names the tag runs that commit with the job's secrets. Renovate does not notice: it
raises a tag when a new one appears, and a moved tag keeps its name. In the Trivy incident (GHSA-69fq-xp46-6x23, March 2026)
76 of 77 tags of `aquasecurity/trivy-action` were moved to malicious commits. The owner decided on 2026-10-31 to keep tag pins,
as the organisation's standard has them, after the risk was named
([ADR-130](../decisions.md#adr-130--the-organisations-ci-and-release-standard)).

Subject, per credential:

- `DOCKERHUB_PAT`: at the next release, a moved `softprops/action-gh-release` or `docker/*` tag runs in the jobs that push the
  images. The chart's and the scan report's job of build.yml and the jobs of release.yml and performance.yml log in with
  `DOCKERHUB_READ_TOKEN`: a moved tag of `docker/scout-action`, `azure/setup-helm` or `aquasecurity/trivy-action` finds there a token that
  reads public images and pushes nothing. With `DOCKERHUB_PAT`, the image of an existing tag can be replaced; a released chart pulls by the digest its release pushed (the tag beside it only names the version)
  ([R-HA-047](../spec/ha-and-helm.md#r-ha-047--images-private-registries-air-gapped-installation-and-attestations)), so only an
  installation that sets `image.tag` and empties `image.digest` runs it.
- The GitHub App: a moved `renovatebot/github-action` tag runs in Renovate's daily job with an installation token that holds
  every permission of the App: it can push commits and tags and publish a release, which starts Release Docker & Helm.
- The `GITHUB_TOKEN` of build.yml: a moved tag in a job that publishes, which holds `contents: write`, can change the release's assets and the chart
  repository on `gh-pages`.
- The `GITHUB_TOKEN` of performance.yml: a moved `docker/login-action` tag in `vuln-perf` can open and edit issues of the repository.

What makes it real: a compromised repository or maintainer account of one of the third-party actions above, before the moved
tag is noticed and restored.

Hardening that would mitigate it (none is in place):

- commit-SHA pins, with the tag as a comment, for the third-party actions of the jobs that hold these secrets:
  `softprops/action-gh-release`, `azure/setup-helm`, `docker/scout-action` and the other `docker/*` actions of build.yml, and
  `renovatebot/github-action`; a moved tag then changes nothing until a reviewed update;
- a GitHub environment with protection rules (deployment from `main` only, required reviewers) for the jobs that publish,
  holding `DOCKERHUB_PAT` and the App's credentials as environment secrets, so that the test jobs and pull requests cannot
  read them;
- Renovate's digest pinning for GitHub Actions (`helpers:pinGitHubActionDigests`), which keeps SHA pins current through
  reviewed pull requests;
- an allow list of actions at the organisation level (the allowed actions of the organisation's Actions settings), so that a
  workflow change cannot bring in an action nobody approved.

### H-578 · Renovate merges digest updates of digest-pinned images on green CI

Stage: [renovate.json](../../renovate.json): the preset `:automergeDigest`, and the package rule that automerges `minor`, `patch` and `digest` updates of the Docker images in
`tools/versions.env` (the runtime base image `RUNTIME_BASE_IMAGE`, the toolchains `GO_BUILD_IMAGE` and `NODE_BUILD_IMAGE`, `SYFT_IMAGE`, `SBOM_GENERATOR_SHELL_IMAGE`, `SBOM_GENERATOR_REGISTRY_IMAGE`, the integration and dev-profile images).

Live for every digest-pinned image: when the registry's tag is moved to another image, Renovate raises a digest-only update, and it
merges when CI is green, without a review (the release image's base on any day, the others in the Monday set,
[releasing.md](../developer/releasing.md#renovate)). A moved upstream tag (a compromised publisher, a rebuilt tag) reaches the pin that
way, and from there the release image's base (`RUNTIME_BASE_IMAGE`), the compiler and the Node.js that build the release
(`GO_BUILD_IMAGE`, `NODE_BUILD_IMAGE`), the syft that writes both SBOMs (`SYFT_IMAGE`), or the containers of the test and release jobs. The pin makes the change visible in the history; it does not stop it. What makes it real is a moved tag of
one of these images that passes the tests. Since 2026-12-23 the 30 images with a readable release date wait seven days from the tag's
last push; the four images named here are among the 43 without one and do not wait
([the list](../developer/releasing.md#images-without-a-release-date)).

What would close it: excluding digest-only updates from automerge for the images that enter the release (`RUNTIME_BASE_IMAGE`,
`GO_BUILD_IMAGE`, `NODE_BUILD_IMAGE`, `SYFT_IMAGE`) and keeping it for the test images. Whether to do that is the owner's policy; the automerge policy is unchanged.

*Kept on 2026-12-02 by the development agent (decision #52):* the automerge policy is the owner's organisation standard
([ADR-130](../decisions.md#adr-130--the-organisations-ci-and-release-standard)): [renovate.json](../../renovate.json) automerges minor,
patch and digest updates of these images, and even majors of GitHub Actions, on green CI. The pins keep every move in the history.

### H-5035 · The Helm push plugin and four charts of the dev profile are fetched without a digest of the repository's own

Stage: the jobs and laptops that run the dev profile on kind ([up.sh](../../deploy/dev/up.sh)) and the end-to-end legs that push charts.
Subject: the Helm push plugin (`HELM_PUSH_VERSION`), which is checked only against the checksums file of its own release, and the charts of
cert-manager, the internal secrets operator, the Valkey operator and kube-prometheus-stack, which `chart_tgz` of
[lib.sh](../../deploy/dev/lib.sh) pulls by version, with no digest in `tools/versions.env`. Live wherever the profile runs.

Whoever replaces one of these files under an unchanged version runs code in the kind cluster of a test job or of a developer, or as the
plugin on that machine. Those jobs hold the read-only Docker Hub token and no release secret, and nothing of the four charts or the plugin
ships in a release. What makes it real: a compromised account of one of the publishers. What would close it: a SHA-256 per chart and per
platform of the plugin in `tools/versions.env`, checked on every use, as `chart_release_tgz` does for the CloudNativePG chart. Not done:
the charts' publishers give no checksums file, so each version would need its digests by hand, and the actions of the same jobs run by a
movable tag with a wider reach ([H-325](#h-325--a-moved-action-tag-runs-in-a-job-that-holds-release-secrets)).

### H-4881 · A bad version that nobody reports within seven days still merges

Stage: the rules of [renovate.json](../../renovate.json) that merge updates on green CI. Subject: the release binary, which compiles the
Go modules in with the Go version of `go.mod`; the base of the release image; the jobs that run the actions and the tools of
`tools/versions.env` with their secrets ([the release pipeline's credentials](#the-release-pipelines-credentials)). Live with every
Monday set. Updates wait until a version is seven days old, without a review after that. Decided by the owner on 2026-12-23 in three
answers: "SR-186: 7 Tage für Go-Module und GitHub Actions"; "Ja, 7 Tage auch für Go-Version und versions.env Pins"; and "Option A" for the
pins without a readable release date, which move as before ([ADR-130](../decisions.md#adr-130--the-organisations-ci-and-release-standard)).

What the wait does not stop:

- **A bad version nobody has reported** when the seven days end.
- **The 43 images without a readable release date**, which merge without a wait: `quay.io` 10, `ghcr.io` 6, `mcr.microsoft.com` 3,
  `gcr.io` 1 (the release image's base), `registry.k8s.io` 1, Docker Hub 22 (20 of repositories with more than 1,000 tags, `SYFT_IMAGE`
  and the two build images among them, and 2 whose tag is no version; [the list](../developer/releasing.md#images-without-a-release-date)). A Docker Hub
  repository joins them when it passes 1,000 tags, and every one does for a run in which Docker Hub's tag list fails. Six of them wait
  with a pin that has a date, for a new version and not for a new digest: `GO_BUILD_IMAGE` with `go.mod`, and the images of cert-manager
  and HAProxy Ingress with their charts ([pins that belong together](../developer/releasing.md#pins-that-belong-together)).
- **A new Syft or Grype**, which does not wait (the owner, 2026-12-26): a person reviews the version instead.
- **A backdated version** of a module, an action or a Go tool. Without a GitHub release, Renovate takes the age from the date in the
  commit or the tag, which its author writes; with one, GitHub's publication time counts when it is later. The date of a Helm chart is
  the `created` field its publisher writes.
- **A moved tag of an action**, which Renovate does not see
  ([H-325](#h-325--a-moved-action-tag-runs-in-a-job-that-holds-release-secrets)).

What the wait holds back, because Renovate raises no security update for it:

- **A security fix of an action**: Renovate asks OSV about none, and Dependabot alerts are off.
- **A security fix of Go**: Renovate skips the `go` line of `go.mod`. A person raises it by hand.

One action gets no update at all: Renovate's run of 2026-12-23 could not resolve `aquasecurity/trivy-action` ("no-result"), so its pin
stays until a person raises it.

What makes it real: a hijacked account of a publisher Quader uses, and a bad version that passes the tests. What would close it: a review
of these updates before they merge; for the 20 images of large Docker Hub repositories, a Docker Hub login for Renovate would give the
dates (not tried).

### H-1940 · Replicas send the old and the new token of a declared account side by side for up to two minutes

Component: the files of `secrets.upstreamAccounts` in the pods of `api`, `packages` and `worker` (R-HA-073, R-REPO-077). Subject: an
operator who rotates an upstream registry's token. Live with every declared account. The kubelet swaps a Secret's files within its sync
(R-HA-030's 2 minutes, per node), and each replica reads them again after 10 s, so for that time some replicas send the old token and
some the new one. Revoking the old token at once fails the fetches of the replicas that still send it (`upstream_auth_failed`). What
makes it real: a rotation that revokes before every pod has the new files; the manual's steps (create the new token, update the Secret,
wait three minutes, revoke the old one) avoid it.

### H-1942 · The development profiles keep the owner's upstream token in plaintext files of the machine

Component: `<main checkout>/.dev/credentials/upstream-registries.env` and the copies [upstream-accounts.sh](../../deploy/dev/upstream-accounts.sh)
writes, `.dev/ui-dev/upstream-accounts/docker-hub/` and `.dev/upstream-accounts/docker-hub/` (Q-ARCH-1066). Subject: every process that
runs as the owner's user on his development machine: builds, tests, the web workspace's packages, which run in them, editor
extensions, and a backup of the home directory that does not exclude the checkout. Live while the file holds an account; dormant with the
placeholder. The modes `0600` and `0700` keep other users of the machine out, not the owner's own processes, and the copies sit beside the
source until `make ui-dev-down PURGE=1` or `make dev-down`. What makes it real: code that runs as that user and reads files, such as a
compromised dependency. What it reaches: a token of the scope "Public Repo Read-only" pulls public content under the owner's name and from
his allowance, nothing more; revoking it at Docker Hub ends it.

### H-1943 · The kind profile's cluster holds the owner's upstream token where its kubeconfig and its nodes reach

Component: the Secret `quader-upstream-docker-hub` and each node's `/var/lib/kubelet/config.json` of the kind profile (Q-ARCH-1066,
Q-ARCH-1068). Subject: whoever holds the cluster's kubeconfig (an administrator of the cluster, which kind's own is), the profile's
operators that read Secrets of every namespace (the internal-secrets-operator caches every Secret of the cluster,
[local-profile.md](../developer/local-profile.md)), and whoever can talk to the machine's Docker daemon (`docker exec` into a node). Live
while the main checkout's cluster exists and the file holds an account; never in CI. kind keeps the Secret in etcd without encryption at
rest, and every pod of the cluster whose image is on Docker Hub is pulled with the account. `make dev-down` deletes the cluster and the
copies; `up.sh` with a placeholder file deletes the Secret and the nodes' entry. What makes it real: a kubeconfig or a Docker socket in
other hands than the owner's.

### H-1944 · The profiles and the owner's installation draw on one Docker Hub account's allowance

Component: the account of the owner's file (Q-ARCH-1066) and the account his installation declares in `secrets.upstreamAccounts`
(R-HA-073). Subject: the owner's installation, when both are the same Docker Hub user. Live in that case. Docker Hub counts its limit per
user, so a bulk download through a profile's `upstream/docker-hub` (on 2026-11-25 one of 315 tags on a machine of the site used up the
address's anonymous allowance) or the kind nodes' pulls spend what the installation needs, and its fetches then wait on `429`. What closes
it: a second Docker Hub user for the development machine, the owner's operational choice.

### H-2542 · A declared account's earlier value that returns writes no event

Component: the ledger of `upstream_account_credential` ([upstream_credentials.go](../../internal/repository/upstream_credentials.go),
[Q-REPO-495](../spec/repositories-and-proxy.md#q-repo-495--a-rotation-of-a-declared-accounts-secret-is-one-audit-event-written-by-the-first-replica-that-reads-it)).
Subject: an auditor who asks which token of a declared account was in force at a time T. Live with every declared account, but only when an
operator puts back a value the Secret held before (A, then B, then A again): the row of A exists, so the return writes no
`repository.upstream_account.credential_changed`, and the trail shows B as the last change. Decided so: keying the event on the current value
instead would flip back and forth during every rollout while a node still mounts the old Secret
([H-1940](#h-1940--replicas-send-the-old-and-the-new-token-of-a-declared-account-side-by-side-for-up-to-two-minutes)). What makes it real:
a rollback of a rotation to the previous token, which an upstream registry's newly issued tokens make rare; the Kubernetes API's audit log
holds the Secret's update.

### H-5034 · A mounted secret is bound to its domain, not to a port

Component: `SecretRef.BindsHost` ([secret_ref.go](../../internal/repository/secret_ref.go)). Subject: whoever may configure a remote with a
reference (`repositories:write-config`) and can receive requests on another port of a host inside the folder's domain. Live wherever such
a host runs a second service in other hands, with a certificate valid for the host's name: a remote pointed at that port sends it the
mounted secret. Decided so ([Q-REPO-810](../spec/repositories-and-proxy.md#q-repo-810--a-mounted-secret-is-sent-over-https-only)): private registries
listen on ports of their own, and a folder that names a port would have to follow each of them. What keeps it small: mount a Secret under
the registry's own host name, not under a parent domain.
