import { mkdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { Browser, chromium, expect, request } from '@playwright/test';
import {
  Api,
  expectStatus,
  kinds,
  mainProject,
  otherProject,
  publicRemotesOnline,
  seedAuditMode,
  seedContent,
  seedGrants,
  seedLimits,
  seedPoliciesAndMappings,
  seedCiView,
  seedProjectsAndRepositories,
  seedRegistryPresets,
  seedUpstreamRegistries,
  seedUsage,
  syncAdvisories,
  syncEndOfLife,
  syncExploitProbabilities,
} from './seed';
import { authFile, edge, outDir, startPass, stateDir, theme } from './paths';
import { Schema } from './answer';
import { seedMalwareContent, seedMalwareVerdicts } from './malware';
import { seedSearchFiles } from './search-files';
import { seedSignatures, seedSignatureSettings, trustSettled } from './signatures';
import { resetImageScans, seedScannerReplicas } from './scanners';
import { seedBackupRuns } from './backups';
import { seedManagedMarkers } from './managed';
import { seedBastion, seedDistribution } from './bastions';
import { awaitBastionCatalogue } from './bastion-gui';
import { removeCachedSources, seedCachedVersions } from './cached';
import { seedCranCloud } from './cran';
import { seedRubygemsVersions } from './rubygems';
import { seedHexCache } from './hex';
import { seedDebDocs } from './debdocs';
import { seedDeprecations } from './deprecations';
import { seedFacts } from './facts';
import { seedUsedBy } from './used-by';
import { seedRoleArchives, seedRoles } from './roles';
import { LinkDownloads, seedFileLinks, seedForeignFileLinks, seedManyFileLinks } from './file-links';
import { seedOllamaKeys } from './ollama';
import { seedSizes } from './sizes';
import { seedCleanup } from './cleanup';
import { seedConanCleanup } from './conan-cleanup';
import { seedOllamaCacheTags, seedOllamaCleanup } from './ollama-cleanup';
import { seedProperties } from './properties';
import { seedOutboundProxies } from './outbound-proxies';
import { seedAssistant } from './assistant';
import { seedTrash } from './trash';
import { clearStorageQuotas, seedStorageQuotas } from './quotas';
import { seedIcons } from './icons';
import { seedNames } from './names';
import { seedOwners } from './owners';
import { seedExplain } from './explain';
import { seedDelegations } from './ci-delegations';
import { deleteDrafts } from './models';
import { seedVsxOwn } from './vsx';
import { seedInstance } from './older-seed';

/**
 * The global setup of `make ui-renders`: waits for the edge (the dev server of the UI development profile), seeds the data
 * through the API as the break-glass account, signs the kinds of user in through the profile's sign-in provider and
 * keeps their sessions for the renders, and publishes the packages and files as the power user. A seed that is refused on an instance
 * an earlier pass seeded says how to end that instance's data (older-seed.ts).
 */
export default async function setup(): Promise<void> {
  // A run of every screen starts from an empty folder; a run of some (--grep, a part) replaces their pictures and keeps the rest, which
  // its contact sheet does not count (startPass, Q-UI-2157).
  startPass();
  if (process.env['UI_RENDERS_CLEAN'] === '1') rmSync(outDir, { recursive: true, force: true });
  mkdirSync(join(outDir, '.auth'), { recursive: true });
  await waitForEdge();
  await seedInstance(stateDir, seed);
}

/** The data and the sessions of a pass. */
async function seed(): Promise<void> {
  const password = readFileSync(join(stateDir, 'secrets', 'break-glass-password'), 'utf8').trim();
  const ctx = await request.newContext({ baseURL: edge, ignoreHTTPSErrors: true, extraHTTPHeaders: { Origin: edge } });
  await expectStatus(await ctx.post('/auth/local/login', { data: { username: 'admin', password } }), [204], 'break-glass sign-in');
  const admin = await Api.of(ctx, edge);
  await seedTheme(admin);
  await seedAuditMode(admin);
  await seedProjectsAndRepositories(admin);
  await seedIcons(admin);
  // Before any upload: a quota a run before reached refuses the uploads of this one (quotas.ts).
  await clearStorageQuotas(admin);
  // The roles the remote galaxy read, written as its fills would have (R-ANS-056): the profile reaches no Galaxy.
  await seedRoles(admin);
  await seedUpstreamRegistries(admin);
  await seedRegistryPresets(admin);
  await seedBastion(admin);
  // After the repositories and the registrations: a Bastion serves only what it distributes (R-AUTHZ-043).
  await seedDistribution(admin);

  const browser = await chromium.launch();
  try {
    for (const kind of ['plain', 'power', 'admin', 'auditor'] as const) await signIn(browser, kind);
    await seedGrants(admin);
    // Before the power user's requests: its rule at the main project makes it a caller at the limit (R-UI-183).
    await seedLimits(admin);
    // After the CI issuer (seedLimits) and the group and service accounts (seedGrants) their entries and grants name.
    await seedPoliciesAndMappings(admin);
    await seedCiView(admin);
    // After the issuer and its system mappings: the delegations of its mappings and the power user's mappings (R-CI-023).
    await seedDelegations(admin);
    // After the project's member, repository, policy and CI mapping: the pipeline that provisions them marks them (R-TFP-013).
    await seedManagedMarkers(admin);
    const linkDownloads = await publishAsPowerUser(browser, admin);
    // After the power user's links to the file: the administrator's and the auditor's beside them, the auditor's paused.
    await seedForeignFileLinks(admin, browser);
    await removeCachedSources(admin);
    await plainUserToken(browser);
    // After the technical tokens and the sign-ins, whose principals the usage names (R-LIM-001).
    seedUsage();
    // After the content, whose own few kilobytes the counters hold: the gross sizes from KiB to TiB (R-STOR-049, R-OPS-004).
    seedSizes();
    // After the content, whose blobs the verdicts name, and the auditor's sign-in, who released two of them (R-MAL-024, R-MAL-025).
    await seedMalwareContent(admin);
    // The files of the file search's renders (R-UI-015); before the verdicts, which leave a file without one waiting.
    await seedSearchFiles(admin);
    seedMalwareVerdicts();
    // The scanner replicas, with the database in use the verdicts name (R-OPS-048).
    seedScannerReplicas();
    // A week of backup runs, which the profile's lane never writes (R-UI-048).
    seedBackupRuns();
    // The image scanning as a backend without a scanner has it, whatever one ran on the instance before: no database, every scan waiting.
    resetImageScans();
    // The anchors, the switch, a block and the generic file with its signature files, then the signatures of the content with their
    // verdicts, after the long sync so that the worker's own record of the signature files is done (R-SIG-035 to R-SIG-038).
    await seedSignatureSettings(admin);
    await syncAdvisories(admin);
    // After the content, whose runtimes it judges (R-VULN-056).
    await syncEndOfLife(admin);
    // The scores of the advisories' CVE aliases, which a finding's list reads when it is listed (R-VULN-030).
    await syncExploitProbabilities(admin);
    // Not while the trust job judges the rows of an earlier epoch again: it would overwrite the seed's (signatures.ts trustSettled).
    await trustSettled(admin);
    seedSignatures();
    // A few cleanup rules and their runs, after the content they mark: no run deletes (storage.md R-STOR-037 to R-STOR-042).
    await seedCleanup(admin);
    // A remote Ollama repository's rules, after its two cached tags (ollama-cleanup.ts, R-STOR-039).
    await seedOllamaCleanup(admin);
    // A rule over a Conan repository's recipe revisions (conan-cleanup.ts, R-STOR-038).
    await seedConanCleanup(admin);
    // The claims and reservations of the section Names, after the power user's publishes under them (R-UI-087, Q-UI-1730).
    await seedNames(admin);
    // A name published under a reservation and a package of five owners (R-API-048), after the reservations they lie under.
    await seedOwners(admin, browser);
    // The power user's read-only token and a CI mapping whose grant renders from a job's claims, which the explainer explains.
    await seedExplain(admin, browser);
    // The property sets and the properties of a file, a folder and a version's file, after the content they annotate (R-STOR-020, R-STOR-021).
    await seedProperties(admin);
    // Two named outbound proxies, the default of nothing and named by no remote, so nothing the profile fetches uses them (R-REPO-037).
    await seedOutboundProxies(admin);
    // The assistant's model endpoint with a sealed key, which nothing of the profile asks (R-AGENT-001).
    await seedAssistant(admin);
    // The remotes of public registries were offline through the seed, which so reached no public registry.
    await publicRemotesOnline(admin);
    // The profile's Bastion mirrors the public catalogue of the seed (R-UI-230): after everything the catalogue shows.
    await awaitBastionCatalogue(admin);
    // Last of the content, against the sizes: a project near its quota, one over it (which refuses every upload after it), one at a
    // quarter, and a repository's own (R-STOR-029, quotas.ts).
    await seedStorageQuotas(admin);
    // The downloads through the power user's link, which a replica wrote meanwhile (file-links.ts).
    await linkDownloads(admin);
    for (const kind of ['plain', 'power', 'admin'] as const) await openRecent(browser, kind);
  } finally {
    await browser.close();
    await ctx.dispose();
  }
}

/** The edge answers once Quader behind the dev server does; `deploy/ui-dev/renders.sh` started both or found them running. */
/**
 * The installation's theme of the run (UI_RENDERS_THEME, R-UI-294): every page of every kind of user shows it. A theme the profile's
 * configuration declares answers 409; the run then needs that theme.
 */
async function seedTheme(admin: Api): Promise<void> {
  const res = await admin.put('/api/v1/system/theme', { theme });
  if (res.status() === 409) {
    const now = (await (await admin.get('/api/v1/system/theme')).json()) as Schema<'ThemeSetting'>;
    if (now.theme !== theme) throw new Error(`UI_RENDERS_THEME=${theme}: the profile's configuration declares ${now.theme}`);
    return;
  }
  await expectStatus(res, [200], `set the installation's theme to ${theme}`);
}

async function waitForEdge(): Promise<void> {
  const ctx = await request.newContext({ baseURL: edge, ignoreHTTPSErrors: true });
  try {
    for (let i = 0; i < 120; i++) {
      const res = await ctx.get('/api/v1/auth/login-options').catch(() => null);
      if (res?.ok()) {
        const options = (await res.json()) as { providers: { id: string; available: boolean }[] };
        if (options.providers.some((p) => p.id === 'ui-dev' && p.available)) return;
      }
      await new Promise((r) => setTimeout(r, 1000));
    }
    throw new Error(`${edge} did not offer the sign-in provider ui-dev within two minutes: is make ui-dev-backend running?`);
  } finally {
    await ctx.dispose();
  }
}

/**
 * Signs one kind of user in through the provider's page and keeps the session (`.out/ui-renders/.auth/<kind>.json`). A
 * stored theme is cleared, so the browser's colour scheme decides, as "Follow the system" does (R-API-021).
 */
async function signIn(browser: Browser, kind: keyof typeof kinds): Promise<void> {
  const context = await browser.newContext({ baseURL: edge, ignoreHTTPSErrors: true });
  try {
    const page = await context.newPage();
    await page.goto('/ui/login');
    await page.getByRole('button', { name: /UI development users/ }).click();
    await page.getByRole('button', { name: new RegExp(`\\(${kinds[kind]}\\)`) }).click();
    // The login returns under the dev server's base href, /ui/ (UI-A-49): the start page opens signed in.
    await page.waitForURL((url) => url.origin === edge && url.pathname.startsWith('/ui/'));
    // By its place, not its words: the German pass signs in through the German app (UI_RENDERS_LOCALE=de).
    await expect(page.locator('button.user-button')).toBeVisible({ timeout: 30_000 });
    const api = await Api.of(context.request, edge);
    const prefs = await api.get('/api/v1/users/me/preferences');
    await expectStatus(prefs, [200], `preferences of ${kinds[kind]}`);
    // The system's mode and the installation's theme (seedTheme): the renders take both schemes and the run's theme.
    const reset = await api.patch('/api/v1/users/me/preferences', { scheme: null, theme: null }, { 'If-Match': prefs.headers()['etag'] ?? '*' });
    await expectStatus(reset, [200], `reset the mode and the theme of ${kinds[kind]}`);
    await context.storageState({ path: authFile(kind) });
  } finally {
    await context.close();
  }
}

/**
 * Two repositories opened before, so that the side bar of the main area shows its folding group "Recently opened" (R-UI-167;
 * browser storage, kept with the session); after the grants, so that every kind may open them.
 */
async function openRecent(browser: Browser, kind: keyof typeof kinds): Promise<void> {
  const context = await browser.newContext({ baseURL: edge, ignoreHTTPSErrors: true, storageState: authFile(kind) });
  try {
    const page = await context.newPage();
    for (const key of ['assets', 'npm-internal']) {
      await page.goto(`/ui/projects/${mainProject}/repositories/${key}`);
      await expect(page.getByRole('heading', { level: 1, name: key })).toBeVisible({ timeout: 30_000 });
    }
    await context.storageState({ path: authFile(kind) });
  } finally {
    await context.close();
  }
}

/**
 * One personal token of the plain user, so that the token pages show a list and the closed section Advanced with **Revoke all
 * tokens** (the profile's, the user's in the admin area). Made once: a second run finds it and leaves it.
 */
async function plainUserToken(browser: Browser): Promise<void> {
  const context = await browser.newContext({ baseURL: edge, ignoreHTTPSErrors: true, storageState: authFile('plain') });
  try {
    const api = await Api.of(context.request, edge);
    const listed = await api.get('/api/v1/tokens?owner=me&state=active');
    await expectStatus(listed, [200], 'the plain user\'s tokens');
    const items = ((await listed.json()) as { items: { description: string }[] }).items;
    if (items.some((t) => t.description === 'laptop')) return;
    const created = await api.post('/api/v1/tokens', { description: 'laptop', ttlSeconds: 30 * 86_400, selfRotatable: false });
    await expectStatus(created, [201], 'create the plain user\'s token');
  } finally {
    await context.close();
  }
}

/**
 * The power user's packages and files, with a personal access token of an hour that is revoked afterwards; returns the wait for the
 * downloads through its link. The break-glass account points the remotes of CRAN's cloud mirror and of rubygems.org at their fill (filledFrom).
 */
async function publishAsPowerUser(browser: Browser, admin: Api): Promise<LinkDownloads> {
  const context = await browser.newContext({ baseURL: edge, ignoreHTTPSErrors: true, storageState: authFile('power') });
  try {
    const api = await Api.of(context.request, edge);
    // The membership was granted a moment ago; the epoch of R-AUTHZ-032 makes every replica decide with it.
    const me = await api.get('/api/v1/authz/me');
    await expectStatus(me, [200], 'authz/me');
    const created = await api.post('/api/v1/tokens', { description: 'make ui-renders seed', ttlSeconds: 3600, scope: { inherit: true } });
    await expectStatus(created, [201], 'create the seed token');
    const token = (await created.json()) as { id: string; value?: string; token?: string };
    const value = token.value ?? token.token;
    if (!value) throw new Error('the token answer carries no value');
    let linkDownloads: LinkDownloads;
    try {
      await seedContent(context.request, edge, value);
      await deleteDrafts((url) => admin.delete(url), otherProject);
      await seedVsxOwn(admin, context.request, otherProject, value);
      await seedCachedVersions(context.request, edge, value);
      // After the CRAN uploads beside the offline remote, which then stores no index (R-REPO-048 step 3).
      await seedCranCloud(admin, context.request, otherProject, value);
      // After the gems, whose list the remote of rubygems.org stores before it goes online (rubygems.ts).
      await seedRubygemsVersions(admin, context.request, otherProject, value);
      // After the Hex releases: the remote of hex-local in the main project fetches two of them (hex.ts).
      await seedHexCache(admin, context.request, otherProject, mainProject, value);
      // The archives of two of the remote's roles, whose rows seedRoles wrote (roles.ts).
      await seedRoleArchives(context.request, value);
      // A second cached tag of the remote model, pulled after the first while its source stands (ollama-cleanup.ts).
      await seedOllamaCacheTags(context.request, value);
      await seedDebDocs(context.request, value);
      await seedDeprecations(context.request, value);
      await seedFacts(context.request, edge, value);
      await seedUsedBy(context.request, edge, value);
      linkDownloads = await seedFileLinks(context.request, value, api);
      await seedManyFileLinks(api);
      await seedOllamaKeys(api);
      // After the content: the deletions of the trash can's renders (trash.ts).
      await seedTrash(context.request, edge, value);
    } finally {
      await expectStatus(await api.delete(`/api/v1/tokens/${token.id}`), [204, 404], 'revoke the seed token');
    }
    writeFileSync(join(outDir, '.auth', 'seeded'), `${mainProject}\n`);
    return linkDownloads;
  } finally {
    await context.close();
  }
}
