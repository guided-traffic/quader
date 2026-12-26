# Archives of `dart pub publish`

The two archives were written once, on 2026-12-19, by `dart pub publish --to-archive` of the Dart SDK 3.14.4 in the official image
`dart@sha256:d8305614715c7638d847ad57904cd96e4f407363b5cd11984010ec66ab8e0f47` (`linux/arm64`); their pubspecs and files are in them.

| Archive | Package | Command |
|---|---|---|
| `acme_core-1.2.3+4.tar.gz` | a Dart package with a dependency, a dev dependency and `LICENSE` | `dart pub publish --to-archive=acme_core-1.2.3+4.tar.gz` |
| `acme_plugin-0.3.0-dev.1.tar.gz` | a Flutter plugin of three platforms with `MIT-LICENSE.txt` | `dart pub publish --skip-validation --to-archive=acme_plugin-0.3.0-dev.1.tar.gz` |

The plugin's command skips the validation: without a Flutter SDK in the image the client cannot resolve a package that needs one, and the
archive is written the same way after it.

`<archive>.pubspec.json` is `jsonEncode(loadYaml(pubspec.yaml))` of the archive's pubspec in the same image, the program of
[../../pubspec/testdata/README.md](../../pubspec/testdata/README.md); the YAML reader of the SDK's revision writes the same (2026-12-26).
