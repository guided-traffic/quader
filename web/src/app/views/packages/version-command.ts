import { inject } from '@angular/core';
import { PackageReads } from '../../api/package-reads';
import { PackageVersion } from '../../api/packages-api';
import { repositoryOfContent } from '../../api/refs';
import { setupCommands } from '../../core/project-links';
import { SystemClients } from '../../core/system-clients';
import { CLAMAV_KEY, isSystemRepositoryName, systemClientSentence, upstreamKeyOf, upstreamName } from '../../core/upstream-project';
import { clientsOf } from '../../features/setup/clients';
import { roleFacts } from './ansible-role';
import { CLAMAV_FORMAT } from './clamav-definitions';
import { hubId, hubKind } from './model-commit';
import { ValueText, joinValueTexts, valueText } from '../../shared/value-list';

/** The qualified name of the repository of ClamAV's definitions (R-REPO-075). */
const CLAMAV_REF = upstreamName(CLAMAV_KEY);

/**
 * What the head of a version's page offers for a client (R-UI-009, R-UI-111, Q-UI-1241):
 *
 * - `menu`: the verb's button with the panel of the clients' commands (`<quader-client-command-menu>`), through the repositories a
 *   client can take the version from, `repository` first;
 * - `clamav`: a version of the ClamAV definitions while ClamAV definition updates is on (R-UI-194): no command per version, since a
 *   ClamAV installation always takes the version in use; **Set up client** of `upstream/clamav` with freshclam, and the note why;
 * - `note`: no button, one sentence why no client can install the version: it is held only by remotes whose rules do not deliver it
 *   (R-CUR-014, Q-UI-1260), only by repositories whose gate refuses its download (Q-UI-1875), only by disabled repositories
 *   (Q-UI-965) or only by system repositories of the project `upstream`, which answer every client 404 (R-UI-193, Q-UI-898, Q-UI-899);
 * - `none`: a format without clients: nothing.
 *
 * No command that would fail is offered.
 */
export type VersionCommand =
  | { readonly kind: 'menu'; readonly repository: string; readonly repositories: readonly string[] }
  | { readonly kind: 'clamav'; readonly setup: readonly string[] }
  | { readonly kind: 'note'; readonly note: ValueText; readonly cause: 'undelivered' | 'disabled' | 'system' | 'refused' | 'blocked' }
  | { readonly kind: 'none' };

/**
 * The repositories whose gate refuses the download of a file of the version (the malware scan's, R-MAL-024, or the signature gate,
 * R-SIG-074), named by the files' content routes, the one place a file names the repository that holds it.
 */
function refusingRepositories(version: PackageVersion): ReadonlySet<string> {
  const out = new Set<string>();
  for (const f of version.files) {
    if (f.malware?.refused !== true && f.signatures?.refused !== true) continue;
    const r = repositoryOfContent(f.contentUrl);
    if (r) out.add(r);
  }
  return out;
}

/**
 * Whether a client's install through `key` would be refused (Q-UI-1875): a repository that holds the version and refuses a file of
 * it; a virtual one once every repository that holds the version refuses it, since its members resolve to those.
 */
function refusedThrough(version: PackageVersion, refusing: ReadonlySet<string>, key: string, cls: string): boolean {
  if (refusing.size === 0) return false;
  if (cls !== 'virtual') return refusing.has(key);
  const holders = new Set(version.files.map((f) => repositoryOfContent(f.contentUrl)).filter((r): r is string => r !== null));
  return [...holders].every((r) => refusing.has(r));
}

/**
 * The repositories a client can install the version through: every one the version is available through (not disabled, nor a
 * virtual one that reaches it only through disabled members, Q-UI-965) but a system repository of the project `upstream`, which
 * answers every client 404 (R-UI-193, Q-UI-898), and one whose gate refuses the version's download (Q-UI-1875); `upstream/clamav`
 * only while its switch is on (`clamavClosed` false, Q-UI-908). A virtual repository that contains the version comes first, then the
 * first local one, then the others in the answer's order.
 */
export function clientRepositories(version: PackageVersion, clamavClosed: boolean): readonly string[] {
  const refusing = refusingRepositories(version);
  const usable = version.repositories.filter(
    (r) =>
      r.available &&
      (!isSystemRepositoryName(r.key) || (r.key === CLAMAV_REF && !clamavClosed)) &&
      !refusedThrough(version, refusing, r.key, r.class),
  );
  const first = usable.find((r) => r.class === 'virtual') ?? usable.find((r) => r.class === 'local') ?? usable[0];
  return first ? [first.key, ...usable.filter((r) => r !== first).map((r) => r.key)] : [];
}

/** What the head of the version's page offers a client, by the format, the repositories that hold the version and the ClamAV switch. */
export function versionCommand(format: string, version: PackageVersion, clamavClosed: boolean): VersionCommand {
  if (clientsOf(format).length === 0) return { kind: 'none' };
  const repositories = clientRepositories(version, clamavClosed);
  if (format === CLAMAV_FORMAT && repositories.length > 0) {
    const setup = setupCommands(CLAMAV_REF, true);
    return setup ? { kind: 'clamav', setup } : { kind: 'none' };
  }
  if (repositories.length > 0) return { kind: 'menu', repository: repositories[0]!, repositories };
  // Refused by a gate in every repository that serves it: the banners below say why for each (Q-UI-1875).
  if (refusingRepositories(version).size > 0) {
    return {
      kind: 'note',
      cause: 'refused',
      note: valueText(() => $localize`:@@pkg.install.refused:Every repository that holds this version refuses its download: the notes below say why.`),
    };
  }
  // Held by remotes whose rules do not deliver it: no command that would be refused; the delivery note below says why for each
  // (R-CUR-014, Q-UI-1260). Such a remote is not disabled.
  if (version.repositories.some((r) => r.unavailableReason !== undefined)) {
    return {
      kind: 'note',
      cause: 'undelivered',
      note: valueText(() => $localize`:@@pkg.install.undelivered:No repository delivers this version: the note below says why.`),
    };
  }
  const keys = version.repositories
    .filter((r) => !r.available && r.class !== 'virtual' && !isSystemRepositoryName(r.key))
    .map((r) => r.key);
  if (keys.length === 1) {
    return {
      kind: 'note',
      cause: 'disabled',
      note: valueText((key) => $localize`:@@pkg.install.disabled-note:The repository ${key}:repository: is disabled: nobody can install this version until it is enabled again.`, keys[0]!),
    };
  }
  if (keys.length > 1) {
    return {
      kind: 'note',
      cause: 'disabled',
      note: valueText(
        (list) =>
          $localize`:@@pkg.install.disabled-note-many:The repositories ${list}:repositories: are disabled: nobody can install this version until one of them is enabled again.`,
        joinValueTexts(
          keys.map((k) => valueText((v) => v, k)),
          ', ',
        ),
      ),
    };
  }
  const held = version.repositories[0];
  return held ? { kind: 'note', cause: 'system', note: valueText(() => systemClientSentence(upstreamKeyOf(held.key), 'version')) } : { kind: 'none' };
}

/**
 * The head's command once the version's vulnerability report is read (Q-UI-1882): a repository the report names as blocking the version's
 * download (R-VULN-015, the banner "Blocked in") is left out of the menu, and a virtual repository once every repository that holds the
 * version blocks it, since its members resolve to those. The menu starts again at a virtual repository, else a local one. Where none is
 * left the head has no button and one sentence points to the tab Vulnerabilities, which states each repository's reason (the banner names the
 * repositories alone). Every other command passes unchanged.
 */
export function withoutBlocked(command: VersionCommand, version: PackageVersion, blocked: readonly string[]): VersionCommand {
  if (command.kind !== 'menu' || blocked.length === 0) return command;
  const holders = version.repositories.filter((r) => r.class !== 'virtual' && r.available);
  const everyHolderBlocks = holders.length > 0 && holders.every((r) => blocked.includes(r.key));
  const classOf = (key: string): string | undefined => version.repositories.find((r) => r.key === key)?.class;
  const left = command.repositories.filter((key) => (classOf(key) === 'virtual' ? !everyHolderBlocks : !blocked.includes(key)));
  const first = left.find((k) => classOf(k) === 'virtual') ?? left.find((k) => classOf(k) === 'local') ?? left[0];
  if (first) return { kind: 'menu', repository: first, repositories: [first, ...left.filter((k) => k !== first)] };
  return {
    kind: 'note',
    cause: 'blocked',
    note: valueText(() => $localize`:@@pkg.install.blocked:Every repository that holds this version blocks its download: the tab Vulnerabilities says why.`),
  };
}

/**
 * What a client is offered for one version, the head's rule in one place (R-UI-111, R-UI-269, Q-UI-1634): the command (a menu through
 * the repositories a client can take it from, the note why none can, or ClamAV's Set up client), the name the clients install it by (a
 * role's `role/<id>`, Q-ANS-114, a Hugging Face dataset's Hub ID, the version's name otherwise), its kind (`metadata.kind`: an OCI
 * artifact's, a NuGet package's; `dataset` for a Hugging Face dataset), a
 * model's packaging (`metadata.modelPackaging`, whose clients the panel offers, formats/oci.md R-OCI-050; null for anything that is no
 * model) and an image's digest (`metadata.digest`, the panel's pull by digest, R-OCI-041; null for any other kind).
 */
export interface VersionCommandFacts {
  readonly command: VersionCommand;
  readonly name: string;
  readonly kind: string | null;
  readonly packaging: string | null;
  readonly digest: string | null;
}

/** The facts of `version`'s command, as the head of its page and the panel of a list's row decide them. */
export function versionCommandFacts(version: PackageVersion, clamavClosed: boolean): VersionCommandFacts {
  const k = version.metadata['kind'];
  // A Hugging Face dataset is installed by its Hub ID with the kind dataset, both read from its name (formats/huggingface.md Q-HF-152).
  const kind = typeof k === 'string' ? k : hubKind(version.format, version.name);
  const d = version.metadata['digest'];
  const p = version.metadata['modelPackaging'];
  return {
    command: versionCommand(version.format, version, clamavClosed),
    name: roleFacts(version)?.packageName || hubId(version.format, version.name),
    kind,
    packaging: kind === 'model' && typeof p === 'string' ? p : null,
    digest: kind === 'image' && typeof d === 'string' && d.startsWith('sha256:') ? d : null,
  };
}

/**
 * The reads of a list's rows' commands (R-UI-269, Q-UI-1634): a row of the flat list of packages or of a package's versions knows the
 * version, not whether its holders are disabled, refused by a remote's rules or a system repository, so its panel reads the version's
 * details when it opens and decides with the head's rule. Called in an injection context; it gives one function per version and keeps
 * it, so that a row read again in place (R-UI-213) keeps its panel's answer, and a row whose version changed asks anew.
 */
export function versionCommandReads(): (packageId: string, version: string) => () => Promise<VersionCommandFacts> {
  const reads = inject(PackageReads);
  const clients = inject(SystemClients);
  const made = new Map<string, () => Promise<VersionCommandFacts>>();
  return (packageId, version) => {
    const key = `${packageId}@${version}`;
    let read = made.get(key);
    if (!read) {
      read = async () => {
        const v = await reads.version(packageId, version);
        // ClamAV's definitions answer their clients only while their switch is on (Q-UI-908), as the head's `systemClosed` reads it.
        const clamavClosed = v.format === CLAMAV_FORMAT && !(await clients.served(CLAMAV_REF));
        return versionCommandFacts(v, clamavClosed);
      };
      made.set(key, read);
    }
    return read;
  };
}

/** The note beside the button of a version of the ClamAV definitions (R-UI-194, R-CLAMAV-006). */
export function clamavInstallNote(): string {
  return $localize`:@@clamav.install.note:A ClamAV installation always takes the version in use: point freshclam at Quader once, and it updates by itself.`;
}
