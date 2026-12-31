# YAML documents as Dart reads them

`dartyaml.json` lists YAML documents, each with `json`, the `jsonEncode` of what `loadYaml` of Dart's YAML reader read, or `error`, the type
of what either threw. The reader is the one the Dart SDK 3.14.4 builds its `pub` with: the package `yaml` in `pkgs/yaml` of
[dart-lang/tools](https://github.com/dart-lang/tools) at `d87eaf7946e7939592c876ea6fb2fa1d72929efe`, the `tools_rev` of the SDK's `DEPS`
(its version there is 3.2.0-wip). Both runs were made by the program below with `dart run bin/yaml2json.dart <cases>` over a JSON list of
documents, in the official image `dart@sha256:d8305614715c7638d847ad57904cd96e4f407363b5cd11984010ec66ab8e0f47` (`linux/arm64`):

| Run | `yaml` in the program's pubspec | Documents |
|---|---|---|
| 2026-12-19 | `3.1.3` from pub.dev | 296, and the `<archive>.pubspec.json` files of [../../archive/testdata](../../archive/testdata/README.md) |
| 2026-12-26 | the revision above, `git: {url: https://github.com/dart-lang/tools, ref: <revision>, path: pkgs/yaml}`, read from a checkout of it | the 296, those added for what changed between the two and for what the YAML module reads otherwise (Q-PUB-2421), and the two archives' pubspecs |

The file is the second run, one document per line, and after it 12 documents of flow collections and anchors, read on 2026-12-31 by the
reader compiled into that image's SDK: `error` is what `dart pub get --offline` answered of a `pubspec.yaml` that holds the document, `json`
what a build hook got of it as `hooks.user_defines`. When the Dart image's pin moves, both runs are made again
([developer/pub.md](../../../../../docs/developer/pub.md#the-pubspecs-reader)).

## Flow collections

On 2026-12-31 every flow collection of these sets was given to Quader's reader as the value of a key, beside an anchor `&x`, and every one it
read to the SDK's reader through `hooks.user_defines`. Neither set holds one the two read apart (Q-PUB-29530).

| Between the brackets | Tokens | Collections | Read by Quader |
|---|---|---|---|
| at most 6 of 16 | `a`, `"a"`, `:`, `: `, `,`, `? `, `-`, `[`, `]`, `{`, `}`, a line feed, a space, `!`, `&x `, `*x` | 35,791,394 | 814,052 |
| at most 4 of 34 | these with `&x` for `&x `, and `'b'`, `?`, `- `, a tab, `#`, ` # c` with a line feed, `!x`, `!!str `, `&y `, `1`, a pipe, `>`, `%`, `@`, `\`, a carriage return, `~`, `é` | 2,753,662 | 385,682 |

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
}
```
