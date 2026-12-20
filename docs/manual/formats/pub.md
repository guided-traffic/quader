# Dart and Flutter (pub)

Get and publish Dart and Flutter packages with dart pub and flutter pub, and cache a pub repository such as pub.dev.

| Class | What it serves | How a client reaches it |
|---|---|---|
| Local | the packages you publish | `PUB_HOSTED_URL`, or `hosted:` of one dependency; `publish_to` in `pubspec.yaml` names it for a publish |
| Remote | the packages of an upstream such as pub.dev, fetched when a build first asks | `PUB_HOSTED_URL`, or `hosted:` of one dependency |

pub has no virtual repositories. A package's name is letters, digits and `_`, at most 64 characters, kept as written; a local
repository holds one spelling of a name, ignoring case. A version is published once and never changes, so the SHA-256 every
`pubspec.lock` records stays true.

## Configure the client

**Set up client** shows no snippets for pub. A repository's hosted URL is `<base URL>/api/pub/<project>/<repository>/`, for reads and
publishing. Dart 2.15 or later sends a token to it.

```sh
# example: the repository platform/dart
export PUB_HOSTED_URL=https://quader.example.com/api/pub/platform/dart/
dart pub token add https://quader.example.com/api/pub/platform/dart/   # paste the token when asked
dart pub get                                                           # or: flutter pub get
```

| Line | Why |
|---|---|
| `PUB_HOSTED_URL` | every package comes from this repository instead of pub.dev |
| `dart pub token add` | the client keeps the token by hosted URL in its `pub-tokens.json` and sends it below that URL only; `--env-var QUADER_TOKEN` stores the variable's name instead, for CI |
| a public repository | reads need no token; a publish still does |

One dependency from Quader, the rest from pub.dev (the short form needs `sdk: ">=2.15.0"` under `environment`):

```yaml
dependencies:
  acme_core:
    hosted: https://quader.example.com/api/pub/platform/dart/
    version: ^1.2.0
```

A refused token gets a sentence that names `dart pub token add` and the token page of your settings; the client deletes a token
answered with `401`.

## Publish a version

`publish_to` keeps the package from going to pub.dev. A publish needs **deploy** on the repository.

```yaml
# pubspec.yaml
publish_to: https://quader.example.com/api/pub/platform/dart/
```

```sh
dart pub publish    # or: flutter pub publish
```

The version is published at the upload; the client prints "Message from server" with the repository it went to. The same archive
again changes nothing. An archive from `dart pub publish --to-archive` can also go to its own path below `/files/`:

```sh
curl --fail-with-body --config - -T acme_core-1.2.0.tar.gz \
  https://quader.example.com/files/platform/dart/packages/acme_core/versions/1.2.0.tar.gz <<EOF
header = "Authorization: Bearer ${QUADER_TOKEN}"
EOF
```

Any other path is refused with the right one in the detail.

## Create a repository

**New Dart and Flutter (pub) repository** asks the class and the key. A remote asks its **Upstream URL**: type the hosted URL, such as
`https://pub.dev/`. **Test connection** shows its stages.

![New Dart and Flutter (pub) repository with the class Remote: Virtual unavailable, the key and the upstream URL to type](../shots/new-pub.light.png)

A remote reads each package's listing again after 120 seconds and remembers an absence for 600. It checks every archive against the
listing's `archive_sha256`, whatever the checksum policy: a mismatch answers `502 upstream_integrity_mismatch` and stores nothing. An
upstream that keeps its archives on another host needs that host under **Upstream details › Further hosts**. A version the upstream
drops stays listed while the remote holds it.

## Retract, discontinue and delete

| Act | Where | What the client sees |
|---|---|---|
| Retract a version | **Yank version** in the version's menu; **Undo yank** | the listing marks it `retracted`: a lockfile that names it still resolves, a new resolution avoids it |
| Discontinue a package | `PUT` of the package's `deprecation` in the [API](../reference/api.md), with `alternatePackage` for its replacement; `DELETE` undoes it | `isDiscontinued` and `replacedBy`; the client warns |
| Delete a version | delete its archive among the repository's files; the [trash can](../use/trash-can.md) restores it | gone from the listing; for 90 days the same version takes only the same bytes |

A remote's retraction and discontinuation are its upstream's. pub packages carry no signature and are not matched against advisories.

## Refusals

The client prints Quader's sentence for a refused publish, a `401` and a `403`.

| Code | Means |
|---|---|
| `credentials_required`, `invalid_token` | no token, or one that is unknown, expired or revoked: run `dart pub token add` again |
| `pub_version_exists` | this version is published with other bytes, is in the trash or was deleted less than 90 days ago: publish a new version |
| `pub_name_taken` | the repository holds the name in another spelling of case |
| `pub_invalid_archive` | the archive cannot be read, or its `pubspec.yaml` is missing or invalid |
| `pub_invalid_name`, `pub_invalid_version` | the name or the version breaks pub's rules |
