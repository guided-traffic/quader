# npm

Install, publish and maintain npm packages with npm, pnpm and Yarn, and set up the repositories they use.

![Set up client of a virtual npm repository: the client, the token and the step Configure with its .npmrc](../shots/setup-npm.light.webp)

## Configure the client

**Set up client** writes the configuration for **npm**, **pnpm**, **Yarn Berry (2 and later)** or **Yarn Classic (1.x)**:

| Client | File | Credential line |
|---|---|---|
| npm, Yarn Classic | `.npmrc` in the project, or `~/.npmrc` | `//<host>/api/npm/<project>/<repository>/:_authToken=${QUADER_TOKEN}` |
| pnpm | `~/.npmrc`: pnpm 11 and 12 ignore a credential that names a variable in a project file | as npm |
| Yarn Berry | `.yarnrc.yml` in the project; Yarn Berry does not read `.npmrc` | `npmAuthToken: "${QUADER_TOKEN}"` |

```ini
# .npmrc, example: the virtual repository npm of the project web
registry=https://quader.example.com/api/npm/web/npm/
//quader.example.com/api/npm/web/npm/:_authToken=${QUADER_TOKEN}
```

```yaml
# .yarnrc.yml, example
npmRegistryServer: "https://quader.example.com/api/npm/web/npm/"
npmAlwaysAuth: true            # only when the repository is not public
npmAuthToken: "${QUADER_TOKEN}"
```

The credential line names the registry without its scheme: the token goes to this repository only. For a private repository the snippets add Yarn's `npmAlwaysAuth: true` (Classic: `always-auth=true`): it sends the token for every package. One scope from Quader is `@your-scope:registry=<address>` instead of `registry=` (Yarn Berry: `npmScopes`); for the rest, a local repository's guide names the project's virtual repository.

Or let the client log in ([From a command-line tool](../use/access-tokens.md#from-a-command-line-tool-through-the-browser)):

| Client | Login |
|---|---|
| npm, pnpm 10 | `npm login` (pnpm 10 hands `pnpm login` to npm) opens a page of Quader in your browser and stores the token you approve; with `--auth-type=legacy`, type an existing token as the password |
| pnpm 11, 12 | `pnpm login`, through the browser only. pnpm 12 trusts the system's store or `SSL_CERT_FILE`, not `NODE_EXTRA_CA_CERTS`: a private CA goes there |
| Yarn Berry | `yarn npm login` with an existing token as the password; then add `npmAlwaysAuth: true` to the entry it writes under `npmRegistries` in `~/.yarnrc.yml`, or Yarn reads anonymously |
| Yarn Classic | none: `yarn login` signs nothing in, use the snippet |

When the stored token has run out, log in again: the new one replaces it. `npm logout` revokes the token and removes it; `npm whoami` prints your user name (`sa:<name>` for a service account).

## Install, publish and maintain

```shell
npm install <package>                        # pnpm add, yarn add
npm ci                                       # pnpm install --frozen-lockfile, yarn install --immutable (Classic: --frozen-lockfile)
npm publish                                  # pnpm publish, yarn npm publish (Classic: yarn publish --new-version <version>)
npm dist-tag add <name>@<version> <tag>      # pnpm dist-tag add, yarn npm tag add (Classic: yarn tag add)
npm unpublish <name>@<version>               # pnpm unpublish --force; Yarn has none
npm deprecate <name>@<range> "<message>"     # pnpm deprecate; Yarn has none
npm audit                                    # pnpm audit (pnpm 11 and later), yarn npm audit; not Yarn Classic
npm search <words> [scope:<scope>] [keywords:<k1,k2>]   # pnpm search; Yarn has none
```

Installing needs read, publishing and dist-tags deploy, unpublishing delete ([Permissions](../administer/permissions.md)); through a virtual repository, read on the members you install from too.
A GitLab job publishes without a stored token by [trusted publishing](../use/npm-trusted-publishing.md).

| Class | What a client meets |
|---|---|
| Local | A name and version is published once (`409 npm_version_exists`); an unpublished number stays blocked (`409 npm_version_unpublished`). `latest` can be moved, never removed. `<name>-<version>.tgz` has at most 255 bytes (`400 invalid_path`) |
| Remote | No writes (`405 npm_class_not_writable`); a package document is asked again after its metadata period; versions named like `v1.2.0` or `1.2.0+build` are not listed |
| Virtual | Publish, dist-tags and unpublish go to the deployment target; without one `405 no_deploy_target`. pnpm below 11.28.12 and 12.20.0 cannot unpublish or deprecate through it (`400 npm_virtual_rev`, naming the target): run them at the target |

`npm search` finds a package by the start of each word of its name, keywords and description, once published, and lists only what you may read:

| Class | What the search lists |
|---|---|
| Local | Every package by its `latest` version |
| Remote | Only packages whose document it has fetched; it never asks the upstream |
| Virtual | Each name once, from the first member in order that has it |

A package whose `latest` a rule hides shows the newest version you may see.

A search with over 50,000 matches to check answers `400`; add a word.

### Publish without the npm client

**Upload package** in a local or virtual repository's toolbar takes the `.tgz` that `npm pack` made. Or `PUT` it below the repository's files path at the address npm gives it, `<name>/-/<basename>-<version>.tgz` (`quader_curl` is on [Generic files](files.md#with-curl-wget-or-powershell)):

```shell
quader_curl --fail --upload-file ui-1.3.0.tgz "https://quader.example.com/files/web/npm-local/@acme/ui/-/ui-1.3.0.tgz"   # example
```

It is a publish: Quader reads name, version and manifest from the tarball's `package.json` and runs every check of `npm publish`, with deploy permission and the name's ownership. The tag is `latest`, which **Guard the latest tag** keeps where it is for a lower version or a pre-release; `?distTag=next` names another. `201` publishes the version; `200` is the same upload again within the retry window. The `npm-notice` header says when the tag stayed or the upload was such a retry, and **Upload package** shows it under "The server notes:". A virtual repository publishes into its deployment target; a remote repository answers `405`. Another path answers `400 npm_deploy_path` with the right one in `canonicalPath`, and a file that is no `.tgz` the same, before its bytes are read; properties come with the header `Quader-Properties`.

The first publish of a name to a local repository makes you its owner and claims the name, so a virtual repository never takes a public package of that name from a remote member ([Protection against dependency confusion](../administer/repositories.md#protection-against-dependency-confusion)). `npm publish --stage` answers `501`. What an endpoint with exposure rules serves of npm is on [Endpoints](../operate/endpoints.md#npm-through-a-customer-endpoint).

## Lockfiles

npm and Yarn Classic record each tarball's address and integrity; an install from the lockfile fetches those addresses, whatever the configuration says. To move an npm lockfile to another repository with the same versions, replace its address; the integrity stays valid. pnpm checks the integrity in `pnpm-lock.yaml`; Yarn Berry writes no address into `yarn.lock`.

Integrity values hold: a local version's bytes never change, and a remote checks what it stores. A version the upstream withdrew stays installable and listed while its remote cached it, unless the remote turns off **Serve removed versions**. `EINTEGRITY` means the lockfile was written against a registry that served other bytes.

Through a Bastion the snippet adds `replace-registry-host=always`, so one lockfile works through this installation and the Bastion.

## Audit and signatures

`npm audit` is answered as the repository's **Security audit** says ([below](#settings)); a local repository without Quader's advisory data answers `501 npm_audit_unavailable`.

`npm audit signatures` checks registry signatures and provenance. A remote serves its upstream's keys and attestations. A provenance you publish (`npm publish --provenance --access public`) is kept with the version, shown on its page, and served when the public Sigstore verifies it. Once Quader has verified it, the package document names it, and the command checks it. While an administrator has set up a signing identity ([Signatures](../security/signatures.md)), Quader signs every version of a local repository shortly after its publish, and a virtual repository serves its members' keys with Quader's. Without one, a local repository serves no keys and the command reports your own packages unsigned. npm asks the public Sigstore service for keys first, so the machine must reach it.

## Settings

**Who:** the project's Owner, and holders of `repositories:write-config`

A remote starts at **npm public registry** (`https://registry.npmjs.org/`), with a metadata period of 7,200 seconds and a remembered "not found" of 1,800 seconds. It refuses a tarball that differs from the integrity its package document announces (`502 upstream_integrity_mismatch`) and stores any other as the registry serves it. A malformed tarball from before 2017 still installs, without a README, but cannot be copied into a local repository. The format's settings are in **npm settings**:

![The npm settings of a virtual repository: the latest and dist-tag strategies and the security audit](../shots/settings-npm.light.webp)

| Class | Setting | Default | What it does |
|---|---|---|---|
| Local | **Guard the latest tag** | on | A publish below `latest`, or a pre-release while `latest` is a release, leaves `latest` where it is |
| Remote | **Serve removed versions** | on | Keeps serving and listing cached versions and packages the upstream removed; off answers `404` for them, also to a lockfile |
| Virtual | **Latest tag strategy** | **Highest version** | Which `latest` members that differ give: the highest version or the newest published |
| Virtual | **Dist-tag strategy** | **First member in order** | Which value the other dist-tags take: the first member's, the highest version or the newest published |
| Virtual | **Remotes for external dependencies** | empty | Generic remotes of the project, one key per line: a dependency on a tarball URL one of them fetches is installed through it, so it comes through Quader; Yarn 4 sends no credential for it, so leave it empty where Yarn 4 installs from a repository that is not public |
| Every class | **Security audit** › **Mode** | **Automatic** | **From Quader's advisory data** sends nothing out; **Forward to an advisory service** passes the names of public packages to the upstream or **Provider URL** (remote and virtual); **Off** answers `501` |
| Every class | **Timeout**, **Largest audit request** | `30s`, `1MiB` | The wait for a forwarding provider, and the size of one request |

**Automatic** answers from Quader's advisory data while vulnerability scanning is on and its OSV source is not off; else it forwards on remote and virtual repositories and is off on local ones. Without imported npm advisory data, the mode from Quader's data answers `503 vulnerability_data_unavailable`.

The installation's limits of a publish (tarball size, entries) are the keys of [`npm`](../reference/configuration.md#npm).

**Package metadata** of a local repository is for whoever may manage it (`manage` on the repository). Use **Read all packages again** after an upgrade whose release notes name a fix of the npm tarball reader:

- Every stored tarball is read once more as a publish reads it.
- Where it now reads differently, Quader rewrites what it keeps: file count, unpacked size, install script, shrinkwrap and README.
- The dist-tags are put right and the search words rebuilt.
- Clients keep being served throughout. The stored files never change.
- The section shows the progress without a reload, also of a reindex started elsewhere. Closed, its heading says **Reading the packages again**.
- At the end it counts the packages read and rewritten. It names the versions left as stored: a damaged tarball, or one the reader refuses now.

A remote or virtual repository has no reindex. To drop a virtual repository's merged package documents, use **Invalidate cache**
in the section **Cache** of its settings.
