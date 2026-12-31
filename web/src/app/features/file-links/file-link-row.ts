import { CdkMenu, CdkMenuItem, CdkMenuTrigger } from '@angular/cdk/menu';
import { Component, computed, input, output } from '@angular/core';
import { RouterLink } from '@angular/router';
import { FileLink } from '../../api/file-links-api';
import { filesCommands } from '../../core/project-links';
import { fileWords } from '../../shared/blob-name';
import { personName } from '../../shared/person-name';
import { Busy } from '../../shared/ui/busy';
import { TimeAgo } from '../../shared/ui/time-ago';
import { linkLive, linkShowable, linkStateReason, linkStateWord } from './file-link-model';

/**
 * One link of a list (R-UI-278): its hint and state, who made it when, how often and when it was last used, its end, why it is paused
 * (Q-UI-1865), **Show link** on the caller's own live link and **Revoke** in the menu of every live one (Q-UI-1866). In a list of a
 * repository's links (`fileOf` names it) the row starts with the file's name, which leads to the file's page, and its folder; a deleted
 * file has no page, so its name leads nowhere. The link shown again stands at the row's end, as the row's content.
 */
@Component({
  selector: 'quader-file-link-row',
  imports: [Busy, CdkMenu, CdkMenuItem, CdkMenuTrigger, RouterLink, TimeAgo],
  template: `
    @let l = link();
    <div class="link-row" [class.ended]="!live()" [class.with-file]="fileOf() !== ''">
      <div class="link-main">
        @if (fileOf()) {
          <div class="link-file" data-testid="link-file">
            @if (l.state === 'fileDeleted') {
              <span translate="no">{{ file() }}</span>
            } @else {
              <a [routerLink]="page()" translate="no">{{ file() }}</a>
            }
            @if (folder(); as f) {
              &ngsp;<span class="muted" translate="no">{{ f }}</span>
            }
          </div>
        }
        <code class="hint" translate="no">{{ l.hint }}…</code>&ngsp;<span
          class="badge"
          [class.ok]="l.state === 'active'"
          [class.warn]="l.state === 'creatorWithoutAccess'"
          >{{ stateWord() }}</span
        >
      </div>
      <div class="link-facts muted">
        <span
          ><ng-container i18n="@@file-links.created-at">Created</ng-container>&ngsp;<quader-time-ago [at]="l.createdAt" />@if (l.createdBy) {
            &ngsp;<ng-container i18n="@@file-links.by">by</ng-container>&ngsp;<span translate="no" [attr.title]="l.createdBy">{{ person(l.createdBy) }}</span>
          }</span
        >
        <span i18n="@@file-links.downloads">{l.downloads, plural, =0 {Not used yet} =1 {1&nbsp;download} other {{{ l.downloads }}&nbsp;downloads}}</span>
        @if (l.lastUsedAt; as at) {
          <span><ng-container i18n="@@file-links.last-used">last used</ng-container>&ngsp;<quader-time-ago [at]="at" /></span>
        }
        @if (l.revokedAt; as at) {
          <span
            >{{ endedWord() }}&ngsp;<quader-time-ago [at]="at" />@if (l.revokedBy) {
              &ngsp;<ng-container i18n="@@file-links.by">by</ng-container>&ngsp;<span translate="no" [attr.title]="l.revokedBy">{{ person(l.revokedBy) }}</span>
            }</span
          >
        }
      </div>
      @if (reason(); as why) {
        <p class="link-reason" data-testid="link-reason">{{ why }}</p>
      }
      @if (live()) {
        <!-- The frequent act stands on its own, the rare and final one behind the row's menu (R-UI-163); only the link's
             creator is shown it again (Q-UI-1866). -->
        <div class="link-acts">
          @if (showable()) {
            <button class="btn btn-default btn-sm" type="button" [disabled]="busy()" [quaderBusy]="acting() === 'show'" (click)="show.emit()">
              <ng-container i18n="@@file-links.show">Show link</ng-container>
            </button>
          }
          <button
            class="btn btn-tertiary btn-icon btn-sm"
            type="button"
            [disabled]="busy()"
            [quaderBusy]="acting() === 'revoke'"
            [attr.aria-label]="moreLabel()"
            [cdkMenuTriggerFor]="linkMenu"
          >
            <span class="material-icons" aria-hidden="true">more_vert</span>
          </button>
          <ng-template #linkMenu>
            <div class="menu" cdkMenu>
              <button class="menu-item" cdkMenuItem type="button" (cdkMenuItemTriggered)="revoke.emit()" i18n="@@file-links.revoke"
                >Revoke</button>
            </div>
          </ng-template>
        </div>
      }
      <div class="link-below"><ng-content /></div>
    </div>
  `,
  styles: `
    :host {
      display: block;
    }
    /* A link on two lines: its hint and state with its acts at the line's end, then who made it, its use and its end. */
    .link-row {
      display: grid;
      grid-template-columns: minmax(0, 1fr) auto;
      gap: var(--quader-space-1) var(--quader-space-3);
      align-items: center;
      padding-block: var(--quader-space-2);
      border-block-start: 1px solid var(--quader-border);
    }
    .link-main {
      grid-row: 1;
    }
    /* A file's name is one long word: it breaks rather than widen the page. */
    .link-file {
      overflow-wrap: anywhere;
    }
    /* The monospace hint does not make its line taller than the row's text: the state's badge is centred on that line (R-UI-175). */
    .hint {
      line-height: 1;
    }
    .link-acts {
      grid-row: 1;
      grid-column: 2;
      display: flex;
      align-items: center;
      gap: var(--quader-space-2);
    }
    /* Under a file's name the acts (24 px) stand on the name's line (R-UI-176), not between it and the hint's. */
    .with-file .link-acts {
      align-self: start;
      margin-block: calc((var(--quader-line) - 24px) / 2);
    }
    .link-facts {
      grid-row: 2;
      grid-column: 1 / -1;
      display: flex;
      flex-wrap: wrap;
      gap: 0 var(--quader-space-3);
      font-size: var(--quader-text-muted-size);
    }
    /* Why a paused link opens nothing: at the facts' size, in the text's colour, since it is what the row says. */
    .link-reason {
      grid-row: 3;
      grid-column: 1 / -1;
      margin: 0;
      font-size: var(--quader-text-muted-size);
    }
    .link-below {
      grid-row: 4;
      grid-column: 1 / -1;
      min-width: 0;
    }
    .link-below:empty {
      display: none;
    }
  `,
})
export class FileLinkRow {
  readonly link = input.required<FileLink>();
  /** The qualified name of the repository, in a list that names each link's file; empty where the list is one file's. */
  readonly fileOf = input('');
  /** An act or a read of the list runs: the row's acts wait. */
  readonly busy = input(false);
  /** The act that runs on this row. */
  readonly acting = input<'show' | 'revoke' | null>(null);
  readonly show = output<void>();
  readonly revoke = output<void>();

  protected readonly live = computed(() => linkLive(this.link()));
  protected readonly showable = computed(() => linkShowable(this.link()));
  protected readonly stateWord = computed(() => linkStateWord(this.link().state));
  protected readonly reason = computed(() => linkStateReason(this.link().state));
  protected readonly person = personName;
  protected readonly file = computed(() => fileWords(this.link().path));
  protected readonly folder = computed(() => this.link().path.split('/').slice(0, -1).join('/'));
  protected readonly page = computed(() => filesCommands(this.fileOf(), this.link().path.split('/')));
  protected readonly moreLabel = computed(() => $localize`:@@file-links.more:More actions for the link ${this.link().hint}:hint:…`);
  protected readonly endedWord = computed(() =>
    this.link().state === 'fileDeleted'
      ? $localize`:@@file-links.ended.file-deleted:File deleted`
      : $localize`:@@file-links.ended.revoked:Revoked`,
  );
}
