# The management API, step by step

A first session, a first repository and a first file through the management API with `curl`, then the GitLab CI exchange, the
advisory data, container images and Debian packages. The screens do the same; the manual describes them.

## First sign-in, first repository, first file (M1)

These steps use a release install with the login values below. The
password and the client secret are files of existing Secrets; the chart never creates them.

```yaml
config:
  server:
    base_url: https://quader.example.com   # example; the redirect URI at the provider is <base_url>/auth/oidc/corp/callback
  auth:
    oidc:
      providers:
        corp:                             # example: the provider ID
          display_name: Corporate sign-in # example
          issuer: https://id.example.com  # example
          client_id: quader                # example
secrets:
  breakGlass:
    existingSecret: quader-break-glass     # example; the key `password`: plaintext of at least 20 characters or an Argon2id PHC hash
    key: password                         # default
  oidc:
    - providerId: corp                    # example: must be a key of config.auth.oidc.providers
      existingSecret: quader-oidc-corp     # example
      key: client-secret                  # default
```

Sign in as the local administrator with a cookie jar, create a project and a generic repository in it, mint a personal
token, then upload and download a file. Every repository belongs to a project, and its addresses carry the project key. The
`__Host-qdr_csrf` cookie goes back as `X-CSRF-Token` on each change, with a same-origin `Origin`:

```shell
curl -s -c jar.txt -b jar.txt -H 'Content-Type: application/json' \
  -d '{"username":"admin","password":"<the password>"}' https://quader.example.com/auth/local/login       # example
CSRF=$(awk '$6 == "__Host-qdr_csrf" {print $7}' jar.txt)
curl -s -b jar.txt -H "X-CSRF-Token: $CSRF" -H 'Origin: https://quader.example.com' -H 'Content-Type: application/json' \
  -d '{"key":"demo","displayName":"Demo"}' https://quader.example.com/api/v1/projects                        # example
curl -s -b jar.txt -H "X-CSRF-Token: $CSRF" -H 'Origin: https://quader.example.com' -H 'Content-Type: application/json' \
  -d '{"key":"generic-local","class":"local","format":"generic"}' \
  https://quader.example.com/api/v1/projects/demo/repositories                                             # example
curl -s -b jar.txt -H "X-CSRF-Token: $CSRF" -H 'Origin: https://quader.example.com' -H 'Content-Type: application/json' \
  -d '{"description":"laptop","ttlSeconds":2592000,"scope":{"inherit":true}}' https://quader.example.com/api/v1/tokens  # example
TOKEN=qdr_pat_...                                     # example: the value the token answer carries once
curl -s -H "Authorization: Bearer $TOKEN" -H 'If-None-Match: *' --data-binary @hello.txt \
  https://quader.example.com/files/demo/generic-local/docs/hello.txt                                        # example
curl -s -H "Authorization: Bearer $TOKEN" https://quader.example.com/files/demo/generic-local/docs/hello.txt   # example
```

To hand the project to a team, add its group as Owner: `PUT /api/v1/projects/demo/members/group:<name>` with
`{"role": "owner"}` ([projects](../manual/administer/projects.md#members-and-roles)). Verify the session and the principal:
`curl -s -b jar.txt https://quader.example.com/api/v1/auth/whoami` answers the principal, and its `principal.kind` is `break_glass` for this account (the kinds are listed in Q-AUTH-44 of [the identity spec](../spec/identity-and-authentication.md#q-auth-44--the-shape-of-whoami)).

Not verified in this pass: no stack was started for these steps. The request shapes come from the OpenAPI document and the
login code. The dev edge serves HTTPS (`tls.enabled: true` in the dev values), which the `__Host-` cookies need. Whether a local administrator session may
mint a personal token is not checked against its code path.

## Use Quader from GitLab CI

(no stored secret). Register the GitLab instance once, give the pipelines of one project a mapping, and let
the job exchange its ID token (the steps are those of [GitLab CI pipelines](../manual/use/gitlab-ci-pipelines.md)):

```shell
curl -s -H "Authorization: Bearer $ADMIN_TOKEN" -H 'Content-Type: application/json' -d '{"name":"gitlab-main","kind":"gitlab","issuer":"https://gitlab.example.com"}' \
  https://quader.example.com/api/v1/ci/issuers                                                             # example
curl -s -H "Authorization: Bearer $ADMIN_TOKEN" -H 'Content-Type: application/json' -d @mapping.json \
  https://quader.example.com/api/v1/ci/issuers/gitlab-main/mappings                                        # example: mapping.json as in docs/spec/gitlab-ci-oidc.md
```

```yaml
.quader:
  id_tokens:
    QUADER_ID_TOKEN: {aud: "https://quader.example.com"}                                                    # example: Quader's base URL
  before_script:
    - |
      QUADER_TOKEN="$(printf '%s' "$QUADER_ID_TOKEN" | curl -sS --retry 3 \
        --data-urlencode 'grant_type=urn:ietf:params:oauth:grant-type:token-exchange' \
        --data-urlencode 'subject_token_type=urn:ietf:params:oauth:token-type:id_token' \
        --data-urlencode 'subject_token@-' https://quader.example.com/api/v1/auth/oidc/token | jq -er .access_token)"
      export QUADER_TOKEN
```

Verify with the claim tester (**Admin area › CI identity**, the issuer, **Test with claims**) before the first pipeline runs, and with
`GET /api/v1/ci/issuances?jobId=<CI_JOB_ID>` afterwards.

## Check the vulnerability scanning

It is on by default; the `worker` fetches the advisory data on its first slot (every 15
minutes), or at once through the task API. The source list needs `settings:read`, the findings list returns what the caller can read:

```shell
curl -s -X POST -H "Authorization: Bearer $ADMIN_TOKEN" https://quader.example.com/api/v1/system/tasks/vuln-sync-osv/run    # example: 202 with the job
curl -s -H "Authorization: Bearer $ADMIN_TOKEN" https://quader.example.com/api/v1/vulnerabilities/sources                  # example: state "complete" per source and ecosystem
curl -s -H "Authorization: Bearer $TOKEN" 'https://quader.example.com/api/v1/vulnerabilities/findings?severity=critical'   # example
```

An installation without internet access sets `vulnerabilities.sources.osv.mode: repository` and uploads the archives instead
([advisory sources](../manual/security/vulnerability-sources.md#installations-without-internet-access)).

## Push and pull container images with Docker

Create a local OCI repository, a remote one for Docker Hub and a virtual one
over both in the project `demo`, sign the Docker CLI in with a Quader token, then push to the local repository and pull through the
virtual one. The Docker daemon has to trust Quader's certificate (`/etc/docker/certs.d/<host>/ca.crt` for a certificate of your
own authority):

```shell
for body in '{"key":"docker-local","class":"local","format":"oci"}' \
            '{"key":"docker-hub","class":"remote","format":"oci"}' \
            '{"key":"docker","class":"virtual","format":"oci","virtual":{"members":["docker-local","docker-hub"],"deployTarget":"docker-local"}}'; do
  curl -s -H "Authorization: Bearer $ADMIN_TOKEN" -H 'Content-Type: application/json' -d "$body" \
    https://quader.example.com/api/v1/projects/demo/repositories                                           # example
done                                                                                                       # docker-hub: the upstream defaults to https://registry-1.docker.io/
curl -s -u "quader:$TOKEN" https://quader.example.com/v2/                                                   # example: {}
printf '%s' "$TOKEN" | docker login quader.example.com --username quader --password-stdin                   # example: Login Succeeded
docker tag myapp:1.0 quader.example.com/demo/docker-local/myapp:1.0                                         # example
docker push quader.example.com/demo/docker-local/myapp:1.0
docker pull quader.example.com/demo/docker/myapp:1.0                                                        # from the local member
docker pull quader.example.com/demo/docker/alpine:3.20                                                      # Docker Hub's library/alpine through the remote member
```

Podman takes the same commands (`podman login`, `podman push`, `podman pull`); the page **Set up client** of a repository gives the snippets
of your installation, a Kubernetes image pull secret among them ([container images](../manual/formats/container-images.md)). A
Docker Hub remote without credentials shares the anonymous pull allowance of Quader's address; give it an account
([container images](../manual/formats/container-images.md#settings)). Not verified in this
pass: no stack was started for these steps; the same requests run in the e2e set `oci` with real Docker and Podman clients
([e2e.md](e2e.md#the-oci-tests)), the protocol tests of `test/integration/oci` and the conformance suite.

## Serve Debian packages to APT

Create a local Debian repository in the project `demo`, upload a `.deb`, wait until its
index lists it, and configure a Debian or Ubuntu client with the repository's key and a credential file; then add a remote of the
Debian archive whose releases Quader checks against the archive's keys:

```shell
curl -s -H "Authorization: Bearer $ADMIN_TOKEN" -H 'Content-Type: application/json' \
  -d '{"key":"deb-local","class":"local","format":"deb"}' https://quader.example.com/api/v1/projects/demo/repositories   # example; the first signing key is made with it
curl -fsS -u "quader:$TOKEN" --upload-file ./hello_2.10-3_amd64.deb \
  'https://quader.example.com/api/deb/demo/deb-local/upload/hello_2.10-3_amd64.deb?distribution=stable&component=main'   # example: 201, "index":[{"distribution":"stable","changeSeq":1,…}]
curl -s -u "quader:$TOKEN" \
  'https://quader.example.com/api/v1/projects/demo/repositories/deb-local/deb/index?waitFor=stable:1'                   # example: returns once publishedSeq reaches 1

# on the Debian or Ubuntu client, with QUADER_TOKEN set
sudo install -d -m 0755 /etc/apt/keyrings
curl -fsSL -u quader:"${QUADER_TOKEN}" https://quader.example.com/api/deb/demo/deb-local/signing-key.asc \
  | sudo tee /etc/apt/keyrings/quader-demo-deb-local.asc >/dev/null
printf 'Types: deb\nURIs: %s\nSuites: stable\nComponents: main\nSigned-By: %s\n' https://quader.example.com/api/deb/demo/deb-local/ \
  /etc/apt/keyrings/quader-demo-deb-local.asc | sudo tee /etc/apt/sources.list.d/quader-demo-deb-local.sources >/dev/null
sudo install -m 0600 /dev/null /etc/apt/auth.conf.d/quader-demo-deb-local.conf
printf 'machine %s\nlogin quader\npassword %s\n' quader.example.com/api/deb/demo/deb-local/ "${QUADER_TOKEN}" \
  | sudo tee /etc/apt/auth.conf.d/quader-demo-deb-local.conf >/dev/null
sudo apt-get update --error-on=any && sudo apt-get install hello

# a remote of deb.debian.org with the archive's keys, exported on a Debian machine with gpg installed
gpg --no-default-keyring --keyring /usr/share/keyrings/debian-archive-keyring.gpg --export --armor > debian-archive.asc
jq -n --rawfile k debian-archive.asc '{key:"debian",class:"remote",format:"deb",deb:{upstreamKeys:$k}}' | \
  curl -s -H "Authorization: Bearer $ADMIN_TOKEN" -H 'Content-Type: application/json' -d @- \
  https://quader.example.com/api/v1/projects/demo/repositories                                                        # example; remote.url defaults to https://deb.debian.org/debian/

# one source over both: a virtual repository that merges the local and the remote member and signs the result with its own key
curl -s -H "Authorization: Bearer $ADMIN_TOKEN" -H 'Content-Type: application/json' \
  -d '{"key":"apt","class":"virtual","format":"deb","virtual":{"members":["deb-local","debian"],"deployTarget":"deb-local"},"deb":{"suites":["trixie"]}}' \
  https://quader.example.com/api/v1/projects/demo/repositories                                                        # example; the first build runs at once
# on the client: the configure snippet of apt (key file quader-demo-apt.asc); stable merges deb-local's stable with Debian's, trixie is Debian's alone
```

The page **Set up client** of your repository gives these snippets for it and its suite, and for the remote a source whose `Signed-By` is the
remote's `signing-key.asc`, which serves the archive's keys ([Debian packages with APT](../manual/formats/apt-packages.md)). Compare the
fingerprints of `deb.upstreamKeys` with the ones Debian publishes before you trust them
([Debian (APT)](../manual/formats/apt-packages.md#settings)). Not verified in this pass: no stack was started for
these steps. The local path (upload with `curl` from the client, the index wait, the rendered snippets, `apt-get update --error-on=any`
and `apt-get install`) runs in the e2e set `deb` on Debian 13 and 12 and Ubuntu 24.04 and 22.04 ([e2e.md](e2e.md#the-debian-tests));
the virtual repository over a local and a remote member is the integration case `TestR_DEB_025_AptGetUpdateAndInstallThroughAVirtualRepository`
(`debian:13`, `ubuntu:22.04`) against the counting stub archive. The read-only check of a remote of `deb.debian.org` against the real archive is `TestDebClosingPublic` of the set `deb-closing`
([e2e.md](e2e.md#the-debian-tests)); it ran green on kind (`linux/arm64`) at the closing of T-17 (2026-11-09), with 3 upstream requests.
