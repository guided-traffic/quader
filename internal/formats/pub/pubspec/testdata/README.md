# What yaml 3.1.3 makes of YAML

`yaml313.json` lists YAML documents, each with `json`, the `jsonEncode` of what yaml 3.1.3's `loadYaml` read, or `error`, the type of what
either threw. It was written once, on 2026-12-19, in the official image
`dart@sha256:d8305614715c7638d847ad57904cd96e4f407363b5cd11984010ec66ab8e0f47` (Dart SDK 3.14.4, `linux/arm64`) by the program below,
with `yaml: 3.1.3` in its pubspec and `dart pub get` against pub.dev, in two runs of `dart run bin/yaml2json.dart <cases> [<pubspec>…]`,
each over a JSON list of documents; their outputs were joined and written one document per line. The first run also wrote the
`<archive>.pubspec.json` files of [../../archive/testdata](../../archive/testdata/README.md).

```dart
// Reads a JSON list of YAML documents and writes, for each, jsonEncode(loadYaml(doc)) or the error loadYaml or jsonEncode raised.
import 'dart:convert';
import 'dart:io';
import 'package:yaml/yaml.dart';

void main(List<String> args) {
  final docs = (jsonDecode(File(args[0]).readAsStringSync()) as List).cast<String>();
  final out = <Map<String, String>>[];
  for (final d in docs) {
    try {
      out.add({'yaml': d, 'json': jsonEncode(loadYaml(d))});
    } catch (e) {
      out.add({'yaml': d, 'error': e.runtimeType.toString()});
    }
  }
  stdout.write(const JsonEncoder.withIndent(' ').convert(out));
  if (args.length > 1) {
    for (final f in args.sublist(1)) {
      File('$f.json').writeAsStringSync(jsonEncode(loadYaml(File(f).readAsStringSync())));
    }
  }
}
```
