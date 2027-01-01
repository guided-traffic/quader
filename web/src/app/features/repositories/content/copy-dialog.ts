import { Component, ElementRef, Injector, LOCALE_ID, afterNextRender, computed, effect, inject, resource, signal, untracked, viewChild } from '@angular/core';
import { CopyApi, CopyFetchFailure, CopyOutcome, CopyResult, CopyVersionNote } from '../../../api/copy-api';
import { FilesApi } from '../../../api/files-api';
import { Job } from '../../../api/jobs-api';
import { ApiError } from '../../../api/problem';
import { RepositoriesApi, refOf } from '../../../api/repositories-api';
import { SessionStore } from '../../../core/session-store';
import { AgentMark } from '../../../shared/agent-fill';
import { agentFill } from '../../../shared/agent-fill-map';
import { commitTagsOf } from '../../../shared/commit-tag';
import { ErrorNotice } from '../../../shared/error-notice';
import { formatCount } from '../../../shared/format-count';
import { JobProgress } from '../../../shared/job-progress';
import { asApiError, failureOf, valueOf } from '../../../shared/paged-resource';
import { Busy } from '../../../shared/ui/busy';
import { DIALOG_DATA, DialogClose, DialogRef, DialogTitle } from '../../../shared/ui/dialog';
import { Disclosure } from '../../../shared/ui/disclosure';
import { InFrontNames } from '../../../shared/in-front';
import { HashDetails } from '../../../shared/ui/hash-details';
import { Loading } from '../../../shared/ui/loading';
import { TechnicalDetails } from '../../../shared/technical-details';
import { formatSize } from '../../packages/format-size';
import { CopyFetchFacts, FetchDownload } from './copy-fetch-facts';
import { nameOf, parentOf } from './file-paths';
import {
  CopyReport,
  CopySource,
  CopyTarget,
  REPORT_LINES,
  RefusedGroup,
  TargetGroup,
  VersionLine,
  clean,
  cleanFolder,
  copyNoteText,
  groupTargets,
  joinPath,
  outcomeOf,
  outcomeText,
  passesInAMoment,
  refusalOf,
  refusedAll,
  refusedGroups,
  reportOf,
  shownResults,
  targetCandidates,
  versionLine,
} from './copy-model';
import { fileTitle, pathTitle } from '../../../shared/blob-name';

export interface CopyDialogData {
  readonly source: CopySource;
  /** A move (a path of a local repository, for a holder of `delete`); a version is only copied (R-STOR-119). */
  readonly move?: boolean;
}

/**
 * What the dialog did: `changed` once a copy or a move took something, with where it went; `pending` when it was closed while the
 * operation's job still runs; `reported` when it showed what a run refused or noted, so the page need not say more.
 */
export interface CopyDialogResult {
  readonly changed: boolean;
  readonly pending: boolean;
  readonly reported: boolean;
  readonly target: string;
  readonly targetPath: string;
}

/** The browse shows at most this many folders of one level; the path field reaches the others (R-UI-215: nothing scrolls in it). */
export const BROWSE_FOLDERS = 8;

/**
 * The copy and move dialog (R-UI-013, Q-UI-515, Q-UI-2077, R-STOR-119). The plain path is the target repository, a **Dry run** and
 * **Copy** (or **Move**): the select lists the repositories the caller may deploy to, the source's own first, the others grouped by
 * project. A target served at the files address (generic) takes the files at a folder the dialog browses one level at a time, with a path field
 * and the preview of the full path; a target of the source's format takes whole versions at their own paths, so it asks for nothing more.
 * **Advanced** holds what an expert needs: another name and version where the format renames, and the replacement of what the target
 * holds with other content for a holder of `overwrite`. The dry run reports by version where versions are copied, by file otherwise; a
 * copy above the synchronous bound runs as a job whose progress the dialog reads by itself (R-UI-213, R-UI-042). A refusal that passes in
 * a moment leaves **Copy** on after a dry run and offers **Copy again** after the run (Q-UI-2414).
 */
@Component({
  selector: 'quader-copy-dialog',
  imports: [AgentMark, Busy, CopyFetchFacts, DialogClose, DialogTitle, Disclosure, ErrorNotice, HashDetails, InFrontNames, JobProgress, Loading, TechnicalDetails],
  template: `
    <!-- The title names the thing (CLAUDE.md): the file, the folder or the version as its page names it, never a hash (R-UI-283). -->
    <h2 quaderDialogTitle data-agent-form="copyContent moveContent">
      @if (source.kind === 'version') {
        <ng-container i18n="@@copy.title.version">Copy <span translate="no">{{ source.name }} {{ source.versionName }}</span></ng-container>
      } @else if (move) {
        <ng-container i18n="@@copy.title.move">Move <span translate="no">{{ name }}</span></ng-container>
      } @else {
        <ng-container i18n="@@copy.title.copy">Copy <span translate="no">{{ name }}</span></ng-container>
      }
    </h2>
    <div class="dialog-body">
      @if (source.kind === 'version' && source.repositories.length > 1) {
        <div class="field">
          <label class="field-label" for="copy-from" i18n="@@copy.from">From</label>
          <select id="copy-from" class="select-input field-w-full" translate="no" [disabled]="running()" (change)="from.set($any($event.target).value)">
            @for (r of source.repositories; track r) {
              <option [value]="r" [selected]="r === from()">{{ r }}</option>
            }
          </select>
        </div>
      }
      <div class="field">
        <label class="field-label" for="copy-target" i18n="@@copy.target">Target repository</label>
        @if (targetsFailure(); as f) {
          <quader-error-notice [error]="f" (retry)="targetsFailure.retry()" />
        } @else if (!targets.hasValue()) {
          <quader-loading i18n="@@copy.targets.loading">Loading the repositories you may copy to.</quader-loading>
        } @else if (groups().length === 0) {
          <p class="none" data-testid="copy-no-target">{{ targets.value()?.held ? allHeldText : noTargetText }}</p>
        } @else {
          <select id="copy-target" class="select-input field-w-full" translate="no" [disabled]="running()" (change)="target.set($any($event.target).value)">
            @for (g of groups(); track g.project) {
              <optgroup [label]="g.project">
                @for (t of g.targets; track t.ref) {
                  <option [value]="t.ref" [selected]="t.ref === chosen()?.ref">{{ t.ref }}</option>
                }
              </optgroup>
            }
          </select>
        }
        <quader-agent-mark [on]="marks.has('target.repository')" />
      </div>

      @if (chosen(); as t) {
        @if (t.files && source.kind === 'path') {
          <div class="field">
            <label class="field-label" for="copy-folder" i18n="@@copy.folder">Target folder</label>
            <input
              id="copy-folder"
              class="text-input field-w-full"
              autocomplete="off"
              spellcheck="false"
              translate="no"
              placeholder="/"
              [disabled]="running()"
              [value]="folder()"
              (input)="folder.set(cleanFolder($any($event.target).value))"
            />
            <quader-agent-mark [on]="marks.has('target.path')" />
            <!-- The folders of the chosen repository, one level at a time from its root (Q-UI-515): the path field reaches every other. -->
            <!-- Inert while a run is under way: the folder it was sent with stays the one its report names. -->
            <div class="browse" data-testid="copy-browse" [inert]="running()">
              @if (folder() !== '') {
                <button class="btn btn-tertiary btn-sm browse-up" type="button" (click)="folder.set(parentOf(folder()))">
                  <span class="material-icons" aria-hidden="true">arrow_upward</span>
                  <ng-container i18n="@@copy.browse.up">Up one folder</ng-container>
                </button>
              }
              @if (browseFailure(); as f) {
                <quader-error-notice [error]="f" (retry)="browseFailure.retry()" />
              } @else if (browse.isLoading() || !browse.hasValue()) {
                <quader-loading i18n="@@copy.browse.loading">Loading the folders.</quader-loading>
              } @else if (browse.value(); as b) {
                @if (b.missing) {
                  <p class="hint" i18n="@@copy.browse.missing">This folder does not exist yet; the copy creates it.</p>
                } @else if (b.folders.length === 0 && !b.more) {
                  <p class="hint" i18n="@@copy.browse.empty">No folders here.</p>
                } @else {
                  <!-- A level whose folders the caller may not read shows no folder and the hint (the listing skips what it hides). -->
                  @if (b.folders.length > 0) {
                    <ul class="browse-list">
                      @for (f of b.folders; track f) {
                        <li>
                          <button class="btn btn-tertiary btn-sm browse-folder" type="button" translate="no" (click)="folder.set(joinPath(folder(), f))">
                            <span class="material-icons" aria-hidden="true">folder</span>{{ f }}
                          </button>
                        </li>
                      }
                    </ul>
                  }
                  @if (b.more) {
                    <p class="hint" i18n="@@copy.browse.more">This folder holds more than is shown; type a path to reach the rest.</p>
                  }
                }
              }
            </div>
          </div>
        } @else if (source.kind === 'path') {
          <p class="lead" i18n="@@copy.versions-lead">In a repository of this format a version keeps its paths: the versions under this path are taken whole, each with every file it needs.</p>
        } @else {
          <p class="lead" i18n="@@copy.version-lead">The version is copied whole, with every file it needs.</p>
        }
        @if (source.kind === 'path') {
          <p class="preview" data-testid="copy-preview">
            <span class="field-label" i18n="@@copy.preview">Lands at</span>
            <code translate="no">{{ preview() }}</code>
          </p>
          @if (ontoItself()) {
            <p class="hint" data-testid="copy-onto-itself" i18n="@@copy.onto-itself">This is where it is now: choose another folder.</p>
          }
        }
        @if (renames() || mayOverwrite()) {
          <quader-disclosure class="advanced" i18n-heading="@@copy.advanced" heading="Advanced" [hint]="advancedHint()">
            @if (renames() && source.kind === 'version') {
              <div class="field">
                <label class="field-label" for="copy-package" i18n="@@copy.package">Name in the target</label>
                <input id="copy-package" class="text-input field-w-name" autocomplete="off" spellcheck="false" translate="no"
                  [disabled]="running()" [value]="pkg()" (input)="pkg.set($any($event.target).value.trim())" />
              </div>
              <div class="field">
                <label class="field-label" for="copy-version" i18n="@@copy.version">Version in the target</label>
                <input id="copy-version" class="text-input field-w-version" autocomplete="off" spellcheck="false" translate="no"
                  [disabled]="running()" [value]="ver()" (input)="ver.set($any($event.target).value.trim())" />
              </div>
            }
            @if (mayOverwrite()) {
              <label class="check-row">
                <input type="checkbox" [disabled]="running()" [checked]="overwrite()" (change)="overwrite.set($any($event.target).checked)" />
                <span i18n="@@copy.overwrite">Replace what the target holds with other content</span>
              </label>
              <quader-agent-mark [on]="marks.has('overwrite')" />
            }
          </quader-disclosure>
        }
      }

      @if (job(); as j) {
        <div class="job" data-testid="copy-job">
          <quader-job-progress [jobId]="j.id" [label]="jobLabel" (finished)="jobEnded($event)" />
        </div>
      }
      @if (jobFailure(); as text) {
        <p class="banner-warning" role="alert">{{ text }}</p>
      }
      @if (report(); as r) {
        <section class="report" data-testid="copy-report" aria-live="polite">
          <h3 class="report-title">{{ r.dry ? dryTitle : doneTitle }}</h3>
          @if (r.report.versions.length > 0) {
            <ul class="report-list">
              <!-- A version by its name; an image's commit tags behind the line's checksums button (R-UI-283, Q-UI-2395). -->
              @for (l of shownVersions(); track $index) {
                @let v = l.result;
                <li [class.refused]="outcomeOf(v) === 'refused'" [class.not-yet]="outcomeOf(v) === 'not-yet'">
                  <span class="report-name" translate="no">{{ l.name }}</span>
                  @if (l.target; as target) {
                    <span class="report-as"
                      ><ng-container i18n="@@copy.report.as">as</ng-container>&ngsp;<span translate="no">{{ target }}</span></span
                    >
                  }
                  @if (l.hashes.length > 0) {
                    <quader-hash-details [hashes]="l.hashes" [label]="commitTagsOf(v.package)" />
                  }
                  <span class="report-outcome">{{ outcomeText(v, r.dry, move) }}</span>
                  @if (v.outcome === 'refused') {
                    <span class="report-why">{{ refusalOf(v.code, v.fetch) }}</span>
                    <quader-technical-details class="report-details" [text]="v.text ?? null" [code]="v.code ?? null">
                      @if (v.fetch; as fetch) {
                        <quader-copy-fetch-facts [failure]="fetch" [download]="downloadOf(fetch, v.package)" (followed)="ref.close(closing())" />
                      }
                    </quader-technical-details>
                  } @else {
                    @for (note of v.notes; track note.code) {
                      <span class="report-why" data-testid="copy-note"
                        >{{ noteText(note) }}
                        @if (!r.dry && note.inFront; as f) {
                          <quader-in-front-names [of]="f" />
                        }
                      </span>
                      <quader-technical-details class="report-details" [text]="note.text" [code]="note.code" />
                    }
                  }
                </li>
              }
            </ul>
            @if (r.report.versions.length > lines) {
              <p class="hint">{{ moreVersionsText(r.report.versions.length - lines) }}</p>
            }
          } @else {
            <dl class="report-facts">
              <div>
                <dt>{{ r.dry ? (move ? toMoveLabel : toCopyLabel) : (move ? movedLabel : copiedLabel) }}</dt>
                <dd>{{ factText(r.report.files, r.report.bytes) }}</dd>
              </div>
              @if (r.report.unchanged > 0) {
                <div>
                  <dt i18n="@@copy.report.unchanged">There already</dt>
                  <dd>{{ filesText(r.report.unchanged) }}</dd>
                </div>
              }
              @if (r.report.folders > 0) {
                <div>
                  <dt i18n="@@copy.report.folders">New folders</dt>
                  <dd>{{ count(r.report.folders) }}</dd>
                </div>
              }
              @if (r.report.refused.length > 0) {
                <div>
                  <dt i18n="@@copy.report.refused">Refused</dt>
                  <dd>{{ filesText(r.report.refused.length) }}</dd>
                </div>
              }
            </dl>
            @if (r.report.refused.length > 0) {
              <!-- One line per reason, with the files it refused: a folder's copy refuses many files for one reason (R-UI-215). -->
              <ul class="report-list">
                @for (g of shownRefused(); track $index) {
                  <li class="refused">
                    <span class="report-reason">{{ refusalOf(g.code, g.fetch) }}</span>
                    <span class="report-paths dot-separated"
                      >@for (p of g.paths; track $index) {<code translate="no">{{ p }}</code>}@if (g.more > 0) {<span>{{ moreText(g.more) }}</span>}</span
                    >
                    <quader-technical-details class="report-details" [text]="g.text" [code]="g.code">
                      @if (g.fetch; as fetch) {
                        <quader-copy-fetch-facts [failure]="fetch" />
                      }
                    </quader-technical-details>
                  </li>
                }
              </ul>
              @if (refusedReasons() > lines) {
                <p class="hint">{{ moreReasonsText(refusedReasons() - lines) }}</p>
              }
            }
          }
          @if (r.report.leftOut > 0) {
            <p class="hint">{{ leftOutText(r.report.leftOut) }}</p>
          }
          @if (r.report.unreadable > 0) {
            <p class="hint" data-testid="copy-unreadable">{{ unreadableText(r.report.unreadable) }}</p>
          }
          @if (nothingToCopy()) {
            <p class="hint" data-testid="copy-nothing">{{ nothingText }}</p>
          }
        </section>
      }
      @if (failure(); as f) {
        <quader-error-notice [error]="f" />
      }
      <!-- The end of what an act answered: brought into view when the report, the job or a refusal appears below a long browse. -->
      <span #answered></span>
    </div>
    <div class="dialog-actions">
      @if (ended() || job()) {
        <!-- One confirm per dialog: where the run is offered again, it is the act and Close is quiet, first (Q-UI-2414). -->
        <button class="btn" type="button" [class.btn-confirm]="!offeredAgain()" [class.btn-tertiary]="offeredAgain()" [quaderDialogClose]="closing()" i18n="@@copy.close">Close</button>
        @if (offeredAgain()) {
          <button class="btn btn-confirm" type="button" data-testid="copy-again" [disabled]="!!busy()" [quaderBusy]="busy() === 'run'" (click)="run(false)">
            {{ move ? moveAgainLabel : copyAgainLabel }}
          </button>
        }
      } @else {
        <button class="btn btn-tertiary" type="button" quaderDialogClose i18n="@@copy.cancel">Cancel</button>
        <button class="btn btn-default" type="button" data-testid="copy-dry-run" [disabled]="!ready() || !!busy()" [quaderBusy]="busy() === 'dry'" (click)="run(true)" i18n="@@copy.dry-run">
          Dry run
        </button>
        <button class="btn btn-confirm" type="button" data-testid="copy-run" [disabled]="!ready() || !!busy() || nothingToCopy()" [quaderBusy]="busy() === 'run'" (click)="run(false)">
          {{ move ? moveLabel : copyLabel }}
        </button>
      }
    </div>
  `,
  styles: `
    /* A name or a path is one long word: it breaks rather than widen the dialog. */
    h2,
    code {
      overflow-wrap: anywhere;
    }
    .field {
      display: flex;
      flex-direction: column;
      gap: var(--quader-space-1);
      margin-block-end: var(--quader-space-3);
    }
    .lead,
    .none {
      margin-block: 0 var(--quader-space-3);
    }
    .browse {
      display: flex;
      flex-direction: column;
      align-items: flex-start;
      gap: var(--quader-space-1);
      margin-block-start: var(--quader-space-1);
    }
    .browse-list {
      display: flex;
      flex-wrap: wrap;
      gap: var(--quader-space-1);
      margin: 0;
      padding: 0;
      list-style: none;
    }
    .browse-folder,
    .browse-up {
      display: inline-flex;
      align-items: center;
      gap: var(--quader-space-1);
      max-inline-size: 100%;
      overflow-wrap: anywhere;
      text-align: start;
    }
    .preview {
      display: flex;
      flex-direction: column;
      gap: var(--quader-space-1);
      margin-block: 0 var(--quader-space-3);
    }
    .advanced {
      display: block;
      margin-block-end: var(--quader-space-3);
    }
    .job {
      margin-block-end: var(--quader-space-3);
    }
    .report {
      margin-block-end: var(--quader-space-3);
    }
    .report-title {
      margin: 0 0 var(--quader-space-2);
      font-size: inherit;
    }
    .report-facts {
      display: grid;
      grid-template-columns: max-content 1fr;
      gap: var(--quader-space-1) var(--quader-space-3);
      margin: 0 0 var(--quader-space-2);
    }
    .report-facts > div {
      display: contents;
    }
    .report-facts dt {
      color: var(--quader-text-muted);
    }
    .report-facts dd {
      margin: 0;
    }
    .report-list {
      display: flex;
      flex-direction: column;
      gap: var(--quader-space-1);
      margin: 0 0 var(--quader-space-2);
      padding: 0;
      list-style: none;
    }
    .report-list li {
      display: flex;
      flex-wrap: wrap;
      column-gap: var(--quader-space-2);
    }
    .report-name {
      font-weight: 600;
      overflow-wrap: anywhere;
    }
    .report-why {
      flex-basis: 100%;
      color: var(--quader-text-muted);
    }
    .report-reason {
      flex-basis: 100%;
    }
    .report-paths {
      flex-basis: 100%;
      color: var(--quader-text-muted);
      overflow-wrap: anywhere;
    }
    /* A refusal that passes in a moment (.not-yet) keeps the text's colour: nothing is wrong (Q-UI-2415). */
    .refused .report-outcome {
      color: var(--quader-status-bad);
    }
  `,
})
export class CopyDialog {
  private readonly data = inject<CopyDialogData>(DIALOG_DATA);
  protected readonly ref = inject<DialogRef<CopyDialogResult, CopyDialog>>(DialogRef);
  private readonly copies = inject(CopyApi);
  private readonly files = inject(FilesApi);
  private readonly repositories = inject(RepositoriesApi);
  private readonly session = inject(SessionStore);
  private readonly locale = inject(LOCALE_ID);

  protected readonly source = this.data.source;
  protected readonly move = !!this.data.move && this.data.source.kind === 'path';
  /**
   * What the title names: the last segment of the path, what a file its upstream names by a content address is built for, or the recipe and
   * the version of a Conan folder (Q-UI-142700) with what tells it from the folders beside it, as the page names it (Q-UI-143390).
   */
  protected readonly name = this.source.kind === 'path' ? (this.source.title ?? fileTitle(this.source.path, this.source.label, this.source.format)) : '';
  protected readonly lines = REPORT_LINES;
  protected readonly parentOf = parentOf;
  protected readonly joinPath = joinPath;
  protected readonly cleanFolder = cleanFolder;
  protected readonly refusalOf = refusalOf;
  protected readonly noteText = (note: CopyVersionNote): string => copyNoteText(note, this.locale);
  protected readonly outcomeOf = outcomeOf;
  protected readonly outcomeText = outcomeText;
  protected readonly commitTagsOf = commitTagsOf;

  /** The repository a version is copied from: the first that holds it, a local one before a remote's cache. */
  protected readonly from = signal(this.source.kind === 'version' ? (this.source.repositories[0] ?? '') : this.source.repository);

  private readonly formats = resource({ loader: () => this.repositories.formats() });
  /**
   * The repositories the copy may go to (Q-UI-515): the candidates of copy-model.ts that the caller may deploy to, by one batched check
   * (R-UI-005). A target of files is asked `deploy` anywhere in it (the check without a path, Q-API-549), since the folder is chosen
   * later; a target of whole versions at the path or the package the copy takes there. The server decides each item again. The same check
   * asks for the repositories that hold the version already: `held` where the caller may write to one of them. `remotes` are the remote
   * repositories among those the reader sees, whose tab Downloads a failed fetch leads to.
   */
  protected readonly targets = resource({
    loader: async (): Promise<{ offered: readonly CopyTarget[]; held: boolean; remotes: ReadonlySet<string> }> => {
      const [all, formats] = await Promise.all([this.repositories.listAll(), this.repositories.formats()]);
      const { targets, held } = targetCandidates(all, formats, this.source);
      const candidates = [...targets, ...held];
      const s = this.source;
      const allowed = await this.session.check(
        candidates.map((t) =>
          t.files
            ? { repository: t.ref, action: 'deploy' }
            : s.kind === 'version'
              ? { repository: t.ref, action: 'deploy', package: s.name }
              : { repository: t.ref, action: 'deploy', path: s.path },
        ),
      );
      return {
        offered: targets.filter((_, i) => allowed[i]),
        held: held.some((_, i) => allowed[targets.length + i]),
        remotes: new Set(all.filter((r) => r.class === 'remote').map(refOf)),
      };
    },
  });
  protected readonly targetsFailure = failureOf(this.targets);
  protected readonly groups = computed<TargetGroup[]>(() =>
    groupTargets(valueOf(this.targets)?.offered ?? [], this.source.kind === 'path' ? this.source.repository : this.from()),
  );
  /**
   * The chosen target (a default is a value in the field, Q-UI-2083): until the caller chooses, the first local repository of the select
   * that does not write into the source, where the default folder would land the copy on itself; else the first that does not write into
   * it, a virtual one whose deployment target is another; the source's own where it is the only one.
   */
  protected readonly target = signal('');
  protected readonly chosen = computed<CopyTarget | null>(() => {
    const all = this.groups().flatMap((g) => g.targets);
    const own = this.source.kind === 'path' ? this.source.repository : '';
    return (
      all.find((t) => t.ref === this.target()) ??
      all.find((t) => t.writesTo !== own && t.local) ??
      all.find((t) => t.writesTo !== own) ??
      all[0] ??
      null
    );
  });

  /** The folder a path lands in, below the target's root: by default the source's own folder. */
  protected readonly folder = signal(this.source.kind === 'path' ? parentOf(this.source.path) : '');
  /** The target path: the folder and the name for a target of files, the source's own path for a target of the source's format. */
  protected readonly targetPath = computed(() => {
    const s = this.source;
    if (s.kind !== 'path') return '';
    return this.chosen()?.files ? joinPath(this.folder(), nameOf(s.path)) : s.path;
  });
  protected readonly preview = computed(() => `${this.chosen()?.ref ?? ''}/${pathTitle(this.targetPath(), this.source.kind === 'path' ? this.source.label : undefined)}`);

  /** The folders of one level of the chosen target, read when the folder changes; `missing` for a folder the copy would create. */
  protected readonly browse = resource({
    params: () => {
      const t = this.chosen();
      return t?.files && this.source.kind === 'path' ? { repository: t.ref, folder: this.folder() } : undefined;
    },
    loader: async ({ params }): Promise<{ folders: string[]; more: boolean; missing: boolean }> => {
      try {
        // The level's folders alone, never its files (`files=false`, Q-STOR-780): eight and whether more follow.
        const { folders, more } = await this.files.childFolders(params.repository, params.folder, BROWSE_FOLDERS);
        return { folders, more, missing: false };
      } catch (e) {
        if (asApiError(e).status === 404 && params.folder !== '') return { folders: [], more: false, missing: true };
        throw e;
      }
    },
  });
  protected readonly browseFailure = failureOf(this.browse);

  /** Whether the caller may replace what the target holds (R-UI-005): the field under Advanced stands only then. */
  private readonly overwriteCheck = resource({
    params: () => {
      const t = this.chosen();
      if (!t) return undefined;
      const s = this.source;
      return s.kind === 'version' ? { repository: t.ref, package: s.name } : { repository: t.ref, path: this.targetPath() };
    },
    loader: async ({ params }) => (await this.session.check([{ ...params, action: 'overwrite' }]))[0] ?? false,
  });
  protected readonly mayOverwrite = computed(() => valueOf(this.overwriteCheck) ?? false);
  protected readonly overwrite = signal(false);
  /** The format names a version's closure and renames it (`renames` of the format list, R-STOR-119): OCI. */
  protected readonly renames = computed(
    () => this.source.kind === 'version' && (valueOf(this.formats) ?? []).some((f) => f.name === this.source.format && f.renames),
  );
  protected readonly pkg = signal(this.source.kind === 'version' ? this.source.name : '');
  protected readonly ver = signal(this.source.kind === 'version' ? this.source.version : '');
  protected readonly advancedHint = computed(() =>
    this.renames()
      ? $localize`:@@copy.advanced-hint-rename:Another name or version in the target, and what happens to content it holds already.`
      : $localize`:@@copy.advanced-hint:What happens to content the target holds already.`,
  );

  protected readonly busy = signal<'dry' | 'run' | null>(null);
  protected readonly failure = signal<ApiError | null>(null);
  protected readonly job = signal<{ readonly id: string; readonly dry: boolean } | null>(null);
  protected readonly jobFailure = signal<string | null>(null);
  protected readonly report = signal<{ readonly dry: boolean; readonly report: CopyReport } | null>(null);
  /** A real run ended with something refused or noted: the dialog stays to show it, and closes with Close. */
  protected readonly ended = signal(false);
  /**
   * A real run refused something the same run passes in a moment (`passesInAMoment`, Q-UI-2414): the dialog keeps the run's choices and
   * offers it again, as the notice of a refusal that is not one as asked offers Retry (Q-UI-2409); its button stays, busy, while it runs.
   */
  protected readonly offeredAgain = computed(() => {
    if (!this.ended() || this.job()) return false;
    if (this.busy() === 'run') return true;
    const r = this.report();
    return !!r && !r.dry && passesInAMoment(r.report);
  });
  /** The real run took something: a file, a folder or a version. */
  private readonly took = signal(false);
  protected readonly running = computed(() => !!this.busy() || !!this.job() || this.ended());
  /**
   * A path copied into its own repository, directly or through a virtual one that writes there, at itself or below itself: the server
   * refuses it, so the dialog asks for another folder.
   */
  protected readonly ontoItself = computed(() => {
    const s = this.source;
    if (s.kind !== 'path' || this.chosen()?.writesTo !== s.repository) return false;
    const p = this.targetPath();
    return p === s.path || p.startsWith(`${s.path}/`);
  });
  protected readonly ready = computed(
    () =>
      !!this.chosen() &&
      !this.ontoItself() &&
      (this.source.kind !== 'version' || (this.pkg() !== '' && this.ver() !== '')) &&
      (this.source.kind !== 'path' || this.targetPath() !== ''),
  );
  /**
   * The dry run refused everything it would take: the run would only refuse again, so Copy is not offered until a choice changes, which
   * asks again; the report says why below its refusals.
   */
  protected readonly nothingToCopy = computed(() => {
    const r = this.report();
    return !!r && r.dry && refusedAll(r.report, this.move);
  });
  protected readonly shownVersions = computed<readonly VersionLine[]>(() =>
    shownResults(this.report()?.report.versions ?? []).map((v) => versionLine(this.source, v)),
  );
  private readonly refusedByReason = computed<RefusedGroup[]>(() =>
    refusedGroups(this.report()?.report.refused ?? [], this.source.kind === 'path' ? this.source.path : ''),
  );
  protected readonly shownRefused = computed(() => this.refusedByReason().slice(0, REPORT_LINES));
  protected readonly refusedReasons = computed(() => this.refusedByReason().length);
  protected readonly closing = computed<CopyDialogResult>(() => {
    const pending = !!this.job() && !this.job()?.dry;
    return { changed: this.took() || pending, pending, reported: this.ended(), target: this.chosen()?.ref ?? '', targetPath: this.targetPath() };
  });

  /**
   * The target takes a fill (R-AGENT-011): a repository the select offers, a folder where the target takes files, and the replacement
   * where the caller may overwrite. What is copied is what the dialog opened for; the dry run and the copy are its buttons.
   */
  protected readonly marks = agentFill(
    ['copyContent', 'moveContent'],
    {
      'target.repository': {
        read: () => this.chosen()?.ref ?? null,
        write: (v) => {
          if (!this.targets.hasValue()) return 'The dialog is still reading the repositories the caller may copy to: fill the target once it shows them.';
          const offered = this.groups().flatMap((g) => g.targets.map((t) => t.ref));
          if (typeof v !== 'string' || !offered.includes(v)) return `one of the repositories the caller may copy to: ${offered.join(', ') || 'none'}`;
          this.target.set(v);
          return null;
        },
      },
      'target.path': {
        read: () => this.targetPath(),
        write: (v) => {
          const s = this.source;
          if (s.kind !== 'path') return 'A version keeps its own paths.';
          if (!this.chosen()?.files) return "A repository of this format takes whole versions at their own paths: the target's path is not chosen.";
          const name = nameOf(s.path);
          const path = typeof v === 'string' ? cleanFolder(v) : '';
          if (path !== name && !path.endsWith(`/${name}`)) return `The copy keeps its name: the target path is a folder followed by /${name}.`;
          this.folder.set(parentOf(path));
          return null;
        },
      },
      overwrite: {
        read: () => this.mayOverwrite() && this.overwrite(),
        write: (v) => {
          if (typeof v !== 'boolean') return 'true or false';
          if (!this.mayOverwrite()) return 'The caller may not replace what the target holds there.';
          this.overwrite.set(v);
          return null;
        },
      },
    },
    {
      values: () => {
        const s = this.source;
        return s.kind === 'path'
          ? {
              source: { repository: s.repository, path: s.path },
              target: { repository: this.chosen()?.ref ?? '', path: this.targetPath() },
              overwrite: this.mayOverwrite() && this.overwrite(),
            }
          : {};
      },
      closed: () =>
        this.source.kind !== 'path'
          ? 'This dialog copies a version, which is not this operation: tell the user to choose the target in it.'
          : this.running()
            ? 'The dialog is running the copy: wait until it answers.'
            : null,
      missing: (m) =>
        m.startsWith('source')
          ? `The dialog ${this.move ? 'moves' : 'copies'} what it was opened for, ${this.source.kind === 'path' ? this.source.path : ''}.`
          : m === 'dryRun'
            ? 'The dry run is a button of the dialog: tell the user to press Dry run.'
            : `The dialog has no field for ${m}: it sends what a person's copy does.`,
    },
  );

  protected readonly noTargetText = this.move
    ? $localize`:@@copy.no-target-move:There is no repository you may move this to.`
    : $localize`:@@copy.no-target:There is no repository you may copy this to.`;
  protected readonly allHeldText = this.move
    ? $localize`:@@copy.all-held-move:Every repository you may move this to already holds it.`
    : $localize`:@@copy.all-held:Every repository you may copy this to already holds it.`;
  protected readonly nothingText = this.move
    ? $localize`:@@copy.nothing-move:Nothing can be moved with these choices: the dry run refused all of it.`
    : $localize`:@@copy.nothing:Nothing can be copied with these choices: the dry run refused all of it.`;
  protected readonly copyLabel = $localize`:@@copy.run:Copy`;
  protected readonly moveLabel = $localize`:@@copy.run-move:Move`;
  protected readonly copyAgainLabel = $localize`:@@copy.run-again:Copy again`;
  protected readonly moveAgainLabel = $localize`:@@copy.run-again-move:Move again`;
  protected readonly dryTitle = $localize`:@@copy.report.dry:What the dry run found`;
  protected readonly doneTitle = $localize`:@@copy.report.done:What was done`;
  protected readonly toCopyLabel = $localize`:@@copy.report.to-copy:To copy`;
  protected readonly toMoveLabel = $localize`:@@copy.report.to-move:To move`;
  protected readonly copiedLabel = $localize`:@@copy.report.copied:Copied`;
  protected readonly movedLabel = $localize`:@@copy.report.moved:Moved`;
  protected readonly jobLabel = this.move ? $localize`:@@copy.job.move:Moving items` : $localize`:@@copy.job.copy:Copying items`;

  private readonly answered = viewChild<ElementRef<HTMLElement>>('answered');
  private readonly injector = inject(Injector);

  constructor() {
    // What an act answered stands below the browse: it is brought into view, so the dialog's one scroll never hides it.
    effect(() => {
      if (!this.report() && !this.job() && !this.failure() && !this.jobFailure()) return;
      afterNextRender(() => this.answered()?.nativeElement.scrollIntoView?.({ block: 'nearest' }), { injector: this.injector });
    });
    // A dry run's report holds for the choices it ran with: a change of one asks again.
    effect(() => {
      this.chosen();
      this.targetPath();
      this.overwrite();
      this.pkg();
      this.ver();
      this.from();
      untracked(() => {
        if (this.ended()) return;
        this.report.set(null);
        this.failure.set(null);
      });
    });
  }

  /** Runs the dry run, or the copy itself; a refusal of the whole request stands in the dialog whole (R-UI-216). */
  protected async run(dry: boolean): Promise<void> {
    const t = this.chosen();
    if (!t || this.busy()) return;
    this.busy.set(dry ? 'dry' : 'run');
    this.failure.set(null);
    this.jobFailure.set(null);
    this.report.set(null);
    try {
      const outcome = await this.send(t, dry);
      if (outcome.done) this.show(outcome.result, dry);
      else this.job.set({ id: outcome.job.id, dry });
    } catch (e) {
      this.failure.set(asApiError(e));
    } finally {
      this.busy.set(null);
    }
  }

  private send(t: CopyTarget, dryRun: boolean): Promise<CopyOutcome> {
    const s = this.source;
    const overwrite = this.mayOverwrite() && this.overwrite();
    if (s.kind === 'version') {
      const renamed = this.renames() ? { ...(this.pkg() !== s.name ? { package: this.pkg() } : {}), ...(this.ver() !== s.version ? { version: this.ver() } : {}) } : {};
      return this.copies.copyVersion(this.from(), s.name, s.version, { target: t.ref, dryRun, overwrite, copyProperties: true, ...renamed });
    }
    return this.copies.copyContent(
      {
        source: { repository: s.repository, path: s.path },
        target: { repository: t.ref, path: this.targetPath() },
        dryRun,
        overwrite,
        stopOnError: false,
        copyProperties: true,
      },
      this.move,
    );
  }

  /** A real run with nothing refused and nothing noted closes the dialog; any other run, and a dry run, shows its report. */
  private show(result: CopyResult, dry: boolean): void {
    if (!dry && clean(result)) {
      this.ref.close({ changed: true, pending: false, reported: false, target: this.chosen()?.ref ?? '', targetPath: this.targetPath() });
      return;
    }
    this.report.set({ dry, report: reportOf(result) });
    if (dry) return;
    this.ended.set(true);
    // A run offered again keeps what the first one took.
    const took = result.files + result.folders + (this.move ? result.unchanged : 0) > 0 || result.versions.some((v) => v.outcome === 'done');
    this.took.update((t) => t || took);
  }

  /** The job ended: its result is the copy's (R-API-015), shown as a synchronous answer would be. */
  protected jobEnded(job: Job): void {
    const dry = this.job()?.dry ?? false;
    this.job.set(null);
    if (job.state === 'succeeded' && job.result) {
      this.show(job.result as unknown as CopyResult, dry);
      return;
    }
    if (!dry) this.ended.set(true);
    this.jobFailure.set(
      job.error?.detail
        ? $localize`:@@copy.job.failed-detail:The operation did not end: ${job.error.detail}:detail:`
        : $localize`:@@copy.job.failed:The operation did not end.`,
    );
  }

  /**
   * The download of a version's failed fetch, which the remote's tab Downloads lists with its stages (R-UI-299): where the upstream or the
   * connection failed, since a refusal of Quader's own may have asked for nothing, and the reader sees the remote.
   */
  protected downloadOf(fetch: CopyFetchFailure, name: string): FetchDownload | null {
    const repository = this.from();
    return fetch.side !== 'quader' && valueOf(this.targets)?.remotes.has(repository) ? { repository, name } : null;
  }

  protected filesText(n: number): string {
    return n === 1 ? $localize`:@@copy.files-one:1\u00a0file` : $localize`:@@copy.files:${this.count(n)}:count:\u00a0files`;
  }

  /** The files and, where any were linked, their size: "12 files, 4.2 MB". */
  protected factText(files: number, bytes: number): string {
    return bytes > 0 ? `${this.filesText(files)}, ${this.size(bytes)}` : this.filesText(files);
  }

  protected moreText(n: number): string {
    return $localize`:@@copy.report.more:${this.count(n)}:count:\u00a0more`;
  }

  protected moreVersionsText(n: number): string {
    return n === 1
      ? $localize`:@@copy.report.more-version:And 1\u00a0more version.`
      : $localize`:@@copy.report.more-versions:And ${this.count(n)}:count:\u00a0more versions.`;
  }

  protected moreReasonsText(n: number): string {
    return n === 1
      ? $localize`:@@copy.report.more-reason:And 1\u00a0more reason.`
      : $localize`:@@copy.report.more-reasons:And ${this.count(n)}:count:\u00a0more reasons.`;
  }

  protected leftOutText(n: number): string {
    return n === 1
      ? $localize`:@@copy.report.left-out-one:1\u00a0file is left out: it belongs to no version, or the target builds it itself.`
      : $localize`:@@copy.report.left-out:${this.count(n)}:count:\u00a0files are left out: they belong to no version, or the target builds them itself.`;
  }

  protected unreadableText(n: number): string {
    return n === 1
      ? $localize`:@@copy.report.unreadable-one:1\u00a0file or folder is not taken: you may not read it in the source.`
      : $localize`:@@copy.report.unreadable:${this.count(n)}:count:\u00a0files and folders are not taken: you may not read them in the source.`;
  }

  protected count(n: number): string {
    return formatCount(n, this.locale);
  }

  protected size(bytes: number): string {
    return formatSize(bytes, this.locale);
  }
}
