import { FormatDescriptor, RegistryPresetChoice, UpstreamPreset } from '../../api/repositories-api';
import { JsonObject } from '../../shared/merge-patch';
import { SettingSchema, pruneDefaults, withPresetDefaults } from './settings-schema';

/*
 * The upstream of a remote repository as the forms hold it and write it (R-UI-021, R-UI-082, R-REPO-024, R-REPO-033): the form
 * state, the defaults a format proposes, and the members of `remote` a create, an edit and Test connection send.
 */

export type UpstreamAuthMode = 'none' | 'basic' | 'bearer';

/** One entry of `remote.extraHosts` (R-REPO-024): a host pattern and whether the repository's credential is sent to it. */
export interface UpstreamHost {
  readonly pattern: string;
  readonly sendCredentials: boolean;
}

/**
 * How the form writes the `remote` member (R-UI-021): `sparse` for a create (only what differs from the defaults, and nothing
 * in mode `pullThrough`), `structural` for the edit form (the mode and the mirror object are always present, so a merge patch
 * never replaces the whole `remote` section and members at their defaults are cleared with `null`).
 */
export type RemoteWrite = 'sparse' | 'structural';

/**
 * The upstream settings of a remote repository, in the shape the form controls hold them (R-UI-021,
 * R-REPO-024, R-REPO-033). The password is write-only: a document never returns it, so `password` holds
 * only what the user typed in this session and `passwordStored` only that the document holds one.
 */
export interface UpstreamForm {
  /** The upstream URL; empty means the format's default preset. */
  readonly url: string;
  /**
   * The further hosts (`remote.extraHosts`) once edited; null follows the URL: the hosts of the preset whose URL it is, none for
   * any other (R-REPO-062, R-UI-082). A stored repository's list is its own and is never null.
   */
  readonly extraHosts: readonly UpstreamHost[] | null;
  readonly authMode: UpstreamAuthMode;
  readonly username: string;
  /** What the user typed; sent as `{"value": ...}` and never read back (R-REPO-033). */
  readonly password: string;
  /** The document holds a sealed value (`{"set": true}`) or a reference. */
  readonly passwordStored: 'none' | 'sealed' | 'reference';
  /** The URL the stored document holds; empty for a new repository. A sealed password is kept only while the URL is this one (Q-REPO-503). */
  readonly storedUrl: string;
  /** Remove the stored password (`"password": null`). */
  readonly clearPassword: boolean;
  /** `remote.cache.metadataTtlSeconds`; `null` follows the format's default. A text that is no number stays text for the server to reject. */
  readonly metadataTtl: number | string | null;
  readonly notFoundTtl: number | string | null;
  /**
   * `remote.cache.unusedRetentionHours` in days (storage.md R-STOR-045): null keeps all cached content, the default; a number removes a
   * cached file or document no client used for so many days. A text that is no number stays text for the server to reject.
   */
  readonly unusedRetentionDays: number | string | null;
  /** `remote.availability.mode: offline` (INV-11, R-REPO-030). */
  readonly offline: boolean;
  /** `remote.downloadOnProbe`: a request for one version without its content starts the download in the background (R-REPO-065). */
  readonly downloadOnProbe: boolean;
  /**
   * `remote.limits.maxArtifactBytes` (R-REPO-040, Q-UI-1950): null follows the format's default, which stands in the
   * field; '' is the installation's limit. A text that is no number stays text for the server to reject.
   */
  readonly maxArtifactBytes: number | string | null;
  /**
   * `remote.limits.maxUpstreamRequestsPerMinute` (R-REPO-3270): null follows the preset on the URL's host, whose pace stands in the
   * field; '' is no limit. A text that is no number stays text for the server to reject.
   */
  readonly requestsPerMinute: number | string | null;
  /**
   * `remote.privateAddresses` (formats/generic.md R-GENERIC-033): whether a remote of a format without package names may connect to
   * the private ranges, `false` by default; null for every other format, which has no such member.
   */
  readonly privateAddresses: boolean | null;
  /**
   * `remote.outboundProxy` (R-REPO-037): `default`, the installation default of remote repositories; `direct`, no proxy; `named`, the
   * administrator's proxy `proxyName`. Only a holder of `repositories:write-config` chooses anything but the default (Q-REPO-128).
   */
  readonly proxyMode: UpstreamProxyMode;
  readonly proxyName: string;
  /**
   * `remote.clientCertificate` (R-REPO-034): the name of an administrator's client certificate, '' for none. Only a holder of
   * `repositories:write-config` chooses another than the stored one (Q-REPO-586).
   */
  readonly clientCertificate: string;
  /** `remote.headers` (R-REPO-036), in their order. */
  readonly headers: readonly UpstreamHeader[];
  /**
   * `remote.sources` (formats/terraform.md R-TF-017, Q-TF-105 to Q-TF-107): the access to the sources the upstream's documents name on
   * other hosts, for a format with `sourceAccess`; null for every other format, which has no such member.
   */
  readonly sources: UpstreamSources | null;
}

/**
 * `remote.sources` as the form holds it. Each key is write-only, as the password is: the typed text is sent as `{"value": ...}`, a
 * stored one is kept with `{"set": true}` while nothing is typed, and removed with `null` on request.
 */
export interface UpstreamSources {
  readonly sshKey: SourceSecret;
  /** `ssh.knownHosts`: the host keys Quader pins, in the form of OpenSSH's known_hosts. */
  readonly knownHosts: string;
  /** `ssh.allowedRepositories`, `s3.allowedBuckets`, `gcs.allowedBuckets`: what each key may read, one entry per line; '' for no limit. */
  readonly sshRepositories: string;
  readonly s3AccessKeyId: string;
  readonly s3Secret: SourceSecret;
  readonly s3Buckets: string;
  readonly gcsKey: SourceSecret;
  readonly gcsBuckets: string;
}

/** A secret of `remote.sources`: what was typed, whether the document holds one, and whether to remove it. */
export interface SourceSecret {
  readonly typed: string;
  readonly stored: boolean;
  readonly clear: boolean;
}

const NO_SECRET: SourceSecret = { typed: '', stored: false, clear: false };

export const EMPTY_SOURCES: UpstreamSources = {
  sshKey: NO_SECRET,
  knownHosts: '',
  sshRepositories: '',
  s3AccessKeyId: '',
  s3Secret: NO_SECRET,
  s3Buckets: '',
  gcsKey: NO_SECRET,
  gcsBuckets: '',
};

/** The form of a stored `remote.sources`: a secret is `{"set": true}` or null. */
export function sourcesFormOf(v: unknown): UpstreamSources | null {
  if (typeof v !== 'object' || v === null) return null;
  const s = v as {
    ssh?: { privateKey?: unknown; knownHosts?: string; allowedRepositories?: readonly string[] };
    s3?: { accessKeyId?: string; secretAccessKey?: unknown; allowedBuckets?: readonly string[] };
    gcs?: { serviceAccountKey?: unknown; allowedBuckets?: readonly string[] };
  };
  const secret = (x: unknown): SourceSecret => ({ ...NO_SECRET, stored: typeof x === 'object' && x !== null });
  return {
    sshKey: secret(s.ssh?.privateKey),
    knownHosts: s.ssh?.knownHosts ?? '',
    sshRepositories: (s.ssh?.allowedRepositories ?? []).join('\n'),
    s3AccessKeyId: s.s3?.accessKeyId ?? '',
    s3Secret: secret(s.s3?.secretAccessKey),
    s3Buckets: (s.s3?.allowedBuckets ?? []).join('\n'),
    gcsKey: secret(s.gcs?.serviceAccountKey),
    gcsBuckets: (s.gcs?.allowedBuckets ?? []).join('\n'),
  };
}

function secretJson(s: SourceSecret): JsonObject | null {
  if (s.typed.trim() !== '') return { value: s.typed };
  return s.stored && !s.clear ? { set: true } : null;
}

/** The entries of an allow-list: its lines that are not empty. */
function entries(text: string): string[] {
  return text
    .split('\n')
    .map((l) => l.trim())
    .filter((l) => l !== '');
}

/**
 * The member `remote.sources` the form writes (R-UI-021): on a create only when something is set, on the settings page always and whole,
 * so that its merge patch names every member and removes a key with `null`.
 */
export function sourcesJson(s: UpstreamSources, write: RemoteWrite): JsonObject | null {
  const out: JsonObject = {
    ssh: { privateKey: secretJson(s.sshKey), knownHosts: s.knownHosts.trim(), allowedRepositories: entries(s.sshRepositories) },
    s3: { accessKeyId: s.s3AccessKeyId.trim(), secretAccessKey: secretJson(s.s3Secret), allowedBuckets: entries(s.s3Buckets) },
    gcs: { serviceAccountKey: secretJson(s.gcsKey), allowedBuckets: entries(s.gcsBuckets) },
  };
  const texts = [s.sshKey.typed, s.knownHosts, s.sshRepositories, s.s3AccessKeyId, s.s3Secret.typed, s.s3Buckets, s.gcsKey.typed, s.gcsBuckets];
  const empty = texts.every((t) => t.trim() === '');
  return write === 'structural' || !empty ? out : null;
}

/**
 * One entry of `remote.headers` (R-REPO-036): a header sent with every request where the credential goes. A sensitive value is
 * write-only: `value` holds only what the user typed in this session and `stored` that the document holds a sealed value or a reference,
 * which a save keeps with `{"set": true}` while nothing is typed.
 */
export interface UpstreamHeader {
  readonly name: string;
  readonly value: string;
  readonly sensitive: boolean;
  readonly stored: boolean;
}

/** The modes of `remote.outboundProxy.mode`. */
export type UpstreamProxyMode = 'default' | 'direct' | 'named';

export const EMPTY_UPSTREAM: UpstreamForm = {
  url: '',
  extraHosts: null,
  authMode: 'none',
  username: '',
  password: '',
  passwordStored: 'none',
  storedUrl: '',
  clearPassword: false,
  metadataTtl: null,
  notFoundTtl: null,
  unusedRetentionDays: null,
  offline: false,
  downloadOnProbe: true,
  maxArtifactBytes: null,
  requestsPerMinute: null,
  privateAddresses: null,
  proxyMode: 'default',
  proxyName: '',
  clientCertificate: '',
  headers: [],
  sources: null,
};

/**
 * A format without package names (`packageNames` of its descriptor, repositories-and-proxy.md Q-REPO-545, api-and-ui.md Q-UI-2015; the
 * generic format): its remote's delivery rules are path sections, its upstream test may name a file, its tab Downloads holds the queue
 * alone (Q-UI-2021), it examines no request and reaches the private ranges only with an administrator's flag.
 */
export function withoutPackageNames(format: Pick<FormatDescriptor, 'packageNames'> | null | undefined): boolean {
  return format?.packageNames === false;
}

/** The words of what a connection test offers to try below the address (Q-UI-2009, Q-RPM-27630, Q-DEB-76160), and its field's width. */
export interface TriedWords {
  readonly hint: string;
  readonly label: string;
  readonly example: string;
  readonly action: string;
  readonly width: 'field-w-name' | 'field-w-version';
}

/**
 * What a person names below the address, by the place holder of the format's `folderProbe`: a suite (Debian), a folder that holds the
 * format's probe resource (RPM), or, without one, a file.
 */
export function triedWords(format: Pick<FormatDescriptor, 'folderProbe'>): TriedWords {
  if (format.folderProbe?.includes('<suite>')) {
    return {
      hint: $localize`:@@upstream.test.try-suite-hint:Name a suite of the archive to test its release. With upstream keys entered, the test checks its signature too.`,
      label: $localize`:@@upstream.test.suite:Suite`,
      example: 'bookworm',
      action: $localize`:@@upstream.test.try-suite:Try a suite`,
      width: 'field-w-version',
    };
  }
  if (format.folderProbe) {
    return {
      hint: $localize`:@@upstream.test.try-folder-hint:Name a folder below the address that holds repodata/ to test it there; the address stays as it is.`,
      label: $localize`:@@upstream.test.folder:Folder below the address`,
      example: '10/BaseOS/x86_64/os',
      action: $localize`:@@upstream.test.try-folder:Try a folder`,
      width: 'field-w-name',
    };
  }
  return {
    hint: $localize`:@@upstream.test.try-file-hint:Many file servers refuse the address of a folder. Name a file below it to test that file instead.`,
    label: $localize`:@@upstream.test.file:File below the address`,
    example: 'v1.2/tool.tar.gz',
    action: $localize`:@@upstream.test.try-file:Try a file`,
    width: 'field-w-name',
  };
}

/**
 * The file a test asks for what a person named: the file itself, or `folderProbe` with the folder or the suite named in place of its
 * place holder (Q-RPM-27630, Q-DEB-76160). A whole path of that file, or its start, stands for the same.
 */
export function probePathOf(path: string, folderProbe: string | null): string {
  const named = path.replace(/^\/+|(?<!\/)\/+$/g, '');
  const [before, after] = folderProbe?.split(/<[a-z]+>/) ?? [];
  if (before === undefined || after === undefined) return named;
  const rest = `/${named}`.endsWith(after) ? `/${named}`.slice(1, -after.length) : named;
  const value = rest.startsWith(before) ? rest.slice(before.length) : rest;
  return value === '' ? `${before}${after}`.replace(/^\/|(?<=\/)\//g, '') : `${before}${value}${after}`;
}

/** What a format proposes for its remote repositories (`FormatDescriptor`): the values a form leaves unwritten. */
export interface UpstreamDefaults {
  readonly url: string | null;
  readonly metadataTtlSeconds: number | null;
  readonly notFoundTtlSeconds: number | null;
  /**
   * The artifact limit a create stores when the form names none: the format's own (`defaultMaxArtifactBytes`, Q-HF-11); null for the
   * installation's limit, which the web does not know.
   */
  readonly maxArtifactBytes: number | null;
  /** The format's presets, whose hosts a create of a preset's URL stores without being told (R-REPO-062). */
  readonly presets: readonly UpstreamPreset[];
  /**
   * The installation's registry presets of the format (R-REPO-076): their hosts follow their URL in the form as a well-known preset's
   * do, but the server stores none of them without being told, so a create names them (Q-REPO-418).
   */
  readonly own: readonly RegistryPresetChoice[];
}

/** The format's default upstream preset (R-REPO-062), or null for a format without presets. */
export function defaultPreset(format: FormatDescriptor | null | undefined): UpstreamPreset | null {
  return format?.upstreamPresets.find((p) => p.default) ?? null;
}

/**
 * The defaults of a format's remote: the default preset's URL and the format's cache periods. `remote` is the `remote` member
 * of `getRepositoryDefaults` (R-REPO-063) when the form has it: the server's resolved periods win over the descriptor's.
 */
export function upstreamDefaultsOf(
  format: FormatDescriptor | null | undefined,
  remote?: Readonly<Record<string, unknown>> | null,
  own: readonly RegistryPresetChoice[] = [],
): UpstreamDefaults {
  const cache = (remote?.['cache'] ?? null) as { metadataTtlSeconds?: number; notFoundTtlSeconds?: number } | null;
  const limits = (remote?.['limits'] ?? null) as { maxArtifactBytes?: number | null } | null;
  return {
    url: defaultPreset(format)?.url ?? null,
    metadataTtlSeconds: cache?.metadataTtlSeconds ?? format?.defaultMetadataTtlSeconds ?? null,
    notFoundTtlSeconds: cache?.notFoundTtlSeconds ?? format?.defaultNotFoundTtlSeconds ?? null,
    maxArtifactBytes: limits?.maxArtifactBytes ?? format?.defaultMaxArtifactBytes ?? null,
    presets: format?.upstreamPresets ?? [],
    own,
  };
}

/** A preset of either kind: an address and the hosts that come with it. */
interface PresetAddress {
  readonly url: string;
  readonly extraHosts: readonly { readonly pattern: string; readonly sendCredentials: boolean }[];
}

/** The preset whose URL is url, compared as the server stores URLs; null for any other URL (R-REPO-062). */
export function presetOf<P extends PresetAddress>(presets: readonly P[], url: string | null): P | null {
  if (url === null || url.trim() === '') return null;
  const n = normalizedUrl(url.trim());
  return presets.find((p) => normalizedUrl(p.url) === n) ?? null;
}

/**
 * The well-known preset of url that carries members of the format's settings member, which the server stores with a create that omits
 * them (R-REPO-062, Q-REPO-379): Go's module mirror its checksum database. Their values are read on their own
 * (`RepositoriesApi.presetSettings`). Null for any other URL and for a preset without any; an installation's preset carries none.
 */
export function presetWithSettings(defaults: UpstreamDefaults, url: string | null): string | null {
  const preset = presetOf(defaults.presets, url);
  return preset?.settingNames?.length ? preset.id : null;
}

/**
 * The members of the format's settings member that are in effect at the well-known preset of url while a remote sets none, and that
 * nothing stores (formats/alpine.md Q-APK-108070): the directories of OpenWrt's feeds. Null for any other URL.
 */
export function presetDefaultsOf(defaults: UpstreamDefaults, url: string | null): JsonObject | null {
  return (presetOf(defaults.presets, url)?.settingDefaults as JsonObject | undefined) ?? null;
}

/** The pace the server stores for url when a request names none: that of the format's preset on its host, else none (R-REPO-3270). */
export function presetPace(presets: readonly UpstreamPreset[], url: string | null): number | null {
  const host = (u: string): string | null => {
    try {
      return new URL(u).hostname;
    } catch {
      return null; // not a URL yet
    }
  };
  const of = url === null ? null : host(url.trim());
  return of === null ? null : (presets.find((p) => host(p.url) === of)?.maxUpstreamRequestsPerMinute ?? null);
}

function hostsOf(preset: PresetAddress | null): readonly UpstreamHost[] {
  return (preset?.extraHosts ?? []).map((h) => ({ pattern: h.pattern, sendCredentials: h.sendCredentials }));
}

/** The hosts the server stores for url when a create names no extraHosts: its well-known preset's, else none (Q-REPO-322). */
export function storedHostsOfUrl(defaults: UpstreamDefaults, url: string | null): readonly UpstreamHost[] {
  return hostsOf(presetOf(defaults.presets, url));
}

/**
 * The hosts that follow url in the form until they are edited (R-UI-082): a well-known preset's, else an installation preset's
 * (R-REPO-076), else none.
 */
export function hostsOfUrl(defaults: UpstreamDefaults, url: string | null): readonly UpstreamHost[] {
  return hostsOf(presetOf(defaults.presets, url) ?? presetOf(defaults.own, url));
}

/** The further hosts the form shows and a test or an edit sends: the edited list, else the hosts that follow the URL. */
export function shownHosts(form: UpstreamForm, defaults: UpstreamDefaults): readonly UpstreamHost[] {
  return form.extraHosts ?? hostsOfUrl(defaults, effectiveUrl(form, defaults));
}

/** The hosts that receive the credential: the upstream's host and every further host with sendCredentials (R-REPO-033). */
export function credentialHosts(form: UpstreamForm, defaults: UpstreamDefaults): readonly string[] {
  const out: string[] = [];
  const url = effectiveUrl(form, defaults);
  if (url) {
    try {
      out.push(new URL(url).hostname);
    } catch {
      // not a URL yet: the server names the problem
    }
  }
  for (const h of shownHosts(form, defaults)) {
    if (h.sendCredentials && h.pattern.trim() !== '' && !out.includes(h.pattern.trim())) out.push(h.pattern.trim());
  }
  return out;
}

function sameHosts(a: readonly UpstreamHost[], b: readonly UpstreamHost[]): boolean {
  return (
    a.length === b.length &&
    a.every((h, i) => h.pattern.trim().toLowerCase() === b[i]!.pattern.trim().toLowerCase() && h.sendCredentials === b[i]!.sendCredentials)
  );
}

function hostsJson(hosts: readonly UpstreamHost[]): JsonObject[] {
  return hosts.map((h) => ({ pattern: h.pattern.trim().toLowerCase(), sendCredentials: h.sendCredentials }));
}

/** The upstream a new remote repository of the format starts with: its default preset's URL, nothing else. */
export function initialUpstream(format: FormatDescriptor | null | undefined): UpstreamForm {
  const url = defaultPreset(format)?.url;
  const privateAddresses = withoutPackageNames(format) ? false : null;
  const sources = format?.sourceAccess ? EMPTY_SOURCES : null;
  return { ...EMPTY_UPSTREAM, ...(url ? { url } : {}), privateAddresses, sources };
}

/** `https://Host:443/path` and `https://host/path` name the same upstream: compare as the server stores it. */
export function normalizedUrl(url: string): string {
  try {
    const u = new URL(url);
    return `${u.protocol}//${u.host}${u.pathname === '' ? '/' : u.pathname}${u.search}`;
  } catch {
    return url;
  }
}

/**
 * Whether the form names another address than the stored one, compared as the server stores URLs. The save then keeps no sealed secret of
 * the upstream, its password and the keys of its module sources alike, and asks for each again (Q-REPO-503, Q-REPO-740).
 */
export function addressDiffers(form: UpstreamForm): boolean {
  return form.storedUrl !== '' && normalizedUrl(form.url.trim()) !== normalizedUrl(form.storedUrl);
}

/** Whether the save asks for the stored password again: a sealed one with another address; a reference stays bound to its domain. */
export function passwordAskedAgain(form: UpstreamForm): boolean {
  return form.passwordStored === 'sealed' && addressDiffers(form);
}

/** The URL the repository would use: the entered one, else the format's default preset, else none. */
export function effectiveUrl(upstream: UpstreamForm, defaults: UpstreamDefaults): string | null {
  const entered = upstream.url.trim();
  return entered !== '' ? entered : defaults.url;
}

function sameNumber(value: number | string | null, fallback: number | null): boolean {
  return value === null || value === '' || value === fallback;
}

/**
 * The members of `remote` that the upstream settings write (R-UI-021): only what differs from its
 * default (Q-UI-80). The URL is always written when entered on the edit form (`structural`), so a
 * patch never relies on how the server reads a removed URL. A secret is written only when typed, or
 * removed on request; an unchanged stored password is not part of any request (R-REPO-033).
 */
export function upstreamOf(
  form: UpstreamForm,
  defaults: UpstreamDefaults,
  write: RemoteWrite,
): JsonObject {
  const out: JsonObject = {};
  const url = form.url.trim();
  if (
    url !== '' &&
    (write === 'structural' || defaults.url === null || normalizedUrl(url) !== normalizedUrl(defaults.url))
  ) {
    out['url'] = url;
  }
  // A create names the further hosts only where they differ from what the server stores for the URL without them (R-UI-082,
  // Q-REPO-322): an installation preset's hosts are named, because the server stores none for its URL (Q-REPO-418). The settings
  // page names them always, so that its patch keeps the list as shown.
  const hosts = shownHosts(form, defaults);
  if (write === 'structural' || !sameHosts(hosts, storedHostsOfUrl(defaults, effectiveUrl(form, defaults)))) {
    out['extraHosts'] = hostsJson(hosts);
  }
  if (form.authMode !== 'none') {
    out['authMode'] = form.authMode;
    if (form.authMode === 'basic' && form.username.trim() !== '') out['username'] = form.username.trim();
    if (form.password !== '') out['password'] = { value: form.password };
    else if (form.clearPassword && form.passwordStored !== 'none') out['password'] = null;
  }
  const cache: JsonObject = {};
  if (!sameNumber(form.metadataTtl, defaults.metadataTtlSeconds)) cache['metadataTtlSeconds'] = form.metadataTtl;
  if (!sameNumber(form.notFoundTtl, defaults.notFoundTtlSeconds)) cache['notFoundTtlSeconds'] = form.notFoundTtl;
  // Kept forever (0, the default) is left unwritten; days go as hours, the API's unit.
  if (form.unusedRetentionDays !== null) {
    const d = form.unusedRetentionDays;
    cache['unusedRetentionHours'] = typeof d === 'number' ? Math.round(d * 24) : d;
  }
  // The edit form names both objects even when empty, so that a member set back to its default is
  // cleared with `null` inside them and the patch never nulls the whole object, which holds members
  // the form does not edit (`storeArtifacts`, `failureThreshold`, ...).
  if (write === 'structural' || Object.keys(cache).length > 0) out['cache'] = cache;
  if (form.offline) out['availability'] = { mode: 'offline' };
  else if (write === 'structural') out['availability'] = {};
  // On by default (R-REPO-065): a create writes the switch only when it is off, the settings page always, so that turning it back on
  // is a patch of its own.
  if (!form.downloadOnProbe || write === 'structural') out['downloadOnProbe'] = form.downloadOnProbe;
  // The artifact limit (R-REPO-040, Q-UI-1950): a create writes it only where it differs from the default, which the server stores
  // itself; the settings page always, so that the patch names every change. An emptied field is null, the installation's limit.
  const limit = form.maxArtifactBytes === '' ? null : (form.maxArtifactBytes ?? defaults.maxArtifactBytes);
  const limits: JsonObject = {};
  if (write === 'structural' || limit !== defaults.maxArtifactBytes) limits['maxArtifactBytes'] = limit;
  // The pace (R-REPO-3270) in the same way: the server stores the preset's for the host, and an emptied field is no limit.
  const presets = presetPace(defaults.presets, effectiveUrl(form, defaults));
  const pace = form.requestsPerMinute === '' ? null : (form.requestsPerMinute ?? presets);
  if (write === 'structural' || pace !== presets) limits['maxUpstreamRequestsPerMinute'] = pace;
  if (Object.keys(limits).length > 0) out['limits'] = limits;
  // Off by default for a format that has the member (R-GENERIC-033): a create writes it only when on, the settings page always.
  if (form.privateAddresses !== null && (form.privateAddresses || write === 'structural')) out['privateAddresses'] = form.privateAddresses;
  // The installation default (R-REPO-037): a create writes the proxy only when it is another, the settings page always, with the name
  // null outside the mode named, so that the merge patch removes a stored name.
  if (form.proxyMode !== 'default' || write === 'structural') {
    out['outboundProxy'] = { mode: form.proxyMode, name: form.proxyMode === 'named' ? form.proxyName : null };
  }
  // None by default (R-REPO-034, R-REPO-036): a create writes the certificate and the headers only when there are some, the settings
  // page always, so that the merge patch removes a stored name (null) and replaces the list whole.
  if (form.clientCertificate !== '' || write === 'structural') out['clientCertificate'] = form.clientCertificate === '' ? null : form.clientCertificate;
  if (form.headers.length > 0 || write === 'structural') out['headers'] = form.headers.map(headerJson);
  const sources = form.sources ? sourcesJson(form.sources, write) : null;
  if (sources) out['sources'] = sources;
  return out;
}

/** A header as `remote.headers` takes it: a sensitive value typed as `{"value": ...}`, a stored one kept as `{"set": true}`. */
function headerJson(h: UpstreamHeader): JsonObject {
  const name = h.name.trim();
  if (!h.sensitive) return { name, value: h.value };
  return { name, value: h.value === '' && h.stored ? { set: true } : { value: h.value }, sensitive: true };
}

/**
 * The body of `POST /api/v1/upstream-tests` for the form: the format and the unsaved `remote` section,
 * with the URL the repository would use. The password is the typed one; a stored one is not part of an
 * unsaved test (R-REPO-024). The format's member of the form, without its defaults, goes as `settings` when it holds anything, so a stage
 * of the format's own reads what the form holds, apk's upstream keys (Q-API-601, Q-UI-2368); none leaves the preset's member to the server.
 */
export function upstreamTestBody(
  form: UpstreamForm,
  format: FormatDescriptor,
  own: readonly RegistryPresetChoice[] = [],
  path: string | null = null,
  member: JsonObject = {},
): { format: string; remote: JsonObject; path?: string; settings?: JsonObject } {
  const defaults = upstreamDefaultsOf(format, null, own);
  const remote = upstreamOf(form, defaults, 'structural');
  const url = effectiveUrl(form, defaults);
  if (url !== null) remote['url'] = url;
  if (remote['password'] === null) delete remote['password'];
  // The installation default goes unnamed, as a create sends it; another mode without its null name.
  const proxy = remote['outboundProxy'] as JsonObject | undefined;
  if (proxy?.['mode'] === 'default') delete remote['outboundProxy'];
  else if (proxy && proxy['name'] === null) delete proxy['name'];
  // A stored sensitive header's value is no part of an unsaved test, as a stored password is not (R-REPO-024): the header goes without it.
  const headers = remote['headers'] as JsonObject[] | undefined;
  if (headers) {
    const sent = headers.filter((h) => !(typeof h['value'] === 'object' && h['value'] !== null && 'set' in h['value']));
    if (sent.length > 0) remote['headers'] = sent;
    else delete remote['headers'];
  }
  if (remote['clientCertificate'] === null) delete remote['clientCertificate'];
  // What a probe starts and how large a file may be are no part of the connection the test checks; nor is the access to the sources on
  // other hosts, which the test does not fetch.
  delete remote['downloadOnProbe'];
  delete remote['sources'];
  delete remote['limits'];
  for (const name of ['cache', 'availability']) {
    const member = remote[name] as JsonObject | undefined;
    if (member && Object.keys(member).length === 0) delete remote[name];
  }
  // A file below the URL that the probe asks in place of the URL, for a format without package names (R-REPO-024, Q-REPO-546), or of the
  // format's probe resource in a folder of the tree (Q-RPM-27630).
  const file = path?.trim().replace(/^\/+|(?<!\/)\/+$/g, '') ?? '';
  const schema = withPresetDefaults(format.settingsSchema as SettingSchema | null | undefined, presetDefaultsOf(defaults, url));
  const settings = pruneDefaults(schema, member);
  return {
    format: format.name,
    remote,
    ...(file !== '' ? { path: file } : {}),
    ...(Object.keys(settings).length > 0 ? { settings } : {}),
  };
}
