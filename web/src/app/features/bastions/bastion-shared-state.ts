import { formatNumber } from '@angular/common';
import { Bastion, BastionView } from '../../api/bastions-api';
import { formatCount } from '../limits/figures';
import { hostOf, ReplicaStatus, freshReports, gigabytes, megabytesPerSecond } from './bastion-state';
import { standing } from './presence';

/*
 * Whose each figure of a Bastion's state is (R-UI-240, R-BAS-137, Q-UI-85430): a figure the replicas share is read from the shared state
 * and shown once; one each replica holds alone is never added up where it warns, the card shows the highest of one replica and Replicas
 * shows each.
 */

/** Where a figure of the card stands: at one replica of several, and the deployment's host where the registration has several. */
export interface Place {
  readonly oneReplica: boolean;
  /** Empty where the registration has one deployment, and for a reader who sees no contact. */
  readonly host: string;
}

/** A count of the card. `atLeast` says that the replicas share it and not every one could count it: `value` is then the least it can be. */
export interface PlacedCount extends Place {
  readonly value: number;
  readonly atLeast: boolean;
}

/** The replicas of one base URL that run and reported within the last five minutes: they hold one state, or each its own. */
export interface DeploymentState {
  /** The host, empty where the registration has one deployment or the reader sees no contact. */
  readonly host: string;
  readonly reports: readonly ReplicaStatus[];
  /** Those that count through the Bastion's Valkey, and those that count alone. */
  readonly sharing: readonly ReplicaStatus[];
  readonly alone: readonly ReplicaStatus[];
}

type Reported = Pick<BastionView, 'status' | 'contacts'>;

const countsAlone = (s: ReplicaStatus): boolean => s.sharedState.state !== 'shared';

/** The deployments whose replicas run and reported within the last five minutes, by host. */
export function deploymentStates(bastion: Reported, now: number): DeploymentState[] {
  const urls = new Map((bastion.contacts ?? []).map((c) => [c.replica, c.baseUrl]));
  const groups = new Map<string, ReplicaStatus[]>();
  for (const s of freshReports(bastion, now)) {
    if (s.presence !== 'running') continue;
    const url = urls.get(s.replica) ?? '';
    groups.set(url, [...(groups.get(url) ?? []), s]);
  }
  return [...groups.entries()]
    .map(([url, reports]) => ({
      host: groups.size > 1 && url !== '' ? hostOf(url) : '',
      reports,
      sharing: reports.filter((s) => !countsAlone(s)),
      alone: reports.filter(countsAlone),
    }))
    .sort((a, b) => a.host.localeCompare(b.host));
}

const highest = (values: readonly number[]): number => Math.max(0, ...values);

/**
 * The count of one deployment: the shared one or the highest of a replica that counts alone, whichever is larger. The shared one is never
 * below what a replica without a count knows itself: that one may hold a block the others' number lacks.
 */
function countOf(d: DeploymentState, figure: 'limited' | 'blocked'): PlacedCount {
  const counted = d.sharing.map((s) => s.sharedState[figure]).filter((n): n is number => n !== null);
  const own = highest(d.sharing.filter((s) => s.sharedState[figure] === null).map((s) => s[figure]));
  const atLeast = counted.length === 0 ? d.sharing.length > 0 : own > 0;
  const together = Math.max(highest(counted), own);
  const alone = highest(d.alone.map((s) => s[figure]));
  return alone > together
    ? { value: alone, atLeast, oneReplica: d.reports.length > 1, host: d.host }
    : { value: together, atLeast, oneReplica: d.sharing.length === 0 && d.reports.length > 1, host: d.host };
}

/** The larger of the deployments' counts; one that is a least makes the whole a least. */
export function countNow(states: readonly DeploymentState[], figure: 'limited' | 'blocked'): PlacedCount {
  const counts = states.map((d) => countOf(d, figure));
  const top = counts.reduce((a, b) => (b.value > a.value ? b : a));
  return { ...top, atLeast: counts.some((c) => c.atLeast) };
}

/** The cache the card names: the fullest by its share, a bucket once per deployment, a volume per replica. */
export interface CacheNow extends Place {
  readonly bytes: number;
  readonly capacityBytes: number;
  readonly protectedBytes: number;
}

const fill = (c: CacheNow): number => (c.capacityBytes > 0 ? c.bytes / c.capacityBytes : 0);

export function cacheNow(states: readonly DeploymentState[]): CacheNow {
  const caches = states.flatMap((d): CacheNow[] => {
    const bucket = d.reports.filter((s) => s.cache.shared).map((s) => s.cache);
    const own = d.reports.filter((s) => !s.cache.shared).map((s) => ({ ...s.cache, oneReplica: d.reports.length > 1, host: d.host }));
    if (bucket.length === 0) return own;
    const max = (f: (c: ReplicaStatus['cache']) => number): number => highest(bucket.map(f));
    return [
      { bytes: max((c) => c.bytes), capacityBytes: max((c) => c.capacityBytes), protectedBytes: max((c) => c.protectedBytes), oneReplica: false, host: d.host },
      ...own,
    ];
  });
  return caches.reduce((a, b) => (fill(b) > fill(a) || (fill(b) === fill(a) && b.bytes > a.bytes) ? b : a));
}

/** What is read from the main installation and the object store now, against what it is held to. */
export interface RateNow extends Place {
  readonly bytesPerSecond: number;
  /** The share of the registration's maximum; null for unlimited. */
  readonly shareBytesPerSecond: number | null;
}

/** What a replica reads now, every class together. */
export function rateOf(s: ReplicaStatus): number {
  const by = s.throughput.bytesPerSecondByClass;
  return by.anonymous + by.signedIn + by.catalogue;
}

/**
 * The rate closest to its share (R-BAS-097): the replicas that share the state read against one share together, one that counts alone
 * against its own. `maximum` is the registration's, for a replica that reports no share yet; null compares the rates alone.
 */
export function rateNow(states: readonly DeploymentState[], maximum: number | null): RateNow {
  const share = (s: readonly ReplicaStatus[]): number | null => (maximum === null ? null : highest(s.map((r) => r.throughput.shareBytesPerSecond ?? maximum)));
  const rates = states.flatMap((d): RateNow[] => [
    ...(d.sharing.length > 0
      ? [{ bytesPerSecond: d.sharing.reduce((t, s) => t + rateOf(s), 0), shareBytesPerSecond: share(d.sharing), oneReplica: false, host: d.host }]
      : []),
    ...d.alone.map((s) => ({ bytesPerSecond: rateOf(s), shareBytesPerSecond: share([s]), oneReplica: d.reports.length > 1, host: d.host })),
  ]);
  const used = (r: RateNow): number => (r.shareBytesPerSecond ? r.bytesPerSecond / r.shareBytesPerSecond : r.bytesPerSecond);
  return rates.reduce((a, b) => (used(b) > used(a) ? b : a));
}

/** The state of a Bastion now, from its running replicas' reports of the last five minutes (R-UI-240, R-LIM-045). */
export interface BastionState {
  readonly deployments: readonly DeploymentState[];
  readonly cache: CacheNow;
  /** Hits against hits and misses of every replica; null before the first request. */
  readonly hitRatio: number | null;
  readonly rate: RateNow;
  readonly limited: PlacedCount;
  readonly blocked: PlacedCount;
}

/** Null where no running replica reported in the last five minutes. */
export function bastionState(bastion: Reported & Pick<BastionView, 'limits'>, now: number): BastionState | null {
  const deployments = deploymentStates(bastion, now);
  if (deployments.length === 0) return null;
  const caches = deployments.flatMap((d) => d.reports.map((s) => s.cache));
  const hits = caches.reduce((t, c) => t + c.hits, 0);
  const asked = hits + caches.reduce((t, c) => t + c.misses, 0);
  return {
    deployments,
    cache: cacheNow(deployments),
    hitRatio: asked > 0 ? hits / asked : null,
    rate: rateNow(deployments, bastion.limits.throughput.bytesPerSecond),
    limited: countNow(deployments, 'limited'),
    blocked: countNow(deployments, 'blocked'),
  };
}

/** One sentence that says whose the state is; `warn` where a replica cannot use the Bastion's Valkey. */
export interface StateLine {
  readonly kind: 'one' | 'shared' | 'separate' | 'mixed' | 'pair' | 'unavailable' | 'refused';
  readonly text: string;
  readonly warn: boolean;
}

/** Whose the limits, the blocks and the cache of one deployment are. */
function lineOf(d: DeploymentState): StateLine {
  const n = d.reports.length;
  const lost = d.reports.filter((s) => s.sharedState.state === 'unavailable').length;
  if (d.reports.some((s) => s.sharedState.state === 'refused')) {
    return { kind: 'refused', warn: true, text: $localize`:@@bastion.replicas.valkey-refused:The configured Valkey is the main installation's; this Bastion does not use it.` };
  }
  if (lost > 0) return { kind: 'unavailable', warn: true, text: unreachable(lost, n) };
  if (n === 1) return { kind: 'one', warn: false, text: $localize`:@@bastion.now.one:One replica holds this state.` };
  const bucket = d.reports.every((s) => s.cache.shared);
  if (d.alone.length === 0) {
    return {
      kind: 'shared',
      warn: false,
      text: bucket
        ? $localize`:@@bastion.now.shared-bucket:Shared by ${n}:count:\u00a0replicas: limits, blocks and cache.`
        : $localize`:@@bastion.now.shared-volume:Limits and blocks are shared by ${n}:count:\u00a0replicas; each has its own cache.`,
    };
  }
  if (d.sharing.length > 0) {
    // A rollout to or from a Valkey: nothing is wrong, and neither sentence of the whole deployment would be true.
    const alone = d.alone.length;
    return {
      kind: 'mixed',
      warn: false,
      text:
        alone === 1
          ? $localize`:@@bastion.now.mixed-one:1 of ${n}:count:\u00a0replicas has no Valkey and counts alone.`
          : $localize`:@@bastion.now.mixed:${alone}:alone: of ${n}:count:\u00a0replicas have no Valkey and count alone.`,
    };
  }
  return {
    kind: 'separate',
    warn: false,
    text: bucket
      ? $localize`:@@bastion.now.separate-bucket:Each of ${n}:count:\u00a0replicas has its own limits and blocks; the cache is shared. Shown: the highest of one replica.`
      : $localize`:@@bastion.now.separate-volume:Each of ${n}:count:\u00a0replicas has its own limits, blocks and cache. Shown: the highest of one replica.`,
  };
}

function unreachable(lost: number, n: number): string {
  if (n === 1) return $localize`:@@bastion.now.unreachable-single:The replica does not reach Valkey and counts alone.`;
  if (lost === n) return $localize`:@@bastion.now.unreachable-all:No replica reaches Valkey: each counts alone.`;
  return lost === 1
    ? $localize`:@@bastion.now.unreachable-one:1 of ${n}:count:\u00a0replicas cannot reach Valkey and counts alone.`
    : $localize`:@@bastion.now.unreachable:${lost}:lost: of ${n}:count:\u00a0replicas cannot reach Valkey and count alone.`;
}

/** The lines of the row **Now** (Q-UI-85430): one for one deployment; for several, that each has its own state and then one per host. */
export function stateLines(states: readonly DeploymentState[]): StateLine[] {
  const lines = states.map(lineOf);
  if (states.length < 2) return lines;
  return [
    { kind: 'pair', warn: false, text: $localize`:@@bastion.now.deployments:${states.length}:count:\u00a0deployments, each with its own state.` },
    ...lines.map((l, i) => ({ ...l, text: atHost(states[i]!.host, l.text) })),
  ];
}

/** "pkgs-eu.example.com: …"; the sentence alone where the host is not known. */
export function atHost(host: string, text: string): string {
  return host === '' ? text : `${host}: ${text}`;
}

/** The figure with where it stands: "3 callers limited at one replica", "… at pkgs-eu.example.com". */
function placed(figure: string, p: Place): string {
  if (p.oneReplica && p.host) return $localize`:@@bastion.now.at-replica-of:${figure}:figure: at one replica of ${p.host}:host:`;
  if (p.oneReplica) return $localize`:@@bastion.now.at-replica:${figure}:figure: at one replica`;
  return p.host ? $localize`:@@bastion.now.at-host:${figure}:figure: at ${p.host}:host:` : figure;
}

/** A count in words: with its place where it is above 0, "at least 3 …" where nobody could count it, and never a 0 nobody counted. */
function countText(c: PlacedCount, text: (n: number) => string, unknown: string): string {
  if (c.value === 0) return c.atLeast ? unknown : text(0);
  const figure = text(c.value);
  return placed(c.atLeast ? $localize`:@@bastion.now.at-least:at least ${figure}:figure:` : figure, c);
}

/** "4 callers limited", "1 caller limited": the row says **Now**. */
export function limitedText(c: PlacedCount, locale: string): string {
  return countText(c, (n) => limitedCount(n, locale), $localize`:@@bastion.now.limited-unknown:callers limited: not known`);
}

export function limitedCount(n: number, locale: string): string {
  return n === 1
    ? $localize`:@@bastion.state.limited-one:1\u00a0caller limited`
    : $localize`:@@bastion.state.limited:${formatCount(n, locale)}:count:\u00a0callers limited`;
}

/** "1 address blocked", "at least 3 addresses blocked". */
export function blockedText(c: PlacedCount, locale: string): string {
  return countText(c, (n) => blockedCount(n, locale), $localize`:@@bastion.now.blocked-unknown:addresses blocked: not known`);
}

export function blockedCount(n: number, locale: string): string {
  return n === 1
    ? $localize`:@@bastion.state.blocked-one:1\u00a0address blocked`
    : $localize`:@@bastion.state.blocked:${formatCount(n, locale)}:count:\u00a0addresses blocked`;
}

/** "Cache 7.1 of 7.5 GB". */
export function cacheText(c: Pick<CacheNow, 'bytes' | 'capacityBytes'>, locale: string): string {
  const used = formatNumber(c.bytes / 1e9, locale, '1.1-1');
  return $localize`:@@bastion.state.cache:Cache ${used}:used: of ${gigabytes(c.capacityBytes, locale)}:capacity:`;
}

/** "18 of 100 MB/s"; the rate alone where it is not limited. */
export function rateText(r: Pick<RateNow, 'bytesPerSecond' | 'shareBytesPerSecond'>, locale: string): string {
  if (r.shareBytesPerSecond === null) return megabytesPerSecond(r.bytesPerSecond, locale);
  const rate = formatNumber(r.bytesPerSecond / 1e6, locale, '1.0-0');
  return $localize`:@@bastion.state.meter-text:${rate}:rate: of ${megabytesPerSecond(r.shareBytesPerSecond, locale)}:cap:`;
}

/** The words beside the meter: "18 of 100 MB/s at the busiest replica". */
export function meterText(r: RateNow, locale: string): string {
  const figure = rateText(r, locale);
  if (r.oneReplica && r.host) return $localize`:@@bastion.now.busiest-of:${figure}:figure: at the busiest replica of ${r.host}:host:`;
  return r.oneReplica ? $localize`:@@bastion.now.busiest:${figure}:figure: at the busiest replica` : placed(figure, r);
}

/**
 * The parts of the row **Now**, each a phrase of its own (R-UI-240). The read rate stands only where `withRead` says so: where a maximum
 * throughput is set, the meter under its field says the rate already.
 */
export function stateParts(s: BastionState, locale: string, withRead = true): string[] {
  const parts = [placed(cacheText(s.cache, locale), s.cache)];
  if (s.hitRatio !== null) {
    parts.push($localize`:@@bastion.state.hits:${formatNumber(s.hitRatio * 100, locale, '1.0-0')}:percent:\u00a0% hits`);
  }
  parts.push($localize`:@@bastion.state.protected:${gigabytes(s.cache.protectedBytes, locale)}:bytes: protected`);
  if (withRead) {
    parts.push(placed($localize`:@@bastion.state.read:${megabytesPerSecond(s.rate.bytesPerSecond, locale)}:rate: from the main installation`, s.rate));
  }
  return parts;
}

/** What the help sign of **Now** says of the state in force: how the replicas count, and why a count is not known. */
export function stateHelp(s: BastionState | null): string {
  const base = $localize`:@@bastion.help.now:What the Bastion's running replicas reported in the last 5\u00a0minutes.`;
  if (!s) return base;
  const lines = stateLines(s.deployments);
  const has = (k: StateLine['kind']): boolean => lines.some((l) => l.kind === k);
  const alone = s.deployments.flatMap((d) => d.alone);
  const replicas = highest(alone.map((r) => r.sharedState.replicas));
  if (has('refused')) return $localize`:@@bastion.replicas.refused-help:A Bastion never uses the main installation's Valkey: give it a Valkey of its own. Until then each replica counts alone.`;
  if (has('unavailable')) return $localize`:@@bastion.replicas.unavailable-help:While the Bastion's Valkey cannot be reached, each replica counts alone at its share of each figure.`;
  if (s.limited.atLeast || s.blocked.atLeast) {
    return $localize`:@@bastion.now.unknown-help:The replicas share this state through Valkey, but not every replica could count it: its user may not use the commands, or Valkey did not answer. The limits and blocks hold.`;
  }
  if (alone.length === 0) return $localize`:@@bastion.replicas.shared-help:The replicas count every limit and block together, through the Bastion's own Valkey.`;
  if (replicas === 1) return $localize`:@@bastion.replicas.per-replica-help-one:Without Valkey the one replica counts alone, at the whole of each figure.`;
  return $localize`:@@bastion.replicas.per-replica-help:Without Valkey each replica counts alone: each figure divided by ${replicas}:count:\u00a0replicas, and a block holds only on the replica that set it. A Valkey of the Bastion's own shares them.`;
}

/** What a replica that counts alone holds itself (R-UI-240), as its row of **Replicas** shows it. */
export interface ReplicaFigures {
  readonly limited: string;
  readonly blocked: string;
  readonly rate: Pick<RateNow, 'bytesPerSecond' | 'shareBytesPerSecond'>;
  /** It counts alone beside replicas that share. */
  readonly alone: boolean;
}

/** What a replica holds alone, by its name; nothing for the one replica of a deployment, whose figures **Now** shows. */
export function ownFigures(states: readonly DeploymentState[], maximum: number | null, locale: string): Map<string, { readonly state: ReplicaFigures | null; readonly cache: string | null }> {
  const out = new Map<string, { state: ReplicaFigures | null; cache: string | null }>();
  for (const d of states) {
    if (d.reports.length < 2) continue;
    for (const s of d.reports) {
      const state = countsAlone(s)
        ? {
            limited: limitedCount(s.limited, locale),
            blocked: blockedCount(s.blocked, locale),
            rate: { bytesPerSecond: rateOf(s), shareBytesPerSecond: maximum === null ? null : (s.throughput.shareBytesPerSecond ?? maximum) },
            alone: d.sharing.length > 0,
          }
        : null;
      out.set(s.replica, { state, cache: s.cache.shared ? null : cacheText(s.cache, locale) });
    }
  }
  return out;
}

/**
 * The line of a deployment that runs fewer replicas than it should (R-BAS-133, `belowMinimum`), which the main installation decides: "1 of
 * 2 replicas runs." where the number is fixed, never as a total where the deployment is scaled. The host stands before it where the
 * registration has several deployments.
 */
export function belowMinimumText(e: BastionView['belowMinimum'][number], severalDeployments: boolean, locale: string): string {
  const [running, minimum] = [formatCount(e.running, locale), formatCount(e.minimum, locale)];
  const one = e.running === 1;
  const text = e.fixed
    ? one
      ? $localize`:@@bastion.below.fixed-one:1 of ${minimum}:minimum:\u00a0replicas runs.`
      : $localize`:@@bastion.below.fixed:${running}:running: of ${minimum}:minimum:\u00a0replicas run.`
    : one
      ? $localize`:@@bastion.below.scaled-one:1\u00a0replica runs, at least ${minimum}:minimum: should.`
      : $localize`:@@bastion.below.scaled:${running}:running:\u00a0replicas run, at least ${minimum}:minimum: should.`;
  return atHost(severalDeployments && e.baseUrl ? hostOf(e.baseUrl) : '', text);
}

/** Whether the registration has several deployments, whose lines begin with the host. */
function severalDeployments(bastion: Reported): boolean {
  return new Set(standing(bastion.contacts ?? []).map((c) => c.baseUrl)).size > 1;
}

/**
 * The line of a deployment whose replicas count alone and are more than the number they divide the limits by (R-BAS-137, `overNumber`),
 * which the main installation decides; '' for none.
 */
export function overNumberLine(bastion: Pick<Bastion, 'overNumber'> & Reported, locale: string): string {
  const e = bastion.overNumber;
  if (!e) return '';
  const [running, divisor] = [formatCount(e.running, locale), formatCount(e.dividedBy, locale)];
  const text = $localize`:@@bastion.over:${running}:running:\u00a0replicas run, the limits are divided by ${divisor}:divisor:: together they admit more than set.`;
  return atHost(severalDeployments(bastion) && e.baseUrl ? hostOf(e.baseUrl) : '', text);
}

/** The lines of `belowMinimum`, one per deployment. */
export function belowMinimumLines(bastion: Pick<Bastion, 'belowMinimum'> & Reported, locale: string): string[] {
  const several = severalDeployments(bastion) || bastion.belowMinimum.length > 1;
  return bastion.belowMinimum.map((e) => belowMinimumText(e, several, locale));
}

/** How many blocks a replica names at most in its report (R-LIM-045). */
const NAMED_BLOCKS = 100;

/**
 * How many blocks hold that no replica names (R-UI-241): the addresses the replicas of a deployment count together through Valkey, less
 * those listed. `gone` says that the replicas that set them no longer run, which is so while no replica names as many as it can.
 */
export function unnamedBlocks(bastion: Reported, now: number): { readonly count: number; readonly gone: boolean } {
  const states = deploymentStates(bastion, now);
  const urls = new Map((bastion.contacts ?? []).map((c) => [c.replica, c.baseUrl]));
  let count = 0;
  let gone = true;
  for (const d of states) {
    const shared = d.sharing.map((s) => s.sharedState.blocked).filter((n): n is number => n !== null);
    if (shared.length === 0) continue;
    const url = urls.get(d.reports[0]!.replica);
    const named = bastion.status.filter((s) => s.sharedState.state === 'shared' && (states.length === 1 || urls.get(s.replica) === url));
    const listed = new Set(named.flatMap((s) => s.blocks.filter((b) => Date.parse(b.until) > now).map((b) => b.address)));
    count += Math.max(0, highest(shared) - listed.size);
    if (named.some((s) => s.blocks.length >= NAMED_BLOCKS)) gone = false;
  }
  return { count, gone };
}
