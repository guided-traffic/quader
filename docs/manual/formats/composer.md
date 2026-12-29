# Composer

Fetch and upload PHP packages with Composer, and cache Packagist and Drupal's packages.

| Class | What it serves | How a client reaches it |
|---|---|---|
| Local | the packages you upload | a repository in the project's `composer.json`; Packagist stays beside it |
| Remote | the packages of an upstream such as Packagist, fetched when a build first asks | a repository in `composer.json`; a remote of Packagist turns packagist.org off |
| Virtual | its members' packages behind one repository; a version comes from the first member that holds it | a repository in `composer.json` with packagist.org off; an upload goes to its deployment target |

A package is named `vendor/package` in lower case. A version is uploaded once and never changes, so every `composer.lock` that recorded
it stays true; `1.2.0` and `v1.2.0` are the same version. A local repository holds tagged versions only, no `dev-` branches.

## Configure the client

**Set up client** has one tab, **Composer** (2.11, whose `composer repo` the snippets use). `composer repo add` writes the repository into the project's
`composer.json`, named after the repository key with every character but a letter, a digit, `-` and `_` written `-`: the key `php.all`
is the repository `php-all`. The token never stands in a command line or a file the snippet writes.
At the first install of a private repository Composer asks for a user and a password: type any user and the token as the password.
Composer offers to keep them in its global `auth.json`.
A public repository asks nothing to read; its upload still needs the token.

![Set up client of a virtual Composer repository: composer repo add and the disabled packagist.org, composer require, and composer archive with curl's upload from standard input](../shots/setup-composer.light.webp)

```sh
# example: the repository platform/php
composer repo add php composer https://quader.example.com/api/composer/platform/php/
composer repo disable packagist.org
composer require acme/billing
```

| Line | Why |
|---|---|
| `composer repo disable packagist.org` | every package comes through Quader; kept beside a virtual repository, Packagist would be asked for every name it does not hold. A local repository and a remote of another upstream, such as Drupal's, keep Packagist |
| Composer's prompt | the token goes into Composer's own `auth.json`, not into the shell's history or the project |
| `COMPOSER_AUTH` | CI's lines in the guide below the snippets set it from the CI's secret |

The guide names what the setup leaves out and why: `composer config http-basic` or `bearer` (the token in the shell's history), the
token in the repository's URL (Composer writes it into `composer.lock`) and `secure-http: false` (the token in plain text).

## Upload a version

Composer has no publish command. A version is the zip `composer archive` writes, uploaded with one `PUT`:

```sh
# example: acme/billing 1.3.0 into the repository platform/php
composer archive --format=zip --file=acme-billing-1.3.0
curl --fail-with-body --config - -T acme-billing-1.3.0.zip https://quader.example.com/api/composer/platform/php/acme/billing/1.3.0.zip <<EOF
user = "quader:${QUADER_TOKEN}"
EOF
```

curl reads the token from standard input, so it is not in the process list. The guide's lines for GitLab CI and GitHub Actions upload
from a tag, its name the version. **Upload package** on a local or a virtual repository's page takes the same zip: it reads the package's
name from its `composer.json`, and asks **Version** only when the `composer.json` names none.

## Create a repository

**New Composer repository** asks the class and the key. A remote offers **Packagist** and **Drupal** with one click, Packagist's
`https://repo.packagist.org/` in the field; **Test connection** shows each stage and says when the address is a web page rather than a
Composer repository. Packagist asks every client for a contact address: an administrator sets
[one for the installation](../administer/outbound-proxies.md#a-contact-address-for-registries-that-ask). A virtual asks its
**Members** and its **Deployment target**, the local repository that takes its uploads.

**Security advisories** under **Advanced settings** starts at **From Quader's advisory data**: Composer then learns of known
vulnerabilities from the repository, so an update leaves out affected versions and `composer audit` lists them; no package name leaves
Quader. **Off** answers none.

## A version's page

| Block | What it shows |
|---|---|
| **README** | the README of the archive, first where there is one; a remote's version has it as soon as Quader has fetched it as a zip |
| **Package** | name, version, type, license, the PHP it needs, homepage and support links, and the archive's checksum with a copy button |
| **Dependencies** | `require` and `require-dev`, each with its constraint, platform packages (`php`, `ext-…`) apart, a package this repository holds linked |
| **Provides and replaces**, **Conflicts**, **Suggests** | where `composer.json` names any |

A Composer plugin says in [the line under the links](../use/packages.md#a-versions-page) that its code runs inside Composer in every project that allows it.

An abandoned package carries **Abandoned** and the package to use instead; Composer warns at every install of it and `composer audit`
fails. **Mark as abandoned** in a version's menu sets it for the whole package, **Undo abandonment** takes it away.

Quader answers a refusal in the JSON Composer prints; the guide's **Troubleshooting** lists every code.

| Code | Means |
|---|---|
| `credentials_required`, `invalid_token` | no token, or one that is unknown, expired or revoked: run `composer install` again and type a new token |
| `composer_version_exists` | the version is uploaded (or was, with another archive): tag a new version |
| `composer_archive_mismatch` | the archive's `composer.json` names another package or version than the address |
| `shadows_remote_package` | a remote member of a virtual repository serves the name already: one who may manage the repository uploads it first |
