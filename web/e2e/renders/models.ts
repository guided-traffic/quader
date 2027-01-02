import { createHash } from 'node:crypto';
import { crc32, deflateSync } from 'node:zlib';
import { ServerResponse, createServer } from 'node:http';
import { AddressInfo } from 'node:net';
import { APIRequestContext, APIResponse } from '@playwright/test';
import { edge } from './paths';

/*
 * The Hugging Face model of the renders (formats/huggingface.md R-HF-014): a stub of the Hub on this machine's loopback, which the
 * profile's egress policy lets a remote reach (deploy/ui-dev/config.sh), and the requests of a client through the remote hf-models
 * that store three commits of one model. The seed reaches no public upstream: the stub answers only while the seed fills the remote,
 * and the remote fetches nothing in the background (its downloadOnProbe is off).
 *
 *   main       the newest commit: twenty-two files, of which the remote holds the small ones, so its size is held of its declared size;
 *              its card shows the one of its two images the remote holds, and the other's alternative text (R-HF-018)
 *   quantized  a branch of four files, every one held, one of them a GGUF file in LFS
 *   v1.0       a tag of three files, every one held
 *
 * The same remote reads a dataset of the stub (formats/huggingface.md R-HF-047, R-HF-049), the package datasets/acme/support-tickets:
 *
 *   main                  the newest commit: its dataset card (a licence, two tasks, the rows), held, and its two splits in Parquet,
 *                         one of them held
 *   formerly main         the commit main named before it moved on: stored through main, every file held
 *   parquet conversion    the Hub's convert ref refs/convert/parquet: the splits as the Hub converted them, every one held
 */

/** The model's ID, its remote, and the project that holds the remote. */
export const model = { id: 'acme/support-chat-1b', key: 'hf-models' } as const;

/**
 * The stub's port: the dev server's plus 57, one per instance of the profile (instance 1: 4257), so that the remote's stored URL names
 * the same stub on every seed of an instance.
 */
export const hubPort = Number(new URL(edge).port || '443') + 57;
export const hubUrl = `http://127.0.0.1:${hubPort}/`;

interface StubFile {
  readonly path: string;
  /** The bytes the stub serves; null for a large file the stub declares and never serves. */
  readonly content: Buffer | null;
  /** The size the listing declares: the content's, or a large file's. */
  readonly size: number;
  /** Whether the file is in LFS: its listing entry names a SHA-256. */
  readonly lfs: boolean;
}

const text = (path: string, body: string): StubFile => ({ path, content: Buffer.from(body), size: Buffer.byteLength(body), lfs: false });
/** A file in LFS whose bytes the stub serves: pseudo-random bytes of a seed of the path, so a second seed serves the same file. */
const small = (path: string, size: number): StubFile => {
  const content = Buffer.alloc(size);
  let x = 2463534242 ^ [...path].reduce((n, c) => (n * 31 + c.charCodeAt(0)) >>> 0, 7);
  for (let i = 0; i < size; i++) {
    x ^= x << 13;
    x ^= x >>> 17;
    x ^= x << 5;
    content[i] = x & 0xff;
  }
  return { path, content, size, lfs: true };
};
const large = (path: string, size: number): StubFile => ({ path, content: null, size, lfs: true });
/** A file in LFS whose bytes are given. */
const stored = (path: string, content: Buffer): StubFile => ({ path, content, size: content.length, lfs: true });

/** A PNG of a bar chart, one bar per value from 0 to 1, in blue on white: an image of the card the remote stores (R-HF-018). */
function barChart(values: readonly number[], width = 360, height = 120): Buffer {
  const chunk = (type: string, data: Buffer): Buffer => {
    const body = Buffer.concat([Buffer.from(type, 'latin1'), data]);
    const out = Buffer.alloc(body.length + 8);
    out.writeUInt32BE(data.length, 0);
    body.copy(out, 4);
    out.writeUInt32BE(crc32(body), body.length + 4);
    return out;
  };
  const header = Buffer.alloc(13);
  header.writeUInt32BE(width, 0);
  header.writeUInt32BE(height, 4);
  header.set([8, 2, 0, 0, 0], 8); // 8 bits, RGB, no interlace
  const step = Math.floor(width / values.length);
  const rows = Buffer.alloc((width * 3 + 1) * height, 0xff);
  for (let y = 0; y < height; y++) {
    rows[y * (width * 3 + 1)] = 0; // the row's filter: none
    for (let x = 0; x < width; x++) {
      const v = values[Math.floor(x / step)] ?? 0;
      if (x % step < step - 8 && height - y <= v * (height - 8)) rows.set([0x25, 0x63, 0xeb], y * (width * 3 + 1) + 1 + x * 3);
    }
  }
  return Buffer.concat([
    Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]),
    chunk('IHDR', header),
    chunk('IDAT', deflateSync(rows)),
    chunk('IEND', Buffer.alloc(0)),
  ]);
}

const config = JSON.stringify({ architectures: ['LlamaForCausalLM'], hidden_size: 2048, num_hidden_layers: 22, vocab_size: 32000 }, null, 2);
/**
 * The model card (formats/huggingface.md R-HF-018, R-HF-019): a front matter the pages show three facts of, and a body as the Hub's
 * cards are written: a heading, prose, a list, a table, a code block, an image on the Hub, which the README shows as a link, and two
 * images of the commit: the one the remote holds shows from its stored file, the other as its alternative text.
 */
const readme = [
  '---',
  'license: apache-2.0',
  'base_model: acme/support-base-1b',
  'pipeline_tag: text-generation',
  'library_name: transformers',
  'language:',
  '- en',
  '- de',
  'tags:',
  '- chat',
  '- support',
  '---',
  '',
  '# support-chat-1b',
  '',
  'A small model for the first answer of a support chat: it greets, asks for the order number and hands over to a person.',
  '',
  '![Answer quality by model size](https://huggingface.co/acme/support-chat-1b/resolve/main/quality.png)',
  '',
  '## Use',
  '',
  '```python',
  'from transformers import pipeline',
  '',
  'chat = pipeline("text-generation", model="acme/support-chat-1b")',
  'print(chat("Where is my parcel?")[0]["generated_text"])',
  '```',
  '',
  '## Evaluation',
  '',
  '![First-answer accuracy by week](images/accuracy.png)',
  '',
  '![Hand-over rate by week](images/handover.png)',
  '',
  '| Benchmark | Score |',
  '|---|---|',
  '| first-answer accuracy | 0.81 |',
  '| hand-over precision | 0.93 |',
  '',
  '## Limits',
  '',
  '- English and German only.',
  '- Not for medical, legal or financial advice.',
  '',
].join('\n');
const attributes = '*.gguf filter=lfs diff=lfs merge=lfs -text\n*.safetensors filter=lfs diff=lfs merge=lfs -text\n*.onnx filter=lfs diff=lfs merge=lfs -text\n';

/**
 * The files of each commit, by its ref; the first of each list's held files are what the seed fetches. A commit of the kind `pinned` is
 * named by no ref: a client fetched it by its hash. A ref that `movedTo` another commit names that one in the refs, so the commit stored
 * through it is named by no ref now ("formerly preview", R-UI-283). `modified` is the upstream's date of the commit, its model info's
 * `lastModified`.
 */
const commits: readonly {
  readonly ref: string;
  readonly kind: 'branch' | 'tag' | 'pinned';
  readonly files: readonly StubFile[];
  readonly held: readonly string[];
  readonly modified: string;
  readonly movedTo?: string;
}[] = [
  {
    ref: 'main',
    kind: 'branch',
    files: [
      text('.gitattributes', attributes),
      text('README.md', readme),
      text('config.json', config),
      text('generation_config.json', '{\n  "max_new_tokens": 512,\n  "temperature": 0.7\n}\n'),
      text('tokenizer_config.json', '{\n  "model_max_length": 4096,\n  "padding_side": "left"\n}\n'),
      text('special_tokens_map.json', '{\n  "bos_token": "<s>",\n  "eos_token": "</s>"\n}\n'),
      text('chat_template.jinja', '{% for message in messages %}{{ message.role }}: {{ message.content }}\n{% endfor %}'),
      text('LICENSE', 'Apache License, Version 2.0\n'),
      stored('images/accuracy.png', barChart([0.62, 0.7, 0.74, 0.79, 0.81, 0.81])),
      stored('images/handover.png', barChart([0.88, 0.9, 0.93])),
      text('adapter/adapter_config.json', '{\n  "r": 16,\n  "lora_alpha": 32\n}\n'),
      small('tokenizer.json', 18_432),
      large('model.safetensors', 2_200_119_864),
      large('onnx/model.onnx', 4_400_841_216),
      large('onnx/model_quantized.onnx', 1_104_216_064),
      large('gguf/support-chat-1b-F16.gguf', 2_201_017_344),
      large('gguf/support-chat-1b-Q8_0.gguf', 1_169_806_592),
      large('gguf/support-chat-1b-Q5_K_M.gguf', 782_405_376),
      large('gguf/support-chat-1b-Q4_K_M.gguf', 667_815_168),
      large('gguf/support-chat-1b-Q3_K_M.gguf', 548_405_504),
      large('gguf/support-chat-1b-Q2_K.gguf', 432_131_840),
      // A name as long as a quantiser's: the trail of the version page and the file's row (R-UI-215).
      large('gguf/support-chat-1b-instruct-v2-2026-12-release-candidate-imatrix-calibrated-Q4_K_M.gguf', 667_815_168),
    ],
    held: [
      '.gitattributes',
      'README.md',
      'config.json',
      'generation_config.json',
      'tokenizer_config.json',
      'special_tokens_map.json',
      'chat_template.jinja',
      'LICENSE',
      'tokenizer.json',
      'images/accuracy.png',
    ],
    modified: '2026-12-01T09:30:00.000Z',
  },
  {
    ref: 'quantized',
    kind: 'branch',
    files: [text('.gitattributes', attributes), text('README.md', readme), text('config.json', config), small('gguf/support-chat-1b-Q2_K.gguf', 65_536)],
    held: ['.gitattributes', 'README.md', 'config.json', 'gguf/support-chat-1b-Q2_K.gguf'],
    modified: '2026-11-28T16:05:00.000Z',
  },
  {
    ref: 'v1.0',
    kind: 'tag',
    files: [text('README.md', readme), text('config.json', config.replace('22', '16')), small('model.safetensors', 24_576)],
    held: ['README.md', 'config.json', 'model.safetensors'],
    modified: '2026-11-20T08:00:00.000Z',
  },
  {
    ref: 'preview',
    kind: 'branch',
    files: [text('README.md', readme), text('config.json', config.replace('2048', '1536'))],
    held: ['README.md', 'config.json'],
    modified: '2026-11-25T12:40:00.000Z',
    movedTo: 'preview-2',
  },
  {
    ref: 'pinned',
    kind: 'pinned',
    files: [text('README.md', readme), text('config.json', config.replace('32000', '32768'))],
    held: ['README.md', 'config.json'],
    modified: '2026-11-12T10:15:00.000Z',
  },
];

/** A commit's hash: derived from its ref, so every seed names the same three. */
const commitOf = (ref: string): string => createHash('sha1').update(`support-chat-1b ${ref}`).digest('hex');
/** A file's git blob ID, as git and the Hub name a file in git. */
const blobId = (content: Buffer): string => createHash('sha1').update(`blob ${content.length}\0`).update(content).digest('hex');
/** The git object of a file in LFS is its pointer; its ID is derived from the path, which nothing checks. */
const pointerId = (path: string, size: number): string => createHash('sha1').update(`pointer ${path} ${size}`).digest('hex');
const sha256 = (f: StubFile): string =>
  f.content ? createHash('sha256').update(f.content).digest('hex') : createHash('sha256').update(`large ${f.path} ${f.size}`).digest('hex');

/** A commit's listing as the Hub's tree answers it with `recursive=true`: its folders and its files. */
function listing(files: readonly StubFile[]): unknown[] {
  const folders = [...new Set(files.flatMap((f) => (f.path.includes('/') ? [f.path.slice(0, f.path.lastIndexOf('/'))] : [])))];
  return [
    ...folders.map((path) => ({ type: 'directory', oid: createHash('sha1').update(`tree ${path}`).digest('hex'), size: 0, path })),
    ...files.map((f) =>
      f.lfs
        ? { type: 'file', oid: pointerId(f.path, f.size), size: f.size, path: f.path, lfs: { oid: sha256(f), size: f.size, pointerSize: 134 } }
        : { type: 'file', oid: blobId(f.content!), size: f.size, path: f.path },
    ),
  ];
}

/** Starts the stub of the Hub on {@link hubPort}; the caller closes it. */
function startHub(): Promise<{ close: () => Promise<void> }> {
  const base = `/api/models/${model.id}`;
  const datasetBase = `/api/datasets/${dataset.id}`;
  const info = (c: (typeof commits)[number]) => ({
    _id: '6750e1',
    id: model.id,
    modelId: model.id,
    sha: commitOf(c.ref),
    private: false,
    gated: false,
    lastModified: c.modified,
  });
  const server = createServer((req, res) => {
    const path = decodeURIComponent(new URL(req.url ?? '/', hubUrl).pathname);
    const json = (body: unknown): void => {
      res.writeHead(200, { 'Content-Type': 'application/json' }).end(JSON.stringify(body));
    };
    if (path === base) return json(info(commits[0]!));
    if (path === datasetBase || path.startsWith(`${datasetBase}/`) || path.startsWith(`/datasets/${dataset.id}/resolve/`)) return serveDataset(path, json, res);
    // Another model is unknown to the Hub, which answers 401 RepoNotFound: the shadowing check of the local model's create (seedLocalModel)
    // reads it as a model the remote does not serve (formats/huggingface.md R-HF-022).
    if (path.startsWith('/api/models/') && path !== base && !path.startsWith(`${base}/`)) {
      res.writeHead(401, { 'Content-Type': 'application/json', 'X-Error-Code': 'RepoNotFound' }).end('{"error":"Repository not found"}');
      return;
    }
    if (path.startsWith(`${base}/revision/`)) {
      const ref = path.slice(`${base}/revision/`.length);
      const c = commits.find((x) => x.ref === ref || commitOf(x.ref) === ref);
      return c ? json(info(c)) : void res.writeHead(404).end();
    }
    if (path === `${base}/refs`) {
      const refs = (kind: string) =>
        commits
          .filter((c) => c.kind === kind)
          .map((c) => ({ name: c.ref, ref: `refs/${kind === 'tag' ? 'tags' : 'heads'}/${c.ref}`, targetCommit: commitOf(c.movedTo ?? c.ref) }));
      return json({ branches: refs('branch'), tags: refs('tag'), converts: [] });
    }
    if (path.startsWith(`${base}/tree/`)) {
      const c = commits.find((x) => commitOf(x.ref) === path.slice(`${base}/tree/`.length));
      return c ? json(listing(c.files)) : void res.writeHead(404).end();
    }
    const resolve = /^\/(.+?\/.+?)\/resolve\/([0-9a-f]{40})\/(.+)$/.exec(path);
    const file = resolve && resolve[1] === model.id ? commits.find((x) => commitOf(x.ref) === resolve[2])?.files.find((f) => f.path === resolve[3]) : undefined;
    if (file?.content) {
      res.writeHead(200, { 'Content-Type': 'application/octet-stream', 'Content-Length': file.content.length, 'X-Repo-Commit': resolve![2] }).end(file.content);
      return;
    }
    res.writeHead(404, { 'Content-Type': 'application/json', 'X-Error-Code': 'EntryNotFound' }).end('{"error":"Entry not found"}');
  });
  return new Promise((ok, fail) => {
    server.once('error', fail);
    server.listen(hubPort, '127.0.0.1', () => {
      if ((server.address() as AddressInfo).port !== hubPort) fail(new Error(`the stub of the Hub is not on port ${hubPort}`));
      ok({ close: () => new Promise<void>((done) => server.close(() => done())) });
    });
  });
}

/**
 * Stores the model's commits in the remote as a client fetches them: the model info of each ref (of a pinned commit, at its hash), the
 * refs last, each commit's listing and the files the commit holds. A database of an earlier run holds them: each answer is then the
 * stored one.
 */
export async function seedModels(ctx: APIRequestContext, project: string, token: string): Promise<void> {
  const hub = await startHub();
  try {
    await seedLocalModel(ctx, project, token);
    await seedDeletedModels(ctx, project, token);
    const auth = { Authorization: `Bearer ${token}` };
    const at = `/api/huggingface/${project}/${model.key}`;
    const get = async (path: string, what: string): Promise<void> => {
      const res = await ctx.get(`${at}/${path}`, { headers: auth });
      if (res.status() !== 200) throw new Error(`${what}: ${res.status()} ${(await res.text()).slice(0, 300)}`);
      await res.body();
    };
    await get(`api/models/${model.id}`, `the model info of ${model.id}`);
    for (const c of commits) {
      const revision = c.kind === 'pinned' ? commitOf(c.ref) : c.ref;
      if (c.ref !== 'main') await get(`api/models/${model.id}/revision/${encodeURIComponent(revision)}`, `the model info of ${model.id} at ${c.ref}`);
      await get(`api/models/${model.id}/tree/${commitOf(c.ref)}?recursive=true`, `the listing of ${model.id} at ${c.ref}`);
      for (const path of c.held) await get(`${model.id}/resolve/${commitOf(c.ref)}/${path}`, `${path} of ${model.id} at ${c.ref}`);
    }
    await get(`api/models/${model.id}/refs`, `the refs of ${model.id}`);
    await seedDataset(get);
  } finally {
    await hub.close();
  }
}

/** The commits as the screens open them: the newest, held in part, the tag's, one a moved branch named, and one fetched by its hash. */
export const modelCommits = {
  main: commitOf('main'),
  quantized: commitOf('quantized'),
  tag: commitOf('v1.0'),
  former: commitOf('preview'),
  pinned: commitOf('pinned'),
} as const;

/** The dataset of the stub (formats/huggingface.md R-HF-049): its ID, read through the model's remote. */
export const dataset = { id: 'acme/support-tickets', key: model.key } as const;

/** The dataset card (R-HF-047): a front matter whose licence, tasks and size category the version page shows, and a body. */
const datasetCard = (rows: string, train: string, test: string): string =>
  [
    '---',
    'license: cc-by-4.0',
    'task_categories:',
    '- text-classification',
    '- question-answering',
    'language:',
    '- en',
    '- de',
    'size_categories:',
    `- ${rows}`,
    'pretty_name: Support tickets',
    '---',
    '',
    '# support-tickets',
    '',
    'The first message of a support chat and the team that resolved it, in English and German, to train a model that sends a chat to the right team.',
    '',
    '## Splits',
    '',
    '| Split | Rows |',
    '|---|---|',
    `| train | ${train} |`,
    `| test | ${test} |`,
    '',
    '## Use',
    '',
    '```python',
    'from datasets import load_dataset',
    '',
    'tickets = load_dataset("acme/support-tickets")',
    'print(tickets["train"][0])',
    '```',
    '',
  ].join('\n');
const parquetAttributes = '*.parquet filter=lfs diff=lfs merge=lfs -text\n';

/**
 * The dataset's commits by their names: `main`; `earlier`, the commit main named before it moved on (Q-HF-42); the convert ref, which
 * the refs list among the converts. `modified` is the upstream's date of the commit.
 */
const datasetRevisions: readonly { readonly name: string; readonly files: readonly StubFile[]; readonly held: readonly string[]; readonly modified: string }[] = [
  {
    name: 'earlier',
    files: [text('.gitattributes', parquetAttributes), text('README.md', datasetCard('1K<n<10K', '8,120', '902')), small('data/train-00000-of-00001.parquet', 16_384)],
    held: ['.gitattributes', 'README.md', 'data/train-00000-of-00001.parquet'],
    modified: '2026-11-18T11:00:00.000Z',
  },
  {
    name: 'main',
    files: [
      text('.gitattributes', parquetAttributes),
      text('README.md', datasetCard('10K<n<100K', '43,389', '4,821')),
      large('data/train-00000-of-00001.parquet', 6_204_118),
      small('data/test-00000-of-00001.parquet', 32_768),
    ],
    held: ['.gitattributes', 'README.md', 'data/test-00000-of-00001.parquet'],
    modified: '2026-12-02T14:10:00.000Z',
  },
  {
    name: 'refs/convert/parquet',
    files: [small('default/train/0000.parquet', 20_480), small('default/test/0000.parquet', 4_096)],
    held: ['default/train/0000.parquet', 'default/test/0000.parquet'],
    modified: '2026-12-02T14:40:00.000Z',
  },
];
const datasetCommitOf = (name: string): string => createHash('sha1').update(`support-tickets ${name}`).digest('hex');
const datasetRevision = (name: string) => datasetRevisions.find((x) => x.name === name)!;
/** The commit the branch main names at the stub now: `earlier` until the seed has stored it, then `main`. */
let datasetMain = 'earlier';

/** The stub's answers for the dataset: its info at main and at a revision, its refs, a commit's listing and a file of a commit. */
function serveDataset(path: string, json: (body: unknown) => void, res: ServerResponse): void {
  const base = `/api/datasets/${dataset.id}`;
  const info = (c: (typeof datasetRevisions)[number]) => ({
    _id: '6750e2',
    id: dataset.id,
    author: 'acme',
    sha: datasetCommitOf(c.name),
    lastModified: c.modified,
    private: false,
    gated: false,
    disabled: false,
  });
  if (path === base) return json(info(datasetRevision(datasetMain)));
  if (path.startsWith(`${base}/revision/`)) {
    const rev = path.slice(`${base}/revision/`.length);
    const c = rev === 'main' ? datasetRevision(datasetMain) : datasetRevisions.find((x) => x.name === rev || datasetCommitOf(x.name) === rev);
    return c ? json(info(c)) : void res.writeHead(404).end();
  }
  if (path === `${base}/refs`) {
    return json({
      branches: [{ name: 'main', ref: 'refs/heads/main', targetCommit: datasetCommitOf(datasetMain) }],
      tags: [],
      converts: [{ name: 'parquet', ref: 'refs/convert/parquet', targetCommit: datasetCommitOf('refs/convert/parquet') }],
    });
  }
  if (path.startsWith(`${base}/tree/`)) {
    const c = datasetRevisions.find((x) => datasetCommitOf(x.name) === path.slice(`${base}/tree/`.length));
    return c ? json(listing(c.files)) : void res.writeHead(404).end();
  }
  const resolve = /^\/datasets\/(.+?\/.+?)\/resolve\/([0-9a-f]{40})\/(.+)$/.exec(path);
  const file = resolve ? datasetRevisions.find((x) => datasetCommitOf(x.name) === resolve[2])?.files.find((f) => f.path === resolve[3]) : undefined;
  if (file?.content) {
    res.writeHead(200, { 'Content-Type': 'application/octet-stream', 'Content-Length': file.content.length, 'X-Repo-Commit': resolve![2] }).end(file.content);
    return;
  }
  res.writeHead(404, { 'Content-Type': 'application/json', 'X-Error-Code': 'EntryNotFound' }).end('{"error":"Entry not found"}');
}

/**
 * Stores the dataset's commits in the remote as clients fetch them: the info while main names `earlier`, which the remote keeps for its
 * cache period; then main moves on, and a client fetches the new commit by its hash, one the convert ref, and the refs last, which name
 * the new commit main (so `earlier` is "formerly main"). Each commit's listing and the files it holds follow its info.
 */
async function seedDataset(get: (path: string, what: string) => Promise<void>): Promise<void> {
  const api = `api/datasets/${dataset.id}`;
  datasetMain = 'earlier';
  for (const name of ['earlier', 'main', 'refs/convert/parquet']) {
    const c = datasetRevision(name);
    const at = datasetCommitOf(name);
    if (name === 'earlier') await get(api, `the info of ${dataset.id} while main names its earlier commit`);
    else await get(`${api}/revision/${encodeURIComponent(name === 'main' ? at : name)}`, `the info of ${dataset.id} at ${name}`);
    await get(`${api}/tree/${at}?recursive=true`, `the listing of ${dataset.id} at ${name}`);
    for (const path of c.held) await get(`datasets/${dataset.id}/resolve/${at}/${path}`, `${path} of ${dataset.id} at ${name}`);
    datasetMain = 'main';
  }
  await get(`${api}/refs`, `the refs of ${dataset.id}`);
}

/** The dataset's commits as the screens open them: main's, the convert's and the one main named before. */
export const datasetCommits = {
  main: datasetCommitOf('main'),
  former: datasetCommitOf('earlier'),
  convert: datasetCommitOf('refs/convert/parquet'),
} as const;

/*
 * The local model of the renders (formats/huggingface.md R-HF-020 to R-HF-026, R-HF-037), written through the format's own write routes
 * as hf upload writes it, by the power user's token, while the stub of the Hub answers the shadowing check of its create (the virtual
 * repository holds the remote beside it):
 *
 *   initial commit   create_repo's commit, which no name names any more: named by its summary
 *   main, v1.0       a card, a config, the labels and a weights file in LFS (through the LFS batch and its upload grant), tagged
 *   experiment       a branch from main with a smaller config
 */

/** The local model, its repository, the virtual repository over it and the remote, and its branch and tag. */
export const localModel = { id: 'acme/support-intent', key: 'hf-local', virtual: 'hf', branch: 'experiment', tag: 'v1.0' } as const;

const localCard = [
  '---',
  'license: apache-2.0',
  'pipeline_tag: text-classification',
  'library_name: transformers',
  'language:',
  '- en',
  '---',
  '',
  '# support-intent',
  '',
  'Sorts the first message of a support chat into one of six intents, so that the chat reaches the right team.',
  '',
].join('\n');
const localConfig = (layers: number): string =>
  JSON.stringify({ architectures: ['BertForSequenceClassification'], hidden_size: 384, num_hidden_layers: layers, num_labels: 6 }, null, 2) + '\n';
const localLabels = JSON.stringify(['billing', 'delivery', 'returns', 'account', 'technical', 'other'], null, 2) + '\n';

/**
 * The answer of a request, sent again while it answers 429 (seed.ts's patient, which this file does not import: seed.ts imports this one),
 * and checked against the statuses that are fine.
 */
async function sent(send: () => Promise<APIResponse>, ok: readonly number[], what: string): Promise<APIResponse> {
  for (let i = 0; ; i++) {
    const res = await send();
    if (res.status() === 429 && i < 10) {
      await new Promise((r) => setTimeout(r, 1000));
      continue;
    }
    if (!ok.includes(res.status())) throw new Error(`${what}: ${res.status()} ${(await res.text()).slice(0, 600)}`);
    return res;
  }
}

/** A line of a commit's body as huggingface_hub writes it. */
const line = (key: string, value: unknown): string => JSON.stringify({ key, value });
const regular = (path: string, body: string): string => line('file', { path, content: Buffer.from(body).toString('base64'), encoding: 'base64' });

/**
 * Writes the local model through the routes: its create, a commit on main with a file in LFS and a tag on it, a branch and a commit on it.
 * A model whose branch exists already is left as it is, so a second seed adds nothing.
 */
async function seedLocalModel(ctx: APIRequestContext, project: string, token: string): Promise<void> {
  const auth = { Authorization: `Bearer ${token}` };
  const at = `/api/huggingface/${project}/${localModel.key}`;
  const api = `${at}/api/models/${localModel.id}`;
  const refs = await sent(() => ctx.get(`${api}/refs`, { headers: auth }), [200, 404], `the refs of ${localModel.id}`);
  if (refs.status() === 200 && ((await refs.json()) as { branches: { name: string }[] }).branches.some((b) => b.name === localModel.branch)) return;
  const [org, name] = localModel.id.split('/');
  await sent(() => ctx.post(`${at}/api/repos/create`, { data: { name, organization: org }, headers: auth }), [200, 409], `create ${localModel.id}`);

  // The weights travel by LFS: the batch names the object's URL with its upload grant, which takes the bytes without a credential.
  const weights = Buffer.alloc(4096, 0x5a);
  const oid = createHash('sha256').update(weights).digest('hex');
  const batch = await sent(
    () =>
      ctx.post(`${at}/${localModel.id}.git/info/lfs/objects/batch`, {
        data: { operation: 'upload', transfers: ['basic'], hash_algo: 'sha256', objects: [{ oid, size: weights.length }] },
        headers: { ...auth, 'Content-Type': 'application/vnd.git-lfs+json' },
      }),
    [200],
    `the LFS batch of ${localModel.id}`,
  );
  const href = ((await batch.json()) as { objects: { actions?: { upload?: { href: string } } }[] }).objects[0]?.actions?.upload?.href;
  if (href) await sent(() => ctx.put(href, { data: weights }), [200], `the weights of ${localModel.id}`);

  const commit = async (branch: string, summary: string, lines: string[]): Promise<void> => {
    const body = [line('header', { summary, description: '' }), ...lines].join('\n') + '\n';
    const headers = { ...auth, 'Content-Type': 'application/x-ndjson' };
    await sent(() => ctx.post(`${api}/commit/${encodeURIComponent(branch)}`, { data: body, headers }), [200], `the commit "${summary}" of ${localModel.id}`);
  };
  await commit('main', 'Add the intent classifier', [
    regular('README.md', localCard),
    regular('config.json', localConfig(6)),
    regular('labels.json', localLabels),
    line('lfsFile', { path: 'model.safetensors', algo: 'sha256', oid, size: weights.length }),
  ]);
  const tag = { tag: localModel.tag, message: 'The first release' };
  await sent(() => ctx.post(`${api}/tag/main`, { data: tag, headers: auth }), [200, 409], `the tag ${localModel.tag} of ${localModel.id}`);
  await sent(() => ctx.post(`${api}/branch/${localModel.branch}`, { data: {}, headers: auth }), [200, 409], `the branch ${localModel.branch}`);
  await commit(localModel.branch, 'Try four layers', [regular('config.json', localConfig(4))]);
}

/**
 * Two drafts of the support team in the trash can of the local repository (R-UI-283), which no list shows: of `reply-drafts` one commit
 * deleted by its folder, then the model whole with its other two; `reply-sketch`, of one commit with files, deleted whole, so the audit
 * log has a row of one commit. The power user writes them while the stub answers the shadowing check; the administrator deletes them
 * ({@link deleteDrafts}), since the power user may not delete there.
 */
export const deletedModel = { id: 'acme/reply-drafts', sketch: 'acme/reply-sketch', key: localModel.key } as const;
/** The draft's commit that is deleted alone; none where the trash can holds the drafts of an earlier seed. */
let draftCommit: string | undefined;

async function seedDeletedModels(ctx: APIRequestContext, project: string, token: string): Promise<void> {
  const auth = { Authorization: `Bearer ${token}` };
  const at = `/api/huggingface/${project}/${deletedModel.key}`;
  const q = new URLSearchParams({ repository: `${project}/${deletedModel.key}`, path: `models/${deletedModel.id}` });
  const gone = await sent(() => ctx.get(`/api/v1/trash-can/operations?${q}`, { headers: auth }), [200], `the trash can of ${deletedModel.key}`);
  if (((await gone.json()) as { items: unknown[] }).items.length > 0) return;
  for (const id of [deletedModel.sketch, deletedModel.id]) {
    const [organization, name] = id.split('/');
    await sent(() => ctx.post(`${at}/api/repos/create`, { data: { name, organization }, headers: auth }), [200, 409], `create ${id}`);
  }
  const commit = async (id: string, summary: string, layers: number): Promise<string> => {
    const data = [line('header', { summary, description: '' }), regular('config.json', localConfig(layers)), regular('labels.json', localLabels)].join('\n') + '\n';
    const headers = { ...auth, 'Content-Type': 'application/x-ndjson' };
    const res = await sent(() => ctx.post(`${at}/api/models/${id}/commit/main`, { data, headers }), [200], `the commit "${summary}"`);
    return ((await res.json()) as { commitOid: string }).commitOid;
  };
  await commit(deletedModel.sketch, 'Try one layer', 1);
  draftCommit = await commit(deletedModel.id, 'Try two layers', 2);
  await commit(deletedModel.id, 'Try three layers', 3);
  // In the next second, as a person's commits are: the trash can tells two commits of one model by their time.
  await new Promise((r) => setTimeout(r, 1000));
  await commit(deletedModel.id, 'Try four layers', 4);
}

/** Deletes the draft's commit, then both drafts, as the administrator, who sends a request through `remove`. */
export async function deleteDrafts(remove: (url: string) => Promise<APIResponse>, project: string): Promise<void> {
  if (!draftCommit) return;
  const folder = `/files/${project}/${deletedModel.key}/models/`;
  for (const path of [`${deletedModel.id}/${draftCommit}/`, `${deletedModel.id}/`, `${deletedModel.sketch}/`]) {
    await sent(() => remove(folder + path), [204], `delete ${path}`);
  }
}
