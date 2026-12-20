# A revision written by `conan create` and `conan upload`

`acme-links/` holds one recipe revision and one package revision of a header-only package with links, written once, on 2026-12-20, by
Conan 2.35.0 under Python 3.14 in the official image `python@sha256:f184ac0582d6fbb935f7398493e0e2dc0a378afb0ee0ce9fe9cf42529e419f76`
(`linux/arm64`), with the profile `os=Linux`, `arch=x86_64`, `build_type=Release`.

| Directory | Files | Identity |
|---|---|---|
| `recipe/` | `conanfile.py`, `conanmanifest.txt`, `conan_export.t<c>` (`notes.txt`), `conan_sources.t<c>` (`include/acme.h` and the link `include/acme-link.h` → `acme.h`) | recipe revision `2539693caf64cb10a9da144f2b3e9ef7` |
| `package/` | `conaninfo.txt`, `conanmanifest.txt`, `conan_package.t<c>` | package ID `4291b82e03e20218a2d8c4e9929bc84aa12008a6`, package revision `e3aa4b350db5cd8d94ebdcc646a9233c` |

The package holds `include/acme.h`, the link `include/acme-link.h` → `acme.h` and the link `include/alias.h` → `acme.h`, which the manifest
lists with the MD5 of the link's target as spelled, the link `inc` → `include`, which points at a folder and which the manifest leaves out,
and the empty folder `share/empty/`, which the archive holds and the manifest leaves out.

The recipe requires `tiny/[>=1.0 <2]`, a header-only package created first in the same home. `conan create acme -pr:a ./profile` built
the revision; the archives of each compression were then written by the client's own upload step without a server:

```python
# core.upload:compression_format = gz, xz or zst in global.conf, the archives of the step before removed
api = ConanAPI()
pl = api.list.select(ListPattern("acme-links/1.0.0#latest:*#latest"))
# every recipe and package of pl marked "upload": True
api.upload.prepare(pl, [], metadata=[""])  # writes conan_export, conan_sources and conan_package
```

The files of `pl.recipe_dict(ref)["files"]` and `pl.package_dict(pref)["files"]` were copied as they are; the three compressions share
the manifests and differ only in the archives. The xz archives carry the check CRC64, as Python's `lzma` writes it.
