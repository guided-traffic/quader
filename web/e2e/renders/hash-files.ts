import { Page } from '@playwright/test';
import { factsImages } from './seed';

/*
 * The files browser of the repositories whose folders or files are named by a hash (R-UI-283, Q-UI-158560): an image's manifests and parts,
 * a Hugging Face model's commits. Conan's are conan.ts's. No data of their own: the seed's image of six platforms and its stub model.
 */

/**
 * An OCI repository's files: its root, an image's manifests by their tags, a platform's by the platform and a tag of its index, the
 * attestation's by the image; the image's layers and configs with one digest opened behind its button; the page of one manifest.
 */
export async function* ociFilesWalk(page: Page): AsyncGenerator<string> {
  const rows = page.locator('quader-folder-view tbody tr');
  await rows.first().waitFor();
  yield '';
  const root = page.url();
  await page.goto(`${root}/${factsImages.index}/_manifests`);
  await rows.nth(7).waitFor();
  yield 'manifests';
  await rows.first().locator('a.entry').click();
  await page.locator('quader-file-view .file-facts').waitFor();
  yield 'manifest';
  await page.goto(`${root}/${factsImages.index}/_blobs`);
  await rows.nth(4).waitFor();
  const button = rows.first().locator('quader-hash-details button');
  if (await button.count()) {
    await button.click();
    await page.locator('.cdk-overlay-container .hash-facts code').first().waitFor();
  }
  yield 'parts';
}

/** A model's folder in a Hugging Face repository's files: its commits by their branches, tags and times; then the folder of one commit. */
export async function* huggingFaceFilesWalk(page: Page): AsyncGenerator<string> {
  const rows = page.locator('quader-folder-view tbody tr');
  await rows.nth(1).waitFor();
  yield '';
  await rows.first().locator('a.entry').click();
  await page.locator('.here-name').waitFor();
  await page.waitForURL(/\/[0-9a-f]{40}$/);
  await rows.first().waitFor();
  yield 'commit';
}
