Helm neither deprecates nor deletes a version in a chart repository; Quader does both on its screens and through its management API.

- **Deprecate** a version that should no longer be chosen: on the version's page, **Deprecate version**. The index marks it `deprecated: true` and Quader's lists carry the mark; Helm installs it as before and prints nothing. **Undo deprecation** takes it back. A version whose own `Chart.yaml` says it is deprecated stays so.
- **Delete** a version on the repository's pages, with the delete permission, or with `DELETE {{.RegistryURL}}api/charts/<chart>/<version>`. Its provenance file goes with it, and the index drops it. A deleted version comes back only with its own archive, so `Chart.lock` files that name its digest stay true.
