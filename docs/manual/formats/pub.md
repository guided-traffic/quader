# Dart and Flutter (pub)

Get and publish Dart and Flutter packages with dart pub and flutter pub, and cache a pub repository such as pub.dev.

| Class | What it serves | How a client reaches it |
|---|---|---|
| Local | the packages you publish | `PUB_HOSTED_URL`, or `hosted:` of one dependency; `publish_to` in `pubspec.yaml` names it for a publish |
| Remote | the packages of an upstream such as pub.dev, fetched when a build first asks | `PUB_HOSTED_URL`, or `hosted:` of one dependency |
| Virtual | its members behind one URL: each version from the first member that has it, local members before remote ones | `PUB_HOSTED_URL`; a publish goes to its deployment target |

A package's name is letters, digits and `_`, at most 64 characters, kept as written; a local
repository holds one spelling of a name, ignoring case. A version is published once and never changes, so the SHA-256 every
`pubspec.lock` records stays true.

## Configure the client

Under **Client**, **Set up client** has **Dart** and **Flutter**, which share their settings and tokens.

![Set up client of a virtual pub repository: its address, the token, PUB_HOSTED_URL, and dart pub token add with the variable's name](../shots/setup-pub.light.webp)

```sh
# example: the repository platform/dart
export PUB_HOSTED_URL=https://quader.example.com/api/pub/platform/dart/
dart pub token add https://quader.example.com/api/pub/platform/dart/ --env-var QUADER_TOKEN
dart pub add http                      # or: flutter pub add http
```

| Line | Why |
|---|---|
| `PUB_HOSTED_URL` | every package comes from this repository instead of pub.dev. A local repository's page names one package's `hosted:` instead |
| `--env-var QUADER_TOKEN` | pub keeps the variable's name, not the token. Without it pub asks for the token and keeps it in plain text in `pub-tokens.json` |
| a public repository | reads need no token; a publish still does |
| a private certificate authority | pub trusts the machine's certificate store alone, not `SSL_CERT_FILE`: the authority goes there, or every command ends in "Got TLS error" |

One dependency from Quader, the rest from pub.dev (the short form needs `sdk: ">=2.15.0"` under `environment`):

```yaml
dependencies:
  acme_core:
    hosted: https://quader.example.com/api/pub/platform/dart/
    version: ^1.2.0
```

The Flutter SDK's own downloads are no packages: a generic remote with the upstream **Flutter SDK** serves them, through
`FLUTTER_STORAGE_BASE_URL` ([how](files-remote-and-virtual.md#the-flutter-sdks-downloads)).

A virtual repository needs **read** on it and on its members, and **deploy** on its target alone to publish. The client deletes a
token answered with `401`: run `dart pub token add` again. The guide below the snippets has the lines for GitLab CI and GitHub Actions.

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
again changes nothing.

A version written with a leading zero, such as `2026.01.05`, is listed in pub's normal form `2026.1.5`, as pub.dev lists it. The client
keeps showing what the pubspec says.

**Upload package** on a local or a virtual repository's page takes an archive from `dart pub publish --to-archive`: it reads the name
and the version from the `pubspec.yaml` in it. A script sends the same archive to its own path below `/files/`:

```sh
curl --fail-with-body --config - -T acme_core-1.2.0.tar.gz \
  https://quader.example.com/files/platform/dart/packages/acme_core/versions/1.2.0.tar.gz <<EOF
header = "Authorization: Bearer ${QUADER_TOKEN}"
EOF
```

Any other path is refused with the right one in the detail.

## Create a repository

**New Dart and Flutter (pub) repository** asks the class and the key. A remote's **Upstream URL** starts at
`https://pub.dev/`; type another hosted URL in its place. **Test connection** reads the package `meta`, so an upstream that holds only
its own packages fails the stage Format and still works. A virtual asks its **Members** and its **Deployment target**, the local
repository that takes its publishes.

A remote reads each package's listing again after 120 seconds and remembers an absence for 600. It checks every archive against the
listing's `archive_sha256`, whatever the checksum policy, and then reads it to its end. It stores nothing it could not read:

| The upstream's archive | Answer |
|---|---|
| does not match the listing's checksum | `502 upstream_integrity_mismatch` |
| is another package or version than its listing says, or of a name the remote holds in another spelling of case | `502 upstream_package_mismatch` |
| holds something Quader refuses at a publish too, such as a path used twice, a hard link, an entry below a link, or is cut off | `502 content_refused` |
| is larger than Quader reads: 100 MiB as sent, 256 MiB unpacked, 65,536 files, more than 100 times its size unpacked, beyond the first 64 MiB | `502 upstream_item_too_large` |
| holds a `pubspec.yaml` that alone Quader does not read | stored; the version's page has no README, changelog or license, and no facts where the upstream's listing no longer names the version; the file has the property `pub.unread`, and **Copy to…** a local repository refuses the version. After an update Quader reads the stored file once more and fills the page if it can |

The detail of the last two refusals names the entry and the rule. They are Quader's own, so no setting changes them; the tab
**Downloads** lists them.

An upstream that keeps its archives on another host needs that host under **Upstream details › Further hosts**. A version the upstream
drops stays listed while the remote holds it.

A version is listed as the upstream lists it. The `pubspec.yaml` of an old package may write the same version with a leading zero,
`0.0.01` for `0.0.1`; it installs like any other. A [delivery rule](../security/remote-curation.md), a request or a lookup typed `0.0.01` is
kept as `0.0.1` and applies to that version.

The tab **Upstream** [searches pub.dev](../security/remote-curation.md#the-tab-upstream). In the mode
[**Mirror**](../administer/remote-repositories.md#mirror) a remote stores every version of the packages that **Mirror only these packages**
names in full, and of those it already holds; a pattern such as `flutter_*` adds no name.

## A package's page

The package opens at its newest version; **Versions** lists every one, newest first, with its marks.
A package with a build hook says in [the line under the links](../use/packages.md#a-versions-page) that the hook runs when a project that depends on it is built.

| Place | What it shows |
|---|---|
| The head | description, the pubspec's links, **Install** with `dart pub add` and `flutter pub add` |
| **README**, **Changelog** | the two texts of the archive, the README first where there is one |
| **Details** | the Dart SDK and Flutter it requires; `dependencies` and `dev_dependencies` apart, each with its constraint and, where it is not this repository, its source; the license file; the archive's SHA-256 with a copy button |

## Retract, discontinue and delete

| Act | How, and what the client sees |
|---|---|
| Retract a version | **Retract version** in the version's menu, with an optional reason; **Undo retraction** takes it back. It carries **Retracted**: a lockfile that names it still resolves, a new resolution avoids it |
| Discontinue a package | **Mark as discontinued** in the same menu, with the package that replaces it. Every version carries **Discontinued**, and `dart pub get` says so and names the replacement |
| Delete a version | Delete its archive among the repository's files; the [trash can](../use/trash-can.md) restores it. It is gone from the listing; for 90 days the same version takes only the same bytes |

A remote's marks are its upstream's. A virtual shows its members': they change in the local repository that holds the
version. pub packages carry no signature.

## Advisories

Quader checks every stored version against the advisories of osv.dev ([Vulnerabilities](../security/vulnerabilities.md)). `dart pub get`,
`upgrade` and `outdated` print a package's advisories from Quader's data, never the upstream's, and block nothing. A package published
to a local repository counts as internal and gets none, unless the repository's settings match **Every package**. The client
keeps what it was told and asks again after the next full hour.

## On a customer endpoint

An [exposure rule](../operate/endpoints.md#exposure-rules) narrows by names, versions and a range as a pubspec writes it: `^1.2.0` or
`>=1.0.0 <2.0.0`. A single version is written in pub's normal form, `0.0.1` and not `0.0.01`. The listing names only what the rules
expose.

## Refusals

The client prints Quader's sentence for a refused publish, a `401` and a `403`.

| Code | Means |
|---|---|
| `credentials_required`, `invalid_token` | no token, or one that is unknown, expired or revoked: run `dart pub token add` again |
| `pub_version_exists` | this version is published with other bytes, is in the trash or was deleted less than 90 days ago: publish a new version |
| `no_deploy_target` | the virtual repository takes no publish: publish to a local repository |
| `pub_name_taken` | the repository holds the name in another spelling of case |
| `name_reserved`, `package_owned_by_other_owner` | the name, in any spelling of case, is reserved for others or theirs: ask one of them or a manager |
| `pub_invalid_archive` | the archive cannot be read, or its `pubspec.yaml` is missing, invalid or there twice in another letter case, or an entry lies below a link: the answer names it |
| `pub_invalid_name`, `pub_invalid_version` | the name or the version breaks pub's rules |
