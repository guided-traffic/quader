import {
  CleanupConditions,
  CleanupKeptReason,
  CleanupPatterns,
  CleanupRule,
  CleanupRuleInput,
  CleanupRun,
  CleanupScope,
  CleanupSpec,
} from '../../api/cleanup-api';
import { FormatName, perFormat } from '../../shared/per-format';
import { withoutDirectionMarks } from '../../shared/direction-marks';
import { formatTime, isToday, stampSentence } from '../../shared/time-format';
import { formatSize } from '../packages/format-size';
import { commitName } from '../../views/packages/commit-name';
import { commitTagFact, commitTagName, isCommitTag } from '../../shared/commit-tag';
import { HashFact, revisionFact } from '../../shared/ui/hash-details';

/*
 * The words and the form of the cleanup rules (storage.md R-STOR-037 to R-STOR-042): which conditions a format offers, a rule as
 * plain sentences, the editor's draft and the input it sends, a run's outcome. Pure functions, so the rules are tested without a screen.
 */

/** What a format's versions answer to (R-STOR-038, R-STOR-039, formats.NoVersionLine of the format contract). */
export interface ConditionCaps {
  /** The format has versions: keep the newest, pre-releases, package and version patterns; a format without (generic) has files. */
  readonly versioned: boolean;
  /** The format reads a release line (major, minor, patch): the two order conditions. */
  readonly lines: boolean;
  /** The format has pre-releases. */
  readonly prereleases: boolean;
  /** A version is a series of revisions: keep the newest revisions of each version. */
  readonly revisions?: boolean;
}

/**
 * The formats whose versions have revisions, as the server decides it (`hasRevisions` of internal/cleanup/revisions.go, whose
 * `TestR_STOR_038_TheRuleEditorOffersRevisionsWhereTheServerAcceptsThem` holds this line to it).
 */
const REVISION_FORMATS: readonly string[] = ['conan'];

/**
 * The conditions each format offers, as the server decides them (`checkConditions` of internal/cleanup/validate.go): generic has files,
 * not versions; a format has the release lines exactly when it reads a version's line (formats.VersionLiner), which
 * `TestR_STOR_038_TheRuleEditorOffersTheReleaseLinesTheServerAccepts` of internal/formats/all holds to this table; Debian (the owner's
 * answer "a" to O3 of W-82), the ClamAV definitions, Hugging Face's commits and Ollama's tags have no release line; Debian has no
 * pre-releases, so the condition would select nothing. A key the format enum does not know is offered what every versioned format
 * answers, without the release lines: the server refuses what it cannot answer, and the editor never offers a condition that selects
 * the wrong versions.
 */
const CAPS: Readonly<Record<FormatName, ConditionCaps>> = {
  generic: { versioned: false, lines: false, prereleases: false },
  deb: { versioned: true, lines: false, prereleases: false },
  clamav: { versioned: true, lines: false, prereleases: false },
  npm: { versioned: true, lines: true, prereleases: true },
  nuget: { versioned: true, lines: true, prereleases: true },
  ansible: { versioned: true, lines: true, prereleases: true },
  oci: { versioned: true, lines: true, prereleases: true },
  terraform: { versioned: true, lines: true, prereleases: true },
  // A version is a commit: no release line and no pre-release (formats/huggingface.md R-HF-002).
  huggingface: { versioned: true, lines: false, prereleases: false },
  // A version is a tag, which names a size and a quantization, not a release (formats/ollama.md Q-OLL-17).
  ollama: { versioned: true, lines: false, prereleases: false },
  // PEP 440 versions have pre-releases and a release line (formats/pypi.md R-PYPI-004).
  pypi: { versioned: true, lines: true, prereleases: true },
  // SemVer 2 has pre-releases and a release line (formats/helm.md R-HELM-004).
  helm: { versioned: true, lines: true, prereleases: true },
  // Semantic versions have pre-releases, and a pseudo-version is one, and a release line (formats/go.md R-GO-020).
  go: { versioned: true, lines: true, prereleases: true },
  // Maven's order has pre-releases, every snapshot version among them, and a release line (formats/maven.md R-MVN-004); a generic
  // repository whose module layout is maven takes these (capsOfRepository).
  maven: { versioned: true, lines: true, prereleases: true },
  // apk installs the highest version an index lists, so it has no pre-releases (formats/alpine.md Q-APK-28); its leading numbers are the
  // upstream's free text (2024a, a date), so it has no release line, as Debian has none (Q-APK-57).
  apk: { versioned: true, lines: false, prereleases: false },
  // conda installs the highest version a spec allows, an rc or a dev one included, so it has no pre-releases; its release line is the
  // first three numbers after the epoch (formats/conda.md R-CONDA-003, Q-CONDA-60).
  conda: { versioned: true, lines: true, prereleases: false },
  // dnf installs the highest version the metadata list, so RPM has no pre-releases (a tilde only sorts a version lower); its release
  // line is the leading numbers of the version in its epoch (formats/rpm.md R-RPM-028, Q-RPM-82).
  rpm: { versioned: true, lines: true, prereleases: false },
  // SemVer 2 has pre-releases (formats/cargo.md R-CARGO-005) and one release line read as npm's, a major of 0 included
  // (formats/cargo.md R-CARGO-024, Q-CARGO-58).
  cargo: { versioned: true, lines: true, prereleases: true },
  // Composer's stabilities RC, beta, alpha and dev are pre-releases (formats/composer.md R-COMPOSER-004); one release line of the
  // normalized version's numbers, a dev branch a line of its own (formats/composer.md R-COMPOSER-026).
  composer: { versioned: true, lines: true, prereleases: true },
  // A version with a letter is a pre-release (formats/rubygems.md R-GEMS-003); one release line, the first three numbers of the release
  // (formats/rubygems.md R-GEMS-025).
  rubygems: { versioned: true, lines: true, prereleases: true },
  // A version with a pre-release part is a pre-release (formats/pub.md R-PUB-003); one release line per package, the three numbers of the
  // version, a pre-release in its release's line (formats/pub.md R-PUB-021).
  pub: { versioned: true, lines: true, prereleases: true },
  // The first three numbers of the main part, a user and a channel a line of their own; a version with a pre-release part is a
  // pre-release (formats/conan.md R-CONAN-004, R-CONAN-027).
  conan: { versioned: true, lines: true, prereleases: true },
  // R has no pre-release (formats/cran.md R-CRAN-003); one release line per package, the first three numbers of the version whatever
  // separates them (formats/cran.md R-CRAN-025).
  cran: { versioned: true, lines: true, prereleases: false },
  // A version with a SemVer pre-release part is a pre-release; Open VSX's pre-release flag is another fact (formats/vsx.md R-VSX-003).
  // The format reads no release line.
  vsx: { versioned: true, lines: false, prereleases: true },
  // A version with a SemVer pre-release part is a pre-release (formats/hex.md R-HEX-003); one release line per package, the three numbers
  // of the version, a pre-release in its release's line (formats/hex.md R-HEX-024).
  hex: { versioned: true, lines: true, prereleases: true },
};

export function capsOf(format: string): ConditionCaps {
  const caps = perFormat(CAPS, format, { versioned: true, lines: false, prereleases: true });
  return REVISION_FORMATS.includes(format) ? { ...caps, revisions: true } : caps;
}

/**
 * What a repository's own rule offers: its format's conditions, and in a generic repository whose module layout is `maven` the versions
 * of its modules, as a Maven repository's (formats/generic.md R-GENERIC-012). Its unit stays the file: a run counts the files it takes.
 */
export function capsOfRepository(format: string, moduleLayout?: string | null): ConditionCaps {
  return format === 'generic' && moduleLayout === 'maven' ? capsOf('maven') : capsOf(format);
}

/** What every one of several formats answers to: an instance-wide rule offers a condition only where each of its formats does. */
export function capsOfAll(formats: readonly string[]): ConditionCaps {
  if (formats.length === 0) return { versioned: true, lines: true, prereleases: true };
  const all = formats.map(capsOf);
  return {
    versioned: all.every((c) => c.versioned),
    lines: all.every((c) => c.lines),
    prereleases: all.every((c) => c.prereleases),
    ...(all.every((c) => c.revisions) ? { revisions: true } : {}),
  };
}

/**
 * What a rule's unit is called: an image's tag (OCI), a model's tag (Ollama, whose screens name a model by its tags, formats/ollama.md
 * R-OLL-018; api-and-ui.md Q-UI-2151), a file (a format without versions), a revision (a rule that keeps the newest revisions of each
 * version, formats/conan.md Q-CONAN-10510), else a version.
 */
export type CleanupUnit = 'version' | 'revision' | 'tag' | 'model-tag' | 'file';

export function unitOf(formats: readonly string[], conditions?: CleanupConditions): CleanupUnit {
  if (conditions?.keepNewestRevisions) return 'revision';
  if (formats.length === 1 && formats[0] === 'oci') return 'tag';
  if (formats.length === 1 && formats[0] === 'ollama') return 'model-tag';
  if (formats.length > 0 && formats.every((f) => !capsOf(f).versioned)) return 'file';
  return 'version';
}

/** The heading of the column that names a unit's package: the image, the model, the file or the package. */
export function packageColumn(unit: CleanupUnit): string {
  switch (unit) {
    case 'tag':
      return $localize`:@@cleanup.col.image:Image`;
    case 'model-tag':
      return $localize`:@@cleanup.col.model:Model`;
    case 'file':
      return $localize`:@@cleanup.col.file:File`;
    default:
      return $localize`:@@cleanup.col.package:Package`;
  }
}

/** Whether a rule's unit is a tag, an image's or a model's. */
export function isTag(unit: CleanupUnit): boolean {
  return unit === 'tag' || unit === 'model-tag';
}

/** The heading of the column that names a unit's version: a tag or a version (a file has none). */
export function versionColumn(unit: CleanupUnit): string {
  return isTag(unit) ? $localize`:@@cleanup.col.tag:Tag` : $localize`:@@cleanup.col.version:Version`;
}

/** "1 day", "180 days". */
export function daysText(n: number): string {
  const count = n.toLocaleString(locale());
  return n === 1 ? $localize`:@@cleanup.unit.day-one:1\u00a0day` : $localize`:@@cleanup.unit.day-other:${count}:count:\u00a0days`;
}

/** "1 version", "37 versions" (tags, files), with the number in the locale's grouping. */
export function units(n: number, unit: CleanupUnit): string {
  const count = n.toLocaleString(locale());
  switch (unit) {
    case 'tag':
    case 'model-tag':
      return n === 1 ? $localize`:@@cleanup.unit.tag-one:1\u00a0tag` : $localize`:@@cleanup.unit.tag-other:${count}:count:\u00a0tags`;
    case 'file':
      return n === 1 ? $localize`:@@cleanup.unit.file-one:1\u00a0file` : $localize`:@@cleanup.unit.file-other:${count}:count:\u00a0files`;
    case 'revision':
      return n === 1 ? $localize`:@@cleanup.unit.revision-one:1\u00a0revision` : $localize`:@@cleanup.unit.revision-other:${count}:count:\u00a0revisions`;
    default:
      return n === 1 ? $localize`:@@cleanup.unit.version-one:1\u00a0version` : $localize`:@@cleanup.unit.version-other:${count}:count:\u00a0versions`;
  }
}

function locale(): string {
  return (typeof $localize !== 'undefined' && $localize.locale) || 'en-US';
}

// ---- A rule in sentences ---------------------------------------------------------------------------------------------------------

/** The conditions of a rule, one phrase each, in the editor's order. */
export function conditionTexts(c: CleanupConditions, unit: CleanupUnit): string[] {
  const out: string[] = [];
  if (c.notDownloadedForDays) {
    const n = c.notDownloadedForDays;
    const count = n.toLocaleString(locale());
    out.push(
      n === 1
        ? $localize`:@@cleanup.cond.not-downloaded-one:not downloaded for 1\u00a0day`
        : $localize`:@@cleanup.cond.not-downloaded:not downloaded for ${count}:count:\u00a0days`,
    );
  }
  if (c.olderThanDays) {
    const n = c.olderThanDays;
    const count = n.toLocaleString(locale());
    out.push(
      n === 1 ? $localize`:@@cleanup.cond.older-than-one:older than 1\u00a0day` : $localize`:@@cleanup.cond.older-than:older than ${count}:count:\u00a0days`,
    );
  }
  if (c.keepNewest === 1) {
    out.push(
      unit === 'tag'
        ? $localize`:@@cleanup.cond.keep-newest-tags-one:all but the newest tag of each image`
        : unit === 'model-tag'
          ? $localize`:@@cleanup.cond.keep-newest-model-tags-one:all but the newest tag of each model`
          : $localize`:@@cleanup.cond.keep-newest-one:all but the newest version of each package`,
    );
  } else if (c.keepNewest) {
    const n = units(c.keepNewest, unit);
    out.push(
      unit === 'tag'
        ? $localize`:@@cleanup.cond.keep-newest-tags:all but the newest ${n}:units: of each image`
        : unit === 'model-tag'
          ? $localize`:@@cleanup.cond.keep-newest-model-tags:all but the newest ${n}:units: of each model`
          : $localize`:@@cleanup.cond.keep-newest:all but the newest ${n}:units: of each package`,
    );
  }
  if (c.keepNewestRevisions === 1) {
    out.push($localize`:@@cleanup.cond.keep-revisions-one:all but the newest revision of each version`);
  } else if (c.keepNewestRevisions) {
    const n = units(c.keepNewestRevisions, 'revision');
    out.push($localize`:@@cleanup.cond.keep-revisions:all but the newest ${n}:units: of each version`);
  }
  if (c.notInCurrentMajor) out.push($localize`:@@cleanup.cond.not-current-major:not in the current major version`);
  if (c.olderPatchOfOlderMinor) out.push($localize`:@@cleanup.cond.older-patch:older patch levels of older minor versions`);
  if (c.prereleasesOnly) out.push($localize`:@@cleanup.cond.prereleases:pre-releases only`);
  return out;
}

/** What a rule does with what it selects, as the head of its sentence. */
export function actionText(action: CleanupRule['action']): string {
  return action === 'delete'
    ? $localize`:@@cleanup.action.deletes:Deletes`
    : $localize`:@@cleanup.action.schedules:Schedules for deletion`;
}

/** A rule's sentence: "Schedules for deletion: not downloaded for 180 days, all but the newest 5 versions of each package". */
export function ruleSentence(rule: Pick<CleanupRule, 'action' | 'spec'>, unit: CleanupUnit): string {
  return `${actionText(rule.action)}: ${conditionTexts(rule.spec.conditions, unit).join(', ')}`;
}

const DAILY = /^(\d{1,2}) (\d{1,2}) \* \* \*$/;
const WEEKLY = /^(\d{1,2}) (\d{1,2}) \* \* (0|SUN|sun)$/;

/** The time of day of a schedule's minute and hour fields, `02:30`. */
function hhmm(hour: string, minute: string): string {
  return `${hour.padStart(2, '0')}:${minute.padStart(2, '0')}`;
}

/** When a permanent rule runs, in words: every day or every Sunday at a time (UTC), or its expression. */
export function scheduleText(schedule: string | null | undefined): string {
  const s = (schedule ?? '').trim();
  const d = DAILY.exec(s);
  if (d) {
    const at = hhmm(d[2]!, d[1]!);
    return $localize`:@@cleanup.when.daily:Every day at ${at}:time:\u00a0UTC`;
  }
  const w = WEEKLY.exec(s);
  if (w) {
    const at = hhmm(w[2]!, w[1]!);
    return $localize`:@@cleanup.when.weekly:Every Sunday at ${at}:time:\u00a0UTC`;
  }
  return $localize`:@@cleanup.when.custom:On the schedule ${s}:schedule: (UTC)`;
}

/**
 * The words before a permanent rule's next run, "Next run 19.12.2026 02:30", German "Nächster Lauf": the template writes the time as a
 * `<time>` after them, which they case (Q-UI-2419).
 */
export function nextRunWords(): string {
  return $localize`:@@cleanup.next:Next run`;
}

/** When a rule runs: a permanent rule's schedule, a one-time rule's time, or "Once". */
export function whenText(rule: Pick<CleanupRule, 'lifetime' | 'schedule' | 'runAt'>): string {
  if (rule.lifetime === 'permanent') return scheduleText(rule.schedule);
  if (rule.runAt) {
    // "Once, at 19.12.2026 10:00" but "Once, today 10:00", today's word cased by the translation's words before it (Q-UI-2419).
    const now = Date.now();
    const today = isToday(rule.runAt, { now });
    return stampSentence(
      rule.runAt,
      (at) => (today ? $localize`:@@cleanup.when.once-today:Once, ${at}:today:` : $localize`:@@cleanup.when.once-at:Once, at ${at}:time:`),
      { now },
    );
  }
  return $localize`:@@cleanup.when.once:Once`;
}

/**
 * The button that deletes what a rule scheduled, named by the rule's unit (storage.md Q-STOR-804): an image's or a model's tags, a
 * generic repository's files, else versions.
 */
export function executeNowText(unit: CleanupUnit): string {
  if (isTag(unit)) return $localize`:@@cleanup.execute.tags:Delete scheduled tags now`;
  if (unit === 'file') return $localize`:@@cleanup.execute.files:Delete scheduled files now`;
  if (unit === 'revision') return $localize`:@@cleanup.execute.revisions:Delete scheduled revisions now`;
  return $localize`:@@cleanup.execute:Delete scheduled versions now`;
}

/** The note under a rule's scheduled units when it lists only the first 100 of them, in the unit's words. */
export function firstMarksText(unit: CleanupUnit): string {
  if (isTag(unit)) return $localize`:@@cleanup.marks.first-tags:The first 100\u00a0scheduled tags, those scheduled longest ago first.`;
  if (unit === 'file') return $localize`:@@cleanup.marks.first-files:The first 100\u00a0scheduled files, those scheduled longest ago first.`;
  if (unit === 'revision') return $localize`:@@cleanup.marks.first-revisions:The first 100\u00a0scheduled revisions, those scheduled longest ago first.`;
  return $localize`:@@cleanup.marks.first:The first 100\u00a0scheduled versions, those scheduled longest ago first.`;
}

/**
 * What a deletion cannot undo and what it always keeps, in the unit's words (Q-STOR-804): the newest version of every package, the newest tag
 * of every image or model. A generic file has no newest to keep (a module's latest version is a protection of its own, R-STOR-038).
 */
export function deletionFinalText(unit: CleanupUnit): string {
  switch (unit) {
    case 'tag':
      return $localize`:@@cleanup.confirm-delete.final-tags:A deleted tag cannot be brought back from here. The newest tag of every image stays.`;
    case 'model-tag':
      return $localize`:@@cleanup.confirm-delete.final-model-tags:A deleted tag cannot be brought back from here. The newest tag of every model stays.`;
    case 'file':
      return $localize`:@@cleanup.confirm-delete.final-files:A deleted file cannot be brought back from here.`;
    case 'revision':
      return $localize`:@@cleanup.confirm-delete.final-revisions:A deleted revision cannot be brought back from here. The newest revision of every version stays.`;
    default:
      return $localize`:@@cleanup.confirm-delete.final:A deleted version cannot be brought back from here. The newest version of every package stays.`;
  }
}

/** What the deletion of a rule's scheduled units checks again first, in the unit's words (Q-STOR-804). */
export function executeCheckText(key: string, n: string, unit: CleanupUnit): string {
  switch (unit) {
    case 'tag':
      return $localize`:@@cleanup.confirm-execute.text-tags:The rule ${key}:rule: scheduled ${n}:units: for deletion. Each is checked again: one downloaded since it was scheduled, or now the newest of its image, stays.`;
    case 'model-tag':
      return $localize`:@@cleanup.confirm-execute.text-model-tags:The rule ${key}:rule: scheduled ${n}:units: for deletion. Each is checked again: one downloaded since it was scheduled, or now the newest of its model, stays.`;
    case 'file':
      return $localize`:@@cleanup.confirm-execute.text-files:The rule ${key}:rule: scheduled ${n}:units: for deletion. Each is checked again: one downloaded since it was scheduled stays.`;
    case 'revision':
      return $localize`:@@cleanup.confirm-execute.text-revisions:The rule ${key}:rule: scheduled ${n}:units: for deletion. Each is checked again: one downloaded since it was scheduled, or now the newest of its version, stays.`;
    default:
      return $localize`:@@cleanup.confirm-execute.text:The rule ${key}:rule: scheduled ${n}:units: for deletion. Each is checked again: one downloaded since it was scheduled, or now the newest of its package, stays.`;
  }
}

/** When the units a rule scheduled for deletion are deleted; null for a rule that deletes at once. */
export function executeText(rule: Pick<CleanupRule, 'action' | 'execute'>, unit: CleanupUnit): string | null {
  if (rule.action === 'delete') return null;
  const e = rule.execute;
  if (e.mode === 'at' && e.at) {
    // "Deletion on 19.12.2026 10:00" but "Deletion today 10:00", German "Löschung am …", "Löschung heute 10:00 Uhr" (Q-UI-2419).
    const now = Date.now();
    const today = isToday(e.at, { now });
    return stampSentence(
      e.at,
      (at) => (today ? $localize`:@@cleanup.execute.today:Deletion ${at}:today:` : $localize`:@@cleanup.execute.at:Deletion on ${at}:time:`),
      { now },
    );
  }
  if (e.mode === 'afterDays' && e.afterDays) {
    const d = daysText(e.afterDays);
    return $localize`:@@cleanup.execute.after:Deleted ${d}:days: after being scheduled`;
  }
  const button = executeNowText(unit);
  return $localize`:@@cleanup.execute.button:Deleted when someone presses ${button}:button:`;
}

// ---- Runs ------------------------------------------------------------------------------------------------------------------------

/** Whether the deletion pause stopped a run (R-HA-025): its badge says so and its row leads to the pause on Settings › Storage (Q-BAK-130). */
export function stoppedByPause(run: Pick<CleanupRun, 'status' | 'error'>): boolean {
  return run.status === 'stopped' && run.error?.code === 'deletions_paused';
}

/**
 * A run's status as a badge: green only for a run that completed (the owner's rule of 2026-11-02); a run the deletion pause stopped says
 * **Deletions paused**.
 */
export function runStatusBadge(status: CleanupRun['status'], code?: string | null): { readonly text: string; readonly cls: string } {
  if (status === 'stopped' && code === 'deletions_paused') {
    return { text: $localize`:@@cleanup.status.deletions-paused:Deletions paused`, cls: 'badge warn' };
  }
  switch (status) {
    case 'queued':
      return { text: $localize`:@@cleanup.status.queued:Queued`, cls: 'badge' };
    case 'running':
      return { text: $localize`:@@cleanup.status.running:Running`, cls: 'badge info' };
    case 'stopping':
      return { text: $localize`:@@cleanup.status.stopping:Stopping`, cls: 'badge info' };
    case 'completed':
      return { text: $localize`:@@cleanup.status.completed:Completed`, cls: 'badge ok' };
    case 'completed-with-errors':
      return { text: $localize`:@@cleanup.status.completed-errors:Completed with errors`, cls: 'badge warn' };
    case 'stopped':
      return { text: $localize`:@@cleanup.status.stopped:Stopped`, cls: 'badge warn' };
    case 'stopped-limit':
      return { text: $localize`:@@cleanup.status.stopped-limit:Stopped at a limit`, cls: 'badge warn' };
    default:
      return { text: $localize`:@@cleanup.status.failed:Failed`, cls: 'badge bad' };
  }
}

/** Whether a run has not ended: it is read again while it runs, and it can be stopped. */
export function runOpen(run: Pick<CleanupRun, 'status'>): boolean {
  return run.status === 'queued' || run.status === 'running' || run.status === 'stopping';
}

/** What a run was: a preview, a run of the rule's action (marking or deleting), or the deletion of what was scheduled. */
export function runKindText(run: Pick<CleanupRun, 'kind' | 'rule'>): string {
  if (run.kind === 'preview') return $localize`:@@cleanup.kind.preview:Preview`;
  if (run.kind === 'execute') return $localize`:@@cleanup.kind.execute:Scheduled deletion`;
  const action = (run.rule as { action?: string } | null)?.action;
  return action === 'delete' ? $localize`:@@cleanup.kind.delete:Deletion` : $localize`:@@cleanup.kind.mark:Scheduling`;
}

/**
 * The repositories a preview or a run did not judge (status `skipped`, R-BAS-140): a Bastion that distributes them has not reported the
 * downloads it served, so "not downloaded for N days" cannot tell; the server's reason stays under its details, the screen says it in its
 * own words.
 */
export function skippedRepositories(items: readonly { readonly status: string; readonly repository: string }[]): string[] {
  return items.filter((i) => i.status === 'skipped').map((i) => i.repository);
}

/** The sentence of a repository a preview did not judge. */
export function skippedText(repository: string): string {
  return $localize`:@@cleanup.skipped:${repository}:repository: was not judged: a Bastion that distributes it has not reported the downloads it served lately, so "not downloaded for" cannot tell yet.`;
}

/** What a preview selected, a stored rule's or an unsaved one's (Q-STOR-554): the count, and the bytes and the bytes it frees, and how many it kept. */
export function previewOutcome(
  p: { readonly selected: number; readonly bytes: number; readonly bytesFreed: number; readonly kept: number },
  unit: CleanupUnit,
): string {
  const n = units(p.selected, unit);
  const parts = [$localize`:@@cleanup.outcome.selected:${n}:units: selected`];
  if (p.selected > 0) {
    const bytes = formatSize(p.bytes);
    const freed = formatSize(p.bytesFreed);
    parts.push($localize`:@@cleanup.outcome.bytes-freed:${bytes}:size:, ${freed}:freed: freed`);
  }
  if (p.kept > 0) parts.push(keptText(p.kept, unit));
  return parts.join(' · ');
}

/** "3 versions kept": the units a run matched and a protection kept (Q-STOR-790); why stands in the run's detail. */
export function keptText(n: number, unit: CleanupUnit): string {
  const u = units(n, unit);
  return $localize`:@@cleanup.outcome.kept:${u}:units: kept`;
}

/**
 * The line under a run's kept fold when the run listed fewer than it kept (storage.md R-STOR-042, Q-STOR-816): the fold shows the first
 * `shown`, the report lists the first `cleanup.max_kept_items_per_run` with why, and the rest is only counted (`keptUnlisted`).
 */
export function keptBoundedText(shown: number, run: { readonly kept: number; readonly keptUnlisted: number }): string {
  const first = shown.toLocaleString(locale());
  const listed = (run.kept - run.keptUnlisted).toLocaleString(locale());
  const rest = run.keptUnlisted.toLocaleString(locale());
  return $localize`:@@cleanup.kept.first-bounded:The first ${first}:first: of them; the report lists ${listed}:listed: with why, the other ${rest}:rest: are only counted.`;
}

/**
 * Why a run kept a unit its rule matched (storage.md R-STOR-042, Q-STOR-790), one sentence per reason: the core's (its package's latest, a
 * person's exception, withheld since a restore) and the format's with its detail (an npm tag, a Debian suite, a Hugging Face ref).
 */
export function keptReasonText(r: CleanupKeptReason, unit: CleanupUnit): string {
  const detail = r.detail;
  switch (r.kind) {
    case 'latest':
      if (unit === 'tag') return $localize`:@@cleanup.reason.latest-tag:The newest tag of its image`;
      if (unit === 'model-tag') return $localize`:@@cleanup.reason.latest-model-tag:The newest tag of its model`;
      if (unit === 'file') return $localize`:@@cleanup.reason.latest-module:The latest version of its module`;
      return $localize`:@@cleanup.reason.latest:The latest version of its package`;
    case 'exception':
      return $localize`:@@cleanup.reason.exception:Kept against this rule by a person`;
    case 'withheld':
      return $localize`:@@cleanup.reason.withheld:Withheld since a restore, for an administrator to decide`;
    case 'dist-tag':
      return $localize`:@@cleanup.reason.dist-tag:Named by the npm tag ${detail}:tag:`;
    case 'suite-newest':
      return $localize`:@@cleanup.reason.suite-newest:The newest version in ${detail}:suite:`;
    case 'ref':
      return $localize`:@@cleanup.reason.ref:Named by the branch or tag ${withoutDirectionMarks(detail)}:ref:`;
    default:
      return detail ? `${r.kind as string} ${detail}` : (r.kind as string);
  }
}

/**
 * The name of a run's unit as a person knows it (R-UI-283): its version, and a commit's hash by the refs that keep it, else by when it was
 * stored: an image's commit tag in the words of the image's screens (formats/oci.md Q-OCI-356, api-and-ui.md Q-UI-2418), any other commit
 * in a model's; a revision by its version and its time, as the version's page names it. The hash stays in the report.
 */
export function itemVersion(
  i: {
    readonly version: string;
    readonly createdAt: string | null;
    readonly revisedAt?: string | null;
    readonly reasons?: readonly CleanupKeptReason[];
  },
  unit: CleanupUnit,
): string {
  if (i.revisedAt) {
    const at = formatTime(i.revisedAt);
    return $localize`:@@cleanup.unit.revision-of:${i.version}:version:, revision of ${at}:time:`;
  }
  if (!isCommitTag(i.version)) return i.version;
  const refs = (i.reasons ?? []).filter((r) => r.kind === 'ref').map((r) => ({ kind: 'branch' as const, name: r.detail }));
  return unit === 'tag' && !refs.length ? commitTagName(i.createdAt) : commitName(refs, null, i.createdAt);
}

/**
 * The hash of a unit that itemVersion names without it, for the button beside the name in a list that has no other fact to tell two such
 * rows apart (the scheduled and the kept units, R-UI-283): an image's commit tag, a model's commit; none for a version that is a name.
 */
export function itemHashes(version: string, unit: CleanupUnit): readonly HashFact[] {
  if (!isCommitTag(version)) return [];
  return [unit === 'tag' ? commitTagFact(version) : revisionFact(version)];
}

/** A run's outcome in one line of counts: what it selected, marked, deleted, found no longer matching, failed on, and the bytes. */
export function runOutcome(run: CleanupRun, ofRule: CleanupUnit): string {
  // The rule as it ran decides whether it counted revisions: it may have changed since, and a list may hold several rules' runs.
  const ran = (run.rule as { spec?: CleanupSpec } | null)?.spec?.conditions;
  const unit = ran ? (ran.keepNewestRevisions ? 'revision' : ofRule === 'revision' ? 'version' : ofRule) : ofRule;
  const parts: string[] = [];
  const freed = formatSize(run.bytesFreed);
  if (run.kind === 'preview') {
    parts.push(previewOutcome(run, unit));
  } else if (run.kind === 'apply' && (run.rule as { action?: string } | null)?.action !== 'delete') {
    const n = units(run.marked, unit);
    parts.push($localize`:@@cleanup.outcome.marked:${n}:units: scheduled for deletion`);
    if (run.unmarked > 0) {
      const u = units(run.unmarked, unit);
      parts.push($localize`:@@cleanup.outcome.unmarked:${u}:units: no longer scheduled`);
    }
  } else {
    const n = units(run.removed, unit);
    parts.push($localize`:@@cleanup.outcome.removed:${n}:units: deleted`);
    if (run.removed > 0) parts.push($localize`:@@cleanup.outcome.freed:${freed}:freed: freed`);
  }
  if (run.unmatched > 0) {
    const u = units(run.unmatched, unit);
    parts.push($localize`:@@cleanup.outcome.unmatched:${u}:units: no longer matching`);
  }
  if (run.failed > 0) {
    const u = units(run.failed, unit);
    parts.push($localize`:@@cleanup.outcome.failed:${u}:units: failed`);
  }
  if (run.kind !== 'preview' && run.kept > 0) parts.push(keptText(run.kept, unit));
  return parts.join(' · ');
}

// ---- The editor's draft ------------------------------------------------------------------------------------------------------------

/** The editor's fields, as the person sees them: numbers and dates as the text of their fields. */
export interface CleanupDraft {
  readonly key: string;
  readonly description: string;
  readonly enabled: boolean;
  readonly notDownloaded: boolean;
  readonly notDownloadedDays: string;
  readonly olderThan: boolean;
  readonly olderThanDays: string;
  readonly keepNewest: boolean;
  readonly keepNewestCount: string;
  /** The rule selects revisions instead of versions; it goes with no condition that ranks versions (withoutConflict). */
  readonly keepNewestRevisions: boolean;
  readonly keepNewestRevisionsCount: string;
  readonly notInCurrentMajor: boolean;
  readonly olderPatchOfOlderMinor: boolean;
  readonly prereleasesOnly: boolean;
  readonly lifetime: 'permanent' | 'once';
  /** A permanent rule's schedule: every day or every Sunday at `time` (UTC), or an expression of its own. */
  readonly cadence: 'daily' | 'weekly' | 'custom';
  readonly time: string;
  readonly cron: string;
  /** A one-time rule runs when it is saved, or at a date and time. */
  readonly onceWhen: 'now' | 'at';
  readonly runAt: string;
  readonly action: 'schedule' | 'delete';
  /** How the versions a `schedule` rule marked are deleted: the button, at a date and time (once), N days after (permanent). */
  readonly execute: 'button' | 'later';
  readonly executeAt: string;
  readonly afterDays: string;
  readonly packagesInclude: string;
  readonly packagesExclude: string;
  readonly versionsInclude: string;
  readonly versionsExclude: string;
  readonly pathsInclude: string;
  readonly pathsExclude: string;
  /** An instance-wide rule: the formats and the repository selectors it reaches. */
  readonly formats: readonly string[];
  readonly repositoriesInclude: string;
  readonly repositoriesExclude: string;
}

/**
 * The defaults of a new rule (the plan of W-82, enterprise-generous, a default is a value in the field): a permanent rule that runs
 * every day at 02:30 UTC and schedules for deletion what was not downloaded for 180 days, all but the newest 5 versions of each
 * package, executed by the button; the other figures stand in their fields for when a condition is ticked (older than 365 days, 14
 * days after being scheduled). An instance-wide rule reaches every local repository of npm.
 */
export function newDraft(scope: CleanupScope, format: string | null, moduleLayout?: string | null): CleanupDraft {
  const caps = format ? capsOfRepository(format, moduleLayout) : capsOfAll(['npm']);
  return {
    key: '',
    description: '',
    enabled: true,
    notDownloaded: true,
    notDownloadedDays: '180',
    olderThan: false,
    olderThanDays: '365',
    keepNewest: caps.versioned,
    keepNewestCount: '5',
    keepNewestRevisions: false,
    keepNewestRevisionsCount: '3',
    notInCurrentMajor: false,
    olderPatchOfOlderMinor: false,
    prereleasesOnly: false,
    lifetime: 'permanent',
    cadence: 'daily',
    time: '02:30',
    cron: '30 2 * * *',
    onceWhen: 'now',
    runAt: '',
    action: 'schedule',
    execute: 'button',
    executeAt: '',
    afterDays: '14',
    packagesInclude: '',
    packagesExclude: '',
    versionsInclude: '',
    versionsExclude: '',
    pathsInclude: '',
    pathsExclude: '',
    formats: scope.kind === 'instance' ? ['npm'] : [],
    repositoriesInclude: scope.kind === 'instance' ? '@any-local' : '',
    repositoriesExclude: '',
  };
}

function lines(p: CleanupPatterns | undefined, side: 'include' | 'exclude'): string {
  return (p?.[side] ?? []).join('\n');
}

/** The value of a `datetime-local` field for a time, in the browser's zone (`2026-12-19T02:30`). */
export function localInput(iso: string | null | undefined): string {
  if (!iso) return '';
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return '';
  const two = (n: number): string => String(n).padStart(2, '0');
  return `${d.getFullYear()}-${two(d.getMonth() + 1)}-${two(d.getDate())}T${two(d.getHours())}:${two(d.getMinutes())}`;
}

/** The time of a `datetime-local` field's value, read in the browser's zone; null for an empty or unreadable one. */
export function fromLocalInput(value: string): string | null {
  if (!value) return null;
  const d = new Date(value);
  return Number.isNaN(d.getTime()) ? null : d.toISOString();
}

/** The draft of a stored rule, for its editor. */
export function draftOf(rule: CleanupRule, scope: CleanupScope): CleanupDraft {
  const base = newDraft(scope, null);
  const c = rule.spec.conditions;
  const schedule = (rule.schedule ?? '').trim();
  const daily = DAILY.exec(schedule);
  const weekly = WEEKLY.exec(schedule);
  const at = daily ?? weekly;
  return {
    ...base,
    key: rule.key,
    description: rule.description,
    enabled: rule.enabled,
    notDownloaded: !!c.notDownloadedForDays,
    notDownloadedDays: String(c.notDownloadedForDays ?? base.notDownloadedDays),
    olderThan: !!c.olderThanDays,
    olderThanDays: String(c.olderThanDays ?? base.olderThanDays),
    keepNewest: !!c.keepNewest,
    keepNewestCount: String(c.keepNewest ?? base.keepNewestCount),
    keepNewestRevisions: !!c.keepNewestRevisions,
    keepNewestRevisionsCount: String(c.keepNewestRevisions ?? base.keepNewestRevisionsCount),
    notInCurrentMajor: !!c.notInCurrentMajor,
    olderPatchOfOlderMinor: !!c.olderPatchOfOlderMinor,
    prereleasesOnly: !!c.prereleasesOnly,
    lifetime: rule.lifetime,
    cadence: rule.lifetime === 'permanent' ? (daily ? 'daily' : weekly ? 'weekly' : 'custom') : base.cadence,
    time: at ? hhmm(at[2]!, at[1]!) : base.time,
    cron: schedule || base.cron,
    onceWhen: rule.runAt ? 'at' : 'now',
    runAt: localInput(rule.runAt),
    action: rule.action,
    execute: rule.execute.mode === 'button' ? 'button' : 'later',
    executeAt: localInput(rule.execute.at),
    afterDays: String(rule.execute.afterDays ?? base.afterDays),
    packagesInclude: lines(rule.spec.packages, 'include'),
    packagesExclude: lines(rule.spec.packages, 'exclude'),
    versionsInclude: lines(rule.spec.versions, 'include'),
    versionsExclude: lines(rule.spec.versions, 'exclude'),
    pathsInclude: lines(rule.spec.paths, 'include'),
    pathsExclude: lines(rule.spec.paths, 'exclude'),
    formats: rule.spec.formats ?? [],
    repositoriesInclude: (rule.spec.repositories?.include ?? []).join('\n'),
    repositoriesExclude: (rule.spec.repositories?.exclude ?? []).join('\n'),
  };
}

/**
 * The draft after a condition was ticked: "keep the newest revisions" and the conditions that rank versions exclude each other (the server
 * refuses them together), so the one ticked last stays.
 */
export function withoutConflict(d: CleanupDraft, ticked: keyof CleanupDraft): CleanupDraft {
  if (ticked === 'keepNewestRevisions' && d.keepNewestRevisions) {
    return { ...d, keepNewest: false, notInCurrentMajor: false, olderPatchOfOlderMinor: false };
  }
  const ranks = ticked === 'keepNewest' || ticked === 'notInCurrentMajor' || ticked === 'olderPatchOfOlderMinor';
  return ranks && d[ticked] ? { ...d, keepNewestRevisions: false } : d;
}

/** The entries of a field of one per line, trimmed, without empty lines. */
export function listOf(text: string): string[] {
  return text
    .split('\n')
    .map((l) => l.trim())
    .filter((l) => l !== '');
}

function patterns(include: string, exclude: string): CleanupPatterns | undefined {
  const i = listOf(include);
  const e = listOf(exclude);
  if (i.length === 0 && e.length === 0) return undefined;
  return { ...(i.length ? { include: i } : {}), ...(e.length ? { exclude: e } : {}) };
}

/** The schedule a draft's fields say: `30 2 * * *` for every day at 02:30, `30 2 * * 0` for Sundays, else the expression. */
export function scheduleOf(d: Pick<CleanupDraft, 'cadence' | 'time' | 'cron'>): string {
  if (d.cadence === 'custom') return d.cron.trim();
  const m = /^(\d{1,2}):(\d{2})$/.exec(d.time.trim());
  const hour = m ? String(Number(m[1])) : '2';
  const minute = m ? String(Number(m[2])) : '30';
  return `${minute} ${hour} * * ${d.cadence === 'weekly' ? '0' : '*'}`;
}

function int(text: string): number {
  const t = text.trim();
  return /^\d+$/.test(t) ? Number(t) : Number.NaN;
}

/**
 * The input a draft sends: only the conditions that are ticked and that the formats offer, the schedule or the time of the lifetime,
 * the execution of a rule that schedules its deletions, the patterns of the unit (package and version patterns, or paths for files),
 * and for an instance-wide rule its formats and repositories. A number the person typed wrongly goes as it is and the server names it.
 */
export function inputOf(d: CleanupDraft, scope: CleanupScope, caps: ConditionCaps): CleanupRuleInput {
  const conditions: CleanupConditions = {
    ...(d.notDownloaded ? { notDownloadedForDays: int(d.notDownloadedDays) } : {}),
    ...(d.olderThan ? { olderThanDays: int(d.olderThanDays) } : {}),
    ...(d.keepNewest && caps.versioned ? { keepNewest: int(d.keepNewestCount) } : {}),
    ...(d.keepNewestRevisions && caps.revisions ? { keepNewestRevisions: int(d.keepNewestRevisionsCount) } : {}),
    ...(d.notInCurrentMajor && caps.lines ? { notInCurrentMajor: true } : {}),
    ...(d.olderPatchOfOlderMinor && caps.lines ? { olderPatchOfOlderMinor: true } : {}),
    ...(d.prereleasesOnly && caps.prereleases ? { prereleasesOnly: true } : {}),
  };
  const spec: CleanupSpec = { conditions };
  if (caps.versioned) {
    const p = patterns(d.packagesInclude, d.packagesExclude);
    const v = patterns(d.versionsInclude, d.versionsExclude);
    if (p) spec.packages = p;
    if (v) spec.versions = v;
  } else {
    const p = patterns(d.pathsInclude, d.pathsExclude);
    if (p) spec.paths = p;
  }
  if (scope.kind === 'instance') {
    spec.formats = [...d.formats];
    const exclude = listOf(d.repositoriesExclude);
    spec.repositories = { include: listOf(d.repositoriesInclude), ...(exclude.length ? { exclude } : {}) };
  }
  const input: CleanupRuleInput = {
    key: d.key.trim(),
    description: d.description.trim(),
    enabled: d.enabled,
    lifetime: d.lifetime,
    action: d.action,
    spec,
  };
  if (d.lifetime === 'permanent') input.schedule = scheduleOf(d);
  else input.runAt = d.onceWhen === 'at' ? fromLocalInput(d.runAt) : null;
  if (d.action === 'schedule') {
    if (d.execute === 'button') input.execute = { mode: 'button' };
    else if (d.lifetime === 'once') input.execute = { mode: 'at', at: fromLocalInput(d.executeAt) };
    else input.execute = { mode: 'afterDays', afterDays: int(d.afterDays) };
  }
  return input;
}

/** The fields of the editor a problem of the server or of the draft is shown at. */
export type DraftField =
  | 'key'
  | 'conditions'
  | 'notDownloaded'
  | 'olderThan'
  | 'keepNewest'
  | 'keepNewestRevisions'
  | 'schedule'
  | 'runAt'
  | 'executeAt'
  | 'afterDays'
  | 'packages'
  | 'versions'
  | 'paths'
  | 'formats'
  | 'repositories'
  | 'description';

/** The editor's field of a server problem's JSON pointer; null for a pointer the editor has no field for (its summary names it). */
export function fieldOfPointer(pointer: string): DraftField | null {
  const map: readonly (readonly [string, DraftField])[] = [
    ['/spec/conditions/notDownloadedForDays', 'notDownloaded'],
    ['/spec/conditions/olderThanDays', 'olderThan'],
    ['/spec/conditions/keepNewest', 'keepNewest'],
    ['/spec/conditions/keepNewestRevisions', 'keepNewestRevisions'],
    ['/spec/conditions', 'conditions'],
    ['/spec/packages', 'packages'],
    ['/spec/versions', 'versions'],
    ['/spec/paths', 'paths'],
    ['/spec/formats', 'formats'],
    ['/spec/repositories', 'repositories'],
    ['/execute/afterDays', 'afterDays'],
    ['/execute/at', 'executeAt'],
    ['/execute', 'executeAt'],
    ['/schedule', 'schedule'],
    ['/runAt', 'runAt'],
    ['/key', 'key'],
    ['/description', 'description'],
  ];
  for (const [prefix, field] of map) if (pointer === prefix || pointer.startsWith(`${prefix}/`)) return field;
  return null;
}

const KEY = /^[A-Za-z0-9_-]{3,64}$/;

function days(text: string, max: number): string | null {
  const n = int(text);
  if (Number.isNaN(n) || n < 1 || n > max) {
    const top = max.toLocaleString(locale());
    return $localize`:@@cleanup.check.range:Enter a whole number from 1 to ${top}:max:.`;
  }
  return null;
}

/** The draft's own problems, before anything is sent: what the server would refuse for certain. */
export function draftProblems(d: CleanupDraft, scope: CleanupScope, caps: ConditionCaps, isNew: boolean): Map<DraftField, string> {
  const out = new Map<DraftField, string>();
  if (isNew && !KEY.test(d.key.trim())) {
    out.set('key', $localize`:@@cleanup.check.key:Use 3 to 64\u00a0letters, digits, hyphens or underscores.`);
  }
  const any =
    d.notDownloaded ||
    d.olderThan ||
    (d.keepNewest && caps.versioned) ||
    (d.keepNewestRevisions && caps.revisions) ||
    (d.notInCurrentMajor && caps.lines) ||
    (d.olderPatchOfOlderMinor && caps.lines) ||
    (d.prereleasesOnly && caps.prereleases);
  if (!any) out.set('conditions', $localize`:@@cleanup.check.condition:Tick at least one condition, so that the rule never selects everything.`);
  if (d.notDownloaded) {
    const p = days(d.notDownloadedDays, 36500);
    if (p) out.set('notDownloaded', p);
  }
  if (d.olderThan) {
    const p = days(d.olderThanDays, 36500);
    if (p) out.set('olderThan', p);
  }
  if (d.keepNewest && caps.versioned) {
    const p = days(d.keepNewestCount, 10000);
    if (p) out.set('keepNewest', p);
  }
  if (d.keepNewestRevisions && caps.revisions) {
    const p = days(d.keepNewestRevisionsCount, 10000);
    if (p) out.set('keepNewestRevisions', p);
  }
  if (d.lifetime === 'permanent') {
    if (d.cadence === 'custom' ? d.cron.trim() === '' : !/^([01]?\d|2[0-3]):[0-5]\d$/.test(d.time.trim())) {
      out.set('schedule', $localize`:@@cleanup.check.schedule:Enter a time of day such as 02:30, or a schedule of five fields.`);
    }
  } else if (d.onceWhen === 'at' && !fromLocalInput(d.runAt)) {
    out.set('runAt', $localize`:@@cleanup.check.date:Choose a date and a time.`);
  }
  if (d.action === 'schedule' && d.execute === 'later') {
    if (d.lifetime === 'once' && !fromLocalInput(d.executeAt)) out.set('executeAt', $localize`:@@cleanup.check.date:Choose a date and a time.`);
    if (d.lifetime === 'permanent') {
      const p = days(d.afterDays, 3650);
      if (p) out.set('afterDays', p);
    }
  }
  if (scope.kind === 'instance') {
    if (d.formats.length === 0) out.set('formats', $localize`:@@cleanup.check.formats:Choose at least one format.`);
    if (listOf(d.repositoriesInclude).length === 0) {
      out.set('repositories', $localize`:@@cleanup.check.repositories:Name at least one repository selector, such as @any-local.`);
    }
  }
  return out;
}
