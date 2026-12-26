# Personal access tokens

Let a tool such as npm, docker or curl act as you without your password, with only the repositories and actions it needs.

![Personal tokens: a token with its scope, expiry and last use, Rotate and Revoke, Create token at the top](../shots/tokens-list.light.webp)

## What a token is

- A token **acts as you**, never with more than your own permissions and project roles; its scope only narrows them. While your account
  is disabled, it does not work.
- Its **value is shown once**. Quader keeps only a hash; nobody can show it again.
- A client sends it as a bearer token (`Authorization: Bearer <token>`) or as the password of HTTP Basic authentication with any user
  name, unless an administrator switched Basic off. Ansible's Galaxy clients send `Token <token>`, Cargo and RubyGems the token
  alone. Your browser session needs no token.

| Prefix | Type | Created by |
|---|---|---|
| `qdr_pat_` | Personal access token | You |
| `qdr_sat_` | Service-account token | An administrator or an Owner of the account's project ([Managing tokens](../administer/tokens.md)) |
| `qdr_cit_` | CI token | A CI job, by the exchange ([CI jobs](ci-jobs.md)) |

A token is 57 characters: the prefix, 43 random characters and a checksum that catches a typo. Lists show its **hint**, such as
`qdr_pat_Ab3x`. A container client signed in with a token gets a short-lived `qdr_rgt_` registry token, which ends with it.

## Create a token

1. User menu › **Settings** › **Personal tokens**; select **Create token**.
2. Fill in the form and select **Create token**. Quader may ask you to sign in again first; your entries stay.
3. **Your new token** shows the value: **Copy** it to where your tool reads it, then **I have copied it**.

| Field | What to enter |
|---|---|
| **Description** | What the token is for, the machine or the job |
| **Lifetime** | **Server default** (90 days), **7 days**, **30 days**, **90 days**, **1 year** or **Custom date** (expires at the end of that day, UTC); at most one year unless an administrator set otherwise |
| **Scope** | **All repository permissions of the owner, without administration** (preselected), **Only the repositories and actions below**, or for an administrator **Administrator: everything on this installation** |
| **Repositories** | With a restricted scope: `web/npm-internal` or a pattern such as `web/npm-team-*`, one per line, always with the project |
| **Package patterns (optional)** | Such as `@team-a/*`; empty means every package. On a Debian, RPM or Alpine repository, APT, `dnf` and `apk` then get no index: the form warns before **Create** |
| **Actions** | With a restricted scope: `read`, `annotate`, `deploy`, `overwrite`, `delete`, `manage` |
| **Endpoints** | Shown if you may read endpoints: binds the token to the endpoints you tick |

You hold at most 50 active tokens; an installation can allow tokens only to some groups
([`auth.tokens`](../reference/configuration.md#auth)). A token made here carries no system role: as an Owner you act through it as a
Maintainer.

### Choose the scope

Give each tool its own token with only what it needs. Through a virtual repository, list its members too.

| Task | Actions |
|---|---|
| Install, download, read a Debian repository (without package patterns) | `read` |
| Publish a package, push a NuGet package, set a dist-tag | `read`, `deploy` |
| Upload a new file or Debian package | `deploy` |
| Replace a file with other bytes | `deploy`, `overwrite` |
| Unpublish, unlist or delete an npm or NuGet version | `read`, `delete` |
| Delete a file, remove a Debian package | `delete` |

A token with a restricted scope cannot change your profile or preferences, see your sessions, or reach your tokens but itself and those
created with it. [Permissions](../administer/permissions.md) explains the actions.

## Rotate, revoke, expire

| Act | What happens |
|---|---|
| **Rotate** | A new value, same description and scope; the old one stays valid **Not at all**, **One hour** or **One day** |
| **Revoke** | Ends the token on every replica within seconds, for good, with the tokens created from it |
| **Revoke all tokens** | In **Advanced** at the end of the page; also ends a command-line login you approved that has not received its token yet |
| Expiry | The token answers `401` `invalid_token`; nothing renews it. **Show revoked and expired tokens** lists it until its record is deleted, 90 days later by default |

> [!WARNING]
> A leaked token: revoke it at once. Anyone holding the value can revoke it by sending `{"token": "<value>"}` to
> `POST /api/v1/tokens/revoke`, without signing in.

## Use a token

Keep the token in the environment variable `QUADER_TOKEN` and let the client read it, so no file holds the secret.
**Set up client** on a repository shows how ([Set up a client](../formats/client-setup.md)).

### With curl and the management API

Hand the token to curl on standard input, so it stays out of the command line and the process list:

```shell
quader_curl() {
  curl --silent --show-error --config - "$@" <<EOF
header = "Authorization: Bearer ${QUADER_TOKEN}"
EOF
}
quader_curl --fail https://quader.example.com/api/v1/tokens/current   # example: describes this token
```

The token operations, such as revoking the token of the request as a job's last step, are in the
[API reference](../reference/api.md#tokens).

### From a command-line tool, through the browser

`npm login` and `pnpm login` open a page of Quader in your browser. Check that you started the login, then **Approve**: npm receives a token of yours
that lasts 30 days, or the shorter lifetime you choose; **Only this registry** narrows it to reading and publishing there. When it has run
out, log in again: the new token replaces it. If the page says that the address names no npm repository you can see, choose
**Cancel the login**, correct the registry address in npm's configuration (`.npmrc`) and log in again.

A script or another tool gets a token the same way through the device grant of RFC 8628:

```shell
curl --silent --data client_id=release-script https://quader.example.com/api/v1/auth/device/authorize
# example answer: "user_code": "WDJB-MJHT", "verification_uri": "https://quader.example.com/ui/device", "device_code": "…"
curl --silent --data grant_type=urn:ietf:params:oauth:grant-type:device_code --data device_code=<device_code> \
  https://quader.example.com/api/v1/auth/device/token   # every 5 seconds until you approved the code in the browser
```

Open the `verification_uri` in your browser, enter the `user_code` and press **Continue**; the page shows the tool and its code to
compare before you **Approve**. Approve only a login you just started: whoever made the page can receive the token. `npm login --auth-type=legacy`
and `yarn npm login` take an existing token as password instead ([npm, per client](../formats/npm.md#configure-the-client)).

`terraform login <host>` and `tofu login <host>` ask to proceed (`yes`) and open **Approve Terraform login**, which names the host
([Terraform](../formats/terraform.md#configure-the-client)). After **Approve** the client stores a token in `~/.terraform.d/credentials.tfrc.json`
that lasts 30 days, or the shorter lifetime you choose. It reads every Terraform repository you can read and writes nothing: publishing takes a
token you create. **Personal tokens** lists it as "Terraform login on" with the time of the login; revoke it there. When it
has run out or was revoked, run the same command again: the new token replaces it. After **Deny**, stop the waiting client with Ctrl+C.
Terraform saves the token only into an existing `~/.terraform.d`; without it, it reports "Failed to save API token".

These logins also work on an installation that answers nothing else without a credential (`endpoints.default.auth.anonymous: false`). An
address that does not accept the token they create does not offer them: create one it accepts and store it in the client's configuration.
A Bastion offers none of them, `npm login --auth-type=legacy` and `yarn npm login` included
([which logins work there](../bastion/what-a-bastion-is.md#logging-a-client-in-at-a-bastion)).

## Personal and service-account tokens

| | Personal token | Service-account token |
|---|---|---|
| Acts as | You | A service account, independent of a person |
| For | Your own machine and tools | CI jobs and other automation |
| Lifetime | Always expires | Expires, or never where the installation allows |
| Further endpoints | Refused unless an administrator allows them | Accepted by default |

A CI job needs neither where its CI system issues ID tokens: it exchanges one for a CI token ([CI jobs](ci-jobs.md)).
