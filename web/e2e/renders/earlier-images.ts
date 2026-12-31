import { createHash } from 'node:crypto';
import { APIRequestContext, Page, expect } from '@playwright/test';
import { expectStatus, kinds, lit, mainProject, patient, psql, registryToken, repoId, rootfsOf, tarEntry } from './seed';

/*
 * The earlier images of a tag (formats/oci.md R-OCI-058), each pushed as docker pushes it:
 *
 *   history/web      `1.2` moved three times: a single image that `stable` still names (kept while a tag names it), an index of two
 *                    platforms, a single image, and the current one; `1.1` pushed once, so its page shows no block
 *   history/nightly  `latest` moved once by a push, and 149 more earlier images written as rows, so that the page lists 10, then the
 *                    100 newest of 150 (a push each would cost minutes for nothing the rows do not show)
 *
 * Every blob is a few dozen bytes; a run again pushes the same bytes and renews the same rows.
 */
export const earlierImages = {
  moved: { name: 'history/web', tag: '1.2', still: '1.1' },
  many: { name: 'history/nightly', tag: 'latest' },
} as const;

/** The version page with its earlier images (R-OCI-058). */
async function* block(page: Page): AsyncGenerator<string> {
  await expect(page.locator('main [data-testid="earlier-images"]')).toBeVisible();
  await page.waitForLoadState('networkidle');
  yield '';
}

/** The version page with its earlier images, then the newest one's details: its digest and the pull by digest (R-UI-283). */
export async function* earlierImagesBlock(page: Page): AsyncGenerator<string> {
  yield* block(page);
  await page.locator('main [data-testid="earlier-images"] tbody tr').first().locator('button.details-button').click();
  await expect(page.locator('quader-detail-popover-panel .earlier-facts')).toBeVisible();
  yield 'details';
}

/** The version page with 150 earlier images: ten, then the 100 newest after Show all (R-UI-215). */
export async function* earlierImagesAll(page: Page): AsyncGenerator<string> {
  yield* block(page);
  await page.locator('main [data-testid="earlier-all"]').click();
  await expect(page.locator('main [data-testid="earlier-images"] tbody tr')).toHaveCount(100);
  yield 'all';
}

/** A tag never moved: the page as it opens, without the block. */
export async function* earlierImagesNone(page: Page): AsyncGenerator<string> {
  await expect(page.locator('main quader-page-header h1')).toBeVisible();
  await page.waitForLoadState('networkidle');
  await expect(page.locator('main [data-testid="earlier-images"]')).toHaveCount(0);
  yield '';
}

const manifestType = 'application/vnd.oci.image.manifest.v1+json';
const indexType = 'application/vnd.oci.image.index.v1+json';
const digestOf = (b: Buffer): string => `sha256:${createHash('sha256').update(b).digest('hex')}`;
const json = (v: unknown): Buffer => Buffer.from(JSON.stringify(v));

export async function seedEarlierImages(ctx: APIRequestContext, edge: string, pat: string): Promise<void> {
  const push = async (name: string) => {
    const repo = `${mainProject}/images/${name}`;
    const auth = { Authorization: `Bearer ${await registryToken(ctx, edge, pat, repo)}` };
    const blob = async (b: Buffer): Promise<{ digest: string; size: number }> => {
      const digest = digestOf(b);
      if ((await ctx.head(`/v2/${repo}/blobs/${digest}`, { headers: auth })).status() !== 200) {
        const start = await ctx.post(`/v2/${repo}/blobs/uploads/`, { headers: auth });
        await expectStatus(start, [202], `start upload ${repo}`);
        const location = new URL(start.headers()['location'] ?? '', edge);
        location.searchParams.set('digest', digest);
        const put = await ctx.put(location.pathname + location.search, { data: b, headers: { ...auth, 'Content-Type': 'application/octet-stream' } });
        await expectStatus(put, [201], `upload blob ${repo}`);
      }
      return { digest, size: b.length };
    };
    const manifest = async (ref: string, body: Buffer, type: string): Promise<{ digest: string; size: number }> => {
      const res = await patient(() => ctx.put(`/v2/${repo}/manifests/${ref}`, { data: body, headers: { ...auth, 'Content-Type': type } }));
      await expectStatus(res, [201], `push ${repo}:${ref}`);
      return { digest: digestOf(body), size: body.length };
    };
    /** An image of one platform: its configuration and one layer, both distinct by the build. */
    const image = async (build: string, os = 'linux', architecture = 'amd64'): Promise<Buffer> => {
      const content = tarEntry('etc/build', Buffer.from(`layer of ${name} build ${build} ${os}/${architecture}\n`));
      const layer = await blob(content);
      const config = await blob(json({ architecture, os, created: '2026-12-01T09:00:00Z', config: { Labels: { build } }, rootfs: rootfsOf([content]) }));
      return json({
        schemaVersion: 2,
        mediaType: manifestType,
        config: { mediaType: 'application/vnd.oci.image.config.v1+json', ...config },
        layers: [{ mediaType: 'application/vnd.oci.image.layer.v1.tar', ...layer }],
      });
    };
    return { manifest, image };
  };

  // history/web: 1.2 names four images in turn; the first one stays tagged as stable, the second is an index of two platforms.
  const web = await push(earlierImages.moved.name);
  await web.manifest(earlierImages.moved.still, await web.image('101'), manifestType);
  const first = await web.image('118');
  await web.manifest('stable', first, manifestType);
  await web.manifest(earlierImages.moved.tag, first, manifestType);
  const amd = await web.manifest(digestOf(await web.image('124')), await web.image('124'), manifestType);
  const arm = await web.manifest(digestOf(await web.image('124', 'linux', 'arm64')), await web.image('124', 'linux', 'arm64'), manifestType);
  const index = json({
    schemaVersion: 2,
    mediaType: indexType,
    manifests: [
      { mediaType: manifestType, ...amd, platform: { os: 'linux', architecture: 'amd64' } },
      { mediaType: manifestType, ...arm, platform: { os: 'linux', architecture: 'arm64' } },
    ],
  });
  await web.manifest(earlierImages.moved.tag, index, indexType);
  await web.manifest(earlierImages.moved.tag, await web.image('131'), manifestType);
  await web.manifest(earlierImages.moved.tag, await web.image('137'), manifestType);

  // history/nightly: latest moved once by a push, then 149 more earlier images as rows, twelve hours apart, all within the retention.
  const nightly = await push(earlierImages.many.name);
  const night = await nightly.image('n-000');
  await nightly.manifest(earlierImages.many.tag, night, manifestType);
  await nightly.manifest(earlierImages.many.tag, await nightly.image('n-150'), manifestType);

  const repo = repoId(mainProject, 'images');
  const nightDigest = `decode(${lit(digestOf(night).slice('sha256:'.length))}, 'hex')`;
  const manifests = (name: string) => `${lit(name)} || '/_manifests/sha256:'`;
  psql(`
    BEGIN;
    -- The pushes of history/web happened over five weeks, by two people.
    UPDATE oci_tag_history h SET replaced_at = now() - (CASE WHEN rk = 1 THEN interval '2 days' WHEN rk = 2 THEN interval '12 days' ELSE interval '37 days' END),
                                 replaced_by = CASE WHEN rk = 2 THEN (SELECT id FROM principal WHERE kind = 'user' AND name = ${lit(kinds.admin)}) ELSE h.replaced_by END
      FROM (SELECT digest, row_number() OVER (ORDER BY replaced_at DESC, digest) AS rk FROM oci_tag_history
             WHERE repo_id = ${repo} AND name = ${lit(earlierImages.moved.name)} AND tag = ${lit(earlierImages.moved.tag)}) o
     WHERE h.repo_id = ${repo} AND h.name = ${lit(earlierImages.moved.name)} AND h.tag = ${lit(earlierImages.moved.tag)} AND h.digest = o.digest;
    UPDATE items i SET created_at = h.replaced_at - interval '6 days'
      FROM oci_tag_history h
     WHERE h.repo_id = ${repo} AND h.name = ${lit(earlierImages.moved.name)} AND i.repo_id = h.repo_id
       AND i.path = ${manifests(earlierImages.moved.name)} || encode(h.digest, 'hex');
    UPDATE oci_tag_history SET replaced_at = now() - interval '1 day'
     WHERE repo_id = ${repo} AND name = ${lit(earlierImages.many.name)} AND tag = ${lit(earlierImages.many.tag)};

    -- 149 more nightly images of latest, as rows beside the pushed one: the manifest's row and live item, and the tag's record.
    CREATE TEMP TABLE nights ON COMMIT DROP AS
      SELECT g, sha256(convert_to('history/nightly ' || g, 'UTF8')) AS digest, now() - (g * interval '12 hours') AS replaced_at FROM generate_series(2, 150) g;
    INSERT INTO oci_manifests (repo_id, name, digest, media_type, artifact_type, subject, size, content_size, annotations, annotations_cut, created_at,
                               attachment, image, config_digest, blobs, config_facts)
      SELECT m.repo_id, m.name, n.digest, m.media_type, m.artifact_type, m.subject, m.size, m.content_size + n.g * 7919, m.annotations, m.annotations_cut,
             n.replaced_at - interval '1 day', m.attachment, m.image, m.config_digest, m.blobs, m.config_facts
        FROM nights n, oci_manifests m
       WHERE m.repo_id = ${repo} AND m.name = ${lit(earlierImages.many.name)} AND m.digest = ${nightDigest}
      ON CONFLICT DO NOTHING;
    INSERT INTO items (repo_id, path, parent_path, kind, blob_sha256, size, media_type, created_at, created_by, modified_at, updated_at)
      SELECT i.repo_id, ${manifests(earlierImages.many.name)} || encode(n.digest, 'hex'), i.parent_path, 'file', i.blob_sha256, i.size, i.media_type,
             n.replaced_at - interval '1 day', i.created_by, n.replaced_at - interval '1 day', n.replaced_at - interval '1 day'
        FROM nights n, items i
       WHERE i.repo_id = ${repo} AND i.path = ${manifests(earlierImages.many.name)} || encode(${nightDigest}, 'hex') AND i.trashed_at IS NULL
      ON CONFLICT DO NOTHING;
    INSERT INTO oci_tag_history (repo_id, name, tag, digest, replaced_at, replaced_by)
      SELECT ${repo}, ${lit(earlierImages.many.name)}, ${lit(earlierImages.many.tag)}, n.digest, n.replaced_at,
             CASE WHEN n.g % 5 = 0 THEN NULL ELSE (SELECT id FROM principal WHERE kind = 'user' AND name = ${lit(kinds.power)}) END
        FROM nights n
      ON CONFLICT (repo_id, name, tag, digest) DO UPDATE SET replaced_at = EXCLUDED.replaced_at, replaced_by = EXCLUDED.replaced_by;
    COMMIT;
  `);
}
