import {
  RemoteDownload,
  RemoteDownloadBulk,
  RemoteDownloadBound,
  RemoteDownloadBoundKey,
  RemoteDownloadExchange,
  RemoteDownloadFailure,
  RemoteDownloadFailureSide,
  RemoteDownloadOrigin,
  RemoteDownloadFailureClass,
  RemoteDownloadFailureStep,
  RemoteDownloadStage,
  RemoteDownloadState,
  RemoteDownloadSync,
} from '../../../api/remote-downloads-api';
import { FAILURE_WORDS, secondsText, timeText } from '../../../shared/failure-report';
import { formatCount } from '../../../shared/format-count';
import {
  CONNECTION_TEST_WORDS,
  durationText,
  exchangeStatus,
  stateText,
} from '../../../shared/ui/connection-test-words';
import { StageFact, StageRow } from '../../../shared/ui/stages';
import { ValueText, joinValueTexts, plainText, valueText } from '../../../shared/value-list';
import { formatSize } from '../../packages/format-size';
import { restartText, resumeText, turnText } from '../../../shared/upstream-downloads/resume-words';

/** Whether a sync's newest run still expands or has rows that wait or run (R-CUR-027). */
export function syncRunning(s: RemoteDownloadSync): boolean {
  return s.lastBulk?.state === 'expanding' || s.lastBulk?.state === 'queued';
}

/** A sentence without a value, as a ValueText. */
const plain = (s: string): ValueText => valueText(() => s);

/** A bulk's range of versions as the API answers it in its bounds (R-CUR-010, Q-CUR-193). */
export interface VersionRange {
  readonly fromVersion: string | null;
  readonly toVersion: string | null;
  readonly toInclusive: boolean;
}

/**
 * What a bulk of a package was asked for by version, in words (Q-CUR-193): "From 5.0.0 up to 5.4.7", "From 5.0.0, below 6.0.0",
 * "Up to 5.4.7", "Below 6.0.0", "From 5.0.0"; null for a bulk without a range.
 */
export function versionRangeText(r: VersionRange): string | null {
  const from = r.fromVersion;
  const to = r.toVersion;
  if (from && to) {
    return r.toInclusive
      ? $localize`:@@downloads.range.from-up-to:From ${from}:from: up to ${to}:to:`
      : $localize`:@@downloads.range.from-below:From ${from}:from:, below ${to}:to:`;
  }
  if (from) return $localize`:@@downloads.range.from:From ${from}:from:`;
  if (to)
    return r.toInclusive
      ? $localize`:@@downloads.range.up-to:Up to ${to}:to:`
      : $localize`:@@downloads.range.below:Below ${to}:to:`;
  return null;
}

/** A row's state as the word of its badge (Q-UI-560, Q-UI-564). */
export function downloadStateText(state: RemoteDownloadState): string {
  switch (state) {
    case 'waiting':
      return $localize`:@@downloads.state.waiting:Waiting`;
    case 'running':
      return $localize`:@@downloads.state.running:Running`;
    case 'done':
      return $localize`:@@downloads.state.done:Done`;
    case 'failed':
      return $localize`:@@downloads.state.failed:Failed`;
    case 'cancelled':
      return $localize`:@@downloads.state.cancelled:Cancelled`;
  }
}

/**
 * Who or what put a row into the queue, in the queue's words (R-CUR-018): a person who is not named reads as **A person**. The
 * downloads panel of the top bar uses the same words for the queue's origins (api-and-ui.md R-UI-211).
 */
export function queueOriginText(origin: RemoteDownloadOrigin): string {
  switch (origin) {
    case 'person':
      return $localize`:@@downloads.origin.person:A person`;
    case 'request':
      return $localize`:@@downloads.origin.request:Request`;
    case 'allow':
      return $localize`:@@downloads.origin.allow:Allow`;
    case 'bulk':
      return $localize`:@@downloads.origin.bulk:Bulk`;
    case 'sync':
      return $localize`:@@downloads.origin.sync:Sync`;
    case 'probe':
      return $localize`:@@downloads.origin.probe:Probe`;
    case 'client':
      return $localize`:@@downloads.origin.client:Client`;
  }
}

/** The code of a package the upstream has under another name now (remote-curation.md R-CUR-011, Q-CUR-66930). */
const PACKAGE_RENAMED = 'upstream_package_renamed';

/** Whether a failure says that the package has another name now: one row's and its bulk's; the package's waiting rows were not tried. */
export function packageRenamed(f: Pick<RemoteDownloadFailure, 'code'> | null): boolean {
  return f?.code === PACKAGE_RENAMED;
}

/**
 * What a done row's outcome says beside its state (R-CUR-011): nothing for one that completed; why the others stored less than
 * they named.
 */
export function downloadOutcomeText(outcome: string | null): string {
  switch (outcome) {
    case 'bounded':
      return $localize`:@@downloads.outcome.bounded:Stopped at a bound`;
    case 'refused':
      return $localize`:@@downloads.outcome.refused:Every file was refused by a gate`;
    case 'skipped':
      return $localize`:@@downloads.outcome.skipped:Skipped: the repository is gone, disabled, offline or no longer remote`;
    default:
      return '';
  }
}

/** The class of a failure in words (R-CUR-011): the first part of its one line, and the options of the filter **Failure**. */
export function failureClassText(c: RemoteDownloadFailureClass): string {
  switch (c) {
    case 'upstream_not_found':
      return $localize`:@@downloads.class.upstream-not-found:Not found upstream`;
    case 'upstream_auth':
      return $localize`:@@downloads.class.upstream-auth:Refused by the upstream's authentication`;
    case 'upstream_rate_limited':
      return $localize`:@@downloads.class.upstream-rate-limited:Rate limited by the upstream`;
    case 'upstream_error':
      return $localize`:@@downloads.class.upstream-error:Upstream error`;
    case 'upstream_unexpected':
      return $localize`:@@downloads.class.upstream-unexpected:Unexpected answer of the upstream`;
    case 'upstream_invalid':
      return $localize`:@@downloads.class.upstream-invalid:Invalid content from the upstream`;
    case 'network':
      return $localize`:@@downloads.class.network:Network`;
    case 'tls':
      return $localize`:@@downloads.class.tls:TLS`;
    case 'egress_denied':
      return $localize`:@@downloads.class.egress-denied:Address not allowed by this installation`;
    case 'integrity':
      return $localize`:@@downloads.class.integrity:Integrity check failed`;
    case 'content_refused':
      return $localize`:@@downloads.class.content-refused:Content refused`;
    case 'gate_refused':
      return $localize`:@@downloads.class.gate-refused:Refused by a gate`;
    case 'circuit_open':
      return $localize`:@@downloads.class.circuit-open:Upstream assumed offline`;
    case 'bound':
      return $localize`:@@downloads.class.bound:Bound reached`;
    case 'storage':
      return $localize`:@@downloads.class.storage:Storage`;
    case 'internal':
      return $localize`:@@downloads.class.internal:Internal error`;
    case 'configuration':
      return $localize`:@@downloads.class.configuration:Repository settings`;
  }
}

/**
 * The class of one failure in words (Q-CUR-94100): `failureClassText`, but for the three waits Quader makes itself, whose class holds
 * other failures too: an upstream that asked for a pause is not offline, and a download held back for memory or a client is no error.
 */
export function failureLabel(f: Pick<RemoteDownloadFailure, 'class' | 'code'>): string {
  switch (f.code) {
    case 'upstream_pause':
      return $localize`:@@downloads.class.pause:Pause the upstream asked for`;
    case 'server_busy':
    case 'preempted':
      return $localize`:@@downloads.class.held-back:Held back by Quader`;
    default:
      return failureClassText(f.class);
  }
}

/** The step a failure happened in, in words (R-CUR-011); the value itself stands beside it for a script's filter. */
export function failureStepText(step: RemoteDownloadFailureStep): string {
  switch (step) {
    case 'plan':
      return $localize`:@@downloads.step.plan:Reading the documents that name the files`;
    case 'resolve':
      return $localize`:@@downloads.step.resolve:Resolving the host name`;
    case 'connect':
      return $localize`:@@downloads.step.connect:Connecting`;
    case 'tls':
      return $localize`:@@downloads.step.tls:TLS handshake or certificate check`;
    case 'request':
      return $localize`:@@downloads.step.request:Sending the request`;
    case 'status':
      return $localize`:@@downloads.step.status:The answer's status`;
    case 'body':
      return $localize`:@@downloads.step.body:Reading the body`;
    case 'parse':
      return $localize`:@@downloads.step.parse:Reading what the upstream sent`;
    case 'verify':
      return $localize`:@@downloads.step.verify:Checking digest, size and media type`;
    case 'gate':
      return $localize`:@@downloads.step.gate:Vulnerability check before the download`;
    case 'store':
      return $localize`:@@downloads.step.store:Storing`;
  }
}

/**
 * The host and port of a failure's address, the part a person recognises in a line; the address as it is where it is no URL.
 */
export function failureHost(address: string | null): string | null {
  if (!address) return null;
  try {
    const u = new URL(address);
    return u.port ? `${u.hostname}:${u.port}` : u.hostname;
  } catch {
    return address;
  }
}

/**
 * A failure in one line (R-CUR-018): its class, then the upstream's status where an answer came, else the engine's code, then the
 * host it asked: "Upstream error · HTTP 503 · registry.npmjs.org", "TLS · tls_untrusted · registry.example.com:443". The parts
 * are separate so the template sets the code apart as code.
 */
export interface FailureLine {
  readonly label: string;
  /** "HTTP 503", or null where the failure has no status and the code stands in its place. */
  readonly status: string | null;
  readonly code: string;
  readonly host: string | null;
}

export function failureLine(f: RemoteDownloadFailure): FailureLine {
  return {
    label: failureLabel(f),
    status: f.status ? `HTTP ${f.status}` : null,
    code: f.code,
    host: failureHost(f.address ?? null) ?? f.upstreamName ?? null,
  };
}

/**
 * What a failure's sentence reads of it: its class and code, the hosts it names, the wait the upstream asked for, and where the API
 * answers them, the upstream's status, Quader's bound and the preset's name said in place of a withheld address (R-CUR-034, Q-CUR-325).
 */
export type FailureFacts = Pick<
  RemoteDownloadFailure,
  'class' | 'code' | 'address' | 'target' | 'retryAfter'
> &
  Partial<Pick<RemoteDownloadFailure, 'status' | 'bound' | 'upstreamName' | 'retry'>>;

/**
 * A failure in the screen's language (R-CUR-011, R-CUR-018, Q-CUR-169): what failed and what helps, written here from the failure's
 * code and its members, never from the server's `detail`, which is an English sentence for a script and an administrator. The host
 * is the address the upstream named and Quader refused (`target`), else the address asked, a marked value (Q-UI-1213); a refused
 * address's sentence names the target only, which a reader the API withholds it from does not get (Q-CUR-268). Where the API withholds
 * the address asked, the preset's name stands in its place, else the sentence says "the upstream" (Q-CUR-325). A code this list does
 * not know reads as its class. A failure no attempt follows promises none (Q-CUR-94110).
 */
export function failureSentence(f: FailureFacts): ValueText {
  const refused = f.code === 'foreign_host_denied' || f.code === 'insecure_redirect';
  const address = refused ? null : failureHost(f.address ?? null);
  const name = address === null && !refused ? (f.upstreamName ?? null) : null;
  const host = failureHost(f.target ?? null) ?? address ?? name;
  if (f.bound) return boundSentence(f.bound);
  const words =
    (f.retry?.decision === 'none' ? lastWaitSentence(f) : null) ??
    reachSentence(f.code) ??
    contentSentence(f.code) ??
    limitSentence(f.code) ??
    serviceSentence(f.code) ??
    bulkSentence(f.code);
  const sentence =
    answerSentence(f.code, host) ??
    (words === null ? null : plain(words)) ??
    statusSentence(f.class, f.target ? null : host, f.status ?? null) ??
    classSentence(f.class, host, f.retryAfter ?? null);
  return host === name && name !== null ? namedInWords(sentence, name) : sentence;
}

/**
 * The sentence with the preset's name read as words, not as a value (Q-CUR-325): "Ollama answered 503 …" names the upstream as a
 * person knows it; only an address or a host is set as code.
 */
function namedInWords(t: ValueText, name: string): ValueText {
  const parts: ValueText['parts'][number][] = [];
  for (const p of t.parts) {
    const text =
      p.value === name && p.detail === undefined
        ? p.value + p.stop
        : p.value === undefined
          ? p.text
          : null;
    const last = parts[parts.length - 1];
    if (text === null) parts.push(p);
    else if (last && last.value === undefined) parts[parts.length - 1] = { text: last.text + text };
    else parts.push({ text });
  }
  return { parts };
}

/**
 * What each bound of Quader's own counts, in the screen's language (R-CUR-034, Q-CUR-330): after a count, "12,000 layers of a model's
 * manifest", and for a key of bytes the thing that has the size, "a model's manifest is 6.0 MiB". The record is typed over the API's closed list of keys, so a key without words fails the build; it is made when it is
 * read, so the words are those of the language loaded then.
 */
const boundWordsTable = (): Readonly<Record<RemoteDownloadBoundKey, string>> => ({
  model_layers: $localize`:@@downloads.bound.model-layers:layers of a model's manifest`,
  model_list_children: $localize`:@@downloads.bound.model-list-children:children of a model list's manifest`,
  model_manifest_bytes: $localize`:@@downloads.bound.model-manifest-bytes:a model's manifest`,
  model_manifest_values: $localize`:@@downloads.bound.model-manifest-values:JSON values of a model's manifest`,
  image_manifest_bytes: $localize`:@@downloads.bound.image-manifest-bytes:an image manifest`,
  image_manifest_descriptors: $localize`:@@downloads.bound.image-manifest-descriptors:descriptors of an image manifest`,
  upstream_document_bytes: $localize`:@@downloads.bound.upstream-document-bytes:a document of the upstream`,
  tag_list_entries: $localize`:@@downloads.bound.tag-list-entries:entries of a tags list`,
  token_bytes: $localize`:@@downloads.bound.token-bytes:a token of the upstream's token service`,
  mirror_index_manifests: $localize`:@@downloads.bound.mirror-index-manifests:manifests of an index a mirror takes`,
  release_document_bytes: $localize`:@@downloads.bound.release-document-bytes:a release document`,
  apk_decoded_bytes: $localize`:@@downloads.bound.apk-decoded-bytes:what an apk index or a package's info decodes to`,
  apk_index_bytes: $localize`:@@downloads.bound.apk-index-bytes:an unpacked apk index`,
  gomod_bytes: $localize`:@@downloads.bound.gomod-bytes:a module's go.mod`,
  module_zip_bytes: $localize`:@@downloads.bound.module-zip-bytes:a module zip`,
  provenance_bytes: $localize`:@@downloads.bound.provenance-bytes:a file's provenance`,
  upstream_document_lines: $localize`:@@downloads.bound.upstream-document-lines:lines of a document of the upstream`,
  upstream_document_values: $localize`:@@downloads.bound.upstream-document-values:values of a JSON document of the upstream`,
  upstream_list_entries: $localize`:@@downloads.bound.upstream-list-entries:entries of a list of the upstream`,
  upstream_document_depth: $localize`:@@downloads.bound.upstream-document-depth:nested levels in one document of the upstream`,
  upstream_document_line_bytes: $localize`:@@downloads.bound.upstream-document-line-bytes:a line of a document of the upstream`,
  upstream_entry_bytes: $localize`:@@downloads.bound.upstream-entry-bytes:one entry of a document of the upstream`,
  read_bytes: $localize`:@@downloads.bound.read-bytes:what Quader reads at once`,
  decoder_window_bytes: $localize`:@@downloads.bound.decoder-window-bytes:the memory a compressed file asks its reader for`,
  signature_bytes: $localize`:@@downloads.bound.signature-bytes:a signature`,
  signature_packets: $localize`:@@downloads.bound.signature-packets:packets of a signature`,
  upstream_head_bytes: $localize`:@@downloads.bound.upstream-head-bytes:the head of an upstream's answer`,
  repository_document_bytes: $localize`:@@downloads.bound.repository-document-bytes:a document the repository limits`,
  installation_document_bytes: $localize`:@@downloads.bound.installation-document-bytes:a document this installation limits`,
  repository_artifact_bytes: $localize`:@@downloads.bound.repository-artifact-bytes:size of a file the repository allows`,
  installation_artifact_bytes: $localize`:@@downloads.bound.installation-artifact-bytes:size of a file this installation allows`,
  spool_bytes: $localize`:@@downloads.bound.spool-bytes:size of a file in the space for downloads in progress`,
  staged_fill_bytes: $localize`:@@downloads.bound.staged-fill-bytes:size of one large download`,
  staged_fill_parts_bytes: $localize`:@@downloads.bound.staged-fill-parts-bytes:size of one large download in parts`,
  archive_entries: $localize`:@@downloads.bound.archive-entries:entries of an archive`,
  archive_unpacked_bytes: $localize`:@@downloads.bound.archive-unpacked-bytes:unpacked size of an archive`,
  archive_read_bytes: $localize`:@@downloads.bound.archive-read-bytes:size of the files read from an archive`,
  archive_entry_bytes: $localize`:@@downloads.bound.archive-entry-bytes:size of a file read from an archive`,
  archive_name_bytes: $localize`:@@downloads.bound.archive-name-bytes:length of the entry names of an archive`,
  archive_link_bytes: $localize`:@@downloads.bound.archive-link-bytes:length of the names an archive's links lead through`,
  archive_ratio: $localize`:@@downloads.bound.archive-ratio:how many times its packed size, and 64\u00a0MiB for the archive as a whole, an archive or one file in it unpacks to`,
  read_seconds: $localize`:@@downloads.bound.read-seconds:seconds reading a file may take`,
  path_name_bytes: $localize`:@@downloads.bound.path-name-bytes:the upstream's name of a path`,
  path_redirects: $localize`:@@downloads.bound.path-redirects:paths of the upstream one path is redirected through`,
  role_document_bytes: $localize`:@@downloads.bound.role-document-bytes:a role document held for the rewrite`,
  role_archive_bytes: $localize`:@@downloads.bound.role-archive-bytes:size of a role's archive`,
  sha256sums_lines: $localize`:@@downloads.bound.sha256sums-lines:lines of a SHA256SUMS`,
  sha256sums_signature_bytes: $localize`:@@downloads.bound.sha256sums-signature-bytes:a signature over SHA256SUMS`,
  helm_index_bytes: $localize`:@@downloads.bound.helm-index-bytes:an index.yaml`,
  helm_index_versions: $localize`:@@downloads.bound.helm-index-versions:versions of an index.yaml`,
  json_document_bytes: $localize`:@@downloads.bound.json-document-bytes:a JSON document of the upstream`,
  checksum_or_key_bytes: $localize`:@@downloads.bound.checksum-or-key-bytes:a .sha256 or a key of the upstream`,
  vsix_bytes: $localize`:@@downloads.bound.vsix-bytes:a .vsix`,
  vsix_engine_bytes: $localize`:@@downloads.bound.vsix-engine-bytes:the editor version a .vsix asks for`,
  vsix_references: $localize`:@@downloads.bound.vsix-references:extensions a .vsix depends on or bundles`,
  vsix_member_bytes: $localize`:@@downloads.bound.vsix-member-bytes:a member of a .vsix`,
  sigzip_member_bytes: $localize`:@@downloads.bound.sigzip-member-bytes:a member of a .sigzip`,
  extension_page_items: $localize`:@@downloads.bound.extension-page-items:versions and platforms of an extension's pages`,
  cran_document_bytes: $localize`:@@downloads.bound.cran-document-bytes:an index or archive.rds of the upstream`,
  cran_index_inflated_bytes: $localize`:@@downloads.bound.cran-index-inflated-bytes:an inflated index`,
  cran_index_entries: $localize`:@@downloads.bound.cran-index-entries:entries of an index`,
  cran_index_field_names: $localize`:@@downloads.bound.cran-index-field-names:distinct field names of an index`,
  cran_index_cells: $localize`:@@downloads.bound.cran-index-cells:cells of entries times fields of an index`,
  rds_inflated_bytes: $localize`:@@downloads.bound.rds-inflated-bytes:an inflated RDS stream`,
  rds_items: $localize`:@@downloads.bound.rds-items:items of an RDS stream`,
  rds_levels: $localize`:@@downloads.bound.rds-levels:levels of an RDS stream`,
  rds_archive_files: $localize`:@@downloads.bound.rds-archive-files:files of an archive.rds`,
  rds_archive_text_bytes: $localize`:@@downloads.bound.rds-archive-text-bytes:the length of the paths and names of an archive.rds`,
  tested_file_bytes: $localize`:@@downloads.bound.tested-file-bytes:the tested file`,
  hex_tarball_bytes: $localize`:@@downloads.bound.hex-tarball-bytes:a Hex tarball`,
  hex_tarball_declared_bytes: $localize`:@@downloads.bound.hex-tarball-declared-bytes:what the members of a Hex tarball declare`,
  hex_tarball_member_bytes: $localize`:@@downloads.bound.hex-tarball-member-bytes:a member of a Hex tarball`,
  hex_metadata_levels: $localize`:@@downloads.bound.hex-metadata-levels:levels of a term in a Hex package's metadata.config`,
  hex_contents_bytes: $localize`:@@downloads.bound.hex-contents-bytes:the unpacked contents.tar.gz of a Hex package`,
  hex_contents_entries: $localize`:@@downloads.bound.hex-contents-entries:entries of a Hex package's contents.tar.gz`,
  hex_contents_name_bytes: $localize`:@@downloads.bound.hex-contents-name-bytes:the length of the entry names of a Hex package's contents.tar.gz`,
  hex_contents_ratio: $localize`:@@downloads.bound.hex-contents-ratio:times its packed size, and 64\u00a0MiB, that a Hex package's contents.tar.gz unpacks to`,
  hex_docs_bytes: $localize`:@@downloads.bound.hex-docs-bytes:a Hex release's documentation`,
  hex_docs_unpacked_bytes: $localize`:@@downloads.bound.hex-docs-unpacked-bytes:the unpacked documentation of a Hex release`,
  hex_docs_entries: $localize`:@@downloads.bound.hex-docs-entries:entries of a Hex release's documentation`,
  hex_docs_name_bytes: $localize`:@@downloads.bound.hex-docs-name-bytes:the length of the entry names of a Hex release's documentation`,
  hex_docs_ratio: $localize`:@@downloads.bound.hex-docs-ratio:times its packed size, and 64\u00a0MiB, that a Hex release's documentation unpacks to`,
  hex_term_bytes: $localize`:@@downloads.bound.hex-term-bytes:the term in a request to Hex's API`,
  hex_registry_bytes: $localize`:@@downloads.bound.hex-registry-bytes:a decoded Hex registry resource Quader renders`,
  hex_upstream_bytes: $localize`:@@downloads.bound.hex-upstream-bytes:a decoded Hex registry resource of the upstream`,
  hex_upstream_fields: $localize`:@@downloads.bound.hex-upstream-fields:fields of a Hex registry resource of the upstream`,
  hex_key_list_bytes: $localize`:@@downloads.bound.hex-key-list-bytes:a key list of a Hex upstream`,
  hex_unknown_bytes: $localize`:@@downloads.bound.hex-unknown-bytes:what a Hex package holds in fields Quader does not know`,
});

/** The words of a bound's key; null for a key the screen does not know (a bound added after it was built). */
export function boundWords(key: string): string | null {
  const words = boundWordsTable();
  return Object.hasOwn(words, key) ? words[key as RemoteDownloadBoundKey] : null;
}

/** Every key the screen has words for, in the API's order. */
export const BOUND_KEYS = Object.keys(boundWordsTable()) as readonly RemoteDownloadBoundKey[];

/** Whether a bound counts bytes, which read as a size and never as a count (R-UI-300): the last word of a key is its unit. */
const countsBytes = (key: string): boolean => key.endsWith('_bytes');

/** A bound's limit as a person reads it: bytes as a size, the time of a read in seconds, else the count. */
function limitText(b: Pick<RemoteDownloadBound, 'key' | 'limit'>): string {
  if (b.key === 'read_seconds') return secondsText(b.limit);
  return countsBytes(b.key) ? formatSize(b.limit) : formatCount(b.limit);
}

/**
 * What the answer had, as a person reads it. The reader of an archive stops where it crosses the bound, so its value says where it
 * stopped, not how much there is: "more than 100", never "101" (Q-CUR-317). A size that rounds to the limit's own reads the same way.
 */
function reachedText(b: Pick<RemoteDownloadBound, 'key' | 'limit' | 'value'>): string {
  const limit = limitText(b);
  const value = countsBytes(b.key) ? formatSize(b.value) : formatCount(b.value);
  return b.key.startsWith('archive_') || b.key.endsWith('_ratio') || value === limit
    ? $localize`:@@downloads.fact.more-than:more than ${limit}:limit:`
    : value;
}

/** The refusal of an archive at a bound of its reader; null for a bound of anything else. */
function archiveSentence(key: RemoteDownloadBoundKey, limit: string): string | null {
  switch (key) {
    case 'archive_ratio':
    case 'hex_contents_ratio':
    case 'hex_docs_ratio':
      return $localize`:@@downloads.why.archive-ratio:Quader refused the archive the upstream sent: it unpacks to more than ${limit}:limit:\u00a0times its packed size and 64\u00a0MiB, or one file in it to more than that many times its own.`;
    case 'archive_entries':
      return $localize`:@@downloads.why.archive-entries:Quader refused the archive the upstream sent: it holds more than ${limit}:limit:\u00a0entries.`;
    case 'archive_unpacked_bytes':
      return $localize`:@@downloads.why.archive-unpacked:Quader refused the archive the upstream sent: it unpacks to more than ${limit}:limit:.`;
    case 'archive_read_bytes':
      return $localize`:@@downloads.why.archive-read:Quader refused the archive the upstream sent: the files Quader reads from it are larger than ${limit}:limit: together.`;
    case 'archive_entry_bytes':
      return $localize`:@@downloads.why.archive-entry:Quader refused the archive the upstream sent: a file Quader reads from it is larger than ${limit}:limit:.`;
    case 'archive_name_bytes':
      return $localize`:@@downloads.why.archive-names:Quader refused the archive the upstream sent: the names of its entries are longer than ${limit}:limit: together.`;
    case 'archive_link_bytes':
      return $localize`:@@downloads.why.archive-links:Quader refused the archive the upstream sent: its links lead through more names than Quader follows.`;
    default:
      return null;
  }
}

/** The refusal of a file at a limit on its size; null for any other bound. */
function fileSentence(key: RemoteDownloadBoundKey, limit: string): string | null {
  switch (key) {
    case 'spool_bytes':
      return $localize`:@@downloads.why.spool-size:The file is larger than all the space this installation has for one download in progress (${limit}:limit:), so it is never stored.`;
    case 'staged_fill_bytes':
    case 'staged_fill_parts_bytes':
      return $localize`:@@downloads.why.staged-size:The file is larger than the most this installation takes of one large download (${limit}:limit:), so it is never stored.`;
    case 'role_archive_bytes':
      return $localize`:@@downloads.why.role-archive:The role's archive is larger than the ${limit}:limit: this installation fetches of one.`;
    default:
      return null;
  }
}

/**
 * The bounds whose sentence says itself who raises them: a document's (R-REPO-040, Q-REPO-742), whose repository limit has no field on
 * the settings page, a file's, and the time of a read, which the action **Retry** starts again.
 */
function raisableSentence(b: RemoteDownloadBound): string | null {
  switch (b.key) {
    case 'repository_document_bytes':
      return $localize`:@@downloads.why.bound-repository-document:Quader refused a document of the upstream: its size is ${reachedText(b)}:value:, the repository allows at most ${limitText(b)}:limit:. A Maintainer or Owner can raise it through the API, as limits.maxMetadataBytes of the repository.`;
    case 'installation_document_bytes':
      return $localize`:@@downloads.why.bound-installation-document:Quader refused a document of the upstream: its size is ${reachedText(b)}:value:, this installation allows at most ${limitText(b)}:limit:. An operator can raise it as proxy.max_metadata_bytes; the repository's own limit cannot go above it.`;
    case 'read_seconds':
      return $localize`:@@downloads.why.read-time:Quader did not finish reading the file the upstream sent within ${limitText(b)}:limit:, so nothing was stored. No setting raises this limit; Retry reads it again.`;
    case 'repository_artifact_bytes':
      return $localize`:@@downloads.why.repository-size:The file is larger than the ${limitText(b)}:limit: the repository allows, so it was not stored. A Maintainer or Owner can raise the limit in the repository's settings.`;
    case 'installation_artifact_bytes':
      return $localize`:@@downloads.why.installation-size:The file is larger than the ${limitText(b)}:limit: this installation allows where a repository sets no limit of its own, so it was not stored. A Maintainer or Owner can set a higher limit in the repository's settings.`;
    default:
      return null;
  }
}

/** Who raises a bound, as the sentence after the refusal (Q-CUR-27530); null for a raiser this build does not know. */
function raiserSentence(b: RemoteDownloadBound): ValueText | null {
  switch (b.raisedBy) {
    case 'nobody':
      return plain($localize`:@@downloads.why.raised-by-nobody:No setting raises this limit.`);
    case 'operator':
      return b.setting
        ? valueText((s) => $localize`:@@downloads.why.raised-by-operator:An operator can raise the limit as ${s}:setting:.`, b.setting)
        : null;
    case 'repository':
      return plain(
        $localize`:@@downloads.why.raised-by-repository:A Maintainer or Owner can raise the limit in the repository's settings.`,
      );
    default:
      return null;
  }
}

/**
 * Quader's own bound refused what the upstream sent (R-CUR-034): never the upstream's failure. "Quader refused what the upstream sent:
 * 10,001 layers of a model's manifest, more than Quader's limit of 10,000." An archive's and a file's bounds have sentences of their own;
 * a key the screen has no words for says the numbers without the bound's name. Who raises the bound follows.
 */
export function boundSentence(b: RemoteDownloadBound): ValueText {
  const raisable = raisableSentence(b);
  if (raisable !== null) return plain(raisable);
  const refused = archiveSentence(b.key, limitText(b)) ?? fileSentence(b.key, limitText(b)) ?? countedSentence(b);
  const raiser = raiserSentence(b);
  return raiser === null ? plain(refused) : joinValueTexts([plain(refused), raiser], ' ');
}

/** The sentence of a read that did not end in its time where no action **Retry** stands beside it: a copy, a mirror's pass. Null for any other failure. */
export function readTimeSentence(f: Pick<FailureFacts, 'bound'>): ValueText | null {
  return f.bound?.key === 'read_seconds'
    ? plain(
        $localize`:@@downloads.why.read-time-alone:Quader did not finish reading the file the upstream sent within ${limitText(f.bound)}:limit:, so nothing was stored. No setting raises this limit.`,
      )
    : null;
}

/** The refusal in the numbers of the bound, with its name where the screen knows the key; a size that reads as the limit is not said. */
function countedSentence(b: RemoteDownloadBound): string {
  const limit = limitText(b);
  const value = countsBytes(b.key) ? formatSize(b.value) : formatCount(b.value);
  const name = boundWords(b.key);
  if (name === null) {
    return $localize`:@@downloads.why.bound-unnamed:Quader refused what the upstream sent: ${value}:value:, more than Quader's limit of ${limit}:limit:.`;
  }
  if (!countsBytes(b.key)) {
    return $localize`:@@downloads.why.bound:Quader refused what the upstream sent: ${value}:value: ${name}:name:, more than Quader's limit of ${limit}:limit:.`;
  }
  if (b.key === 'decoder_window_bytes') {
    return value === limit
      ? $localize`:@@downloads.why.window-past:Quader refused the file the upstream sent: unpacking it needs more memory than Quader gives one file (more than ${limit}:limit:).`
      : $localize`:@@downloads.why.window:Quader refused the file the upstream sent: unpacking it needs more memory than Quader gives one file (${value}:value:, at most ${limit}:limit:).`;
  }
  return value === limit
    ? $localize`:@@downloads.why.size-past:Quader refused what the upstream sent: ${name}:what: is larger than Quader's limit of ${limit}:limit:.`
    : $localize`:@@downloads.why.size:Quader refused what the upstream sent: ${name}:what: is ${value}:value:, more than Quader's limit of ${limit}:limit:.`;
}

/**
 * The upstream answered, and its status is the cause (R-UI-299): the sentence names the host that answered and the status with its
 * reason phrase, "registry.npmjs.org answered 503 Service Unavailable, an error of its own."; "The upstream answered …" without a host,
 * the address withheld from the reader (Q-CUR-325); null without a status, or for a class whose sentence the status does not say.
 */
export function statusSentence(
  c: RemoteDownloadFailureClass,
  host: string | null,
  status: number | null,
): ValueText | null {
  if (status === null) return null;
  if (host === null) return statusSentencePlain(c, status);
  const s = exchangeStatus(status);
  switch (c) {
    case 'upstream_error':
      return valueText(
        (h) =>
          $localize`:@@downloads.why.status.error:${h}:host: answered ${s}:status:, an error of its own. A later attempt may succeed.`,
        host,
      );
    case 'upstream_not_found':
      return valueText(
        (h) =>
          $localize`:@@downloads.why.status.not-found:${h}:host: answered ${s}:status:: it does not have this file. Check the package's name and version.`,
        host,
      );
    case 'upstream_auth':
      return valueText(
        (h) =>
          $localize`:@@downloads.why.status.auth:${h}:host: answered ${s}:status:: it refused the repository's credentials. A Maintainer or Owner checks them in the repository's settings.`,
        host,
      );
    case 'upstream_unexpected':
      return valueText(
        (h) =>
          $localize`:@@downloads.why.status.unexpected:${h}:host: answered ${s}:status:, which Quader does not expect here, so nothing was stored. Check the upstream's address in the repository's settings.`,
        host,
      );
    case 'upstream_invalid':
      return valueText(
        (h) =>
          $localize`:@@downloads.why.status.invalid:${h}:host: answered ${s}:status:, but what it sent is not what the format's protocol says, so nothing was stored. Another attempt ends the same until the upstream corrects it.`,
        host,
      );
    default:
      return null;
  }
}

/** The status sentence of an upstream whose host the reader is not shown (Q-CUR-325): "The upstream answered 503 Service Unavailable, …". */
function statusSentencePlain(c: RemoteDownloadFailureClass, status: number): ValueText | null {
  const s = exchangeStatus(status);
  switch (c) {
    case 'upstream_error':
      return plain(
        $localize`:@@downloads.why.status.error-plain:The upstream answered ${s}:status:, an error of its own. A later attempt may succeed.`,
      );
    case 'upstream_not_found':
      return plain(
        $localize`:@@downloads.why.status.not-found-plain:The upstream answered ${s}:status:: it does not have this file. Check the package's name and version.`,
      );
    case 'upstream_auth':
      return plain(
        $localize`:@@downloads.why.status.auth-plain:The upstream answered ${s}:status:: it refused the repository's credentials. A Maintainer or Owner checks them in the repository's settings.`,
      );
    case 'upstream_unexpected':
      return plain(
        $localize`:@@downloads.why.status.unexpected-plain:The upstream answered ${s}:status:, which Quader does not expect here, so nothing was stored. A Maintainer or Owner checks the upstream's address in the repository's settings.`,
      );
    case 'upstream_invalid':
      return plain(
        $localize`:@@downloads.why.status.invalid-plain:The upstream answered ${s}:status:, but what it sent is not what the format's protocol says, so nothing was stored. Another attempt ends the same until the upstream corrects it.`,
      );
    default:
      return null;
  }
}

/** The upstream answered, but not with the file: a redirect, a host it named, a document Quader cannot use. */
export function answerSentence(code: string, host: string | null): ValueText | null {
  switch (code) {
    case 'upstream_unexpected_status':
      return plain(
        $localize`:@@downloads.why.unexpected-status:The upstream answered with a status Quader does not expect here. Check the upstream's address in the repository's settings; the start of its answer may say more.`,
      );
    case 'too_many_redirects':
      return plain(
        $localize`:@@downloads.why.too-many-redirects:The upstream redirected the request more often than this installation allows. Check the upstream's address in the repository's settings.`,
      );
    case 'insecure_redirect':
      return host
        ? valueText(
            (h) =>
              $localize`:@@downloads.why.insecure-redirect-host:The upstream sent the request from https to plain http on ${h}:host:, and Quader never leaves https. Ask the upstream's operator for an https address.`,
            host,
          )
        : plain(
            $localize`:@@downloads.why.insecure-redirect:The upstream sent the request from https to plain http, and Quader never leaves https. Ask the upstream's operator for an https address.`,
          );
    case 'foreign_host_denied':
      return host
        ? valueText(
            (h) =>
              $localize`:@@downloads.why.foreign-host-host:The upstream points to ${h}:host:, which is neither the upstream nor one of the repository's further hosts, so Quader sent no request there. If you trust this host, add it to the repository's further hosts.`,
            host,
          )
        : plain(
            $localize`:@@downloads.why.foreign-host:The upstream points to a host that is neither the upstream nor one of the repository's further hosts, so Quader sent no request there. If you trust this host, add it to the repository's further hosts.`,
          );
    case 'upstream_package_mismatch':
      return plain(
        $localize`:@@downloads.why.package-mismatch:The upstream answered with another package than the one asked for; nothing was stored.`,
      );
    case PACKAGE_RENAMED:
      return plain(
        $localize`:@@downloads.why.package-renamed:The upstream has this package under another name now, so nothing was stored. The technical details name it; start the download by that name.`,
      );
    case 'upstream_moved':
      return plain(
        $localize`:@@downloads.why.moved:The upstream answers this path with a redirect to another of its paths. A download in the background does not follow it; the file is stored under the other path when someone asks for it.`,
      );
    case 'npm_invalid_upstream_document':
    case 'nuget_invalid_upstream_document':
      return plain(
        $localize`:@@downloads.why.invalid-document:The upstream's document of the package is not valid; nothing was stored. A later attempt succeeds once the upstream corrects it.`,
      );
    default:
      return null;
  }
}

/** The way to the upstream: the network a replica sends from, the credential, the time an answer took. */
export function reachSentence(code: string): string | null {
  switch (code) {
    case 'upstream_timeout':
      return $localize`:@@downloads.why.timeout:The upstream did not answer in time. A later attempt may succeed.`;
    case 'source_network_unavailable':
      return $localize`:@@downloads.why.source-network:This replica has no address in the network the repository sends its requests from; another replica may have one. An administrator checks the repository's source network.`;
    case 'upstream_body_short':
      return $localize`:@@downloads.why.body-short:The connection ended before the whole answer of the upstream arrived, so nothing was stored. A later attempt may succeed.`;
    case 'upstream_tls_failed':
      return $localize`:@@downloads.why.tls-failed:The upstream ended the secure connection; it may require a client certificate the repository does not present. A Maintainer or Owner checks the client certificate in the repository's settings.`;
    case 'outbound_proxy_tls_failed':
      return $localize`:@@downloads.why.proxy-tls-failed:The outbound proxy ended the secure connection, or its certificate is not trusted. An administrator checks the outbound proxy's settings.`;
    case 'upstream_ssh_host_key_refused':
      return $localize`:@@downloads.why.ssh-host-key:The SSH host showed a key the repository does not pin for it, so nothing was sent. A Maintainer or Owner checks the host's key in the repository's settings.`;
    case 'upstream_secret_unavailable':
      return $localize`:@@downloads.why.secret:The repository's credential for the upstream cannot be read on this replica. A Maintainer or Owner enters it again in the repository's settings.`;
    default:
      return null;
  }
}

/** What came does not hold: a digest, a size, a media type. */
export function contentSentence(code: string): string | null {
  switch (code) {
    case 'upstream_integrity_mismatch':
      return $localize`:@@downloads.why.integrity:The file does not match the digest the upstream announced, so it was not stored.`;
    case 'upstream_digest_missing':
      return $localize`:@@downloads.why.digest-missing:The upstream announces no digest for the file and the repository requires one, so it was not stored.`;
    case 'oci_digest_invalid':
      return $localize`:@@downloads.why.oci-digest:The content does not match its digest, so it was not stored.`;
    case 'oci_size_invalid':
      return $localize`:@@downloads.why.oci-size:The image exceeds a size limit of this installation, so it was not stored.`;
    case 'upstream_content_type_blocked':
      return $localize`:@@downloads.why.content-type:The upstream answered with a page in place of the file, usually an error page or the sign-in page of a network, so nothing was stored.`;
    case 'deb_upstream_signature_invalid':
      return $localize`:@@downloads.why.deb-signature:No key of the repository's upstream keys verifies the upstream's release, so Quader read none of its indexes. A Maintainer or Owner can check the upstream keys in the repository's settings.`;
    case 'apk_upstream_signature_invalid':
      return $localize`:@@downloads.why.apk-signature:No key of the repository's upstream keys verifies the upstream's index, so it was not stored. A Maintainer or Owner can check the upstream keys in the repository's settings.`;
    case 'rpm_upstream_signature_invalid':
      return $localize`:@@downloads.why.rpm-signature:No key of the repository's upstream keys verifies the upstream's repomd.xml, so Quader read none of its metadata. A Maintainer or Owner can check the upstream keys in the repository's settings.`;
    case 'vsx_upstream_signature_invalid':
      return $localize`:@@downloads.why.vsx-signature:The upstream lists a signature of the extension that does not verify it with the registry's key, so it was not stored.`;
    case 'vsx_upstream_key_untrusted':
      return $localize`:@@downloads.why.vsx-key:The upstream signs the extension with a key that is not one of the repository's upstream keys, so it was not stored. If the registry has a new key, a Maintainer or Owner can add it to the upstream keys in the repository's settings.`;
    case 'hex_upstream_unverified':
      return $localize`:@@downloads.why.hex-unverified:The upstream's Hex registry did not pass the check of its signature, its keys or its freshness, so nothing of it was stored. A Maintainer or Owner can check the upstream keys in the repository's settings.`;
    case 'apk_identity_mismatch':
      return $localize`:@@downloads.why.apk-identity:The file the upstream sent is not the package its signed index lists, or Quader cannot read it as an Alpine package, so it was not stored. The technical details say what differs.`;
    default:
      return null;
  }
}

/** A limit of the repository, of the run or of the vulnerability gate. A size's limit that came without its name has no remedy (Q-CUR-27530). */
export function limitSentence(code: string): string | null {
  switch (code) {
    case 'upstream_item_too_large':
    case 'payload_too_large':
    case 'npm_too_large':
      return $localize`:@@downloads.why.too-large:A limit of Quader's own refused what the upstream sent, so it was not stored. The technical details name the limit.`;
    case 'download_timeout':
      return $localize`:@@downloads.why.download-timeout:The download took longer than Quader's time limit for one attempt. What it stored stays; if it stored something, the next attempt goes on from there.`;
    case 'quota_exceeded':
      return $localize`:@@downloads.why.quota:A storage quota or the installation's capacity is reached, so nothing was stored. Another attempt ends the same until an administrator frees space or raises the limit.`;
    case 'vulnerability_blocked':
      return $localize`:@@downloads.why.vulnerability-blocked:A vulnerability finding blocks this version in this repository, so it was not fetched.`;
    case 'vulnerability_data_missing':
      return $localize`:@@downloads.why.vulnerability-data:The vulnerability data of this ecosystem is not complete and the repository blocks what it cannot check, so the version was not fetched.`;
    case 'populate_not_permitted':
      return $localize`:@@downloads.why.populate:Whoever started the download may read the repository but not bring new content into its cache.`;
    default:
      return null;
  }
}

/** Quader's own state: offline, a pause the upstream asked for, a full spool, a full memory, a pre-empted run, the database, a change of the settings. */
export function serviceSentence(code: string): string | null {
  switch (code) {
    case 'not_cached_offline':
      return $localize`:@@downloads.why.offline:The repository is offline and the file is not in its cache, so Quader sent no request.`;
    case 'upstream_paced':
      return $localize`:@@downloads.why.paced:The repository's settings limit how many requests a minute it sends its upstream, and none was free; the next attempt waits for its turn.`;
    case 'upstream_pause':
      return $localize`:@@downloads.why.pause:The upstream asked Quader to wait before it asks again, so nothing was sent; the next attempt waits that long.`;
    case 'server_busy':
      return $localize`:@@downloads.why.server-busy:This server had no memory free to read the file, so nothing was stored. Nothing is wrong with the upstream; the next attempt waits for room.`;
    case 'spool_busy':
      return $localize`:@@downloads.why.spool-busy:The space for downloads in progress is full; the next attempt waits for room.`;
    case 'preempted':
      return $localize`:@@downloads.why.preempted:A client's fetch took the repository's place for downloads ahead; the download goes on with its next attempt.`;
    case 'database_timeout':
      return $localize`:@@downloads.why.database:The database answered too slowly. A later attempt may succeed.`;
    case 'repository_busy':
      return $localize`:@@downloads.why.repository-busy:Quader was busy with the repository at that moment, so the file was not stored. Nothing is wrong with the upstream; a later attempt may succeed.`;
    default:
      return null;
  }
}

/** The waits of `serviceSentence`, and an open circuit, as the row's last attempt ends with them: without the next attempt. */
function lastWaitSentence(f: Pick<RemoteDownloadFailure, 'class' | 'code'>): string | null {
  switch (f.code) {
    case 'upstream_paced':
      return $localize`:@@downloads.why.last.paced:The repository's settings limit how many requests a minute it sends its upstream, and none was free.`;
    case 'preempted':
      return $localize`:@@downloads.why.last.preempted:A client's fetch took the repository's place for downloads ahead.`;
    case 'upstream_pause':
      return $localize`:@@downloads.why.last.pause:The upstream asked Quader to wait before it asks again, so nothing was sent.`;
    case 'server_busy':
      return $localize`:@@downloads.why.last.server-busy:This server had no memory free to read the file, so nothing was stored. Nothing is wrong with the upstream.`;
    case 'spool_busy':
      return $localize`:@@downloads.why.last.spool-busy:The space for downloads in progress is full.`;
    case 'circuit_open':
    case 'upstream_assumed_offline':
      return $localize`:@@downloads.why.last.circuit:The upstream failed several times in a row and counts as unavailable for a while.`;
    default:
      return null;
  }
}

/** A bulk's own ends: an upstream without sub-sections, a server without the lists, the bulk's bounds, a model nobody looked up. */
export function bulkSentence(code: string): string | null {
  switch (code) {
    case 'catalogue_not_offered':
      return $localize`:@@downloads.why.no-sections:The upstream of this repository lists no sub-sections, so a sub-section cannot be downloaded. Download its packages one by one.`;
    case 'catalogue_unavailable':
      return $localize`:@@downloads.why.no-catalogue:This server cannot read the upstream's lists for a bulk download. Start it again; if it fails again, an administrator finds the cause in the server's log.`;
    case 'bulk_max_versions':
      return $localize`:@@downloads.why.bulk-versions:The bulk download queued as many versions as its limit allows and adds no more.`;
    case 'bulk_max_bytes':
      return $localize`:@@downloads.why.bulk-bytes:The announced sizes of the queued versions reach the bulk download's size limit; it adds no more.`;
    case 'bulk_stored_bytes':
      return $localize`:@@downloads.why.bulk-stored:The versions of the bulk download stored as much as its size limit allows; it adds no more.`;
    case 'bulk_quota':
      return $localize`:@@downloads.why.bulk-quota:The project holds its storage quota; the bulk download adds no more.`;
    case 'bulk_capacity':
      return $localize`:@@downloads.why.bulk-capacity:The installation's storage reached its warning level; the bulk download adds no more.`;
    case 'bulk_tags_unlisted':
      return $localize`:@@downloads.why.bulk-unlisted:Nobody has looked this model up yet, so the bulk download took only the tags the repository holds and latest. Look the model up to list its other tags.`;
    default:
      return null;
  }
}

/** The sentence of a class (R-CUR-011): for a code without a sentence of its own, and for one this screen does not know. */
export function classSentence(
  c: RemoteDownloadFailureClass,
  host: string | null,
  retryAfter: number | null,
): ValueText {
  switch (c) {
    case 'upstream_not_found':
      return plain(
        $localize`:@@downloads.why.class.not-found:The upstream does not have this file. Check the package's name and version.`,
      );
    case 'upstream_auth':
      return plain(
        $localize`:@@downloads.why.class.auth:The upstream refused the repository's credentials. A Maintainer or Owner checks them in the repository's settings.`,
      );
    case 'upstream_rate_limited':
      return retryAfter
        ? plain(
            $localize`:@@downloads.why.class.rate-limited-wait:The upstream limits how often Quader may ask it and asked to wait ${retryAfter}:seconds:\u00a0s; the next attempt waits that long.`,
          )
        : plain(
            $localize`:@@downloads.why.class.rate-limited:The upstream limits how often Quader may ask it; the next attempt waits.`,
          );
    case 'upstream_error':
      return plain(
        $localize`:@@downloads.why.class.upstream-error:The upstream answered with an error of its own. A later attempt may succeed.`,
      );
    case 'upstream_unexpected':
      return plain(
        $localize`:@@downloads.why.class.unexpected:The upstream answered in a way Quader does not expect here, so nothing was stored.`,
      );
    case 'upstream_invalid':
      return plain(
        $localize`:@@downloads.why.class.invalid:The upstream answered, but what it sent is not what the format's protocol says, so nothing was stored. Another attempt ends the same until the upstream corrects it.`,
      );
    case 'network':
      return plain(
        $localize`:@@downloads.why.class.network:Quader could not reach the upstream. Check the upstream's address in the repository's settings; an administrator checks the network and the proxy.`,
      );
    case 'tls':
      return host
        ? valueText(
            (h) =>
              $localize`:@@downloads.why.class.tls-host:This installation does not trust the certificate of ${h}:host:. An administrator adds the certificate authority that signed it.`,
            host,
          )
        : plain(
            $localize`:@@downloads.why.class.tls:This installation does not trust the upstream's certificate. An administrator adds the certificate authority that signed it.`,
          );
    case 'egress_denied':
      return host
        ? valueText(
            (h) =>
              $localize`:@@downloads.why.class.egress-host:This installation does not allow requests to ${h}:host:. An administrator decides which addresses Quader may reach.`,
            host,
          )
        : plain(
            $localize`:@@downloads.why.class.egress:This installation does not allow requests to the upstream's address. An administrator decides which addresses Quader may reach.`,
          );
    case 'integrity':
      return plain(
        $localize`:@@downloads.why.class.integrity:The file failed its integrity check, so it was not stored.`,
      );
    case 'content_refused':
      return plain(
        $localize`:@@downloads.why.class.content-refused:Quader does not accept what the upstream sent for this file, so nothing was stored. Asking again changes nothing until the upstream publishes it differently; the technical details say what Quader refused.`,
      );
    case 'gate_refused':
      return plain(
        $localize`:@@downloads.why.class.gate:A check of this repository refused the file before it was fetched.`,
      );
    case 'circuit_open':
      return plain(
        $localize`:@@downloads.why.class.circuit:The upstream failed several times in a row and counts as unavailable for a while; the next attempt waits for it.`,
      );
    case 'bound':
      return plain(
        $localize`:@@downloads.why.class.bound:The download reached a limit of Quader's own, so Quader did not take the rest. What it stored stays.`,
      );
    case 'storage':
      return plain(
        $localize`:@@downloads.why.class.storage:The file could not be stored. A later attempt may succeed.`,
      );
    case 'internal':
      return plain(
        $localize`:@@downloads.why.class.internal:The download failed inside Quader. A later attempt may succeed; if not, an administrator finds the cause in the server's log.`,
      );
    case 'configuration':
      return plain(
        $localize`:@@downloads.why.class.configuration:The repository's own settings stop the request, so nothing was sent. A Maintainer or Owner corrects them in the repository's settings.`,
      );
  }
}

// ---- A failure's details: stages, attempts, facts and the report (R-UI-299, R-CUR-035, R-CUR-036) ----

/** Whose a failure is, in words (R-CUR-034). */
export function failureSideText(side: RemoteDownloadFailureSide): string {
  switch (side) {
    case 'upstream':
      return $localize`:@@downloads.side.upstream:The upstream`;
    case 'connection':
      return $localize`:@@downloads.side.connection:The connection`;
    case 'quader':
      return $localize`:@@downloads.side.quader:Quader`;
  }
}

/**
 * What a row's column **Status** says under its state's badge (R-CUR-018, R-UI-299, Q-UI-2521): its present in one sentence. A row
 * that runs says so (one that was cut: where it goes on, or why it starts again; one that waits for its turn under the remote's pace:
 * that), never an earlier attempt's failure, which stays in its details; a row that waits for another attempt, one whose run ended while it
 * waited for its turn, and a failed row say the last failure's sentence (`failure`, worded by `failureSentence`); a row that waits for its
 * first run, a done row and a cancelled row say that. `limit` is the line of an upstream's limit that holds the queue, which a waiting row says in its place.
 */
export function rowStatus(
  r: Pick<RemoteDownload, 'state' | 'failure' | 'attempts' | 'nextAttemptAt' | 'outcome' | 'index' | 'progress'>,
  limit: string | null = null,
): { readonly failure: RemoteDownloadFailure | null; readonly text: string | null } {
  switch (r.state) {
    case 'running':
      return { failure: null, text: (r.progress && (turnText(r.progress) ?? resumeText(r.progress))) ?? $localize`:@@downloads.status.running:Download in progress…` };
    case 'waiting':
      if (limit !== null) return { failure: null, text: limit };
      if (r.failure && (r.attempts > 0 || awaitsTurn(r))) return { failure: r.failure, text: null };
      return { failure: null, text: $localize`:@@downloads.status.waiting:Waits for its turn.` };
    case 'failed':
      return r.failure ? { failure: r.failure, text: null } : { failure: null, text: $localize`:@@downloads.status.failed:The download failed.` };
    case 'done': {
      if (r.outcome === 'skipped' && packageRenamed(r.failure))
        return { failure: null, text: $localize`:@@downloads.outcome.renamed:Not tried: the upstream has the package under another name now.` };
      const outcome = downloadOutcomeText(r.outcome);
      if (outcome !== '') return { failure: null, text: outcome };
      return {
        failure: null,
        text: r.index ? $localize`:@@downloads.status.index-read:The index is read.` : $localize`:@@downloads.status.done:Downloaded and stored.`,
      };
    }
    case 'cancelled':
      return { failure: null, text: $localize`:@@downloads.status.cancelled:The download was cancelled.` };
  }
}

/** Whether a row waits again because its run ended while it waited for its turn (R-CUR-034 `turn_waits`), which counted no attempt. */
export function awaitsTurn(r: Pick<RemoteDownload, 'state' | 'failure' | 'nextAttemptAt'>): boolean {
  return r.state === 'waiting' && r.nextAttemptAt !== null && r.failure?.retry?.reason === 'turn_waits';
}

/** What the end of such a run says in the place of the attempt's number. */
function uncountedText(): string {
  return $localize`:@@downloads.retry.uncounted:This does not count as an attempt`;
}

/**
 * What a bulk's column **Status** says under its state's badge (R-CUR-018, Q-UI-2553), as `rowStatus` for a row: what happens now while it
 * reads the upstream's list or its downloads run or wait (`limit`, the upstream's limit that holds them, in its place), what went wrong
 * (`failure`) once it failed, a bound stopped it or its package turned out to have another name (R-CUR-011), and how it ended.
 */
export function bulkStatus(
  b: Pick<RemoteDownloadBulk, 'state' | 'failure' | 'rows' | 'versionsQueued'>,
  limit: string | null = null,
): { readonly failure: RemoteDownloadFailure | null; readonly text: string | null } {
  const says = (text: string) => ({ failure: null, text });
  if ((b.state === 'queued' || b.state === 'done') && packageRenamed(b.failure)) return { failure: b.failure, text: null };
  switch (b.state) {
    case 'expanding':
      return says(limit ?? $localize`:@@downloads.bulk.status.expanding:Quader reads the upstream's list.`);
    case 'queued':
      if (limit !== null) return says(limit);
      return says(
        (b.rows['running'] ?? 0) > 0
          ? $localize`:@@downloads.bulk.status.running:Its downloads are in progress.`
          : $localize`:@@downloads.bulk.status.waiting:Its downloads wait for their turn.`,
      );
    case 'done':
      if (b.versionsQueued === 0) return says($localize`:@@downloads.bulk.status.none:No download was queued.`);
      return says(
        (b.rows['failed'] ?? 0) > 0
          ? $localize`:@@downloads.bulk.status.done-failed:Every download has ended, not all of them stored.`
          : $localize`:@@downloads.bulk.status.done:Every download has ended.`,
      );
    case 'cancelled':
      return says($localize`:@@downloads.bulk.status.cancelled:The bulk download was cancelled.`);
    case 'bounded':
      return b.failure ? { failure: b.failure, text: null } : says($localize`:@@downloads.bulk.status.bounded:A bound stopped the bulk download.`);
    case 'failed':
      return b.failure ? { failure: b.failure, text: null } : says($localize`:@@downloads.bulk.status.failed:The bulk download failed.`);
  }
}

/**
 * The attempt under a row's status (R-UI-299, Q-UI-2521): a running row's only where it is a retry ("Attempt 2 of 5"); a waiting row's
 * once it made one, or that its last run was none as it waited for its turn, with the next one's time beside it in the template; a failed
 * row's "Not retried" and why, and a client's failed fetch, which Quader does not retry, none; a done or cancelled row none.
 */
export function rowAttemptText(
  r: Pick<RemoteDownload, 'state' | 'failure' | 'attempts' | 'maxAttempts' | 'nextAttemptAt' | 'origin'>,
): string | null {
  switch (r.state) {
    case 'running':
      return r.attempts > 1 ? attemptOf(r) : null;
    case 'waiting':
      if (awaitsTurn(r)) return uncountedText();
      return r.attempts > 0 ? attemptOf(r) : null;
    case 'failed': {
      const none = r.failure ? notRetriedText(r.failure) : null;
      if (none !== null || r.origin === 'client') return none;
      return r.attempts > 0 ? attemptOf(r) : null;
    }
    default:
      return null;
  }
}

function attemptOf(r: Pick<RemoteDownload, 'attempts' | 'maxAttempts'>): string {
  return $localize`:@@downloads.attempt:Attempt ${formatCount(r.attempts)}:attempt: of ${formatCount(r.maxAttempts)}:max:`;
}

/**
 * What follows a failed attempt, in words (R-UI-299, Q-CUR-312): "Not retried: every attempt would end the same", "Not retried: the
 * attempts are spent"; null where another attempt follows or the failure carries no decision (a client's fetch, which the client's
 * next fetch repeats).
 */
export function notRetriedText(f: Pick<RemoteDownloadFailure, 'retry'>): string | null {
  const r = f.retry;
  if (r?.decision !== 'none') return null;
  return r.reason === 'attempts_spent'
    ? $localize`:@@downloads.retry.spent:Not retried: the attempts are spent`
    : $localize`:@@downloads.retry.repeats:Not retried: every attempt would end the same`;
}

/**
 * The last line of a failure's attempts (R-UI-299): the next attempt and when, the upstream's limit that holds the queue until a time,
 * that a run which waited for its turn was no attempt, or why none follows; null where the failure says nothing of it.
 */
export function followText(
  f: Pick<RemoteDownloadFailure, 'retry'>,
): { readonly text: string; readonly at: string | null } | null {
  const r = f.retry;
  if (!r) return null;
  switch (r.decision) {
    case 'retry':
      return { text: $localize`:@@downloads.retry.next:Next attempt`, at: r.at ?? null };
    case 'held':
      if (r.reason === 'turn_waits')
        return { text: $localize`:@@downloads.retry.turn:This does not count as an attempt; next attempt`, at: r.at ?? null };
      return {
        text: $localize`:@@downloads.retry.held:The upstream's limit holds the queue; next attempt`,
        at: r.at ?? null,
      };
    case 'none':
      return { text: notRetriedText(f)!, at: null };
  }
}

const STAGE_TITLES: Readonly<Record<RemoteDownloadStage['stage'], string>> = {
  plan: $localize`:@@downloads.stage.plan:Name and manifest`,
  gate: $localize`:@@downloads.stage.gate:Admission`,
  transfer: $localize`:@@downloads.stage.transfer:Transfer`,
  verify: $localize`:@@downloads.stage.verify:Verification`,
  store: $localize`:@@downloads.stage.store:Storing`,
};

/** The title of a download's stage (R-CUR-035). */
export function downloadStageTitle(stage: RemoteDownloadStage['stage']): string {
  return STAGE_TITLES[stage];
}

/** Why a stage was skipped, in words; null for a reason of no skip. */
function skippedReason(reason: string | null): string | null {
  switch (reason) {
    case 'client_fetch':
      return $localize`:@@downloads.stage.client-fetch:A client asked for the file itself, so no document was read to name it.`;
    case 'already_stored':
      return $localize`:@@downloads.stage.already-stored:Every file was stored already.`;
    default:
      return null;
  }
}

/** The words of a download's details that are no sentence. */
export const DOWNLOAD_DETAIL_WORDS = {
  filesNamed: $localize`:@@downloads.fact.files-named:Files named`,
  admitted: $localize`:@@downloads.fact.admitted:Files admitted`,
  refused: $localize`:@@downloads.fact.refused:Refused by a gate`,
  bytes: $localize`:@@downloads.fact.bytes-stored:Bytes stored`,
  stored: $localize`:@@downloads.fact.files-stored:Files stored`,
  present: $localize`:@@downloads.fact.present:Already stored`,
  received: $localize`:@@downloads.fact.received:Received`,
  expected: $localize`:@@downloads.fact.expected:Announced`,
  bound: $localize`:@@downloads.fact.bound:Quader's bound`,
  limit: $localize`:@@downloads.fact.limit:The most Quader takes`,
  value: $localize`:@@downloads.fact.value:What the upstream sent`,
  request: $localize`:@@downloads.exchange.request:Request`,
  contentType: $localize`:@@downloads.exchange.content-type:Content type`,
  time: $localize`:@@downloads.exchange.time:Time`,
  answeredBy: $localize`:@@downloads.exchange.answered-by:Answered by`,
  host: $localize`:@@downloads.fact.host:Host`,
  answer: $localize`:@@downloads.exchange.answer:The start of the upstream's answer`,
  queryRemoved: $localize`:@@downloads.exchange.query-removed:Shown without its query, which can carry a credential.`,
  withheld: $localize`:@@downloads.failure.upstream-withheld:The upstream's answer is shown to the repository's Maintainers and Owners.`,
  addressWithheld: $localize`:@@downloads.failure.address-withheld:The address is shown to the repository's Maintainers and Owners and to who reads its settings.`,
  attempts: $localize`:@@downloads.attempts.title:Attempts`,
  attempt: (n: number) =>
    $localize`:@@downloads.attempts.attempt:Attempt ${formatCount(n)}:attempt:`,
  code: $localize`:@@downloads.failure.code:Code`,
  class: $localize`:@@downloads.failure.class:Class`,
  step: $localize`:@@downloads.failure.step:Step`,
  side: $localize`:@@downloads.failure.side:Whose failure`,
  file: $localize`:@@downloads.failure.file:File`,
  address: $localize`:@@downloads.failure.address:Address`,
  status: $localize`:@@downloads.failure.status:Upstream status`,
  job: $localize`:@@downloads.failure.job:Job`,
  trace: $localize`:@@downloads.failure.trace:Trace ID`,
  copyTrace: $localize`:@@downloads.failure.copy-trace:Copy trace ID`,
  traceNote: $localize`:@@downloads.failure.trace-note:An administrator finds every log line of this attempt by this ID.`,
  copyFile: $localize`:@@downloads.failure.copy-file:Copy the file's path`,
  stages: $localize`:@@downloads.report.stages:Stages`,
  facts: $localize`:@@downloads.report.facts:Facts`,
} as const;

/** "1.2 MiB of 2.1 GiB", "1.2 MiB", or the announced bytes alone; null for neither. */
export function receivedText(received: number | null, expected: number | null): string | null {
  if (received !== null && expected !== null) {
    return $localize`:@@downloads.fact.received-of:${formatSize(received)}:received: of ${formatSize(expected)}:expected:`;
  }
  if (received !== null) return formatSize(received);
  return null;
}

/**
 * The stages of a failed download in the tab's words, for `<quader-stages>` (R-UI-299, Q-UI-2460): each stage's title and state, a
 * skipped one's reason, the failed one's reason as the failure's sentence, what each learned from the row's counters, and the failed
 * one's exchange with the upstream's answer folded under **Technical details** with the server's sentence. A fact the screen shows in
 * the failure's facts (the file, with its copy action) stands there alone.
 */
export function downloadStageRows(f: RemoteDownloadFailure, locale: string): readonly StageRow[] {
  return (f.stages ?? []).map((s) => {
    const failed = s.state === 'failed';
    const skipped = s.state === 'skipped' ? skippedReason(s.reason) : null;
    return {
      name: s.stage,
      title: downloadStageTitle(s.stage),
      state: s.state,
      stateText: stateText(s.state),
      time: null,
      reason: failed ? failureSentence(f) : skipped === null ? null : plain(skipped),
      facts: stageFacts(s.facts),
      detail: failed ? f.detail : null,
      exchange: failed ? exchangeFacts(s.exchange ?? null, f, locale) : null,
    };
  });
}

/** The stages of one request to the upstream, as `requestStageRows` composes them (Q-UI-2490). */
export type RequestStage = 'connection' | 'answer' | 'content';

const REQUEST_STAGE_TITLES: Readonly<Record<RequestStage, string>> = {
  connection: $localize`:@@downloads.request-stage.connection:Connection to the upstream`,
  answer: $localize`:@@downloads.request-stage.answer:Request and answer`,
  content: $localize`:@@downloads.request-stage.content:What the upstream sent`,
};

/**
 * The stage of one request a failure broke (Q-UI-2490), from its step and whose it is: the name, the connection and TLS are the
 * connection's, and so is a request Quader did not send (a remote's own settings, the circuit); a request without an answer, a status and
 * a body cut short are the answer's; a document the format cannot read or a file that does not verify is the content's. A failure of
 * no request (Quader's plan, its gate, its storage) is the content's only where an answer came; null otherwise: no stage is told that
 * the failure does not show.
 */
export function failedRequestStage(
  f: Pick<RemoteDownloadFailure, 'step' | 'side' | 'status' | 'exchanges'>,
): RequestStage | null {
  switch (f.step) {
    case 'resolve':
    case 'connect':
    case 'tls':
      return 'connection';
    case 'request':
      return f.side === 'quader' ? 'connection' : 'answer';
    case 'status':
    case 'body':
      return 'answer';
    case 'parse':
    case 'verify':
      return 'content';
    default: {
      const answered =
        !!f.status || (f.exchanges ?? []).some((x) => x.status !== null && x.status > 0);
      return answered ? 'content' : null;
    }
  }
}

/**
 * The stages of a failure that the API answers without them (a download's preview, a mirror's package; R-CUR-036, Q-REPO-699), in the
 * tab's words for `<quader-stages>` (R-UI-299, Q-UI-2490): the one request the failure is of, as connection, request and answer, and what
 * the upstream sent. Those before the failed one passed (the connection with its host, the answer with its status), the failed one says
 * the failure's sentence, its facts (the bytes, Quader's bound) and folds the attempt's last exchange; those after it were not reached.
 * Nothing is counted that the failure does not hold: no files, no bytes stored. Empty where the failure names no stage of a request.
 */
export function requestStageRows(f: RemoteDownloadFailure, locale: string): readonly StageRow[] {
  const failed = failedRequestStage(f);
  if (failed === null) return [];
  const w = DOWNLOAD_DETAIL_WORDS;
  const order: readonly RequestStage[] = ['connection', 'answer', 'content'];
  const at = order.indexOf(failed);
  const exchanges = f.exchanges ?? [];
  const host =
    failureHost(f.address ?? exchanges.at(-1)?.address ?? null) ?? f.upstreamName ?? null;
  return order.map((name, i) => {
    const state = i < at ? 'passed' : i === at ? 'failed' : 'not_reached';
    const facts: StageFact[] = [];
    if (state === 'passed' && name === 'connection' && host)
      facts.push({ label: w.host, text: host, kind: 'code' });
    if (state === 'passed' && name === 'answer' && f.status)
      facts.push({ label: FAILURE_WORDS.status, text: exchangeStatus(f.status), kind: 'word' });
    if (state === 'failed') facts.push(...stageFacts(failedFactsOf(f)));
    return {
      name,
      title: REQUEST_STAGE_TITLES[name],
      state,
      stateText: stateText(state),
      time: null,
      reason: state === 'failed' ? failureSentence(f) : null,
      facts,
      detail: state === 'failed' ? f.detail : null,
      exchange: state === 'failed' ? exchangeFacts(exchanges.at(-1) ?? null, f, locale) : null,
    };
  });
}

/** What a failure itself measured, in the names a stage's facts have: the bytes received of those announced, and the bound. */
function failedFactsOf(
  f: RemoteDownloadFailure,
): { readonly name: string; readonly value: string }[] {
  const out: { name: string; value: string }[] = [];
  if (f.received) out.push({ name: 'received', value: String(f.received) });
  if (f.expected) out.push({ name: 'expected', value: String(f.expected) });
  if (f.bound) {
    out.push(
      { name: 'bound', value: f.bound.key },
      { name: 'limit', value: String(f.bound.limit) },
      { name: 'value', value: String(f.bound.value) },
    );
  }
  return out;
}

/** What follows a failure in its place's words: the line under the attempts, with the time where one is said. */
export interface FollowLine {
  readonly text: string;
  readonly at: string | null;
}

/**
 * What a mirror's pass does with a failed package (R-REPO-053, R-REPO-086, Q-REPO-697): a package of an earlier pass that the pass in
 * progress takes again, the attempt this pass still makes, or not retried in this pass and why; the next pass tries it again. Null where
 * the failure says nothing of it.
 */
export function mirrorFollow(m: {
  readonly attempts: number;
  readonly permanent: boolean;
  readonly failure: Pick<RemoteDownloadFailure, 'retry'>;
}): FollowLine | null {
  const r = m.failure.retry;
  if (m.attempts === 0) {
    return {
      text: $localize`:@@mirror.failures.earlier-pass:Failed in an earlier pass; the pass in progress tries it again`,
      at: null,
    };
  }
  if (m.permanent || (r?.decision === 'none' && r.reason === 'repeats')) {
    return {
      text: $localize`:@@mirror.failures.repeats:Not retried in this pass: every attempt would end the same. The next pass tries it again`,
      at: null,
    };
  }
  if (r?.decision === 'none') {
    return {
      text: $localize`:@@mirror.failures.spent:Not retried in this pass: its attempts are spent. The next pass tries it again`,
      at: null,
    };
  }
  if (r?.decision === 'retry' || r?.decision === 'held') {
    return { text: $localize`:@@mirror.failures.retry:This pass tries it again`, at: r.at ?? null };
  }
  return null;
}

/** What a stage learned, in words: the counts as counts, the bytes as a size, the bound's name as data. */
function stageFacts(
  facts: readonly { readonly name: string; readonly value: string }[],
): readonly StageFact[] {
  const w = DOWNLOAD_DETAIL_WORDS;
  const by = new Map(facts.map((f) => [f.name, f.value]));
  const n = (name: string): number | null => (by.has(name) ? Number(by.get(name)) : null);
  const out: StageFact[] = [];
  const count = (label: string, name: string): void => {
    const v = n(name);
    if (v !== null) out.push({ label, text: formatCount(v), kind: 'word' });
  };
  count(w.filesNamed, 'files');
  count(w.admitted, 'admitted');
  count(w.refused, 'refused');
  const bytes = n('bytes');
  if (bytes !== null) out.push({ label: w.bytes, text: formatSize(bytes), kind: 'word' });
  count(w.stored, 'stored');
  count(w.present, 'present');
  const received = receivedText(n('received'), n('expected'));
  if (received !== null) out.push({ label: w.received, text: received, kind: 'word' });
  else if (n('expected') !== null)
    out.push({ label: w.expected, text: formatSize(n('expected')!), kind: 'word' });
  const bound = by.get('bound');
  if (bound !== undefined)
    out.push({ label: w.bound, text: boundWords(bound) ?? bound, kind: 'word' });
  const limit = n('limit');
  const value = n('value');
  if (bound !== undefined && limit !== null && value !== null) {
    const b = { key: bound as RemoteDownloadBoundKey, limit, value };
    out.push({ label: w.limit, text: limitText(b), kind: 'word' });
    // The time a read took is nothing the upstream sent, and it ended at the limit.
    if (b.key !== 'read_seconds') out.push({ label: w.value, text: reachedText(b), kind: 'word' });
  }
  return out;
}

/**
 * The failed stage's exchange, folded (R-UI-299): the request without its query, the status with its reason phrase, the content type,
 * the bytes received of how many, the time and the host that answered; then the upstream's answer as text, or the line that says who
 * reads it where the API withholds it (R-CUR-036). Null where there is none of these.
 */
function exchangeFacts(
  ex: RemoteDownloadExchange | null,
  f: RemoteDownloadFailure,
  locale: string,
): readonly StageFact[] | null {
  const w = DOWNLOAD_DETAIL_WORDS;
  const out: StageFact[] = [];
  if (ex) {
    out.push(
      ex.address
        ? {
            label: w.request,
            text: `${ex.method} ${ex.address}`,
            kind: 'code',
            note: w.queryRemoved,
          }
        : { label: w.request, text: ex.method, kind: 'code', note: w.addressWithheld },
      { label: FAILURE_WORDS.status, text: exchangeStatus(ex.status), kind: 'word' },
    );
    if (ex.contentType) out.push({ label: w.contentType, text: ex.contentType, kind: 'code' });
    const received = receivedText(ex.received, ex.expected);
    if (received !== null) out.push({ label: w.received, text: received, kind: 'word' });
    out.push({ label: w.time, text: durationText(ex.ms, locale), kind: 'word' });
    if (ex.answeredHost) out.push({ label: w.answeredBy, text: ex.answeredHost, kind: 'code' });
  }
  if (f.excerpt) out.push({ label: w.answer, text: f.excerpt, kind: 'raw' });
  else if (f.upstreamWithheld) out.push({ label: w.answer, text: w.withheld, kind: 'muted' });
  return out.length > 0 ? out : null;
}

/** One attempt as the list of attempts shows it: its number (none for a client's fetch), its time, its class and its status. */
export interface AttemptLine {
  readonly attempt: number | null;
  readonly at: string;
  readonly classText: string;
  readonly status: string | null;
  /** Where the attempt went on in the file that failed, or why it started that file again; null for one read from its first byte. */
  readonly start: string | null;
}

/** "Continued at 12.5 GiB", or that the attempt started the file again and why (storage.md R-STOR-118); null for neither. */
export function attemptStart(a: Pick<RemoteDownloadFailure, 'continuedFrom' | 'restarted'>): string | null {
  if (a.restarted) return restartText(a.restarted);
  return a.continuedFrom ? $localize`:@@downloads.attempt.continued:Continued at ${formatSize(a.continuedFrom)}:bytes:` : null;
}

/** The failure's attempt and the attempts before it, newest first (R-CUR-035); a client's fetches are told apart by their times (Q-CUR-321). */
export function attemptLines(f: RemoteDownloadFailure, client: boolean): readonly AttemptLine[] {
  const line = (
    a: Pick<RemoteDownloadFailure, 'attempt' | 'at' | 'class' | 'code' | 'status' | 'continuedFrom' | 'restarted'>,
  ): AttemptLine => ({
    attempt: client || a.attempt <= 0 ? null : a.attempt,
    at: a.at,
    classText: failureLabel(a),
    status: a.status ? exchangeStatus(a.status) : null,
    start: attemptStart(a),
  });
  return [line(f), ...(f.earlier ?? []).map(line)];
}

/** What the report of a failure holds besides the failure: the row's subject, origin and state, and the stages in the tab's words. */
export interface DownloadReportOf {
  readonly subject: string;
  readonly origin: string | null;
  readonly state: string;
  readonly failure: RemoteDownloadFailure;
  readonly stages: readonly StageRow[];
  readonly client: boolean;
}

/**
 * The plain text **Copy report** copies for an administrator's ticket (R-UI-299, R-UI-214): the row, the sentence, the stages with
 * their facts and the folded exchange, the attempts with what follows, and the facts with the trace ID; only what this reader was
 * answered. Times in the reader's form with ISO 8601 after them (Q-UI-1564).
 */
export function downloadReport(r: DownloadReportOf, at: Date, locale: string): string {
  const w = DOWNLOAD_DETAIL_WORDS;
  const f = r.failure;
  const time = (t: string): string =>
    `${timeText(new Date(t), locale)} (${new Date(t).toISOString()})`;
  const lines = [
    r.subject,
    [r.origin, r.state].filter((x) => !!x).join(' · '),
    plainText(failureSentence(f)),
  ];
  lines.push(`${FAILURE_WORDS.time}: ${timeText(at, locale)} (${at.toISOString()})`);
  if (r.stages.length > 0) lines.push('', ...stageReportLines(r.stages));
  lines.push('', w.attempts);
  for (const a of attemptLines(f, r.client)) {
    const head = a.attempt === null ? time(a.at) : `${w.attempt(a.attempt)}, ${time(a.at)}`;
    lines.push(`- ${[head, a.classText, a.status, a.start].filter((x) => !!x).join(' · ')}`);
  }
  const follow = followText(f);
  if (follow) lines.push(follow.at ? `${follow.text}: ${time(follow.at)}` : follow.text);
  lines.push('', w.facts);
  for (const [label, value] of failureFacts(f)) lines.push(`${label}: ${value}`);
  if (r.stages.length === 0) {
    if (f.excerpt) lines.push(`${w.answer}:`, ...f.excerpt.split('\n').map((l) => `  ${l}`));
    else if (f.upstreamWithheld) lines.push(`${w.answer}: ${w.withheld}`);
  }
  lines.push(`${FAILURE_WORDS.serverMessage}: ${f.detail}`);
  return lines.join('\n');
}

/** The stages as **Copy report** writes them: each with its state, its reason, its facts and its folded exchange. */
export function stageReportLines(stages: readonly StageRow[]): string[] {
  const lines = [DOWNLOAD_DETAIL_WORDS.stages];
  stages.forEach((s, i) => {
    lines.push(`${i + 1}. ${s.title}: ${s.stateText}`);
    if (s.reason) lines.push(`   ${CONNECTION_TEST_WORDS.reason}: ${plainText(s.reason)}`);
    for (const x of [...s.facts, ...(s.exchange ?? [])]) {
      if (x.kind === 'raw')
        lines.push(`   ${x.label}:`, ...x.text.split('\n').map((l) => `     ${l}`));
      else lines.push(`   ${x.label}: ${x.text}`);
    }
  });
  return lines;
}

/**
 * The failure a problem carries as its extension `failure` (a download's or a sync's preview whose upstream could not be read,
 * R-CUR-036), in the queue's form; null for a problem without one.
 */
export function problemFailure(
  problem: Readonly<Record<string, unknown>> | null | undefined,
): RemoteDownloadFailure | null {
  const f = problem?.['failure'];
  if (typeof f !== 'object' || f === null) return null;
  const o = f as Record<string, unknown>;
  return typeof o['class'] === 'string' &&
    typeof o['code'] === 'string' &&
    typeof o['step'] === 'string' &&
    typeof o['side'] === 'string'
    ? (f as RemoteDownloadFailure)
    : null;
}

/** The failure's facts as label and value, in the order the tab lists them: what a script filters on, the file, the IDs. */
export function failureFacts(f: RemoteDownloadFailure): readonly (readonly [string, string])[] {
  const w = DOWNLOAD_DETAIL_WORDS;
  const out: (readonly [string, string])[] = [
    [w.code, f.code],
    [w.class, `${failureLabel(f)} (${f.class})`],
    [w.step, `${failureStepText(f.step)} (${f.step})`],
    [w.side, `${failureSideText(f.side)} (${f.side})`],
  ];
  if (f.file) out.push([w.file, f.file]);
  if (f.address) out.push([w.address, f.address]);
  else if (f.addressWithheld) out.push([w.address, w.addressWithheld]);
  if (f.status) out.push([w.status, exchangeStatus(f.status)]);
  if (f.job) out.push([w.job, f.job]);
  if (f.trace) out.push([w.trace, f.trace]);
  return out;
}

/**
 * The sentence of a repository's interval of syncs (R-CUR-027, Q-CUR-242), in words a person reads: "every hour", "every 6 hours",
 * "every day". A sentence of its own per unit, so that no number word is put into another language's sentence (Q-UI-1219).
 */
export function syncIntervalSentence(seconds: number): string {
  const days = seconds / 86_400;
  const hours = seconds / 3_600;
  const minutes = Math.max(1, Math.round(seconds / 60));
  if (Number.isInteger(days)) {
    return days === 1
      ? $localize`:@@sync.interval.day:Quader downloads what is new every day, the interval of this repository.`
      : $localize`:@@sync.interval.days:Quader downloads what is new every ${days}:count:\u00a0days, the interval of this repository.`;
  }
  if (Number.isInteger(hours)) {
    return hours === 1
      ? $localize`:@@sync.interval.hour:Quader downloads what is new every hour, the interval of this repository.`
      : $localize`:@@sync.interval.hours:Quader downloads what is new every ${hours}:count:\u00a0hours, the interval of this repository.`;
  }
  return $localize`:@@sync.interval.minutes:Quader downloads what is new every ${minutes}:count:\u00a0minutes, the interval of this repository.`;
}
