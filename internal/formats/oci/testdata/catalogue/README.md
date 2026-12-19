# The OCI catalogue's recorded answers (kit check 22)

Answers the registries' operators gave on 2026-11-24, kept as they came, for the fixture of kit check 22
([catalogue_fixture_test.go](../../catalogue_fixture_test.go), remote-curation.md R-CUR-007, formats/oci.md R-OCI-038):

| File | Request |
|---|---|
| `hub-search-1.json`, `hub-search-2.json` | `GET https://hub.docker.com/v2/search/repositories/?page=1&page_size=5&query=theupdateframework` and `page=2` (count 9) |
| `hub-ns-1.json` to `hub-ns-3.json` | `GET https://hub.docker.com/v2/namespaces/nginxinc/repositories?page=1&page_size=5`, pages 1 to 3 (count 14) |
| `hub-tags-1.json` | `GET https://hub.docker.com/v2/namespaces/nginxinc/repositories/ingress-demo/tags?page=1&page_size=5` |
| `quay-search-1.json`, `quay-search-2.json` | `GET https://quay.io/api/v1/find/repositories?page=1&query=rekor-server` and `page=2` |
| `quay-ns.json` | `GET https://quay.io/api/v1/repository?namespace=coreos&public=true` |
| `quay-tags-1.json` | `GET https://quay.io/api/v1/repository/coreos/airlock/tag/?limit=10&onlyActiveTags=true&page=1` |
| `ghcr-tags.json` | `GET https://ghcr.io/v2/homebrew/core/hello/tags/list?n=1000` with an anonymous token |
| `gl-project-1.json`, `gl-project-2.json` | GitLab's project API: the registry repositories of the project gitlab-org/gitlab-runner, `per_page=10`, pages 1 and 2 (the fixture gives them the `X-Next-Page` and `X-Total` the API sent) |
| `gl-tags.json` | the tags list of gitlab-org/gitlab-runner/ubi-fips-base on registry.gitlab.com, `n=1000`, with an anonymous token |
| `suse-cat-probe.json`, `suse-cat-1.json`, `suse-cat-2.json` | `GET https://registry.opensuse.org/v2/_catalog?n=1`, `?n=2` and the page after it; the fixture leaves out the second page's `Link`, so that the listing ends |
| `suse-tags.json` | `GET https://registry.opensuse.org/v2/benchmark/ltp/devel/containers/opensuse/kirk/tags/list?n=1000` |

## A level the operator does not have (Q-CUR-165)

Answers of 2026-11-24, 08:23 local time, for the unknown levels of the fixture and of `TestR_CUR_007_ALevelTheRegistryDoesNotHaveIsUnknown`
([catalogue_test.go](../../catalogue_test.go)). A `HEAD` of each account answered the status of its `GET`.

| File | Request | Answer |
|---|---|---|
| `hub-ns-guided-traffic.json` | `GET https://hub.docker.com/v2/namespaces/guided-traffic/repositories?page=1&page_size=100` (what the owner's installation asked) | 200, count 0: the listing does not tell an unknown namespace from an empty one |
| `hub-ns-guidedtraffik.json` | `GET https://hub.docker.com/v2/namespaces/guidedtraffik/repositories?page=1&page_size=5` | 200, count 0 |
| `hub-user-guidedtraffik.json` | `GET https://hub.docker.com/v2/users/guidedtraffik` | 404 `User not found`; `/v2/users/guided-traffic` answered the same, and `/v2/orgs/{name}` 404 for both |
| (no body) | `GET https://hub.docker.com/v2/users/guidedtraffic` | 308 to `/v2/orgs/guidedtraffic` (an organization; a user's account answers 200, and `/v2/orgs/{user}` 308 to `/v2/users/{user}`); `/v2/namespaces/{name}` answers 405 for any name |
| `quay-ns-guidedtraffic.json` | `GET https://quay.io/api/v1/repository?namespace=guidedtraffic&public=true` | 200, an empty list |
| `quay-org-guidedtraffic.json`, `quay-user-guidedtraffic.json` | `GET https://quay.io/api/v1/organization/guidedtraffic` and `GET https://quay.io/api/v1/users/guidedtraffic` | 404 each; an organization's account answers 200 at the first (`quay-org-coreos.json`, `coreos`), a user's at the second, so both are asked |
| `gl-project-absent.json` | `GET https://gitlab.com/api/v4/projects/guidedtraffic%2Fabsent/registry/repositories?page=1&per_page=10` | 404 `404 Project Not Found` |

## Tags named by a digest (Q-OCI-353)

For `TestR_OCI_038_ATagNamedByADigestIsAFlagOfItsTagNotAVersion` ([catalogue_test.go](../../catalogue_test.go)):

| File | Request | Cut |
|---|---|---|
| `hub-tags-bitnami-redis.json` | `GET https://hub.docker.com/v2/namespaces/bitnami/repositories/redis/tags?page=1&page_size=100` on 2026-12-19 | `results` to nine rows (`latest`, `latest-metadata`, the `sha256-…` tags of their digests and of one platform's manifest, one `.metadata` tag of a digest no tag names), each to `name`, `full_size`, `last_updated`, `digest` and `images` with `architecture`, `os`, `variant`, `digest`; `count` and `next` as for one page |

## An image's tags in many pages (Q-OCI-355, Q-CUR-299)

For `TestR_OCI_038_AnImagesTagsAreReadOnceAndPagedFromWhatWasRead` and `TestR_CUR_008_AReadTheBudgetStopsAnswersWhatItReadAndReadsOn`
([catalogue_tags_test.go](../../catalogue_tags_test.go)):

| File | Request | Cut |
|---|---|---|
| `ghcr-tags-cosign.json` | `GET https://ghcr.io/v2/sigstore/cosign/cosign/tags/list?n=1000` with an anonymous token on 2026-12-19 (1,000 tags and a `Link` to the next page; `n=10000` answered the same) | `tags` to eleven of them in the order ghcr.io gave: seven commit tags, `v1.6.0` and three `.sig` tags; the test serves them in pages of two with ghcr.io's `Link` |
