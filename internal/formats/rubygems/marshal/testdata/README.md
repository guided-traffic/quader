# The .rz and specs files of internal/formats/rubygems

Ruby 4.0.10 wrote these files of the gems of [../../gemfile/testdata](../../gemfile/testdata) on 2026-12-18, in the same run of
[make.rb](../../gemfile/testdata/make.rb) that built the gems (the image and the command are in that folder's README):

| File | Bytes | What it is |
|---|---|---|
| `<full>.gemspec.rz` (four; `quaderdemo-0.3.0`'s of 2026-12-24) | 374, 510, 350, 263 | `Zlib::Deflate.deflate(Marshal.dump(spec))` of the specification `Gem::Package` reads of the gem |
| `specs.4.8.gz` | 105 | gzip of `Marshal.dump` of the `[name, Gem::Version, platform]` tuples of the release files, after the indexer's `compact_specs` |
| `latest_specs.4.8.gz` | 105 | the same of the newest release of each name and platform: here the same two tuples |
| `prerelease_specs.4.8.gz` | 94 | the same of the pre-release files |

The tests compare the Marshal bytes, inflated: Go's compress/flate and zlib choose other blocks for the same bytes, so the compressed
files differ while what a client reads of them does not.
