Buildx keeps a build's cache in a repository and reads it back in the next build:

```shell
docker buildx build \
  --cache-from type=registry,ref={{if .ImagePrefix}}{{.ImagePrefix}}{{else}}<host>/<project>/<repository>{{end}}/myapp:buildcache \
  --cache-to type=registry,ref={{if .ImagePrefix}}{{.ImagePrefix}}{{else}}<host>/<project>/<repository>{{end}}/myapp:buildcache,mode=max \
  --tag {{if .ImagePrefix}}{{.ImagePrefix}}{{else}}<host>/<project>/<repository>{{end}}/myapp:1.0 --push .
```

`mode=max` keeps the layers of every stage of the build, not only those of the final image. Writing a cache needs a builder that can export one, such as one of the `docker-container` driver (`docker buildx create --use`).

Quader knows a cache by its config `application/vnd.buildkit.cacheconfig.v0`, in both forms BuildKit writes: an image manifest (its default since v0.21) or, with `image-manifest=false`, an index. Its page names it a build cache and offers the two commands above instead of a pull. A cache is no image: the vulnerability scanning does not read it, so no finding stands in the way of a `--cache-from`, and its tag is never the image's latest while the image has another tag.{{if ne .Class "remote"}}

Every build that writes the cache moves its tag, so writing it needs the permission to overwrite as well as to deploy.{{end}}
