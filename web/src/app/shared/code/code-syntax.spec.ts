import { KEEP_MAX, breakPieces, commandLines, highlight, isAddress, keepsTogether, overlay } from './code-syntax';

const kinds = (content: string, language: Parameters<typeof highlight>[1], marks: Parameters<typeof highlight>[2] = []) =>
  highlight(content, language, marks).map((l) => l.segments.filter((s) => s.text.trim() !== '').map((s) => `${s.kind}:${s.text}`));

describe('code syntax (R-UI-121)', () => {
  it('R-UI-121 a line is the snippet\'s text, piece for piece: the segments join to it, in every language', () => {
    const samples: [string, Parameters<typeof highlight>[1]][] = [
      ['registry=https://q/api/npm/w/r/\n//q/api/npm/w/r/:_authToken=${QUADER_TOKEN}\n', 'ini'],
      ['npmScopes:\n  acme:\n    npmRegistryServer: "https://q/"\n# note\n', 'yaml'],
      ['<?xml version="1.0"?>\n<add key="quader" value="https://q/v3/index.json" />\n', 'xml'],
      ['{"auths": {"q": {"password": "x"}}}', 'json'],
      ["printf '%s' \"${QUADER_TOKEN}\" | docker login q/w/r --username quader --password-stdin\n", 'shell'],
      ['nuget sources add -Name quader ^\n  -Password %QUADER_TOKEN%\n', 'cmd'],
      ['$env:X = "$env:QUADER_TOKEN"\n', 'powershell'],
      ['import os\nos.environ["HF_TOKEN"] = f"{x}"  # note\n"""\nkept ${QUADER_TOKEN}\n"""\n', 'python'],
    ];
    for (const [content, language] of samples) {
      const lines = highlight(content, language, [{ text: '${QUADER_TOKEN}', kind: 'token' }]);
      expect(lines.map((l) => l.segments.map((s) => s.text).join('')).join('\n'), language).toBe(content.replace(/\n$/, ''));
    }
  });

  it('R-UI-121 a command colours its command, flags, strings and addresses; a file its keys and values', () => {
    expect(kinds('npm publish --registry https://q/api/npm/w/r/\n', 'shell')).toEqual([
      ['command:npm', 'plain:publish', 'flag:--registry', 'url:https://q/api/npm/w/r/'],
    ]);
    expect(kinds('registry=https://q/api/npm/w/r/\n', 'ini')).toEqual([['key:registry', 'punct:=', 'url:https://q/api/npm/w/r/']]);
    expect(kinds('  - name: <package>\n', 'yaml', [{ text: '<package>', kind: 'value' }])).toEqual([['punct:- ', 'key:name', 'punct::', 'value:<package>']]);
    expect(kinds('<add key="quader" />\n', 'xml')).toEqual([['punct:<', 'command:add', 'key:key', 'punct:=', 'string:"quader"', 'punct:/>']]);
    expect(kinds('$env:X = "y"\n', 'powershell')[0]?.[0]).toBe('variable:$env:X');
    expect(kinds('set X=%QUADER_TOKEN%\n', 'cmd')).toEqual([['command:set', 'variable:X', 'punct:=', 'variable:%QUADER_TOKEN%']]);
  });

  it('R-UI-121 what follows a YAML value as a comment is coloured as one, and a # inside a value is the value\'s', () => {
    const lines: [string, string[]][] = [
      ['if: "a # b"   # why', ['key:if', 'punct::', 'string:"a # b"', 'comment:# why']],
      ['if: "say \\"a\\" # b" # why', ['key:if', 'punct::', 'string:"say \\"a\\" # b"', 'comment:# why']],
      ["  - 'it''s # b' # why", ['punct:- ', "string:'it''s # b'", 'comment:# why']],
      ['image: x   # example', ['key:image', 'punct::', 'plain:x', 'comment:# example']],
      ['url: http://h/#a', ['key:url', 'punct::', 'url:http://h/#a']],
      ['url: http://h/#a # why', ['key:url', 'punct::', 'url:http://h/#a', 'comment:# why']],
      ['stages: # why', ['key:stages', 'punct::', 'comment:# why']],
      // An open quote, and a quoted text that goes on after its end, are one string to the end of the line.
      ['if: "a # b', ['key:if', 'punct::', 'string:"a # b']],
      ['"a" b # c', ['string:"a" b # c']],
    ];
    for (const [line, want] of lines) {
      expect(kinds(line, 'yaml'), line).toEqual([want]);
      expect(highlight(line, 'yaml', [])[0]?.segments.map((s) => s.text).join(''), line).toBe(line);
    }
    // In an INI file a # after a value is part of the value.
    expect(kinds('registry=x # y', 'ini')[0]?.some((s) => s.startsWith('comment:'))).toBe(false);
  });

  it('R-UI-121 a Python script colours its keywords, strings, comments, the name of a call and a keyword argument', () => {
    const marks = [{ text: 'acme/my-dataset', kind: 'value' as const }];
    const script = 'from datasets import load_dataset\ndataset = load_dataset("csv", data_files="t.csv", revision=None)\ndataset.push_to_hub("acme/my-dataset")\n';
    expect(kinds(script, 'python', marks)).toEqual([
      ['keyword:from', 'plain:datasets', 'keyword:import', 'plain:load_dataset'],
      [
        'plain:dataset', 'punct:=', 'function:load_dataset', 'punct:(', 'string:"csv"', 'punct:,', 'key:data_files', 'punct:=', 'string:"t.csv"',
        'punct:,', 'key:revision', 'punct:=', 'keyword:None', 'punct:)',
      ],
      ['plain:dataset', 'punct:.', 'function:push_to_hub', 'punct:(', 'string:"', 'value:acme/my-dataset', 'string:"', 'punct:)'],
    ]);
    // A comparison and an assignment outside a call are no keyword arguments; a comment and a prefixed string are one piece each.
    expect(kinds('x = 1 if a == b else 2  # why\nprint(rb\'\\x00\', end="")\n', 'python')).toEqual([
      ['plain:x', 'punct:=', 'plain:1', 'keyword:if', 'plain:a', 'punct:==', 'plain:b', 'keyword:else', 'plain:2', 'comment:# why'],
      ['function:print', 'punct:(', "string:rb'\\x00'", 'punct:,', 'key:end', 'punct:=', 'string:""', 'punct:)'],
    ]);
    // A triple-quoted string is a string over every line it spans, and the code after its end is read again.
    expect(kinds('s = """a\n# b\nc""" + f(x)\n', 'python')).toEqual([
      ['plain:s', 'punct:=', 'string:"""a'],
      ['string:# b'],
      ['string:c"""', 'punct:+', 'function:f', 'punct:(', 'plain:x', 'punct:)'],
    ]);
    // An address in a string breaks after its slashes, as a shell's does.
    const [endpoint] = highlight('os.environ["HF_ENDPOINT"] = "https://q/api/huggingface/ml/data"\n', 'python');
    expect(endpoint!.segments.find((s) => s.text.startsWith('"https'))?.pieces).toEqual(['"https:/', '/', 'q/', 'api/', 'huggingface/', 'ml/', 'data"']);
  });

  it('R-UI-121 the marks the server names are laid over the colours: the token\'s reference and the reader\'s values, wherever they stand', () => {
    const lines = highlight("docker tag myapp:1.0 q/w/r/myapp:1.0\nprintf '%s' \"${QUADER_TOKEN}\" | x\n", 'shell', [
      { text: 'myapp:1.0', kind: 'value' },
      { text: '${QUADER_TOKEN}', kind: 'token' },
    ]);
    expect(lines[0]!.segments.filter((s) => s.kind === 'value').map((s) => s.text)).toEqual(['myapp:1.0', 'myapp:1.0']);
    // Inside a quoted string the reference is one mark, the quotes stay strings.
    expect(lines[1]!.segments.filter((s) => s.text.trim() !== '').map((s) => `${s.kind}:${s.text}`)).toEqual([
      'command:printf',
      "string:'%s'",
      'string:"',
      'token:${QUADER_TOKEN}',
      'string:"',
      'punct:|',
      'command:x',
    ]);
    // A mark inside a longer one does not cut it.
    expect(overlay([{ text: 'a <package>.tgz b', kind: 'plain', keep: false, pieces: [] }], [
      { text: '<package>', kind: 'value' },
      { text: '<package>.tgz', kind: 'value' },
    ]).map((s) => s.text)).toEqual(['a ', '<package>.tgz', ' b']);
  });

  it('R-UI-121 R-UI-124 a placeholder in an XML value stays part of the value, and a class guide\'s address is one mark', () => {
    const mark = [{ text: '<project>/<repository>', kind: 'value' as const }];
    const nonBlank = (l: { segments: readonly { kind: string; text: string }[] }) =>
      l.segments.filter((s) => s.text.trim() !== '').map((s) => `${s.kind}:${s.text}`);
    const [config] = highlight('<add key="quader" value="https://q/api/nuget/<project>/<repository>/v3/index.json" protocolVersion="3" />\n', 'xml', mark);
    expect(nonBlank(config!)).toEqual([
      'punct:<', 'command:add', 'key:key', 'punct:=', 'string:"quader"', 'key:value', 'punct:=',
      'string:"https://q/api/nuget/', 'value:<project>/<repository>', 'string:/v3/index.json"', 'key:protocolVersion', 'punct:=', 'string:"3"', 'punct:/>',
    ]);
    // Maven's element <repository> is no mark; the address in its <url> is.
    const [element, url] = highlight('<repository>\n<url>https://q/api/maven/<project>/<repository>/</url>\n', 'xml', mark);
    expect(element!.segments.some((s) => s.kind === 'value')).toBe(false);
    expect(url!.segments.filter((s) => s.kind === 'value').map((s) => s.text)).toEqual(['<project>/<repository>']);
    expect(kinds('<PackageReference Include="<package>" />\n', 'xml')).toEqual([
      ['punct:<', 'command:PackageReference', 'key:Include', 'punct:=', 'string:"<package>"', 'punct:/>'],
    ]);
  });

  it('R-UI-125 an XML element\'s text may start a new row after its tag, and an address in it breaks after its slashes', () => {
    const breaks = (l: { segments: readonly { text: string; breakBefore?: true; pieces: readonly string[] }[] }) =>
      l.segments.filter((s) => s.breakBefore).map((s) => s.pieces);
    const [url, profile, nested] = highlight(
      '      <url>https://q/api/maven/web/maven-local/</url>\n    <activeProfile>quader</activeProfile>\n<snapshots><enabled>true</enabled></snapshots>\n',
      'xml',
    );
    expect(breaks(url!)).toEqual([['https:/', '/', 'q/', 'api/', 'maven/', 'web/', 'maven-local/']]);
    expect(url!.segments.find((s) => s.breakBefore)?.kind).toBe('url');
    expect(breaks(profile!)).toEqual([['quader']]);
    expect(breaks(nested!)).toEqual([['true']]);
    // The indentation, the tags and an attribute's value keep their breaks; a mark keeps its place and the break before the address.
    const [config] = highlight('    <add key="quader" value="https://q/api/nuget/<project>/<repository>/v3/index.json" />\n', 'xml');
    expect(config!.segments.some((s) => s.breakBefore)).toBe(false);
    const [guide] = highlight('<url>https://q/api/maven/<project>/<repository>/</url>\n', 'xml', [{ text: '<project>/<repository>', kind: 'value' }]);
    expect(guide!.segments.filter((s) => s.text.trim() !== '').map((s) => `${s.breakBefore ? '|' : ''}${s.kind}:${s.text}`)).toEqual([
      'punct:<', 'command:url', 'punct:>', '|url:https://q/api/maven/', 'value:<project>/<repository>', '|plain:/', 'punct:</', 'command:url', 'punct:>',
    ]);
  });

  it('R-UI-121 a terminal prompts a command once: not on a continued line, a here-document, a block or a comment', () => {
    const prompts = (content: string, language: 'shell' | 'powershell' | 'cmd') => commandLines(content.split('\n'), language).map((l) => l.prompt);
    expect(prompts('a \\\n  --b\nc', 'shell')).toEqual(['$', '', '$']);
    // After a pipe that ends a line, the continued line starts with a command.
    const piped = highlight("printf 'x' | \\\n  kubectl create secret\n", 'shell')[1]!.segments.filter((s) => s.text.trim() !== '');
    expect(piped[0]).toMatchObject({ kind: 'command', text: 'kubectl' });
    expect(prompts('f() {\n  curl - <<EOF\nheader = "x"\nEOF\n}\nf --fail', 'shell')).toEqual(['$', '', '', '', '', '$']);
    // A function whose body is a subshell (wget's, Q-GENERIC-13) is one command too; a ")" inside it closes nothing early.
    expect(prompts('f() (\n  c=$(mktemp) || exit\n  cat > "$c" <<EOF\nh = x\nEOF\n  wget "$@"\n)\nf --fail', 'shell')).toEqual(['$', '', '', '', '', '', '', '$']);
    // A loop whose body is on lines of its own (the Terraform provider's publish) is one command; a condition on one line opens nothing.
    expect(prompts('set --\nfor f in a b; do\n  if [ -e "$f" ]; then set -- "$@" "$f"; fi\ndone\ncurl "$@"', 'shell')).toEqual(['$', '$', '', '', '$']);
    expect(prompts('if [ -n "$x" ]; then\n  a\nfi\nb', 'shell')).toEqual(['$', '', '', '$']);
    // A here-document read into a variable (code-server's gallery, formats/vsx.md R-VSX-024) is one command to its `)`.
    expect(prompts('G=$(cat <<EOF\n{\n  "a": "b"\n}\nEOF\n)\nexport G', 'shell')).toEqual(['$', '', '', '', '', '', '$']);
    expect(prompts('# only a comment', 'shell')).toEqual(['']);
    expect(prompts('a `\n  -b', 'powershell')).toEqual(['PS>', '']);
    expect(prompts('a ^\n  -b\nREM note', 'cmd')).toEqual(['>', '', '']);
    expect(highlight('x', 'ini')[0]!.prompt).toBe('');
  });

  it('R-UI-125 the wrap rule: a flag, a mark and a token\'s reference never break inside; an address breaks after its slashes', () => {
    expect(keepsTogether('flag', '--password-stdin')).toBe(true);
    expect(keepsTogether('value', '<package>')).toBe(true);
    expect(keepsTogether('token', '${QUADER_TOKEN}')).toBe(true);
    expect(keepsTogether('url', 'https://q/')).toBe(false);
    // A word stays whole; the line breaks at its spaces.
    expect(keepsTogether('plain', '.dockerconfigjson=/dev/stdin')).toBe(true);
    expect(keepsTogether('plain', ' ')).toBe(false);
    expect(keepsTogether('string', "'%s'")).toBe(false);
    // A token written into the snippet (57 characters) may break, or it would push the window past a phone's width.
    expect(keepsTogether('token', 'qdr_pat_' + 'x'.repeat(49))).toBe(false);
    expect(keepsTogether('flag', '-'.repeat(KEEP_MAX + 1))).toBe(false);
    expect(breakPieces('url', 'https://q/api/npm/web-frontend/npm-internal/')).toEqual(['https:/', '/', 'q/', 'api/', 'npm/', 'web-frontend/', 'npm-internal/']);
    expect(breakPieces('url', "'https://q/upload/a.deb?d=s&c=m'")).toEqual(["'https:/", '/', 'q/', 'upload/', 'a.deb?', 'd=s&', "c=m'"]);
    expect(breakPieces('flag', '--tag')).toEqual(['--tag']);
    // The flag after a space is one segment: the line breaks before "--", never after it.
    const tag = highlight('docker buildx build --platform linux/amd64 --tag q/w/r/myapp:1.0 --push .\n', 'shell')[0]!.segments;
    expect(tag.filter((s) => s.kind === 'flag').map((s) => [s.text, s.keep])).toEqual([
      ['--platform', true],
      ['--tag', true],
      ['--push', true],
    ]);
  });

  it('R-UI-121 an address is a scheme, a host with a port or a path', () => {
    expect(['https://q/', 'localhost:4200/w/r', '/etc/apt/keyrings', './a.tgz', '~/.netrc', 'quader.example.com/w/r'].every(isAddress)).toBe(true);
    expect(['quader', 'install', 'linux/amd64,linux/arm64'].some(isAddress)).toBe(false);
  });
});
