{{if not .Anonymous}}### Dist-tags

{{if eq .Client "npm"}}`npm dist-tag add <name>@<version> <tag>` sets a tag, `npm dist-tag ls <name>` lists the tags, `npm dist-tag rm <name> <tag>` removes one.{{else if eq .Client "pnpm"}}`pnpm dist-tag add <name>@<version> <tag>` sets a tag, `pnpm dist-tag ls <name>` lists the tags, `pnpm dist-tag rm <name> <tag>` removes one.{{else if eq .Client "yarn"}}`yarn npm tag add <name>@<version> <tag>` sets a tag, `yarn npm tag list <name>` lists the tags, `yarn npm tag remove <name> <tag>` removes one.{{else}}`yarn tag add <name>@<version> <tag>` sets a tag, `yarn tag list <name>` lists the tags, `yarn tag remove <name> <tag>` removes one.{{end}}

Changing a tag needs the deploy permission and, where the package has owners, ownership. `latest` can point to any published version, an older one too, but cannot be removed (`400` `npm_invalid_tag`); a tag named like a version range, such as `1.x`, is refused the same way. A package always has `latest`: when the version it points to is unpublished, `latest` moves to the highest remaining release, and every other tag of that version is removed.

### Unpublish

{{if eq .Client "npm"}}`npm unpublish <name>@<version>` removes one version; `npm unpublish <name> --force` removes the whole package.{{else if eq .Client "pnpm"}}`pnpm unpublish <name>@<version> --force` removes one version.{{else}}Yarn has no unpublish command; use npm or pnpm with the same repository.{{end}} Unpublishing needs the delete permission (deploy alone answers `E403`) and, where the package has owners, ownership. The version is deleted for good and its number never takes other bytes again (`409` `npm_version_unpublished`); no time window applies.{{if and (eq .Class "virtual") (eq .Client "pnpm")}}

pnpm 11 before 11.28.12 and pnpm 12 before 12.20.0 cannot unpublish or deprecate through a virtual repository: they send back the revision of the merged document, which Quader refuses at once with `400` `npm_virtual_rev` and the deployment target's address. Run the command against the deployment target{{if .PublishTarget}}, `{{.PublishTarget}}`,{{end}} instead, or update pnpm: pnpm 10 and the later pnpm 11 and 12 do both through the virtual repository, as npm does.{{end}}

### Deprecate

{{if eq .Client "npm"}}`npm deprecate <name>@<range> "<message>"`{{else if eq .Client "pnpm"}}`pnpm deprecate <name>@<range> "<message>"`{{else}}Yarn has no deprecate command; use npm or pnpm with the same repository, or the version's page in Quader.{{end}}{{if or (eq .Client "npm") (eq .Client "pnpm")}} marks every version in the range; `""` as the message clears it. Installing a deprecated version prints the message; a range picks a version that is not deprecated where one satisfies it. Deprecating needs the deploy permission and, where the package has owners, ownership; a message holds at most 1,024 characters.{{end}}
{{end}}