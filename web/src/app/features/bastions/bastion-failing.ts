import { ChangeDetectionStrategy, Component, LOCALE_ID, computed, inject, input } from '@angular/core';
import { RouterLink } from '@angular/router';
import { splitRef } from '../../api/refs';
import { repositoryCommands } from '../../core/project-links';
import { formatCount } from '../../shared/format-count';
import { TechnicalDetails } from '../../shared/technical-details';
import { formatTime } from '../../shared/time-format';
import { Disclosure } from '../../shared/ui/disclosure';
import { packageCommands, versionCommands } from '../packages/package-links';
import { CatalogueFailing, CatalogueFailure, moment, sinceMoment } from './bastion-state';

/** How a unit stands on the Bastion's pages, in one sentence (Q-BAS-182335). */
export function failureStands(f: CatalogueFailure, now: number): string {
  if (holdsAll(f.subject)) {
    return f.state === 'withheld'
      ? $localize`:@@bastion.failing.none-shown:No page is shown on the Bastion until it can be read.`
      : $localize`:@@bastion.failing.all-kept:Every page is shown as it was ${moment(f.since, now)}:moment:.`;
  }
  if (f.subject.kind === 'part' && f.state !== 'withheld') return $localize`:@@bastion.failing.part-kept:Shown as it was ${moment(f.since, now)}:moment:.`;
  switch (f.state) {
    case 'reduced':
      return /\/versions\//.test(f.target ?? '')
        ? $localize`:@@bastion.failing.reduced-versions:Shown without the vulnerabilities of some versions since ${sinceMoment(f.since, now)}:time:.`
        : $localize`:@@bastion.failing.reduced:Shown without its vulnerability grades since ${sinceMoment(f.since, now)}:time:.`;
    case 'kept':
      return f.until
        ? $localize`:@@bastion.failing.kept:Shown as it was ${moment(f.since, now)}:moment:; taken off the Bastion's pages ${moment(f.until, now)}:end: if it still fails.`
        : $localize`:@@bastion.failing.kept-times:Shown as it was ${moment(f.since, now)}:moment:; only the times of its checks are behind.`;
    case 'withheld':
      return $localize`:@@bastion.failing.withheld:Not shown on the Bastion since ${sinceMoment(f.since, now)}:time:.`;
  }
}

/** Whether it is one of the three lists a build cannot go on without: every page waits for it (bastion.md Q-BAS-182335). */
function holdsAll({ kind, part, name, repository }: CatalogueFailure['subject']): boolean {
  return kind === 'part' && !name && !repository && (part === 'formats' || part === 'repositories' || part === 'packages');
}

/** What failed, and whose it was. */
export function failureReason(f: CatalogueFailure): string {
  switch (f.reason) {
    case 'database_timeout':
      return $localize`:@@bastion.failing.reason.database-timeout:Quader's database took longer than its limit to answer.`;
    case 'answer_failed':
      return f.status === null
        ? $localize`:@@bastion.failing.reason.no-answer:Quader's own answer failed.`
        : $localize`:@@bastion.failing.reason.answer-failed:Quader's own answer failed (${f.status}:status:).`;
    case 'answer_unreadable':
      return $localize`:@@bastion.failing.reason.answer-unreadable:The builder could not read Quader's answer.`;
    case 'store_failed':
      return $localize`:@@bastion.failing.reason.store-failed:The catalogue could not be read or written.`;
    case 'worker_ended':
      return $localize`:@@bastion.failing.reason.worker-ended:Quader's worker ended before this one was built.`;
  }
}

/** When it is tried again: at the next attempt, or already due, and at every change, except of one that ended a worker and of a part that belongs to no package. */
export function failureHelp(f: CatalogueFailure, now: number): string {
  if (Date.parse(f.nextAt) <= now) return $localize`:@@bastion.failing.again-due:Quader is about to try again.`;
  if (f.reason === 'worker_ended' || f.subject.kind === 'part') return $localize`:@@bastion.failing.again-only:Quader tries again ${moment(f.nextAt, now)}:moment:.`;
  return f.subject.kind === 'files'
    ? $localize`:@@bastion.failing.again-files:Quader tries again ${moment(f.nextAt, now)}:moment: and when a file changes.`
    : $localize`:@@bastion.failing.again:Quader tries again ${moment(f.nextAt, now)}:moment: and when the package changes.`;
}

/** The page of what fails: the package's, the version's whose documentation it is, the repository's or the project's; null where none is known. */
export function failureLink({ kind, format, name, key, version, repository }: CatalogueFailure['subject']): string[] | null {
  if (kind === 'part' && name) return ['/projects', name];
  if (!repository) return null;
  if (kind === 'files' || kind === 'part') return repositoryCommands(repository);
  if (!key || !format) return null;
  const { project } = splitRef(repository);
  return version ? versionCommands(project, format, key, version) : packageCommands(project, format, key);
}

/**
 * What a Bastion's web interface shows behind the main installation (R-UI-240, bastion.md Q-BAS-182335): a warning of one line under the
 * rows of the web interface, and on demand each package, and each part that belongs to none, with how it stands, what failed, whose it was and when Quader tries again. The
 * read that failed stands under **Technical details**. The list holds the first 20 the API names and says how many more there are.
 */
@Component({
  selector: 'quader-bastion-failing',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [Disclosure, RouterLink, TechnicalDetails],
  template: `
    <p class="hint warn line" data-testid="bastion-failing">
      <span class="material-icons inline" aria-hidden="true">warning</span><span>{{ summary() }}</span>
    </p>
    <quader-disclosure [inline]="true" heading="Which, and why" i18n-heading="@@bastion.failing.heading">
      <ul>
        @for (u of units(); track u.id) {
          <li data-testid="bastion-failing-unit">
            <p class="name">
              @if (u.part) {
                <span>{{ u.part }}</span>
              } @else if (u.link; as link) {
                <a [routerLink]="link" translate="no">{{ u.name }}</a>
              } @else {
                <span translate="no">{{ u.name }}</span>
              }
              @if (u.what) {
                <span class="muted">{{ u.what }}</span>
              }
            </p>
            <p>{{ u.stands }}</p>
            <p>{{ u.reason }} {{ u.help }}</p>
            <quader-technical-details>
              <dl class="facts">
                @if (u.unit.target; as target) {
                  <dt i18n="@@bastion.failing.request">Request</dt>
                  <dd><code translate="no">GET {{ target }}</code></dd>
                }
                @if (u.answer) {
                  <dt i18n="@@bastion.failing.answer">Answer</dt>
                  <dd><code translate="no">{{ u.answer }}</code></dd>
                }
                <dt i18n="@@bastion.failing.attempts">Attempts</dt>
                <dd>{{ u.attempts }}</dd>
                <dt i18n="@@bastion.failing.tried">Last attempt</dt>
                <dd><time [attr.datetime]="u.unit.triedAt">{{ u.tried }}</time></dd>
              </dl>
            </quader-technical-details>
          </li>
        }
      </ul>
      @if (more(); as n) {
        <p class="muted" data-testid="bastion-failing-more">{{ n }}</p>
      }
    </quader-disclosure>
  `,
  styles: `
    :host {
      display: block;
      max-inline-size: var(--quader-settings-measure);
    }
    .line {
      margin-block: var(--quader-space-1);
    }
    ul {
      display: flex;
      flex-direction: column;
      gap: var(--quader-space-3);
      margin: 0 0 var(--quader-space-3);
      padding: 0;
      list-style: none;
    }
    li {
      min-inline-size: 0;
      padding-inline-start: var(--quader-space-3);
      border-inline-start: 3px solid var(--quader-status-warn);
    }
    li p {
      margin: 0;
    }
    .name {
      overflow-wrap: anywhere;
    }
    .name > .muted {
      margin-inline-start: var(--quader-space-2);
    }
    dd {
      overflow-wrap: anywhere;
    }
  `,
})
export class BastionFailing {
  readonly failing = input.required<CatalogueFailing>();
  /** The server's time of the read (Q-UI-1701). */
  readonly now = input.required<number>();

  private readonly locale = inject(LOCALE_ID);

  /** "3 packages are not up to date on this Bastion, the first since 14:05. Downloads are not affected." */
  protected readonly summary = computed(() => {
    const f = this.failing();
    const since = sinceMoment(f.since, this.now());
    if (f.units.some((u) => u.subject.kind === 'part')) {
      return f.count === 1
        ? $localize`:@@bastion.failing.web-part:A part of the web interface is not up to date on this Bastion since ${since}:time:. Downloads are not affected.`
        : $localize`:@@bastion.failing.web-parts:${formatCount(f.count, this.locale)}:count:\u00a0parts of the web interface are not up to date on this Bastion, the first since ${since}:time:. Downloads are not affected.`;
    }
    if (f.units.some((u) => u.subject.kind === 'files')) {
      return f.count === 1
        ? $localize`:@@bastion.failing.files-one:The files of a repository are not up to date on this Bastion since ${since}:time:. Downloads are not affected.`
        : $localize`:@@bastion.failing.parts:${formatCount(f.count, this.locale)}:count:\u00a0packages and repositories are not up to date on this Bastion, the first since ${since}:time:. Downloads are not affected.`;
    }
    return f.count === 1
      ? $localize`:@@bastion.failing.one:1\u00a0package is not up to date on this Bastion since ${since}:time:. Downloads are not affected.`
      : $localize`:@@bastion.failing.many:${formatCount(f.count, this.locale)}:count:\u00a0packages are not up to date on this Bastion, the first since ${since}:time:. Downloads are not affected.`;
  });

  protected readonly units = computed(() => {
    const now = this.now();
    return this.failing().units.map((unit) => ({
      unit,
      id: [unit.subject.kind, unit.subject.format, unit.subject.key, unit.subject.version, unit.subject.repository, unit.subject.part, unit.subject.name].join('\n'),
      part: partName(unit.subject),
      name: unit.subject.name ?? unit.subject.repository ?? '',
      what: whatOf(unit.subject),
      link: failureLink(unit.subject),
      stands: failureStands(unit, now),
      reason: failureReason(unit),
      help: failureHelp(unit, now),
      answer: [unit.status, unit.code].filter((x) => x !== null).join(' '),
      attempts: formatCount(unit.attempts, this.locale),
      tried: formatTime(unit.triedAt),
    }));
  });

  protected readonly more = computed(() => {
    const more = this.failing().count - this.failing().units.length;
    return more > 0 ? $localize`:@@bastion.failing.more:And ${formatCount(more, this.locale)}:count:\u00a0more, which failed later.` : '';
  });
}

/** The name of a part that belongs to the web interface as a whole; '' for everything that has a name of its own. */
function partName({ name, repository, part }: CatalogueFailure['subject']): string {
  if (name || repository) return '';
  switch (part) {
    case 'formats':
      return $localize`:@@bastion.failing.part.formats:The list of formats`;
    case 'repositories':
      return $localize`:@@bastion.failing.part.repositories:The list of projects and repositories`;
    case 'packages':
      return $localize`:@@bastion.failing.part.packages:The list of packages`;
    case 'signatures':
      return $localize`:@@bastion.failing.part.signatures:The signature files`;
    case 'anchors':
      return $localize`:@@bastion.failing.part.anchors:The keys that verify signatures offline`;
    case 'scanning':
      return $localize`:@@bastion.failing.part.scanning:The dates of the malware signatures and the vulnerability data`;
    case 'setup':
    case null:
      return '';
  }
}

/** What of it is meant where it is no package. */
function whatOf(s: CatalogueFailure['subject']): string {
  if (s.part === 'setup') return $localize`:@@bastion.failing.setup:Client setup`;
  if (s.part === 'packages') return s.name || s.repository ? $localize`:@@bastion.failing.packages:List of packages` : '';
  if (s.kind === 'files') return $localize`:@@bastion.failing.files:Files`;
  return s.kind === 'documentation' ? $localize`:@@bastion.failing.documentation:Documentation of ${s.version ?? ''}:version:` : '';
}
