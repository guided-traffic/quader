Name this repository in the package's `pubspec.yaml`, so that the package never goes to pub.dev by mistake:

```yaml
publish_to: {{.RegistryURL}}
```

`{{.Client}} pub publish` packs the project and publishes it; `--dry-run` only checks it, and a CI job adds `--force` to skip the question. Quader reads the archive whole and checks its name, version and dependencies before anything is stored. The same archive again is accepted; another archive of a published version is refused with `409`.{{if eq .Class "virtual"}} The virtual repository passes the publish to its deployment target.{{end}}

**Upload package** on the repository's page takes an archive (`.tar.gz`) too, with the same checks.
