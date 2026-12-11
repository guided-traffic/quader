import { createHash } from 'node:crypto';
import { createServer } from 'node:http';
import { AddressInfo } from 'node:net';
import { APIRequestContext } from '@playwright/test';
import { edge } from './paths';

/*
 * The Hugging Face model of the renders (formats/huggingface.md R-HF-014): a stub of the Hub on this machine's loopback, which the
 * profile's egress policy lets a remote reach (deploy/ui-dev/config.sh), and the requests of a client through the remote hf-models
 * that store three commits of one model. The seed reaches no public upstream: the stub answers only while the seed fills the remote,
 * and the remote fetches nothing in the background (its downloadOnProbe is off).
 *
 *   main       the newest commit: twenty files, of which the remote holds the small ones, so its size is held of its declared size
 *   quantized  a branch of four files, every one held, one of them a GGUF file in LFS
 *   v1.0       a tag of three files, every one held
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

const config = JSON.stringify({ architectures: ['LlamaForCausalLM'], hidden_size: 2048, num_hidden_layers: 22, vocab_size: 32000 }, null, 2);
/**
 * The model card (formats/huggingface.md R-HF-018, R-HF-019): a front matter the pages show three facts of, and a body as the Hub's
 * cards are written: a heading, prose, a list, a table, a code block, and an image on the Hub, which the README shows as a link.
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
