# Set up a Bastion

Register a Bastion on the main installation, give it a token, install its chart and check that it serves.

![A Bastion's card under Admin area, Bastions: connected on two addresses, its web interface switched on and its limits](../shots/bastion-card.light.webp)

| Where | What you need |
|---|---|
| Main installation | A registration and its token; the Bastion's address in `server.additional_base_urls` |
| Bastion's namespace | The token's Secret and the [signing key's](#make-the-signing-key); a TLS source for its listener (cert-manager or a Secret); a public name and certificate on its ingress |
| Network | The Bastion reaches the main installation's endpoint on port 443; the main installation never connects to the Bastion |

## Declare the Bastion in the values

**Who:** whoever runs the main installation's Helm release

The registration then survives a fresh database.

1. Make the token's value once with `quader admin bastion token generate`; a random string is no Bastion token.
2. Put the value into a Secret in both namespaces: the main installation's, for its migration Job, and the Bastion's, for
   `secrets.mainToken`.
3. Declare it in the values of the chart `quader` and roll out:

```yaml
bastions:
  declared:
    # example; lower-case letters, digits and -, at most 20 characters
    - name: partners
      description: Partner access         # example
      # example; the addresses the Bastion connects from
      egress: [198.51.100.16/28]
      token:
        existingSecret: quader-bastion-token   # example
        key: token                        # default
```

The migration Job creates or aligns the registration; a missing Secret or a wrong value stops it before any pod rolls.

The card marks such a registration **Helm configuration**: its description, addresses, token and **Delete** are greyed out, each
naming `bastions.declared`. The declared token never expires; **Rotate token** and its **Invalidate** are unavailable. A leaked one is
replaced by rotating it (below); meanwhile **Disable hard** stops its forwards. Switches and limits stay yours, but a fresh database resets them.

**Rotate** by putting a new value into both Secrets, the Bastion's first, and rolling out the main installation: its Job revokes the
old value at once. A value written back to the Secret is valid again, so never revert to a leaked one. **Take a declaration out** to manage the registration on the screen: the next Job revokes its token and
keeps the registration. After a restore, see [After the restore](../operate/backup-and-restore.md#after-the-restore).

## Register it on the screen

**Who:** `endpoints:write` (admin, security-admin) to act; `endpoints:read` to see the screen

1. **Admin area › Bastions › New Bastion**: a **Name** as above, which cannot change, and a **Description**.
2. In the card's section **Tokens**, **Issue token**: a **Description** and a **Lifetime in days**, from
   [`auth.tokens.bst.default_ttl`](../reference/configuration.md#auth), at most `max_ttl`.
3. Copy the token from **Your new token**; it is shown once. Put it into the Bastion's Secret:

```shell
# example: the namespace and the Secret's name
kubectl -n quader-bastion create secret generic quader-bastion-token \
  --from-literal=token='qdr_bst_…'
```

A registration holds at most three unrevoked tokens by default
([`auth.tokens.max_active_per_principal.bst`](../reference/configuration.md#auth)), enough for a renewal with an overlap
([Renew the token](run-a-bastion.md#renew-the-token)). Bastion tokens show only on the card, never on the Tokens screen.

## Make the signing key

A Bastion signs the records it serves from. The chart never creates the key; a render without it fails with this command:

```shell
# example: the namespace and the Secret's name; bash or zsh
kubectl -n quader-bastion create secret generic quader-bastion-signing \
  --from-file=key=<(head -c 32 /dev/urandom)
```

Or let a secrets operator make it:

```yaml
apiVersion: v1
kind: Secret
metadata:
  name: quader-bastion-signing              # example
  namespace: quader-bastion
  annotations:
    # filled by the guided-traffic internal-secrets-operator: 32 random bytes
    iso.gtrfc.com/autogenerate: key
    iso.gtrfc.com/type: bytes
    iso.gtrfc.com/length: "32"
type: Opaque
# One Secret may hold the token and this key: name it in both secrets.mainToken
# and secrets.signingKey, each with its own "key".
```

## The addresses a Bastion connects from

The main installation believes the client address and host a Bastion forwards only from the networks its card lists under
**Addresses this Bastion connects from**. Then its limits, blocks and audit trail apply to each client.

Without one every client counts as the Bastion: one budget, one block, one address in the audit log. After the first contact the card's
**Limits** warns with each replica's address and offers **Add 198.51.100.21** *(example)*. Check it first: a stolen token would show the
same. `QuaderBastionCallersPooled` fires after 15 minutes without any listed address. Once addresses are listed, a call from another one
shows **Behaves unusually** on the card, with **Add** beside it.

Edit the list under **Details**: at most 32 addresses or networks such as `198.51.100.16/28`. A network covering every address is
refused. Never list the address in `server.trusted_proxies` too: that trusts it for every request. A restore to an earlier point
never brings back an address removed since.

## Settings on the main installation

```yaml
config:
  server:
    # example: the Bastion's config.server.base_url
    additional_base_urls: ["https://packages.example.com"]
```

The entry equals the Bastion's `config.server.base_url` (scheme, host, port). With it the main installation writes every address for
the Bastion on its host, and **Set up client** offers the Bastion; without it the Bastion refuses to serve.

To follow one request through both logs no setting is needed; for one trace ID in both see
[Follow one request](../operate/diagnose.md#follow-one-request).

## Choose what it distributes

**Who:** `endpoints:write` allows projects, after a recent sign-in; the Owner chooses repositories

1. On the card, open **Projects**, type into **Allow a project**, choose it and **Allow**. A new Bastion allows none.
2. The project's Owner ticks the Bastion in a repository's **Settings › Visibility › Bastions**
   ([Distribute a repository](../use/repositories.md#distribute-a-repository-through-a-bastion)); **Distributed here** lists it.

**Remove** takes a project off with its Owners' choices. A repository moved elsewhere loses its choices. For ClamAV
updates through the Bastion, allow `upstream` and distribute `upstream/clamav`.

## Install the chart

The chart `quader-bastion` has the version of the chart `quader` ([its values](../reference/helm-values.md#chart-quader-bastion)).

```yaml
config:
  server:
    # example: the Bastion's public address
    base_url: https://packages.example.com
    # example: the pods of its ingress controller; required with the Ingress
    trusted_proxies: ["10.244.0.0/16"]
  bastion:
    main:
      # example: the main installation's endpoint
      url: https://quader.example.com
secrets:
  mainToken:
    existingSecret: quader-bastion-token    # example
  signingKey:
    existingSecret: quader-bastion-signing  # example
tls:
  certManager:
    issuerRef:
      name: internal-ca                     # example; or tls.existingSecret
```

```shell
# example: the version of the main installation
helm install quader-bastion quader/quader-bastion -n quader-bastion \
  -f values.yaml --version <version>
```

Two replicas run across nodes, each with a cache on an ephemeral volume and its share of every limit. Both URLs must be
`https`; give a private CA with `trustedCA`. The chart's network policy admits only incoming traffic: allow outgoing only to DNS, the
main installation, its own Valkey, a cache bucket and a span collector.

To share the cache and the counters:

| Value | What it changes |
|---|---|
| `config.bastion.cache.backend: bucket` | One cache in a bucket for every replica, kept across restarts; needs `secrets.cacheBucket` |
| `cacheVolume.type: persistent`, `routeByPath: true` | A volume per pod, HAProxy Ingress routing a path to one replica; not with the bucket |
| `config.valkey.mode: sentinel`/`endpoint` | Limits, blocks and answers shared through a Valkey of its own (below) |
| `secrets.cacheKey` | Every cached object encrypted; empty *(default)*: a plain cache. A new key empties it |
| `config.bastion.cache.max_bytes`, `max_object_bytes`, `spool_max_bytes` | The cache's size; a larger file passes through uncached, so raise them for large image layers |
| Hugging Face models | `max_object_bytes` and `spool_max_bytes` above the largest file to keep (often 2 to 50 GB), `max_bytes` for several models |

### A Valkey of the Bastion's own

Optional. Never the main installation's Valkey: it carries a mark, and a Bastion that
finds it writes nothing there and `QuaderBastionValkeyRefused` fires. The chart requires `secrets.valkey`, since
whoever reaches a Valkey without a password can block any address. Recommended: the
[guided-traffic valkey-operator](https://github.com/guided-traffic/valkey-operator), with TLS and Sentinel failover:

```yaml
apiVersion: v1
kind: Secret
metadata:
  name: quader-bastion-valkey-password      # example
  namespace: quader-bastion
  annotations:
    # filled by the guided-traffic internal-secrets-operator;
    # or put a password of your own under "password"
    iso.gtrfc.com/autogenerate: password
type: Opaque
---
apiVersion: vko.gtrfc.com/v1
kind: Valkey
metadata:
  name: quader-bastion-valkey               # example
  namespace: quader-bastion
spec:
  replicas: 2
  image: valkey/valkey:9.2-alpine
  sentinel: {enabled: true, replicas: 3}
  auth: {secretName: quader-bastion-valkey-password}
  tls:
    enabled: true             # 16379 and Sentinel 36379; plain ports closed
    unifiedCertificate: true
    certManager:
      issuer: {kind: ClusterIssuer, name: internal-ca}   # example
  podDisruptionBudget: {enabled: true}
  antiAffinity: {mode: hard}
  networkPolicy: {enabled: true}   # between the operator's own pods
  resources:
    requests: {cpu: 50m, memory: 64Mi}
    # a starting point: a flood from very many addresses grows the data
    limits: {memory: 256Mi}
---
apiVersion: networking.k8s.io/v1
kind: NetworkPolicy
metadata:
  name: quader-bastion-valkey-clients
  namespace: quader-bastion
spec:
  podSelector:
    matchLabels:
      app.kubernetes.io/instance: quader-bastion-valkey
      app.kubernetes.io/managed-by: vko.gtrfc.com
  policyTypes: [Ingress]
  ingress:
    - from:
        - podSelector:
            matchLabels:
              app.kubernetes.io/name: quader-bastion
              # example: the Bastion's release
              app.kubernetes.io/instance: quader-bastion
      ports:
        - {port: 16379, protocol: TCP}
        - {port: 36379, protocol: TCP}
```

```yaml
config:
  valkey:
    mode: sentinel
    sentinel:
      # example: three or more, the operator's Sentinels
      addresses:
        - quader-bastion-valkey-sentinel-0.quader-bastion-valkey-sentinel-headless.quader-bastion.svc.cluster.local:36379
      primary_name: quader-bastion-valkey   # example
secrets:
  valkey:
    existingSecret: quader-bastion-valkey-password   # example
    usernameKey: ""                                  # the default user
  valkeySentinel:
    existingSecret: quader-bastion-valkey-password   # example
    usernameKey: ""
  valkeyCA:
    existingSecret: quader-bastion-valkey-tls   # or the CA in trustedCA
```

Bastions may share one Valkey: each writes under its base URL's host.

### Several deployments with one token

Deployments in several clusters may share one registration and token, each with its own `config.server.base_url`, cache, Valkey and
Ingress. List every base URL in `additional_base_urls` and every network they connect from on the card. Those heard from there within
three minutes share the anonymous ceiling, slots and throughput equally
([Limits and blocking](limits-and-blocking.md#several-deployments)). Of two pods with one name the card shows the one
from a listed network.

## A Docker Engine mirror through a Bastion

A Bastion serves a Docker Engine mirror ([on a bound host](../formats/container-images.md#a-docker-engine-mirror-on-a-bound-host)) when
its base URL is a host of `endpoints.default.hostRoots` of the chart `quader`, such as `{mirror.example.com: web/docker-hub}`
*(example)*, one bound host per release. A rollout binding the host elsewhere reaches the Bastion within a minute of its end.

## Verify

1. Within a minute of the start the card's head says **Connected**, followed by the host its replicas reported; it must be your
   `base_url`. **Replicas** lists each replica with its last contact.
2. The line under **Now** says whether the replicas share their limits, blocks and cache
   ([Whose the figures are](run-a-bastion.md#whose-the-figures-are)).
3. From outside your network, read a package with the snippets of **Set up client**; a second read comes from the cache.

Metrics and alerts: [Run a Bastion](run-a-bastion.md).
