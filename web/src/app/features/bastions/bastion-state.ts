import { formatNumber } from '@angular/common';
import { Bastion, BastionTokenSummary } from '../../api/bastions-api';
import { formatDuration } from '../../shared/access/duration';
import { inNetworks } from './egress';
import { standing } from './presence';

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
 * of an earlier replica that counted alone is left out: it ended with that replica's memory.
 */
export function reportedBlocks(bastion: Pick<Bastion, 'status'>, now: number): ReportedBlock[] {
  return bastion.status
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
  const newest = newestContact(standing(bastion.contacts)) ?? newestContact(bastion.contacts);
  if (!newest) return { kind: 'waits' };
  return newest.baseUrl ? { kind: 'unlisted', url: newest.baseUrl } : { kind: 'no-url' };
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
 * hours, by host, one whose replicas all said goodbye included; none before the first contact. Neither a registration nor its declaration holds the Bastion's public address: the base
 * URL its replicas report is the one the main installation knows.
 */
export function headHosts(bastion: Pick<Bastion, 'contacts'>, now: number): string[] {
  return deploymentsOf(bastion.contacts)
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
 * What the section **Replicas** says (R-UI-240, Q-UI-1622, Q-UI-1643): `none` before a contact; `silent` when no replica runs, since the
 * newest was heard (a contact or a status report, `heardAt`), a warning only while the registration is not disabled and that is more than
 * five minutes ago (`REPORT_FRESH_MS`), which is exactly when the badge says **Contact lost**; otherwise `current` with the replicas that
 * run, when the newest of them was heard and its version, the versions those replicas run (newest first, each
 * once), the number of deployments they report, the deployments that divide the registration's figures (`sharing`, those whose contact
 * lies within `DEPLOYMENT_WINDOW_MS` and came from a network the registration lists once it lists any, as the main installation counts
 * them, Q-UI-1668, Q-BAS-15531), and the deployments heard within 24 hours but not
 * in the last five minutes beside a current one (`silentDeployments`, each a warning). Of the replicas that run or are silent
 * (`total`) it counts the silent ones of every other deployment with the time the latest of them was heard (`silentReplicas`), and
 * those that apply an older configuration, as the main installation judges it (`behind`). An earlier replica counts for nothing of it.
 * Different base URLs are no warning: they are a pair of deployments.
 */
export type ContactHealth =
  | { readonly kind: 'none' }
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

export function contactHealth(bastion: Pick<Bastion, 'contacts' | 'disabled' | 'egress' | 'status'>, now: number): ContactHealth {
  if (bastion.contacts.length === 0) return { kind: 'none' };
  const heard = heardAt(bastion);
  const latest = (cs: readonly BastionContact[]): string =>
    cs.map(heard).reduce((a, b) => (b.ms > a.ms ? b : a)).at;
  const current = bastion.contacts.filter((c) => c.presence === 'running').sort((a, b) => heard(b).ms - heard(a).ms);
  const newest = newestContact(current);
  if (!newest) {
    const since = latest(bastion.contacts);
    return { kind: 'silent', since, warn: !bastion.disabled && now - Date.parse(since) > REPORT_FRESH_MS };
  }
  const releases = [...new Set(current.map((c) => c.release))];
  const silentDeployments = deployments(bastion)
    .filter((d) => d.host !== '')
    .map((d) => ({ baseUrl: d.baseUrl, host: d.host, since: latest(d.contacts) }))
    .filter((d) => {
      const age = now - Date.parse(d.since);
      return age > REPORT_FRESH_MS && age <= DEPLOYMENT_HEARD_MS;
    });
  // One fact, one warning: the replicas of a deployment named above are not counted again.
  const named = new Set(silentDeployments.map((d) => d.baseUrl));
  const silent = bastion.contacts.filter((c) => c.presence === 'silent' && !named.has(c.baseUrl));
  const live = new Set(current.map((c) => c.baseUrl).filter((u) => u !== '')).size;
  const counted = (c: BastionContact): boolean => bastion.egress.length === 0 || inNetworks(c.clientAddress ?? '', bastion.egress);
  const sharing = new Set(
    current.filter((c) => c.baseUrl !== '' && now - Date.parse(c.contactAt) <= DEPLOYMENT_WINDOW_MS && counted(c)).map((c) => c.baseUrl),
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
    total: standing(bastion.contacts).length,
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
