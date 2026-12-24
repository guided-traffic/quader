import { curlOf } from './repository-model';

/** The words a POSIX shell makes of a command of plain text, single quotes and backslashes: all curlOf writes. */
function shellWords(command: string): string[] {
  const words: string[] = [];
  let word: string | null = null;
  for (let i = 0; i < command.length; i++) {
    const c = command.charAt(i);
    if (c === "'") {
      const end = command.indexOf("'", i + 1);
      if (end < 0) throw new Error('a quote is not closed');
      word = (word ?? '') + command.slice(i + 1, end);
      i = end;
    } else if (c === '\\') {
      i++;
      if (command.charAt(i) !== '\n') word = (word ?? '') + command.charAt(i);
    } else if (c === ' ' || c === '\n') {
      if (word !== null) words.push(word);
      word = null;
    } else if (/[A-Za-z0-9_-]/.test(c)) {
      word = (word ?? '') + c;
    } else {
      throw new Error(`${c} stands outside the quotes`);
    }
  }
  return word === null ? words : [...words, word];
}

describe('curlOf', () => {
  it('R-UI-080 writes the URL, every header and the body as one shell word each, whatever they hold', () => {
    const url = "https://q.example.com/api/v1/projects/a'; echo b; '/repositories";
    const header = "If-Match: \"it's\"";
    const body = { description: "it's $(id)" };
    expect(shellWords(curlOf('PATCH', url, body, [header]))).toEqual([
      'quader_curl', '--fail', '-X', 'PATCH', url,
      '-H', 'Content-Type: application/merge-patch+json', '-H', header,
      '--data', JSON.stringify(body, null, 2),
    ]);
  });

  it('R-UI-080 keeps the plain command as it reads', () => {
    expect(curlOf('POST', 'https://q.example.com/api/v1/projects/web/repositories', { key: 'npm' }, ['Idempotency-Key: <a fresh UUID>'])).toBe(
      "quader_curl --fail -X POST 'https://q.example.com/api/v1/projects/web/repositories' \\\n" +
        "  -H 'Content-Type: application/json' \\\n  -H 'Idempotency-Key: <a fresh UUID>' \\\n" +
        '  --data \'{\n  "key": "npm"\n}\'',
    );
  });
});
