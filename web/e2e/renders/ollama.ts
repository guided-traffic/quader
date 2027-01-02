import { createHash, createPrivateKey, createPublicKey } from 'node:crypto';
import { APIRequestContext, APIResponse, Page, expect } from '@playwright/test';
import { Schema, amend } from './answer';
import { rootfsOf } from './seed';

/*
 * The Ollama models of the renders (formats/ollama.md R-OLL-018, R-OLL-019, api-and-ui.md R-UI-284). The seed pushes through the
 * repository's path route as `ollama push` does: each blob in one POST ?digest= with its bytes, then the manifest by its tag. The bytes
 * are a few kilobytes: a GGUF header and filler stand for the weights, the template, the system prompt, the licence and the parameters are
 * what a model of the library carries. The remote names registry.ollama.ai and fetches nothing: its page shows its own key, which needs
 * no upstream. A second remote fetches from a local repository of the profile (cached.ts), which the seed deletes afterwards.
 *
 *   team/llama3.2:3b        a model: weights, template, system prompt, licence, parameters, and a config with every fact the page shows
 *   team/llama3.2:multi     a model list of two children, one for llama.cpp, one for MLX
 *   team/nomic-embed:latest a second model of fewer layers, so the content list has more than one row
 *   library/qwen3:0.6b      the model the remote ollama-docs-cache fetched
 */

/** The repositories: a local one the seed pushes to, and a remote of the library. */
export const ollamaRepos = { local: 'models-ollama', remote: 'ollama-library' } as const;

/** The packages as the screens open them. */
export const ollamaModel = { format: 'ollama', name: 'team/llama3.2', key: ollamaRepos.local, tag: '3b', list: 'multi' } as const;
const embedModel = { name: 'team/nomic-embed', tag: 'latest' } as const;

const typeModel = 'application/vnd.docker.distribution.manifest.v2+json';
const typeList = 'application/vnd.ollama.manifest.list.v2+json';
const typeConfig = 'application/vnd.docker.container.image.v1+json';
const layer = (role: string): string => `application/vnd.ollama.image.${role}`;

const digestOf = (b: Buffer): string => `sha256:${createHash('sha256').update(b).digest('hex')}`;
const json = (v: unknown): Buffer => Buffer.from(JSON.stringify(v));

/** Bytes that stand for weights: the GGUF magic and version, then pseudo-random bytes of a seed of the name, the same on every seed. */
function weights(name: string, size: number): Buffer {
  const b = Buffer.alloc(size);
  b.write('GGUF', 0, 'latin1');
  b.writeUInt32LE(3, 4);
  let x = [...name].reduce((n, c) => (n * 31 + c.charCodeAt(0)) >>> 0, 2463534242);
  for (let i = 8; i < size; i++) {
    x ^= x << 13;
    x ^= x >>> 17;
    x ^= x << 5;
    b[i] = x & 0xff;
  }
  return b;
}

const template = `{{- if or .System .Tools }}<|start_header_id|>system<|end_header_id|>
{{- if .System }}

{{ .System }}
{{- end }}
{{- if .Tools }}

You have access to the following functions. To call a function, respond with JSON of the form
{"name": function name, "parameters": dictionary of argument name and its value}.
{{- range .Tools }}
{{ . }}
{{- end }}
{{- end }}<|eot_id|>
{{- end }}
{{- range $i, $_ := .Messages }}
{{- $last := eq (len (slice $.Messages $i)) 1 }}
<|start_header_id|>{{ .Role }}<|end_header_id|>

{{ .Content }}{{ if not $last }}<|eot_id|>{{ end }}
{{- end }}<|start_header_id|>assistant<|end_header_id|>

`;

const system = 'You are the support assistant of Nordwind Logistik. Answer in the language of the question, briefly, and name the shipment number you refer to.';

const license = `NORDWIND LOGISTIK MODEL LICENSE

Version 1.0, released 2026-11-02

1. Definitions. "Model" means the weights, the template and the parameters distributed with this licence. "You" means the person or the organisation that uses the Model.

2. Use. You may use, copy and run the Model within your organisation, and fine-tune it for your own use.

3. Distribution. You may not distribute the Model or a derivative of it outside your organisation without written permission.

4. No warranty. The Model is provided "as is", without warranty of any kind. Its answers may be wrong; check them before you act on them.

5. Termination. This licence ends when you breach it. Sections 4 and 5 survive its end.
`;

const params = json({ stop: ['<|start_header_id|>', '<|end_header_id|>', '<|eot_id|>'], temperature: 0.6, top_p: 0.9, num_ctx: 8192 });

interface Blob {
  readonly mediaType: string;
  readonly data: Buffer;
}

const blob = (mediaType: string, data: Buffer): Blob => ({ mediaType, data });
const descriptor = (b: Blob): { mediaType: string; digest: string; size: number } => ({ mediaType: b.mediaType, digest: digestOf(b.data), size: b.data.length });

/** A model's manifest of a config, which names its layers, and the layers, the bytes as a client pushes them: no layer is a tar. */
function model(config: Record<string, unknown>, layers: readonly Blob[]): { manifest: Buffer; blobs: Blob[] } {
  const cfg = blob(typeConfig, json({ ...config, rootfs: rootfsOf(layers.map((l) => l.data)) }));
  const manifest = json({ schemaVersion: 2, mediaType: typeModel, config: descriptor(cfg), layers: layers.map(descriptor) });
  return { manifest, blobs: [cfg, ...layers] };
}

/** The config of a model of the family llama, as `ollama create` writes it. */
const llamaConfig = (fileType: string, format: string): Record<string, unknown> => ({
  model_format: format,
  model_family: 'llama',
  model_families: ['llama'],
  model_type: '3.2B',
  file_type: fileType,
  capabilities: ['completion', 'tools'],
  context_length: 131072,
  requires: '0.12.0',
  architecture: 'amd64',
  os: 'linux',
});

async function check(res: APIResponse, ok: readonly number[], what: string): Promise<void> {
  if (!ok.includes(res.status())) throw new Error(`${what}: ${res.status()} ${(await res.text()).slice(0, 600)}`);
}

/** The model a remote fetched (R-OLL-018, cached.ts): a model of the library under its size, as `ollama pull` stores it. */
export const ollamaCached = { format: 'ollama', name: 'library/qwen3', tag: '0.6b' } as const;

/** The manifest's types a client accepts on a pull. */
export const ollamaAccept = `${typeModel}, ${typeList}`;

/** {@link ollamaCached}: weights, the template, the licence and the parameters, and a config with the facts the page shows. */
export function ollamaCachedModel(): { manifest: Buffer; blobs: Blob[] } {
  return model(
    {
      model_format: 'gguf',
      model_family: 'qwen3',
      model_families: ['qwen3'],
      model_type: '751.63M',
      file_type: 'Q4_K_M',
      capabilities: ['completion', 'tools', 'thinking'],
      context_length: 40960,
      architecture: 'amd64',
      os: 'linux',
    },
    [
      blob(layer('model'), weights('qwen3:0.6b', 5120)),
      blob(layer('template'), Buffer.from('{{- range .Messages }}<|im_start|>{{ .Role }}\n{{ .Content }}<|im_end|>\n{{ end }}<|im_start|>assistant\n')),
      blob(layer('license'), Buffer.from('Apache License\nVersion 2.0, January 2004\nhttp://www.apache.org/licenses/\n')),
      blob(layer('params'), json({ repeat_penalty: 1, stop: ['<|im_start|>', '<|im_end|>'], temperature: 0.6, top_k: 20, top_p: 0.95 })),
    ],
  );
}

/** Pushes a model's blobs, then its manifest under the tag, through a local repository's path route `at` (…/v2), as `ollama push` does. */
export async function pushOllamaModel(ctx: APIRequestContext, at: string, auth: Record<string, string>, name: string, tag: string, m: { manifest: Buffer; blobs: Blob[] }): Promise<void> {
  for (const b of m.blobs) {
    const res = await ctx.post(`${at}/${name}/blobs/uploads/?digest=${digestOf(b.data)}`, { data: b.data, headers: { ...auth, 'Content-Type': 'application/octet-stream' } });
    await check(res, [201], `upload ${b.mediaType} of ${name}`);
  }
  const res = await ctx.put(`${at}/${name}/manifests/${tag}`, { data: m.manifest, headers: { ...auth, 'Content-Type': typeModel } });
  await check(res, [201], `push ${name}:${tag}`);
}

/** Pulls a model through a repository's path route `at` (…/v2) as `ollama pull` does: the manifest by its tag, then each blob. */
export async function pullOllamaModel(ctx: APIRequestContext, at: string, auth: Record<string, string>, name: string, tag: string, m: { blobs: Blob[] }): Promise<void> {
  await check(await ctx.get(`${at}/${name}/manifests/${tag}`, { headers: { ...auth, Accept: ollamaAccept } }), [200], `pull ${name}:${tag}`);
  for (const b of m.blobs) await check(await ctx.get(`${at}/${name}/blobs/${digestOf(b.data)}`, { headers: auth }), [200], `pull ${b.mediaType} of ${name}`);
}

/** Pushes the models with the power user's personal access token through the repository's path route (R-OLL-008, R-OLL-009). */
export async function seedOllama(ctx: APIRequestContext, project: string, token: string): Promise<void> {
  const auth = { Authorization: `Bearer ${token}` };
  const at = `/api/ollama/${project}/${ollamaRepos.local}/v2`;
  const upload = async (name: string, b: Blob): Promise<void> => {
    const res = await ctx.post(`${at}/${name}/blobs/uploads/?digest=${digestOf(b.data)}`, {
      data: b.data,
      headers: { ...auth, 'Content-Type': 'application/octet-stream' },
    });
    await check(res, [201], `upload ${b.mediaType} of ${name}`);
  };
  const tag = async (name: string, ref: string, type: string, body: Buffer): Promise<void> => {
    const res = await ctx.put(`${at}/${name}/manifests/${ref}`, { data: body, headers: { ...auth, 'Content-Type': type } });
    await check(res, [201], `push ${name}:${ref}`);
  };

  const gguf = model(llamaConfig('Q4_K_M', 'gguf'), [
    blob(layer('model'), weights('llama3.2:3b', 6144)),
    blob(layer('template'), Buffer.from(template)),
    blob(layer('system'), Buffer.from(system)),
    blob(layer('license'), Buffer.from(license)),
    blob(layer('params'), params),
  ]);
  for (const b of gguf.blobs) await upload(ollamaModel.name, b);
  await tag(ollamaModel.name, ollamaModel.tag, typeModel, gguf.manifest);

  // The list's second child: the same model in MLX's safetensors, as Ollama's list names a runner and a format per child.
  const mlx = model(llamaConfig('BF16', 'safetensors'), [
    blob(layer('tensor'), weights('llama3.2:mlx', 4096)),
    blob(layer('template'), Buffer.from(template)),
    blob(layer('license'), Buffer.from(license)),
  ]);
  for (const b of mlx.blobs) await upload(ollamaModel.name, b);
  for (const m of [gguf.manifest, mlx.manifest]) await upload(ollamaModel.name, blob(typeModel, m));
  const list = json({
    schemaVersion: 2,
    mediaType: typeList,
    manifests: [
      { mediaType: typeModel, digest: digestOf(gguf.manifest), size: gguf.manifest.length, runner: 'llamacpp', format: 'gguf' },
      { mediaType: typeModel, digest: digestOf(mlx.manifest), size: mlx.manifest.length, runner: 'mlx', format: 'safetensors' },
    ],
  });
  await tag(ollamaModel.name, ollamaModel.list, typeList, list);

  const embed = model(
    {
      model_format: 'gguf',
      model_family: 'nomic-bert',
      model_families: ['nomic-bert'],
      model_type: '137M',
      file_type: 'F16',
      capabilities: ['embedding'],
      context_length: 2048,
      architecture: 'amd64',
      os: 'linux',
    },
    [blob(layer('model'), weights('nomic-embed', 3072)), blob(layer('license'), Buffer.from('Apache License, Version 2.0\n'))],
  );
  for (const b of embed.blobs) await upload(embedModel.name, b);
  await tag(embedModel.name, embedModel.tag, typeModel, embed.manifest);
}

/**
 * An Ollama server's public key, the line of `id_ed25519.pub`, of a fixed seed: the same key on every seed of the profile, so that a
 * second seed answers 409 for a key the user holds already.
 */
export function ollamaServerKey(seed: number, comment: string): string {
  const pkcs8 = Buffer.concat([Buffer.from('302e020100300506032b657004220420', 'hex'), Buffer.alloc(32, seed)]);
  const jwk = createPublicKey(createPrivateKey({ key: pkcs8, format: 'der', type: 'pkcs8' })).export({ format: 'jwk' });
  const raw = Buffer.from(jwk.x ?? '', 'base64url');
  const str = (b: Buffer): Buffer => Buffer.concat([Buffer.from([0, 0, 0, b.length]), b]);
  const wire = Buffer.concat([str(Buffer.from('ssh-ed25519')), str(raw)]);
  return `ssh-ed25519 ${wire.toString('base64')} ${comment}`;
}

/** The power user's Ollama keys: one server each in the data centre and on a workstation; a third is revoked by the seed. */
export const ollamaKeys = [
  { seed: 7, comment: 'ollama@gpu-01.nordwind-logistik.de', description: 'GPU server gpu-01' },
  { seed: 8, comment: 'mara@mbp-mara', description: 'Workstation of Mara' },
  { seed: 9, comment: 'ollama@gpu-test', description: 'Former test server', revoke: true },
] as const;

/** The calls of the seed's session client (seed.ts Api) the keys need. */
interface Session {
  post(url: string, data: unknown): Promise<APIResponse>;
  delete(url: string): Promise<APIResponse>;
}

/**
 * Registers the power user's Ollama keys with the user's session (R-AUTH-049), which has just signed in: a key derived from the seed's
 * token would end with it. A key the user holds answers 409.
 */
export async function seedOllamaKeys(api: Session): Promise<void> {
  for (const k of ollamaKeys) {
    const res = await api.post('/api/v1/ollama-keys', { publicKey: ollamaServerKey(k.seed, k.comment), description: k.description, ttlSeconds: 90 * 86_400 });
    await check(res, [201, 409], `register the Ollama key ${k.description}`);
    if (res.status() !== 201 || !('revoke' in k)) continue;
    const id = ((await res.json()) as { id: string }).id;
    await check(await api.delete(`/api/v1/ollama-keys/${id}`), [204], `revoke the Ollama key ${k.description}`);
  }
}

/** The host a bound repository's snippets name, as an operator binds one. */
export const ollamaBoundHost = 'ollama.nordwind-logistik.de';

const repositoryRead = new RegExp(`/api/v1/projects/[^/]+/repositories/${ollamaRepos.local}(\\?.*)?$`);

type Snippet = Schema<'ClientSnippet'>;

/** The setup's answer as the API writes it for a bound host (internal/formats/ollama/setup.go): the server's key, the pull, the push. */
function bound(body: Schema<'ClientSetup'>): Schema<'ClientSetup'> {
  const snippet = (id: string, tab: Snippet['tab'], content: string, marks: Snippet['marks']): Snippet => ({ id, tab, fileName: null, partOfFile: false, language: 'shell', content, marks });
  return {
    ...body,
    snippets: [
      snippet(
        'ollama.key.configure',
        'configure',
        [
          '# A private repository and every push need the Ollama server\'s key: add',
          '# the line this prints under User settings, Ollama keys, once per server.',
          'cat /usr/share/ollama/.ollama/id_ed25519.pub   # Linux service',
          'cat ~/.ollama/id_ed25519.pub                   # macOS',
          '# Windows: C:\\Users\\<username>\\.ollama\\id_ed25519.pub',
          '',
        ].join('\n'),
        [],
      ),
      snippet('ollama.install', 'install', `ollama pull ${ollamaBoundHost}/team/llama3.2:3b\n`, [{ text: 'team/llama3.2:3b', kind: 'value' }]),
      snippet(
        'ollama.publish',
        'publish',
        `ollama cp llama3.2:3b ${ollamaBoundHost}/team/llama3.2:3b\nollama push ${ollamaBoundHost}/team/llama3.2:3b\n`,
        [
          { text: 'llama3.2:3b', kind: 'value' },
          { text: 'team/llama3.2', kind: 'value' },
        ],
      ),
    ],
  };
}

/**
 * The setup page of the local repository: as the profile answers it, bound to no host, then with its guide opened; then as a bound host
 * answers it. The guide is the server's text of the profile's repository, which no host is bound to, so it is opened before the setup is
 * amended to a bound host: the page then says the same of the host in both places.
 */
export async function* ollamaSetup(page: Page): AsyncGenerator<string> {
  await expect(page.locator('main quader-setup-snippet pre', { hasText: 'hostRoots' }).first()).toBeVisible();
  yield '';
  const folded = 'main quader-guide-view quader-disclosure button[aria-expanded="false"]';
  await page.$$eval(folded, (buttons) => buttons.forEach((b) => (b as HTMLButtonElement).click()));
  await expect(page.locator(folded)).toHaveCount(0);
  yield 'guide';
  const url = '**/api/v1/projects/*/repositories/*/client-setup*';
  await page.route(url, (route) => (route.request().method() === 'GET' ? amend<'ClientSetup'>(route, bound) : route.fallback()));
  await page.route(repositoryRead, (route) => (route.request().method() === 'GET' ? amend<'Repository'>(route, { boundHost: ollamaBoundHost }) : route.fallback()));
  await page.reload();
  await expect(page.locator('main quader-setup-snippet pre', { hasText: `ollama pull ${ollamaBoundHost}` }).first()).toBeVisible();
  yield 'bound';
  await page.unroute(url);
  await page.unroute(repositoryRead);
}

/** The user's Ollama keys (R-UI-284): the list, then the revoked one shown, then the form with a key of another algorithm refused. */
export async function* ollamaKeysPage(page: Page): AsyncGenerator<string> {
  await expect(page.locator('main [data-testid="ollama-keys"] tbody tr').first()).toBeVisible();
  yield '';
  await page.locator('main input[type="checkbox"]').first().check();
  yield 'revoked';
  await page.locator('main quader-page-header button.btn-confirm').click();
  const key = page.locator('main quader-token-form input[name="publicKey"]');
  await key.fill('ssh-rsa AAAAB3NzaC1yc2EAAAADAQABAAABAQ ollama@old-server');
  await key.blur();
  await page.locator('main quader-token-form button[type="submit"]').click();
  yield 'form-error';
}

/** The remote's Details (R-OLL-011): once its own key is read, with the sentence of where to add it. */
export async function* ollamaRemoteKey(page: Page): AsyncGenerator<string> {
  await expect(page.locator('main [data-testid="ollama-remote-key"] code')).toContainText('ssh-ed25519');
  yield '';
}

/** The remote's settings with **Upstream details** open: who confirmed which version of the provider's terms, and when (R-REPO-062, Q-REPO-121420). */
export async function* ollamaRemoteTerms(page: Page): AsyncGenerator<string> {
  const toggle = page.locator('main .upstream-details button[aria-expanded]').first();
  if ((await toggle.getAttribute('aria-expanded')) !== 'true') await toggle.click();
  await expect(toggle).toHaveAttribute('aria-expanded', 'true');
  await expect(page.locator('main quader-terms-confirmation')).toBeVisible();
  await toggle.scrollIntoViewIfNeeded();
  await page.waitForLoadState('networkidle');
  yield '';
}

/**
 * The creation form of an Ollama remote (R-OLL-011): the library preset as it opens, with the mark of Ollama's terms, whose note shows on
 * focus (R-REPO-062, formats/ollama.md Q-OLL-65); then Hugging Face's Ollama view pressed, which carries none, then the Advanced settings.
 * Nothing is created; the presets are proper names, so the German pass walks it.
 */
export function ollamaRemoteForm(chooseProject: (page: Page) => Promise<void>): (page: Page) => AsyncGenerator<string> {
  return async function* (page) {
    await expect(page.locator('main h1')).toBeVisible();
    await chooseProject(page);
    await page.locator('main #class-remote').check();
    await expect(page.locator('main #f-remote-url')).toHaveValue('https://registry.ollama.ai/');
    await expect(page.locator('main quader-provider-terms a')).toBeVisible();
    yield 'opened';
    await page.locator('main quader-provider-terms a').focus();
    await expect(page.locator('.cdk-overlay-container quader-tooltip')).toContainText('ollama.com');
    yield 'terms';
    await page.locator('main quader-upstream-settings').getByRole('button', { name: 'Hugging Face GGUF', exact: true }).click();
    await expect(page.locator('main #f-remote-url')).toHaveValue(/huggingface\.co|hf\.co/);
    await expect(page.locator('main quader-provider-terms a')).toHaveCount(0);
    yield 'huggingface';
    await page.locator('main .advanced-settings button').first().click();
    await expect(page.locator('.advanced-settings .collapse-region.open')).toHaveCount(1);
    yield 'advanced';
  };
}

/**
 * A model with more texts than its page reads (R-OLL-018): seven licences stand beside its parameters, and one sentence names the number of
 * the others and leads to the tab Files. The tag's answer is changed in the browser.
 */
export async function* ollamaManyTexts(page: Page): AsyncGenerator<string> {
  await page.route('**/api/v1/packages/*/versions/*', (route) =>
    amend<'PackageVersion'>(route, (body) => {
      const license = (i: number) => {
        const line = `License ${i} of this model: use, copy and share it under the terms of its author.`;
        return { role: 'license', text: line, size: line.length, path: `team/llama3.2/_blobs/sha256:${i.toString(16).padStart(64, '0')}` };
      };
      return { ...body, metadata: { ...body.metadata, texts: Array.from({ length: 7 }, (_, i) => license(i + 1)), moreTexts: 192 } };
    }),
  );
  await page.reload();
  await expect(page.locator('main [data-testid="ollama-more-texts"]')).toBeVisible();
  yield '';
  await page.unrouteAll({ behavior: 'ignoreErrors' });
}

/**
 * A cloud model's page (formats/ollama.md R-OLL-018, Q-OLL-66): the seed cannot fetch glm-5.4:cloud, so the tag's answer is changed in the
 * browser into what the server answers for it, a config of 302 bytes that names ollama.com and no layer: the sentence where it runs in
 * place of a size, the facts its config names, no sections.
 */
export async function* ollamaCloudModel(page: Page): AsyncGenerator<string> {
  await page.route('**/api/v1/packages/*/versions/*', (route) =>
    amend<'PackageVersion'>(route, (body) => ({
      ...body,
      sizeBytes: null,
      metadata: {
        ...body.metadata,
        cloud: { host: 'ollama.com', model: 'glm-5.4' },
        config: { digest: `sha256:c928addf866ee7382e1031de6347496c25b849b86defbd91218b75ea98954916`, size: 302 },
        layers: [],
        texts: [],
        params: [],
        modelFacts: [
          { key: 'parameters', value: '744B', plain: true },
          { key: 'quantization', value: 'FP8', plain: true },
          { key: 'capabilities', value: 'completion, thinking, tools, vision' },
          { key: 'contextSize', value: '1048576' },
        ],
      },
    })),
  );
  await page.reload();
  await expect(page.locator('main [data-testid="ollama-cloud"]')).toBeVisible();
  yield '';
  await page.unrouteAll({ behavior: 'ignoreErrors' });
}
