import { Locator, Page, expect } from '@playwright/test';
import { Schema, amend, answer as respond } from './answer';
import { Api, expectStatus, mainProject, psql } from './seed';
import { locale } from './paths';
import { settleAct } from './settle';
import { ui } from '../texts';

/**
 * The Bastions screen's direct reads from the object store (bastion.md R-BAS-071), answered in the browser: the render profile has no
 * registration and one plain connection, so two registrations with their replicas and tokens, the switch off and on, and connections a
 * Bastion cannot read (a failed link check, an http address, an encrypted one under a host of Quader) beside an encrypted one it reads
 * with each file's key are answers of the walks. Nothing is saved: the switch is never sent.
 */

type Bastion = Schema<'Bastion'>;
type Report = Schema<'BastionReplicaStatus'>;
type Connection = Schema<'DownloadLinkSettings'>['connections'][number];

const DAY = 86_400_000;

/** A link check the store answered 403 with no bytes (Q-UI-996): the fields the pages word the reason from. */
export const forbiddenLink: NonNullable<Connection['reasons'][number]['check']> = { outcome: 'unexpected_answer', status: 403, bytes: 0, expectedStatus: 200, expectedBytes: 2048 };
const at = (days: number): string => new Date(Date.now() + days * DAY).toISOString();

/** The read of a Bastion's projects (R-BAS-134), which a walk answers wherever it answers the registrations. */
const projectsUrl = (url: URL): boolean => /\/api\/v1\/bastions\/[^/]+\/projects$/.test(url.pathname);

/** Forgets the viewer's folds (Q-UI-1640): a walk starts on the page's rule, every card folded (Q-UI-1665), and leaves none behind. */
const clearFolds = (page: Page): Promise<void> =>
  page.evaluate(() => {
    for (const k of Object.keys(localStorage)) if (k.startsWith('quader.admin.bastions.open.')) localStorage.removeItem(k);
  });

/** The card of the Bastion `name` on the page. */
const cardOf = (page: Page, name: string): Locator =>
  page.locator('main quader-bastion-card').filter({ has: page.locator('[data-testid="bastion-name"]', { hasText: new RegExp(`^${name}$`) }) });

/** Opens the cards of `names` by their chevron where they are folded, each once the one before it stands open: it moves the next (Q-UI-2584). */
async function openCards(page: Page, ...names: readonly string[]): Promise<void> {
  for (const name of names) {
    const fold = cardOf(page, name).locator('.head button.fold');
    if ((await fold.getAttribute('aria-expanded')) !== 'true') await fold.click();
    await expect(fold).toHaveAttribute('aria-expanded', 'true');
    await settleAct(page);
  }
}

function contact(replica: string, address: string, baseUrl: string, minutesAgo: number, over: Partial<Schema<'BastionContact'>> = {}): Schema<'BastionContact'> {
  return {
    replica,
    presence: minutesAgo > 5 ? 'silent' : 'running',
    contactAt: at(-minutesAgo / 1440),
    clientAddress: address,
    release: '0.42.0',
    interfaceVersion: 9,
    baseUrl,
    edgeLimit: 'rps=1000; connections=256',
    catalogueKept: null,
    tokenId: null,
    ...over,
  };
}

/** The limits of a new registration (R-LIM-046, R-BAS-093): the preset Internet in Enforce, 200 MB/s. */
function limits(over: Partial<Schema<'BastionLimits'>> = {}): Schema<'BastionLimits'> {
  return {
    mode: 'enforce',
    preset: 'internet',
    flood: {
      anonymous: { requestsPerSecond: 50, burst: 1000, missesPerMinute: 1000 },
      authenticated: { requestsPerSecond: 200, burst: 4000, missesPerMinute: 4000 },
      gui: { requestsPerSecond: 20, burst: 100 },
      failedAuth: { maxFailures: 20, windowSeconds: 600, timeoutSeconds: 900 },
      blocking: { threshold: 3000, windowSeconds: 60, durationSeconds: 900, maxDurationSeconds: 86400 },
      exemptNetworks: [],
    },
    slots: { maxConcurrent: 64, anonymousShare: 0.25, queueTimeoutMillis: 5000 },
    throughput: { bytesPerSecond: 200_000_000, anonymousShare: 0.25, bytesPerHour: { anonymous: null, signedIn: null, catalogue: null } },
    anonymousCeiling: { requestsPerSecond: 100, burst: 2000, requestsPerHour: 36000 },
    ...over,
  };
}

/** How a replica without Valkey counts (R-BAS-137): alone, one of `replicas`, none fewer. */
function alone(replicas: number, state: Report['sharedState']['state'] = 'per_replica'): Report['sharedState'] {
  return { state, replicas, minReplicas: replicas, blocked: null, limited: null };
}

/** How the replicas behind a Valkey count: together, `blocked` addresses and `limited` callers; null is not counted. */
function shared(replicas: number, blocked: number | null = 0, limited: number | null = 0): Report['sharedState'] {
  return { state: 'shared', replicas, minReplicas: replicas, blocked, limited };
}

/** What a replica reported a minute ago (R-LIM-045): half of the card's line, the read rate near its cap, blocks. */
function report(replica: string, blocks: Report['blocks'], over: Partial<Report> = {}): Report {
  return {
    replica,
    presence: 'running',
    reportedAt: at(-1 / 1440),
    leaving: false,
    configuration: { revision: 4 },
    behind: false,
    // The volume backend: each replica's cache is its own, and the card names the fullest (Q-UI-85430).
    cache: { shared: false, bytes: 7_000_000_000, capacityBytes: 10_000_000_000, hits: 9_700, misses: 300, evictions: 12, protectedBytes: 4_500_000_000 },
    // 66 of the 75 MB/s of one replica: the meter close to its share, in the warning colour.
    throughput: { limited: false, shareBytesPerSecond: 75_000_000, bytesPerSecondByClass: { anonymous: 18_000_000, signedIn: 46_000_000, catalogue: 2_000_000 } },
    limited: 2,
    blocked: blocks.length,
    blocks,
    // Working (R-BAS-133): no disable applied, nothing to confirm.
    operation: { disabled: null, running: 0 },
    // Two replicas without Valkey (R-BAS-137): each counts alone, and the line under Now says so.
    sharedState: alone(2),
    ...over,
  };
}

function token(id: string, description: string, hint: string, createdDays: number, expiresDays: number): Schema<'BastionTokenSummary'> {
  return { id, hint, description, createdAt: at(-createdDays), expiresAt: at(expiresDays), lastUsedAt: at(-0.002), declared: false };
}

/**
 * `partners`, off, with short values (a pod name of 31 characters, a base URL of 28, an IPv4 address), and `dmz-frankfurt-edge`, the
 * longest name of the rule but two, on, with long ones: a pod name of 63 characters (the most Kubernetes allows), a base URL of 51, an
 * IPv6 address of 39, a token that expires in 20 days beside one of a year. The tables keep one form at a width whatever they hold
 * (Q-UI-959). The addresses each Bastion connects from (R-UI-243): `partners` lists none, `dmz-frankfurt-edge` the /64 of its two
 * replicas and not the IPv4 address of a third contact. `dmz-hamburg` is registered and never contacted: no token, no replica, its web interface off.
 * The sections Replicas and Tokens (Q-UI-1622, Q-UI-1623): `dmz-frankfurt-edge` runs two versions and has a token expiring in 20 days,
 * `partners` one in 21, so their sections warn and open by themselves; `dmz-munich` is healthy, every section closed and one line.
 */
function registrations(frankfurtOn: boolean, handovers: readonly NonNullable<Report['handovers']>[number][] = []): Schema<'BastionList'> {
  return {
    items: [
      {
        id: '0192f0c4-7a7e-7b51-9b1e-2f0d6c9e1a40',
        name: 'dmz-frankfurt-edge',
        description: 'The DMZ of the Frankfurt data centre, for the build agents of our partners',
        disabled: null,
        state: 'connected',
        running: 0,
        asOf: at(0),
        belowMinimum: [],
        overNumber: null,
        declared: null,
        switches: { handover: frankfurtOn, gui: true, docs: true, hideRepositories: false },
        // What the main installation last built for its web interface (R-BAS-104): built a few minutes ago in the walks of the direct
        // reads, nothing while the main installation admits no request without a credential in the walk of the limits.
        catalogue: frankfurtOn
          ? { outcome: 'built', reason: null, checkedAt: at(-3 / 1440), builtAt: at(-40 / 1440), failing: null }
          : { outcome: 'stopped', reason: 'anonymous_requests_refused', checkedAt: at(-3 / 1440), builtAt: null, failing: null },
        // Custom, in Audit, at 150 MB/s with a flood figure above the edge's (R-UI-240): every state of the card's section at once.
        limits: limits({
          mode: 'audit',
          preset: 'custom',
          flood: { ...limits().flood, anonymous: { requestsPerSecond: 80, burst: 1600, missesPerMinute: 1000 }, exemptNetworks: ['198.51.100.0/24'] },
          throughput: { bytesPerSecond: 150_000_000, anonymousShare: 0.25, bytesPerHour: { anonymous: 50_000_000_000, signedIn: null, catalogue: null } },
        }),
        status: [
          // What this replica met reading the handovers per connection (R-BAS-075): the walk of the reads gives some.
          report('quader-bastion-dmz-frankfurt-edge-partners-eu1-6f8b9c7d4f-x2k4q', [{ address: '203.0.113.9/32', until: at(0.01), reason: 'refusals' }], { handovers: [...handovers] }),
          report('quader-bastion-dmz-frankfurt-edge-partners-eu1-6f8b9c7d4f-m8v2j', [
            { address: '203.0.113.9/32', until: at(0.01), reason: 'refusals' },
            { address: '2001:db8:4::/64', until: at(0.02), reason: 'failed_auth' },
          ]),
        ],
        // The /64 its two replicas leave from; a third contact came from an IPv4 address it does not list (R-UI-243).
        egress: ['2001:db8:85a3::/64'],
        createdAt: at(-120),
        tokens: [
          token('0192f0d1-1c2a-7c3e-8a51-6f7d2b9c4e43', 'frankfurt 2027, rolled out with the release of the build agents in January', 'qdr_bst_Xw7p', 2, 365),
          token('0192f0d1-1c2a-7c3e-8a51-6f7d2b9c4e42', 'frankfurt 2026', 'qdr_bst_9Hd2', 345, 20),
        ],
        contacts: [
          contact('quader-bastion-dmz-frankfurt-edge-partners-eu1-6f8b9c7d4f-x2k4q', '2001:0db8:85a3:0000:0000:8a2e:0370:7334', 'https://packages.dmz-frankfurt.partners.example.com', 1, {
            edgeLimit: 'rps=60; connections=256',
            catalogueKept: false,
            tokenId: '0192f0d1-1c2a-7c3e-8a51-6f7d2b9c4e43',
          }),
          // A replica still on the release before (Q-UI-1622): the section Replicas warns and opens by itself.
          contact('quader-bastion-dmz-frankfurt-edge-partners-eu1-6f8b9c7d4f-m8v2j', '2001:0db8:85a3:0000:0000:8a2e:0370:7335', 'https://packages.dmz-frankfurt.partners.example.com', 2, {
            edgeLimit: 'rps=60; connections=256',
            catalogueKept: false,
            release: '0.41.3',
            tokenId: '0192f0d1-1c2a-7c3e-8a51-6f7d2b9c4e42',
          }),
          // From an address the list does not hold: no replica of the numbers, its line under the list, its address offered (Q-BAS-152060).
          contact('quader-bastion-5c9d7f6b8-q7w3n', '198.51.100.21', 'https://packages.dmz-frankfurt.partners.example.com', 2, {
            edgeLimit: 'rps=60; connections=256',
            catalogueKept: false,
            presence: 'unlisted',
            tokenId: '0192f0d1-1c2a-7c3e-8a51-6f7d2b9c4e43',
          }),
        ],
      },
      {
        id: '0192f0c4-7a7e-7b51-9b1e-2f0d6c9e1a41',
        name: 'partners',
        description: 'The partner network',
        disabled: null,
        state: 'connected',
        running: 0,
        asOf: at(0),
        belowMinimum: [],
        overNumber: null,
        // Declared in the Helm values (R-BAS-127, Q-UI-1497 to Q-UI-1499): the lock line with the Secret, no Delete, the networks in
        // their fields and the warning of its replica's unlisted address with its Add, unavailable (R-UI-270), the declared token
        // without an expiry and without Revoke beside one issued on the screen.
        declared: { since: at(-2), secretName: 'quader-bastion-token' },
        // The web interface on, but the address its replica reported is not listed: the builder stops and says why (R-BAS-104).
        switches: { handover: false, gui: true, docs: false, hideRepositories: false },
        catalogue: { outcome: 'stopped', reason: 'bastion_base_url_unknown', checkedAt: at(-3 / 1440), builtAt: null, failing: null },
        // A new registration's limits, and no replica that reported its state (R-UI-240).
        limits: limits(),
        status: [],
        egress: ['10.252.0.0/16'],
        createdAt: at(-170),
        // The declared token as the server stored it (its phrase); the screen names it itself (Q-UI-1629). The issued one expires in
        // three weeks: the section Tokens warns and opens by itself (Q-UI-1623).
        tokens: [
          { ...token('0192f0d1-1c2a-7c3e-8a51-6f7d2b9c4e44', '', 'qdr_bst_Lm4c', 2, 0), expiresAt: null, declared: true },
          token('0192f0d1-1c2a-7c3e-8a51-6f7d2b9c4e41', 'partners 2026', 'qdr_bst_3kQ9', 165, 21),
        ],
        contacts: [contact('quader-bastion-7d9c5b8f6-p4r7t', '203.0.113.7', 'https://packages.example.com', 1, { tokenId: '0192f0d1-1c2a-7c3e-8a51-6f7d2b9c4e44' })],
      },
      {
        id: '0192f0c4-7a7e-7b51-9b1e-2f0d6c9e1a42',
        name: 'dmz-hamburg',
        description: '',
        disabled: null,
        state: 'noContact',
        running: 0,
        asOf: at(0),
        belowMinimum: [],
        overNumber: null,
        declared: null,
        // Registered a moment ago and never contacted: no token, no replica, no report, the web interface off, nothing built (Q-UI-1616:
        // its section in plain view all the same).
        switches: { handover: false, gui: false, docs: false, hideRepositories: false },
        catalogue: null,
        limits: limits(),
        status: [],
        egress: [],
        createdAt: at(-0.01),
        tokens: [],
        contacts: [],
      },
      {
        id: '0192f0c4-7a7e-7b51-9b1e-2f0d6c9e1a43',
        name: 'dmz-munich',
        description: 'The DMZ of the Munich office',
        disabled: null,
        state: 'connected',
        running: 0,
        asOf: at(0),
        belowMinimum: [],
        overNumber: null,
        declared: null,
        // Healthy (W-39's 2.2): one replica a minute ago, its address listed, a token a year away, the web interface built, the direct
        // reads off, Internet in Enforce at 200 MB/s: every section closed and one line.
        switches: { handover: false, gui: true, docs: true, hideRepositories: false },
        catalogue: { outcome: 'built', reason: null, checkedAt: at(-3 / 1440), builtAt: at(-60 / 1440), failing: null },
        limits: limits(),
        status: [
          report('quader-bastion-dmz-munich-5c7d9f8b6-q7w3n', [], {
            limited: 0,
            throughput: { limited: false, shareBytesPerSecond: 75_000_000, bytesPerSecondByClass: { anonymous: 9_000_000, signedIn: 32_000_000, catalogue: 0 } },
            sharedState: alone(1),
          }),
        ],
        egress: ['192.0.2.64/28'],
        createdAt: at(-60),
        tokens: [token('0192f0d1-1c2a-7c3e-8a51-6f7d2b9c4e45', 'munich 2027', 'qdr_bst_Q2vn', 30, 365)],
        contacts: [contact('quader-bastion-dmz-munich-5c7d9f8b6-q7w3n', '192.0.2.70', 'https://packages.dmz-munich.example.com', 1, { edgeLimit: 'rps=1000; connections=256' })],
      },
    ],
  };
}

function connection(name: string, endpoint: string, over: Partial<Connection> = {}): Connection {
  return { name, encrypted: false, endpoint, publicAddress: null, usable: true, reasons: [], handoverUsable: true, handoverReasons: [], ...over };
}

/** One connection, which a Bastion can read: the card shows the switch and its sentence alone. */
const readable = [connection('default', 'https://object.storage.eu01.onstackit.cloud', { publicAddress: 'https://objects.example.com' })];

/**
 * A connection a Bastion can read, one whose link check failed, one on an in-cluster http address, an encrypted one a Bastion reads with
 * each file's key (no line) and an encrypted one whose address lies under a host of Quader (Q-BAS-300).
 */
const blocked = [
  ...readable,
  connection('eu-backup-frankfurt', 'https://s3.backup.eu-central-2.example.net', {
    usable: false,
    handoverUsable: false,
    reasons: [{ code: 'link_check_failed', detail: "the link answered 403 with 0 bytes, want 200 with the probe's 2048", check: forbiddenLink }],
    handoverReasons: [{ code: 'link_check_failed', detail: "the link answered 403 with 0 bytes, want 200 with the probe's 2048", check: forbiddenLink }],
  }),
  connection('onprem', 'http://seaweedfs.quader-storage.svc:8333', {
    usable: false,
    handoverUsable: false,
    reasons: [{ code: 'not_https', detail: null }],
    handoverReasons: [{ code: 'not_https', detail: null }],
  }),
  connection('archive', 'https://objects.archive.internal.example.com', { encrypted: true, usable: false, reasons: [{ code: 'encrypted', detail: null }] }),
  connection('vault-eu-west', 'https://vault.s3.quader.example.com', {
    encrypted: true,
    usable: false,
    reasons: [{ code: 'encrypted', detail: null }, { code: 'quader_host', detail: 'quader.example.com' }],
    handoverUsable: false,
    handoverReasons: [{ code: 'quader_host', detail: 'quader.example.com' }],
  }),
];

/**
 * The registration of the seed (R-BAS-004, R-BAS-007): a Bastion that reported its base URL at a contact of one replica a moment ago, so
 * that **Set up client** offers it under **Install from** and answers its snippets (`setup-npm-bastion`). The base URL is an entry of
 * `server.additional_base_urls` of the profile (deploy/ui-dev/config.sh), as the setup answer requires. It holds one token, and the
 * contact is written as a Bastion's handshake with that token leaves it, through the profile's database: the profile runs no Bastion.
 * A second run finds the registration and its token and moves the contact to now.
 */
export const seededBastion = { name: 'dmz-berlin', baseUrl: 'https://packages.dmz-berlin.example.com' } as const;

export async function seedBastion(admin: Api): Promise<void> {
  const created = await admin.post('/api/v1/bastions', { name: seededBastion.name, description: 'The DMZ of the Berlin office, for the build agents of our partners' });
  await expectStatus(created, [201, 409], `the Bastion ${seededBastion.name}`);
  // The token its chart reads, issued once: the replica made contact with it.
  const read = await admin.get(`/api/v1/bastions/${seededBastion.name}`);
  await expectStatus(read, [200], `the Bastion ${seededBastion.name}`);
  if (((await read.json()) as { tokens: unknown[] }).tokens.length === 0) {
    const token = await admin.post(`/api/v1/bastions/${seededBastion.name}/tokens`, { description: 'berlin 2026' });
    await expectStatus(token, [201], `a token of the Bastion ${seededBastion.name}`);
  }
  psql(`INSERT INTO bastion_contact (bastion_id, replica, contact_at, client_address, release, interface_version, base_url, token_id)
SELECT p.id, 'quader-bastion-6c9f7d5b8-k2m4x', now(), '192.0.2.41', '0.42.0', 6, '${seededBastion.baseUrl}',
       (SELECT t.id FROM api_token t WHERE t.principal_id = p.id ORDER BY t.created_at DESC LIMIT 1)
  FROM principal p WHERE p.kind = 'bastion' AND p.name = '${seededBastion.name}'
ON CONFLICT (bastion_id, replica) DO UPDATE SET contact_at = now(), base_url = EXCLUDED.base_url, token_id = EXCLUDED.token_id;
UPDATE api_token t SET last_used_at = now(), last_used_addr = '192.0.2.41'
  FROM principal p WHERE t.principal_id = p.id AND p.kind = 'bastion' AND p.name = '${seededBastion.name}';`);
  await seedBastionConfiguration(admin);
}

/**
 * What the Bastions of the profile distribute (bastion.md R-BAS-134, authorization.md R-AUTHZ-043): a Bastion serves nothing until an
 * administrator allows a project and its Owner chooses the repository. The profile's own Bastion `ui-dev` (deploy/ui-dev/bastion.sh)
 * distributes every public repository of the installation, the project upstream's included, so its web interface keeps the catalogue its
 * renders show; the seed's registration `dmz-berlin` distributes the private generic repository `assets` (its file shared by link) and
 * the npm repository and the image repository whose **Set up client**
 * offers it as the place to install from (`setup-npm-bastion`, `setup-oci-bastion`) and whose panels offer it as **From**, and the
 * well-known `upstream/ubuntu`, whose tower stands beside its level on **Upstream registries** (R-UI-271). A registration that does not
 * exist (a run with UI_BASTION=0 has no `ui-dev`) is left out. Every
 * write is idempotent: a second run changes nothing.
 */
export async function seedDistribution(admin: Api): Promise<void> {
  const chosen = new Map<string, Set<string>>(); // "<project>/<key>" → the Bastions that distribute it
  const choose = (repository: string, bastion: string): void => {
    chosen.set(repository, (chosen.get(repository) ?? new Set<string>()).add(bastion));
  };
  if ((await admin.get('/api/v1/bastions/ui-dev')).status() === 200) {
    for (let cursor = ''; ; ) {
      const page = await admin.get(`/api/v1/repositories?visibility=public&limit=200${cursor ? `&cursor=${encodeURIComponent(cursor)}` : ''}`);
      await expectStatus(page, [200], 'the public repositories');
      const body = (await page.json()) as { items: { project: string; key: string }[]; nextCursor: string | null };
      for (const r of body.items) choose(`${r.project}/${r.key}`, 'ui-dev');
      if (!body.nextCursor) break;
      cursor = body.nextCursor;
    }
  }
  choose(`${mainProject}/npm`, seededBastion.name);
  // An image repository too: Set up client's Install from and every Pull panel's From (W-41's D2, setup-oci-bastion).
  choose(`${mainProject}/images`, seededBastion.name);
  choose('upstream/ubuntu', seededBastion.name);
  // The private generic repository whose file is shared by link (file-links.ts, R-UI-278): the link at the Bastion's address first.
  choose(`${mainProject}/assets`, seededBastion.name);
  for (const [repository, bastions] of chosen) {
    const [project, key] = repository.split('/');
    for (const bastion of bastions) {
      const allowed = await admin.put(`/api/v1/bastions/${bastion}/projects/${project}`, {});
      await expectStatus(allowed, [204], `allow the project ${project} for the Bastion ${bastion}`);
    }
    const set = await admin.patch(`/api/v1/projects/${project}/repositories/${key}`, { bastions: [...bastions].sort() }, { 'If-Match': '*' });
    await expectStatus(set, [200], `the Bastions of ${repository}`);
  }
}

/**
 * The configuration of the seed's registration (R-UI-240, R-UI-241): a throughput of 150 MB/s with a volume an hour for anonymous callers,
 * an anonymous ceiling without its hour, the web interface on, a rule of an address beside the preset's kind rules, the edge figure its
 * replica reported and a state it reported now with two blocks, written through the profile's database as the intake writes it (the
 * profile runs no Bastion; E9b's sender is not built). A second run leaves the rule and sets the rest again.
 */
async function seedBastionConfiguration(admin: Api): Promise<void> {
  const url = `/api/v1/bastions/${seededBastion.name}`;
  const read = await admin.get(url);
  await expectStatus(read, [200], `the Bastion ${seededBastion.name}`);
  const patched = await admin.patch(
    url,
    {
      switches: { gui: true },
      limits: {
        throughput: { bytesPerSecond: 150_000_000, bytesPerHour: { anonymous: 50_000_000_000 } },
        anonymousCeiling: { requestsPerHour: null },
      },
    },
    { 'If-Match': read.headers()['etag'] ?? '' },
  );
  await expectStatus(patched, [200], `the configuration of the Bastion ${seededBastion.name}`);
  const rule = await admin.post(
    `${url}/limits/assignments`,
    { who: { kind: 'address', prefix: '203.0.113.0/24' }, profile: 'restricted', overrides: {}, note: 'The partner office in Lyon' },
    { 'Idempotency-Key': `render-bastion-rule-${Date.now()}` },
  );
  await expectStatus(rule, [201, 409], `a rule of the Bastion ${seededBastion.name}`);
  psql(`UPDATE bastion_contact c SET edge_limit = 'rps=1000; connections=256', catalogue_kept = true
  FROM principal p WHERE c.bastion_id = p.id AND p.kind = 'bastion' AND p.name = '${seededBastion.name}';`);
  reportBastionState();
}

/**
 * The state the seed's replica reported now, with its three blocks, written as the intake writes it (R-LIM-045). A replica's state goes an
 * hour after its last report (Q-BAS-443) and a block once it ends: the seed writes it, and the walk of the limits page writes it again, since
 * a whole run of the renders on one machine reaches that page more than an hour after the seed (2026-11-27).
 */
function reportBastionState(): void {
  const until = (hours: number): string => new Date(Date.now() + hours * 3_600_000).toISOString();
  const status = {
    replica: 'quader-bastion-6c9f7d5b8-k2m4x',
    at: new Date().toISOString(),
    cache: { shared: true, bytes: 7_000_000_000, capacityBytes: 20_000_000_000, hits: 9_700, misses: 300, evictions: 12, protectedBytes: 4_500_000_000 },
    throughput: { limited: false, shareBytesPerSecond: 150_000_000, bytesPerSecondByClass: { anonymous: 12_000_000, signedIn: 29_000_000, catalogue: 0 } },
    limited: 4,
    blocked: 3,
    // One block of each reason of the closed list (R-LIM-045).
    blocks: [
      { address: '203.0.113.9/32', until: until(0.25), reason: 'refusals' },
      { address: '2001:db8:4::/64', until: until(12), reason: 'failed_auth' },
      { address: '198.51.100.77/32', until: until(1), reason: 'refused_requests' },
    ],
    operation: { disabled: null, running: 0 },
    leaving: false,
    // Five hold and three are listed: a replica that ran before set the other two (R-UI-241).
    sharedState: shared(1, 5, 4),
  };
  // The one replica the deployment should run, on the registration's configuration as it is now: the card has nothing to warn of here.
  psql(`INSERT INTO bastion_status (bastion_id, replica, reported_at, status)
SELECT p.id, 'quader-bastion-6c9f7d5b8-k2m4x', now(),
       '${JSON.stringify(status)}'::jsonb || jsonb_build_object('configuration', jsonb_build_object('revision', p.revision))
  FROM principal p WHERE p.kind = 'bastion' AND p.name = '${seededBastion.name}'
ON CONFLICT (bastion_id, replica) DO UPDATE SET reported_at = now(), status = EXCLUDED.status;`);
}

/** The figures of a rule that limits nothing: every figure the server answers, none set. */
const unlimited: Schema<'LimitFigures'> = {
  requestsPerSecond: null, requestsBurst: null, requestsPerHour: null, cachedBytesPerSecond: null, cachedBytesPerHour: null, uncachedBytesPerSecond: null,
  uncachedBytesPerHour: null, upstreamRequestsPerHour: null, parallelTransfers: null, bytesPerDay: null, refusedPerHour: null,
};

/** The kind rules a preset wrote at `partners`, as the place's rules answer them (R-LIM-043), for the preset's dialog. */
function partnersRules(): Schema<'LimitAssignmentList'> {
  const place: Schema<'LimitAssignment'>['place'] = { kind: 'bastion', bastion: 'partners' };
  const kinds: [Extract<Schema<'LimitWho'>, { kind: 'every' }>['callerKind'], string][] = [
    ['anonymous', 'bastion-anonymous'],
    ['user', 'bastion-signed-in'],
    ['technicalToken', 'bastion-signed-in'],
    ['ci', 'bastion-signed-in'],
    ['administrator', 'bastion-signed-in'],
  ];
  const stamp = { version: 1, createdAt: at(-170), createdBy: null, updatedAt: at(-170), updatedBy: null };
  return {
    items: kinds.map(([kind, profile]) => ({
      id: `0192f0c4-7a7e-7b51-9b1e-2f0d6c9e1a5${kinds.findIndex(([k]) => k === kind)}`,
      place,
      who: { kind: 'every', callerKind: kind },
      profile,
      overrides: {},
      effective: unlimited,
      clamped: {},
      capped: false,
      builtin: true,
      note: '',
      ...stamp,
    })),
    nextCursor: null,
  };
}

/** The registrations of the walk and the place's rules of `partners` answered in the browser, then the page loaded again. */
async function answerLimits(page: Page): Promise<void> {
  await page.route('**/api/v1/bastions', (route) => respond<'BastionList'>(route, registrations(false)));
  await page.route('**/api/v1/bastions/partners/limits/assignments**', (route) => respond<'LimitAssignmentList'>(route, partnersRules()));
  // The preview of the mode's dialog for `dmz-frankfurt-edge` (R-UI-240): what its place would have limited in the last 24 hours.
  await page.route('**/api/v1/limits/mode-preview?place=bastion*', (route) =>
    respond<'LimitModePreview'>(route, {
      period: { from: at(-1), to: at(0) },
      subjects: 7,
      refusedRequests: 1840,
      slowedDownloads: 3,
      blockedSubjects: 1,
      byFigure: [
        { figure: 'requestsPerSecond', subjects: 5, events: 1720 },
        { figure: 'cachedBytesPerHour', subjects: 2, events: 118 },
      ],
      byKind: [{ kind: 'anonymous', subjects: 7 }],
    }),
  );
  await answerProjects(page);
  await page.reload();
  await page.waitForLoadState('networkidle');
  await expect(page.locator('main quader-bastion-card')).toHaveCount(registrations(false).items.length);
}

/**
 * The page with every card folded, the heads of `dmz-frankfurt-edge` and `partners` naming the warnings inside (Q-UI-1665); then those two
 * opened (`open`) for the section **Limits** of a card (R-UI-240), in both languages, so every locator is the markup's, never a word: `dmz-frankfurt-edge`
 * Custom in Audit at 150 MB/s with the state of two replicas, the edge warning and the egress offer (that a restart loses its
 * replicas' catalogue is no line of the card, Q-UI-1661), and `partners` as a new registration; then the details of `dmz-frankfurt-edge` opened, the preset's dialog of `partners` naming what
 * Partner network replaces, and the mode's dialog of `dmz-frankfurt-edge`, each cancelled; then the section Replicas of
 * `dmz-frankfurt-edge`, which its warning opened, and the help sign of its direct reads tapped. Nothing is saved.
 */
export async function* bastionLimits(page: Page): AsyncGenerator<string> {
  await clearFolds(page);
  await answerLimits(page);
  const frankfurt = page.locator('main quader-bastion-card').nth(0);
  const partners = page.locator('main quader-bastion-card').nth(1);
  // Every card folded (Q-UI-1665): the heads of the two that warn inside name their first warning and how many more; dmz-hamburg and
  // dmz-munich say nothing beyond their state.
  await expect(frankfurt.locator('[data-testid="bastion-head-warning"]')).toBeVisible();
  await expect(partners.locator('[data-testid="bastion-head-warning"]')).toBeVisible();
  yield '';
  await openCards(page, 'dmz-frankfurt-edge', 'partners');
  await expect(frankfurt.locator('[data-testid="bastion-edge-warning"]')).toBeVisible();
  yield 'open';
  const details = frankfurt.locator('quader-bastion-limits quader-disclosure.details button[aria-expanded]').first();
  await details.click();
  await expect(details).toHaveAttribute('aria-expanded', 'true');
  await page.evaluate(() => Promise.all(document.getAnimations().map((a) => a.finished.catch(() => undefined))));
  yield 'details';
  await details.click();
  await expect(details).toHaveAttribute('aria-expanded', 'false');
  // The closing Details move the next card: its press waits for them (Q-UI-2584).
  await settleAct(page);
  const presets = partners.locator('.presets button');
  if ((await presets.count()) > 0) {
    await presets.nth(1).click();
    const dialog = page.locator('quader-bastion-preset-dialog');
    await expect(dialog.locator('[data-testid="preset-kinds"]')).toBeVisible();
    yield 'preset';
    await dialog.locator('.dialog-actions button').first().click();
    await expect(dialog).toHaveCount(0);
    // The mode's segmented control: the state not in force opens its dialog (Q-UI-1664).
    await frankfurt.locator('.modes button[aria-pressed="false"]').click();
    const mode = page.locator('quader-limit-mode-dialog');
    await expect(mode).toBeVisible();
    await expect(mode.locator('ul.facts')).toBeVisible();
    yield 'mode';
    await mode.locator('.dialog-actions button').first().click();
    await expect(mode).toHaveCount(0);
  }
  // The replicas on two versions opened their section by itself (Q-UI-1622): its table in the card, the warning as its line.
  const replicas = frankfurt.locator('[data-testid="bastion-replicas"]');
  await expect(replicas.locator('button[aria-expanded]').first()).toHaveAttribute('aria-expanded', 'true');
  await replicas.scrollIntoViewIfNeeded();
  yield 'replicas-open';
  // A help sign tapped (R-UI-267): the direct reads' sentence pinned in its bubble, inside the window at every width.
  const sign = frankfurt.locator('[data-testid="bastion-handover-row"] button.help-sign');
  await sign.scrollIntoViewIfNeeded();
  await sign.click();
  await expect(page.locator('.cdk-overlay-container quader-tooltip')).toBeVisible();
  yield 'help';
  await page.keyboard.press('Escape');
  await expect(page.locator('.cdk-overlay-container quader-tooltip')).toHaveCount(0);
  // The declared registration's networks (R-UI-270): their field and Add address unavailable in its Details, Add address tapped, its
  // reason pinned.
  const declaredDetails = partners.locator('quader-bastion-limits quader-disclosure.details button[aria-expanded]').first();
  await declaredDetails.click();
  await expect(declaredDetails).toHaveAttribute('aria-expanded', 'true');
  const addAddress = partners.locator('quader-bastion-egress .row-actions button[aria-disabled="true"]');
  await addAddress.scrollIntoViewIfNeeded();
  await page.evaluate(() => Promise.all(document.getAnimations().map((a) => a.finished.catch(() => undefined))));
  // Playwright holds an aria-disabled control for not enabled and waits; the tap a person makes reaches it.
  await addAddress.click({ force: true });
  await expect(page.locator('.cdk-overlay-container quader-tooltip')).toBeVisible();
  yield 'declared-networks';
  await page.keyboard.press('Escape');
  await clearFolds(page);
  await page.unroute('**/api/v1/bastions');
  await page.unroute('**/api/v1/bastions/partners/limits/assignments**');
  await page.unroute(projectsUrl);
}

/**
 * A healthy registration (W-41's 3.1): its replicas heard a minute ago from the networks it lists, an edge above its flood figures, its
 * web interface built, a token a year away, its direct reads off, Internet in Enforce at 200 MB/s. `over` changes what a state needs.
 */
function healthy(name: string, id: string, contacts: Schema<'BastionContact'>[], over: Partial<Bastion> = {}): Bastion {
  return {
    id,
    name,
    description: '',
    disabled: null,
    state: 'connected',
    running: 0,
    // The server's time of the read, by which the card judges every time (Q-UI-1701): the browser's, as the fixture's times are.
    asOf: at(0),
    belowMinimum: [],
    overNumber: null,
    declared: null,
    switches: { handover: false, gui: true, docs: true, hideRepositories: false },
    catalogue: { outcome: 'built', reason: null, checkedAt: at(-1 / 1440), builtAt: at(-3 / 1440), failing: null },
    limits: limits(),
    status: [],
    egress: ['192.0.2.64/28', '198.51.100.32/28', '203.0.113.0/24'],
    createdAt: at(-90),
    tokens: [token(`${id}-token`, `${name} 2027`, 'qdr_bst_T4kd', 30, 365)],
    contacts,
    ...over,
  };
}

/**
 * What a replica of a deployment on the bucket backend reports: its deployment's bucket, which each of its replicas reports alike, and its
 * limits shared through the Bastion's Valkey unless `sharedState` says otherwise (R-BAS-137). `share` is what its deployment may read.
 */
function bucketReport(replica: string, bytesPerSecond: number, operation: Report['operation'] = { disabled: null, running: 0 }, sharedState: Report['sharedState'] = shared(3), share = 200_000_000): Report {
  return report(replica, [], {
    cache: { shared: true, bytes: 3_500_000_000, capacityBytes: 5_000_000_000, hits: 9_700, misses: 300, evictions: 12, protectedBytes: 2_250_000_000 },
    throughput: { limited: false, shareBytesPerSecond: share, bytesPerSecondByClass: { anonymous: bytesPerSecond / 4, signedIn: (bytesPerSecond * 3) / 4, catalogue: 0 } },
    limited: 0,
    operation,
    sharedState,
  });
}

/**
 * The page of several Bastions (W-41, R-UI-240, Q-UI-1640): `artifacts`, healthy, a pair of deployments under one token (two replicas
 * behind pkgs-eu.example.com, one behind pkgs-us.example.com, each with its bucket: the card names the fuller with its host); `dmz-bonn`,
 * disabled softly three minutes ago and not confirmed (its replicas silent since before), a warning its badge says; `dmz-cologne`, disabled
 * hard two hours ago and confirmed; `dmz-leipzig`, disabling softly with three downloads still running; `partners`, declared in the Helm
 * configuration, healthy: **Delete** unavailable with its reason; `dmz-dresden`, connected by its status reports beside a handshake 20
 * minutes old, whose warnings are inside (Q-UI-1665): three replicas of limits divided by two, and a token that expires in 12 days, its
 * successor beside it.
 */
function stateRegistrations(): Schema<'BastionList'> {
  const soft = (minutes: number): Schema<'BastionDisable'> => ({ mode: 'soft', at: at(-minutes / 1440) });
  return {
    items: [
      healthy(
        'artifacts',
        '0192f0c4-7a7e-7b51-9b1e-2f0d6c9e1a60',
        [
          contact('quader-bastion-6f8b9c7d4f-x2k4q', '192.0.2.70', 'https://pkgs-eu.example.com', 1),
          contact('quader-bastion-6f8b9c7d4f-m8v2j', '192.0.2.71', 'https://pkgs-eu.example.com', 2),
          contact('quader-bastion-5d7c8b6f9-q7w3n', '198.51.100.40', 'https://pkgs-us.example.com', 1),
        ],
        {
          description: 'Packages for our customers and partners',
          status: [
            bucketReport('quader-bastion-6f8b9c7d4f-x2k4q', 15_000_000, undefined, undefined, 100_000_000),
            bucketReport('quader-bastion-6f8b9c7d4f-m8v2j', 14_000_000, undefined, undefined, 100_000_000),
            bucketReport('quader-bastion-5d7c8b6f9-q7w3n', 12_000_000, undefined, undefined, 100_000_000),
          ],
          tokens: [
            token('0192f0d1-1c2a-7c3e-8a51-6f7d2b9c4e61', 'artifacts 2027', 'qdr_bst_T4kd', 30, 365),
            token('0192f0d1-1c2a-7c3e-8a51-6f7d2b9c4e62', 'artifacts 2027, us', 'qdr_bst_W8mr', 28, 367),
          ],
        },
      ),
      healthy('dmz-bonn', '0192f0c4-7a7e-7b51-9b1e-2f0d6c9e1a61', [contact('quader-bastion-4c6d8e9f7-b2n5k', '192.0.2.72', 'https://packages.dmz-bonn.example.com', 7)], {
        disabled: soft(3),
        state: 'disableUnconfirmed',
      }),
      healthy('dmz-cologne', '0192f0c4-7a7e-7b51-9b1e-2f0d6c9e1a62', [contact('quader-bastion-8e9f7c6d5-c4l7p', '192.0.2.73', 'https://packages.dmz-cologne.example.com', 0.1)], {
        disabled: { mode: 'hard', at: at(-2 / 24) },
        state: 'disabled',
        status: [bucketReport('quader-bastion-8e9f7c6d5-c4l7p', 0, { disabled: 'hard', running: 0 })],
      }),
      healthy('dmz-leipzig', '0192f0c4-7a7e-7b51-9b1e-2f0d6c9e1a63', [contact('quader-bastion-9f7e6d5c4-l3p8z', '192.0.2.74', 'https://packages.dmz-leipzig.example.com', 0.1)], {
        disabled: soft(0.7),
        state: 'disabling',
        running: 3,
        status: [bucketReport('quader-bastion-9f7e6d5c4-l3p8z', 9_000_000, { disabled: 'soft', running: 3 })],
      }),
      healthy('partners', '0192f0c4-7a7e-7b51-9b1e-2f0d6c9e1a64', [contact('quader-bastion-7d9c5b8f6-p4r7t', '203.0.113.7', 'https://pkgs.partner.example.com', 1)], {
        description: 'The partner network',
        declared: { since: at(-2), secretName: 'quader-bastion-token' },
        tokens: [{ ...token('0192f0d1-1c2a-7c3e-8a51-6f7d2b9c4e64', '', 'qdr_bst_Lm4c', 2, 0), expiresAt: null, declared: true }],
      }),
      // Connected, its warnings inside (Q-UI-1665): the folded head names the first and counts its token, which expires in 12 days. Its
      // replica's handshake is 20 minutes old and its status a minute: heard, as the badge says (R-BAS-133), so no line warns of silence.
      // The token is being renewed (R-BAS-007): one replica uses the new one, one the old one, and the one without a handshake since had it.
      // Its three replicas count alone and divide the limits by two (R-BAS-137): with the tokens' lines, every line a card can say of them.
      healthy(
        'dmz-dresden',
        '0192f0c4-7a7e-7b51-9b1e-2f0d6c9e1a66',
        [
          contact('quader-bastion-2a4b6c8d7-k3m8w', '192.0.2.76', 'https://packages.dmz-dresden.example.com', 1, { tokenId: '0192f0d1-1c2a-7c3e-8a51-6f7d2b9c4e67' }),
          contact('quader-bastion-2a4b6c8d7-p6t2v', '192.0.2.76', 'https://packages.dmz-dresden.example.com', 1, { tokenId: '0192f0d1-1c2a-7c3e-8a51-6f7d2b9c4e66' }),
          contact('quader-bastion-2a4b6c8d7-d5r9t', '192.0.2.76', 'https://packages.dmz-dresden.example.com', 20, { presence: 'running', tokenId: '0192f0d1-1c2a-7c3e-8a51-6f7d2b9c4e66' }),
        ],
        {
          status: ['k3m8w', 'p6t2v', 'd5r9t'].map((r) => bucketReport(`quader-bastion-2a4b6c8d7-${r}`, 2_000_000, undefined, alone(2), 100_000_000)),
          overNumber: { baseUrl: 'https://packages.dmz-dresden.example.com', running: 3, dividedBy: 2 },
          tokens: [
            token('0192f0d1-1c2a-7c3e-8a51-6f7d2b9c4e67', 'dresden 2027', 'qdr_bst_K2wr', 1, 365),
            token('0192f0d1-1c2a-7c3e-8a51-6f7d2b9c4e66', 'dresden 2026', 'qdr_bst_D7nq', 353, 12),
          ],
        },
      ),
    ],
  };
}

/**
 * **Admin area › Bastions** with several Bastions (W-41, R-UI-240): the page as it opens, every card folded to its head (Q-UI-1665), the
 * warning states in their badge and `dmz-dresden`'s first warning named in its head; `dmz-dresden` opened (`warning-open`), its
 * section **Tokens** open by itself, and the question before **Invalidate** of its old token (`invalidate`), cancelled; `artifacts` opened, the healthy card whose default lines W-41's 3.1 counts; its **Disable…** dialog
 * with the two ways, cancelled; the declared `partners`' **Delete** and its declared token's **Invalidate** tapped, each reason pinned (R-UI-270). Locators are the markup's: the
 * walk renders in German too. The viewer's folds are cleared first, so every run opens on the page's rule. Nothing is saved.
 */
export async function* bastionStates(page: Page): AsyncGenerator<string> {
  await clearFolds(page);
  await page.route('**/api/v1/bastions', (route) =>
    respond<'BastionList'>(route, stateRegistrations()),
  );
  await answerProjects(page);
  await page.reload();
  await page.waitForLoadState('networkidle');
  const cards = page.locator('main quader-bastion-card');
  await expect(cards).toHaveCount(stateRegistrations().items.length);
  const named = (name: string) => cards.filter({ has: page.locator('[data-testid="bastion-name"]', { hasText: new RegExp(`^${name}$`) }) });
  const fold = (name: string) => named(name).locator('.head button.fold');
  for (const name of ['artifacts', 'dmz-bonn', 'dmz-dresden']) await expect(fold(name)).toHaveAttribute('aria-expanded', 'false');
  await expect(named('dmz-dresden').locator('[data-testid="bastion-head-warning"]')).toBeVisible();
  await expect(named('artifacts').locator('[data-testid="bastion-head-warning"]')).toHaveCount(0);
  yield '';
  await openCards(page, 'dmz-dresden');
  await expect(named('dmz-dresden').locator('[data-testid="bastion-tokens"] button[aria-expanded]')).toHaveAttribute('aria-expanded', 'true');
  await named('dmz-dresden').locator('[data-testid="bastion-tokens"]').scrollIntoViewIfNeeded();
  yield 'warning-open';
  // The question before Invalidate names the replica that uses the old token and the one without a contact since (R-BAS-007).
  await named('dmz-dresden').locator('[data-testid="bastion-tokens"] tbody tr').last().locator('td.actions button').click();
  const question = page.locator('quader-confirm-dialog');
  await expect(question).toBeVisible();
  yield 'invalidate';
  await question.locator('.dialog-actions button').first().click();
  await expect(question).toHaveCount(0);
  await fold('dmz-dresden').click();
  await expect(fold('dmz-dresden')).toHaveAttribute('aria-expanded', 'false');
  // The closing card shortens the page, which moves the card above it: the press waits for it (Q-UI-2584).
  await settleAct(page);
  await openCards(page, 'artifacts');
  await page.evaluate(() => window.scrollTo(0, 0));
  yield 'open';
  await named('artifacts').locator('.head .row-actions button').first().click();
  const dialog = page.locator('quader-bastion-disable-dialog');
  await expect(dialog.locator('input[type="radio"]')).toHaveCount(2);
  yield 'disable';
  await dialog.locator('.dialog-actions button').first().click();
  await expect(dialog).toHaveCount(0);
  const remove = named('partners').locator('[data-testid="bastion-delete"]');
  await remove.scrollIntoViewIfNeeded();
  // Playwright holds an aria-disabled control for not enabled and waits; the tap a person makes reaches it.
  await remove.click({ force: true });
  await expect(page.locator('.cdk-overlay-container quader-tooltip')).toBeVisible();
  yield 'declared';
  await page.keyboard.press('Escape');
  // The declared token's Invalidate: unavailable, the values file ruling it (Q-BAS-517); tapped, its reason pinned.
  await openCards(page, 'partners');
  const tokens = named('partners').locator('[data-testid="bastion-tokens"] button[aria-expanded]');
  if ((await tokens.getAttribute('aria-expanded')) !== 'true') await tokens.click();
  await expect(tokens).toHaveAttribute('aria-expanded', 'true');
  // The section opens over 200 ms with its content clipped, and a forced tap skips the check of what is under the pointer: a tap within
  // them can land beside the button and pin no tooltip.
  await page.evaluate(() => Promise.all(document.getAnimations().map((a) => a.finished.catch(() => undefined))));
  const invalidate = named('partners').locator('[data-testid="bastion-tokens"] td.actions button[aria-disabled="true"]');
  await invalidate.scrollIntoViewIfNeeded();
  await invalidate.click({ force: true });
  await expect(page.locator('.cdk-overlay-container quader-tooltip')).toBeVisible();
  yield 'declared-token';
  await page.keyboard.press('Escape');
  await clearFolds(page);
  await page.unroute('**/api/v1/bastions');
  await page.unroute(projectsUrl);
}

/**
 * Whose the state of each Bastion is (R-BAS-137, R-UI-240, Q-UI-85430), its replicas heard a minute ago unless said otherwise:
 * `artifacts` through its Valkey and one bucket; `dmz-bonn` without Valkey, each of its two replicas with figures and a cache of its own;
 * `dmz-cologne`, one of two cannot reach its Valkey; `dmz-leipzig` given the main installation's Valkey; `dmz-rhine`, a pair of
 * deployments through a Valkey each, whose line says that each holds half (R-BAS-138, Q-UI-1668); `dmz-essen` with one replica;
 * `dmz-bremen` whose Valkey answers no count; `dmz-dortmund` with a replica silent for 12 minutes, one on the version before and one on an
 * older configuration; `dmz-kiel`, one of two replicas left, and 14 earlier ones; `dmz-ulm`, autoscaled, below its minimum; `dmz-mainz`,
 * four replicas without Valkey that divide the limits by three; `dmz-trier`, two replicas and a contact from an address it does not list.
 */
function sharingRegistrations(): Schema<'BastionList'> {
  const id = (n: number): string => `0192f0c4-7a7e-7b51-9b1e-2f0d6c9e1a${n}`;
  const pod = (n: number, suffix: string): string => `quader-bastion-${n}7c6d5b4-${suffix}`;
  const url = (name: string): string => `https://packages.${name}.example.com`;
  const pair = (name: string, n: number, address: string, over: (i: number) => Partial<Report>): Bastion => {
    const replicas = [pod(n, 'k2m4x'), pod(n, 'p8r3t')];
    return healthy(name, id(n), replicas.map((r, i) => contact(r, address, url(name), i + 1)), {
      status: replicas.map((r, i) => ({ ...bucketReport(r, 8_000_000), sharedState: shared(2), ...over(i) })),
    });
  };
  const volume = (gigabytes: number): Report['cache'] => ({ shared: false, bytes: gigabytes * 1e9, capacityBytes: 7_500_000_000, hits: 9_700, misses: 300, evictions: 12, protectedBytes: 2_250_000_000 });
  const reads = (anonymous: number, signedIn: number, share: number): Report['throughput'] => ({
    limited: false,
    shareBytesPerSecond: share,
    bytesPerSecondByClass: { anonymous, signedIn, catalogue: 0 },
  });
  const dortmund = ['b4n7q', 'd5r9t', 'k2m4x', 'p8r3t'].map((s) => pod(77, s));
  const trier = [pod(81, 'k2m4x'), pod(81, 'p8r3t')];
  const mainz = ['c3v8z', 'f6w2h', 'k2m4x', 'p8r3t'].map((s) => pod(80, s));
  const earlier = Array.from({ length: 14 }, (_, i) =>
    contact(`quader-bastion-${(0x5f4b9c + i * 4099).toString(16)}-${['h6k2v', 'm8v2j', 'q7w3n', 'x2k4q'][i % 4]}`, '192.0.2.77', url('dmz-kiel'), 300 + i * 620, {
      presence: 'earlier',
      release: i < 5 ? '0.41.3' : '0.41.2',
    }),
  );
  return {
    items: [
      pair('artifacts', 70, '192.0.2.70', () => ({ sharedState: shared(2, 3, 5) })),
      pair('dmz-bonn', 71, '192.0.2.72', (i) => ({
        sharedState: alone(2),
        cache: volume(i === 0 ? 4.2 : 7.1),
        throughput: i === 0 ? reads(10_000_000, 8_000_000, 100_000_000) : reads(1_000_000, 3_000_000, 100_000_000),
        limited: i === 0 ? 3 : 1,
        blocked: i,
      })),
      pair('dmz-cologne', 72, '192.0.2.73', (i) => ({ sharedState: i === 0 ? shared(2, 4, 2) : alone(2, 'unavailable'), throughput: reads(2_000_000, 6_000_000, i === 0 ? 200_000_000 : 100_000_000), limited: 1, blocked: 1 })),
      pair('dmz-leipzig', 73, '192.0.2.74', () => ({ sharedState: alone(2, 'refused'), throughput: reads(2_000_000, 6_000_000, 100_000_000) })),
      deployments('dmz-rhine', id(74)),
      healthy('dmz-essen', id(75), [contact(pod(75, 'k2m4x'), '192.0.2.75', url('dmz-essen'), 1)], {
        status: [report(pod(75, 'k2m4x'), [], { sharedState: alone(1), cache: volume(3.4), throughput: reads(6_000_000, 12_000_000, 200_000_000) })],
      }),
      pair('dmz-bremen', 76, '192.0.2.76', (i) => ({ sharedState: shared(2, null, null), blocked: i * 3 })),
      healthy(
        'dmz-dortmund',
        id(77),
        dortmund.map((r, i) => contact(r, '192.0.2.77', url('dmz-dortmund'), i === 2 ? 12 : 1, { release: i === 3 ? '0.41.3' : '0.42.0' })),
        { status: dortmund.filter((_, i) => i !== 2).map((r) => ({ ...bucketReport(r, 8_000_000), sharedState: shared(4), behind: r === dortmund[1] })) },
      ),
      healthy('dmz-kiel', id(78), [contact(pod(78, 'k2m4x'), '192.0.2.77', url('dmz-kiel'), 1), ...earlier], {
        status: [{ ...bucketReport(pod(78, 'k2m4x'), 8_000_000), sharedState: shared(2) }],
        earlierReplicas: { count: 14, from: earlier.at(-1)!.contactAt, to: earlier[0]!.contactAt },
        belowMinimum: [{ baseUrl: url('dmz-kiel'), running: 1, minimum: 2, fixed: true }],
      }),
      healthy('dmz-ulm', id(79), [contact(pod(79, 'k2m4x'), '192.0.2.78', url('dmz-ulm'), 1)], {
        status: [{ ...bucketReport(pod(79, 'k2m4x'), 8_000_000), sharedState: shared(8) }],
        belowMinimum: [{ baseUrl: url('dmz-ulm'), running: 1, minimum: 2, fixed: false }],
      }),
      healthy('dmz-mainz', id(80), mainz.map((r) => contact(r, '192.0.2.79', url('dmz-mainz'), 1)), {
        status: mainz.map((r, i) => report(r, [], { sharedState: alone(3), limited: i, cache: volume(2.1 + i), throughput: reads(4_000_000, 9_000_000, 66_666_666) })),
        overNumber: { baseUrl: url('dmz-mainz'), running: 4, dividedBy: 3 },
      }),
      healthy('dmz-trier', id(81), [...trier.map((r, i) => contact(r, '192.0.2.71', url('dmz-trier'), i + 1)), contact('build-agent-7', '100.64.7.12', url('dmz-trier'), 2, { presence: 'unlisted' })], {
        status: trier.map((r) => ({ ...bucketReport(r, 8_000_000), sharedState: shared(2) })),
      }),
    ],
  };
}

/** A pair of deployments under one registration (R-BAS-135, R-BAS-138): two base URLs, two replicas each, heard within three minutes. */
function deployments(name: string, id: string): Bastion {
  const sites = [
    { url: `https://pkgs-eu.${name}.example.com`, address: '192.0.2.75', pod: 'eu' },
    { url: `https://pkgs-us.${name}.example.com`, address: '198.51.100.40', pod: 'us' },
  ];
  const replicas = sites.flatMap((s, i) => [`quader-bastion-${s.pod}-7c6d5b4-k2m4x`, `quader-bastion-${s.pod}-7c6d5b4-p8r3t`].map((r) => ({ r, s, i })));
  return healthy(
    name,
    id,
    replicas.map(({ r, s, i }) => contact(r, s.address, s.url, i + 1)),
    { status: replicas.map(({ r }) => bucketReport(r, 8_000_000, { disabled: null, running: 0 }, shared(2), 100_000_000)) },
  );
}

/**
 * **Admin area › Bastions**, whose the state of each Bastion is (R-BAS-137, R-UI-240, Q-UI-85430): every card folded, the heads naming the
 * warnings inside; then `dmz-bonn` opened with its list, whose replicas hold their own figures, and the sign of its **Now** tapped
 * (`help`); then the first five cards opened and `dmz-kiel`'s, its earlier replicas behind their closed line (`open`); then the last seven
 * alone, the sections **Replicas** that warn open by themselves, the earlier ones and `dmz-trier`'s unlisted contact opened (`replicas`).
 * The cards are pictured in two halves, so no picture is a page of twelve open cards. Locators are the markup's: the walk renders in
 * German too. Nothing is saved.
 */
export async function* bastionSharing(page: Page): AsyncGenerator<string> {
  await clearFolds(page);
  const registrations = sharingRegistrations();
  await page.route('**/api/v1/bastions', (route) => respond<'BastionList'>(route, registrations));
  await answerProjects(page);
  await page.reload();
  await page.waitForLoadState('networkidle');
  const names = registrations.items.map((b) => b.name);
  await expect(page.locator('main quader-bastion-card')).toHaveCount(names.length);
  for (const name of ['dmz-cologne', 'dmz-leipzig', 'dmz-dortmund', 'dmz-kiel', 'dmz-ulm', 'dmz-mainz']) {
    await expect(cardOf(page, name).locator('[data-testid="bastion-head-warning"]')).toBeVisible();
  }
  for (const name of ['artifacts', 'dmz-bonn', 'dmz-essen']) await expect(cardOf(page, name).locator('[data-testid="bastion-head-warning"]')).toHaveCount(0);
  yield '';
  const replicas = (name: string): Locator => cardOf(page, name).locator('[data-testid="bastion-replicas"] button[aria-expanded]').first();
  await openCards(page, 'dmz-bonn');
  await expect(replicas('dmz-bonn')).toHaveAttribute('aria-expanded', 'false');
  await replicas('dmz-bonn').click();
  await expect(replicas('dmz-bonn')).toHaveAttribute('aria-expanded', 'true');
  await settleAct(page);
  const sign = cardOf(page, 'dmz-bonn').locator('[data-testid="bastion-now"] button.help-sign');
  await sign.scrollIntoViewIfNeeded();
  await sign.click();
  await expect(page.locator('.cdk-overlay-container quader-tooltip')).toBeVisible();
  yield 'help';
  await page.keyboard.press('Escape');
  await expect(page.locator('.cdk-overlay-container quader-tooltip')).toHaveCount(0);
  // The first five and the closed line of `dmz-kiel`'s earlier replicas, which no warning opens.
  await openCards(page, ...names.slice(0, 5), 'dmz-kiel');
  const earlier = cardOf(page, 'dmz-kiel').locator('[data-testid="bastion-earlier"] button[aria-expanded]');
  await expect(earlier).toHaveAttribute('aria-expanded', 'false');
  await page.evaluate(() => window.scrollTo(0, 0));
  yield 'open';
  for (const name of names.slice(0, 5)) {
    const fold = cardOf(page, name).locator('.head button.fold');
    await fold.click();
    await expect(fold).toHaveAttribute('aria-expanded', 'false');
    await settleAct(page);
  }
  await openCards(page, ...names.slice(5));
  await expect(replicas('dmz-dortmund')).toHaveAttribute('aria-expanded', 'true');
  await earlier.click();
  await expect(earlier).toHaveAttribute('aria-expanded', 'true');
  await settleAct(page);
  // No warning of the replicas opens the section of `dmz-trier`, whose unlisted contact stands under them.
  await expect(replicas('dmz-trier')).toHaveAttribute('aria-expanded', 'false');
  await replicas('dmz-trier').click();
  await settleAct(page);
  const unlisted = cardOf(page, 'dmz-trier').locator('[data-testid="bastion-unlisted"] button[aria-expanded]');
  await unlisted.click();
  await expect(unlisted).toHaveAttribute('aria-expanded', 'true');
  await settleAct(page);
  await page.evaluate(() => window.scrollTo(0, 0));
  yield 'replicas';
  await clearFolds(page);
  await page.unroute('**/api/v1/bastions');
  await page.unroute(projectsUrl);
}

/** An open sign of a registration (R-BAS-9350), its last call two minutes ago, its times to the microsecond as the API writes them. */
function sign(over: Pick<Schema<'BastionSign'>, 'rule' | 'seen'> & Partial<Schema<'BastionSign'>>): Schema<'BastionSign'> {
  return {
    kind: 'certain',
    firstAt: at(-1 / 12).replace('Z', '913Z'),
    lastAt: at(-2 / 1440).replace('Z', '482Z'),
    count: 41,
    expected: {},
    replica: 'quader-bastion-6f8b9c7d4f-k2m4x',
    address: '192.0.2.70',
    ...over,
  };
}

/**
 * Bastions with open signs (R-BAS-9350): `artifacts` made calls no Bastion makes and uses its web interface after it was switched off, the
 * latter with a pod name of 63 characters and an IPv6 address; `dmz-bonn` has a certain sign and, by its slots, takes more than its limits
 * allow, so its folded head counts one more; `partners`, declared in the Helm configuration and disabled, whose token was used elsewhere
 * once; `dmz-leipzig` takes more requests without a sign-in than its limits allow; `dmz-koeln` is sent more than its throughput allows;
 * `dmz-hamburg` connects from a second address, an IPv6 one, and asks about credentials the installation does not know; through `dmz-berlin` somebody
 * searches for repositories and tries credentials; `dmz-ulm`, declared in the Helm configuration, connects from an address its list does
 * not hold; `dmz-essen`, healthy.
 */
function signRegistrations(): Schema<'BastionList'> {
  const id = (n: number): string => `0192f0c4-7a7e-7b51-9b1e-2f0d6c9e1a${n}`;
  const one = (name: string, n: number, over: Partial<Bastion>): Bastion =>
    healthy(name, id(n), [contact(`quader-bastion-${n}7c6d5b4-k2m4x`, '192.0.2.70', `https://packages.${name}.example.com`, 1)], over);
  return {
    items: [
      one('artifacts', 80, {
        switches: { handover: false, gui: false, docs: false, hideRepositories: false },
        catalogue: null,
        signs: [
          sign({ rule: 'forbidden_call', seen: { what: 'method', family: 'api', method: 'DELETE' } }),
          sign({
            rule: 'switched_off',
            firstAt: at(-1.2).replace('Z', '204Z'),
            count: 1212,
            seen: { switch: 'gui', calls: 212 },
            expected: { since: at(-1.25), withinSeconds: 300 },
            replica: 'quader-bastion-dmz-frankfurt-edge-partners-eu1-6f8b9c7d4f-x2k4q',
            address: '2001:0db8:85a3:0000:0000:8a2e:0370:7334',
          }),
        ],
      }),
      one('dmz-bonn', 81, {
        signs: [
          sign({ rule: 'forbidden_call', count: 3, seen: { what: 'credential' } }),
          sign({
            rule: 'over_limits',
            kind: 'likely',
            count: 1,
            seen: { measure: 'flights5m', value: 210, windowSeconds: 300, from: at(-5 / 1440) },
            expected: { figure: 64, threshold: 160 },
            replica: '',
            address: null,
          }),
        ],
      }),
      one('partners', 82, {
        description: 'The partner network',
        declared: { since: at(-2), secretName: 'quader-bastion-token' },
        disabled: { mode: 'hard', at: at(-2 / 24) },
        state: 'disabled',
        tokens: [{ ...token('0192f0d1-1c2a-7c3e-8a51-6f7d2b9c4e82', '', 'qdr_bst_Lm4c', 2, 0), expiresAt: null, declared: true }],
        signs: [sign({ rule: 'token_elsewhere', count: 1, seen: { route: 'GET /api/v1/projects/{key}', method: 'GET' }, replica: '', address: '203.0.113.7' })],
      }),
      one('dmz-leipzig', 83, {
        signs: [
          sign({
            rule: 'over_limits',
            kind: 'likely',
            count: 2,
            seen: { measure: 'anon5m', value: 118_204, windowSeconds: 300, from: at(-5 / 1440) },
            expected: { figure: 32_000, perSecond: 100, threshold: 65_000 },
            replica: '',
            address: null,
          }),
        ],
      }),
      one('dmz-koeln', 85, {
        signs: [
          sign({
            rule: 'over_throughput',
            kind: 'through',
            count: 4,
            seen: { measure: 'bytes10m', value: 512_000_000_000, windowSeconds: 600, from: at(-10 / 1440) },
            expected: { figure: 120_000_000_000, perSecond: 200_000_000, threshold: 308_719_476_736 },
            replica: '',
            address: null,
          }),
        ],
      }),
      one('dmz-hamburg', 86, {
        signs: [
          sign({
            rule: 'address',
            kind: 'likely',
            count: 3,
            seen: { what: 'second', unlisted: 12, listed: 480, windowSeconds: 600, from: at(-10 / 1440) },
            replica: 'quader-bastion-dmz-hamburg-6f8b9c7d4f-x2k4q',
            address: '2001:db8:85a3:42:1319:8a2e:370:7344',
          }),
          sign({
            rule: 'checks_refused',
            kind: 'likely',
            count: 1,
            seen: { value: 140, checks: 150, windowSeconds: 600, from: at(-10 / 1440) },
            expected: { threshold: 60 },
            replica: '',
            address: null,
          }),
        ],
      }),
      one('dmz-berlin', 87, {
        signs: [
          sign({
            rule: 'names_walked',
            kind: 'through',
            count: 2,
            seen: { value: 420, windowSeconds: 600, from: at(-10 / 1440) },
            expected: { threshold: 300 },
            replica: '',
            address: null,
          }),
          sign({
            rule: 'credentials_tried',
            kind: 'through',
            count: 5,
            seen: { value: 1900, windowSeconds: 600, from: at(-10 / 1440) },
            expected: { threshold: 500 },
            replica: '',
            address: null,
          }),
        ],
      }),
      one('dmz-ulm', 88, {
        declared: { since: at(-40), secretName: 'quader-bastion-token' },
        tokens: [{ ...token('0192f0d1-1c2a-7c3e-8a51-6f7d2b9c4e88', '', 'qdr_bst_Rk8d', 40, 0), expiresAt: null, declared: true }],
        contacts: [contact('quader-bastion-887c6d5b4-k2m4x', '198.51.100.21', 'https://packages.dmz-ulm.example.com', 1)],
        signs: [
          sign({
            rule: 'address',
            kind: 'likely',
            count: 7,
            seen: { what: 'moved', unlisted: 31, listed: 0, windowSeconds: 600, from: at(-10 / 1440) },
            replica: 'quader-bastion-887c6d5b4-k2m4x',
            address: '198.51.100.21',
          }),
        ],
      }),
      one('dmz-essen', 84, {}),
    ],
  };
}

/**
 * **Admin area › Bastions**, what the main installation noticed about a Bastion (R-BAS-9350, R-UI-240, Q-UI-94880): every card folded, a
 * sign first in the head of each that has one; `artifacts` opened, its two blocks with **Acknowledge** and the acts once under them
 * (`open`), then with both **Details** (`details`); then `dmz-koeln`, whose sign by its bytes can come from outside and offers **Acknowledge** alone
 * (`throughput`), and `dmz-bonn`, whose sign by its slots stands under a certain one with the acts (`limits-beside`); then `partners`,
 * disabled and declared, and `dmz-leipzig`, over its limits alone, each with their details (`others`); then, each with its details,
 * `dmz-hamburg`, whose block offers **Add <address>** (`address`), `dmz-berlin`, whose two signs lead to its blocked addresses (`passing`),
 * and `dmz-ulm`, whose declared list takes no address here (`address-declared`). Locators are the markup's: the walk
 * renders in German too. Nothing is saved.
 */
export async function* bastionSigns(page: Page): AsyncGenerator<string> {
  await clearFolds(page);
  const registrations = signRegistrations();
  await page.route('**/api/v1/bastions', (route) => respond<'BastionList'>(route, registrations));
  await answerProjects(page);
  await page.reload();
  await page.waitForLoadState('networkidle');
  await expect(page.locator('main quader-bastion-card')).toHaveCount(registrations.items.length);
  const marks = page.locator('main [data-testid="bastion-head-warning"]');
  await expect(marks).toHaveCount(8);
  yield '';
  const signsOf = (name: string): Locator => cardOf(page, name).locator('[data-testid="bastion-signs"]');
  const details = async (name: string): Promise<void> => {
    for (const toggle of await signsOf(name).locator('quader-disclosure button[aria-expanded="false"]').all().then((all) => all.reverse())) {
      await toggle.click();
      await settleAct(page);
    }
    await expect(signsOf(name).locator('quader-disclosure button[aria-expanded="false"]')).toHaveCount(0);
  };
  await openCards(page, 'artifacts');
  await expect(signsOf('artifacts').locator('[data-testid="bastion-sign"]')).toHaveCount(2);
  await page.evaluate(() => window.scrollTo(0, 0));
  yield 'open';
  await details('artifacts');
  await page.evaluate(() => window.scrollTo(0, 0));
  yield 'details';
  await cardOf(page, 'artifacts').locator('.head button.fold').click();
  await settleAct(page);
  for (const [name, state, acts] of [
    ['dmz-koeln', 'throughput', 0],
    ['dmz-bonn', 'limits-beside', 1],
  ] as const) {
    await openCards(page, name);
    await details(name);
    await expect(signsOf(name).locator('[data-testid="bastion-sign-acts"]')).toHaveCount(acts);
    await page.evaluate(() => window.scrollTo(0, 0));
    yield state;
    await cardOf(page, name).locator('.head button.fold').click();
    await settleAct(page);
  }
  await openCards(page, 'partners', 'dmz-leipzig');
  for (const name of ['partners', 'dmz-leipzig']) await details(name);
  await page.evaluate(() => window.scrollTo(0, 0));
  yield 'others';
  for (const name of ['partners', 'dmz-leipzig']) {
    await cardOf(page, name).locator('.head button.fold').click();
    await settleAct(page);
  }
  for (const [name, state, adds, links] of [
    ['dmz-hamburg', 'address', 1, 0],
    ['dmz-berlin', 'passing', 0, 2],
    ['dmz-ulm', 'address-declared', 1, 0],
  ] as const) {
    await openCards(page, name);
    await details(name);
    await expect(signsOf(name).locator('[data-testid="bastion-sign-add"] button')).toHaveCount(adds);
    await expect(signsOf(name).locator('[data-testid="bastion-sign-blocks"]')).toHaveCount(links);
    await expect(cardOf(page, name).locator('[data-testid="bastion-egress-unlisted"]')).toHaveCount(0);
    await cardOf(page, name).evaluate((card) => card.scrollIntoView());
    yield state;
    await cardOf(page, name).locator('.head button.fold').click();
    await settleAct(page);
  }
  await clearFolds(page);
  await page.unroute('**/api/v1/bastions');
  await page.unroute(projectsUrl);
}

/** What the builder could not bring up to date of a Bastion's web interface: one of each state, the documentation of a
 * version, files, and two parts that belong to no package. */
function failingUnits(): NonNullable<NonNullable<Bastion['catalogue']>['failing']> {
  type Unit = NonNullable<NonNullable<Bastion['catalogue']>['failing']>['units'][number];
  const minutes = (n: number): string => at(n / 1440);
  const unit = (subject: Partial<Unit['subject']>, over: Partial<Unit>): Unit => ({
    subject: { kind: 'package', format: 'npm', name: '@acme/design-tokens', key: '@acme/design-tokens', version: null, repository: 'platform/npm-open-source', part: null, ...subject },
    state: 'reduced',
    since: minutes(-64),
    until: null,
    reason: 'database_timeout',
    triedAt: minutes(-10),
    nextAt: minutes(5),
    attempts: 3,
    target: '/api/v1/packages/pkg_9Gq2mZ4fT1/vulnerabilities',
    status: 503,
    code: 'database_timeout',
    ...over,
  });
  return {
    count: 7,
    since: minutes(-64),
    units: [
      unit({ format: 'oci', name: 'platform/base-images/debian-slim', key: 'platform/base-images/debian-slim', repository: 'platform/base-images' }, {}),
      unit(
        {},
        { state: 'withheld', since: minutes(-4), reason: 'answer_failed', attempts: 5, triedAt: minutes(-4), nextAt: minutes(56), status: 500, code: 'internal', target: '/api/v1/packages/pkg_7Hd3kP8sV2/versions?limit=100' },
      ),
      unit(
        { name: 'left-pad', key: 'left-pad' },
        { state: 'kept', since: minutes(-22), until: minutes(38), attempts: 2, triedAt: minutes(-3), nextAt: minutes(2), target: '/api/v1/packages/pkg_2Bx6nR5wC9/versions/1.3.0/readme' },
      ),
      unit(
        { kind: 'documentation', format: 'terraform', name: 'acme/network', key: 'acme/network', version: '2.4.0', repository: 'platform/terraform-modules' },
        { state: 'kept', since: minutes(-9), reason: 'answer_unreadable', attempts: 1, triedAt: minutes(-1), nextAt: minutes(-0.1), status: 200, code: null, target: '/api/v1/packages/pkg_5Jt1qL7yD4/versions/2.4.0/provider-docs' },
      ),
      unit(
        { kind: 'files', format: 'generic', name: null, key: null, repository: 'platform/downloads' },
        { state: 'kept', since: minutes(-2), until: minutes(58), reason: 'worker_ended', attempts: 1, triedAt: minutes(-2), nextAt: minutes(1), status: null, code: null, target: null },
      ),
      unit(
        { kind: 'part', format: null, name: null, key: null, repository: null, part: 'packages' },
        { state: 'kept', since: minutes(-6), attempts: 2, triedAt: minutes(-5), nextAt: minutes(0.5), target: '/api/v1/packages?include=vulnerabilities&limit=100' },
      ),
      unit(
        { kind: 'part', name: null, key: null, part: 'setup' },
        { state: 'kept', since: minutes(-3), reason: 'answer_failed', attempts: 1, triedAt: minutes(-3), nextAt: minutes(12), status: 500, code: 'internal', target: '/api/v1/projects/platform/repositories/npm-open-source/client-setup?credentials=none&bastion=partners&client=npm' },
      ),
    ],
  };
}

/**
 * What a Bastion's web interface does not show up to date (bastion.md Q-BAS-182335, R-UI-240): the folded head, the open card with its
 * warning, the list opened with a package of each state, a version's documentation, a repository's files, the list of
 * packages and a repository's set-up, and the technical details.
 */
export async function* bastionFailing(page: Page): AsyncGenerator<string> {
  await clearFolds(page);
  const registration = healthy('partners', '0192f0c4-7a7e-7b51-9b1e-2f0d6c9e1a68', [contact('quader-bastion-7d9c5b8f6-p4r7t', '203.0.113.7', 'https://pkgs.partner.example.com', 1)], {
    description: 'The partner network',
    status: [bucketReport('quader-bastion-7d9c5b8f6-p4r7t', 9_000_000, undefined, shared(1))],
    catalogue: { outcome: 'built', reason: null, checkedAt: at(-1 / 1440), builtAt: at(-3 / 1440), failing: failingUnits() },
  });
  await page.route('**/api/v1/bastions', (route) => respond<'BastionList'>(route, { items: [registration] }));
  await answerProjects(page);
  await page.reload();
  await page.waitForLoadState('networkidle');
  await expect(cardOf(page, 'partners').locator('[data-testid="bastion-head-warning"]')).toBeVisible();
  yield '';
  await openCards(page, 'partners');
  await page.evaluate(() => window.scrollTo(0, 0));
  yield 'open';
  const failing = cardOf(page, 'partners').locator('quader-bastion-failing');
  await failing.locator('button[aria-expanded="false"]').first().click();
  await settleAct(page);
  await expect(failing.locator('[data-testid="bastion-failing-unit"]')).toHaveCount(7);
  yield 'units';
  await failing.locator('[data-testid="bastion-failing-unit"]').nth(1).locator('button[aria-expanded="false"]').click();
  await settleAct(page);
  yield 'details';
  await clearFolds(page);
  await page.unroute('**/api/v1/bastions');
  await page.unroute(projectsUrl);
}

/** A project a Bastion allows (R-BAS-134), allowed `days` ago by `by`, with the repositories whose Owner chose the Bastion. */
function allowed(project: string, displayName: string, days: number, repositories: readonly string[], by = 'root'): Schema<'BastionProject'> {
  return { project, displayName, allowedAt: at(-days), allowedBy: by, repositories: [...repositories] };
}

/**
 * The twelve projects `artifacts` allows (W-41's 3.8): one with seven repositories distributed (the cell names five and counts the rest),
 * two with none chosen yet, display names long and short.
 */
const twelveProjects: readonly Schema<'BastionProject'>[] = [
  allowed('customer-portal', 'Customer portal', 40, ['web-app', 'npm-components', 'images']),
  allowed('data-science', 'Data science and machine learning platform', 30, []),
  allowed('developer-tools', 'Developer tools', 28, ['cli', 'homebrew-tap']),
  allowed('documentation', 'Documentation', 21, ['site'], 'priya'),
  allowed('identity', 'Identity', 14, ['images', 'helm-charts']),
  allowed('mobile', 'Mobile apps', 12, []),
  allowed('observability', 'Observability', 9, ['dashboards', 'agents', 'helm-charts', 'images']),
  allowed('payments', 'Payments', 7, ['sdk-java', 'sdk-dotnet']),
  allowed('platform', 'Platform engineering', 2, ['image-source', 'npm-open-source', 'nuget-internal', 'helm-charts', 'terraform-modules', 'ansible-collections', 'base-images']),
  allowed('search', 'Search', 2, ['images']),
  allowed('security-tooling', 'Security tooling', 1, ['scanners', 'policies']),
  allowed('upstream', 'Upstream', 1, ['npmjs', 'clamav']),
];

/**
 * Answers a Bastion's projects in the browser: `bastion` the first `shown` of the twelve, every other Bastion none; the registrations a
 * walk answers do not exist in the stack, whose read of their projects answers 404.
 */
async function answerProjects(page: Page, bastion = '', shown = 0): Promise<void> {
  await page.route(
    projectsUrl,
    (route) => {
      const name = /\/bastions\/([^/]+)\/projects$/.exec(new URL(route.request().url()).pathname)?.[1] ?? '';
      const items = name === bastion ? twelveProjects.slice(0, shown) : [];
      const repositories = items.reduce((n, p) => n + p.repositories.length, 0);
      return respond<'BastionProjectList'>(route, { items, nextCursor: null, totals: { projects: items.length, repositories } });
    },
  );
}

/**
 * The card's section **Projects** (W-41's C2, R-UI-240, Q-UI-1637): `artifacts`, which allows two projects, and `dmz-hamburg`, which allows
 * none, each card opened with its section opened (`two`, `empty`); then the search of **Allow a project** with the projects of the stack
 * that match "pla" (`search`); then the card's folds **Replicas** and **Tokens** opened beside it (`folds-open`), whose tables hold the form
 * of a table at 1,024 px in German too. Locators are the markup's: the walk renders in German too. Nothing is saved.
 */
export async function* bastionProjects(page: Page): AsyncGenerator<string> {
  await clearFolds(page);
  const registrations = stateRegistrations().items.filter((b) => b.name === 'artifacts');
  registrations.push(healthy('dmz-hamburg', '0192f0c4-7a7e-7b51-9b1e-2f0d6c9e1a65', [contact('quader-bastion-3b5c7d9e8-h6k2v', '192.0.2.75', 'https://packages.dmz-hamburg.example.com', 1)]));
  await page.route('**/api/v1/bastions', (route) => respond<'BastionList'>(route, { items: registrations }));
  await answerProjects(page, 'artifacts', 2);
  await page.reload();
  await page.waitForLoadState('networkidle');
  const cards = page.locator('main quader-bastion-card');
  await expect(cards).toHaveCount(2);
  const settled = (): Promise<unknown> => page.evaluate(() => Promise.all(document.getAnimations().map((a) => a.finished.catch(() => undefined))));
  // The card opens with its sections' reads in flight: the projects' answer writes the section's count and its line into the toggle,
  // and the card's opening moves it. A click pressed before that render and released after it is no click: the toggle took the focus
  // and stayed closed (390 px, 2026-11-27). So a card is clicked into once it has opened and the section holds its line.
  const opened = async (card: Locator, fold: Locator): Promise<Locator> => {
    await fold.click();
    await expect(fold).toHaveAttribute('aria-expanded', 'true');
    const section = card.locator('[data-testid="bastion-projects"] button[aria-expanded]');
    await expect(section.locator('.note')).toBeVisible();
    await settled();
    return section;
  };
  for (const [i, state] of [[0, 'two'], [1, 'empty']] as const) {
    const card = cards.nth(i);
    const fold = card.locator('.head button.fold');
    const section = await opened(card, fold);
    await section.click();
    await expect(section).toHaveAttribute('aria-expanded', 'true');
    await settled();
    await card.locator('[data-testid="bastion-projects"]').scrollIntoViewIfNeeded();
    yield state;
    await section.click();
    // The closing section shortens the page, which moves the card's fold: the press waits for it (Q-UI-2584).
    await settleAct(page);
    await fold.click();
    await expect(fold).toHaveAttribute('aria-expanded', 'false');
    // The closing card moves the next card's fold: its press waits for it (Q-UI-2584).
    await settled();
  }
  const artifacts = cards.nth(0);
  const section = await opened(artifacts, artifacts.locator('.head button.fold'));
  await section.click();
  await expect(section).toHaveAttribute('aria-expanded', 'true');
  await settled();
  const field = artifacts.locator('[data-testid="bastion-projects-allow"] input[role="combobox"]');
  await field.scrollIntoViewIfNeeded();
  await field.fill('pla');
  await expect(page.locator('quader-principal-field [role="listbox"]:not([aria-busy])')).toBeVisible();
  yield 'search';
  await page.keyboard.press('Escape');
  // The closed folds' tables of the same card opened (`folds-open`): Replicas and Tokens hold the form of a table at 1,024 px in English
  // and German, as their closed state is measured too.
  for (const id of ['bastion-replicas', 'bastion-tokens']) {
    const toggle = artifacts.locator(`[data-testid="${id}"] button[aria-expanded]`);
    if ((await toggle.getAttribute('aria-expanded')) !== 'true') await toggle.click();
    await expect(toggle).toHaveAttribute('aria-expanded', 'true');
    // The opening fold moves the next one: its press waits for it (Q-UI-2584).
    await settleAct(page);
  }
  await artifacts.locator('[data-testid="bastion-tokens"]').scrollIntoViewIfNeeded();
  yield 'folds-open';
  await clearFolds(page);
  await page.unroute('**/api/v1/bastions');
  await page.unroute(projectsUrl);
}

/** **Projects of dmz-berlin** (Q-UI-1637): the page of the seed's Bastion with the twelve projects it allows, answered in the browser. */
export async function* bastionProjectsPage(page: Page): AsyncGenerator<string> {
  await answerProjects(page, seededBastion.name, twelveProjects.length);
  await page.reload();
  await expect(page.locator('main quader-bastion-projects tbody tr')).toHaveCount(twelveProjects.length);
  yield '';
}

/**
 * **Download limits of dmz-berlin** (R-UI-241): the rules of the seed's Bastion, the preset's five first and the address's rule after them,
 * then the tab **Blocks** with the two blocks its replica reported. Locators are the markup's: the screen renders in German too.
 */
export async function* bastionLimitsPage(page: Page): AsyncGenerator<string> {
  reportBastionState();
  await page.reload();
  await expect(page.locator('main quader-limit-rules tbody tr').first()).toBeVisible();
  yield '';
  await page.locator('main nav.tab-nav a').nth(1).click();
  await expect(page.locator('main quader-bastion-blocks-tab tbody tr').first()).toBeVisible();
  yield 'blocks';
  // Without Valkey and with more replicas than the limits are divided by (R-BAS-137): the list says so to who may read it here.
  const four = ['c3v8z', 'f6w2h', 'k2m4x', 'p8r3t'].map((r) => `quader-bastion-6c9f7d5b8-${r}`);
  const baseUrl = 'https://packages.dmz-berlin.example.com';
  await page.route('**/api/v1/bastions/*', (route) =>
    amend<'Bastion'>(route, (b) => ({
      ...b,
      contacts: four.map((r) => contact(r, '192.0.2.80', baseUrl, 1)),
      // Each replica blocks on its own: three addresses at the first, one at the third.
      status: four.map((replica, i) => ({ ...b.status[0]!, replica, blocks: b.status[0]!.blocks.slice(0, [3, 0, 1, 0][i]), blocked: [3, 0, 1, 0][i]!, sharedState: alone(3) })),
      overNumber: { baseUrl, running: 4, dividedBy: 3 },
    })),
  );
  await page.reload();
  await expect(page.locator('main quader-bastion-blocks-tab tbody tr').first()).toBeVisible();
  yield 'blocks-over';
  await page.unroute('**/api/v1/bastions/*');
}

/** The registrations and the connections' states as the walk wants them, then the page loaded again. */
async function answer(
  page: Page,
  frankfurtOn: boolean,
  connections: readonly Connection[],
  handovers: readonly NonNullable<Report['handovers']>[number][] = [],
  signs: readonly Schema<'BastionSign'>[] = [],
): Promise<void> {
  const list = '**/api/v1/bastions';
  const settings = '**/api/v1/download-links/settings';
  await page.unroute(list);
  const items = registrations(frankfurtOn, handovers).items.map((b, i) => (i === 0 ? { ...b, signs: [...signs] } : b));
  await page.route(list, (route) => respond<'BastionList'>(route, { items }));
  await page.unroute(projectsUrl);
  await answerProjects(page);
  await page.unroute(settings);
  await page.route(settings, (route) => amend<'DownloadLinkSettings'>(route, { connections: [...connections] }));
  await page.reload();
  await page.waitForLoadState('networkidle');
  await expect(page.locator('main quader-bastion-card')).toHaveCount(registrations(false).items.length);
  // Every card starts folded (Q-UI-1665): the two whose direct reads the walks picture are opened.
  await openCards(page, 'dmz-frankfurt-edge', 'partners');
}

/**
 * **Admin area › Bastions** (R-BAS-007, R-BAS-071): as the stack answers (the seed's registration, its token, one replica that
 * reported its base URL); no registration at all; two registrations with their replicas and tokens, `partners` with the direct reads off and
 * `dmz-frankfurt-edge` with them on while every connection can be read (the switch and its sentence alone); the same with three
 * connections a Bastion cannot read, an encrypted one among them, each line with its reason, and the link to the storage settings, while
 * the encrypted one it reads with each file's key has no line.
 */
export async function* bastionsHandover(page: Page): AsyncGenerator<string> {
  await clearFolds(page);
  await page.reload();
  await expect(page.getByRole('heading', { name: ui('bastions.heading', locale), level: 1 })).toBeVisible();
  // The seed's registration, opened; the profile's own Bastion (`make ui-dev-bastion`, registered as `ui-dev` by the render run) may
  // stand beside it, folded.
  await expect(page.locator('main quader-bastion-card', { hasText: seededBastion.name })).toBeVisible();
  await openCards(page, seededBastion.name);
  yield '';
  await page.route('**/api/v1/bastions', (route) => respond<'BastionList'>(route, { items: [] }));
  await page.reload();
  await expect(page.locator('main quader-empty-state')).toBeVisible();
  yield 'empty';
  await answer(page, true, readable);
  await expect(page.locator('main quader-bastion-card', { hasText: 'dmz-frankfurt-edge' }).locator('[data-testid="bastion-handover-row"] [role="switch"]')).toHaveAttribute('aria-checked', 'true');
  await expect(page.locator('main [data-testid="bastion-declared"]')).toBeVisible();
  yield 'switch';
  await answer(page, true, blocked);
  await expect(page.locator('main [data-testid="bastion-handover-reasons"]')).toBeVisible();
  yield 'reasons';
  await clearFolds(page);
  await page.unroute('**/api/v1/bastions');
  await page.unroute('**/api/v1/download-links/settings');
  await page.unroute(projectsUrl);
}

/**
 * The auditor (`endpoints:read`, `settings:read`): the state as a word, no switch, and the reasons of a registration whose reads are on;
 * then the limits as text, the details of `dmz-frankfurt-edge` opened (R-UI-240).
 */
export async function* bastionsRead(page: Page): AsyncGenerator<string> {
  // One open sign (R-BAS-9350): an auditor reads it with its details and has no act.
  await answer(page, true, blocked, [], [sign({ rule: 'forbidden_call', seen: { what: 'method', family: 'api', method: 'DELETE' } })]);
  await expect(page.locator('main [data-testid="bastion-sign"]')).toHaveCount(1);
  await expect(page.locator('main [data-testid="bastion-sign-acknowledge"], main [data-testid="bastion-sign-acts"]')).toHaveCount(0);
  await expect(page.locator('main [data-testid="bastion-handover-reasons"]')).toBeVisible();
  yield 'reasons';
  const details = page.locator('main quader-bastion-card').first().locator('quader-bastion-limits quader-disclosure.details button[aria-expanded]').first();
  await details.click();
  await expect(details).toHaveAttribute('aria-expanded', 'true');
  await page.evaluate(() => Promise.all(document.getAnimations().map((a) => a.finished.catch(() => undefined))));
  yield 'details';
  await clearFolds(page);
  await page.unroute('**/api/v1/bastions');
  await page.unroute('**/api/v1/download-links/settings');
  await page.unroute(projectsUrl);
}

/**
 * Three connections a Bastion can read (R-BAS-075): `default` read two minutes ago, `eu-backup-frankfurt` whose last handover a
 * replica of `dmz-frankfurt-edge` fell back from at a 403 of the store three minutes ago after a read the day before, and `archive`, which
 * no replica read yet.
 */
const readsConnections = [
  ...readable,
  connection('eu-backup-frankfurt', 'https://s3.backup.eu-central-2.example.net'),
  connection('archive', 'https://objects.archive.internal.example.com', { encrypted: true, usable: false, reasons: [{ code: 'encrypted', detail: null }] }),
];
const readsReported: NonNullable<Report['handovers']> = [
  { connection: 'default', lastRead: at(-2 / 1440), failure: null },
  { connection: 'eu-backup-frankfurt', lastRead: at(-1), failure: { outcome: 'fallback', at: at(-3 / 1440), status: 403, reason: 'the store answered 403' } },
];

/**
 * **Admin area › Bastions**, what a Bastion's replicas read from the object store (R-BAS-075): `dmz-frankfurt-edge` with its
 * direct reads on and a line per connection, working with the time of its last read, failing with the store's 403, the replica and the
 * time, and not read yet; its folded head names the failure. In German too.
 */
export async function* bastionsReads(page: Page): AsyncGenerator<string> {
  await clearFolds(page);
  await answer(page, true, readsConnections, readsReported);
  const reads = page.locator('main quader-bastion-card').first().locator('[data-testid="bastion-handover-reasons"]');
  await expect(reads.locator('[data-testid="bastion-handover-line"][data-kind="failing"]')).toBeVisible();
  await reads.scrollIntoViewIfNeeded();
  yield '';
  await clearFolds(page);
  await page.unroute('**/api/v1/bastions');
  await page.unroute('**/api/v1/download-links/settings');
  await page.unroute(projectsUrl);
}

/** The traces of data keys handed to a Bastion (storage.md R-STOR-096) as the main installation writes them, with the files' paths. */
function handed(id: string, minutesAgo: number, path: string, sha256: string, replica: string): Schema<'AuditEvent'> {
  return {
    id,
    occurredAt: at(-minutesAgo / 1440),
    action: 'bastion.data_key.handed',
    category: 'content',
    outcome: 'success',
    actor: { type: 'user', id: '0192f0b1-2c3d-7e4f-8a5b-6c7d8e9f0a11', name: 'priya', tokenId: '0192f0b1-2c3d-7e4f-8a5b-6c7d8e9f0a12', authMethod: 'bearer' },
    source: { ip: '2001:db8:85a3::8a2e:370:7334', userAgent: 'quader-bastion/0.42.0' },
    traceId: '4317e1747b20e23b669f9b71ee8b4cc5',
    replica: 'quader-packages-7f6d9c8b5-x2k4q',
    endpoint: 'default',
    resource: { type: 'bastion', id: '0192f0c4-7a7e-7b51-9b1e-2f0d6c9e1a40', name: null },
    repository: 'web-frontend/images',
    path,
    reason: null,
    details: {
      bastion: 'dmz-frankfurt-edge',
      replica,
      sha256,
      connection: 'archive',
      storageKeyId: 'sk-archive-2-9b1d77e0',
      linkExpiresAt: at(-minutesAgo / 1440 + 60 / 86_400),
    },
  };
}

/**
 * **Admin area › System › Audit log** with the traces of data keys handed to a Bastion (R-STOR-096), answered in the browser: the render
 * profile has no encrypted connection and no Bastion. The list with two such events beside a switch of the direct reads: the label "Data
 * key of a file handed to a Bastion" and the file. The opened event is not a state of the walk: at 390 px the page's facts break its time
 * over two lines, a defect of the audit log at that width that is not this event's (reported with the join of the handover's data keys),
 * which the walk would put into every run of the job ui-layout; the opened event was looked at by hand.
 */
export async function* auditDataKeys(page: Page): AsyncGenerator<string> {
  const first = handed(
    '01a2072f-9651-714c-a946-b356166142b7', 2, 'portal/api/_blobs/sha256:8bd5b2fc80a85cae4f043abaf3c194acdd15788099478c26cf1df6ac40e4dfc3',
    '8bd5b2fc80a85cae4f043abaf3c194acdd15788099478c26cf1df6ac40e4dfc3', 'quader-bastion-dmz-frankfurt-edge-partners-eu1-6f8b9c7d4f-x2k4q',
  );
  const items = [
    first,
    handed(
      '01a2072f-9674-73ab-bc4b-abf89fa119e8', 3, 'portal/web/_blobs/sha256:08e0c1f337c4349064ac7608662d853bfdfbc4ae09e5f56efeb51b4ed0c53a93',
      '08e0c1f337c4349064ac7608662d853bfdfbc4ae09e5f56efeb51b4ed0c53a93', 'quader-bastion-dmz-frankfurt-edge-partners-eu1-6f8b9c7d4f-m8v2j',
    ),
    {
      ...first,
      id: '01a2072f-960a-77b9-85fb-2c5df71a485e',
      occurredAt: at(-30 / 1440),
      action: 'bastion.handover.enabled',
      category: 'identity',
      source: { ip: '198.51.100.21', userAgent: 'Mozilla/5.0' },
      repository: null,
      path: null,
      details: {},
    },
  ];
  // The log reads its rows (R-OPS-055): each of these events is a row of its own.
  const isList = (url: URL): boolean => url.pathname.endsWith('/api/v1/audit/rows');
  const rows = items.map((event) => ({ event, group: null }));
  await page.route(isList, (route) =>
    respond<'AuditRowList'>(route, { items: rows, nextCursor: null }),
  );
  await page.reload();
  await page.waitForLoadState('networkidle');
  await expect(page.locator('main td.action', { hasText: ui('audit.action.bastion.data_key.handed', locale) }).first()).toBeVisible();
  yield '';
  await page.unroute(isList);
}
