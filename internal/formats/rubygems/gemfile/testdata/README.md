# The gems of internal/formats/rubygems

[make.rb](make.rb) built these gems with `gem build` of RubyGems 4.0.20 on 2026-12-18, in the official image `ruby:4.0.10-slim-trixie`
(`ruby@sha256:ccc3afdcf3fdf474e7faea6b82ee071e5744c1c045bbf126cc9ecd407f8ce0df`, Ruby 4.0.10, linux/arm64). The same run wrote the
`.rz` and specs files of [../../marshal/testdata](../../marshal/testdata) with Ruby's own `Marshal.dump`, as the indexer gem
`rubygems-generate_index` writes them.

| File | Bytes | SHA-256 | What it shows |
|---|---|---|---|
| `quaderdemo-0.1.0.gem` | 4,608 | `fa46bb3d9ad88ae55d21d2a30a1417584d3d4320da2dbab8d66001c4f951651b` | a pure gem: two runtime dependencies (`~> 3.0`; `>= 2.0, < 3`), a development one, metadata, `required_ruby_version`, two authors, email as a list |
| `quaderdemo-0.2.0.rc1-x86_64-linux.gem` | 4,096 | `fe2fd9917a590da0ed0f971106ab609f80cb1ad43f2909035444c9f8652e44ce` | a platform gem of a pre-release, email as one string |
| `Acme_Tools-1.0.gem` | 8,704 | `799fc999fc2731ea3a21cb8c9fa08645abd042a36db0ab49211bdf40e680a0fb` | a signed gem: a `.sig` per entry and its certificate in `cert_chain`; a name with capitals and `_`, two licenses, `~> 1.0, != 1.0.3` |
| `quaderdemo-0.3.0.gem` | 4,096 | `de91b8c1e68fcdbafc0d87bff367b43acfb3afc961d16fec844058104dc44507` | two authors, the first without an address: a nil in `email`. Added on 2026-12-24 by the same script and image; its `.rz` beside the others, the specs files without it |
| `quaderdemo-0.4.0.gem` | 8,704 | `73d973a5a3182e573c88a825494dfb11bc646a4bd643380709072a3c4da9ef89` | a gem signed over SHA-1 as RubyGems before 2.7 signed: the writer and the signer of RubyGems 4.0.20 with `DIGEST_NAME` set to `SHA1`, its value of then; `checksums.yaml.gz` names SHA1 and SHA512. Added on 2026-12-24 by the same script and image, without a `.rz` |

Each of the two signing keys was made in the container by `gem cert --build dev@example.com --days 36500` with an empty
passphrase and was not kept; the gem carries the certificate only. To build the files again (the gems' dates are RubyGems' fixed
1980-01-02, so only the signatures and the certificate change):

```sh
docker run --rm -i -v "$PWD":/w -w /w ruby:4.0.10-slim-trixie sh -c 'set -e
  mkdir -p /tmp/k && cd /tmp/k && printf "\n\n" | gem cert --build dev@example.com --days 36500 >/dev/null 2>&1
  cd /w && GEM_KEY=/tmp/k/gem-private_key.pem GEM_CERT=/tmp/k/gem-public_cert.pem ruby make.rb /tmp/out && cp /tmp/out/*.gem .
  cp /tmp/out/*.rz /tmp/out/*specs.4.8.gz ../../marshal/testdata/'
```

run in this folder. The script writes the uncompressed `.marshal` and specs files too; they are not kept.
