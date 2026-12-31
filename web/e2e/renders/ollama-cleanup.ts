import { createHash } from 'node:crypto';
import { APIRequestContext } from '@playwright/test';
import { SeedRule, rulesOf, scheduleHour, seedRules, weeksAhead } from './cleanup';
import { ollamaCached, ollamaCachedModel, pullOllamaModel, pushOllamaModel } from './ollama';
import { Api, cachedSources, expectStatus, otherProject, rootfsOf } from './seed';

/*
 * A cleanup rule on a remote Ollama repository (storage.md R-STOR-039, formats/ollama.md Q-OLL-64): the remote ollama-docs-cache holds two
 * tags of library/qwen3, 0.6b (cached.ts) and a second quantisation 0.6b-q8_0 pulled after it, which shares the template, the licence and
 * the parameters. A rule that schedules all but the newest tag marks 0.6b, a one-time rule weeks ahead shows its preview, and the lead file
 * of 0.6b (its manifest, storage.md Q-STOR-799) carries properties, so that the tab Cleanup, the two rules' pages and the marked tag's page
 * show a remote model's cached tags. No rule deletes while the seed's instance lives.
 */

/** The second tag of {@link ollamaCached}: newer, so the rule keeps it and marks 0.6b. */
export const ollamaCachedQ8 = { ...ollamaCached, tag: '0.6b-q8_0' } as const;

/** The rule that marks all but the newest cached tag of library/qwen3, executed by the button. */
export const ollamaCacheRule = {
  repository: cachedSources.ollamaCache,
  key: 'cached-model-tags',
} as const;
/** The one-time rule weeks ahead that would delete all but the newest cached tag: its page shows its preview. */
export const ollamaCachePreview = {
  repository: cachedSources.ollamaCache,
  key: 'unused-model-tags',
} as const;

const typeModel = 'application/vnd.docker.distribution.manifest.v2+json';
const typeConfig = 'application/vnd.docker.container.image.v1+json';
const digestOf = (b: Buffer): string => `sha256:${createHash('sha256').update(b).digest('hex')}`;

/** {@link ollamaCachedQ8}: the weights of another quantisation and their config; the template, the licence and the parameters are 0.6b's. */
function q8Model(): ReturnType<typeof ollamaCachedModel> {
  const base = ollamaCachedModel();
  const [config, ...layers] = base.blobs;
  if (!config) throw new Error('the model of 0.6b has no config');
  const cfg = JSON.parse(config.data.toString()) as Record<string, unknown>;
  const weights = Buffer.alloc(7168);
  weights.write('GGUF', 0, 'latin1');
  weights.writeUInt32LE(3, 4);
  for (let i = 8; i < weights.length; i++) weights[i] = (i * 131 + 17) & 0xff;
  const swapped = layers.map((l) =>
    l.mediaType === 'application/vnd.ollama.image.model'
      ? { mediaType: l.mediaType, data: weights }
      : l,
  );
  const q8 = {
    mediaType: typeConfig,
    data: Buffer.from(JSON.stringify({ ...cfg, file_type: 'Q8_0', rootfs: rootfsOf(swapped.map((l) => l.data)) })),
  };
  const descriptor = (b: { mediaType: string; data: Buffer }): Record<string, unknown> => ({
    mediaType: b.mediaType,
    digest: digestOf(b.data),
    size: b.data.length,
  });
  const manifest = Buffer.from(
    JSON.stringify({
      schemaVersion: 2,
      mediaType: typeModel,
      config: descriptor(q8),
      layers: swapped.map(descriptor),
    }),
  );
  return { manifest, blobs: [q8, ...swapped] };
}

/**
 * Pushes {@link ollamaCachedQ8} into the source and pulls it through the remote after 0.6b, as the power user, while the source still
 * stands (after seedCachedVersions, before removeCachedSources).
 */
export async function seedOllamaCacheTags(ctx: APIRequestContext, token: string): Promise<void> {
  const auth = { Authorization: `Bearer ${token}` };
  const { name, tag } = ollamaCachedQ8;
  const m = q8Model();
  await pushOllamaModel(
    ctx,
    `/api/ollama/${otherProject}/${cachedSources.ollama}/v2`,
    auth,
    name,
    tag,
    m,
  );
  await pullOllamaModel(
    ctx,
    `/api/ollama/${otherProject}/${cachedSources.ollamaCache}/v2`,
    auth,
    name,
    tag,
    m,
  );
}

function rules(): readonly SeedRule[] {
  return [
    {
      scope: rulesOf(otherProject, ollamaCacheRule.repository),
      run: 'apply',
      body: {
        key: ollamaCacheRule.key,
        description:
          'Older cached tags of the models, deleted from the cache by the button; a later pull fetches them again.',
        lifetime: 'permanent',
        schedule: `15 ${scheduleHour()} * * 0`,
        action: 'schedule',
        execute: { mode: 'button' },
        spec: { conditions: { keepNewest: 1 }, packages: { include: [ollamaCached.name] } },
      },
    },
    {
      scope: rulesOf(otherProject, ollamaCachePreview.repository),
      run: 'preview',
      body: {
        key: ollamaCachePreview.key,
        lifetime: 'once',
        runAt: weeksAhead().toISOString(),
        action: 'delete',
        spec: { conditions: { keepNewest: 1 }, packages: { include: [ollamaCached.name] } },
      },
    },
  ];
}

/** The two rules and their runs, and the properties of 0.6b's manifest; after the content, as the break-glass account. */
export async function seedOllamaCleanup(admin: Api): Promise<void> {
  await seedRules(admin, rules());
  const repository = `${otherProject}/${cachedSources.ollamaCache}`;
  const lookup = await admin.get(
    `/api/v1/packages/lookup?format=ollama&name=${encodeURIComponent(ollamaCached.name)}`,
  );
  await expectStatus(lookup, [200], `look up ${ollamaCached.name}`);
  const id = ((await lookup.json()) as { id: string }).id;
  const version = await admin.get(
    `/api/v1/packages/${id}/versions/${ollamaCached.tag}?repository=${encodeURIComponent(repository)}`,
  );
  await expectStatus(version, [200], `${repository} ${ollamaCached.name}:${ollamaCached.tag}`);
  const lead = (
    (await version.json()) as { files?: { path: string; lead: boolean }[] }
  ).files?.find((f) => f.lead);
  if (!lead)
    throw new Error(`${repository} ${ollamaCached.name}:${ollamaCached.tag} has no lead file`);
  const q = new URLSearchParams({ path: lead.path });
  const at = `/api/v1/projects/${otherProject}/repositories/${cachedSources.ollamaCache}/properties?${q}`;
  await expectStatus(
    await admin.patch(at, {
      'approved-by': 'ml-platform',
      'eval.suite': 'support-answers-v3',
      'eval.score': '0.87',
    }),
    [204],
    `properties of ${lead.path}`,
  );
}
