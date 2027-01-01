import { Page, Route, expect } from '@playwright/test';
import { Schema, amend } from './answer';
import { lit, psql } from './seed';
import { settleAct } from './settle';

/**
 * The backup runs of the renders (R-UI-048, R-API-050): the profile runs no backup lane, so its Backups tab and the documentation's shot of
 * it showed only "No backup yet". The seed writes the runs a week of a nightly schedule leaves: the last create completed three hours ago and
 * listed the target (its retention and the three backups it kept), the one before completed with a warning, one failed for a stalled copy
 * (older than the last success, so the status names no failure). A verification is no run: the seed writes three into backup_verification
 * (R-BAK-019), the newest clean, the one before with findings, the oldest failed, and the walks below answer the summary in the browser for
 * the card's other states. Times are relative to the seed's clock; the IDs are fixed, so a second run replaces the rows.
 */

interface BackupRunSeed {
  readonly id: string;
  readonly operation: 'create';
  readonly state: 'completed' | 'completed_with_warnings' | 'failed';
  readonly trigger: 'schedule' | 'manual';
  /** Hours before the seed when it started, and minutes it took. */
  readonly startedHoursAgo: number;
  readonly minutes: number;
  readonly pod: string;
  /** Whether the run's backup is one of those kept: its ID is the snapshot's time. */
  readonly backup: boolean;
  readonly result: Record<string, unknown> | null;
  readonly error: Record<string, unknown> | null;
}

const target = 's3://quader-backups/quader';
const version = '0.61.0';
const GiB = 1024 ** 3;

/** The ID of the key the seed's creates signed with, the one the profile trusts (deploy/ui-dev/backup-signing.pub, R-BAK-033). */
const signingKey = 'bk-428329687c34171c';

/**
 * The three backups the last create kept, newest first: the ages in hours of their runs' starts (the snapshot is a minute later), the
 * ends of their IDs (the first two are the runs' below, the third's run is older than the history shows) and their sizes.
 */
const kept = [
  { hoursAgo: 3, suffix: '00b1', databaseBytes: 412_000_000, blobCount: 18_240, blobBytes: 61 * GiB },
  { hoursAgo: 27, suffix: '00b2', databaseBytes: 409_000_000, blobCount: 18_102, blobBytes: 60 * GiB },
  { hoursAgo: 75, suffix: '7e3a', databaseBytes: 401_000_000, blobCount: 17_866, blobBytes: 59 * GiB },
];

const runs: readonly BackupRunSeed[] = [
  {
    id: '01938f2a-6c10-7a00-8000-0000000000b1',
    operation: 'create',
    state: 'completed',
    trigger: 'schedule',
    startedHoursAgo: 3.25,
    minutes: 14,
    pod: 'quader-backup-29912400-x7k2q',
    backup: true,
    result: {
      outcome: 'completed',
      databaseBytes: kept[0]!.databaseBytes,
      blobCount: kept[0]!.blobCount,
      blobBytes: kept[0]!.blobBytes,
      blobsCopied: 138,
      bytesCopied: 1_210_000_000,
      durationSeconds: 14 * 60,
      retention: { keepLast: 3, keepWithinSeconds: 7 * 86_400 },
      backupsDeleted: [],
      signatureKeyId: signingKey,
    },
    error: null,
  },
  {
    id: '01938f2a-6c10-7a00-8000-0000000000b2',
    operation: 'create',
    state: 'completed_with_warnings',
    trigger: 'schedule',
    startedHoursAgo: 27.25,
    minutes: 16,
    pod: 'quader-backup-29910960-m4p8z',
    backup: true,
    result: {
      outcome: 'completed_with_warnings',
      databaseBytes: kept[1]!.databaseBytes,
      blobCount: kept[1]!.blobCount,
      blobBytes: kept[1]!.blobBytes,
      blobsCopied: 241,
      bytesCopied: 2_480_000_000,
      durationSeconds: 16 * 60,
      warnings: ['pool sweep stopped at the time bound; the next run continues it'],
    },
    error: null,
  },
  {
    id: '01938f2a-6c10-7a00-8000-0000000000b3',
    operation: 'create',
    state: 'failed',
    trigger: 'schedule',
    startedHoursAgo: 51.25,
    minutes: 40,
    pod: 'quader-backup-29909520-q2w9d',
    backup: false,
    result: null,
    error: { code: 'stalled' },
  },
];

/** A timestamp of the seed's clock `hours` ago, as SQL. */
const ago = (hours: number): string => `now() - make_interval(secs => ${Math.round(hours * 3600)})`;

/** A backup's ID as the lane writes it, `<snapshot UTC as yyyymmddThhmmssZ>-<4 hex>`, from the snapshot's SQL time. */
const backupId = (at: string, suffix: string): string => `to_char((${at}) AT TIME ZONE 'UTC', 'YYYYMMDD"T"HH24MISS"Z"') || ${lit(`-${suffix}`)}`;

/** The progress the run's last heartbeat left (R-BAK-009): a create's tables and copied blobs. */
function progress(r: BackupRunSeed): string {
  const copied = typeof r.result?.['blobsCopied'] === 'number' ? (r.result['blobsCopied'] as number) : 52;
  const bytes = typeof r.result?.['bytesCopied'] === 'number' ? (r.result['bytesCopied'] as number) : 610_000_000;
  return `${lit(JSON.stringify({ tablesDone: 58, tablesTotal: 58, blobsToCopy: r.state === 'failed' ? 214 : copied, blobsCopied: copied, bytesCopied: bytes }))}::jsonb`;
}

/** Writes the runs, replacing whatever a run before left (the profile's own lane writes none). */
export function seedBackupRuns(): void {
  const rows = runs.map((r, i) => {
    const started = ago(r.startedHoursAgo);
    const finished = `${started} + interval '${r.minutes} minutes'`;
    const snapshot = r.operation === 'create' ? `${started} + interval '1 minute'` : 'NULL';
    const suffix = r.id.slice(-4);
    let result = r.result === null ? 'NULL' : `${lit(JSON.stringify(r.result))}::jsonb`;
    if (r.result && r.backup) result = `jsonb_set(${result}, '{backupId}', to_jsonb(${backupId(snapshot, suffix)}))`;
    // The last create records what it kept in the target (R-BAK-016): its own backup and the two before.
    if (i === 0) {
      const retained = kept.map((k) => {
        const at = `${ago(k.hoursAgo + 0.25)} + interval '1 minute'`;
        return (
          `jsonb_build_object('backupId', ${backupId(at, k.suffix)}, 'snapshotAt', to_jsonb(${at}), 'quaderVersion', ${lit(version)}, ` +
          `'schemaStep', 165, ` +
          `'databaseBytes', ${k.databaseBytes}, 'blobCount', ${k.blobCount}, 'blobBytes', ${k.blobBytes}, 'damaged', false, ` +
          `'poolKeyIds', '[]'::jsonb, 'sealedKeyIds', '[]'::jsonb, 'signature', 'verified', 'signatureKeyId', ${lit(signingKey)})`
        );
      });
      result = `jsonb_set(${result}, '{retained}', jsonb_build_array(${retained.join(', ')}))`;
    }
    return (
      `(${lit(r.id)}, ${lit(r.operation)}, ${r.backup ? backupId(snapshot, suffix) : 'NULL'}, ${lit(r.state)}, 'none', ${lit(r.trigger)}, ` +
      `${lit(target)}, ${lit(r.pod)}, ${lit(version)}, ${snapshot}, ${progress(r)}, ${result}, ` +
      `${r.error === null ? 'NULL' : `${lit(JSON.stringify(r.error))}::jsonb`}, ${started}, ${finished}, ${finished}, ${finished}, ` +
      `${r.trigger === 'schedule' ? lit(r.pod.replace(/-[a-z0-9]{5}$/, '')) : 'NULL'})`
    );
  });
  psql(
    [
      'BEGIN;',
      'DELETE FROM backup_verification;',
      `INSERT INTO backup_verification (id, trigger, scope, deep, target, pod, job_name, quader_version, state, newest_backup_id,
                                       newest_snapshot_at, complete_backups, findings_count, result, error, started_at, finished_at)
       VALUES ${verificationRows().join(',\n              ')};`,
      'DELETE FROM backup_run;',
      `INSERT INTO backup_run (id, operation, backup_id, state, hold, trigger, target, pod, quader_version, snapshot_at, progress, result,
                              error, started_at, heartbeat_at, lease_expires_at, finished_at, job_name)
       VALUES ${rows.join(',\n              ')};`,
      'COMMIT;',
    ].join('\n'),
  );
}

interface VerificationSeed {
  readonly id: string;
  readonly state: 'completed' | 'failed';
  /** Hours before the seed when it started, and seconds it took. */
  readonly startedHoursAgo: number;
  readonly seconds: number;
  readonly pod: string;
  /** The kept backup (its place in `kept`) that was the newest in the target then; null where the run did not get as far. */
  readonly newest: number | null;
  readonly findings: number;
  readonly error: Record<string, unknown> | null;
}

/**
 * The verifications of the renders (R-BAK-019): the CronJob's last three, the newest clean, the one before finding three pool objects of
 * its backup missing, the oldest failed because the target did not answer.
 */
const verifications: readonly VerificationSeed[] = [
  { id: '01938f2a-6c10-7a00-8000-0000000000c1', state: 'completed', startedHoursAgo: 2, seconds: 191, pod: 'quader-backup-verify-29912700-k2m4p', newest: 0, findings: 0, error: null },
  { id: '01938f2a-6c10-7a00-8000-0000000000c2', state: 'completed', startedHoursAgo: 26, seconds: 174, pod: 'quader-backup-verify-29911260-r8t3w', newest: 1, findings: 3, error: null },
  {
    id: '01938f2a-6c10-7a00-8000-0000000000c3',
    state: 'failed',
    startedHoursAgo: 50,
    seconds: 31,
    pod: 'quader-backup-verify-29909820-b6n1c',
    newest: null,
    findings: 0,
    error: { code: 'temporary', message: 'list s3://quader-backups/quader/backups/: dial tcp 10.0.4.7:443: i/o timeout' },
  },
];

/** The digest of a missing pool object of the seed's findings, `n` its place. */
const missingDigest = (n: number): string => `sha256:${(0x5e1d00 + n).toString(16).padStart(64, '0')}`;

/** The rows of backup_verification, as SQL values. */
function verificationRows(): string[] {
  return verifications.map((v) => {
    const started = ago(v.startedHoursAgo);
    const finished = `${started} + make_interval(secs => ${v.seconds})`;
    const k = v.newest === null ? null : kept[v.newest]!;
    const snapshot = k === null ? 'NULL' : `${ago(k.hoursAgo + 0.25)} + interval '1 minute'`;
    const id = k === null ? 'NULL' : backupId(snapshot, k.suffix);
    const findings = Array.from(
      { length: v.findings },
      (_, i) => `jsonb_build_object('kind', 'missing', 'backupId', ${id}, 'object', ${lit(missingDigest(i))})`,
    );
    const result =
      v.state === 'failed'
        ? 'NULL'
        : `jsonb_build_object('verified', jsonb_build_array(${id}), 'findings', jsonb_build_array(${findings.join(', ')}), ` +
          `'findingsTruncated', false, 'notAuthenticated', 0, 'superseded', '[]'::jsonb)`;
    return (
      `(${lit(v.id)}, 'schedule', 'latest', false, ${lit(target)}, ${lit(v.pod)}, ${lit(v.pod.replace(/-[a-z0-9]{5}$/, ''))}, ` +
      `${lit(version)}, ${lit(v.state)}, ${id}, ${snapshot}, ${k === null ? 0 : kept.length}, ${v.findings}, ${result}, ` +
      `${v.error === null ? 'NULL' : `${lit(JSON.stringify(v.error))}::jsonb`}, ${started}, ${finished})`
    );
  });
}

type Summary = Schema<'BackupSummary'>;

const SUMMARY = '**/api/v1/system/backups/summary';

/** Answers the backup summary in the browser with the seed's, changed by `change`. */
async function answerSummary(page: Page, change: (s: Summary) => Summary): Promise<void> {
  await page.route(SUMMARY, async (route: Route) => {
    if (route.request().method() !== 'GET') return route.fallback();
    await amend<'BackupSummary'>(route, change);
  });
}

/** The summary with the newest verification finding `count` pool objects missing, and the target's newest backup older than the bound. */
function withFindings(s: Summary, count: number): Summary {
  return { ...s, verification: { ...s.verification, targetBehind: true, last: { ...s.verification.last!, findingsCount: count } } };
}

/** The summary as after a failed verification: the seed's oldest, whose target did not answer. */
function withFailure(s: Summary): Summary {
  const last = { ...s.verification.last!, state: 'failed', findingsCount: 0, newestBackup: null, error: verifications[2]!.error };
  return { ...s, verification: { ...s.verification, last } };
}

/** The summary of an installation never verified, whose backup holds the replicas' database login. */
function neverVerified(s: Summary): Summary {
  return { ...s, verification: { ...s.verification, last: null, overdue: null, targetBehind: null, backupLoginSeparate: false } };
}

/**
 * The card Verification and the list Verifications of the Backups tab (R-UI-048, R-BAK-019): the seed's findings and failure opened in
 * their rows; then the card as the summary answers after a verification with findings and a target behind its backup, after a failed
 * one, and on an installation never verified whose backup holds the replicas' login. The controls are found by their place, so the walk
 * runs in German too.
 */
export async function* backupVerifications(page: Page): AsyncGenerator<string> {
  const card = page.locator('main [data-testid="verification-card"]');
  const rows = page.locator('main [data-testid="verification-rows"] tbody tr:not(.expansion)');
  await expect(rows).toHaveCount(verifications.length);
  await rows.nth(1).locator('button[aria-expanded]').click();
  // The opening row moves the next one's Details: the press waits for it (Q-UI-2584).
  await settleAct(page);
  await rows.nth(2).locator('button[aria-expanded]').click();
  await expect(page.locator('main [data-testid="verification-detail"]')).toHaveCount(2);
  yield 'opened';

  const states: readonly (readonly [string, (s: Summary) => Summary, string])[] = [
    ['findings', (s) => withFindings(s, 3), '.badge.bad'],
    ['failed', withFailure, 'quader-technical-details'],
    ['never', neverVerified, 'button.help-sign'],
  ];
  for (const [state, change, mark] of states) {
    await answerSummary(page, change);
    await page.reload();
    await expect(card.locator(mark).first()).toBeVisible();
    yield state;
    await page.unroute(SUMMARY);
  }
}

/** The summary of a target that holds three backups no trusted key signed, one for each reason (R-BAK-034). */
function withRefused(s: Summary): Summary {
  const refused = [
    { backupId: '20990103T000000Z-c41d', signature: 'unsigned', signatureKeyId: null },
    { backupId: '20990102T000000Z-9e07', signature: 'unknown_key', signatureKeyId: 'bk-00112233aabbccdd' },
    { backupId: '20990101T000000Z-5b2f', signature: 'invalid', signatureKeyId: signingKey },
  ];
  return { ...s, storedBackups: { ...s.storedBackups!, refused, refusedTotal: refused.length } };
}

/** The summary after the signing key was replaced and the older key is trusted no more, with more refused backups than it lists. */
function withReplacedKey(s: Summary): Summary {
  const items = s.storedBackups!.items.map((b, i) => (i === 0 ? b : { ...b, signature: 'unknown_key', signatureKeyId: 'bk-7c20d4e1a95b6f38' }));
  const refused = Array.from({ length: 10 }, (_, i) => ({ backupId: `202611${30 - i}T020000Z-${(0x3a10 + i * 7).toString(16)}`, signature: 'unsigned', signatureKeyId: null }));
  return { ...s, storedBackups: { ...s.storedBackups!, items, refused, refusedTotal: 23 } };
}

/** The summary of an installation that trusts no key: a backup that is signed, one that is not and is damaged, and one whose signature is malformed. */
function withoutTrustedKey(s: Summary): Summary {
  const states = ['not_checked', 'unsigned', 'invalid'];
  const items = s.storedBackups!.items.map((b, i) => ({ ...b, damaged: i === 1, signature: states[i % 3]!, signatureKeyId: i % 3 === 0 ? signingKey : null }));
  return { ...s, storedBackups: { ...s.storedBackups!, items } };
}

/**
 * The stored backups by what is known of their signatures (R-UI-048, R-BAK-034): beside refused ones with a key's ID opened, after a
 * key was replaced, and on an installation that trusts no key; then the detail of a run that signed. The controls are found by their place.
 */
export async function* backupSignatures(page: Page): AsyncGenerator<string> {
  const stored = page.locator('main section[aria-labelledby="bk-stored"]');
  await answerSummary(page, withRefused);
  await page.reload();
  const refused = stored.getByTestId('refused-backups');
  await expect(refused.locator('li')).toHaveCount(3);
  await refused.scrollIntoViewIfNeeded();
  yield 'refused';
  await refused.locator('quader-hash-details button').first().click();
  await expect(page.locator('.hash-facts')).toBeVisible();
  await settleAct(page);
  yield 'key';
  await page.unroute(SUMMARY);

  await answerSummary(page, withReplacedKey);
  await page.reload();
  await expect(stored.locator('tbody .badge.warn')).toHaveCount(2);
  await expect(refused.locator('li')).toHaveCount(10);
  await stored.scrollIntoViewIfNeeded();
  yield 'replaced';
  await page.unroute(SUMMARY);

  await answerSummary(page, withoutTrustedKey);
  await page.reload();
  await expect(stored.locator('tbody .badge.warn')).toHaveCount(1);
  await stored.scrollIntoViewIfNeeded();
  yield 'unchecked';
  await page.unroute(SUMMARY);

  await page.reload();
  await page.locator('main tbody td.actions button:not([aria-expanded])').first().click();
  await expect(page.locator('main section[aria-labelledby="bk-detail"] .signature')).toBeVisible();
  yield 'run';
}

/** The dashboard's row Last backup with the newest verification's findings beside it (R-UI-165, Q-UI-1742). */
export async function* dashboardVerification(page: Page): AsyncGenerator<string> {
  await answerSummary(page, (s) => withFindings(s, 3));
  await page.reload();
  await expect(page.locator('main [data-testid="verification-mark"]')).toBeVisible();
  yield 'backup-verification';
  await page.unroute(SUMMARY);
}
