import { formatNumber } from '@angular/common';
import { Bastion, BastionTokenSummary } from '../../api/bastions-api';
import { formatDuration } from '../../shared/access/duration';
import { formatCount } from '../../shared/format-count';
import { formatTime, isToday } from '../../shared/time-format';
import { replicasOf, standing } from './presence';

/** How long a replica's report counts as its state now (R-UI-240): an older one is no report. */
export const REPORT_FRESH_MS = 5 * 60_000;

export type ReplicaStatus = Bastion['status'][number];

/** One active block a replica reported, with that replica (R-UI-241's **Blocks**). */
export interface ReportedBlock {
  readonly address: string;
  readonly until: string;
  readonly reason: string;
  readonly replica: string;
}

/**
 * The time a registration is judged at (Q-UI-1701): the server's time of the read that answered it, `asOf`, the instant its `state` was
 * judged. Every age, freshness and expiry of the card and the limits counts from it, never from the browser's clock: a clock ten minutes
 * ahead made the card say "No replica has made contact for 11 minutes." beside **Connected**, one behind kept reports of fifteen
 * minutes ago as the state now.
 */
export function judgedAt(bastion: Pick<Bastion, 'asOf'>): number {
  return Date.parse(bastion.asOf);
}

/** The reports of the last five minutes, the newest first, of the replicas that run or are silent. */
export function freshReports(bastion: Pick<Bastion, 'status'>, now: number): ReplicaStatus[] {
  return standing(bastion.status).filter((s) => now - Date.parse(s.reportedAt) <= REPORT_FRESH_MS);
}

/**
 * Every active block the replicas reported within the last hour, the one ending last first; an address per replica (R-UI-241). A block
 * of an earlier replica that counted alone is left out: it ended with that replica's memory. One that a contact from outside the listed
 * networks reported is none of the Bastion's.
 */
export function reportedBlocks(bastion: Pick<Bastion, 'status'>, now: number): ReportedBlock[] {
  return replicasOf(bastion.status)
    .filter((s) => s.presence !== 'earlier' || s.sharedState.state === 'shared')
    .flatMap((s) => s.blocks.map((b) => ({ ...b, replica: s.replica })))
    .filter((b) => Date.parse(b.until) > now)
    .sort((a, b) => b.until.localeCompare(a.until) || a.address.localeCompare(b.address));
}

/**
 * Why a Bastion blocked an address, in words (R-UI-240, R-UI-241): the closed list a Bastion reports (E9b, R-LIM-045). A code outside
 * it, from a Bastion of a later release, stands as it came.
 */
export function blockReasonText(reason: string): string {
  switch (reason) {
    case 'refusals':
      return $localize`:@@bastion.block-reason.refusals:Too many requests refused by its flood protection`;
    case 'failed_auth':
      return $localize`:@@bastion.block-reason.failed-auth:Too many failed sign-ins`;
    case 'refused_requests':
      return $localize`:@@bastion.block-reason.refused-requests:Too many requests refused by its download limits`;
    default:
      return reason;
  }
}

/** The time since `iso` in whole minutes, hours or days: "20 minutes", "3 hours". */
export function sinceText(iso: string, now: number, locale: string): string {
  const seconds = Math.max(60, Math.floor((now - Date.parse(iso)) / 1000));
  const unit = seconds >= 86_400 ? 86_400 : seconds >= 3_600 ? 3_600 : 60;
  return formatDuration(Math.floor(seconds / unit) * unit, locale);
}

/** A moment inside a sentence: "at 13:58" of the reader's today, "on 28.12.2026 (Mon.) at 13:58" of another day. */
export function moment(iso: string, now: number): string {
  const time = formatTime(iso, { part: 'minutes' });
  return isToday(iso, { now })
    ? $localize`:@@bastion.sign.moment.today:at ${time}:time:`
    : $localize`:@@bastion.sign.moment.day:on ${formatTime(iso, { part: 'date' })}:date: at ${time}:time:`;
}

/** Since when something goes on: the time of the reader's today, with its date on another day. */
export function sinceMoment(iso: string, now: number): string {
  return formatTime(iso, { part: isToday(iso, { now }) ? 'minutes' : 'stamp', now });
}

/** "14.0 GB": one decimal, as the state line reads (R-UI-240). */
export function gigabytes(bytes: number, locale: string): string {
  return `${formatNumber(bytes / 1e9, locale, '1.1-1')}\u00a0GB`;
}

/** "41 MB/s": whole megabytes a second. */
export function megabytesPerSecond(bytes: number, locale: string): string {
  return `${formatNumber(bytes / 1e6, locale, '1.0-0')}\u00a0MB/s`;
}

/**
 * The lowest request figure per address an edge in front of the Bastion reported (R-BAS-093): `rps=<n>` of a contact's `edgeLimit`;
 * null where no replica reported one, or every one reported `off` or connections alone. An earlier replica's figure is not read.
 */
export function edgeRequestsPerSecond(bastion: Pick<Bastion, 'contacts'>): number | null {
  const figures = standing(bastion.contacts).flatMap((c) => {
    const m = /(?:^|[;\s])rps=(\d+)/.exec(c.edgeLimit ?? '');
    return m ? [Number(m[1])] : [];
  });
  return figures.length > 0 ? Math.min(...figures) : null;
}

/**
 * The edge figure where a configured per-address request figure lies above it (R-UI-240): the ingress refuses before the Bastion's
 * figures apply. Null where none does.
 */
export function edgeBelowFigures(bastion: Pick<Bastion, 'contacts' | 'limits'>): number | null {
  const edge = edgeRequestsPerSecond(bastion);
  if (edge === null) return null;
  const f = bastion.limits.flood;
  return [f.anonymous.requestsPerSecond, f.authenticated.requestsPerSecond, f.gui.requestsPerSecond].some((v) => v > edge) ? edge : null;
}

/** Why the builder of the public catalogue builds nothing for a registration (R-BAS-104), as its `catalogue.reason` says it. */
export type CatalogueStop = NonNullable<NonNullable<Bastion['catalogue']>['reason']>;

/**
 * What the card says of the builder's last run while the web interface is on (R-BAS-104, R-UI-240): `stopped` with its reason, `built`
 * with the time of the run, or `pending` while no run completed since the switch (also before the first run made a state). Null while
 * the web interface is off: the card says nothing of a catalogue then.
 */
export type CatalogueLine =
  | { readonly kind: 'stopped'; readonly reason: CatalogueStop }
  | { readonly kind: 'built'; readonly at: string }
  | { readonly kind: 'pending' };

export function catalogueLine(bastion: Pick<Bastion, 'switches' | 'catalogue'>): CatalogueLine | null {
  if (!bastion.switches.gui) return null;
  const c = bastion.catalogue ?? null;
  if (c?.outcome === 'stopped' && c.reason) return { kind: 'stopped', reason: c.reason };
  if (c?.outcome === 'built' && c.checkedAt) return { kind: 'built', at: c.checkedAt };
  return { kind: 'pending' };
}

/**
 * What the row **Web interface** says of the builder while the web interface is on (R-BAS-104, Q-BAS-497): after the switch's word
 * the time of the last build (`built`), "Not built yet" (`pending`), or, while no replica made contact, that it is built once one has
 * (`waits`); in their place a warning under the row where the builder stopped: the main installation admits no request without a
 * credential (`refused`), the base URL the newest contact reported is not an address of the installation (`unlisted`, with that URL),
 * or the newest contact reported none (`no-url`). Null while the web interface is off.
 */
export type CatalogueNote =
  | { readonly kind: 'built'; readonly at: string }
  | { readonly kind: 'pending' }
  | { readonly kind: 'waits' }
  | { readonly kind: 'refused' }
  | { readonly kind: 'unlisted'; readonly url: string }
  | { readonly kind: 'no-url' };

export function catalogueNote(bastion: Pick<Bastion, 'switches' | 'catalogue' | 'contacts'>): CatalogueNote | null {
  const line = catalogueLine(bastion);
  if (!line || line.kind !== 'stopped') return line;
  if (line.reason === 'anonymous_requests_refused') return { kind: 'refused' };
  const newest = newestContact(standing(bastion.contacts)) ?? newestContact(replicasOf(bastion.contacts));
  if (!newest) return { kind: 'waits' };
  return newest.baseUrl ? { kind: 'unlisted', url: newest.baseUrl } : { kind: 'no-url' };
}

/** What the builder of the public catalogue could not bring up to date (Q-BAS-182335), and one of them. */
export type CatalogueFailing = NonNullable<NonNullable<Bastion['catalogue']>['failing']>;
export type CatalogueFailure = CatalogueFailing['units'][number];

/** What the web interface of a Bastion shows behind the main installation (R-UI-240); null while it is off, while the builder stopped and while nothing is. */
export function catalogueFailing(bastion: Pick<Bastion, 'switches' | 'catalogue'>): CatalogueFailing | null {
  const line = catalogueLine(bastion);
  return line && line.kind !== 'stopped' ? (bastion.catalogue?.failing ?? null) : null;
}

/** The contact with the latest time; null where no replica made contact. */
export function newestContact(contacts: Bastion['contacts']): Bastion['contacts'][number] | null {
  let newest: Bastion['contacts'][number] | null = null;
  for (const c of contacts) if (!newest || Date.parse(c.contactAt) > Date.parse(newest.contactAt)) newest = c;
  return newest;
}

/** A token that expires within this many days carries the warning mark and turns the section **Tokens** into a warning (R-BAS-007). */
export const BASTION_TOKEN_WARN_DAYS = 30;

const DAY_MS = 86_400_000;

/** The state of a token against `now`: expired, expiring within the warning window, or fine. */
export function tokenExpiry(token: Pick<BastionTokenSummary, 'expiresAt'>, now: number): 'expired' | 'soon' | 'ok' {
  // The declared token does not expire (R-BAS-127).
  if (!token.expiresAt) return 'ok';
  const left = Date.parse(token.expiresAt) - now;
  if (left <= 0) return 'expired';
  return left < BASTION_TOKEN_WARN_DAYS * DAY_MS ? 'soon' : 'ok';
}

/** How long a deployment's address stands in the card's head after its last contact (Q-UI-1641): a deployment taken down drops out a day later. */
export const DEPLOYMENT_HEARD_MS = 24 * 3_600_000;

/**
 * The window in which the main installation counts a deployment among those that divide the registration's ceiling, slots and
 * throughput (bastion.md R-BAS-138, `iface.DeploymentWindow`): a contact within the last three minutes.
 */
export const DEPLOYMENT_WINDOW_MS = 3 * 60_000;

/** The host of a base URL as the card names it: no scheme, no default port, no path ("pkgs.example.com", "pkgs.example.com:8443"). */
export function hostOf(baseUrl: string): string {
  try {
    return new URL(baseUrl).host || baseUrl;
  } catch {
    return baseUrl;
  }
}

/**
 * One deployment of a registration (Q-UI-1643): the replicas that report one base URL. A pair of deployments under one registration
 * (two clusters, two addresses, one token) is legitimate. `baseUrl` is empty for the replicas that reported none.
 */
export interface Deployment {
  readonly baseUrl: string;
  readonly host: string;
  /** Its replicas' contacts, the most recent first. */
  readonly contacts: readonly BastionContact[];
  /** The time of its most recent contact. */
  readonly last: string;
}

type BastionContact = Bastion['contacts'][number];

/** The contacts of the replicas that run or are silent, grouped by the base URL they report, by host; those that reported none last. */
export function deployments(bastion: Pick<Bastion, 'contacts'>): Deployment[] {
  return deploymentsOf(standing(bastion.contacts));
}

function deploymentsOf(all: readonly BastionContact[]): Deployment[] {
  const groups = new Map<string, BastionContact[]>();
  for (const c of all) groups.set(c.baseUrl, [...(groups.get(c.baseUrl) ?? []), c]);
  return [...groups.entries()]
    .map(([baseUrl, contacts]) => {
      const sorted = [...contacts].sort((a, b) => Date.parse(b.contactAt) - Date.parse(a.contactAt));
      return { baseUrl, host: baseUrl === '' ? '' : hostOf(baseUrl), contacts: sorted, last: sorted[0]!.contactAt };
    })
    .sort((a, b) => (a.host === '') !== (b.host === '') ? (a.host === '' ? 1 : -1) : a.host.localeCompare(b.host));
}

/**
 * The version the replicas that run should all have: the one most of them run, the newest of several. A replica on another one is out of
 * step (R-UI-240); empty where they agree.
 */
export function commonRelease(contacts: readonly BastionContact[]): string {
  const runs = new Map<string, number>();
  for (const c of contacts) if (c.presence === 'running') runs.set(c.release, (runs.get(c.release) ?? 0) + 1);
  if (runs.size < 2) return '';
  return [...runs.entries()].sort((a, b) => b[1] - a[1] || b[0].localeCompare(a[0], 'en', { numeric: true }))[0]![0];
}

/** How a row of **Replicas** is out of step: not heard, on another version than the others, on an older configuration. */
export interface OutOfStep {
  readonly silent: boolean;
  /** The version the others run; empty where this one runs it too. */
  readonly others: string;
  readonly behind: boolean;
}

/** The order of the open list (R-UI-240): the silent replicas first, then those out of step, then by name. */
export function listOrder(step: (c: BastionContact) => OutOfStep): (a: BastionContact, b: BastionContact) => number {
  const rank = (c: BastionContact): number => {
    const s = step(c);
    return s.silent ? 0 : s.others || s.behind ? 1 : 2;
  };
  return (a, b) => rank(a) - rank(b) || a.replica.localeCompare(b.replica, 'en', { numeric: true });
}

/** How a contact is out of step beside the registration's other replicas. */
export function outOfStep(bastion: Pick<Bastion, 'contacts' | 'status'>): (c: BastionContact) => OutOfStep {
  const common = commonRelease(bastion.contacts);
  const behind = new Set(bastion.status.filter((s) => s.behind).map((s) => s.replica));
  return (c) => ({
    silent: c.presence === 'silent',
    others: c.presence === 'running' && common !== '' && c.release !== common ? common : '',
    behind: behind.has(c.replica),
  });
}

/**
 * The hosts the card's head names (R-UI-240, Q-UI-1641): each deployment that reported a base URL and made contact within the last 24
 * hours, by host, one whose replicas all said goodbye included; none before the first contact, and none of a contact from outside the
 * listed networks. Neither a registration nor its declaration holds the Bastion's public address: the base
 * URL its replicas report is the one the main installation knows.
 */
export function headHosts(bastion: Pick<Bastion, 'contacts'>, now: number): string[] {
  return deploymentsOf(replicasOf(bastion.contacts))
    .filter((d) => d.host !== '' && now - Date.parse(d.last) <= DEPLOYMENT_HEARD_MS)
    .map((d) => d.host);
}

/**
 * When each replica was last heard: the later of its last contact (a handshake) and its last status report, the rule of the state the
 * main installation computes (`StateOf` of internal/bastionmain/state.go, R-BAS-133). A replica that reports but has not handshaken for
 * five minutes is heard, as the badge **Connected** says; the column **Last contact** of **Replicas** shows this time.
 */
export function heardAt(bastion: Pick<Bastion, 'contacts' | 'status'>): (c: BastionContact) => { readonly ms: number; readonly at: string } {
  const reported = new Map<string, string>();
  for (const s of bastion.status) {
    const was = reported.get(s.replica);
    if (!was || Date.parse(s.reportedAt) > Date.parse(was)) reported.set(s.replica, s.reportedAt);
  }
  return (c) => {
    const r = reported.get(c.replica);
    const at = r && Date.parse(r) > Date.parse(c.contactAt) ? r : c.contactAt;
    return { ms: Date.parse(at), at };
  };
}

/**
 * What the section **Replicas** says (R-UI-240, Q-UI-1622, Q-UI-1643): `none` before a contact; `outside` while every contact came from
 * outside the listed networks, a warning unless the registration is disabled; `silent` when no replica runs, since the
 * newest was heard (a contact or a status report, `heardAt`), a warning only while the registration is not disabled and that is more than
 * five minutes ago (`REPORT_FRESH_MS`), which is exactly when the badge says **Contact lost**; otherwise `current` with the replicas that
 * run, when the newest of them was heard and its version, the versions those replicas run (the newest version first, each
 * once), the number of deployments they report, the deployments that divide the registration's figures (`sharing`, those whose contact
 * lies within `DEPLOYMENT_WINDOW_MS`, as the main installation counts them, Q-UI-1668), and the deployments heard within 24 hours but not
 * in the last five minutes beside a current one (`silentDeployments`, each a warning). Of the replicas that run or are silent
 * (`total`) it counts the silent ones of every other deployment with the time the latest of them was heard (`silentReplicas`), and
 * those that apply an older configuration, as the main installation judges it (`behind`). An earlier replica counts for nothing of it,
 * nor does a contact from outside the listed networks.
 * Different base URLs are no warning: they are a pair of deployments.
 */
export type ContactHealth =
  | { readonly kind: 'none' }
  | { readonly kind: 'outside'; readonly warn: boolean }
  | { readonly kind: 'silent'; readonly since: string; readonly warn: boolean }
  | {
      readonly kind: 'current';
      readonly count: number;
      readonly last: string;
      readonly release: string;
      readonly releases: readonly string[];
      readonly deployments: number;
      readonly sharing: number;
      readonly silentDeployments: readonly { readonly host: string; readonly since: string }[];
      readonly total: number;
      readonly silentReplicas: { readonly count: number; readonly since: string } | null;
      readonly behind: number;
    };

/** Compares two versions of Quader part by part, a number as a number. */
const VERSION_ORDER = new Intl.Collator('en', { numeric: true });

export function contactHealth(bastion: Pick<Bastion, 'contacts' | 'disabled' | 'status'>, now: number): ContactHealth {
  const contacts = replicasOf(bastion.contacts);
  if (contacts.length === 0) return bastion.contacts.length === 0 ? { kind: 'none' } : { kind: 'outside', warn: !bastion.disabled };
  const heard = heardAt(bastion);
  const latest = (cs: readonly BastionContact[]): string =>
    cs.map(heard).reduce((a, b) => (b.ms > a.ms ? b : a)).at;
  const current = contacts.filter((c) => c.presence === 'running').sort((a, b) => heard(b).ms - heard(a).ms);
  const newest = newestContact(current);
  if (!newest) {
    const since = latest(contacts);
    return { kind: 'silent', since, warn: !bastion.disabled && now - Date.parse(since) > REPORT_FRESH_MS };
  }
  // Not by the time a replica was heard, which would turn the order round with every report.
  const releases = [...new Set(current.map((c) => c.release))].sort((a, b) => VERSION_ORDER.compare(b, a));
  const silentDeployments = deployments(bastion)
    .filter((d) => d.host !== '')
    .map((d) => ({ baseUrl: d.baseUrl, host: d.host, since: latest(d.contacts) }))
    .filter((d) => {
      const age = now - Date.parse(d.since);
      return age > REPORT_FRESH_MS && age <= DEPLOYMENT_HEARD_MS;
    });
  // One fact, one warning: the replicas of a deployment named above are not counted again.
  const named = new Set(silentDeployments.map((d) => d.baseUrl));
  const silent = contacts.filter((c) => c.presence === 'silent' && !named.has(c.baseUrl));
  const live = new Set(current.map((c) => c.baseUrl).filter((u) => u !== '')).size;
  const sharing = new Set(
    current.filter((c) => c.baseUrl !== '' && now - Date.parse(c.contactAt) <= DEPLOYMENT_WINDOW_MS).map((c) => c.baseUrl),
  ).size;
  return {
    kind: 'current',
    count: current.length,
    last: latest(current),
    release: newest.release,
    releases,
    deployments: live,
    sharing,
    silentDeployments: silentDeployments.map(({ host, since }) => ({ host, since })),
    total: standing(contacts).length,
    silentReplicas: silent.length > 0 ? { count: silent.length, since: latest(silent) } : null,
    behind: bastion.status.filter((s) => s.behind).length,
  };
}

type CurrentHealth = Extract<ContactHealth, { kind: 'current' }>;

/** "1 of 3 replicas not heard for 12 minutes" (R-UI-240): the silent replicas of the card; empty for none. */
export function silentText(h: CurrentHealth, now: number, locale: string): string {
  if (!h.silentReplicas) return '';
  const { count, since } = h.silentReplicas;
  const duration = sinceText(since, now, locale);
  return count === 1
    ? $localize`:@@bastion.replicas.silent-one:1 of ${h.total}:count:\u00a0replicas not heard for ${duration}:duration:`
    : $localize`:@@bastion.replicas.silent-some:${count}:silent: of ${h.total}:count:\u00a0replicas not heard for ${duration}:duration:`;
}

/** "1 of 3 replicas has an older configuration" (R-UI-240); empty for none. */
export function behindText(h: CurrentHealth): string {
  if (h.behind === 0) return '';
  if (h.total === 1) return $localize`:@@bastion.replicas.behind-single:The replica has an older configuration`;
  return h.behind === 1
    ? $localize`:@@bastion.replicas.behind-one:1 of ${h.total}:count:\u00a0replicas has an older configuration`
    : $localize`:@@bastion.replicas.behind:${h.behind}:behind: of ${h.total}:count:\u00a0replicas have an older configuration`;
}

/**
 * What the section **Tokens** says (R-UI-240, Q-UI-1623): `none` without a token; `expired` with the first token whose expiry lies
 * before now; `soon` with the token that expires first within `BASTION_TOKEN_WARN_DAYS`; otherwise `ok` with the earliest expiry, or
 * null where no token expires.
 */
export type TokenHealth =
  | { readonly kind: 'none' }
  | { readonly kind: 'expired'; readonly token: BastionTokenSummary }
  | { readonly kind: 'soon'; readonly token: BastionTokenSummary }
  | { readonly kind: 'ok'; readonly next: string | null };

export function tokenHealth(bastion: Pick<Bastion, 'tokens'>, now: number): TokenHealth {
  if (bastion.tokens.length === 0) return { kind: 'none' };
  const expired = bastion.tokens.find((t) => tokenExpiry(t, now) === 'expired');
  if (expired) return { kind: 'expired', token: expired };
  const expiring = bastion.tokens
    .filter((t) => t.expiresAt !== null)
    .sort((a, b) => Date.parse(a.expiresAt!) - Date.parse(b.expiresAt!));
  const first = expiring[0];
  if (first && tokenExpiry(first, now) === 'soon') return { kind: 'soon', token: first };
  return { kind: 'ok', next: first?.expiresAt ?? null };
}

/**
 * The replicas of one token (R-BAS-007): those whose last contact came with it in the last five minutes, and those without a contact since.
 * `unlisted` are the contacts from outside the listed networks that use it: no replicas, and who holds the token loses it all the same.
 */
export interface TokenReplicas {
  readonly using: readonly BastionContact[];
  readonly silent: readonly BastionContact[];
  readonly unlisted: readonly BastionContact[];
}

/** "1 unlisted contact", "2 unlisted contacts" (Q-BAS-152060); empty for none. */
export function unlistedText(n: number, locale: string): string {
  if (n === 0) return '';
  return n === 1 ? $localize`:@@bastion.unlisted.heading-one:1\u00a0unlisted contact` : $localize`:@@bastion.unlisted.heading:${formatCount(n, locale)}:count:\u00a0unlisted contacts`;
}

/**
 * Which replicas a token matters to (R-BAS-007, Q-BAS-115910), each list the newest contact first. It goes by the last contact, which
 * names the token it came with, never by a status report, which names none. A replica without a contact since then may
 * start again with it, so it is no user and is not left out. An earlier replica said goodbye or was replaced and counts for nothing
 * (R-UI-240).
 */
export function tokenReplicas(bastion: Pick<Bastion, 'contacts'>, token: string, now: number): TokenReplicas {
  const uses = (c: BastionContact): boolean => now - Date.parse(c.contactAt) <= REPORT_FRESH_MS;
  const held = bastion.contacts.filter((c) => c.tokenId === token).sort((a, b) => Date.parse(b.contactAt) - Date.parse(a.contactAt));
  const known = standing(held);
  return { using: known.filter(uses), silent: known.filter((c) => !uses(c)), unlisted: held.filter((c) => c.presence === 'unlisted' && uses(c)) };
}

/**
 * What a token's row says of its replicas while the registration has more than one valid token (R-BAS-007): empty while it has one, for
 * an expired token, for a token that was never used and that no replica holds, whose row says "Not used yet", and where a replica's
 * contact names no token, so that nobody can say that none uses this one. The unlisted contacts that use it follow, in a number of their
 * own: "No replica uses it · 1 unlisted contact".
 */
export function tokenUseText(bastion: Pick<Bastion, 'contacts' | 'tokens'>, token: BastionTokenSummary, now: number, locale: string): string {
  const valid = bastion.tokens.filter((t) => tokenExpiry(t, now) !== 'expired');
  if (valid.length < 2 || !valid.includes(token)) return '';
  const users = tokenReplicas(bastion, token.id, now);
  return [replicaUseText(bastion, token, users, now, locale), unlistedText(users.unlisted.length, locale)].filter((t) => t !== '').join(' · ');
}

function replicaUseText(bastion: Pick<Bastion, 'contacts'>, token: BastionTokenSummary, { using, silent }: TokenReplicas, now: number, locale: string): string {
  const [n, m] = [using.length, silent.length];
  if (m === 0) {
    const unknown = standing(bastion.contacts).some((c) => c.tokenId === null);
    if (n === 0) return unknown || token.lastUsedAt === null ? '' : $localize`:@@bastion.token.use-none:No replica uses it`;
    return n === 1 ? $localize`:@@bastion.token.use-one:Used by 1\u00a0replica` : $localize`:@@bastion.token.use:Used by ${n}:count:\u00a0replicas`;
  }
  const duration = sinceText(silent[0]!.contactAt, now, locale);
  if (n === 0) {
    return m === 1
      ? $localize`:@@bastion.token.use-silent-one:Last used by 1\u00a0replica, without contact for ${duration}:duration:`
      : $localize`:@@bastion.token.use-silent:Last used by ${m}:count:\u00a0replicas, without contact for ${duration}:duration:`;
  }
  return n === 1
    ? $localize`:@@bastion.token.use-one-silent:Used by 1\u00a0replica, ${m}:silent: without contact for ${duration}:duration:`
    : $localize`:@@bastion.token.use-some-silent:Used by ${n}:count:\u00a0replicas, ${m}:silent: without contact for ${duration}:duration:`;
}

/** The most replicas one sentence of the question before **Invalidate** names; the number of the rest follows. */
const TOKEN_NAMES = 3;

/**
 * What the question before **Invalidate** says of the token's replicas, whatever the number of tokens (R-BAS-007): those that still use
 * it, and those without a contact since, with what happens to one that starts again. Each names at most three, the newest contact first.
 */
export function tokenUseLines(bastion: Pick<Bastion, 'contacts'>, token: string, now: number, locale: string): string[] {
  const { using: replicas, silent, unlisted } = tokenReplicas(bastion, token, now);
  const using = [...replicas, ...unlisted];
  const list = (names: readonly string[]): string => {
    const more = names.length - TOKEN_NAMES;
    const shown = more > 0 ? [...names.slice(0, TOKEN_NAMES), $localize`:@@bastion.invalidate-more:${more}:count:\u00a0more`] : names;
    return new Intl.ListFormat(locale, { type: 'conjunction' }).format(shown);
  };
  const out: string[] = [];
  if (using.length > 0) out.push($localize`:@@bastion.invalidate-using:Still used by ${list(using.map((c) => c.replica))}:replicas:.`);
  if (silent.length > 0) {
    const since = silent.map((c) => ({ replica: c.replica, duration: sinceText(c.contactAt, now, locale) }));
    const duration = since[0]!.duration;
    const heard = since.every((s) => s.duration === duration)
      ? $localize`:@@bastion.invalidate-silent:Without contact for ${duration}:duration:: ${list(since.map((s) => s.replica))}:replicas:.`
      : $localize`:@@bastion.invalidate-silent-each:Without contact: ${list(since.map((s) => `${s.replica} (${s.duration})`))}:replicas:.`;
    const consequence =
      silent.length === 1
        ? $localize`:@@bastion.invalidate-restart-one:If it starts again with this token, it cannot reach the main installation until its Secret holds a valid one.`
        : $localize`:@@bastion.invalidate-restart:If one of them starts again with this token, it cannot reach the main installation until its Secret holds a valid one.`;
    out.push(`${heard} ${consequence}`);
  }
  return out;
}
