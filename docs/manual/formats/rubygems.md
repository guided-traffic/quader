# RubyGems

Install and push Ruby gems with Bundler and RubyGems, and cache rubygems.org.

| Class | What it serves | How a client reaches it |
|---|---|---|
| Local | the gems you push | a `source` block in the `Gemfile` beside rubygems.org; `gem push --host` names it |
| Remote | the gems of an upstream such as rubygems.org, fetched when a build first asks | the `Gemfile`'s `source`, or Bundler's mirror of rubygems.org |
| Virtual | its members' gems behind one index; a gem name comes whole from the first member that holds it | the `Gemfile`'s `source` or the mirror; a push goes to its deployment target |

A gem's name is its package, kept as written. A version holds one `.gem` per platform (`ruby` for the pure gem, `x86_64-linux-gnu`,
`arm64-darwin` for native builds), or one per platform and Ruby ([below](#publish-a-build-per-ruby)). Each file is published once and
never changes, so every `CHECKSUMS` line of a `Gemfile.lock` stays true.
A gem whose file name reads as another gem's is refused: `foo-1.0-universal-darwin` in version `20` would be version `1.0` of `foo`, and
so would `foo-1.0` in version `20261224`.

A remote serves a file under the name its upstream lists. rubygems.org names a file built for one Ruby by the beginning of its SHA-256
(`prometheus-client-mmap-1.9.0-a6fa4896.gem`), and an old file by the platform as the gem wrote it (`hpricot-0.6-mswin32.gem`). Bundler and `gem` 4.1 or
later pick the file for the running Ruby by themselves. Quader's pages name such a file's platform; a version with one file per Ruby
names each platform once.

## Configure the client

**Set up client** has two tabs, **Bundler** first, then **RubyGems (gem)**. Bundler keeps the token by host, in `~/.bundle/config` or in
the variable `BUNDLE_<HOST>` (`.` written `__`, `-` written `___`); it never writes it into the `Gemfile` or `Gemfile.lock`. `gem` reads a
token only from the source's address, which it keeps in plain text in `~/.gemrc`: use Bundler where you can. A public repository asks no
token to read; its push still does.

![Set up client of a virtual RubyGems repository: the Gemfile's source, Bundler's mirror of rubygems.org and the token by host](../shots/setup-rubygems.light.webp)

```ruby
# example: the repository platform/gems, Gemfile
source "https://quader.example.com/api/rubygems/platform/gems/"
```

```sh
bundle config set --global quader.example.com "token:${QUADER_TOKEN}"
# or, to keep source "https://rubygems.org" in every Gemfile:
bundle config set --global mirror.https://rubygems.org https://quader.example.com/api/rubygems/platform/gems/
bundle add acme-billing
```

A local repository stays beside rubygems.org: its gems stand in a `source "…" do … end` block of the `Gemfile`. To push, add
`spec.metadata["allowed_push_host"]` with the repository's address to the `.gemspec`, which keeps the gem from going to rubygems.org, then:

```sh
export GEM_HOST_API_KEY="${QUADER_TOKEN}"
gem push acme-billing-2.4.0.gem --host https://quader.example.com/api/rubygems/platform/gems-local
```

The guide below the snippets has the lines for GitLab CI and GitHub Actions, which set `BUNDLE_<HOST>` and `GEM_HOST_API_KEY` from the
CI's secret, and `gem`'s credentials file as the other place of the push key.

### Publish a build per Ruby

A native gem can be built once for each Ruby instead of once for all. RubyGems 4.1 or later builds and installs such files:

```sh
gem build acme-native.gemspec --content-addressable   # once under each Ruby
gem push acme-native-2.4.0-0a6fa489.gem --host https://quader.example.com/api/rubygems/platform/gems-local   # example
```

The gemspec names a platform and one Ruby, `required_ruby_version = "~> 4.0.0"`. `gem build` names the file by the beginning of its SHA-256;
Quader knows it by its specification, so a local repository needs no setting. A version holds one build per platform and Ruby: a second one
answers `409 rubygems_version_exists`. An older RubyGems does not install these files, so push a `.gem` of the platform or a pure gem beside them
for it.

## Create a repository

**New RubyGems repository** asks the class and the key. A remote offers **rubygems.org** with one click, `https://rubygems.org/` in the
field; **Test connection** shows its stages and says when the address is a gem's web page or a server without a compact index. For
rubygems.org its stage **Index** also asks `index.rubygems.org`, where the remote reads the gems' versions: a firewall or a proxy has to
let both hosts through. A virtual asks its **Members** and its **Deployment target**, the local repository that takes its pushes.

A virtual repository follows its members at once: a gem pushed to one of them, or yanked there, starts the build of the
virtual's index, and the gem can be installed through the virtual once that background job has run. After a build that took long, the build of the next push
waits as long as that one took, at most a minute as installed (`rubygems.virtual_index_interval`). The index of a new virtual repository
is built when you create it, and again when you change a setting of it or of a member; editing a description builds nothing. A member you take out or switch off is listed no
more from then on; `gem search` and `gem list -r` find nothing in the virtual until the build has run. A version
new at an upstream is listed after the remote's metadata period and the build that the next read starts.

A local repository's page, and a virtual one's, shows **Upload gem** and the `gem push` line with a copy button to whoever may push there.
**Upload gem** takes the `.gem` that `gem build` made and runs every check of a push.

## A gem's and a version's page

A gem's page lists its versions newest first, each with the platforms of its files. A version's page shows the summary, the licenses and
the links of the gemspec's `metadata` above its tabs, and **Install** gives the command to install it.

| Tab | What it shows |
|---|---|
| **Files** | one `.gem` per platform with **Download**. A file built for one Ruby, whose real name ends in a hash, is named by its platform and Ruby, "arm64-darwin, Ruby 4.0". Its details hold the real file name and the SHA-256, each with a copy button |
| **Details** | the description, the dependencies grouped as `runtime` and `development`, each with its requirement and the platforms that declare it; **Requires Ruby**, **Requires RubyGems**, the RubyGems that built it, the files that build its [native extension](../use/packages.md#a-versions-page) and the platforms |

A remote marks what it could not check, in the **Details** of the file under **Set by Quader**: `gem.unchecked` is a `.gem` the upstream
named no checksum for, `gem.unread` one that breaks the rules Quader reads a gem by. An unread gem is the version its file name says: a block
of that version holds for it, its page shows the file and nothing about its content, and it cannot be copied to another repository. After an
update Quader reads the stored file once more by itself: if it can read it now, the page fills and the copy works.

A gem signed by RubyGems 2.6 or older reads **Weak signature algorithm** in the tab **Signatures**, and a repository that serves only
verified artifacts refuses it, whatever its trust anchors: a holder of `vulnerabilities:triage` can
[release it for the repository](../security/signatures.md#repositories-that-serve-only-verified-artifacts).

A yanked version carries **Yanked**; it leaves the index, and a `Gemfile.lock` that pinned it fails as it would against rubygems.org.
`gem yank <gem> --version <version> --platform <platform>` withdraws one platform's file, a broken build for example: the others stay
listed, and the version's page names it under **Yanked platforms** and marks its file **Yanked** in **Files**. **Undo yank** in the version's menu lists every platform again.

Quader answers a refusal with one line, `<code>: <sentence>`, which `gem` and Bundler print; the guide's **Troubleshooting** lists every
code.

| Code | Means |
|---|---|
| `credentials_required`, `invalid_token` | no token, or one that is unknown, expired or revoked: set a new one |
| `rubygems_version_exists` | this version's file of this platform, or its build for this platform and Ruby, is published: build a new version |
| `rubygems_invalid_name` | the name breaks RubyGems' rules, or the gem's file name reads as another gem's: rename the gem |
| `rubygems_name_taken` | the gem is held in another spelling of case: push under the one the detail names |
| `name_reserved`, `package_owned_by_other_owner` | the name, in any spelling of case, is reserved for others or theirs: ask one of them or a manager |
| `upstream_package_mismatch` | the upstream sent another gem, version or platform than the file's name says; nothing was kept: tell an administrator |
| `no_deploy_target` | the virtual repository takes no push: push to a local repository |
