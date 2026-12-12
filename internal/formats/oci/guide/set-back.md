A push that moves a tag keeps the image the tag named before: the tag's version page lists it under **Earlier images of this tag**, with its digest in each row's details, as long as the untagged retention keeps it. Quader has no act of its own that sets a tag back; a client points the tag at the earlier image again by its digest:

| Tool | Command |
|---|---|
| ORAS | `oras tag <name>@<digest> <tag>` |
| Buildx | `docker buildx imagetools create --tag <name>:<tag> <name>@<digest>` |

`<name>` is `<host>/<project>/<repository>/<name>`. Both send the manifest again under the tag and upload nothing; the move needs the permission to overwrite, and the image the tag named until then is listed as an earlier image in turn.
